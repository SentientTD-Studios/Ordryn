package utils

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"GoTodo/internal/actorctx"
	"GoTodo/internal/storage"
)

type apiKeyPrincipalKey struct{}

// Project-key lookups, swappable in tests.
var (
	scopedKeyAgent         = storage.GetAgentByUserID
	scopedKeyStatus        = storage.GetProjectStatus
	scopedKeyTaskProjectID = storage.GetTaskProjectID
	scopedKeyCanManage     = func(projectID, userID int) bool {
		proj, err := storage.GetAccessibleProjectByID(projectID, userID)
		if err != nil || proj == nil {
			return false
		}
		return storage.HasProjectPerm(projectID, proj.Role, storage.PermProjectManage)
	}
	localAgentSiteAllowed = func(userID int) bool {
		return storage.UserHasSitePermission(userID, storage.SitePermAgentsLocal)
	}
	// A project can keep members' local AI agents out, entirely or by role.
	// Every request from a local agent key needs this, so it's cached per user.
	localAgentProjectAllowed = func(projectID, userID int) bool {
		a, err := storage.CachedLocalAgentAccess(userID)
		return err == nil && a.Allowed(projectID)
	}
	localAgentBlockedProjects = func(userID int) ([]int, error) {
		a, err := storage.CachedLocalAgentAccess(userID)
		if err != nil {
			return nil, err
		}
		return a.Blocked(), nil
	}
)

type localAgentBlockedKey struct{}

// LocalAgentBlockedProjectIDs returns the projects a local agent key's list
// request must leave out: ones the owner can open that keep local agents out.
// It is empty for every other request.
func LocalAgentBlockedProjectIDs(r *http.Request) []int {
	ids, _ := r.Context().Value(localAgentBlockedKey{}).([]int)
	return ids
}

// scopedKeyError is a rejection with the HTTP response it should produce.
type scopedKeyError struct {
	status  int
	code    string
	message string
}

func (e *scopedKeyError) Error() string { return e.message }

func errScopedEndpoint(projectID int) error {
	return &scopedKeyError{http.StatusForbidden, "forbidden",
		"This API key is limited to project " + strconv.Itoa(projectID) + " and cannot call this endpoint."}
}

func errScopedMissing(scope string) error {
	return &scopedKeyError{http.StatusForbidden, "insufficient_scope",
		"This API key is missing the " + scope + " scope."}
}

func errScopedNotFound() error {
	return &scopedKeyError{http.StatusNotFound, "not_found", "Not found."}
}

func errScopedBadRequest(msg string) error {
	return &scopedKeyError{http.StatusBadRequest, "invalid_request", msg}
}

func errAgentGuardrail(msg string) error {
	return &scopedKeyError{http.StatusForbidden, "agent_guardrail", msg}
}

func errAgentOnly() error {
	return &scopedKeyError{http.StatusForbidden, "forbidden", "This endpoint is only available to AI agent keys."}
}

// resolveKeyAgent loads and checks the agent behind an agent key.
func resolveKeyAgent(p *storage.APIKeyPrincipal) (*storage.ProjectAgent, error) {
	a, err := scopedKeyAgent(p.UserID)
	if err != nil || a == nil || a.ProjectID != p.ProjectID {
		return nil, &scopedKeyError{http.StatusUnauthorized, "unauthorized", "This agent has been removed."}
	}
	if a.Role == "" {
		return nil, &scopedKeyError{http.StatusUnauthorized, "unauthorized", "This agent is no longer a member of its project."}
	}
	if !a.Enabled {
		return nil, &scopedKeyError{http.StatusForbidden, "agent_paused", "This agent is paused by a project manager."}
	}
	return a, nil
}

// WithAPIKeyPrincipal returns r carrying p, as authenticateBearer does.
func WithAPIKeyPrincipal(r *http.Request, p *storage.APIKeyPrincipal) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), apiKeyPrincipalKey{}, p))
}

// GetAPIKeyPrincipal returns the Bearer key behind the request, if any.
func GetAPIKeyPrincipal(r *http.Request) (*storage.APIKeyPrincipal, bool) {
	p, ok := r.Context().Value(apiKeyPrincipalKey{}).(*storage.APIKeyPrincipal)
	return p, ok && p != nil
}

// authenticateBearer resolves token, enforces project-key limits, and attaches
// the user to r. It writes the error response and returns false on failure.
func authenticateBearer(w http.ResponseWriter, r *http.Request, token string) bool {
	p, err := storage.LookupAPIKey(token)
	if err != nil {
		APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Invalid, expired, or revoked API key.")
		return false
	}
	if p.IsAgent && !p.IsProjectScoped() {
		APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Invalid, expired, or revoked API key.")
		return false
	}
	if p.IsLocalAgent {
		if err := checkLocalAgentKey(r, p); err != nil {
			writeScopedKeyError(w, err)
			return false
		}
	}
	if p.IsIdentity {
		if err := authorizeIdentityKeyRequest(r, p); err != nil {
			writeScopedKeyError(w, err)
			return false
		}
	}
	if p.IsProjectScoped() {
		// Agent keys act as the agent, whose own checks run in
		// authorizeProjectKeyRequest; other project keys act as their creator.
		if !p.IsAgent && !scopedKeyCanManage(p.ProjectID, p.UserID) {
			APIJSONError(w, http.StatusUnauthorized, "unauthorized",
				"This API key's creator no longer manages its project.")
			return false
		}
		if err := authorizeProjectKeyRequest(r, p); err != nil {
			writeScopedKeyError(w, err)
			return false
		}
	}
	ctx := context.WithValue(r.Context(), apiKeyPrincipalKey{}, p)
	*r = *SetAPIAuthKind(SetAPIUserID(r.WithContext(ctx), p.UserID), AuthKindAPIKey)
	return true
}

func writeScopedKeyError(w http.ResponseWriter, err error) {
	var se *scopedKeyError
	if errors.As(err, &se) {
		APIJSONError(w, se.status, se.code, se.message)
		return
	}
	APIJSONError(w, http.StatusInternalServerError, "internal_error", "Request failed.")
}

func errIdentityEndpoint() error {
	return &scopedKeyError{http.StatusForbidden, "forbidden",
		"Sign-in keys can only read the profile and organizations, and revoke themselves."}
}

// authorizeIdentityKeyRequest is the allowlist for identity keys (device-flow
// "Sign in with Ordryn" for other apps). Anything not matched here is denied.
func authorizeIdentityKeyRequest(r *http.Request, p *storage.APIKeyPrincipal) error {
	if !p.HasScope(storage.APIScopeProfileRead) {
		return errScopedMissing(storage.APIScopeProfileRead)
	}
	parts := strings.Split(apiRoutePath(r), "/")
	switch {
	// /me: who signed in.
	case len(parts) == 1 && parts[0] == "me" && r.Method == http.MethodGet:
		return nil
	// /organizations: the caller's organizations and whether they manage each.
	case len(parts) == 1 && parts[0] == "organizations" && r.Method == http.MethodGet:
		return nil
	// /api-keys/{id}: the key may revoke itself and no other key.
	case len(parts) == 2 && parts[0] == "api-keys" && r.Method == http.MethodDelete:
		if id, ok := positiveInt(parts[1]); ok && id == p.KeyID {
			return nil
		}
	}
	return errIdentityEndpoint()
}

// checkLocalAgentKey runs every check on a local agent key's request. The
// permissions are read live so taking them away stops keys already handed out.
func checkLocalAgentKey(r *http.Request, p *storage.APIKeyPrincipal) error {
	if !localAgentSiteAllowed(p.UserID) {
		return &scopedKeyError{http.StatusForbidden, "agents_disabled",
			"Local AI agents are turned off for your account. Ask an admin to allow them for your role."}
	}
	// A key limited to a project stops when the project, or the owner's role
	// there, no longer lets local agents in.
	if p.LimitProjectID > 0 && !localAgentProjectAllowed(p.LimitProjectID, p.UserID) {
		return &scopedKeyError{http.StatusForbidden, "agents_disabled",
			"Local AI agents are turned off for you in this key's project."}
	}
	if err := authorizeLocalAgentKeyRequest(r, p); err != nil {
		return err
	}
	// The key acts as its owner, but what it writes is marked "via AI agent".
	*r = *r.WithContext(actorctx.WithLocalAgent(r.Context(), p.KeyID))
	return nil
}

func errLocalAgentEndpoint() error {
	return &scopedKeyError{http.StatusForbidden, "forbidden",
		"Local agent keys can only read and work on tasks; this endpoint is not available to them."}
}

// authorizeLocalAgentKeyRequest is the allowlist for local agent keys. They act
// as their owner, so the handler still applies the owner's project roles; this
// narrows what the key can reach to tasks, comments, and the lookups an agent
// needs to work on them, within its scopes and optional project limit. Anything
// not matched here is denied, including account settings and minting keys.
func authorizeLocalAgentKeyRequest(r *http.Request, p *storage.APIKeyPrincipal) error {
	parts := strings.Split(apiRoutePath(r), "/")
	pid := p.LimitProjectID
	require := func(scope string) error {
		if !p.HasScope(scope) {
			return errScopedMissing(scope)
		}
		return nil
	}

	// A key for all the owner's projects still stays out of projects that keep
	// local agents out (a key limited to one is refused in authenticateBearer).
	var blocked []int
	blockedLoaded := false
	loadBlocked := func() ([]int, error) {
		if !blockedLoaded {
			ids, err := localAgentBlockedProjects(p.UserID)
			if err != nil {
				return nil, &scopedKeyError{http.StatusInternalServerError, "internal_error", "Request failed."}
			}
			blocked, blockedLoaded = ids, true
		}
		return blocked, nil
	}
	allowProject := func(projectID int) error {
		if pid > 0 || projectID <= 0 {
			return nil
		}
		ids, err := loadBlocked()
		if err != nil {
			return err
		}
		for _, id := range ids {
			if id == projectID {
				return errScopedNotFound()
			}
		}
		return nil
	}
	// filterLists hands the blocked projects to list handlers, which leave them out.
	filterLists := func() error {
		if pid > 0 {
			return nil
		}
		ids, err := loadBlocked()
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			*r = *r.WithContext(context.WithValue(r.Context(), localAgentBlockedKey{}, ids))
		}
		return nil
	}
	allowQueryProject := func(param string) error {
		if v, ok := positiveInt(strings.TrimSpace(r.URL.Query().Get(param))); ok {
			return allowProject(v)
		}
		return nil
	}
	inProject := func(taskID int) error {
		if pid > 0 {
			return requireTaskInProject(taskID, pid)
		}
		projectID, err := scopedKeyTaskProjectID(taskID)
		if err != nil {
			return nil // the handler answers for a task that doesn't exist
		}
		return allowProject(projectID)
	}
	checkBody := func(create bool) error {
		if pid > 0 {
			return checkScopedTaskBody(r, pid, create, nil)
		}
		return checkLocalAgentTaskBody(r, allowProject, inProject)
	}

	switch {
	// /mcp: tool calls are replayed through this same allowlist.
	case len(parts) == 1 && parts[0] == "mcp":
		return require(storage.APIScopeTasksRead)

	// /me: who the agent is working for.
	case len(parts) == 1 && parts[0] == "me" && r.Method == http.MethodGet:
		return require(storage.APIScopeTasksRead)

	// /search: pinned to the key's project, like the task list.
	case len(parts) == 1 && parts[0] == "search" && r.Method == http.MethodGet:
		if err := require(storage.APIScopeTasksRead); err != nil {
			return err
		}
		if pid == 0 {
			if err := allowQueryProject("project"); err != nil {
				return err
			}
			return filterLists()
		}
		q := r.URL.Query()
		q.Set("project", strconv.Itoa(pid))
		r.URL.RawQuery = q.Encode()
		return nil

	// /tasks
	case len(parts) == 1 && parts[0] == "tasks":
		switch r.Method {
		case http.MethodGet:
			if err := require(storage.APIScopeTasksRead); err != nil {
				return err
			}
			if pid == 0 {
				if err := allowQueryProject("project"); err != nil {
					return err
				}
				return filterLists()
			}
			q := r.URL.Query()
			q.Set("project", strconv.Itoa(pid))
			r.URL.RawQuery = q.Encode()
			return nil
		case http.MethodPost:
			if err := require(storage.APIScopeTasksWrite); err != nil {
				return err
			}
			return checkBody(true)
		}

	// /tasks/{id}
	case len(parts) == 2 && parts[0] == "tasks":
		taskID, ok := positiveInt(parts[1])
		if !ok {
			break
		}
		switch r.Method {
		case http.MethodGet:
			if err := require(storage.APIScopeTasksRead); err != nil {
				return err
			}
			return inProject(taskID)
		case http.MethodPatch:
			if err := require(storage.APIScopeTasksWrite); err != nil {
				return err
			}
			if err := inProject(taskID); err != nil {
				return err
			}
			return checkBody(false)
		}

	// /tasks/{id}/comments and /tasks/{id}/claim
	case len(parts) == 3 && parts[0] == "tasks":
		taskID, ok := positiveInt(parts[1])
		if !ok {
			break
		}
		switch {
		case parts[2] == "comments" && r.Method == http.MethodGet:
			if err := require(storage.APIScopeTasksRead); err != nil {
				return err
			}
			return inProject(taskID)
		case parts[2] == "comments" && r.Method == http.MethodPost:
			if err := require(storage.APIScopeCommentsWrite); err != nil {
				return err
			}
			return inProject(taskID)
		case (parts[2] == "claim" && (r.Method == http.MethodPost || r.Method == http.MethodDelete)) ||
			(parts[2] == "reviewer" && (r.Method == http.MethodPut || r.Method == http.MethodDelete)):
			if err := require(storage.APIScopeTasksWrite); err != nil {
				return err
			}
			return inProject(taskID)
		}

	// /projects: the list only when the key isn't limited to one project.
	case len(parts) == 1 && parts[0] == "projects" && r.Method == http.MethodGet:
		if pid > 0 {
			return errScopedEndpoint(pid)
		}
		if err := require(storage.APIScopeTasksRead); err != nil {
			return err
		}
		return filterLists()

	// /projects/{id} and its read-only lookups (statuses, sprints, custom fields)
	case parts[0] == "projects" && len(parts) >= 2 && len(parts) <= 3 && r.Method == http.MethodGet:
		id, ok := positiveInt(parts[1])
		if !ok {
			break
		}
		if pid > 0 && id != pid {
			return errScopedNotFound()
		}
		if len(parts) == 3 {
			switch parts[2] {
			case "statuses", "sprints", "custom-fields":
			default:
				return errLocalAgentEndpoint()
			}
		}
		if err := require(storage.APIScopeTasksRead); err != nil {
			return err
		}
		return allowProject(id)

	// /tags?project_id=N (read-only)
	case len(parts) == 1 && parts[0] == "tags" && r.Method == http.MethodGet:
		if err := require(storage.APIScopeTasksRead); err != nil {
			return err
		}
		if pid == 0 {
			if err := allowQueryProject("project_id"); err != nil {
				return err
			}
			return filterLists()
		}
		raw := strings.TrimSpace(r.URL.Query().Get("project_id"))
		if raw != "" && raw != strconv.Itoa(pid) {
			return errScopedNotFound()
		}
		q := r.URL.Query()
		q.Set("project_id", strconv.Itoa(pid))
		r.URL.RawQuery = q.Encode()
		return nil
	}
	if pid > 0 {
		return errScopedEndpoint(pid)
	}
	return errLocalAgentEndpoint()
}

// checkLocalAgentTaskBody keeps a task create or update by a key for all the
// owner's projects out of projects that keep local agents out: project_id may
// not name one, and parent_id may not be one of their tasks. The handler
// still applies the owner's own access.
func checkLocalAgentTaskBody(r *http.Request, allowProject func(int) error, allowTask func(int) error) error {
	if r.Body == nil {
		return nil
	}
	body, err := readTaskBody(r)
	if err != nil {
		return err
	}
	// encoding/json matches field names case-insensitively, so check every spelling.
	for key, val := range body {
		var id *int
		switch {
		case strings.EqualFold(key, "project_id"):
			if json.Unmarshal(val, &id) == nil && id != nil {
				if err := allowProject(*id); err != nil {
					return err
				}
			}
		case strings.EqualFold(key, "parent_id"):
			if json.Unmarshal(val, &id) == nil && id != nil && *id > 0 {
				if err := allowTask(*id); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// authorizeProjectKeyRequest is the allowlist for project-scoped keys. Anything
// not matched here is denied. The handler still applies the creator's own
// project role, so this only narrows what the key can reach.
func authorizeProjectKeyRequest(r *http.Request, p *storage.APIKeyPrincipal) error {
	parts := strings.Split(apiRoutePath(r), "/")
	pid := p.ProjectID
	require := func(scope string) error {
		if !p.HasScope(scope) {
			return errScopedMissing(scope)
		}
		return nil
	}
	// Agent keys are also bound by the agent's guardrails.
	var agent *storage.ProjectAgent
	if p.IsAgent {
		a, err := resolveKeyAgent(p)
		if err != nil {
			return err
		}
		agent = a
	}

	switch {
	// /agent/... and /mcp: the agent's own queue and MCP endpoint.
	case parts[0] == "agent" || (len(parts) == 1 && parts[0] == "mcp"):
		if agent == nil {
			return errAgentOnly()
		}
		return require(storage.APIScopeTasksRead)

	// /tasks/{id}/claim (agents only)
	case len(parts) == 3 && parts[0] == "tasks" && parts[2] == "claim" && agent != nil:
		taskID, ok := positiveInt(parts[1])
		if !ok || (r.Method != http.MethodPost && r.Method != http.MethodDelete) {
			break
		}
		if err := require(storage.APIScopeTasksWrite); err != nil {
			return err
		}
		return requireTaskInProject(taskID, pid)

	// /search: pinned to the key's project, like the task list.
	case len(parts) == 1 && parts[0] == "search" && r.Method == http.MethodGet:
		if err := require(storage.APIScopeTasksRead); err != nil {
			return err
		}
		q := r.URL.Query()
		q.Set("project", strconv.Itoa(pid))
		r.URL.RawQuery = q.Encode()
		return nil

	// /tasks
	case len(parts) == 1 && parts[0] == "tasks":
		switch r.Method {
		case http.MethodGet:
			if err := require(storage.APIScopeTasksRead); err != nil {
				return err
			}
			// Pin the list to the key's project whatever the caller asked for.
			q := r.URL.Query()
			q.Set("project", strconv.Itoa(pid))
			r.URL.RawQuery = q.Encode()
			return nil
		case http.MethodPost:
			if err := require(storage.APIScopeTasksWrite); err != nil {
				return err
			}
			if agent != nil && !agent.CanCreateTasks {
				return errAgentGuardrail("This agent is not allowed to create tasks.")
			}
			return checkScopedTaskBody(r, pid, true, agent)
		}

	// /tasks/{id}
	case len(parts) == 2 && parts[0] == "tasks":
		taskID, ok := positiveInt(parts[1])
		if !ok {
			break
		}
		switch r.Method {
		case http.MethodGet:
			if err := require(storage.APIScopeTasksRead); err != nil {
				return err
			}
			return requireTaskInProject(taskID, pid)
		case http.MethodPatch:
			if err := require(storage.APIScopeTasksWrite); err != nil {
				return err
			}
			if err := requireTaskInProject(taskID, pid); err != nil {
				return err
			}
			return checkScopedTaskBody(r, pid, false, agent)
		}

	// /tasks/{id}/comments
	case len(parts) == 3 && parts[0] == "tasks" && parts[2] == "comments":
		taskID, ok := positiveInt(parts[1])
		if !ok {
			break
		}
		switch r.Method {
		case http.MethodGet:
			if err := require(storage.APIScopeTasksRead); err != nil {
				return err
			}
			return requireTaskInProject(taskID, pid)
		case http.MethodPost:
			if err := require(storage.APIScopeCommentsWrite); err != nil {
				return err
			}
			if agent != nil && !agent.CanComment {
				return errAgentGuardrail("This agent is not allowed to post comments.")
			}
			return requireTaskInProject(taskID, pid)
		}

	// /queries/run and /queries/options: the handler pins every run and
	// listing to the key's project, whatever the body asks for.
	case len(parts) == 2 && parts[0] == "queries" &&
		((parts[1] == "run" && r.Method == http.MethodPost) || (parts[1] == "options" && r.Method == http.MethodGet)):
		return require(storage.APIScopeTasksRead)

	// /projects/{pid} and its read-only lookups (statuses, sprints, custom fields)
	case parts[0] == "projects" && len(parts) >= 2 && len(parts) <= 3 && r.Method == http.MethodGet:
		id, ok := positiveInt(parts[1])
		if !ok || id != pid {
			break
		}
		if len(parts) == 3 {
			switch parts[2] {
			case "statuses", "sprints", "custom-fields":
			default:
				return errScopedEndpoint(pid)
			}
		}
		return require(storage.APIScopeTasksRead)
	}
	return errScopedEndpoint(pid)
}

func requireTaskInProject(taskID, projectID int) error {
	got, err := scopedKeyTaskProjectID(taskID)
	if err != nil || got != projectID {
		return errScopedNotFound()
	}
	return nil
}

// readTaskBody reads a task create or update body for a check and puts it back
// for the handler.
func readTaskBody(r *http.Request) (map[string]json.RawMessage, error) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	_ = r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil {
		return nil, errScopedBadRequest("Failed to read body.")
	}
	// Fail closed: a body this check cannot read is never passed on, so a
	// laxer decoder in a handler can't smuggle fields past it.
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil || body == nil {
		return nil, errScopedBadRequest("Request body must be a JSON object.")
	}
	return body, nil
}

// checkScopedTaskBody keeps creates and updates inside the key's project:
// project_id may only name that project, and parent_id must be one of its tasks.
// For agent keys it also applies the agent's field and status guardrails.
func checkScopedTaskBody(r *http.Request, projectID int, create bool, agent *storage.ProjectAgent) error {
	if r.Body == nil {
		if create {
			return errScopedBadRequest("project_id is required for this API key.")
		}
		return nil
	}
	body, err := readTaskBody(r)
	if err != nil {
		return err
	}

	// encoding/json matches field names case-insensitively, so check every
	// spelling the handler would accept ("project_id", "Project_ID", ...).
	hasProject := false
	for key, val := range body {
		switch {
		case strings.EqualFold(key, "project_id"):
			hasProject = true
			var got *int
			if err := json.Unmarshal(val, &got); err != nil || got == nil || *got != projectID {
				return &scopedKeyError{http.StatusForbidden, "forbidden",
					"This API key can only use project_id " + strconv.Itoa(projectID) + "."}
			}
		case strings.EqualFold(key, "parent_id"):
			var parent *int
			if err := json.Unmarshal(val, &parent); err == nil && parent != nil && *parent > 0 {
				if err := requireTaskInProject(*parent, projectID); err != nil {
					return err
				}
			}
		}
	}
	if create && !hasProject {
		return errScopedBadRequest("project_id is required for this API key.")
	}
	if agent != nil {
		return checkAgentTaskFields(agent, body, create)
	}
	return nil
}

// agentBodyFields maps task body keys to the guardrail that governs them.
// Keys not listed here are refused for agents (fail closed).
var agentBodyFields = map[string]string{
	"title":          storage.AgentFieldTitle,
	"description":    storage.AgentFieldDescription,
	"priority":       storage.AgentFieldPriority,
	"due_date":       storage.AgentFieldDueDate,
	"clear_due_date": storage.AgentFieldDueDate,
	"tag_ids":        storage.AgentFieldTags,
	"estimate_hours": storage.AgentFieldEstimate,
	"sprint_id":      storage.AgentFieldSprint,
	"fields":         storage.AgentFieldCustomFields,
	"status_id":      storage.AgentFieldStatus,
}

// checkAgentTaskFields enforces an agent's guardrails on a task create or update.
func checkAgentTaskFields(a *storage.ProjectAgent, body map[string]json.RawMessage, create bool) error {
	for key, val := range body {
		k := strings.ToLower(key)
		switch k {
		case "project_id":
			continue // already pinned to the agent's project
		case "parent_id":
			// Re-parenting reshapes the board; only agents that may create tasks can do it.
			if !create && !a.CanCreateTasks {
				return errAgentGuardrail("This agent is not allowed to move tasks under a different parent.")
			}
			continue
		case "completed":
			if !a.CanComplete {
				return errAgentGuardrail("This agent is not allowed to complete or reopen tasks.")
			}
			continue
		case "title", "description":
			if create {
				continue // a new task needs a title and description
			}
		}
		field, ok := agentBodyFields[k]
		if !ok {
			return errAgentGuardrail("This agent is not allowed to change " + key + ".")
		}
		if !a.HasField(field) {
			return errAgentGuardrail("This agent is not allowed to change " + field + ".")
		}
		if field == storage.AgentFieldStatus {
			if err := checkAgentStatusMove(a, val); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkAgentStatusMove(a *storage.ProjectAgent, raw json.RawMessage) error {
	var statusID *int
	if err := json.Unmarshal(raw, &statusID); err != nil || statusID == nil || *statusID <= 0 {
		return errAgentGuardrail("This agent must move tasks to a specific status.")
	}
	if len(a.AllowedStatusIDs) > 0 {
		allowed := false
		for _, id := range a.AllowedStatusIDs {
			if id == *statusID {
				allowed = true
				break
			}
		}
		if !allowed {
			return errAgentGuardrail("This agent is not allowed to move tasks to that status.")
		}
	}
	st, err := scopedKeyStatus(a.ProjectID, *statusID)
	if err != nil || st == nil {
		return errScopedBadRequest("Invalid status_id.")
	}
	if st.IsDone && !a.CanComplete {
		return errAgentGuardrail("This agent is not allowed to move tasks to a done status.")
	}
	return nil
}

// apiRoutePath returns the path after /api/v2/ (or /api/v1/), without slashes
// at either end, e.g. "tasks/12/comments".
func apiRoutePath(r *http.Request) string {
	path := r.URL.Path
	if base := PublicPathPrefix(); base != "" {
		path = strings.TrimPrefix(path, base)
	}
	for _, ver := range []string{"/api/v2/", "/api/v1/"} {
		if strings.HasPrefix(path, ver) {
			return strings.Trim(strings.TrimPrefix(path, ver), "/")
		}
	}
	return strings.Trim(path, "/")
}

func positiveInt(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n > 0
}
