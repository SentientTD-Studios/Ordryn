package domain

import (
	"context"
	"errors"
	"testing"

	"GoTodo/internal/storage"
)

// hiringManager creates an account whose site role holds only users:manage:
// enough to create and offboard anyone, but no project or role powers.
func hiringManager(t *testing.T, owner int, name string) int {
	t.Helper()
	role, err := storage.CreateSiteRole("Hiring "+name, []string{storage.SitePermUsersManage})
	if err != nil {
		t.Fatal(err)
	}
	return createCompanyAccount(t, owner, name, role.ID)
}

func TestPeopleManagerCannotGrantRoleBeyondTheirOwn(t *testing.T) {
	ctx := context.Background()
	owner := setupCompanySite(t, "gotodo_people_role_subset_test")
	hr := hiringManager(t, owner, "hrlead")
	manager := siteRoleIDByName(t, "Manager")
	reader := siteRoleIDByName(t, "Reader")

	if _, err := CreateAccountForUser(ctx, hr, CreateAccountInput{
		FirstName: "A", LastName: "B", Email: "escalate@example.com", UserName: "escalate", SiteRoleID: manager,
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("grant Manager: err=%v want forbidden", err)
	}
	if _, err := CreateAccountForUser(ctx, hr, CreateAccountInput{
		FirstName: "A", LastName: "B", Email: "reader@example.com", UserName: "reader1", SiteRoleID: reader,
	}); err != nil {
		t.Fatalf("grant Reader: %v", err)
	}

	access, err := PeopleAccessFor(hr)
	if err != nil {
		t.Fatal(err)
	}
	_, roles, err := PeopleFormOptions(hr, access)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range roles {
		if r.ID == manager {
			t.Fatal("form options offer a role the actor doesn't hold")
		}
	}
}

func TestOffboardByPeopleManagerSkipsProjectsTheyDontManage(t *testing.T) {
	ctx := context.Background()
	owner := setupCompanySite(t, "gotodo_offboard_scope_test")
	hr := hiringManager(t, owner, "hrlead")
	leaving := createCompanyAccount(t, owner, "leaving", siteRoleIDByName(t, "Manager"))
	successor := createCompanyAccount(t, owner, "successor", 0)

	proj, err := CreateProject(ctx, leaving, "Private board", "")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := OffboardAccountForUser(ctx, hr, leaving, OffboardInput{
		SuccessorID: hr, TransferProjects: true,
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("self as successor: err=%v want forbidden", err)
	}
	if storage.IsUserBannedByID(leaving) {
		t.Fatal("a refused offboard must not deactivate")
	}

	res, err := OffboardAccountForUser(ctx, hr, leaving, OffboardInput{
		SuccessorID: successor, TransferProjects: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.ProjectsTransferred != 0 || res.ProjectsSkipped != 1 {
		t.Fatalf("result: %+v, want 0 transferred and 1 skipped", res)
	}
	if _, err := storage.GetAccessibleProjectByID(proj.ID, successor); err == nil {
		t.Fatal("successor got a project the actor couldn't manage")
	}
}

func TestOffboardRejectsDeactivatedSuccessor(t *testing.T) {
	ctx := context.Background()
	owner := setupCompanySite(t, "gotodo_offboard_successor_test")
	leaving := createCompanyAccount(t, owner, "leaving", 0)
	gone := createCompanyAccount(t, owner, "gone", 0)
	if _, err := OffboardAccountForUser(ctx, owner, gone, OffboardInput{}); err != nil {
		t.Fatal(err)
	}
	if _, err := OffboardAccountForUser(ctx, owner, leaving, OffboardInput{
		SuccessorID: gone, TransferProjects: true,
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("deactivated successor: err=%v want validation", err)
	}
}

// gatedBoard is a kanban project with an "In QA" column only QA may enter or
// leave, and a developer who can otherwise edit, delete and move tasks.
type gatedBoard struct {
	pid, owner, dev, qaStatus int
}

func setupGatedBoard(t *testing.T, name string) gatedBoard {
	t.Helper()
	ctx := context.Background()
	b := gatedBoard{owner: 1, dev: 2}
	proj, err := CreateProject(ctx, b.owner, name, "")
	if err != nil {
		t.Fatal(err)
	}
	b.pid = proj.ID
	if _, err := SetProjectWorkflowMode(ctx, b.owner, b.pid, storage.WorkflowKanban); err != nil {
		t.Fatal(err)
	}
	if err := upsertTestMember(t, b.pid, b.dev, testRoleDeveloper); err != nil {
		t.Fatal(err)
	}
	ensureTestProjectRole(t, b.pid, testRoleQA)
	inQA, err := CreateProjectStatusForUser(ctx, b.owner, b.pid, CreateProjectStatusInput{Name: "In QA"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateStatusGatesForUser(ctx, b.owner, b.pid, inQA.ID, []string{testRoleQA}, []string{testRoleQA}); err != nil {
		t.Fatal(err)
	}
	b.qaStatus = inQA.ID
	return b
}

func TestCreateIntoGatedStatusIsRefusedBeforeInsert(t *testing.T) {
	ctx := context.Background()
	b := setupGatedBoard(t, "Gate on create")
	before := countProjectTasks(t, b.pid)
	sid := b.qaStatus
	if _, err := CreateTask(ctx, b.dev, CreateTaskInput{Title: "Skip QA", ProjectID: &b.pid, StatusID: &sid}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("create into gated status: err=%v want forbidden", err)
	}
	if after := countProjectTasks(t, b.pid); after != before {
		t.Fatalf("a refused create left a task behind: %d -> %d", before, after)
	}
}

func TestCompletingOutOfGatedStatusLeavesTaskUnchanged(t *testing.T) {
	ctx := context.Background()
	b := setupGatedBoard(t, "Gate on complete")
	sid := b.qaStatus
	taskID, err := CreateTask(ctx, b.owner, CreateTaskInput{Title: "In review", ProjectID: &b.pid, StatusID: &sid})
	if err != nil {
		t.Fatal(err)
	}
	done := true
	if _, err := UpdateTask(ctx, b.dev, taskID, UpdateTaskInput{Completed: &done}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("complete out of gated status: err=%v want forbidden", err)
	}
	var completed bool
	pool, err := storage.OpenDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer storage.CloseDatabase(pool)
	if err := pool.QueryRow(ctx, `SELECT completed FROM tasks WHERE id = $1`, taskID).Scan(&completed); err != nil {
		t.Fatal(err)
	}
	if completed {
		t.Fatal("refused status move still saved completed = true")
	}
}

func TestReparentOnDeleteCannotMoveSubtasksAcrossProjects(t *testing.T) {
	ctx := context.Background()
	owner, dev := 1, 2
	a, err := CreateProject(ctx, owner, "Reparent source", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := CreateProject(ctx, owner, "Reparent target", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, pid := range []int{a.ID, other.ID} {
		if err := upsertTestMember(t, pid, dev, testRoleDeveloper); err != nil {
			t.Fatal(err)
		}
	}
	parent := mustCreateTask(t, owner, CreateTaskInput{Title: "Parent", ProjectID: &a.ID})
	mustCreateTask(t, owner, CreateTaskInput{Title: "Child", ParentID: &parent})
	target := mustCreateTask(t, owner, CreateTaskInput{Title: "Elsewhere", ProjectID: &other.ID})

	if err := ReparentChildren(ctx, dev, parent, &target); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-project reparent by developer: err=%v want forbidden", err)
	}
	if err := ReparentChildren(ctx, owner, parent, &target); err != nil {
		t.Fatalf("cross-project reparent by owner: %v", err)
	}
}

func TestBlockingLinkNeedsEditOnTheOtherTask(t *testing.T) {
	ctx := context.Background()
	owner, dev := 1, 2
	mine, err := CreateProject(ctx, owner, "Link mine", "")
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := CreateProject(ctx, owner, "Link theirs", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := upsertTestMember(t, mine.ID, dev, testRoleDeveloper); err != nil {
		t.Fatal(err)
	}
	if err := upsertTestMember(t, theirs.ID, dev, testRoleViewer); err != nil {
		t.Fatal(err)
	}
	a := mustCreateTask(t, owner, CreateTaskInput{Title: "Mine", ProjectID: &mine.ID})
	b := mustCreateTask(t, owner, CreateTaskInput{Title: "Theirs", ProjectID: &theirs.ID})

	if _, err := AddTaskLink(ctx, dev, a, b, LinkKindBlocks); !errors.Is(err, ErrForbidden) {
		t.Fatalf("block a read-only task: err=%v want forbidden", err)
	}
	if _, err := AddTaskLink(ctx, dev, a, b, LinkKindRelates); err != nil {
		t.Fatalf("relates link to a readable task: %v", err)
	}
}

func TestMFAStepAndRecoveryCodeAreSingleUse(t *testing.T) {
	ctx := context.Background()
	owner := setupCompanySite(t, "gotodo_mfa_single_use_test")
	uid := createCompanyAccount(t, owner, "mfa", 0)

	if err := storage.UpdateMFALastStep(uid, 1000); err != nil {
		t.Fatal(err)
	}
	if err := storage.UpdateMFALastStep(uid, 1000); !errors.Is(err, storage.ErrMFACodeAlreadyUsed) {
		t.Fatalf("same step twice: err=%v want already used", err)
	}
	if err := storage.UpdateMFALastStep(uid, 999); !errors.Is(err, storage.ErrMFACodeAlreadyUsed) {
		t.Fatalf("older step: err=%v want already used", err)
	}

	pool, err := storage.OpenDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer storage.CloseDatabase(pool)
	var codeID int
	if err := pool.QueryRow(ctx,
		`INSERT INTO user_mfa_recovery_codes (user_id, code_hash) VALUES ($1, 'x') RETURNING id`, uid).Scan(&codeID); err != nil {
		t.Fatal(err)
	}
	if err := storage.MarkRecoveryCodeUsed(codeID); err != nil {
		t.Fatal(err)
	}
	if err := storage.MarkRecoveryCodeUsed(codeID); !errors.Is(err, storage.ErrMFACodeAlreadyUsed) {
		t.Fatalf("recovery code twice: err=%v want already used", err)
	}
}

func countProjectTasks(t *testing.T, projectID int) int {
	t.Helper()
	pool, err := storage.OpenDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer storage.CloseDatabase(pool)
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM tasks WHERE project_id = $1`, projectID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCallbackTokenScope(t *testing.T) {
	ctx := context.Background()
	const ext = "security-review-ext"
	owner, member := 1, 2
	proj, err := CreateProject(ctx, owner, "Callback scope", "")
	if err != nil {
		t.Fatal(err)
	}
	projTask := mustCreateTask(t, owner, CreateTaskInput{Title: "Project task", ProjectID: &proj.ID})
	ownerPersonal := mustCreateTask(t, owner, CreateTaskInput{Title: "Owner's own"})
	memberPersonal := mustCreateTask(t, member, CreateTaskInput{Title: "Member's own"})

	site := &storage.ExtensionCallbackToken{ExtensionID: ext}
	if _, err := callbackTaskSnapshot(projTask, site); !errors.Is(err, ErrForbidden) {
		t.Fatalf("site token: err=%v want forbidden", err)
	}

	personal := &storage.ExtensionCallbackToken{ExtensionID: ext, UserID: member}
	if _, err := callbackTaskSnapshot(memberPersonal, personal); !errors.Is(err, ErrForbidden) {
		t.Fatalf("personal token with destination off: err=%v want forbidden", err)
	}
	if err := storage.UpsertExtensionMemberSettings(ext, 0, member, storage.ExtensionMemberSettings{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := callbackTaskSnapshot(memberPersonal, personal); err != nil {
		t.Fatalf("personal token on own task: %v", err)
	}
	if _, err := callbackTaskSnapshot(ownerPersonal, personal); !errors.Is(err, ErrNotFound) {
		t.Fatalf("personal token on someone else's task: err=%v want not found", err)
	}
	if _, err := callbackTaskSnapshot(projTask, personal); !errors.Is(err, ErrNotFound) {
		t.Fatalf("personal token on a project task: err=%v want not found", err)
	}
}

func TestGitHubWebhookStaysInItsProject(t *testing.T) {
	a := setupGitHubWebhookFixture(t, "scope-a")
	b := setupGitHubWebhookFixture(t, "scope-b")

	// a's repo and secret, but b's issue id: must not touch b's task.
	if err := ApplyGitHubIssueWebhookState(context.Background(), a.owner, a.repo, b.issueID, b.issueNumber,
		"closed", "Hijacked", "https://github.com/"+a.owner+"/"+a.repo+"/issues/1", a.secret); err != nil {
		t.Fatal(err)
	}
	issue, err := storage.GetTaskGitHubIssueByIssueID(b.issueID)
	if err != nil || issue == nil {
		t.Fatalf("load b's issue: %v", err)
	}
	if issue.IssueState != "open" || issue.IssueTitle == "Hijacked" {
		t.Fatalf("another project's webhook changed b's issue: %+v", issue)
	}

	// A link outside the repo is not stored as the issue URL.
	if err := ApplyGitHubIssueWebhookState(context.Background(), a.owner, a.repo, a.issueID, a.issueNumber,
		"open", "Renamed", "https://evil.example/phish", a.secret); err != nil {
		t.Fatal(err)
	}
	issue, err = storage.GetTaskGitHubIssueByIssueID(a.issueID)
	if err != nil || issue == nil {
		t.Fatalf("load a's issue: %v", err)
	}
	if issue.IssueURL == "https://evil.example/phish" {
		t.Fatal("webhook stored an off-repo issue URL")
	}
}

func TestMoveIntoGatedStatusOfAnotherProjectIsRefusedBeforeWrite(t *testing.T) {
	ctx := context.Background()
	b := setupGatedBoard(t, "Gate on move")
	// The developer owns the source project, so they may move tasks out of it.
	src, err := CreateProject(ctx, b.dev, "Move source", "")
	if err != nil {
		t.Fatal(err)
	}
	taskID := mustCreateTask(t, b.dev, CreateTaskInput{Title: "Moving", ProjectID: &src.ID})

	target := b.pid
	targetPtr := &target
	sid := b.qaStatus
	sidPtr := &sid
	if _, err := UpdateTask(ctx, b.dev, taskID, UpdateTaskInput{ProjectID: &targetPtr, StatusID: &sidPtr}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("move into gated status: err=%v want forbidden", err)
	}
	_, projectID, err := storage.TaskOwnerAndProject(taskID)
	if err != nil {
		t.Fatal(err)
	}
	if projectID != src.ID {
		t.Fatalf("refused move still moved the task to project %d", projectID)
	}
}
