package handlers

import (
	"GoTodo/internal/domain"
	"GoTodo/internal/server/utils"
	"GoTodo/internal/storage"
	"GoTodo/internal/tasks"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

type apiTagJSON struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	ProjectID *int   `json:"project_id"`
	Protected bool   `json:"protected"`
}

type apiTaskJSON struct {
	ID                int                `json:"id"`
	Title             string             `json:"title"`
	Description       string             `json:"description"`
	Completed         bool               `json:"completed"`
	DueDate           string             `json:"due_date"`
	StartDate         string             `json:"start_date,omitempty"`
	Version           int                `json:"version"`
	ProjectID         *int               `json:"project_id,omitempty"`
	Project           string             `json:"project,omitempty"`
	Priority          int                `json:"priority"`
	Position          int                `json:"position"`
	ParentID          *int               `json:"parent_id"`
	ChildCount        int                `json:"child_count"`
	ChildrenCompleted int                `json:"children_completed"`
	Children          []apiTaskJSON      `json:"children,omitempty"`
	Tags              []apiTagJSON       `json:"tags"`
	CreatedAt         string             `json:"created_at"`
	ModifiedAt        string             `json:"modified_at"`
	StatusID          *int               `json:"status_id,omitempty"`
	StatusName        string             `json:"status_name,omitempty"`
	EstimateHours     *float64           `json:"estimate_hours,omitempty"`
	Refinement        string             `json:"refinement,omitempty"`
	TimeSpentMinutes  int                `json:"time_spent_minutes,omitempty"`
	ProjectWorkflow   string             `json:"project_workflow,omitempty"`
	ClaimedBy         *int               `json:"claimed_by"`
	ClaimedByName     string             `json:"claimed_by_name,omitempty"`
	ReviewerID        *int               `json:"reviewer_id"`
	ReviewerName      string             `json:"reviewer_name,omitempty"`
	SprintID          *int               `json:"sprint_id,omitempty"`
	SprintName        string             `json:"sprint_name,omitempty"`
	ParentTitle       string             `json:"parent_title,omitempty"`
	GitHub            *apiTaskGitHubJSON `json:"github,omitempty"`
	Fields            map[string]any     `json:"fields,omitempty"`
	Recurrence        *apiRecurrenceJSON `json:"recurrence"`
	BlockedByOpen     int                `json:"blocked_by_open,omitempty"`
}

type apiTaskListResponse struct {
	Tasks           []apiTaskJSON `json:"tasks"`
	Total           int           `json:"total"`
	Page            int           `json:"page"`
	PerPage         int           `json:"per_page"`
	TotalPages      int           `json:"total_pages"`
	CompletedCount  int           `json:"completed_count"`
	IncompleteCount int           `json:"incomplete_count"`
}

type apiTaskCreateRequest struct {
	Title         string                     `json:"title"`
	Description   string                     `json:"description"`
	DueDate       string                     `json:"due_date"`
	StartDate     string                     `json:"start_date"`
	ProjectID     *int                       `json:"project_id"`
	ParentID      *int                       `json:"parent_id"`
	Priority      *int                       `json:"priority"`
	Completed     *bool                      `json:"completed"`
	TagIDs        []int                      `json:"tag_ids"`
	StatusID      *int                       `json:"status_id"`
	EstimateHours *float64                   `json:"estimate_hours"`
	Refinement    *string                    `json:"refinement"`
	SprintID      *int                       `json:"sprint_id"`
	Fields        map[string]json.RawMessage `json:"fields"`
	Recurrence    *apiRecurrenceInput        `json:"recurrence"`
}

type apiTaskPatchRequest struct {
	Title         *string            `json:"title"`
	Description   *string            `json:"description"`
	DueDate       *string            `json:"due_date"`
	StartDate     optionalString     `json:"start_date"`
	ProjectID     optionalInt        `json:"project_id"`
	ParentID      **int              `json:"parent_id"`
	Priority      *int               `json:"priority"`
	Completed     *bool              `json:"completed"`
	TagIDs        *[]int             `json:"tag_ids"`
	ClearDue      *bool              `json:"clear_due_date"`
	StatusID      **int              `json:"status_id"`
	EstimateHours optionalFloat      `json:"estimate_hours"`
	Refinement    optionalString     `json:"refinement"`
	SprintID      optionalInt        `json:"sprint_id"`
	Fields        optionalJSONMap    `json:"fields"`
	Recurrence    optionalRecurrence `json:"recurrence"`
	// ExpectedStatusID is the column the client last saw the task in. When
	// set and the task has moved since, the PATCH is refused with 409.
	ExpectedStatusID *int `json:"expected_status_id"`
	// ExpectedVersion is the task version the client edited from. When set
	// and the task has changed since, nothing is saved and the response is
	// 409 stale_task carrying the current task.
	ExpectedVersion *int `json:"expected_version"`
}

// optionalJSONMap distinguishes omitted vs present object for JSON merge patches.
type optionalJSONMap struct {
	Set    bool
	Values map[string]json.RawMessage
}

func (o *optionalJSONMap) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		return errors.New("fields must be an object")
	}
	return json.Unmarshal(b, &o.Values)
}

// optionalInt distinguishes omitted / null / value for JSON patch fields.
// It must be a non-pointer struct field: encoding/json sets pointer fields to
// nil on JSON null without calling UnmarshalJSON, which would make null look
// the same as an omitted field.
type optionalInt struct {
	Set   bool
	Null  bool
	Value int
}

func (o *optionalInt) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Null = true
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}

func (o optionalInt) toPatchInt(zeroClears bool) **int {
	if !o.Set {
		return nil
	}
	if o.Null || (zeroClears && o.Value == 0) {
		var clear *int
		return &clear
	}
	v := o.Value
	ptr := &v
	return &ptr
}

// optionalString distinguishes omitted / null / value for JSON patch fields.
type optionalString struct {
	Set   bool
	Null  bool
	Value string
}

func (o *optionalString) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Null = true
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}

func (o optionalString) toPatchString() *string {
	if !o.Set {
		return nil
	}
	if o.Null {
		empty := ""
		return &empty
	}
	v := o.Value
	return &v
}

type apiTaskReorderRequest struct {
	TaskIDs  []int   `json:"task_ids"`
	ParentID *int    `json:"parent_id"`
	Page     *int    `json:"page"`
	PerPage  *int    `json:"per_page"`
	Project  *string `json:"project"`
	StatusID *int    `json:"status_id"`
	// MovedTaskID and FromStatusID describe the drag the client made. When
	// both are set, a board that no longer matches is refused with 409.
	MovedTaskID  *int `json:"moved_task_id"`
	FromStatusID *int `json:"from_status_id"`
}

type apiReorderOKResponse struct {
	OK bool `json:"ok"`
}

type apiProjectJSON struct {
	ID                       int      `json:"id"`
	Name                     string   `json:"name"`
	Description              string   `json:"description,omitempty"`
	WorkflowMode             string   `json:"workflow_mode,omitempty"`
	Archived                 bool     `json:"archived"`
	BacklogName              string   `json:"backlog_name,omitempty"`
	BacklogDescription       string   `json:"backlog_description,omitempty"`
	AutoCreateNextSprint     bool     `json:"auto_create_next_sprint"`
	AutoSprintLengthDays     *int     `json:"auto_sprint_length_days"`
	AutoSprintLockDaysBefore *int     `json:"auto_sprint_lock_days_before"`
	Role                     string   `json:"role,omitempty"`
	RoleName                 string   `json:"role_name,omitempty"`
	Permissions              []string `json:"permissions,omitempty"`
	OwnerEmail               string   `json:"owner_email,omitempty"`
	OwnerUserName            string   `json:"owner_user_name,omitempty"`
	OwnerUserID              int      `json:"owner_user_id,omitempty"`
	OrganizationID           *int     `json:"organization_id,omitempty"`
	OrganizationName         string   `json:"organization_name,omitempty"`
	OrgManaged               bool     `json:"org_managed"`
	Slug                     string   `json:"slug,omitempty"`
	Pinned                   bool     `json:"pinned"`
	PinPosition              *int     `json:"pin_position,omitempty"`
	// LocalAgentsEnabled is the project's switch; LocalAgentsAllowed is whether
	// the caller's own local AI agent may work here (switch and role permission).
	LocalAgentsEnabled bool `json:"local_agents_enabled"`
	LocalAgentsAllowed bool `json:"local_agents_allowed"`
}

type apiTagCreateRequest struct {
	Name      string `json:"name"`
	ProjectID *int   `json:"project_id"`
}

type apiTagPatchRequest struct {
	Name  *string `json:"name"`
	Color *string `json:"color"`
}

type apiOrgImportMember struct {
	UserID int    `json:"user_id"`
	Role   string `json:"role"`
}

type apiProjectCreateRequest struct {
	Name             string               `json:"name"`
	Description      string               `json:"description"`
	OrganizationID   *int                 `json:"organization_id"`
	OrgImport        string               `json:"org_import"`
	OrgImportMembers []apiOrgImportMember `json:"org_import_members"`
}

type apiProjectPatchRequest struct {
	Name                     *string              `json:"name"`
	Description              *string              `json:"description"`
	WorkflowMode             *string              `json:"workflow_mode"`
	BacklogName              *string              `json:"backlog_name"`
	BacklogDescription       *string              `json:"backlog_description"`
	AutoCreateNextSprint     *bool                `json:"auto_create_next_sprint"`
	AutoSprintLengthDays     optionalInt          `json:"auto_sprint_length_days"`
	AutoSprintLockDaysBefore optionalInt          `json:"auto_sprint_lock_days_before"`
	OrganizationID           *int                 `json:"organization_id"`
	OrgImport                string               `json:"org_import"`
	OrgImportMembers         []apiOrgImportMember `json:"org_import_members"`
	Slug                     *string              `json:"slug"`
	LocalAgentsEnabled       *bool                `json:"local_agents_enabled"`
}

func orgImportMembersFromAPI(in []apiOrgImportMember) []storage.OrgImportMember {
	if len(in) == 0 {
		return nil
	}
	out := make([]storage.OrgImportMember, 0, len(in))
	for _, m := range in {
		out = append(out, storage.OrgImportMember{UserID: m.UserID, Role: m.Role})
	}
	return out
}

type apiProjectReorderRequest struct {
	ProjectIDs []int `json:"project_ids"`
}

type apiProjectPinsRequest struct {
	ProjectIDs *[]int `json:"project_ids"`
}

type apiProjectPinsResponse struct {
	ProjectIDs []int `json:"project_ids"`
}

type apiBulkRequest struct {
	Action    string  `json:"action"`
	TaskIDs   []int   `json:"task_ids"`
	ProjectID *int    `json:"project_id"`
	TagID     *int    `json:"tag_id"`
	Priority  *int    `json:"priority"`
	DueDate   *string `json:"due_date"`
	StatusID  *int    `json:"status_id"`
	SprintID  *int    `json:"sprint_id"`
}

type apiUndoRequest struct {
	UndoToken string `json:"undo_token"`
}

type apiTaskEventJSON struct {
	ID            int                    `json:"id"`
	TaskID        int                    `json:"task_id"`
	EventType     string                 `json:"event_type"`
	Label         string                 `json:"label"`
	Metadata      map[string]interface{} `json:"metadata"`
	CreatedAt     string                 `json:"created_at"`
	ActorUserID   int                    `json:"actor_user_id,omitempty"`
	ActorUserName string                 `json:"actor_user_name,omitempty"`
	ActorEmail    string                 `json:"actor_email,omitempty"`
	// ActorVia is "local_agent" when the actor's local AI agent made the change.
	ActorVia string `json:"actor_via,omitempty"`
}

func tagToAPIJSON(t storage.Tag) apiTagJSON {
	return apiTagJSON{ID: t.ID, Name: t.Name, Color: t.Color, ProjectID: t.ProjectID, Protected: t.Protected}
}

func apiUserFromRequest(r *http.Request) (int, bool) {
	return utils.GetAPIUserID(r)
}

func taskToAPIJSONOpts(t tasks.Task, listOnly bool) apiTaskJSON {
	tags := make([]apiTagJSON, 0, len(t.Tags))
	for _, tg := range t.Tags {
		tags = append(tags, apiTagJSON{ID: tg.ID, Name: tg.Name, Color: tg.Color, ProjectID: tg.ProjectID, Protected: tg.Protected})
	}
	out := apiTaskJSON{
		ID:                t.ID,
		Title:             t.Title,
		Description:       t.Description,
		Completed:         t.Completed,
		DueDate:           t.DueDate,
		StartDate:         t.StartDate,
		Version:           t.Version,
		Priority:          t.Priority,
		Position:          t.Position,
		ChildCount:        t.ChildCount,
		ChildrenCompleted: t.ChildrenCompleted,
		Tags:              tags,
		CreatedAt:         t.DateCreated,
		ModifiedAt:        t.DateModified,
		StatusName:        t.StatusName,
		EstimateHours:     t.EstimateHours,
		Refinement:        t.Refinement,
		TimeSpentMinutes:  t.TimeSpentMinutes,
		ProjectWorkflow:   t.ProjectWorkflow,
		ClaimedByName:     t.ClaimedByName,
		SprintName:        t.SprintName,
		ParentTitle:       t.ParentTitle,
	}
	if t.ParentID > 0 {
		pid := t.ParentID
		out.ParentID = &pid
	}
	if t.ProjectID > 0 {
		pid := t.ProjectID
		out.ProjectID = &pid
		out.Project = t.ProjectName
	} else if t.ProjectName != "" {
		out.Project = t.ProjectName
	}
	if t.StatusID > 0 {
		sid := t.StatusID
		out.StatusID = &sid
	}
	if t.ClaimedBy > 0 {
		cid := t.ClaimedBy
		out.ClaimedBy = &cid
	}
	if t.ReviewerID > 0 {
		rid := t.ReviewerID
		out.ReviewerID = &rid
		out.ReviewerName = t.ReviewerName
	}
	if t.SprintID > 0 {
		sid := t.SprintID
		out.SprintID = &sid
	}
	if t.GitHubIssueNumber > 0 || t.GitHubIssueURL != "" {
		out.GitHub = &apiTaskGitHubJSON{
			IssueNumber:   t.GitHubIssueNumber,
			IssueID:       t.GitHubIssueID,
			IssueURL:      t.GitHubIssueURL,
			IssueState:    t.GitHubIssueState,
			IssueTitle:    t.GitHubIssueTitle,
			LastSyncError: t.GitHubLastSyncError,
		}
	}
	if len(t.Fields) > 0 {
		fields := make(map[string]any, len(t.Fields))
		for _, f := range t.Fields {
			if listOnly && !customFieldShowsOnList(f.ShowOn) {
				continue
			}
			fields[f.Key] = f.Value
		}
		if len(fields) > 0 {
			out.Fields = fields
		}
	}
	if t.Recurrence != nil {
		out.Recurrence = recurrenceToAPIJSON(*t.Recurrence)
	}
	out.BlockedByOpen = t.BlockedByOpen
	if len(t.Children) > 0 {
		out.Children = make([]apiTaskJSON, 0, len(t.Children))
		for _, c := range t.Children {
			out.Children = append(out.Children, taskToAPIJSONOpts(c, listOnly))
		}
	}
	return out
}

func customFieldShowsOnList(showOn []string) bool {
	for _, s := range showOn {
		if s == "kanban" || s == "list" {
			return true
		}
	}
	return false
}

func taskToAPIJSON(t tasks.Task) apiTaskJSON {
	return taskToAPIJSONOpts(t, false)
}

func taskToAPIJSONList(t tasks.Task) apiTaskJSON {
	return taskToAPIJSONOpts(t, true)
}

// maxJSONBodyBytes caps JSON request bodies, matching what decodeJSONBody reads.
const maxJSONBodyBytes = 1 << 20

// multipartOverheadBytes is room for form fields and boundaries on top of a
// file size limit.
const multipartOverheadBytes = 1 << 20

// limitBody caps how much of the request body the handler can read. Past n the
// read fails, so an oversized upload can't fill memory or the temp folder
// (ParseMultipartForm alone only limits what it keeps in memory).
func limitBody(w http.ResponseWriter, r *http.Request, n int64) {
	r.Body = http.MaxBytesReader(w, r.Body, n)
}

// removeMultipartFiles deletes the temp files ParseMultipartForm spilled to
// disk. net/http only cleans up the form on the request it created, and
// middleware may have handed this handler a copy, so handlers defer this.
func removeMultipartFiles(r *http.Request) {
	if r.MultipartForm != nil {
		_ = r.MultipartForm.RemoveAll()
	}
}

func decodeJSONBody(r *http.Request, dest interface{}) error {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(body) == 0 {
		return errors.New("empty body")
	}
	return json.Unmarshal(body, dest)
}

// APIV1TasksRouter handles /api/v2/tasks, reorder/bulk/undo, /api/v2/tasks/{id}, and events.
func APIV1TasksRouter(w http.ResponseWriter, r *http.Request) {
	sub := utils.ParseAPIV1Subpath(r, "tasks")
	if sub == "" {
		switch r.Method {
		case http.MethodGet:
			apiV1ListTasks(w, r)
		case http.MethodPost:
			apiV1CreateTask(w, r)
		default:
			utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		}
		return
	}
	switch sub {
	case "reorder":
		if r.Method != http.MethodPost {
			utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
			return
		}
		apiV1ReorderTasks(w, r)
		return
	case "bulk":
		if r.Method != http.MethodPost {
			utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
			return
		}
		apiV1BulkTasks(w, r)
		return
	case "undo":
		if r.Method != http.MethodPost {
			utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
			return
		}
		apiV1UndoTasks(w, r)
		return
	}
	if strings.Contains(sub, "/") {
		parts := strings.Split(sub, "/")
		id, err := strconv.Atoi(parts[0])
		if err != nil || id <= 0 {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid task id.")
			return
		}
		switch parts[1] {
		case "events":
			if len(parts) != 2 || r.Method != http.MethodGet {
				utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
				return
			}
			apiV1TaskEvents(w, r, id)
			return
		case "time-entries":
			handleTaskTimeEntries(w, r, id, parts[2:])
			return
		case "time-blocks":
			if len(parts) != 2 {
				utils.APIJSONError(w, http.StatusNotFound, "not_found", "Not found.")
				return
			}
			handleTaskTimeBlocks(w, r, id)
			return
		case "attachments":
			apiV1TaskAttachments(w, r, id, parts[2:])
			return
		case "claim":
			if len(parts) != 2 {
				utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid task path.")
				return
			}
			apiV1TaskClaim(w, r, id)
			return
		case "reviewer":
			if len(parts) != 2 {
				utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid task path.")
				return
			}
			apiV1TaskReviewer(w, r, id)
			return
		case "snooze":
			if len(parts) != 2 {
				utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid task path.")
				return
			}
			apiV1TaskSnooze(w, r, id)
			return
		case "archive":
			if len(parts) != 2 || r.Method != http.MethodPost {
				utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
				return
			}
			apiV1TaskArchive(w, r, id)
			return
		case "restore":
			if len(parts) != 2 || r.Method != http.MethodPost {
				utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
				return
			}
			apiV1TaskRestore(w, r, id)
			return
		case "github-issue":
			if len(parts) != 2 {
				utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid task path.")
				return
			}
			apiV1TaskGitHubIssue(w, r, id)
			return
		case "comments":
			handleTaskComments(w, r, id, parts[2:])
			return
		case "agent-runs":
			apiV1TaskAgentRuns(w, r, id, parts[2:])
			return
		case "watch":
			if len(parts) != 2 {
				utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid task path.")
				return
			}
			apiV1TaskWatch(w, r, id)
			return
		case "links":
			apiV1TaskLinks(w, r, id, parts[2:])
			return
		case "recurrence":
			if len(parts) != 2 {
				utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid task path.")
				return
			}
			apiV1TaskRecurrence(w, r, id)
			return
		}
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid task path.")
		return
	}
	id, err := strconv.Atoi(sub)
	if err != nil || id <= 0 {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid task id.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		apiV1GetTask(w, r, id)
	case http.MethodPatch:
		apiV1PatchTask(w, r, id)
	case http.MethodDelete:
		apiV1DeleteTask(w, r, id)
	default:
		utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	}
}

func apiV1ListTasks(w http.ResponseWriter, r *http.Request) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	tz := GetUserTimezoneByID(userID)
	fc := filterContextFromRequest(r)
	fc.ExcludeProjectIDs = utils.LocalAgentBlockedProjectIDs(r)
	page := fc.Page
	if page <= 0 {
		page = 1
	}
	perPage := 50
	if p := r.URL.Query().Get("per_page"); p != "" {
		if v, err := strconv.Atoi(p); err == nil && v > 0 && v <= 100 {
			perPage = v
		}
	}

	taskList, total, err := fetchTasksForFilters(page, perPage, fc, &userID, tz)
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to list tasks.")
		return
	}
	totalPages := (total + perPage - 1) / perPage
	if totalPages < 1 {
		totalPages = 1
	}
	out := make([]apiTaskJSON, 0, len(taskList))
	for _, t := range taskList {
		out = append(out, taskToAPIJSONList(t))
	}
	projectFilter := parseProjectFilter(fc.Project)
	sprintFilter := parseSprintFilter(fc.Sprint)
	filters := fc.ToListFilters()
	includeRemoved := tasks.IsRemovedTagFilter(filters)
	completedCount, incompleteCount := completedIncompleteCounts(&userID, projectFilter, sprintFilter, includeRemoved, fc.ExcludeProjectIDs)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(apiTaskListResponse{
		Tasks:           out,
		Total:           total,
		Page:            page,
		PerPage:         perPage,
		TotalPages:      totalPages,
		CompletedCount:  completedCount,
		IncompleteCount: incompleteCount,
	})
}

func apiV1GetTask(w http.ResponseWriter, r *http.Request, taskID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	tz := GetUserTimezoneByID(userID)
	task, err := tasks.FetchTaskByIDForUser(taskID, userID, tz, 1)
	if err != nil {
		utils.APIJSONError(w, http.StatusNotFound, "not_found", "Task not found.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(taskToAPIJSON(task))
}

func apiV1CreateTask(w http.ResponseWriter, r *http.Request) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiTaskCreateRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	priority := 0
	if req.Priority != nil {
		priority = *req.Priority
	}
	completed := false
	if req.Completed != nil {
		completed = *req.Completed
	}
	if req.Recurrence != nil {
		if req.ParentID != nil && *req.ParentID > 0 {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Subtasks cannot repeat; set recurrence on the parent task.")
			return
		}
		if err := validateRecurrenceInputForAPI(*req.Recurrence); err != nil {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
	}
	in := domain.CreateTaskInput{
		Title:         req.Title,
		Description:   req.Description,
		DueDate:       req.DueDate,
		StartDate:     req.StartDate,
		ProjectID:     req.ProjectID,
		ParentID:      req.ParentID,
		Priority:      priority,
		Completed:     completed,
		TagIDs:        req.TagIDs,
		StatusID:      req.StatusID,
		EstimateHours: req.EstimateHours,
		Refinement:    req.Refinement,
		SprintID:      req.SprintID,
		Fields:        req.Fields,
	}
	newID, err := domain.CreateTask(r.Context(), userID, in)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			utils.APIJSONError(w, http.StatusForbidden, "forbidden", sharingClientMessage(err, "Forbidden."))
			return
		}
		if errors.Is(err, domain.ErrConflict) {
			utils.APIJSONError(w, http.StatusConflict, "conflict", sharingClientMessage(err, "Conflict."))
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to create task.")
		return
	}
	if req.Recurrence != nil {
		rin := req.Recurrence.toDomain()
		if _, err := domain.SetTaskRecurrence(r.Context(), userID, newID, &rin); err != nil {
			// The task exists; report the rule failure without hiding the new id.
			writeRecurrenceDomainError(w, err, "Task created but failed to save recurrence.")
			return
		}
	}

	tz := GetUserTimezoneByID(userID)
	task, err := tasks.FetchTaskByIDForUser(newID, userID, tz, 1)
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Task created but failed to load.")
		return
	}
	out := taskToAPIJSON(task)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(out)
}

func apiV1PatchTask(w http.ResponseWriter, r *http.Request, taskID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiTaskPatchRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	in := domain.UpdateTaskInput{
		Title:       req.Title,
		Description: req.Description,
		DueDate:     req.DueDate,
		Priority:    req.Priority,
		Completed:   req.Completed,
		TagIDs:      req.TagIDs,
		ParentID:    req.ParentID,
		StatusID:    req.StatusID,
	}
	if req.ClearDue != nil && *req.ClearDue {
		in.ClearDue = true
	}
	in.StartDate = req.StartDate.toPatchString()
	in.ProjectID = req.ProjectID.toPatchInt(true)
	in.EstimateHours = req.EstimateHours.toPatchFloat()
	in.Refinement = req.Refinement.toPatchString()
	in.SprintID = req.SprintID.toPatchInt(true)
	if req.Fields.Set {
		in.Fields = req.Fields.Values
	}
	if req.Recurrence.Set && !req.Recurrence.Null {
		if err := validateRecurrenceInputForAPI(req.Recurrence.Value); err != nil {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
	}

	if req.ExpectedStatusID != nil || req.ExpectedVersion != nil {
		// Check access first so a 409 never reveals anything to a non-member.
		if canRead, _, _, err := storage.CanUserAccessTask(taskID, userID); err != nil || !canRead {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Task not found.")
			return
		}
	}
	if req.ExpectedVersion != nil {
		// Held across the task update and the recurrence save below, so the
		// whole PATCH lands on the version the client edited or not at all.
		// (UpdateTask is not given ExpectedVersion: it would try to take the
		// same lock on another connection and wait on itself.)
		unlock, err := domain.LockTaskAtVersion(r.Context(), taskID, *req.ExpectedVersion)
		if err != nil {
			switch {
			case errors.Is(err, domain.ErrStaleTask):
				writeStaleTask(w, taskID, userID)
			case errors.Is(err, domain.ErrNotFound):
				utils.APIJSONError(w, http.StatusNotFound, "not_found", "Task not found.")
			default:
				utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to update task.")
			}
			return
		}
		defer unlock()
	}
	if req.ExpectedStatusID != nil {
		fields, err := storage.GetWorkflowFieldsForTasks([]int{taskID})
		if err != nil {
			utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to update task.")
			return
		}
		if f, ok := fields[taskID]; ok && f.StatusID != *req.ExpectedStatusID {
			utils.APIJSONError(w, http.StatusConflict, "stale_board", "This task has moved since your board loaded. Refresh to see the latest changes.")
			return
		}
	}

	if isEmptyTaskUpdate(in) && req.Recurrence.Set {
		// Recurrence-only PATCH: skip the no-op task update.
	} else if _, err := domain.UpdateTask(r.Context(), userID, taskID, in); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Task not found.")
			return
		}
		if errors.Is(err, domain.ErrValidation) {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			utils.APIJSONError(w, http.StatusForbidden, "forbidden", sharingClientMessage(err, "Forbidden."))
			return
		}
		if errors.Is(err, domain.ErrConflict) {
			utils.APIJSONError(w, http.StatusConflict, "conflict", err.Error())
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to update task.")
		return
	}
	if req.Recurrence.Set {
		var rin *domain.RecurrenceInput
		if !req.Recurrence.Null {
			v := req.Recurrence.Value.toDomain()
			rin = &v
		}
		if _, err := domain.SetTaskRecurrence(r.Context(), userID, taskID, rin); err != nil {
			writeRecurrenceDomainError(w, err, "Failed to save recurrence.")
			return
		}
	}

	tz := GetUserTimezoneByID(userID)
	task, err := tasks.FetchTaskByIDForUser(taskID, userID, tz, 1)
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Task updated but failed to load.")
		return
	}
	out := taskToAPIJSON(task)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(out)
}

// writeStaleTask answers a PATCH made from an out-of-date copy: 409 with the
// task as it is now, so the client can show what changed instead of
// overwriting it.
func writeStaleTask(w http.ResponseWriter, taskID, userID int) {
	body := map[string]interface{}{
		"error":   "stale_task",
		"message": "This task was changed somewhere else since you opened it. Nothing was saved.",
	}
	if task, err := tasks.FetchTaskByIDForUser(taskID, userID, GetUserTimezoneByID(userID), 1); err == nil {
		body["task"] = taskToAPIJSON(task)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(w).Encode(body)
}

func apiV1DeleteTask(w http.ResponseWriter, r *http.Request, taskID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	db, err := storage.OpenDatabase()
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Database error.")
		return
	}
	defer storage.CloseDatabase(db)

	mode := strings.TrimSpace(r.URL.Query().Get("mode"))
	if mode == "" {
		mode = "cascade"
	}
	if mode != "cascade" && mode != "reparent" {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "mode must be cascade or reparent.")
		return
	}

	if mode == "reparent" {
		var newParent *int
		if raw := strings.TrimSpace(r.URL.Query().Get("new_parent_id")); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 0 {
				utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "invalid new_parent_id.")
				return
			}
			if v > 0 {
				newParent = &v
			}
		}
		if err := domain.ReparentChildren(r.Context(), userID, taskID, newParent); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				utils.APIJSONError(w, http.StatusNotFound, "not_found", "Task not found.")
				return
			}
			if errors.Is(err, domain.ErrValidation) {
				utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
				return
			}
			if errors.Is(err, domain.ErrForbidden) {
				utils.APIJSONError(w, http.StatusForbidden, "forbidden", "You can't delete this task or move its subtasks there.")
				return
			}
			utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to reparent subtasks.")
			return
		}
	}

	token, err := deleteTasksForAPI(r.Context(), r, w, []int{taskID}, userID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Task not found.")
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to delete task.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":         true,
		"undo_token": token,
		"expires_in": utils.UndoTTLSeconds,
	})
}

func apiV1TaskArchive(w http.ResponseWriter, r *http.Request, taskID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	if err := domain.ArchiveTask(r.Context(), userID, taskID); err != nil {
		writeWorkflowDomainError(w, err)
		return
	}
	tz := GetUserTimezoneByID(userID)
	task, err := tasks.FetchTaskByIDForUser(taskID, userID, tz, 1)
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to load task.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(taskToAPIJSON(task))
}

func apiV1TaskRestore(w http.ResponseWriter, r *http.Request, taskID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	if err := domain.RestoreTask(r.Context(), userID, taskID); err != nil {
		writeWorkflowDomainError(w, err)
		return
	}
	tz := GetUserTimezoneByID(userID)
	task, err := tasks.FetchTaskByIDForUser(taskID, userID, tz, 1)
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to load task.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(taskToAPIJSON(task))
}

func apiV1BulkTasks(w http.ResponseWriter, r *http.Request) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiBulkRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	action := strings.TrimSpace(req.Action)
	if action == "" {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "action is required.")
		return
	}
	if len(req.TaskIDs) == 0 {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "task_ids is required.")
		return
	}
	if len(req.TaskIDs) > maxBulkTaskIDs {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request",
			"Maximum "+strconv.Itoa(maxBulkTaskIDs)+" tasks per bulk action.")
		return
	}

	db, err := storage.OpenDatabase()
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Database error.")
		return
	}
	defer storage.CloseDatabase(db)

	ctx := r.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	perm := storage.PermTasksEdit
	switch action {
	case "complete", "incomplete":
		perm = storage.PermTasksComplete
	case "delete":
		perm = storage.PermTasksDelete
	case "set_status":
		perm = storage.PermTasksStatus
	case "set_sprint":
		perm = storage.PermTasksSprint
	case "move_project":
		perm = storage.PermProjectManage
	}
	if err := verifyTasksHavePerm(ctx, db, req.TaskIDs, userID, perm); err != nil {
		utils.APIJSONError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}

	var undoToken string
	switch action {
	case "complete":
		err = bulkSetCompleted(ctx, db, req.TaskIDs, userID, true)
	case "incomplete":
		err = bulkSetCompleted(ctx, db, req.TaskIDs, userID, false)
	case "move_project":
		projectIDStr := ""
		if req.ProjectID != nil {
			projectIDStr = strconv.Itoa(*req.ProjectID)
		}
		// Every company task belongs to a project.
		if storage.IsCompanyMode() && (req.ProjectID == nil || *req.ProjectID <= 0) {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Choose a project; every task on this site needs one.")
			return
		}
		err = bulkMoveProject(ctx, db, req.TaskIDs, userID, projectIDStr)
	case "add_tag":
		if req.TagID == nil || *req.TagID <= 0 {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "tag_id is required.")
			return
		}
		err = bulkAddTag(ctx, db, req.TaskIDs, userID, *req.TagID)
	case "remove_tag":
		if req.TagID == nil || *req.TagID <= 0 {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "tag_id is required.")
			return
		}
		err = bulkRemoveTag(ctx, db, req.TaskIDs, userID, *req.TagID)
	case "set_priority":
		if req.Priority == nil || *req.Priority < 0 || *req.Priority > 3 {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "priority must be 0-3.")
			return
		}
		err = bulkSetPriority(ctx, db, req.TaskIDs, userID, *req.Priority)
	case "set_due_date":
		raw := ""
		if req.DueDate != nil {
			raw = *req.DueDate
		}
		dueDate, derr := parseBulkDueDate(raw)
		if derr != nil {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", derr.Error())
			return
		}
		err = bulkSetDueDate(ctx, db, req.TaskIDs, userID, dueDate)
	case "set_status":
		if req.StatusID == nil || *req.StatusID <= 0 {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "status_id is required.")
			return
		}
		err = bulkSetStatus(ctx, db, req.TaskIDs, userID, *req.StatusID)
	case "set_sprint":
		err = bulkSetSprint(ctx, db, req.TaskIDs, userID, req.SprintID)
	case "delete":
		undoToken, err = deleteTasksForAPI(ctx, r, w, req.TaskIDs, userID)
	default:
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Unknown bulk action.")
		return
	}
	if err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}

	resp := map[string]interface{}{
		"ok":       true,
		"affected": len(req.TaskIDs),
		"action":   action,
	}
	if undoToken != "" {
		resp["undo_token"] = undoToken
		resp["expires_in"] = utils.UndoTTLSeconds
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(resp)
}

func apiV1UndoTasks(w http.ResponseWriter, r *http.Request) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiUndoRequest
	// Empty body is allowed when restoring from session pending_undo.
	_ = decodeJSONBody(r, &req)

	var snaps []DeletedTaskSnapshot
	if strings.TrimSpace(req.UndoToken) != "" {
		storedSnaps, err := utils.LoadUndoToken(r.Context(), userID, req.UndoToken)
		if err != nil {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		snaps = fromUndoSnapshots(storedSnaps)
	} else {
		pu, err := loadPendingUndo(r)
		if err != nil {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		snaps = pu.Tasks
	}

	if err := restoreDeletedTasks(r.Context(), userID, snaps); err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to restore tasks.")
		return
	}
	_ = clearPendingUndo(r, w)

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":       true,
		"restored": len(snaps),
	})
}

func apiV1TaskEvents(w http.ResponseWriter, r *http.Request, taskID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	tz := GetUserTimezoneByID(userID)
	if _, err := tasks.FetchTaskByIDForUser(taskID, userID, tz, 1); err != nil {
		utils.APIJSONError(w, http.StatusNotFound, "not_found", "Task not found.")
		return
	}
	events, err := storage.GetEventsForTask(taskID, userID, 50)
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to load events.")
		return
	}
	out := make([]apiTaskEventJSON, 0, len(events))
	for _, ev := range events {
		meta := ev.Metadata
		if meta == nil {
			meta = map[string]interface{}{}
		}
		out = append(out, apiTaskEventJSON{
			ID:            ev.ID,
			TaskID:        ev.TaskID,
			EventType:     ev.EventType,
			Label:         formatEventLabel(ev.EventType, meta),
			Metadata:      meta,
			CreatedAt:     ev.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
			ActorUserID:   ev.UserID,
			ActorUserName: ev.ActorUserName,
			ActorEmail:    ev.ActorEmail,
			ActorVia:      metadataString(meta, "via"),
		})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func apiV1ReorderTasks(w http.ResponseWriter, r *http.Request) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}

	var req apiTaskReorderRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	if len(req.TaskIDs) == 0 {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "task_ids is required.")
		return
	}

	var projectFilter *int
	if req.Project != nil {
		projectFilter = parseProjectFilter(*req.Project)
	}

	var guard *domain.ReorderGuard
	if req.MovedTaskID != nil && req.FromStatusID != nil {
		guard = &domain.ReorderGuard{MovedTaskID: *req.MovedTaskID, FromStatusID: *req.FromStatusID}
	}

	if err := domain.ReorderTasks(r.Context(), userID, req.TaskIDs, projectFilter, req.ParentID, req.StatusID, guard); err != nil {
		if errors.Is(err, domain.ErrStaleBoard) {
			utils.APIJSONError(w, http.StatusConflict, "stale_board", "This board is out of date. Refresh to see the latest changes.")
			return
		}
		if errors.Is(err, domain.ErrConflict) {
			utils.APIJSONError(w, http.StatusConflict, "conflict", err.Error())
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			utils.APIJSONError(w, http.StatusForbidden, "forbidden", sharingClientMessage(err, "Forbidden."))
			return
		}
		if errors.Is(err, domain.ErrValidation) {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Task does not belong to user or mismatched project/parent.")
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to reorder tasks.")
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(apiReorderOKResponse{OK: true})
}

// APIV1ProjectsRouter handles /api/v2/projects and /api/v2/projects/{id}[/members|invites|events].
func APIV1ProjectsRouter(w http.ResponseWriter, r *http.Request) {
	sub := utils.ParseAPIV1Subpath(r, "projects")
	if sub == "" {
		switch r.Method {
		case http.MethodGet:
			apiV1ListProjects(w, r)
		case http.MethodPost:
			apiV1CreateProject(w, r)
		default:
			utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		}
		return
	}
	if sub == "reorder" {
		if r.Method != http.MethodPost {
			utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
			return
		}
		apiV1ReorderProjects(w, r)
		return
	}
	if sub == "pins" {
		if r.Method != http.MethodPut {
			utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
			return
		}
		apiV1SetProjectPins(w, r)
		return
	}
	if slug, ok := strings.CutPrefix(sub, "by-slug/"); ok {
		if r.Method != http.MethodGet {
			utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
			return
		}
		apiV1GetProjectBySlug(w, r, slug)
		return
	}
	if handleProjectSubResource(w, r, sub) {
		return
	}
	id, err := strconv.Atoi(sub)
	if err != nil || id <= 0 {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid project id.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		apiV1GetProject(w, r, id)
	case http.MethodPatch:
		apiV1PatchProject(w, r, id)
	case http.MethodDelete:
		apiV1DeleteProject(w, r, id)
	default:
		utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	}
}

// APIV1Projects is kept as an alias for list-only callers/tests.
func APIV1Projects(w http.ResponseWriter, r *http.Request) {
	APIV1ProjectsRouter(w, r)
}

func apiV1ListProjects(w http.ResponseWriter, r *http.Request) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	projects, err := storage.GetAccessibleProjects(userID)
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to list projects.")
		return
	}
	projects = withoutProjects(projects, utils.LocalAgentBlockedProjectIDs(r))
	pins, err := storage.GetProjectPinPositions(userID)
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to list projects.")
		return
	}
	out := make([]apiProjectJSON, 0, len(projects))
	for i := range projects {
		item := projectToAPIJSON(&projects[i])
		if pos, ok := pins[item.ID]; ok {
			item.Pinned = true
			item.PinPosition = &pos
		}
		out = append(out, item)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(out)
}

func apiV1GetProject(w http.ResponseWriter, r *http.Request, projectID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	p, err := storage.GetAccessibleProjectByID(projectID, userID)
	if err != nil {
		utils.APIJSONError(w, http.StatusNotFound, "not_found", "Project not found.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(projectToAPIJSON(p))
}

// apiV1GetProjectBySlug resolves a current or former project slug, so renamed
// slugs keep working. Projects the caller cannot access are reported as not found.
func apiV1GetProjectBySlug(w http.ResponseWriter, r *http.Request, slug string) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	p, err := domain.ProjectBySlug(r.Context(), userID, slug)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Project not found.")
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to look up project.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(projectToAPIJSON(p))
}

func apiV1CreateProject(w http.ResponseWriter, r *http.Request) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiProjectCreateRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	project, err := domain.CreateProjectForUser(r.Context(), userID, domain.CreateProjectInput{
		Name:           req.Name,
		Description:    req.Description,
		OrganizationID: req.OrganizationID,
		ImportMode:     req.OrgImport,
		Members:        orgImportMembersFromAPI(req.OrgImportMembers),
	})
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			utils.APIJSONError(w, http.StatusForbidden, "forbidden", sharingClientMessage(err, "You cannot create a project in that organization."))
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Organization not found.")
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to create project.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(projectStorageToAPIJSON(project, storage.RoleOwner))
}

func apiV1PatchProject(w http.ResponseWriter, r *http.Request, projectID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiProjectPatchRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	if req.OrganizationID != nil && *req.OrganizationID <= 0 {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "organization_id must be a positive id.")
		return
	}
	hasOther := req.Name != nil || req.Description != nil || req.WorkflowMode != nil || req.BacklogName != nil || req.BacklogDescription != nil ||
		req.AutoCreateNextSprint != nil || req.AutoSprintLengthDays.Set || req.AutoSprintLockDaysBefore.Set
	if req.OrganizationID == nil && req.Slug == nil && req.LocalAgentsEnabled == nil && !hasOther {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Nothing to update.")
		return
	}
	auto := &domain.AutoSprintPatch{
		Enabled:        req.AutoCreateNextSprint,
		LengthDays:     req.AutoSprintLengthDays.toPatchInt(false),
		LockDaysBefore: req.AutoSprintLockDaysBefore.toPatchInt(false),
	}
	var project *storage.Project
	var err error
	if hasOther {
		project, err = domain.UpdateProject(r.Context(), userID, projectID, req.Name, req.Description, req.WorkflowMode, req.BacklogName, req.BacklogDescription, auto)
		if err != nil {
			writeProjectPatchError(w, err)
			return
		}
	}
	if req.Slug != nil {
		if _, err = domain.SetProjectSlug(r.Context(), userID, projectID, *req.Slug); err != nil {
			writeProjectPatchError(w, err)
			return
		}
	}
	if req.LocalAgentsEnabled != nil {
		if err = domain.SetProjectLocalAgents(r.Context(), userID, projectID, *req.LocalAgentsEnabled); err != nil {
			writeProjectPatchError(w, err)
			return
		}
	}
	if req.OrganizationID != nil {
		project, err = domain.AttachOrganizationToProject(r.Context(), userID, projectID, domain.CreateProjectInput{
			OrganizationID: req.OrganizationID,
			ImportMode:     req.OrgImport,
			Members:        orgImportMembersFromAPI(req.OrgImportMembers),
		})
		if err != nil {
			writeProjectPatchError(w, err)
			return
		}
	}
	if accessed, accErr := storage.GetAccessibleProjectByID(projectID, userID); accErr == nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(projectToAPIJSON(accessed))
		return
	}
	if project == nil {
		utils.APIJSONError(w, http.StatusNotFound, "not_found", "Project not found.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(projectStorageToAPIJSON(project, storage.RoleOwner))
}

func writeProjectPatchError(w http.ResponseWriter, err error) {
	if errors.Is(err, domain.ErrValidation) {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if errors.Is(err, domain.ErrForbidden) {
		utils.APIJSONError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	if errors.Is(err, domain.ErrNotFound) {
		utils.APIJSONError(w, http.StatusNotFound, "not_found", err.Error())
		return
	}
	if errors.Is(err, domain.ErrConflict) {
		utils.APIJSONError(w, http.StatusConflict, "conflict", err.Error())
		return
	}
	utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to update project.")
}

func apiV1ReorderProjects(w http.ResponseWriter, r *http.Request) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiProjectReorderRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	if err := domain.ReorderProjectsForUser(r.Context(), userID, req.ProjectIDs); err != nil {
		if errors.Is(err, domain.ErrValidation) {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to reorder projects.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(apiReorderOKResponse{OK: true})
}

// apiV1SetProjectPins replaces the caller's pinned sidebar projects (PUT /api/v2/projects/pins).
func apiV1SetProjectPins(w http.ResponseWriter, r *http.Request) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiProjectPinsRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	if req.ProjectIDs == nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "project_ids is required.")
		return
	}
	ids := *req.ProjectIDs
	if err := domain.SetProjectPinsForUser(r.Context(), userID, ids); err != nil {
		if errors.Is(err, domain.ErrValidation) {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Project not found.")
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to save pinned projects.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(apiProjectPinsResponse{ProjectIDs: ids})
}

func apiV1DeleteProject(w http.ResponseWriter, r *http.Request, projectID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	if err := domain.DeleteProject(r.Context(), userID, projectID); err != nil {
		if errors.Is(err, domain.ErrForbidden) {
			utils.APIJSONError(w, http.StatusForbidden, "forbidden", "Only the owner can delete this project.")
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Project not found.")
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to delete project.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// APIV1TagsRouter handles /api/v2/tags and /api/v2/tags/{id}.
func APIV1TagsRouter(w http.ResponseWriter, r *http.Request) {
	sub := utils.ParseAPIV1Subpath(r, "tags")
	if sub == "" {
		switch r.Method {
		case http.MethodGet:
			apiV1ListTags(w, r)
		case http.MethodPost:
			apiV1CreateTag(w, r)
		default:
			utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		}
		return
	}
	parts := strings.Split(sub, "/")
	id, err := strconv.Atoi(parts[0])
	if err != nil || id <= 0 {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid tag id.")
		return
	}
	if len(parts) == 2 && parts[1] == "usage" {
		if r.Method != http.MethodGet {
			utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
			return
		}
		apiV1TagUsage(w, r, id)
		return
	}
	if len(parts) != 1 {
		utils.APIJSONError(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	switch r.Method {
	case http.MethodPatch:
		apiV1PatchTag(w, r, id)
	case http.MethodDelete:
		apiV1DeleteTag(w, r, id)
	default:
		utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	}
}

func apiV1ListTags(w http.ResponseWriter, r *http.Request) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var projectID *int
	if raw := strings.TrimSpace(r.URL.Query().Get("project_id")); raw != "" {
		pid, err := strconv.Atoi(raw)
		if err != nil || pid < 0 {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid project_id.")
			return
		}
		projectID = &pid
	}
	tags, err := domain.ListTags(r.Context(), userID, projectID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Project not found.")
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to list tags.")
		return
	}
	blocked := utils.LocalAgentBlockedProjectIDs(r)
	out := make([]apiTagJSON, 0, len(tags))
	for _, t := range tags {
		if t.ProjectID != nil && slices.Contains(blocked, *t.ProjectID) {
			continue
		}
		out = append(out, tagToAPIJSON(t))
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(out)
}

func apiV1CreateTag(w http.ResponseWriter, r *http.Request) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiTagCreateRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	tag, err := domain.CreateTag(r.Context(), userID, req.Name, req.ProjectID)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			utils.APIJSONError(w, http.StatusForbidden, "forbidden", "Not authorized to manage tags.")
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Project not found.")
			return
		}
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(tagToAPIJSON(*tag))
}

func apiV1PatchTag(w http.ResponseWriter, r *http.Request, tagID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiTagPatchRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	if req.Name == nil && req.Color == nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "name or color is required.")
		return
	}
	tag, err := domain.UpdateTag(r.Context(), userID, tagID, req.Name, req.Color)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			utils.APIJSONError(w, http.StatusForbidden, "forbidden", "Not authorized to manage tags.")
			return
		}
		if errors.Is(err, domain.ErrNotFound) {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Tag not found.")
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to update tag.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(tagToAPIJSON(*tag))
}

func apiV1DeleteTag(w http.ResponseWriter, r *http.Request, tagID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	if err := domain.DeleteTag(r.Context(), userID, tagID); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Tag not found.")
			return
		}
		if errors.Is(err, domain.ErrForbidden) {
			utils.APIJSONError(w, http.StatusForbidden, "forbidden", "Not authorized to manage tags.")
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to delete tag.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func apiV1TagUsage(w http.ResponseWriter, r *http.Request, tagID int) {
	userID, ok := apiUserFromRequest(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	count, err := domain.TagUsageCount(r.Context(), userID, tagID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Tag not found.")
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to load tag usage.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]int{"task_count": count})
}

// optionalFloat distinguishes omitted / null / value for JSON patch fields.
type optionalFloat struct {
	Set   bool
	Null  bool
	Value float64
}

func (o *optionalFloat) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Null = true
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}

func (o optionalFloat) toPatchFloat() **float64 {
	if !o.Set {
		return nil
	}
	if o.Null {
		var clear *float64
		return &clear
	}
	v := o.Value
	ptr := &v
	return &ptr
}
