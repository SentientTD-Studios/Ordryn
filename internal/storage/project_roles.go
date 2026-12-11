package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	PermTasksCreate      = "tasks:create"
	PermTasksEdit        = "tasks:edit"
	PermTasksDelete      = "tasks:delete"
	PermTasksArchive     = "tasks:archive"
	PermTasksRestore     = "tasks:restore"
	PermTasksComplete    = "tasks:complete"
	PermTasksClaim       = "tasks:claim"
	PermTasksReorder     = "tasks:reorder"
	PermTasksStatus      = "tasks:status"
	PermTasksSprint      = "tasks:sprint"
	PermProjectManage    = "project:manage"
	PermProjectTags      = "project:tags"
	PermTimeWrite        = "time:write"
	PermExtensionsWrite  = "extensions:write"
	PermCommentsModerate = "comments:moderate"
	PermInsightsPeople   = "insights:people"
	PermQueriesManage    = "queries:manage"
	PermRefinementRun    = "refinement:facilitate"
	PermRetroRun         = "retro:facilitate"
	PermStandupRun       = "standup:facilitate"
	// PermLocalAgentsUse lets a member's local AI agent work in the project. It is
	// not "agents:local", the site permission to have a local agent key at all:
	// company-mode site roles hold both kinds in one list.
	PermLocalAgentsUse = "local_agents:use"

	MaxProjectRoleSlugLen = 40
	MaxProjectRoleNameLen = 80
	MaxProjectRoleDescLen = 200
	MaxProjectCustomRoles = 20
)

// RoleOwner is the only site-level role. Every other role is created by an organization or project.

// ProjectPermInfo describes one assignable permission in the catalog.
type ProjectPermInfo struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Group       string `json:"group"`
}

// ProjectRoleDef is a site-level, organization, or project-specific role with a permission set.
type ProjectRoleDef struct {
	ID             int
	ProjectID      *int
	OrganizationID *int
	Slug           string
	Name           string
	Description    string
	Permissions    []string
	IsSystem       bool
	SortOrder      int
	CreatedAt      time.Time
	// OverridesSite is true when an organization role replaces a site template with the same slug.
	OverridesSite bool
	// DefaultName is the inherited name when a project has renamed a site or organization role.
	DefaultName string
}

// ProjectStatusGate restricts which roles may enter or leave a status.
// Empty slug lists mean any role with tasks:status may move that direction.
type ProjectStatusGate struct {
	StatusID       int
	EnterRoleSlugs []string
	LeaveRoleSlugs []string
}

var projectPermCatalog = []ProjectPermInfo{
	{ID: PermTasksCreate, Label: "Create tasks", Description: "Add tasks and subtasks to the project", Group: "Tasks"},
	{ID: PermTasksEdit, Label: "Edit task details", Description: "Change title, description, due date, priority, tags, estimates, and custom fields", Group: "Tasks"},
	{ID: PermTasksDelete, Label: "Delete tasks", Description: "Permanently delete tasks", Group: "Tasks"},
	{ID: PermTasksArchive, Label: "Archive tasks", Description: "Apply the archived tag to tasks", Group: "Tasks"},
	{ID: PermTasksRestore, Label: "Restore tasks", Description: "Clear the archived tag from tasks", Group: "Tasks"},
	{ID: PermTasksComplete, Label: "Complete tasks", Description: "Mark tasks complete or incomplete", Group: "Tasks"},
	{ID: PermTasksClaim, Label: "Claim tasks", Description: "Claim or unclaim kanban cards", Group: "Tasks"},
	{ID: PermTasksReorder, Label: "Reorder tasks", Description: "Drag to change task order", Group: "Tasks"},
	{ID: PermTasksStatus, Label: "Change status", Description: "Move tasks between board columns (still subject to status gates)", Group: "Tasks"},
	{ID: PermTasksSprint, Label: "Assign sprints", Description: "Move tasks between sprints", Group: "Tasks"},
	{ID: PermProjectTags, Label: "Manage tags", Description: "Create, rename, recolor, and delete project tags", Group: "Project"},
	{ID: PermTimeWrite, Label: "Log time", Description: "Add time entries on kanban tasks", Group: "Project"},
	{ID: PermExtensionsWrite, Label: "Configure extensions", Description: "Change project extension settings and document store writes", Group: "Project"},
	{ID: PermCommentsModerate, Label: "Moderate comments", Description: "Edit or delete other members' discussion posts", Group: "Project"},
	{ID: PermInsightsPeople, Label: "View team workload", Description: "See per-person claimed and completed work on the Team dashboard", Group: "Project"},
	{ID: PermQueriesManage, Label: "Manage shared queries", Description: "Edit and delete queries other people shared with the organization or team. Applies through organization roles, or through the site role on a company site", Group: "Project"},
	{ID: PermRefinementRun, Label: "Run refinement sessions", Description: "Create, start, manage and end backlog refinement sessions", Group: "Ceremonies"},
	{ID: PermRetroRun, Label: "Run retrospectives", Description: "Create, start, manage and end retrospectives", Group: "Ceremonies"},
	{ID: PermStandupRun, Label: "Run standups", Description: "Create, start, manage and end standups", Group: "Ceremonies"},
	{ID: PermProjectManage, Label: "Manage project", Description: "Members, invites, board columns, sprints, and project settings", Group: "Project"},
	{ID: PermLocalAgentsUse, Label: "Use local AI agents", Description: "Let an AI agent on your own computer read and work on this project's tasks as you, while the project allows local agents", Group: "AI agents"},
}

var writeTaskPerms = []string{
	PermTasksCreate, PermTasksEdit, PermTasksDelete, PermTasksArchive, PermTasksRestore,
	PermTasksComplete, PermTasksClaim, PermTasksReorder, PermTasksStatus, PermTasksSprint,
	PermTimeWrite,
}

var (
	siteRoleCacheMu sync.RWMutex
	siteRoleCache   map[string]ProjectRoleDef
)

// ProjectPermissionCatalog returns the core permission list roles can be built from.
func ProjectPermissionCatalog() []ProjectPermInfo {
	out := make([]ProjectPermInfo, len(projectPermCatalog))
	copy(out, projectPermCatalog)
	return out
}

// AllProjectPerms returns every permission id.
func AllProjectPerms() []string {
	out := make([]string, 0, len(projectPermCatalog))
	for _, p := range projectPermCatalog {
		out = append(out, p.ID)
	}
	return out
}

// ValidProjectPerm reports whether id is in the catalog.
func ValidProjectPerm(id string) bool {
	for _, p := range projectPermCatalog {
		if p.ID == id {
			return true
		}
	}
	return false
}

func normalizePermList(perms []string) ([]string, error) {
	seen := make(map[string]bool, len(perms))
	out := make([]string, 0, len(perms))
	for _, raw := range perms {
		id := strings.TrimSpace(strings.ToLower(raw))
		if id == "" {
			continue
		}
		if !ValidProjectPerm(id) {
			return nil, fmt.Errorf("unknown permission %q", id)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

func hasAnyWritePerm(perms []string) bool {
	want := make(map[string]bool, len(writeTaskPerms))
	for _, p := range writeTaskPerms {
		want[p] = true
	}
	for _, p := range perms {
		if want[p] {
			return true
		}
	}
	return false
}

func permListContains(perms []string, perm string) bool {
	for _, p := range perms {
		if p == perm {
			return true
		}
	}
	return false
}

// InvalidateSiteRoleCache drops cached site-level role definitions.
func InvalidateSiteRoleCache() {
	siteRoleCacheMu.Lock()
	siteRoleCache = nil
	siteRoleCacheMu.Unlock()
	InvalidateLocalAgentAccess()
}

func loadSiteRoleCache() map[string]ProjectRoleDef {
	siteRoleCacheMu.RLock()
	if siteRoleCache != nil {
		out := siteRoleCache
		siteRoleCacheMu.RUnlock()
		return out
	}
	siteRoleCacheMu.RUnlock()

	defs, err := ListSiteProjectRoles()
	if err != nil {
		return map[string]ProjectRoleDef{}
	}
	next := make(map[string]ProjectRoleDef, len(defs))
	for _, d := range defs {
		next[d.Slug] = d
	}
	siteRoleCacheMu.Lock()
	siteRoleCache = next
	siteRoleCacheMu.Unlock()
	return next
}

// CreateProjectRoleTables creates role definition and status-gate tables.
func CreateProjectRoleTables() error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)

	stmts := []string{
		`CREATE TABLE IF NOT EXISTS project_role_defs (
			id SERIAL PRIMARY KEY,
			project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
			slug VARCHAR(40) NOT NULL,
			name VARCHAR(80) NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			permissions TEXT[] NOT NULL DEFAULT '{}',
			is_system BOOLEAN NOT NULL DEFAULT FALSE,
			sort_order INTEGER NOT NULL DEFAULT 0,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_project_role_defs_site_slug
			ON project_role_defs (slug) WHERE project_id IS NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_project_role_defs_project_slug
			ON project_role_defs (project_id, slug) WHERE project_id IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_project_role_defs_project
			ON project_role_defs (project_id)`,
		`CREATE TABLE IF NOT EXISTS project_status_gates (
			status_id INTEGER PRIMARY KEY REFERENCES project_statuses(id) ON DELETE CASCADE,
			enter_role_slugs TEXT[] NOT NULL DEFAULT '{}',
			leave_role_slugs TEXT[] NOT NULL DEFAULT '{}'
		)`,
		`CREATE TABLE IF NOT EXISTS project_role_labels (
			project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			slug VARCHAR(40) NOT NULL,
			name VARCHAR(80) NOT NULL,
			PRIMARY KEY (project_id, slug)
		)`,
		`CREATE TABLE IF NOT EXISTS organization_role_labels (
			organization_id INTEGER NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
			slug VARCHAR(40) NOT NULL,
			name VARCHAR(80) NOT NULL,
			PRIMARY KEY (organization_id, slug)
		)`,
	}
	for _, s := range stmts {
		if _, err := pool.Exec(context.Background(), s); err != nil {
			return fmt.Errorf("failed to create project role tables: %v", err)
		}
	}
	return nil
}

// MigrateProjectRoleDefsAddOrganizationID adds organization-scoped roles and tightens the site unique index.
func MigrateProjectRoleDefsAddOrganizationID() error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)

	stmts := []string{
		`ALTER TABLE project_role_defs ADD COLUMN IF NOT EXISTS organization_id INTEGER REFERENCES organizations(id) ON DELETE CASCADE`,
		`DROP INDEX IF EXISTS idx_project_role_defs_site_slug`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_project_role_defs_site_slug
			ON project_role_defs (slug) WHERE project_id IS NULL AND organization_id IS NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_project_role_defs_org_slug
			ON project_role_defs (organization_id, slug) WHERE organization_id IS NOT NULL AND project_id IS NULL`,
		`CREATE INDEX IF NOT EXISTS idx_project_role_defs_organization
			ON project_role_defs (organization_id)`,
	}
	for _, s := range stmts {
		if _, err := pool.Exec(context.Background(), s); err != nil {
			return fmt.Errorf("failed to migrate project role organization_id: %v", err)
		}
	}
	return nil
}

func dropRoleCheckConstraints(table string) error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)

	if !pgIdentSafe(table) {
		return fmt.Errorf("unexpected table name %q", table)
	}

	rows, err := pool.Query(context.Background(), `
		SELECT conname
		FROM pg_constraint
		WHERE conrelid = $1::regclass
		  AND contype = 'c'
		  AND pg_get_constraintdef(oid) ILIKE '%role%'`, table)
	if err != nil {
		return err
	}
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	for _, name := range names {
		if !pgIdentSafe(name) {
			return fmt.Errorf("unexpected constraint name %q", name)
		}
		if _, err := pool.Exec(context.Background(),
			fmt.Sprintf(`ALTER TABLE %s DROP CONSTRAINT IF EXISTS %s`, table, name)); err != nil {
			return fmt.Errorf("failed to drop %s check %s: %v", table, name, err)
		}
	}
	if _, err := pool.Exec(context.Background(),
		fmt.Sprintf(`ALTER TABLE %s ALTER COLUMN role TYPE VARCHAR(40)`, table)); err != nil {
		return fmt.Errorf("failed to widen %s.role: %v", table, err)
	}
	return nil
}

// MigrateProjectMemberRoleConstraints removes owner/editor/viewer CHECKs so
// site and project roles can use other slugs.
func MigrateProjectMemberRoleConstraints() error {
	if err := dropRoleCheckConstraints("project_members"); err != nil {
		return err
	}
	return dropRoleCheckConstraints("project_invites")
}

func seedSiteRole(slug, name, description string, perms []string, system bool, sortOrder int) error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)

	if perms == nil {
		perms = []string{}
	}
	_, err = pool.Exec(context.Background(), `
		INSERT INTO project_role_defs (project_id, organization_id, slug, name, description, permissions, is_system, sort_order)
		VALUES (NULL, NULL, $1, $2, $3, $4, $5, $6)
		ON CONFLICT (slug) WHERE project_id IS NULL AND organization_id IS NULL DO NOTHING`,
		slug, name, description, perms, system, sortOrder)
	return err
}

// SeedDefaultProjectRoles inserts the Owner site role if it is missing. Owner is the
// only site role; organizations and projects create every other role themselves.
func SeedDefaultProjectRoles() error {
	if err := seedSiteRole(RoleOwner, "Owner", "Full control of the project, members, and workflow", AllProjectPerms(), true, 0); err != nil {
		return fmt.Errorf("seed role %s: %w", RoleOwner, err)
	}
	InvalidateSiteRoleCache()
	return nil
}

// MigrateGrantInsightsPeopleToManagers gives insights:people to every existing role that has
// project:manage. It runs once (recorded in data_migrations) so a manager who later removes
// the permission from a role does not get it back on the next startup.
func MigrateGrantInsightsPeopleToManagers() error {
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

	tag, err := tx.Exec(ctx, `INSERT INTO data_migrations (name) VALUES ('grant_insights_people_to_managers') ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE project_role_defs
		SET permissions = array_append(permissions, $1::text)
		WHERE $2::text = ANY(permissions) AND NOT ($1::text = ANY(permissions))`,
		PermInsightsPeople, PermProjectManage); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	InvalidateSiteRoleCache()
	return nil
}

// MigrateGrantQueriesManageToManagers gives queries:manage to every existing
// project, organization, and site role that has project:manage. It runs once
// (recorded in data_migrations) so removing the permission later sticks.
func MigrateGrantQueriesManageToManagers() error {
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

	tag, err := tx.Exec(ctx, `INSERT INTO data_migrations (name) VALUES ('grant_queries_manage_to_managers') ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	for _, table := range []string{"project_role_defs", "roles"} {
		if _, err := tx.Exec(ctx, `
			UPDATE `+table+`
			SET permissions = array_append(permissions, $1::text)
			WHERE $2::text = ANY(permissions) AND NOT ($1::text = ANY(permissions))`,
			PermQueriesManage, PermProjectManage); err != nil {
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

// legacyRoleUsedInProjectSQL matches projects ($1 = slug) whose members, pending invites,
// or status gates still reference a slug.
const legacyRoleUsedInProjectSQL = `(
		EXISTS (SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.role = $1::text)
		OR EXISTS (SELECT 1 FROM project_invites pi WHERE pi.project_id = p.id AND pi.role = $1::text AND pi.accepted_at IS NULL)
		OR EXISTS (
			SELECT 1 FROM project_status_gates g
			JOIN project_statuses s ON s.id = g.status_id
			WHERE s.project_id = p.id AND ($1::text = ANY(g.enter_role_slugs) OR $1::text = ANY(g.leave_role_slugs))
		)
	)`

// MigrateLegacySiteRoles retires every site role except Owner. Earlier releases seeded Editor,
// Viewer, Developer, and QA (and admins could add more) as site-wide roles. Each one is copied,
// with its current name and permissions, into every organization and standalone project that
// still uses it, then the site role is deleted. Members keep the same slug, so nobody's access
// changes. Organizations that already customized a role keep their version. Safe to re-run.
func MigrateLegacySiteRoles() error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)

	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		projectRoleSelect+` WHERE `+siteRoleWhere()+` AND slug <> $1::text ORDER BY sort_order ASC, id ASC`, RoleOwner)
	if err != nil {
		return err
	}
	var legacy []ProjectRoleDef
	for rows.Next() {
		var d ProjectRoleDef
		if err := scanProjectRoleDef(rows, &d); err != nil {
			rows.Close()
			return err
		}
		legacy = append(legacy, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, d := range legacy {
		// Organizations whose members, invites, or projects use the slug get an org role.
		if _, err := tx.Exec(ctx, `
			INSERT INTO project_role_defs (project_id, organization_id, slug, name, description, permissions, is_system, sort_order)
			SELECT NULL, o.id, $1::text, $2, $3, $4, FALSE, $5
			FROM organizations o
			WHERE NOT EXISTS (
				SELECT 1 FROM project_role_defs r
				WHERE r.organization_id = o.id AND r.project_id IS NULL AND r.slug = $1::text
			)
			AND (
				EXISTS (SELECT 1 FROM organization_members om WHERE om.organization_id = o.id AND om.role = $1::text)
				OR EXISTS (SELECT 1 FROM organization_invites oi WHERE oi.organization_id = o.id AND oi.role = $1::text AND oi.accepted_at IS NULL)
				OR EXISTS (SELECT 1 FROM projects p WHERE p.organization_id = o.id AND `+legacyRoleUsedInProjectSQL+`)
			)`,
			d.Slug, d.Name, d.Description, d.Permissions, d.SortOrder); err != nil {
			return fmt.Errorf("copy role %s to organizations: %w", d.Slug, err)
		}
		// Other projects get a project role, keeping any project rename as its name.
		if _, err := tx.Exec(ctx, `
			INSERT INTO project_role_defs (project_id, organization_id, slug, name, description, permissions, is_system, sort_order)
			SELECT p.id, NULL, $1::text, COALESCE(l.name, $2), $3, $4, FALSE, $5
			FROM projects p
			LEFT JOIN project_role_labels l ON l.project_id = p.id AND l.slug = $1::text
			WHERE NOT EXISTS (SELECT 1 FROM project_role_defs r WHERE r.project_id = p.id AND r.slug = $1::text)
			AND NOT EXISTS (
				SELECT 1 FROM project_role_defs r
				WHERE r.organization_id = p.organization_id AND r.project_id IS NULL AND r.slug = $1::text
			)
			AND `+legacyRoleUsedInProjectSQL,
			d.Slug, d.Name, d.Description, d.Permissions, d.SortOrder); err != nil {
			return fmt.Errorf("copy role %s to projects: %w", d.Slug, err)
		}
		// A project label only renames inherited roles; drop it once the project owns the role.
		if _, err := tx.Exec(ctx, `
			DELETE FROM project_role_labels l
			USING project_role_defs r
			WHERE r.project_id = l.project_id AND r.slug = l.slug AND l.slug = $1::text`, d.Slug); err != nil {
			return fmt.Errorf("clear labels for %s: %w", d.Slug, err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM project_role_defs WHERE id = $1`, d.ID); err != nil {
			return fmt.Errorf("delete site role %s: %w", d.Slug, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	InvalidateSiteRoleCache()
	return nil
}

func scanProjectRoleDef(row interface{ Scan(dest ...any) error }, d *ProjectRoleDef) error {
	var projectID sql.NullInt64
	var organizationID sql.NullInt64
	var perms []string
	if err := row.Scan(&d.ID, &projectID, &organizationID, &d.Slug, &d.Name, &d.Description, &perms, &d.IsSystem, &d.SortOrder, &d.CreatedAt); err != nil {
		return err
	}
	if projectID.Valid {
		id := int(projectID.Int64)
		d.ProjectID = &id
	}
	if organizationID.Valid {
		id := int(organizationID.Int64)
		d.OrganizationID = &id
	}
	if perms == nil {
		perms = []string{}
	}
	d.Permissions = perms
	return nil
}

const projectRoleSelect = `SELECT id, project_id, organization_id, slug, name, COALESCE(description, ''), COALESCE(permissions, '{}'),
		COALESCE(is_system, false), COALESCE(sort_order, 0), created_at
	 FROM project_role_defs`

func siteRoleWhere() string {
	return `project_id IS NULL AND organization_id IS NULL`
}

// ListSiteProjectRoles returns global role templates.
func ListSiteProjectRoles() ([]ProjectRoleDef, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	rows, err := pool.Query(context.Background(),
		projectRoleSelect+` WHERE `+siteRoleWhere()+` ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProjectRoleDef
	for rows.Next() {
		var d ProjectRoleDef
		if err := scanProjectRoleDef(rows, &d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ListProjectCustomRoles returns roles created for one project.
func ListProjectCustomRoles(projectID int) ([]ProjectRoleDef, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	rows, err := pool.Query(context.Background(),
		projectRoleSelect+` WHERE project_id = $1 ORDER BY sort_order ASC, id ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProjectRoleDef
	for rows.Next() {
		var d ProjectRoleDef
		if err := scanProjectRoleDef(rows, &d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ListOrganizationRoles returns custom roles created for one organization.
func ListOrganizationRoles(orgID int) ([]ProjectRoleDef, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	rows, err := pool.Query(context.Background(),
		projectRoleSelect+` WHERE organization_id = $1 AND project_id IS NULL ORDER BY sort_order ASC, id ASC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProjectRoleDef
	for rows.Next() {
		var d ProjectRoleDef
		if err := scanProjectRoleDef(rows, &d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ListAssignableProjectRoles returns site roles (except owner) plus org or project custom roles.
func ListAssignableProjectRoles(projectID int) ([]ProjectRoleDef, error) {
	if IsCompanyMode() {
		return CompanyAssignableRoles()
	}
	site, err := ListSiteProjectRoles()
	if err != nil {
		return nil, err
	}
	bind, err := GetProjectOrgBinding(projectID)
	if err != nil {
		return nil, err
	}
	var orgRoles []ProjectRoleDef
	if bind != nil && bind.OrganizationID != nil {
		orgRoles, err = ListOrganizationRoles(*bind.OrganizationID)
		if err != nil {
			return nil, err
		}
	}
	overridden := siteRoleSlugSet(site)
	for i := range orgRoles {
		if overridden[orgRoles[i].Slug] {
			orgRoles[i].OverridesSite = true
		}
	}
	out := make([]ProjectRoleDef, 0, len(site)+len(orgRoles)+8)
	for _, d := range site {
		if d.Slug == RoleOwner || orgSlugTaken(orgRoles, d.Slug) {
			continue
		}
		out = append(out, d)
	}
	out = append(out, orgRoles...)
	if err := applyProjectRoleLabels(projectID, out); err != nil {
		return nil, err
	}
	if bind != nil && bind.OrgManaged {
		return out, nil
	}
	custom, err := ListProjectCustomRoles(projectID)
	if err != nil {
		return nil, err
	}
	out = append(out, custom...)
	return out, nil
}

// ProjectOwnerRoleDef returns the owner role as seen by one project, including organization and project renames.
func ProjectOwnerRoleDef(projectID int) (*ProjectRoleDef, error) {
	def := InheritedRoleDef(projectID, RoleOwner)
	if def == nil {
		return nil, nil
	}
	one := []ProjectRoleDef{*def}
	if err := applyProjectRoleLabels(projectID, one); err != nil {
		return nil, err
	}
	return &one[0], nil
}

// InheritedRoleDef resolves a role for a project before project renames: a site role
// picks up its organization's name when the project belongs to one.
func InheritedRoleDef(projectID int, slug string) *ProjectRoleDef {
	def := ResolveRoleDef(projectID, slug)
	if def == nil {
		return nil
	}
	cp := *def
	if cp.ProjectID == nil && cp.OrganizationID == nil && projectID > 0 {
		if bind, err := GetProjectOrgBinding(projectID); err == nil && bind != nil && bind.OrganizationID != nil {
			if name := organizationRoleLabel(*bind.OrganizationID, cp.Slug); name != "" {
				cp.DefaultName = cp.Name
				cp.Name = name
			}
		}
	}
	return &cp
}

// OrganizationOwnerRoleDef returns the owner role as seen by one organization, including its rename.
func OrganizationOwnerRoleDef(orgID int) *ProjectRoleDef {
	def := ResolveOrgRoleDef(orgID, RoleOwner)
	if def == nil {
		return nil
	}
	cp := *def
	if name := organizationRoleLabel(orgID, cp.Slug); name != "" {
		cp.DefaultName = cp.Name
		cp.Name = name
	}
	return &cp
}

func organizationRoleLabel(orgID int, slug string) string {
	if orgID <= 0 || slug == "" {
		return ""
	}
	pool, err := OpenDatabase()
	if err != nil {
		return ""
	}
	defer CloseDatabase(pool)

	var name string
	if err := pool.QueryRow(context.Background(),
		`SELECT name FROM organization_role_labels WHERE organization_id = $1 AND slug = $2`, orgID, slug).Scan(&name); err != nil {
		return ""
	}
	return name
}

// SetOrganizationRoleLabel renames a site role for one organization and its projects.
// Labels never carry permissions, so site permission changes keep applying.
func SetOrganizationRoleLabel(orgID int, slug, name string) error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)
	_, err = pool.Exec(context.Background(), `
		INSERT INTO organization_role_labels (organization_id, slug, name)
		VALUES ($1, $2, $3)
		ON CONFLICT (organization_id, slug) DO UPDATE SET name = EXCLUDED.name`,
		orgID, slug, name)
	return err
}

// DeleteOrganizationRoleLabel restores the site name of a role for one organization.
func DeleteOrganizationRoleLabel(orgID int, slug string) error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)
	_, err = pool.Exec(context.Background(),
		`DELETE FROM organization_role_labels WHERE organization_id = $1 AND slug = $2`, orgID, slug)
	return err
}

// projectRoleLabelsActive skips labels on org-managed projects, whose roles are locked to the organization.
const projectRoleLabelsActive = `
	FROM project_role_labels l
	JOIN projects p ON p.id = l.project_id
	WHERE l.project_id = $1 AND NOT (p.organization_id IS NOT NULL AND COALESCE(p.org_managed, false))`

// ListProjectRoleLabels returns project-specific names for inherited roles, keyed by slug.
func ListProjectRoleLabels(projectID int) (map[string]string, error) {
	out := map[string]string{}
	if projectID <= 0 {
		return out, nil
	}
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	rows, err := pool.Query(context.Background(), `SELECT l.slug, l.name`+projectRoleLabelsActive, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var slug, name string
		if err := rows.Scan(&slug, &name); err != nil {
			return nil, err
		}
		out[slug] = name
	}
	return out, rows.Err()
}

func projectRoleLabel(projectID int, slug string) string {
	if projectID <= 0 || slug == "" {
		return ""
	}
	pool, err := OpenDatabase()
	if err != nil {
		return ""
	}
	defer CloseDatabase(pool)

	var name string
	if err := pool.QueryRow(context.Background(),
		`SELECT l.name`+projectRoleLabelsActive+` AND l.slug = $2`, projectID, slug).Scan(&name); err != nil {
		return ""
	}
	return name
}

// applyProjectRoleLabels renames inherited site and organization roles in place.
func applyProjectRoleLabels(projectID int, defs []ProjectRoleDef) error {
	labels, err := ListProjectRoleLabels(projectID)
	if err != nil || len(labels) == 0 {
		return err
	}
	for i := range defs {
		if defs[i].ProjectID != nil {
			continue
		}
		if name, ok := labels[defs[i].Slug]; ok {
			defs[i].DefaultName = defs[i].Name
			defs[i].Name = name
		}
	}
	return nil
}

// SetProjectRoleLabel renames an inherited role for one project.
func SetProjectRoleLabel(projectID int, slug, name string) error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)
	_, err = pool.Exec(context.Background(), `
		INSERT INTO project_role_labels (project_id, slug, name)
		VALUES ($1, $2, $3)
		ON CONFLICT (project_id, slug) DO UPDATE SET name = EXCLUDED.name`,
		projectID, slug, name)
	return err
}

// DeleteProjectRoleLabel restores the inherited name of a role for one project.
func DeleteProjectRoleLabel(projectID int, slug string) error {
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)
	_, err = pool.Exec(context.Background(),
		`DELETE FROM project_role_labels WHERE project_id = $1 AND slug = $2`, projectID, slug)
	return err
}

// GetProjectRoleDef loads a role by id.
func GetProjectRoleDef(id int) (*ProjectRoleDef, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	var d ProjectRoleDef
	err = scanProjectRoleDef(pool.QueryRow(context.Background(),
		projectRoleSelect+` WHERE id = $1`, id), &d)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &d, nil
}

// ResolveRoleDef finds the project-specific role, then the org template, then the site template.
func ResolveRoleDef(projectID int, slug string) *ProjectRoleDef {
	slug = strings.TrimSpace(strings.ToLower(slug))
	if slug == "" {
		return nil
	}
	// Company mode writes site-role slugs; they mean the same on every project.
	if d := companyRoleDef(slug); d != nil {
		return d
	}
	var bind *ProjectOrgBinding
	if projectID > 0 {
		bind, _ = GetProjectOrgBinding(projectID)
		if bind == nil || !bind.OrgManaged {
			if d, err := getRoleDefBySlug(projectID, slug, false); err == nil && d != nil {
				return d
			}
		}
		if bind != nil && bind.OrganizationID != nil {
			if d, err := getOrgRoleDefBySlug(*bind.OrganizationID, slug); err == nil && d != nil {
				return d
			}
		}
	}
	if cached := loadSiteRoleCache(); cached != nil {
		if d, ok := cached[slug]; ok {
			cp := d
			return &cp
		}
	}
	if d, err := getRoleDefBySlug(0, slug, true); err == nil && d != nil {
		return d
	}
	return builtinRoleFallback(slug)
}

// ResolveOrgRoleDef finds an organization custom role, then the site template.
func ResolveOrgRoleDef(orgID int, slug string) *ProjectRoleDef {
	slug = strings.TrimSpace(strings.ToLower(slug))
	if slug == "" {
		return nil
	}
	if orgID > 0 {
		if d, err := getOrgRoleDefBySlug(orgID, slug); err == nil && d != nil {
			return d
		}
	}
	if cached := loadSiteRoleCache(); cached != nil {
		if d, ok := cached[slug]; ok {
			cp := d
			return &cp
		}
	}
	if d, err := getRoleDefBySlug(0, slug, true); err == nil && d != nil {
		return d
	}
	return builtinRoleFallback(slug)
}

func builtinRoleFallback(slug string) *ProjectRoleDef {
	if slug == RoleOwner {
		return &ProjectRoleDef{Slug: RoleOwner, Name: "Owner", Permissions: AllProjectPerms(), IsSystem: true}
	}
	return nil
}

func getRoleDefBySlug(projectID int, slug string, siteOnly bool) (*ProjectRoleDef, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	var d ProjectRoleDef
	var q string
	var args []any
	if siteOnly || projectID <= 0 {
		q = projectRoleSelect + ` WHERE ` + siteRoleWhere() + ` AND slug = $1`
		args = []any{slug}
	} else {
		q = projectRoleSelect + ` WHERE project_id = $1 AND slug = $2`
		args = []any{projectID, slug}
	}
	err = scanProjectRoleDef(pool.QueryRow(context.Background(), q, args...), &d)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &d, nil
}

// GetOrganizationRoleBySlug returns the org-scoped role with slug, if any.
func GetOrganizationRoleBySlug(orgID int, slug string) (*ProjectRoleDef, error) {
	return getOrgRoleDefBySlug(orgID, strings.TrimSpace(strings.ToLower(slug)))
}

func siteRoleSlugSet(site []ProjectRoleDef) map[string]bool {
	out := make(map[string]bool, len(site))
	for _, d := range site {
		out[d.Slug] = true
	}
	return out
}

func orgSlugTaken(roles []ProjectRoleDef, slug string) bool {
	for _, d := range roles {
		if d.Slug == slug {
			return true
		}
	}
	return false
}

func getOrgRoleDefBySlug(orgID int, slug string) (*ProjectRoleDef, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	var d ProjectRoleDef
	err = scanProjectRoleDef(pool.QueryRow(context.Background(),
		projectRoleSelect+` WHERE organization_id = $1 AND project_id IS NULL AND slug = $2`,
		orgID, slug), &d)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &d, nil
}

// RolePermissionList returns the effective permission set for a membership slug.
func RolePermissionList(projectID int, role string) []string {
	role = strings.TrimSpace(strings.ToLower(role))
	if role == RoleOwner {
		return AllProjectPerms()
	}
	def := ResolveRoleDef(projectID, role)
	if def == nil {
		return nil
	}
	if def.Permissions == nil {
		return []string{}
	}
	return def.Permissions
}

// RoleDisplayName returns the human label for a membership slug.
func RoleDisplayName(projectID int, role string) string {
	def := InheritedRoleDef(projectID, role)
	if def == nil {
		return role
	}
	if def.ProjectID == nil {
		if label := projectRoleLabel(projectID, def.Slug); label != "" {
			return label
		}
	}
	if strings.TrimSpace(def.Name) == "" {
		return role
	}
	return def.Name
}

// HasProjectPerm reports whether a membership role includes perm.
func HasProjectPerm(projectID int, role, perm string) bool {
	role = strings.TrimSpace(strings.ToLower(role))
	perm = strings.TrimSpace(strings.ToLower(perm))
	if role == "" || perm == "" {
		return false
	}
	if role == RoleOwner {
		return ValidProjectPerm(perm)
	}
	if role == RoleAutomation {
		return automationPerms[perm]
	}
	return permListContains(RolePermissionList(projectID, role), perm)
}

// RoleCanWriteTask is the project-aware write check. Personal tasks use projectID 0.
func RoleCanWriteTask(projectID int, role string) bool {
	if role == RoleOwner || role == RoleAutomation {
		return true
	}
	if role == "" {
		return false
	}
	return hasAnyWritePerm(RolePermissionList(projectID, role))
}

// SiteRoleSlugTaken reports whether a site-level slug already exists.
func SiteRoleSlugTaken(slug string, exceptID int) (bool, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return false, err
	}
	defer CloseDatabase(pool)
	var n int
	err = pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM project_role_defs WHERE `+siteRoleWhere()+` AND slug = $1 AND id <> $2`,
		slug, exceptID).Scan(&n)
	return n > 0, err
}

// ProjectRoleSlugTaken reports whether slug exists as a site role or this project's custom role.
func ProjectRoleSlugTaken(projectID int, slug string, exceptID int) (bool, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return false, err
	}
	defer CloseDatabase(pool)
	var n int
	err = pool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM project_role_defs
		WHERE slug = $1 AND id <> $2 AND (
			(`+siteRoleWhere()+`)
			OR project_id = $3
			OR (organization_id = (SELECT organization_id FROM projects WHERE id = $3) AND project_id IS NULL)
		)`,
		slug, exceptID, projectID).Scan(&n)
	return n > 0, err
}

// OrgRoleSlugTaken reports whether slug already exists as an organization role.
// Site templates may be overridden with the same slug.
func OrgRoleSlugTaken(orgID int, slug string, exceptID int) (bool, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return false, err
	}
	defer CloseDatabase(pool)
	var n int
	err = pool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM project_role_defs
		WHERE slug = $1 AND id <> $2 AND organization_id = $3 AND project_id IS NULL`,
		slug, exceptID, orgID).Scan(&n)
	return n > 0, err
}

// SiteRoleSlugExists reports whether a site-level role uses slug.
func SiteRoleSlugExists(slug string) (bool, error) {
	d, err := getRoleDefBySlug(0, slug, true)
	if err != nil {
		return false, err
	}
	return d != nil, nil
}

// CountOrganizationCustomRoles returns how many org-defined roles exist.
func CountOrganizationCustomRoles(orgID int) (int, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return 0, err
	}
	defer CloseDatabase(pool)
	var n int
	err = pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM project_role_defs WHERE organization_id = $1 AND project_id IS NULL`, orgID).Scan(&n)
	return n, err
}

// CountProjectCustomRoles returns how many project-defined roles exist.
func CountProjectCustomRoles(projectID int) (int, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return 0, err
	}
	defer CloseDatabase(pool)
	var n int
	err = pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM project_role_defs WHERE project_id = $1`, projectID).Scan(&n)
	return n, err
}

// CountMembersWithRole counts memberships using slug, optionally limited to one project.
func CountMembersWithRole(slug string, projectID int) (int, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return 0, err
	}
	defer CloseDatabase(pool)
	var n int
	if projectID > 0 {
		err = pool.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM project_members WHERE role = $1 AND project_id = $2`,
			slug, projectID).Scan(&n)
	} else {
		var members, orgMembers int
		if err = pool.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM project_members WHERE role = $1`, slug).Scan(&members); err != nil {
			return 0, err
		}
		if err = pool.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM organization_members WHERE role = $1`, slug).Scan(&orgMembers); err != nil {
			return 0, err
		}
		return members + orgMembers, nil
	}
	return n, err
}

// CountInvitesWithRole counts pending invites using slug.
func CountInvitesWithRole(slug string, projectID int) (int, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return 0, err
	}
	defer CloseDatabase(pool)
	var n int
	if projectID > 0 {
		err = pool.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM project_invites WHERE role = $1 AND project_id = $2 AND accepted_at IS NULL`,
			slug, projectID).Scan(&n)
	} else {
		err = pool.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM project_invites WHERE role = $1 AND accepted_at IS NULL`, slug).Scan(&n)
		if err != nil {
			return 0, err
		}
		var orgInvites int
		if err = pool.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM organization_invites WHERE role = $1 AND accepted_at IS NULL`, slug).Scan(&orgInvites); err != nil {
			return 0, err
		}
		return n + orgInvites, nil
	}
	return n, err
}

// CreateProjectRoleDef inserts a site or project role.
func CreateProjectRoleDef(projectID *int, slug, name, description string, perms []string, system bool, sortOrder int) (*ProjectRoleDef, error) {
	perms, err := normalizePermList(perms)
	if err != nil {
		return nil, err
	}
	if perms == nil {
		perms = []string{}
	}
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	var d ProjectRoleDef
	err = scanProjectRoleDef(pool.QueryRow(context.Background(), `
		INSERT INTO project_role_defs (project_id, organization_id, slug, name, description, permissions, is_system, sort_order)
		VALUES ($1, NULL, $2, $3, $4, $5, $6, $7)
		RETURNING id, project_id, organization_id, slug, name, COALESCE(description, ''), COALESCE(permissions, '{}'),
		          COALESCE(is_system, false), COALESCE(sort_order, 0), created_at`,
		projectID, slug, name, description, perms, system, sortOrder), &d)
	if err != nil {
		return nil, err
	}
	if projectID == nil {
		InvalidateSiteRoleCache()
	}
	return &d, nil
}

// CreateOrganizationRoleDef inserts an organization-scoped custom role.
func CreateOrganizationRoleDef(orgID int, slug, name, description string, perms []string, sortOrder int) (*ProjectRoleDef, error) {
	perms, err := normalizePermList(perms)
	if err != nil {
		return nil, err
	}
	if perms == nil {
		perms = []string{}
	}
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	var d ProjectRoleDef
	err = scanProjectRoleDef(pool.QueryRow(context.Background(), `
		INSERT INTO project_role_defs (project_id, organization_id, slug, name, description, permissions, is_system, sort_order)
		VALUES (NULL, $1, $2, $3, $4, $5, FALSE, $6)
		RETURNING id, project_id, organization_id, slug, name, COALESCE(description, ''), COALESCE(permissions, '{}'),
		          COALESCE(is_system, false), COALESCE(sort_order, 0), created_at`,
		orgID, slug, name, description, perms, sortOrder), &d)
	return &d, err
}

// UpdateProjectRoleDef patches name, description, permissions, and sort order.
func UpdateProjectRoleDef(id int, name, description *string, perms *[]string, sortOrder *int) (*ProjectRoleDef, error) {
	cur, err := GetProjectRoleDef(id)
	if err != nil || cur == nil {
		return nil, fmt.Errorf("role not found")
	}
	newName := cur.Name
	newDesc := cur.Description
	newPerms := cur.Permissions
	newOrder := cur.SortOrder
	if name != nil {
		newName = strings.TrimSpace(*name)
	}
	if description != nil {
		newDesc = strings.TrimSpace(*description)
	}
	if perms != nil {
		normalized, err := normalizePermList(*perms)
		if err != nil {
			return nil, err
		}
		newPerms = normalized
	}
	if sortOrder != nil {
		newOrder = *sortOrder
	}

	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	var d ProjectRoleDef
	err = scanProjectRoleDef(pool.QueryRow(context.Background(), `
		UPDATE project_role_defs
		SET name = $2, description = $3, permissions = $4, sort_order = $5
		WHERE id = $1
		RETURNING id, project_id, organization_id, slug, name, COALESCE(description, ''), COALESCE(permissions, '{}'),
		          COALESCE(is_system, false), COALESCE(sort_order, 0), created_at`,
		id, newName, newDesc, newPerms, newOrder), &d)
	if err != nil {
		return nil, err
	}
	if cur.ProjectID == nil && cur.OrganizationID == nil {
		InvalidateSiteRoleCache()
	} else if perms != nil {
		InvalidateLocalAgentAccess()
	}
	return &d, nil
}

// ReorderProjectRoleDefs sets sort_order from the given ids in a single scope.
// siteOnly, projectID, and orgID select the scope; exactly one should apply.
func ReorderProjectRoleDefs(ids []int, siteOnly bool, projectID, orgID int) error {
	if len(ids) == 0 {
		return fmt.Errorf("role list is empty")
	}
	seen := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return fmt.Errorf("invalid role id")
		}
		if _, ok := seen[id]; ok {
			return fmt.Errorf("duplicate role id")
		}
		seen[id] = struct{}{}
	}

	var existing []ProjectRoleDef
	var err error
	switch {
	case siteOnly:
		existing, err = ListSiteProjectRoles()
	case orgID > 0:
		existing, err = ListOrganizationRoles(orgID)
	case projectID > 0:
		existing, err = ListProjectCustomRoles(projectID)
	default:
		return fmt.Errorf("role scope is required")
	}
	if err != nil {
		return err
	}
	if len(ids) != len(existing) {
		return fmt.Errorf("role list mismatch")
	}
	have := make(map[int]struct{}, len(existing))
	for _, d := range existing {
		have[d.ID] = struct{}{}
	}
	for _, id := range ids {
		if _, ok := have[id]; !ok {
			return fmt.Errorf("role %d is not in this list", id)
		}
	}

	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)
	tx, err := pool.Begin(context.Background())
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	for i, id := range ids {
		if _, err := tx.Exec(context.Background(),
			`UPDATE project_role_defs SET sort_order = $1 WHERE id = $2`, i, id); err != nil {
			return err
		}
	}
	if err := tx.Commit(context.Background()); err != nil {
		return err
	}
	if siteOnly {
		InvalidateSiteRoleCache()
	}
	return nil
}

// DeleteProjectRoleDef removes a non-system role.
func DeleteProjectRoleDef(id int) error {
	cur, err := GetProjectRoleDef(id)
	if err != nil || cur == nil {
		return fmt.Errorf("role not found")
	}
	if cur.IsSystem {
		return fmt.Errorf("cannot delete a built-in role")
	}
	pool, err := OpenDatabase()
	if err != nil {
		return err
	}
	defer CloseDatabase(pool)
	tag, err := pool.Exec(context.Background(),
		`DELETE FROM project_role_defs WHERE id = $1 AND is_system = FALSE`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("role not found")
	}
	if cur.ProjectID == nil && cur.OrganizationID == nil {
		InvalidateSiteRoleCache()
	} else {
		InvalidateLocalAgentAccess()
	}
	return nil
}

// GetStatusGate returns gates for a status, or empty lists when unset.
func GetStatusGate(statusID int) (*ProjectStatusGate, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	var g ProjectStatusGate
	err = pool.QueryRow(context.Background(),
		`SELECT status_id, COALESCE(enter_role_slugs, '{}'), COALESCE(leave_role_slugs, '{}')
		 FROM project_status_gates WHERE status_id = $1`, statusID).Scan(
		&g.StatusID, &g.EnterRoleSlugs, &g.LeaveRoleSlugs)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return &ProjectStatusGate{StatusID: statusID, EnterRoleSlugs: []string{}, LeaveRoleSlugs: []string{}}, nil
		}
		return nil, err
	}
	if g.EnterRoleSlugs == nil {
		g.EnterRoleSlugs = []string{}
	}
	if g.LeaveRoleSlugs == nil {
		g.LeaveRoleSlugs = []string{}
	}
	return &g, nil
}

// ListStatusGatesForProject maps status id to gate.
func ListStatusGatesForProject(projectID int) (map[int]ProjectStatusGate, error) {
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	rows, err := pool.Query(context.Background(), `
		SELECT g.status_id, COALESCE(g.enter_role_slugs, '{}'), COALESCE(g.leave_role_slugs, '{}')
		FROM project_status_gates g
		JOIN project_statuses s ON s.id = g.status_id
		WHERE s.project_id = $1`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[int]ProjectStatusGate)
	for rows.Next() {
		var g ProjectStatusGate
		if err := rows.Scan(&g.StatusID, &g.EnterRoleSlugs, &g.LeaveRoleSlugs); err != nil {
			return nil, err
		}
		if g.EnterRoleSlugs == nil {
			g.EnterRoleSlugs = []string{}
		}
		if g.LeaveRoleSlugs == nil {
			g.LeaveRoleSlugs = []string{}
		}
		out[g.StatusID] = g
	}
	return out, rows.Err()
}

// UpsertStatusGate stores enter/leave role lists for a status.
func UpsertStatusGate(statusID int, enter, leave []string) (*ProjectStatusGate, error) {
	if enter == nil {
		enter = []string{}
	}
	if leave == nil {
		leave = []string{}
	}
	pool, err := OpenDatabase()
	if err != nil {
		return nil, err
	}
	defer CloseDatabase(pool)

	var g ProjectStatusGate
	err = pool.QueryRow(context.Background(), `
		INSERT INTO project_status_gates (status_id, enter_role_slugs, leave_role_slugs)
		VALUES ($1, $2, $3)
		ON CONFLICT (status_id) DO UPDATE
		SET enter_role_slugs = EXCLUDED.enter_role_slugs,
		    leave_role_slugs = EXCLUDED.leave_role_slugs
		RETURNING status_id, COALESCE(enter_role_slugs, '{}'), COALESCE(leave_role_slugs, '{}')`,
		statusID, enter, leave).Scan(&g.StatusID, &g.EnterRoleSlugs, &g.LeaveRoleSlugs)
	if err != nil {
		return nil, err
	}
	if g.EnterRoleSlugs == nil {
		g.EnterRoleSlugs = []string{}
	}
	if g.LeaveRoleSlugs == nil {
		g.LeaveRoleSlugs = []string{}
	}
	return &g, nil
}

func slugInList(slugs []string, slug string) bool {
	for _, s := range slugs {
		if strings.EqualFold(strings.TrimSpace(s), slug) {
			return true
		}
	}
	return false
}

// StatusMoveAllowedByGate reports whether role may leave fromID and enter toID.
// Empty lists are unrestricted. Owner / project:manage is not applied here.
func StatusMoveAllowedByGate(fromGate, toGate *ProjectStatusGate, role string) (leaveOK, enterOK bool) {
	leaveOK = true
	enterOK = true
	// Rules are written by project managers, who bypass gates themselves.
	if role == RoleAutomation {
		return true, true
	}
	if fromGate != nil && len(fromGate.LeaveRoleSlugs) > 0 {
		leaveOK = slugInList(fromGate.LeaveRoleSlugs, role)
	}
	if toGate != nil && len(toGate.EnterRoleSlugs) > 0 {
		enterOK = slugInList(toGate.EnterRoleSlugs, role)
	}
	return leaveOK, enterOK
}

// ValidInviteRoleForProject reports whether a project can assign slug to a member.
func ValidInviteRoleForProject(projectID int, role string) bool {
	role = strings.TrimSpace(strings.ToLower(role))
	if role == "" || role == RoleOwner {
		return false
	}
	return ResolveRoleDef(projectID, role) != nil
}

// RoleCanWrite reports coarse write access. Prefer RoleCanWriteTask when a project id is known.
func RoleCanWrite(role string) bool {
	return RoleCanWriteTask(0, role)
}

// RoleCanManageProject reports whether the role may change settings for this project.
func RoleCanManageProject(projectID int, role string) bool {
	if role == RoleOwner {
		return true
	}
	return HasProjectPerm(projectID, role, PermProjectManage)
}

// RoleCanManage reports whether the role may change project settings and membership.
func RoleCanManage(role string) bool {
	return RoleCanManageProject(0, role)
}

// HasOrgPerm reports whether an organization membership role includes perm.
func HasOrgPerm(orgID int, role, perm string) bool {
	role = strings.TrimSpace(strings.ToLower(role))
	perm = strings.TrimSpace(strings.ToLower(perm))
	if role == "" || perm == "" {
		return false
	}
	if role == RoleOwner {
		return ValidProjectPerm(perm)
	}
	def := ResolveOrgRoleDef(orgID, role)
	if def == nil {
		return false
	}
	return permListContains(def.Permissions, perm)
}

// RoleCanManageOrganization reports whether the role may change org members and roles.
func RoleCanManageOrganization(orgID int, role string) bool {
	if role == RoleOwner {
		return true
	}
	return HasOrgPerm(orgID, role, PermProjectManage)
}

// ValidInviteRoleForOrg reports whether an org can assign slug to a member.
func ValidInviteRoleForOrg(orgID int, role string) bool {
	role = strings.TrimSpace(strings.ToLower(role))
	if role == "" || role == RoleOwner {
		return false
	}
	return ResolveOrgRoleDef(orgID, role) != nil
}

// OrgRoleDisplayName returns the human label for an org membership slug.
func OrgRoleDisplayName(orgID int, role string) string {
	def := ResolveOrgRoleDef(orgID, role)
	if def != nil && def.OrganizationID == nil {
		if name := organizationRoleLabel(orgID, def.Slug); name != "" {
			return name
		}
	}
	if def == nil || strings.TrimSpace(def.Name) == "" {
		return role
	}
	return def.Name
}
