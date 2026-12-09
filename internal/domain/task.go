package domain

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"GoTodo/internal/hooks"
	"GoTodo/internal/live"
	"GoTodo/internal/storage"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxDescriptionLength returns the site-configured limit for task
// descriptions, in characters.
func MaxDescriptionLength() int {
	return storage.GetTaskTextLimits().Description
}

// validateDescriptionLength enforces max in characters (not bytes) so
// multi-byte text gets the same allowance the UI shows.
func validateDescriptionLength(description string, max int) error {
	if utf8.RuneCountInString(description) > max {
		return fmt.Errorf("%w: description must be %d characters or less", ErrValidation, max)
	}
	return nil
}

// CreateTaskInput is the shared create payload for HTMX and /api/v2.
type CreateTaskInput struct {
	Title       string
	Description string
	DueDate     string
	// StartDate is YYYY-MM-DD or "" for none; it must not be after DueDate.
	StartDate string
	// ProjectID: nil = omit column (no project); &0 = no project; &n = assign project n.
	// Ignored when ParentID is set (project is copied from parent).
	ProjectID *int
	// ParentID: nil = root; &n = nest under root task n.
	ParentID      *int
	Priority      int
	Completed     bool
	TagIDs        []int
	StatusID      *int
	EstimateHours *float64
	// Refinement: nil = project default; "" = unset; otherwise a storage.Refinement* state.
	Refinement *string
	SprintID   *int
	Fields     map[string]json.RawMessage
	// AfterInsert, if set, runs once the task is saved and before anyone is
	// told about it (events, notifications, extensions). If it fails, the new
	// task is removed and CreateTask returns the error.
	AfterInsert func(taskID int) error
}

// runAfterInsert calls in.AfterInsert, removing the task if it fails.
func runAfterInsert(ctx context.Context, pool *pgxpool.Pool, taskID int, in CreateTaskInput) error {
	if in.AfterInsert == nil {
		return nil
	}
	if err := in.AfterInsert(taskID); err != nil {
		_, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM tasks WHERE id = $1`, taskID)
		return err
	}
	return nil
}

// UpdateTaskInput is a partial update. Nil pointer fields are left unchanged.
type UpdateTaskInput struct {
	Title       *string
	Description *string
	DueDate     *string
	ClearDue    bool
	// StartDate: nil = leave; "" = clear; YYYY-MM-DD = set.
	StartDate *string
	// ProjectID: nil = leave; non-nil with *nil or 0 = clear; non-nil with id = set.
	ProjectID **int
	// ParentID: nil = leave; non-nil with *nil or 0 = promote to root; non-nil with id = nest.
	ParentID  **int
	Priority  *int
	Completed *bool
	TagIDs    *[]int
	// StatusID: nil = leave; non-nil with *nil or 0 = reject on kanban; non-nil with id = set.
	StatusID **int
	// EstimateHours: nil = leave; non-nil with *nil = clear; non-nil with value = set (quarter hours).
	EstimateHours **float64
	// Refinement: nil = leave; "" = clear; otherwise a storage.Refinement* state.
	Refinement *string
	// SprintID: nil = leave; non-nil with *nil or 0 = clear; non-nil with id = set.
	SprintID **int
	// Fields: nil = leave; non-nil map merges (JSON null clears a key).
	Fields map[string]json.RawMessage
	// ExpectedVersion: nil = no check; otherwise the tasks.version the caller
	// edited from. If the task has changed since, nothing is written and
	// UpdateTask returns ErrStaleTask.
	ExpectedVersion *int
}

// ErrStaleTask is the conflict returned when a task changed after the caller
// loaded it, so saving would overwrite someone else's edit.
var ErrStaleTask = fmt.Errorf("%w: this task was changed somewhere else since you opened it", ErrConflict)

// taskEditLockSpace namespaces the advisory locks taken by lockTaskEdit ('task').
const taskEditLockSpace = 0x7461736b

// lockTaskEdit serializes version-checked edits of one task, so two saves
// made from the same version cannot both pass the check. The lock is held on
// its own connection until unlock is called.
func lockTaskEdit(ctx context.Context, taskID int) (unlock func(), err error) {
	pool, err := storage.OpenDatabase()
	if err != nil {
		return nil, err
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1, $2)`, taskEditLockSpace, taskID); err != nil {
		conn.Release()
		return nil, err
	}
	return func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1, $2)`, taskEditLockSpace, taskID)
		conn.Release()
	}, nil
}

// LockTaskAtVersion checks that taskID is still at expected and, if so,
// returns with the task's edit lock held; call unlock once the write is done.
// The caller must already have checked access to the task.
func LockTaskAtVersion(ctx context.Context, taskID, expected int) (unlock func(), err error) {
	unlock, err = lockTaskEdit(ctx, taskID)
	if err != nil {
		return nil, err
	}
	current, err := storage.GetTaskVersion(taskID)
	if err != nil {
		unlock()
		if errors.Is(err, storage.ErrTaskNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if current != expected {
		unlock()
		return nil, ErrStaleTask
	}
	return unlock, nil
}

// UpdateResult summarizes what changed for audit logging in handlers.
type UpdateResult struct {
	ChangedFields   []string
	OldPriority     int
	NewPriority     int
	OldProjectID    int
	NewProjectID    int
	PriorityChanged bool
	ProjectChanged  bool
}

// ErrProjectRequired is returned in company mode for a task without a project: every
// task belongs to a project, so it stays visible to the company after its creator leaves.
var ErrProjectRequired = fmt.Errorf("%w: choose a project for this task", ErrValidation)

// CreateTask validates input, inserts a task, and optionally assigns tags.
func CreateTask(ctx context.Context, userID int, in CreateTaskInput) (int, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return 0, fmt.Errorf("%w: title is required", ErrValidation)
	}
	// Subtasks take their parent's project.
	if storage.IsCompanyMode() && (in.ParentID == nil || *in.ParentID <= 0) && (in.ProjectID == nil || *in.ProjectID <= 0) {
		return 0, ErrProjectRequired
	}
	description := strings.TrimSpace(in.Description)
	if err := validateDescriptionLength(description, MaxDescriptionLength()); err != nil {
		return 0, err
	}
	if in.Priority < 0 || in.Priority > 3 {
		return 0, fmt.Errorf("%w: priority must be 0-3", ErrValidation)
	}
	if in.EstimateHours != nil {
		if err := ValidateEstimateHours(*in.EstimateHours); err != nil {
			return 0, err
		}
	}
	if in.Refinement != nil && !storage.ValidRefinementState(*in.Refinement) {
		return 0, ErrInvalidRefinement
	}
	dueDate := strings.TrimSpace(in.DueDate)
	startDate, err := normalizeStartDate(in.StartDate)
	if err != nil {
		return 0, err
	}
	if err := checkStartBeforeDue(startDate, dueDate); err != nil {
		return 0, err
	}

	pool, err := storage.OpenDatabase()
	if err != nil {
		return 0, err
	}
	defer storage.CloseDatabase(pool)

	favorite := false
	var parentArg interface{}
	var projectArg interface{}

	var dueArg interface{}
	if dueDate != "" {
		dueArg = dueDate
	}

	if in.ParentID != nil && *in.ParentID > 0 {
		parentProj, err := requireWritableRootParent(ctx, pool, userID, *in.ParentID)
		if err != nil {
			return 0, err
		}
		parentArg = *in.ParentID
		favorite = false
		if parentProj.Valid {
			projectArg = int(parentProj.Int64)
		}
		if err := precheckCreateWorkflow(userID, projectArg, in); err != nil {
			return 0, err
		}
		var nextPos int
		if err := pool.QueryRow(ctx,
			`SELECT COALESCE(MAX(position),0) + 1 FROM tasks WHERE parent_id = $1`,
			*in.ParentID).Scan(&nextPos); err != nil {
			return 0, err
		}
		var newID int
		err = pool.QueryRow(ctx,
			`INSERT INTO tasks (title, description, completed, user_id, time_stamp, position, priority, project_id, due_date, is_favorite, parent_id)
			 VALUES ($1, $2, $3, $4, NOW() AT TIME ZONE 'UTC', $5, $6, $7, $8, $9, $10) RETURNING id`,
			title, description, in.Completed, userID, nextPos, in.Priority, projectArg, dueArg, favorite, parentArg).Scan(&newID)
		if err != nil {
			return 0, err
		}
		if err := applyCreateWorkflow(newID, projectArg, userID, in); err != nil {
			return 0, err
		}
		if len(in.TagIDs) > 0 {
			if err := storage.SetTaskTags(newID, userID, in.TagIDs); err != nil {
				return 0, fmt.Errorf("%w: %s", ErrValidation, err.Error())
			}
		}
		if err := applyCreateFields(newID, userID, projectArg, in.Fields); err != nil {
			return 0, err
		}
		if err := runAfterInsert(ctx, pool, newID, in); err != nil {
			return 0, err
		}
		logTaskEvent(ctx, newID, userID, "created", map[string]interface{}{"parent_id": *in.ParentID})
		autoWatchTask(userID, newID)
		if pid, ok := projectArg.(int); ok && pid > 0 {
			NotifyProjectMembersTaskCreated(newID, userID, pid, title, actorVia(ctx))
		}
		live.AfterTaskChangeMeta(userID, newID, live.TypeTaskCreated, viaHookMeta(ctx, nil))
		return newID, nil
	}

	if in.ProjectID != nil && *in.ProjectID > 0 {
		if err := RequireProjectAcceptsNewTasks(*in.ProjectID, userID); err != nil {
			if err == ErrForbidden {
				return 0, ErrForbidden
			}
			if errors.Is(err, ErrConflict) {
				return 0, err
			}
			return 0, fmt.Errorf("%w: invalid project_id", ErrValidation)
		}
		projectArg = *in.ProjectID
	}

	if err := precheckCreateWorkflow(userID, projectArg, in); err != nil {
		return 0, err
	}

	var nextPos int
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(MAX(position),0) + 1 FROM tasks
		 WHERE user_id = $1 AND parent_id IS NULL`,
		userID).Scan(&nextPos); err != nil {
		return 0, err
	}

	var newID int
	err = pool.QueryRow(ctx,
		`INSERT INTO tasks (title, description, completed, user_id, time_stamp, position, priority, project_id, due_date, is_favorite, parent_id)
		 VALUES ($1, $2, $3, $4, NOW() AT TIME ZONE 'UTC', $5, $6, $7, $8, $9, NULL) RETURNING id`,
		title, description, in.Completed, userID, nextPos, in.Priority, projectArg, dueArg, favorite).Scan(&newID)
	if err != nil {
		return 0, err
	}

	if err := applyCreateWorkflow(newID, projectArg, userID, in); err != nil {
		return 0, err
	}
	if startDate != "" {
		if err := storage.SetTaskStartDate(newID, startDate); err != nil {
			return 0, err
		}
	}

	if len(in.TagIDs) > 0 {
		if err := storage.SetTaskTags(newID, userID, in.TagIDs); err != nil {
			return 0, fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}
	}
	if err := applyCreateFields(newID, userID, projectArg, in.Fields); err != nil {
		return 0, err
	}
	if err := runAfterInsert(ctx, pool, newID, in); err != nil {
		return 0, err
	}
	logTaskEvent(ctx, newID, userID, "created", nil)
	autoWatchTask(userID, newID)
	if pid, ok := projectArg.(int); ok && pid > 0 {
		NotifyProjectMembersTaskCreated(newID, userID, pid, title, actorVia(ctx))
	}
	live.AfterTaskChangeMeta(userID, newID, live.TypeTaskCreated, viaHookMeta(ctx, nil))
	return newID, nil
}

// precheckCreateWorkflow applies the status and sprint permissions UpdateTask
// enforces to the status_id and sprint_id a new task is created with. It runs
// before the INSERT, so a refused create leaves no task behind.
func precheckCreateWorkflow(userID int, projectArg interface{}, in CreateTaskInput) error {
	projectID, _ := projectArg.(int)
	if projectID <= 0 {
		return nil
	}
	wantsStatus := in.StatusID != nil && *in.StatusID > 0
	wantsSprint := in.SprintID != nil && *in.SprintID > 0
	if !wantsStatus && !wantsSprint {
		return nil
	}
	proj, err := storage.GetAccessibleProjectByID(projectID, userID)
	if err != nil {
		return ErrNotFound
	}
	if wantsStatus {
		if err := denyMissingTaskPerm(projectID, proj.Role, storage.PermTasksStatus); err != nil {
			return err
		}
		if err := CanMoveTaskStatus(projectID, userID, proj.Role, 0, *in.StatusID); err != nil {
			return err
		}
	}
	if wantsSprint {
		if err := denyMissingTaskPerm(projectID, proj.Role, storage.PermTasksSprint); err != nil {
			return err
		}
	}
	return nil
}

func applyCreateWorkflow(taskID int, projectArg interface{}, userID int, in CreateTaskInput) error {
	projectID := 0
	switch v := projectArg.(type) {
	case int:
		projectID = v
	case int64:
		projectID = int(v)
	}
	explicitRefinement := in.Refinement != nil && *in.Refinement != ""
	if projectID <= 0 {
		if in.StatusID != nil || in.EstimateHours != nil || in.SprintID != nil || explicitRefinement {
			return fmt.Errorf("%w: status, estimates, refinement, and sprints require a kanban project", ErrValidation)
		}
		return nil
	}
	mode, err := storage.GetProjectWorkflowMode(projectID)
	if err != nil {
		return err
	}
	if mode != storage.WorkflowKanban {
		if in.StatusID != nil || in.EstimateHours != nil || in.SprintID != nil || explicitRefinement {
			return fmt.Errorf("%w: status, estimates, and sprints require a kanban project", ErrValidation)
		}
		return nil
	}
	if in.StatusID != nil && *in.StatusID > 0 {
		if err := ApplyStatusChange(taskID, projectID, *in.StatusID); err != nil {
			return err
		}
		// Status may override completed via is_done; if caller also set completed explicitly
		// and it conflicts, prefer status (already applied).
	} else {
		if err := AssignWorkflowOnProjectEnter(taskID, projectID, in.Completed); err != nil {
			return err
		}
	}
	if in.EstimateHours != nil {
		if err := storage.SetTaskEstimateHours(taskID, in.EstimateHours); err != nil {
			return err
		}
	}
	if err := applyCreateRefinement(taskID, projectID, in.Refinement); err != nil {
		return err
	}
	explicitSprint := in.SprintID != nil
	sprintID := in.SprintID
	if sprintID == nil && in.ParentID != nil && *in.ParentID > 0 {
		if parentSprint, err := storage.GetTaskSprintID(*in.ParentID); err == nil && parentSprint > 0 {
			sprintID = &parentSprint
		}
	}
	if sprintID != nil {
		err := applyTaskSprint(taskID, projectID, userID, sprintID)
		if err != nil && !explicitSprint && errors.Is(err, ErrForbidden) {
			return nil
		}
		return err
	}
	return nil
}

// requireWritableRootParent ensures parentID is a writable root task and returns its project_id.
func requireWritableRootParent(ctx context.Context, pool interface {
	QueryRow(context.Context, string, ...interface{}) pgx.Row
}, userID, parentID int) (sql.NullInt64, error) {
	canRead, writeRole, parentProjectID, accessErr := storage.CanUserAccessTask(parentID, userID)
	if accessErr != nil {
		return sql.NullInt64{}, accessErr
	}
	if !canRead {
		return sql.NullInt64{}, fmt.Errorf("%w: parent task not found", ErrValidation)
	}
	if err := denyMissingTaskPerm(parentProjectID, writeRole, storage.PermTasksCreate); err != nil {
		return sql.NullInt64{}, fmt.Errorf("%w: parent task not found", ErrValidation)
	}
	var parentParent sql.NullInt64
	var projectID sql.NullInt64
	err := pool.QueryRow(ctx,
		`SELECT parent_id, project_id FROM tasks WHERE id = $1`, parentID).Scan(&parentParent, &projectID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return sql.NullInt64{}, fmt.Errorf("%w: parent task not found", ErrValidation)
		}
		return sql.NullInt64{}, err
	}
	if parentParent.Valid {
		return sql.NullInt64{}, fmt.Errorf("%w: cannot nest under a subtask", ErrValidation)
	}
	if projectID.Valid && projectID.Int64 > 0 {
		if err := RequireProjectAcceptsNewTasks(int(projectID.Int64), userID); err != nil {
			return sql.NullInt64{}, err
		}
	}
	return projectID, nil
}

func applyCreateFields(taskID, userID int, projectArg interface{}, fields map[string]json.RawMessage) error {
	if len(fields) == 0 {
		return nil
	}
	pid, _ := projectArg.(int)
	_, err := ApplyTaskFields(taskID, pid, userID, fields)
	return err
}

// UpdateTask applies a partial update for an owned task.
func UpdateTask(ctx context.Context, userID, taskID int, in UpdateTaskInput) (*UpdateResult, error) {
	pool, err := storage.OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer storage.CloseDatabase(pool)

	var ownerID int
	err = pool.QueryRow(ctx, `SELECT user_id FROM tasks WHERE id = $1`, taskID).Scan(&ownerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	canRead, writeRole, accessProjectID, accessErr := storage.CanUserAccessTask(taskID, userID)
	if accessErr != nil {
		return nil, accessErr
	}
	if !canRead {
		return nil, ErrNotFound
	}
	_ = ownerID

	needed := map[string]bool{}
	if in.Title != nil || in.Description != nil || in.DueDate != nil || in.ClearDue || in.StartDate != nil || in.Priority != nil ||
		in.ParentID != nil || in.TagIDs != nil || in.EstimateHours != nil || in.Refinement != nil || len(in.Fields) > 0 {
		needed[storage.PermTasksEdit] = true
	}
	if in.Completed != nil {
		needed[storage.PermTasksComplete] = true
	}
	if in.StatusID != nil {
		needed[storage.PermTasksStatus] = true
	}
	if in.SprintID != nil {
		needed[storage.PermTasksSprint] = true
	}
	if in.ProjectID != nil {
		needed[storage.PermProjectManage] = true
	}
	if len(needed) == 0 {
		if !storage.RoleCanWriteTask(accessProjectID, writeRole) {
			return nil, ErrNotFound
		}
	} else if !storage.RoleCanWriteTask(accessProjectID, writeRole) {
		allMissing := true
		for perm := range needed {
			if storage.HasProjectPerm(accessProjectID, writeRole, perm) {
				allMissing = false
				break
			}
		}
		if allMissing {
			return nil, ErrNotFound
		}
	}
	for perm := range needed {
		if perm == storage.PermProjectManage {
			continue
		}
		if err := denyMissingTaskPerm(accessProjectID, writeRole, perm); err != nil {
			return nil, err
		}
	}

	if in.ExpectedVersion != nil {
		unlock, err := LockTaskAtVersion(ctx, taskID, *in.ExpectedVersion)
		if err != nil {
			return nil, err
		}
		defer unlock()
	}

	var title, description, dueDate string
	var completed, favorite bool
	var priority int
	var projectID, parentID, statusID sql.NullInt64
	var estimateHours sql.NullFloat64
	var refinement string
	var sprintID sql.NullInt64
	var startDate string
	err = pool.QueryRow(ctx,
		`SELECT title, description, COALESCE(CAST(due_date AS TEXT), ''), completed,
		 COALESCE(priority,0), COALESCE(is_favorite,false), project_id, parent_id, status_id, estimate_hours, sprint_id,
		 COALESCE(CAST(start_date AS TEXT), ''), COALESCE(refinement_state, '')
		 FROM tasks WHERE id = $1`,
		taskID).Scan(&title, &description, &dueDate, &completed, &priority, &favorite, &projectID, &parentID, &statusID, &estimateHours, &sprintID, &startDate, &refinement)
	if err != nil {
		return nil, err
	}

	oldCompleted := completed
	oldDueDate := dueDate
	oldTitle := title
	oldDescription := description
	oldPriority := priority
	oldParentID := parentID
	oldEstimate := estimateHours
	oldRefinement := refinement
	statusTouched := false
	completedTouched := in.Completed != nil
	originalProjectID := projectID

	result := &UpdateResult{
		OldPriority:  priority,
		OldProjectID: nullInt(projectID),
	}

	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
		if title == "" {
			return nil, fmt.Errorf("%w: title cannot be empty", ErrValidation)
		}
	}
	if in.Description != nil {
		description = strings.TrimSpace(*in.Description)
		if err := validateDescriptionLength(description, MaxDescriptionLength()); err != nil {
			return nil, err
		}
	}
	if in.Priority != nil {
		if *in.Priority < 0 || *in.Priority > 3 {
			return nil, fmt.Errorf("%w: priority must be 0-3", ErrValidation)
		}
		priority = *in.Priority
	}
	if in.Completed != nil {
		completed = *in.Completed
	}
	if in.ClearDue {
		dueDate = ""
	} else if in.DueDate != nil {
		dueDate = strings.TrimSpace(*in.DueDate)
	}
	oldStartDate := startDate
	if in.StartDate != nil {
		s, err := normalizeStartDate(*in.StartDate)
		if err != nil {
			return nil, err
		}
		startDate = s
	}
	if in.StartDate != nil || dueDate != oldDueDate {
		if err := checkStartBeforeDue(startDate, dueDate); err != nil {
			return nil, err
		}
	}

	newParentID := parentID
	if in.ParentID != nil {
		if *in.ParentID == nil || **in.ParentID == 0 {
			newParentID = sql.NullInt64{Valid: false}
		} else {
			if **in.ParentID == taskID {
				return nil, fmt.Errorf("%w: cannot nest a task under itself", ErrValidation)
			}
			var childCount int
			if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM tasks WHERE parent_id = $1`, taskID).Scan(&childCount); err != nil {
				return nil, err
			}
			if childCount > 0 {
				return nil, fmt.Errorf("%w: cannot nest a task that has subtasks", ErrValidation)
			}
			parentProj, err := requireWritableRootParent(ctx, pool, userID, **in.ParentID)
			if err != nil {
				return nil, err
			}
			newParentID = sql.NullInt64{Int64: int64(**in.ParentID), Valid: true}
			projectID = parentProj
			favorite = false
		}
	}

	newProjectID := projectID
	if in.ProjectID != nil {
		if newParentID.Valid {
			return nil, fmt.Errorf("%w: subtasks inherit project from parent", ErrValidation)
		}
		if (*in.ProjectID == nil || **in.ProjectID == 0) && storage.IsCompanyMode() {
			return nil, ErrProjectRequired
		}
		if *in.ProjectID == nil || **in.ProjectID == 0 {
			newProjectID = sql.NullInt64{Valid: false}
		} else {
			if err := RequireProjectAcceptsNewTasks(**in.ProjectID, userID); err != nil {
				if err == ErrForbidden {
					return nil, ErrForbidden
				}
				if errors.Is(err, ErrConflict) {
					return nil, err
				}
				return nil, fmt.Errorf("%w: invalid project_id", ErrValidation)
			}
			newProjectID = sql.NullInt64{Int64: int64(**in.ProjectID), Valid: true}
		}
	}

	if !sameNullInt64(originalProjectID, newProjectID) && !storage.RoleCanManageProject(accessProjectID, writeRole) {
		return nil, fmt.Errorf("%w: only the project owner can move a task to another project", ErrForbidden)
	}

	if newParentID.Valid {
		favorite = false
	}
	if favorite && newParentID.Valid {
		return nil, fmt.Errorf("%w: subtasks cannot be favorites", ErrValidation)
	}

	// Status gates must pass before anything is written: the UPDATE below
	// already saves completed, and there's no transaction to roll it back.
	if sameNullInt64(originalProjectID, newProjectID) {
		if err := precheckStatusGates(userID, writeRole, nullInt(newProjectID), statusID, in, completedTouched && oldCompleted != completed, completed); err != nil {
			return nil, err
		}
	} else if newProjectID.Valid {
		// Moving into another project: its gates apply to the status the task
		// lands in, judged by the caller's role there. The task enters from no
		// status of that project, so only entry gates can refuse it.
		if target, err := storage.GetAccessibleProjectByID(int(newProjectID.Int64), userID); err == nil {
			if err := precheckStatusGates(userID, target.Role, target.ID, sql.NullInt64{}, in, completedTouched && oldCompleted != completed, completed); err != nil {
				return nil, err
			}
		}
	}

	if dueDate == "" {
		_, err = pool.Exec(ctx,
			`UPDATE tasks SET title=$1, description=$2, completed=$3, priority=$4, is_favorite=$5,
			 project_id=$6, parent_id=$7, due_date=NULL, date_modified=NOW() AT TIME ZONE 'UTC' WHERE id=$8`,
			title, description, completed, priority, favorite, newProjectID, newParentID, taskID)
	} else {
		_, err = pool.Exec(ctx,
			`UPDATE tasks SET title=$1, description=$2, completed=$3, priority=$4, is_favorite=$5,
			 project_id=$6, parent_id=$7, due_date=$8, date_modified=NOW() AT TIME ZONE 'UTC' WHERE id=$9`,
			title, description, completed, priority, favorite, newProjectID, newParentID, dueDate, taskID)
	}
	if err != nil {
		return nil, err
	}

	if startDate != oldStartDate {
		if err := storage.SetTaskStartDate(taskID, startDate); err != nil {
			return nil, err
		}
		logStartDateChange(taskID, userID, oldStartDate, startDate)
	}
	logTaskFieldChanges(ctx, pool, taskID, userID, oldTitle, title, result.OldPriority, priority, oldDueDate, dueDate, oldParentID, newParentID)
	if newParentID.Valid && !oldParentID.Valid {
		// Only root tasks repeat; nesting a recurring task ends its series.
		dropRecurrenceForSubtask(userID, taskID)
	}

	projectChanged := result.OldProjectID != nullInt(newProjectID)

	// Keep children project in sync when a root's project changes.
	if !newParentID.Valid && projectChanged {
		_, _ = pool.Exec(ctx,
			`UPDATE tasks SET project_id = $1, date_modified = NOW() AT TIME ZONE 'UTC' WHERE parent_id = $2`,
			newProjectID, taskID)
	}

	if projectChanged {
		childIDs, _ := ChildIDsOf(ctx, []int{taskID})
		allIDs := append([]int{taskID}, childIDs...)
		if !newProjectID.Valid {
			_ = storage.ClearTaskWorkflowFieldsForTasks(allIDs)
		} else {
			for _, id := range allIDs {
				var childCompleted bool
				_ = pool.QueryRow(ctx, `SELECT COALESCE(completed,false) FROM tasks WHERE id = $1`, id).Scan(&childCompleted)
				if err := AssignWorkflowOnProjectEnter(id, int(newProjectID.Int64), childCompleted); err != nil {
					return nil, err
				}
			}
		}
		var destProject *int
		if newProjectID.Valid {
			pid := int(newProjectID.Int64)
			destProject = &pid
		}
		for _, id := range allIDs {
			if in.TagIDs != nil && id == taskID {
				continue
			}
			if err := storage.RemapTaskTagsForProjectChange(id, userID, destProject); err != nil {
				return nil, fmt.Errorf("%w: %s", ErrValidation, err.Error())
			}
		}
	}

	oldStatusID := 0
	if statusID.Valid {
		oldStatusID = int(statusID.Int64)
	}
	newStatusID := oldStatusID

	effectiveProjectID := nullInt(newProjectID)
	if in.StatusID != nil {
		if *in.StatusID == nil || **in.StatusID == 0 {
			return nil, fmt.Errorf("%w: status_id is required", ErrValidation)
		}
		if effectiveProjectID <= 0 {
			return nil, fmt.Errorf("%w: status requires a kanban project", ErrValidation)
		}
		mode, err := storage.GetProjectWorkflowMode(effectiveProjectID)
		if err != nil {
			return nil, err
		}
		if mode != storage.WorkflowKanban {
			return nil, fmt.Errorf("%w: status requires a kanban project", ErrValidation)
		}
		if err := CanMoveTaskStatus(effectiveProjectID, userID, writeRole, oldStatusID, **in.StatusID); err != nil {
			return nil, err
		}
		if err := ApplyStatusChange(taskID, effectiveProjectID, **in.StatusID); err != nil {
			return nil, err
		}
		statusTouched = true
		st, _ := storage.GetProjectStatus(effectiveProjectID, **in.StatusID)
		if st != nil {
			completed = st.IsDone
			newStatusID = st.ID
		}
	} else if completedTouched && oldCompleted != completed && effectiveProjectID > 0 {
		mode, err := storage.GetProjectWorkflowMode(effectiveProjectID)
		if err != nil {
			return nil, err
		}
		if mode == storage.WorkflowKanban {
			targetStatus := oldStatusID
			if completed {
				if done, err := storage.GetDoneProjectStatus(effectiveProjectID); err == nil && done != nil {
					targetStatus = done.ID
				}
			} else if def, err := storage.GetDefaultProjectStatus(effectiveProjectID); err == nil && def != nil {
				targetStatus = def.ID
			}
			if err := CanMoveTaskStatus(effectiveProjectID, userID, writeRole, oldStatusID, targetStatus); err != nil {
				return nil, err
			}
			if err := ApplyCompletedStatusSync(taskID, effectiveProjectID, completed); err != nil {
				return nil, err
			}
			statusTouched = true
			if completed {
				if done, err := storage.GetDoneProjectStatus(effectiveProjectID); err == nil {
					newStatusID = done.ID
				}
			} else if def, err := storage.GetDefaultProjectStatus(effectiveProjectID); err == nil {
				newStatusID = def.ID
			}
		}
	}

	newEstimate := oldEstimate
	if in.EstimateHours != nil {
		if err := requireKanbanProject(effectiveProjectID, "estimates"); err != nil {
			return nil, err
		}
		newEstimate = sql.NullFloat64{}
		if *in.EstimateHours != nil {
			h := **in.EstimateHours
			if err := ValidateEstimateHours(h); err != nil {
				return nil, err
			}
			newEstimate = sql.NullFloat64{Float64: h, Valid: true}
		}
		// Always write: it also drops a legacy point value behind an unchanged derived estimate.
		if err := storage.SetTaskEstimateHours(taskID, *in.EstimateHours); err != nil {
			return nil, err
		}
		if !sameNullFloat64(oldEstimate, newEstimate) {
			logTaskEvent(ctx, taskID, userID, "estimate_changed", estimateChangeMetadata(oldEstimate, newEstimate))
		}
	}

	newRefinement := oldRefinement
	if in.Refinement != nil {
		next := *in.Refinement
		if !storage.ValidRefinementState(next) {
			return nil, ErrInvalidRefinement
		}
		if next != "" {
			if err := requireRefinementEnabled(effectiveProjectID); err != nil {
				return nil, err
			}
		}
		if next != oldRefinement {
			if err := storage.SetTaskRefinementState(taskID, next); err != nil {
				return nil, err
			}
			newRefinement = next
			logTaskEvent(ctx, taskID, userID, "refinement_changed", map[string]interface{}{"from": oldRefinement, "to": next})
		}
	}

	oldSprintID := 0
	if sprintID.Valid {
		oldSprintID = int(sprintID.Int64)
	}
	newSprintID := oldSprintID
	if in.SprintID != nil {
		if *in.SprintID == nil || **in.SprintID == 0 {
			if err := applyTaskSprint(taskID, effectiveProjectID, userID, nil); err != nil {
				return nil, err
			}
			newSprintID = 0
		} else {
			sid := **in.SprintID
			if err := applyTaskSprint(taskID, effectiveProjectID, userID, &sid); err != nil {
				return nil, err
			}
			newSprintID = sid
		}
	} else if projectChanged {
		newSprintID = 0
	}

	tagsChanged := false
	// Tag ids before/after, so hook consumers (automation) can tell which were added.
	var tagIDsBefore, tagIDsAfter string
	if in.TagIDs != nil {
		beforeTags, err := storage.GetTagsForTask(taskID)
		if err != nil {
			return nil, err
		}
		if err := storage.SetTaskTags(taskID, userID, *in.TagIDs); err != nil {
			return nil, fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}
		if afterTags, err := storage.GetTagsForTask(taskID); err == nil {
			logTagChanges(ctx, taskID, userID, beforeTags, afterTags)
			tagsChanged = !sameTagSet(beforeTags, afterTags)
			tagIDsBefore, tagIDsAfter = tagIDList(beforeTags), tagIDList(afterTags)
		} else {
			tagsChanged = true
		}
	}

	fieldKeys := []string{}
	if in.Fields != nil {
		var err error
		fieldKeys, err = ApplyTaskFields(taskID, effectiveProjectID, userID, in.Fields)
		if err != nil {
			return nil, err
		}
	}
	if projectChanged {
		childIDs, _ := ChildIDsOf(ctx, []int{taskID})
		allIDs := append([]int{taskID}, childIDs...)
		for _, id := range allIDs {
			if err := PruneInapplicableFieldValues(id, effectiveProjectID); err != nil {
				return nil, err
			}
		}
	}

	if (completedTouched || statusTouched) && oldCompleted != completed {
		if completed {
			logTaskEvent(ctx, taskID, userID, "completed", nil)
		} else {
			logTaskEvent(ctx, taskID, userID, "reopened", nil)
		}
		go SyncGitHubIssueFromOrdrynState(context.Background(), userID, taskID, completed)
		afterCompletionChanged(ctx, userID, taskID, completed)
	}
	if statusTouched && newStatusID != oldStatusID {
		logTaskEvent(ctx, taskID, userID, "status_changed", statusChangeMetadata(effectiveProjectID, oldStatusID, newStatusID))
		if oldCompleted == completed {
			go SyncGitHubIssueFromOrdrynState(context.Background(), userID, taskID, completed)
		}
	}
	if newSprintID != oldSprintID {
		logTaskEvent(ctx, taskID, userID, "sprint_changed", sprintChangeMetadata(effectiveProjectID, oldSprintID, newSprintID))
	}

	result.NewPriority = priority
	result.NewProjectID = effectiveProjectID
	result.PriorityChanged = result.OldPriority != result.NewPriority
	result.ProjectChanged = projectChanged
	dueChanged := oldDueDate != dueDate
	sprintChanged := newSprintID != oldSprintID
	titleChanged := oldTitle != title
	descriptionChanged := oldDescription != description
	parentChanged := !sameNullInt64(oldParentID, newParentID)
	estimateChanged := !sameNullFloat64(oldEstimate, newEstimate)
	refinementChanged := oldRefinement != newRefinement
	completedChanged := oldCompleted != completed
	statusChanged := statusTouched && newStatusID != oldStatusID
	if statusChanged && !completedChanged {
		_, to := statusHookNames(effectiveProjectID, oldStatusID, newStatusID)
		notifyTaskWatchers(userID, taskID, NotificationTaskActivity, "Status → "+to+": "+title, "", actorVia(ctx))
	}
	if dueChanged {
		body := "Due date cleared"
		if dueDate != "" {
			body = "Due " + dueDate
		}
		notifyTaskWatchers(userID, taskID, NotificationTaskActivity, "Due date changed: "+title, body, actorVia(ctx))
	}

	changed := make([]string, 0, 10)
	fieldChanges := make([]hooks.FieldChange, 0, 8)
	appendChange := func(field, oldVal, newVal string) {
		changed = append(changed, field)
		fieldChanges = append(fieldChanges, hooks.FieldChange{Field: field, Old: oldVal, New: newVal})
	}
	if titleChanged {
		appendChange("title", oldTitle, title)
	}
	if descriptionChanged {
		appendChange("description", "", "")
	}
	if result.PriorityChanged {
		appendChange("priority", strconv.Itoa(oldPriority), strconv.Itoa(priority))
	}
	if statusChanged {
		from, to := statusHookNames(effectiveProjectID, oldStatusID, newStatusID)
		appendChange("status", from, to)
	}
	if completedChanged {
		appendChange("completed", strconv.FormatBool(oldCompleted), strconv.FormatBool(completed))
	}
	if dueChanged {
		appendChange("due_date", oldDueDate, dueDate)
	}
	if startDate != oldStartDate {
		appendChange("start_date", oldStartDate, startDate)
	}
	if projectChanged {
		appendChange("project", strconv.Itoa(result.OldProjectID), strconv.Itoa(effectiveProjectID))
	}
	if sprintChanged {
		appendChange("sprint", strconv.Itoa(oldSprintID), strconv.Itoa(newSprintID))
	}
	if tagsChanged {
		appendChange("tags", tagIDsBefore, tagIDsAfter)
	}
	if parentChanged {
		appendChange("parent", strconv.Itoa(nullInt(oldParentID)), strconv.Itoa(nullInt(newParentID)))
	}
	if estimateChanged {
		appendChange("estimate", formatNullHours(oldEstimate), formatNullHours(newEstimate))
	}
	if refinementChanged {
		appendChange("refinement", oldRefinement, newRefinement)
	}
	changed = append(changed, fieldKeys...)

	hookMeta := viaHookMeta(ctx, &live.TaskHookMeta{Changed: changed, FieldChanges: fieldChanges})
	if statusChanged {
		from, to := statusHookNames(effectiveProjectID, oldStatusID, newStatusID)
		hookMeta.StatusChanged = true
		hookMeta.OldStatus = from
		hookMeta.NewStatus = to
	}
	if projectChanged {
		live.AfterTaskChangeLive(userID, taskID, live.TypeTaskUpdated, result.OldProjectID)
	} else {
		live.AfterTaskChangeLive(userID, taskID, live.TypeTaskUpdated)
	}
	dedicated := map[string]struct{}{}
	if statusChanged {
		live.DispatchHook(userID, taskID, live.TypeTaskStatusChanged, hookMeta)
		dedicated["status"] = struct{}{}
	}
	if dueChanged {
		live.DispatchHook(userID, taskID, live.TypeTaskDueChanged, hookMeta)
		dedicated["due_date"] = struct{}{}
	}
	if projectChanged {
		live.DispatchHook(userID, taskID, live.TypeTaskProjectChanged, hookMeta)
		dedicated["project"] = struct{}{}
	}
	if sprintChanged {
		live.DispatchHook(userID, taskID, live.TypeTaskSprintChanged, hookMeta)
		dedicated["sprint"] = struct{}{}
	}
	if projectChanged || sprintChanged {
		live.DispatchHook(userID, taskID, live.TypeTaskMoved, hookMeta)
	}
	if tagsChanged {
		live.DispatchHook(userID, taskID, live.TypeTaskTagged, hookMeta)
		dedicated["tags"] = struct{}{}
	}
	if completedChanged {
		dedicated["completed"] = struct{}{}
		dedicated["status"] = struct{}{}
	}
	residual := make([]string, 0, len(changed))
	for _, c := range changed {
		if _, ok := dedicated[c]; ok {
			continue
		}
		residual = append(residual, c)
	}
	if len(residual) > 0 {
		residualMeta := &live.TaskHookMeta{Changed: residual, FieldChanges: fieldChanges}
		residualMeta.StatusChanged = hookMeta.StatusChanged
		residualMeta.OldStatus = hookMeta.OldStatus
		residualMeta.NewStatus = hookMeta.NewStatus
		live.DispatchHook(userID, taskID, live.TypeTaskUpdated, viaHookMeta(ctx, residualMeta))
	}
	return result, nil
}

func logTaskFieldChanges(ctx context.Context, pool *pgxpool.Pool, taskID, userID int, oldTitle, newTitle string, oldPriority, newPriority int, oldDueDate, newDueDate string, oldParentID, newParentID sql.NullInt64) {
	if oldTitle != newTitle {
		logTaskEvent(ctx, taskID, userID, "title_changed", map[string]interface{}{
			"from": oldTitle,
			"to":   newTitle,
		})
	}
	if oldPriority != newPriority {
		logTaskEvent(ctx, taskID, userID, "priority_changed", map[string]interface{}{
			"from": priorityEventLabel(oldPriority),
			"to":   priorityEventLabel(newPriority),
		})
	}
	if oldDueDate != newDueDate {
		logTaskEvent(ctx, taskID, userID, "due_date_changed", dueDateChangeMetadata(oldDueDate, newDueDate))
	}
	if !sameNullInt64(oldParentID, newParentID) {
		logTaskEvent(ctx, taskID, userID, "parent_changed", parentChangeMetadata(ctx, pool, oldParentID, newParentID))
	}
}

func dueDateChangeMetadata(from, to string) map[string]interface{} {
	meta := map[string]interface{}{}
	if from != "" {
		meta["from"] = from
	}
	if to != "" {
		meta["to"] = to
	}
	return meta
}

// estimateChangeMetadata records hours; unit distinguishes these from older point-based entries.
func estimateChangeMetadata(from, to sql.NullFloat64) map[string]interface{} {
	meta := map[string]interface{}{"unit": "hours"}
	if from.Valid {
		meta["from"] = from.Float64
	}
	if to.Valid {
		meta["to"] = to.Float64
	}
	return meta
}

func parentChangeMetadata(ctx context.Context, pool *pgxpool.Pool, from, to sql.NullInt64) map[string]interface{} {
	meta := map[string]interface{}{}
	if from.Valid {
		id := int(from.Int64)
		meta["from_id"] = id
		if title := taskTitleByID(ctx, pool, id); title != "" {
			meta["from"] = title
		}
	}
	if to.Valid {
		id := int(to.Int64)
		meta["to_id"] = id
		if title := taskTitleByID(ctx, pool, id); title != "" {
			meta["to"] = title
		}
	}
	return meta
}

func taskTitleByID(ctx context.Context, pool *pgxpool.Pool, id int) string {
	var title string
	if err := pool.QueryRow(ctx, `SELECT title FROM tasks WHERE id = $1`, id).Scan(&title); err != nil {
		return ""
	}
	return title
}

func priorityEventLabel(p int) string {
	switch p {
	case 1:
		return "Low"
	case 2:
		return "Medium"
	case 3:
		return "High"
	default:
		return "None"
	}
}

func logTagChanges(ctx context.Context, taskID, userID int, before, after []storage.Tag) {
	beforeMap := tagActivityMap(before)
	afterMap := tagActivityMap(after)
	for key, t := range afterMap {
		if _, ok := beforeMap[key]; !ok {
			logTaskEvent(ctx, taskID, userID, "tag_added", map[string]interface{}{"tag": t.Name, "tag_id": t.ID})
		}
	}
	for key, t := range beforeMap {
		if _, ok := afterMap[key]; !ok {
			logTaskEvent(ctx, taskID, userID, "tag_removed", map[string]interface{}{"tag": t.Name, "tag_id": t.ID})
		}
	}
}

// tagIDList is a comma-separated list of tag ids.
func tagIDList(tags []storage.Tag) string {
	ids := make([]string, 0, len(tags))
	for _, t := range tags {
		ids = append(ids, strconv.Itoa(t.ID))
	}
	return strings.Join(ids, ",")
}

func sameTagSet(a, b []storage.Tag) bool {
	return len(tagActivityMap(a)) == len(tagActivityMap(b)) && len(tagActivityMap(a)) == len(mergedTagKeys(a, b))
}

func mergedTagKeys(a, b []storage.Tag) map[string]struct{} {
	out := make(map[string]struct{})
	for k := range tagActivityMap(a) {
		out[k] = struct{}{}
	}
	for k := range tagActivityMap(b) {
		out[k] = struct{}{}
	}
	return out
}

func tagActivityMap(tags []storage.Tag) map[string]storage.Tag {
	m := make(map[string]storage.Tag, len(tags))
	for _, t := range tags {
		if t.Protected || storage.IsSystemTagName(t.Name) {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(t.Name))
		if key == "" {
			continue
		}
		m[key] = t
	}
	return m
}

func statusChangeMetadata(projectID, oldStatusID, newStatusID int) map[string]interface{} {
	meta := map[string]interface{}{}
	from, to := statusHookNames(projectID, oldStatusID, newStatusID)
	if to != "" {
		meta["to"] = to
		meta["to_id"] = newStatusID
	}
	if from != "" {
		meta["from"] = from
		meta["from_id"] = oldStatusID
	}
	return meta
}

func statusHookNames(projectID, oldStatusID, newStatusID int) (from, to string) {
	if newStatusID > 0 {
		if st, err := storage.GetProjectStatus(projectID, newStatusID); err == nil && st != nil {
			to = st.Name
		}
	}
	if oldStatusID > 0 {
		if st, err := storage.GetProjectStatus(projectID, oldStatusID); err == nil && st != nil {
			from = st.Name
		}
	}
	return from, to
}

func sprintChangeMetadata(projectID, oldSprintID, newSprintID int) map[string]interface{} {
	meta := map[string]interface{}{}
	backlogName := "Backlog"
	if projectID > 0 {
		if bn, err := storage.GetProjectBacklogName(projectID); err == nil && bn != "" {
			backlogName = bn
		}
	}
	if newSprintID > 0 {
		if s, err := storage.GetProjectSprint(projectID, newSprintID); err == nil && s != nil {
			meta["to"] = s.Name
			meta["to_id"] = s.ID
		}
	} else {
		meta["to"] = backlogName
	}
	if oldSprintID > 0 {
		if s, err := storage.GetProjectSprint(projectID, oldSprintID); err == nil && s != nil {
			meta["from"] = s.Name
			meta["from_id"] = s.ID
		}
	} else {
		meta["from"] = backlogName
	}
	return meta
}

func descendantTaskIDs(ctx context.Context, rootID int) ([]int, error) {
	ids := []int{rootID}
	frontier := []int{rootID}
	for len(frontier) > 0 {
		children, err := ChildIDsOf(ctx, frontier)
		if err != nil {
			return nil, err
		}
		if len(children) == 0 {
			break
		}
		ids = append(ids, children...)
		frontier = children
	}
	return ids, nil
}

func requireTaskWrite(taskID, userID int) error {
	canRead, writeRole, projectID, err := storage.CanUserAccessTask(taskID, userID)
	if err != nil {
		return err
	}
	if !canRead {
		return ErrNotFound
	}
	if !storage.RoleCanWriteTask(projectID, writeRole) {
		return ErrForbidden
	}
	return nil
}

func requireTaskPermOnTask(taskID, userID int, perm string) error {
	canRead, writeRole, projectID, err := storage.CanUserAccessTask(taskID, userID)
	if err != nil {
		return err
	}
	if !canRead {
		return ErrNotFound
	}
	return denyMissingTaskPerm(projectID, writeRole, perm)
}

// ArchiveTask applies the protected archived tag to a task and its descendants.
func ArchiveTask(ctx context.Context, userID, taskID int) error {
	if err := requireTaskPermOnTask(taskID, userID, storage.PermTasksArchive); err != nil {
		return err
	}
	ids, err := descendantTaskIDs(ctx, taskID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := storage.ApplyArchivedTag(id, userID); err != nil {
			return err
		}
		_ = storage.LogTaskEvent(id, userID, "archived", nil)
		live.AfterTaskChangeLive(userID, id, live.TypeTaskUpdated)
		live.DispatchHook(userID, id, live.TypeTaskArchived, &live.TaskHookMeta{Changed: []string{"archived"}})
	}
	return nil
}

// RestoreTask removes the protected archived tag from a task and its descendants.
func RestoreTask(ctx context.Context, userID, taskID int) error {
	if err := requireTaskPermOnTask(taskID, userID, storage.PermTasksRestore); err != nil {
		return err
	}
	ids, err := descendantTaskIDs(ctx, taskID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := storage.ClearArchivedTag(id, userID); err != nil {
			return err
		}
		_ = storage.LogTaskEvent(id, userID, "restored", nil)
		live.AfterTaskChangeLive(userID, id, live.TypeTaskUpdated)
		live.DispatchHook(userID, id, live.TypeTaskRestored, &live.TaskHookMeta{Changed: []string{"archived"}})
	}
	return nil
}

// SetTaskCompleted sets completed and logs completed/reopened.
func SetTaskCompleted(ctx context.Context, userID, taskID int, completed bool) error {
	pool, err := storage.OpenDatabase()
	if err != nil {
		return err
	}
	defer storage.CloseDatabase(pool)

	canRead, writeRole, projectID, accessErr := storage.CanUserAccessTask(taskID, userID)
	if accessErr != nil {
		return accessErr
	}
	if !canRead {
		return ErrNotFound
	}
	if err := denyMissingTaskPerm(projectID, writeRole, storage.PermTasksComplete); err != nil {
		return err
	}

	var oldCompleted bool
	if err := pool.QueryRow(ctx, `SELECT COALESCE(completed, false) FROM tasks WHERE id = $1`, taskID).Scan(&oldCompleted); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	if projectID > 0 {
		mode, err := storage.GetProjectWorkflowMode(projectID)
		if err != nil {
			return err
		}
		if mode == storage.WorkflowKanban {
			var oldStatusID int
			_ = pool.QueryRow(ctx, `SELECT COALESCE(status_id, 0) FROM tasks WHERE id = $1`, taskID).Scan(&oldStatusID)
			targetStatus := oldStatusID
			if completed {
				if done, err := storage.GetDoneProjectStatus(projectID); err == nil && done != nil {
					targetStatus = done.ID
				}
			} else if def, err := storage.GetDefaultProjectStatus(projectID); err == nil && def != nil {
				targetStatus = def.ID
			}
			if err := CanMoveTaskStatus(projectID, userID, writeRole, oldStatusID, targetStatus); err != nil {
				return err
			}
			if err := ApplyCompletedStatusSync(taskID, projectID, completed); err != nil {
				return err
			}
			if completed {
				_ = storage.LogTaskEvent(taskID, userID, "completed", nil)
			} else {
				_ = storage.LogTaskEvent(taskID, userID, "reopened", nil)
			}
			go SyncGitHubIssueFromOrdrynState(context.Background(), userID, taskID, completed)
			live.AfterTaskChangeLive(userID, taskID, live.TypeTaskUpdated)
			if oldCompleted != completed {
				afterCompletionChanged(ctx, userID, taskID, completed)
			}
			return nil
		}
	}

	tag, err := pool.Exec(ctx,
		`UPDATE tasks SET completed = $1, date_modified = NOW() AT TIME ZONE 'UTC'
		 WHERE id = $2`, completed, taskID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if completed {
		_ = storage.LogTaskEvent(taskID, userID, "completed", nil)
	} else {
		_ = storage.LogTaskEvent(taskID, userID, "reopened", nil)
	}
	go SyncGitHubIssueFromOrdrynState(context.Background(), userID, taskID, completed)
	live.AfterTaskChangeLive(userID, taskID, live.TypeTaskUpdated)
	if oldCompleted != completed {
		afterCompletionChanged(ctx, userID, taskID, completed)
	}
	return nil
}

func dispatchCompletedHook(ctx context.Context, userID, taskID int, completed bool) {
	typ := live.TypeTaskReopened
	if completed {
		typ = live.TypeTaskCompleted
	}
	live.DispatchHook(userID, taskID, typ, viaHookMeta(ctx, &live.TaskHookMeta{
		StatusChanged: true,
		Changed:       []string{"status"},
	}))
}

func lookupTaskCompleted(taskID int) (bool, error) {
	pool, err := storage.OpenDatabase()
	if err != nil {
		return false, err
	}
	defer storage.CloseDatabase(pool)
	var completed bool
	err = pool.QueryRow(context.Background(), `SELECT COALESCE(completed, false) FROM tasks WHERE id = $1`, taskID).Scan(&completed)
	if err != nil {
		return false, err
	}
	return completed, nil
}

// ToggleTaskCompleted flips completed for a writable task.
func ToggleTaskCompleted(ctx context.Context, userID, taskID int) (bool, error) {
	pool, err := storage.OpenDatabase()
	if err != nil {
		return false, err
	}
	defer storage.CloseDatabase(pool)

	canRead, writeRole, projectID, accessErr := storage.CanUserAccessTask(taskID, userID)
	if accessErr != nil {
		return false, accessErr
	}
	if !canRead {
		return false, ErrNotFound
	}
	if err := denyMissingTaskPerm(projectID, writeRole, storage.PermTasksComplete); err != nil {
		return false, err
	}

	var completed bool
	err = pool.QueryRow(ctx, `SELECT completed FROM tasks WHERE id = $1`, taskID).Scan(&completed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return false, ErrNotFound
		}
		return false, err
	}
	newVal := !completed
	if err := SetTaskCompleted(ctx, userID, taskID, newVal); err != nil {
		return false, err
	}
	return newVal, nil
}

func nullInt(v sql.NullInt64) int {
	if v.Valid {
		return int(v.Int64)
	}
	return 0
}

// RequireTaskEditable returns nil when userID may edit taskID's details: they
// can see it, their project role allows editing, and the project isn't archived.
// For writers that bypass UpdateTask (calendar import).
func RequireTaskEditable(userID, taskID int) error {
	canRead, writeRole, projectID, err := storage.CanUserAccessTask(taskID, userID)
	if err != nil {
		return err
	}
	if !canRead {
		return ErrNotFound
	}
	if err := denyMissingTaskPerm(projectID, writeRole, storage.PermTasksEdit); err != nil {
		return err
	}
	if projectID > 0 {
		proj, err := storage.GetAccessibleProjectByID(projectID, userID)
		if err != nil {
			return ErrNotFound
		}
		if proj.Archived {
			return fmt.Errorf("%w: the project is archived", ErrConflict)
		}
	}
	return nil
}

// precheckStatusGates runs the same CanMoveTaskStatus checks UpdateTask applies
// after its write, for a task staying in projectID, so a refused move fails
// before the task row changes.
func precheckStatusGates(userID int, writeRole string, projectID int, statusID sql.NullInt64, in UpdateTaskInput, completedChanged, completed bool) error {
	if projectID <= 0 {
		return nil
	}
	mode, err := storage.GetProjectWorkflowMode(projectID)
	if err != nil || mode != storage.WorkflowKanban {
		return err
	}
	from := 0
	if statusID.Valid {
		from = int(statusID.Int64)
	}
	if in.StatusID != nil {
		if *in.StatusID == nil || **in.StatusID == 0 {
			return nil // rejected as invalid later
		}
		return CanMoveTaskStatus(projectID, userID, writeRole, from, **in.StatusID)
	}
	if !completedChanged {
		return nil
	}
	to := from
	if completed {
		if done, err := storage.GetDoneProjectStatus(projectID); err == nil && done != nil {
			to = done.ID
		}
	} else if def, err := storage.GetDefaultProjectStatus(projectID); err == nil && def != nil {
		to = def.ID
	}
	return CanMoveTaskStatus(projectID, userID, writeRole, from, to)
}

func sameNullInt64(a, b sql.NullInt64) bool {
	if !a.Valid && !b.Valid {
		return true
	}
	return a.Valid && b.Valid && a.Int64 == b.Int64
}

// ChildIDsOf returns direct child task ids for the given parents.
func ChildIDsOf(ctx context.Context, parentIDs []int) ([]int, error) {
	if len(parentIDs) == 0 {
		return nil, nil
	}
	pool, err := storage.OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer storage.CloseDatabase(pool)
	rows, err := pool.Query(ctx, `SELECT id FROM tasks WHERE parent_id = ANY($1)`, parentIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ReparentChildren moves children of fromParent to toParent (nil/0 = promote to root).
func ReparentChildren(ctx context.Context, userID, fromParent int, toParent *int) error {
	pool, err := storage.OpenDatabase()
	if err != nil {
		return err
	}
	defer storage.CloseDatabase(pool)

	canRead, writeRole, projectID, accessErr := storage.CanUserAccessTask(fromParent, userID)
	if accessErr != nil {
		return accessErr
	}
	if !canRead {
		return ErrNotFound
	}
	if err := denyMissingTaskPerm(projectID, writeRole, storage.PermTasksEdit); err != nil {
		return err
	}
	// Reparenting is the first half of deleting fromParent. Check the delete
	// permission now: otherwise someone who can't delete could still move every
	// subtask out, and the delete that follows would fail with them already gone.
	if err := denyMissingTaskPerm(projectID, writeRole, storage.PermTasksDelete); err != nil {
		return err
	}

	if toParent != nil && *toParent > 0 {
		if *toParent == fromParent {
			return fmt.Errorf("%w: cannot reparent onto the task being deleted", ErrValidation)
		}
		parentProj, err := requireWritableRootParent(ctx, pool, userID, *toParent)
		if err != nil {
			return err
		}
		// Moving subtasks to another project (or out to a personal task) is a
		// project move, which UpdateTask only allows to people who manage the project.
		srcProj := sql.NullInt64{Int64: int64(projectID), Valid: projectID > 0}
		if !sameNullInt64(srcProj, parentProj) && !storage.RoleCanManageProject(projectID, writeRole) {
			return fmt.Errorf("%w: only the project owner can move subtasks to another project", ErrForbidden)
		}
		_, err = pool.Exec(ctx,
			`UPDATE tasks SET parent_id = $1, project_id = $2, is_favorite = false,
			 date_modified = NOW() AT TIME ZONE 'UTC' WHERE parent_id = $3`,
			*toParent, parentProj, fromParent)
		if err != nil {
			return err
		}
		live.AfterTaskChange(userID, fromParent, live.TypeTaskUpdated)
		live.AfterTaskChange(userID, *toParent, live.TypeTaskUpdated)
		return nil
	}

	_, err = pool.Exec(ctx,
		`UPDATE tasks SET parent_id = NULL, date_modified = NOW() AT TIME ZONE 'UTC' WHERE parent_id = $1`,
		fromParent)
	if err != nil {
		return err
	}
	live.AfterTaskChange(userID, fromParent, live.TypeTaskUpdated)
	return nil
}
