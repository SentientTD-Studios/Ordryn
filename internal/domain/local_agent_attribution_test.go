package domain

import (
	"context"
	"strings"
	"testing"

	"GoTodo/internal/actorctx"
	"GoTodo/internal/hooks"
	"GoTodo/internal/live"
	"GoTodo/internal/storage"
)

// eventsVia maps each history event type on taskID to its "via" mark.
func eventsVia(t *testing.T, taskID int) map[string]string {
	t.Helper()
	evs, err := storage.GetEventsForTask(taskID, 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range evs {
		via, _ := e.Metadata["via"].(string)
		if _, seen := out[e.EventType]; !seen { // newest first
			out[e.EventType] = via
		}
	}
	return out
}

// notificationVia returns the actor_via of userID's newest notification whose
// title starts with prefix, and whether there is one.
func notificationVia(t *testing.T, userID, taskID int, prefix string) (string, bool) {
	t.Helper()
	list, _, err := storage.ListUserNotifications(userID, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range list {
		if n.TaskID == taskID && strings.HasPrefix(n.Title, prefix) {
			return n.ActorVia, true
		}
	}
	return "", false
}

func TestLocalAgentActionsAreMarkedViaAgent(t *testing.T) {
	ctx := context.Background()
	pid := localAgentProject(t, "Via agent")
	if _, err := SetProjectWorkflowMode(ctx, 1, pid, storage.WorkflowKanban); err != nil {
		t.Fatalf("kanban: %v", err)
	}
	_, key, err := CreateLocalAgentKey(2, CreateLocalAgentKeyInput{Name: "via test", Scopes: []string{"tasks:read", "tasks:write", "comments:write"}})
	if err != nil {
		t.Fatal(err)
	}
	agent := actorctx.WithLocalAgent(ctx, key.ID)

	var seen []hooks.Event
	stop := live.ListenHooks(func(ev hooks.Event) { seen = append(seen, ev) })
	t.Cleanup(stop)
	// hookVia is the via of the first (or last) outbound event of type typ.
	hookVia := func(typ string, last bool) string {
		via, found := "", false
		for _, ev := range seen {
			if ev.Type == typ && (last || !found) {
				via, found = ev.ActorVia, true
			}
		}
		if !found {
			t.Fatalf("no %s event", typ)
		}
		return via
	}

	// Creating a task.
	taskID, err := CreateTask(agent, 2, CreateTaskInput{Title: "Agent made this", ProjectID: &pid})
	if err != nil {
		t.Fatal(err)
	}
	if via, ok := notificationVia(t, 1, taskID, "New task"); !ok || via != storage.NotificationViaLocalAgent {
		t.Fatalf("task created notification: via=%q found=%v", via, ok)
	}

	// Commenting: the post, the inbox, and the outbound event all say so.
	c, err := AddCommentForUser(agent, 2, taskID, "Done, see the branch.")
	if err != nil {
		t.Fatal(err)
	}
	if c.Via != actorctx.ViaLocalAgent || c.UserID != 2 || c.AuthorIsAgent {
		t.Fatalf("comment = via %q user %d agent %v", c.Via, c.UserID, c.AuthorIsAgent)
	}
	if via, ok := notificationVia(t, 1, taskID, "New comment"); !ok || via != storage.NotificationViaLocalAgent {
		t.Fatalf("comment notification: via=%q found=%v", via, ok)
	}
	// The same person commenting themselves is not marked.
	own, err := AddCommentForUser(ctx, 2, taskID, "Thanks, agent.")
	if err != nil {
		t.Fatal(err)
	}
	listed, err := storage.ListTaskComments(taskID)
	if err != nil {
		t.Fatal(err)
	}
	for _, lc := range listed {
		want := ""
		if lc.ID == c.ID {
			want = actorctx.ViaLocalAgent
		}
		if lc.Via != want {
			t.Errorf("listed comment %d via=%q want %q", lc.ID, lc.Via, want)
		}
	}
	if own.Via != "" {
		t.Fatalf("own comment marked %q", own.Via)
	}
	if via, ok := notificationVia(t, 1, taskID, "New comment"); !ok || via != "" {
		t.Fatalf("own comment notification: via=%q found=%v", via, ok)
	}

	// Editing, claiming, and asking for review.
	title := "Agent renamed this"
	if _, err := UpdateTask(agent, 2, taskID, UpdateTaskInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if err := ClaimTaskForUser(agent, 2, taskID, ClaimOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := SetTaskReviewerForUser(agent, 2, taskID, 1, ""); err != nil {
		t.Fatal(err)
	}
	if via, ok := notificationVia(t, 1, taskID, "Review requested"); !ok || via != storage.NotificationViaLocalAgent {
		t.Fatalf("review notification: via=%q found=%v", via, ok)
	}

	done := true
	if _, err := UpdateTask(agent, 2, taskID, UpdateTaskInput{Completed: &done}); err != nil {
		t.Fatal(err)
	}

	ev := eventsVia(t, taskID)
	for _, typ := range []string{"created", "title_changed", "claimed", "reviewer_set", "completed"} {
		if ev[typ] != actorctx.ViaLocalAgent {
			t.Errorf("history %s via=%q, want local_agent (all: %v)", typ, ev[typ], ev)
		}
	}
	for _, typ := range []string{live.TypeTaskCreated, live.TypeTaskCommented, live.TypeTaskUpdated, live.TypeTaskClaimed, live.TypeTaskCompleted} {
		if via := hookVia(typ, false); via != hooks.ActorViaLocalAgent {
			t.Errorf("hook %s via=%q, want local_agent", typ, via)
		}
	}
	if via := hookVia(live.TypeTaskCommented, true); via != "" {
		t.Errorf("person's own comment hook marked %q", via)
	}

	// The person's own edit afterwards is plain.
	title = "Person renamed this"
	if _, err := UpdateTask(ctx, 2, taskID, UpdateTaskInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if via := eventsVia(t, taskID)["title_changed"]; via != "" {
		t.Fatalf("person's own edit marked %q", via)
	}
	if via := hookVia(live.TypeTaskUpdated, true); via != "" {
		t.Fatalf("person's own edit hook marked %q", via)
	}
}

func TestNotificationEmailSaysViaAgent(t *testing.T) {
	items := []storage.PendingNotificationEmail{
		{Title: "New comment on Ship", ActorName: "Ada", ActorVia: storage.NotificationViaLocalAgent},
		{Title: "New comment on Ship", ActorName: "Bob"},
	}
	_, body := composeNotificationEmail("Ordryn", storage.EmailModeInstant, items, "")
	if !strings.Contains(body, "By: Ada (via AI agent)") || !strings.Contains(body, "By: Bob\n") {
		t.Fatalf("email body:\n%s", body)
	}
}
