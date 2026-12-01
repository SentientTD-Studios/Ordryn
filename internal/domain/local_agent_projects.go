package domain

import (
	"context"

	"GoTodo/internal/live"
	"GoTodo/internal/storage"
)

// SetProjectLocalAgents turns members' local AI agents on or off for a project.
// Turning them off stops keys already handed out, since every agent request
// checks the project. Project AI agent members are not affected.
func SetProjectLocalAgents(ctx context.Context, userID, projectID int, enabled bool) error {
	_ = ctx
	proj, err := storage.GetAccessibleProjectByID(projectID, userID)
	if err != nil || proj == nil {
		return ErrNotFound
	}
	if !storage.RoleCanManageProject(proj.ID, proj.Role) {
		return ErrForbidden
	}
	if proj.LocalAgentsEnabled == enabled {
		return nil
	}
	if err := storage.SetProjectLocalAgentsEnabled(projectID, enabled); err != nil {
		return err
	}
	event := "local_agents_disabled"
	if enabled {
		event = "local_agents_enabled"
	}
	_ = storage.LogProjectEvent(projectID, userID, event, nil)
	live.AfterProjectChange(userID, projectID, live.TypeProjectUpdated)
	return nil
}
