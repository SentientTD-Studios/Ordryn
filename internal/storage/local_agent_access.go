package storage

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// MigrateProjectsAddLocalAgents adds the per-project switch for members' local
// AI agents, on by default. It runs right after the projects table is created
// because every project read selects the column.
func MigrateProjectsAddLocalAgents() error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)

	if _, err := pool.Exec(context.Background(),
		`ALTER TABLE projects ADD COLUMN IF NOT EXISTS local_agents_enabled BOOLEAN NOT NULL DEFAULT TRUE`); err != nil {
		return fmt.Errorf("add projects.local_agents_enabled: %w", err)
	}
	return nil
}

// MigrateGrantLocalAgentsUse gives every existing project, organization, and
// site role PermLocalAgentsUse so upgrading changes nothing. It runs once
// (recorded in data_migrations) so a manager who later takes the permission off
// a role does not see it return on the next start.
func MigrateGrantLocalAgentsUse() error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)

	ctx := context.Background()
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS data_migrations (
		name TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`); err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `INSERT INTO data_migrations (name) VALUES ('grant_local_agents_use') ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	// Site roles (the roles table) only act as project roles in company mode, but
	// granting them too keeps agents working if the site switches to it later.
	for _, table := range []string{"project_role_defs", "roles"} {
		if _, err := tx.Exec(ctx, `
			UPDATE `+table+`
			SET permissions = array_append(COALESCE(permissions, '{}'), $1::text)
			WHERE NOT ($1::text = ANY(COALESCE(permissions, '{}')))`,
			PermLocalAgentsUse); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	InvalidateSiteRoleCache()
	InvalidateCompanyRoleCache()
	return nil
}

// SetProjectLocalAgentsEnabled turns members' local AI agents on or off for a project.
func SetProjectLocalAgentsEnabled(projectID int, enabled bool) error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)

	tag, err := pool.Exec(context.Background(),
		`UPDATE projects SET local_agents_enabled = $2, updated_at = NOW() WHERE id = $1`, projectID, enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("project not found")
	}
	InvalidateLocalAgentAccess()
	return nil
}

// LocalAgentsAllowed reports whether a member whose role has perms may let a
// local AI agent work in a project whose switch is enabled.
func LocalAgentsAllowed(enabled bool, perms []string) bool {
	return enabled && permListContains(perms, PermLocalAgentsUse)
}

// LocalAgentAllowedInProject reports whether userID's local AI agent may work in
// p, a project as userID sees it. The site permission (SitePermAgentsLocal) is
// checked separately, per key.
func LocalAgentAllowedInProject(p *ProjectWithAccess) bool {
	if p == nil || p.Role == "" {
		return false
	}
	return LocalAgentsAllowed(p.LocalAgentsEnabled, RolePermissionList(p.ID, p.Role))
}

// LocalAgentProjectAllowed reports whether userID can open projectID and their
// local AI agent may work there.
func LocalAgentProjectAllowed(projectID, userID int) bool {
	p, err := GetAccessibleProjectByID(projectID, userID)
	if err != nil {
		return false
	}
	return LocalAgentAllowedInProject(p)
}

// LocalAgentBlockedProjectIDs lists the projects userID can open where their
// local AI agent may not work, read fresh from the database.
func LocalAgentBlockedProjectIDs(userID int) ([]int, error) {
	a, err := loadLocalAgentAccess(userID)
	if err != nil {
		return nil, err
	}
	return a.Blocked(), nil
}

// LocalAgentAccess is where one user's local AI agent may work: every project
// they can open, and whether the project lets the agent in.
type LocalAgentAccess struct {
	allowed map[int]bool
	blocked []int
}

// Allowed reports whether the user can open projectID and their agent may work there.
func (a *LocalAgentAccess) Allowed(projectID int) bool {
	return a != nil && a.allowed[projectID]
}

// Blocked lists the projects the user can open that keep their agent out.
func (a *LocalAgentAccess) Blocked() []int {
	if a == nil || len(a.blocked) == 0 {
		return nil
	}
	return append([]int(nil), a.blocked...)
}

func loadLocalAgentAccess(userID int) (*LocalAgentAccess, error) {
	projects, err := GetAccessibleProjects(userID)
	if err != nil {
		return nil, err
	}
	a := &LocalAgentAccess{allowed: make(map[int]bool, len(projects))}
	for i := range projects {
		ok := LocalAgentAllowedInProject(&projects[i])
		a.allowed[projects[i].ID] = ok
		if !ok {
			a.blocked = append(a.blocked, projects[i].ID)
		}
	}
	return a, nil
}

// localAgentAccessTTL bounds how stale a cached answer can be. Changes made on
// this instance clear the cache at once (InvalidateLocalAgentAccess); other
// instances, and writes that don't clear it, catch up within the TTL.
const localAgentAccessTTL = 30 * time.Second

// localAgentAccessMaxUsers caps the cache; past it, expired entries are dropped,
// and if that isn't enough the cache starts over.
const localAgentAccessMaxUsers = 10000

// Swappable in tests.
var (
	localAgentAccessLoad = loadLocalAgentAccess
	localAgentAccessNow  = time.Now
)

type localAgentAccessEntry struct {
	access *LocalAgentAccess
	at     time.Time
}

var localAgentAccessCache = struct {
	sync.Mutex
	entries map[int]localAgentAccessEntry
	// gen changes on every invalidation, so a load that started before one is not stored.
	gen uint64
}{entries: map[int]localAgentAccessEntry{}}

// CachedLocalAgentAccess is LocalAgentAccess for userID, cached briefly because a
// key for all the user's projects needs it on every request. Errors are not cached.
func CachedLocalAgentAccess(userID int) (*LocalAgentAccess, error) {
	c := &localAgentAccessCache
	c.Lock()
	if e, ok := c.entries[userID]; ok && localAgentAccessNow().Sub(e.at) < localAgentAccessTTL {
		c.Unlock()
		return e.access, nil
	}
	gen := c.gen
	c.Unlock()

	a, err := localAgentAccessLoad(userID)
	if err != nil {
		return nil, err
	}

	c.Lock()
	defer c.Unlock()
	if c.gen != gen {
		return a, nil // invalidated while loading: use it once, don't keep it
	}
	now := localAgentAccessNow()
	if len(c.entries) >= localAgentAccessMaxUsers {
		for id, e := range c.entries {
			if now.Sub(e.at) >= localAgentAccessTTL {
				delete(c.entries, id)
			}
		}
		if len(c.entries) >= localAgentAccessMaxUsers {
			c.entries = map[int]localAgentAccessEntry{}
		}
	}
	c.entries[userID] = localAgentAccessEntry{access: a, at: now}
	return a, nil
}

// InvalidateLocalAgentAccess drops every cached answer. Writes that can change
// where an agent may work (the project switch, role permissions, memberships)
// call it.
func InvalidateLocalAgentAccess() {
	c := &localAgentAccessCache
	c.Lock()
	c.entries = map[int]localAgentAccessEntry{}
	c.gen++
	c.Unlock()
}
