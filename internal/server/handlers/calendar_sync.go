package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"GoTodo/internal/domain"
	"GoTodo/internal/hooks"
	"GoTodo/internal/live"
	"GoTodo/internal/server/utils"
	"GoTodo/internal/storage"
)

// APIV1DismissAnnouncement marks the global announcement dismissed for the session.
func APIV1DismissAnnouncement(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		return
	}
	session, err := utils.GetSession(r)
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Session error.")
		return
	}
	session.Values["announcement_dismissed"] = true
	if err := session.Save(r, w); err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Session save error.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

// maxICSUploadBytes caps an uploaded calendar; it's read into memory whole.
const maxICSUploadBytes = 5 << 20

type icsEvent struct {
	UID       string
	StartDate string
}

func apiV1CalendarSync(w http.ResponseWriter, r *http.Request) {
	userID, ok := utils.GetAPIUserID(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}

	limitBody(w, r, maxICSUploadBytes+multipartOverheadBytes)
	defer removeMultipartFiles(r)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid form or file too large.")
		return
	}
	file, _, err := r.FormFile("ics_file")
	if err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "ICS file required.")
		return
	}
	defer file.Close()

	buf, err := io.ReadAll(io.LimitReader(file, maxICSUploadBytes+1))
	if err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Failed to read the ICS file.")
		return
	}
	if len(buf) > maxICSUploadBytes {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "ICS file is too large.")
		return
	}

	events := parseICSEvents(string(buf))
	updated := 0
	pool, err := storage.OpenDatabase()
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Database error.")
		return
	}
	defer storage.CloseDatabase(pool)
	ctx := context.Background()

	for _, ev := range events {
		taskID, userFromUID, ok := parseGoTodoUID(ev.UID)
		if !ok {
			continue
		}
		if userFromUID != 0 && userFromUID != userID {
			continue
		}
		if ev.StartDate == "" || len(ev.StartDate) < 8 {
			continue
		}
		due := fmt.Sprintf("%s-%s-%s", ev.StartDate[0:4], ev.StartDate[4:6], ev.StartDate[6:8])
		var current sql.NullString
		if err := pool.QueryRow(ctx, `SELECT CAST(due_date AS TEXT) FROM tasks WHERE id = $1 AND user_id = $2 AND completed = false AND deleted_at IS NULL AND `+storage.TaskProjectOpenSQL("", "$2"), taskID, userID).Scan(&current); err != nil {
			continue
		}
		oldDue := ""
		if current.Valid {
			oldDue = current.String
		}
		if oldDue == due {
			continue
		}
		// Creating a task isn't enough to keep editing it: the creator may since
		// have become a viewer, or the project may be archived.
		if domain.RequireTaskEditable(userID, taskID) != nil {
			continue
		}
		tag, err := pool.Exec(ctx,
			`UPDATE tasks SET due_date = $1::date, date_modified = NOW() AT TIME ZONE 'UTC'
			 WHERE id = $2 AND user_id = $3 AND completed = false AND deleted_at IS NULL AND `+storage.TaskProjectOpenSQL("", "$3"), due, taskID, userID)
		if err == nil && tag.RowsAffected() > 0 {
			updated++
			live.AfterTaskChangeLive(userID, taskID, live.TypeTaskUpdated)
			live.DispatchHook(userID, taskID, live.TypeTaskDueChanged, &live.TaskHookMeta{
				Changed: []string{"due_date"},
				FieldChanges: []hooks.FieldChange{{Field: "due_date", Old: oldDue, New: due}},
			})
		}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]int{"updated": updated})
}

func parseICSEvents(content string) []icsEvent {
	var events []icsEvent
	parts := strings.Split(content, "BEGIN:VEVENT")
	for _, p := range parts[1:] {
		end := strings.Index(p, "END:VEVENT")
		if end < 0 {
			continue
		}
		block := p[:end]
		ev := icsEvent{}
		for _, line := range unfoldICSLines(block) {
			upper := strings.ToUpper(line)
			if strings.HasPrefix(upper, "UID:") {
				ev.UID = strings.TrimSpace(line[4:])
			}
			if strings.HasPrefix(upper, "DTSTART;VALUE=DATE:") {
				ev.StartDate = strings.TrimSpace(line[len("DTSTART;VALUE=DATE:"):])
			} else if strings.HasPrefix(upper, "DTSTART:") {
				v := strings.TrimSpace(line[8:])
				if len(v) >= 8 {
					ev.StartDate = v[:8]
				}
			}
		}
		if ev.UID != "" {
			events = append(events, ev)
		}
	}
	return events
}

func unfoldICSLines(block string) []string {
	raw := strings.Split(block, "\n")
	var lines []string
	for _, l := range raw {
		l = strings.TrimSpace(strings.ReplaceAll(l, "\r", ""))
		if l == "" {
			continue
		}
		if len(lines) > 0 && (l[0] == ' ' || l[0] == '\t') {
			lines[len(lines)-1] += strings.TrimSpace(l)
		} else {
			lines = append(lines, l)
		}
	}
	return lines
}

func parseGoTodoUID(uid string) (taskID, userID int, ok bool) {
	if n, _ := fmt.Sscanf(uid, "gotodo-u%d-t%d@gotodo", &userID, &taskID); n == 2 {
		return taskID, userID, true
	}
	if n, _ := fmt.Sscanf(uid, "gotodo-%d@gotodo", &taskID); n == 1 {
		return taskID, 0, true
	}
	return 0, 0, false
}
