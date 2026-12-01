package domain

import (
	"context"
	"errors"
	"slices"
	"testing"

	"GoTodo/internal/storage"
)

// localAgentProject makes a project owned by user 1 with user 2 as an editor (a
// role that has PermLocalAgentsUse) and user 3 as a viewer (one that doesn't).
func localAgentProject(t *testing.T, name string) int {
	t.Helper()
	pid := sharedProject(t, name)
	if err := upsertTestMember(t, pid, 3, testRoleViewer); err != nil {
		t.Fatalf("add viewer: %v", err)
	}
	return pid
}

func TestLocalAgentProjectAccessFollowsSwitchAndRole(t *testing.T) {
	ctx := context.Background()
	pid := localAgentProject(t, "Local agent switch")

	allowed := func(userID int) bool { return storage.LocalAgentProjectAllowed(pid, userID) }
	blocked := func(userID int) bool {
		ids, err := storage.LocalAgentBlockedProjectIDs(userID)
		if err != nil {
			t.Fatalf("blocked for %d: %v", userID, err)
		}
		return slices.Contains(ids, pid)
	}

	// New projects allow local agents for roles that have the permission.
	p, err := storage.GetAccessibleProjectByID(pid, 1)
	if err != nil || !p.LocalAgentsEnabled {
		t.Fatalf("new project: %+v %v", p, err)
	}
	if !allowed(1) || !allowed(2) || blocked(1) || blocked(2) {
		t.Fatal("owner and editor should be allowed by default")
	}
	// The viewer role lacks the permission, so its holder is blocked even with the switch on.
	if allowed(3) || !blocked(3) {
		t.Fatal("viewer should be blocked by role")
	}
	// Not a member: never allowed, and not listed (it can't be seen at all).
	if storage.LocalAgentProjectAllowed(pid, 99) {
		t.Fatal("non-member allowed")
	}

	// Only managers can flip the switch.
	if err := SetProjectLocalAgents(ctx, 2, pid, false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("editor turning off: err=%v, want forbidden", err)
	}
	if err := SetProjectLocalAgents(ctx, 99, pid, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-member turning off: err=%v, want not found", err)
	}
	if err := SetProjectLocalAgents(ctx, 1, pid, false); err != nil {
		t.Fatalf("owner turning off: %v", err)
	}
	// Off means off for everyone, the owner included.
	if allowed(1) || allowed(2) || !blocked(1) || !blocked(2) {
		t.Fatal("switch off should block every member")
	}
	// Setting the same value again changes nothing and logs nothing new.
	if err := SetProjectLocalAgents(ctx, 1, pid, false); err != nil {
		t.Fatal(err)
	}
	if err := SetProjectLocalAgents(ctx, 1, pid, true); err != nil {
		t.Fatal(err)
	}
	if !allowed(2) {
		t.Fatal("switch back on should allow the editor again")
	}

	events, err := storage.GetProjectEvents(pid, 20)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range events {
		if e.EventType == "local_agents_enabled" || e.EventType == "local_agents_disabled" {
			got = append(got, e.EventType)
		}
	}
	if want := []string{"local_agents_enabled", "local_agents_disabled"}; !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v (newest first)", got, want)
	}
}

func TestLocalAgentKeyCannotTargetBlockedProject(t *testing.T) {
	ctx := context.Background()
	pid := localAgentProject(t, "Local agent key blocked")

	// The viewer's role keeps their agent out.
	if _, _, err := CreateLocalAgentKey(3, CreateLocalAgentKeyInput{Name: "viewer laptop", ProjectID: &pid}); !errors.Is(err, ErrValidation) {
		t.Fatalf("viewer key: err=%v, want validation", err)
	}

	// The editor's key works until the project turns local agents off.
	plaintext, _, err := CreateLocalAgentKey(2, CreateLocalAgentKeyInput{Name: "editor laptop", ProjectID: &pid})
	if err != nil {
		t.Fatalf("editor key: %v", err)
	}
	if err := SetProjectLocalAgents(ctx, 1, pid, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CreateLocalAgentKey(2, CreateLocalAgentKeyInput{Name: "editor laptop 2", ProjectID: &pid}); !errors.Is(err, ErrValidation) {
		t.Fatalf("key for a switched-off project: err=%v, want validation", err)
	}
	// The existing key still resolves; requests are refused per call, so turning
	// the switch back on brings it back without a new key.
	p, err := storage.LookupAPIKey(plaintext)
	if err != nil || p.LimitProjectID != pid {
		t.Fatalf("lookup: %+v %v", p, err)
	}
	if storage.LocalAgentProjectAllowed(p.LimitProjectID, p.UserID) {
		t.Fatal("key's project should refuse it while switched off")
	}
	// A key for all projects is still fine to make.
	if _, _, err := CreateLocalAgentKey(2, CreateLocalAgentKeyInput{Name: "editor all"}); err != nil {
		t.Fatalf("all-projects key: %v", err)
	}
}

func TestMigrateGrantLocalAgentsUseRunsOnce(t *testing.T) {
	// Roles that existed when the grant ran have the permission.
	if !storage.HasProjectPerm(0, storage.RoleOwner, storage.PermLocalAgentsUse) {
		t.Fatal("owner lacks local_agents:use")
	}
	if ok, err := storage.RoleHasPermission("user", storage.PermLocalAgentsUse); err != nil || !ok {
		t.Fatalf("site role user: has=%v err=%v, want local_agents:use from the grant", ok, err)
	}

	// A role made without it afterwards (or that a manager took it off) keeps
	// that choice when the migration runs again.
	pid := localAgentProject(t, "Local agent grant once")
	def, err := storage.CreateProjectRoleDef(&pid, "no-agents", "No agents", "", []string{storage.PermTasksEdit}, false, 20)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := storage.MigrateGrantLocalAgentsUse(); err != nil {
			t.Fatalf("rerun %d: %v", i+1, err)
		}
		if err := storage.MigrateProjectsAddLocalAgents(); err != nil {
			t.Fatalf("column rerun %d: %v", i+1, err)
		}
	}
	if storage.HasProjectPerm(pid, def.Slug, storage.PermLocalAgentsUse) {
		t.Fatal("rerunning the grant re-added local_agents:use")
	}
}

// Each change that can move a project in or out of a user's agent reach clears the
// cache on this instance, so the next request sees it without waiting for the TTL.
func TestLocalAgentAccessCacheFollowsChanges(t *testing.T) {
	ctx := context.Background()
	pid := localAgentProject(t, "Local agent cache")
	cached := func(userID int) bool {
		t.Helper()
		a, err := storage.CachedLocalAgentAccess(userID)
		if err != nil {
			t.Fatalf("cached access for %d: %v", userID, err)
		}
		return a.Allowed(pid)
	}

	if !cached(2) {
		t.Fatal("editor should start allowed")
	}

	// The project switch.
	if err := SetProjectLocalAgents(ctx, 1, pid, false); err != nil {
		t.Fatal(err)
	}
	if cached(2) {
		t.Fatal("switch off not seen")
	}
	if err := SetProjectLocalAgents(ctx, 1, pid, true); err != nil {
		t.Fatal(err)
	}
	if !cached(2) {
		t.Fatal("switch on not seen")
	}

	// Taking the permission off the editor's role.
	def := storage.ResolveRoleDef(pid, testRoleEditor)
	if def == nil || def.ID == 0 {
		t.Fatalf("editor role: %+v", def)
	}
	without := slices.DeleteFunc(slices.Clone(def.Permissions), func(p string) bool { return p == storage.PermLocalAgentsUse })
	if _, err := storage.UpdateProjectRoleDef(def.ID, nil, nil, &without, nil); err != nil {
		t.Fatal(err)
	}
	if cached(2) {
		t.Fatal("role permission removal not seen")
	}
	restored := def.Permissions
	if _, err := storage.UpdateProjectRoleDef(def.ID, nil, nil, &restored, nil); err != nil {
		t.Fatal(err)
	}
	if !cached(2) {
		t.Fatal("role permission restore not seen")
	}

	// Moving the member to a role without it, then removing them.
	if err := upsertTestMember(t, pid, 2, testRoleViewer); err != nil {
		t.Fatal(err)
	}
	if cached(2) {
		t.Fatal("role change not seen")
	}
	if err := upsertTestMember(t, pid, 2, testRoleEditor); err != nil {
		t.Fatal(err)
	}
	if !cached(2) {
		t.Fatal("role change back not seen")
	}
	if err := storage.RemoveProjectMember(pid, 2); err != nil {
		t.Fatal(err)
	}
	if cached(2) {
		t.Fatal("removal not seen")
	}
}
