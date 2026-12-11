package storage

import (
	"context"
	"fmt"
)

// RunMigrations creates required tables and applies migrations, in dependency
// order, on every startup. There is no record of which migrations have run, so
// each step must be safe to re-run. A failing step is logged and the rest still
// run; if any step fails, it returns an error counting the failures.
func RunMigrations() error {
	errCount := 0

	if err := CreateUsersTable(); err != nil {
		fmt.Printf("migration: CreateUsersTable failed: %v\n", err)
		errCount++
	}
	if err := CreateRolesTable(); err != nil {
		fmt.Printf("migration: CreateRolesTable failed: %v\n", err)
		errCount++
	}
	if err := CreateInvitesTable(); err != nil {
		fmt.Printf("migration: CreateInvitesTable failed: %v\n", err)
		errCount++
	}
	if err := CreateTasksTable(); err != nil {
		fmt.Printf("migration: CreateTasksTable failed: %v\n", err)
		errCount++
	}
	// Ensure projects table exists
	if err := CreateProjectsTable(); err != nil {
		fmt.Printf("migration: CreateProjectsTable failed: %v\n", err)
		errCount++
	}
	// Every project read selects local_agents_enabled, so add it before anything reads projects.
	if err := MigrateProjectsAddLocalAgents(); err != nil {
		fmt.Printf("migration: MigrateProjectsAddLocalAgents failed: %v\n", err)
		errCount++
	}

	// Non-breaking column migrations
	if err := MigrateUsersAddTimezone(); err != nil {
		fmt.Printf("migration: MigrateUsersAddTimezone failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersAddName(); err != nil {
		fmt.Printf("migration: MigrateUsersAddName failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersAddItemsPerPage(); err != nil {
		fmt.Printf("migration: MigrateUsersAddItemsPerPage failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersAddIsBanned(); err != nil {
		fmt.Printf("migration: MigrateUsersAddIsBanned failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersAddCalendarToken(); err != nil {
		fmt.Printf("migration: MigrateUsersAddCalendarToken failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersRemoveDigestSettings(); err != nil {
		fmt.Printf("migration: MigrateUsersRemoveDigestSettings failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersAddAllowProjectInvites(); err != nil {
		fmt.Printf("migration: MigrateUsersAddAllowProjectInvites failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersAddHomeSplitView(); err != nil {
		fmt.Printf("migration: MigrateUsersAddHomeSplitView failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersUsernames(); err != nil {
		fmt.Printf("migration: MigrateUsersUsernames failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersAddMFA(); err != nil {
		fmt.Printf("migration: MigrateUsersAddMFA failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersAddAvatarURL(); err != nil {
		fmt.Printf("migration: MigrateUsersAddAvatarURL failed: %v\n", err)
		errCount++
	}
	if err := CreateMFARecoveryCodesTable(); err != nil {
		fmt.Printf("migration: CreateMFARecoveryCodesTable failed: %v\n", err)
		errCount++
	}
	if err := MigrateTasksAddIsFavorite(); err != nil {
		fmt.Printf("migration: MigrateTasksAddIsFavorite failed: %v\n", err)
		errCount++
	}
	if err := MigrateTasksAddPosition(); err != nil {
		fmt.Printf("migration: MigrateTasksAddPosition failed: %v\n", err)
		errCount++
	}
	// Add project_id column to tasks (nullable)
	if err := MigrateTasksAddProjectID(); err != nil {
		fmt.Printf("migration: MigrateTasksAddProjectID failed: %v\n", err)
		errCount++
	}
	// Add date_modified column to tasks
	if err := MigrateTasksAddDateModified(); err != nil {
		fmt.Printf("migration: MigrateTasksAddDateModified failed: %v\n", err)
		errCount++
	}
	// Add due_date column to tasks
	if err := MigrateTasksAddDueDate(); err != nil {
		fmt.Printf("migration: MigrateTasksAddDueDate failed: %v\n", err)
		errCount++
	}
	if err := MigrateTasksAddPriority(); err != nil {
		fmt.Printf("migration: MigrateTasksAddPriority failed: %v\n", err)
		errCount++
	}
	if err := MigrateTasksAddParentID(); err != nil {
		fmt.Printf("migration: MigrateTasksAddParentID failed: %v\n", err)
		errCount++
	}
	if err := CreateTagsTables(); err != nil {
		fmt.Printf("migration: CreateTagsTables failed: %v\n", err)
		errCount++
	}
	if err := MigrateTagsAddProjectID(); err != nil {
		fmt.Printf("migration: MigrateTagsAddProjectID failed: %v\n", err)
		errCount++
	}
	if err := MigrateTagsAddProtected(); err != nil {
		fmt.Printf("migration: MigrateTagsAddProtected failed: %v\n", err)
		errCount++
	}
	if err := CreateTaskEventsTable(); err != nil {
		fmt.Printf("migration: CreateTaskEventsTable failed: %v\n", err)
		errCount++
	}
	if err := CreateSavedViewsTable(); err != nil {
		fmt.Printf("migration: CreateSavedViewsTable failed: %v\n", err)
		errCount++
	}

	// Ensure site_settings table exists
	if err := CreateSiteSettingsTable(); err != nil {
		fmt.Printf("migration: CreateSiteSettingsTable failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddRegistrationOptions(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddRegistrationOptions failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddMetaDescription(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddMetaDescription failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddGlobalAnnouncement(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddGlobalAnnouncement failed: %v\n", err)
		errCount++
	}

	if err := CreateSavedViewsTable(); err != nil {
		fmt.Printf("migration: CreateSavedViewsTable failed: %v\n", err)
		errCount++
	}

	if err := MigrateSiteSettingsAddEnableAPI(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddEnableAPI failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddEmailSettings(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddEmailSettings failed: %v\n", err)
		errCount++
	}
	if err := MaybeImportEmailSettingsFromEnv(); err != nil {
		fmt.Printf("migration: MaybeImportEmailSettingsFromEnv failed: %v\n", err)
		errCount++
	}

	if err := CreateAPIKeysTable(); err != nil {
		fmt.Printf("migration: CreateAPIKeysTable failed: %v\n", err)
		errCount++
	}

	if err := CreateProjectSharingTables(); err != nil {
		fmt.Printf("migration: CreateProjectSharingTables failed: %v\n", err)
		errCount++
	}
	if err := CreateProjectPinsTable(); err != nil {
		fmt.Printf("migration: CreateProjectPinsTable failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectMemberRoleConstraints(); err != nil {
		fmt.Printf("migration: MigrateProjectMemberRoleConstraints failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectOwnersToMembers(); err != nil {
		fmt.Printf("migration: MigrateProjectOwnersToMembers failed: %v\n", err)
		errCount++
	}
	if err := MigrateShareLinksDropTagScope(); err != nil {
		fmt.Printf("migration: MigrateShareLinksDropTagScope failed: %v\n", err)
		errCount++
	}

	if err := MigrateProjectsAddWorkflowMode(); err != nil {
		fmt.Printf("migration: MigrateProjectsAddWorkflowMode failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectsAddDescriptionAndPosition(); err != nil {
		fmt.Printf("migration: MigrateProjectsAddDescriptionAndPosition failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectsAddArchived(); err != nil {
		fmt.Printf("migration: MigrateProjectsAddArchived failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectsAddIsTemplate(); err != nil {
		fmt.Printf("migration: MigrateProjectsAddIsTemplate failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectsAddBacklogName(); err != nil {
		fmt.Printf("migration: MigrateProjectsAddBacklogName failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectsAddBacklogDescription(); err != nil {
		fmt.Printf("migration: MigrateProjectsAddBacklogDescription failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectsAddAutoSprintSettings(); err != nil {
		fmt.Printf("migration: MigrateProjectsAddAutoSprintSettings failed: %v\n", err)
		errCount++
	}
	if err := CreateProjectWorkflowTables(); err != nil {
		fmt.Printf("migration: CreateProjectWorkflowTables failed: %v\n", err)
		errCount++
	}
	if err := CreateOrganizationTables(); err != nil {
		fmt.Printf("migration: CreateOrganizationTables failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectsAddOrganization(); err != nil {
		fmt.Printf("migration: MigrateProjectsAddOrganization failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectsAddOrgImport(); err != nil {
		fmt.Printf("migration: MigrateProjectsAddOrgImport failed: %v\n", err)
		errCount++
	}
	if err := CreateProjectRoleTables(); err != nil {
		fmt.Printf("migration: CreateProjectRoleTables failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectRoleDefsAddOrganizationID(); err != nil {
		fmt.Printf("migration: MigrateProjectRoleDefsAddOrganizationID failed: %v\n", err)
		errCount++
	}
	if err := SeedDefaultProjectRoles(); err != nil {
		fmt.Printf("migration: SeedDefaultProjectRoles failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectStatusesAddDescription(); err != nil {
		fmt.Printf("migration: MigrateProjectStatusesAddDescription failed: %v\n", err)
		errCount++
	}
	if err := MigrateTasksAddWorkflowFields(); err != nil {
		fmt.Printf("migration: MigrateTasksAddWorkflowFields failed: %v\n", err)
		errCount++
	}
	if err := MigrateTasksAddClaimedBy(); err != nil {
		fmt.Printf("migration: MigrateTasksAddClaimedBy failed: %v\n", err)
		errCount++
	}
	if err := CreateProjectSprintsTable(); err != nil {
		fmt.Printf("migration: CreateProjectSprintsTable failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectSprintsAddDescription(); err != nil {
		fmt.Printf("migration: MigrateProjectSprintsAddDescription failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectSprintsAddLockDate(); err != nil {
		fmt.Printf("migration: MigrateProjectSprintsAddLockDate failed: %v\n", err)
		errCount++
	}
	if err := MigrateProjectSprintsAllowDateless(); err != nil {
		fmt.Printf("migration: MigrateProjectSprintsAllowDateless failed: %v\n", err)
		errCount++
	}
	if err := MigrateTasksAddSprintID(); err != nil {
		fmt.Printf("migration: MigrateTasksAddSprintID failed: %v\n", err)
		errCount++
	}
	if err := CreateUserNotificationsTable(); err != nil {
		fmt.Printf("migration: CreateUserNotificationsTable failed: %v\n", err)
		errCount++
	}
	if err := CreateUserNotificationOptOutsTable(); err != nil {
		fmt.Printf("migration: CreateUserNotificationOptOutsTable failed: %v\n", err)
		errCount++
	}
	if err := MigrateTasksAddTrash(); err != nil {
		fmt.Printf("migration: MigrateTasksAddTrash failed: %v\n", err)
		errCount++
	}
	if err := CreateNotificationEmailTables(); err != nil {
		fmt.Printf("migration: CreateNotificationEmailTables failed: %v\n", err)
		errCount++
	}
	if err := CreateTaskCommentsTable(); err != nil {
		fmt.Printf("migration: CreateTaskCommentsTable failed: %v\n", err)
		errCount++
	}
	if err := MigrateCommentReactions(); err != nil {
		fmt.Printf("migration: MigrateCommentReactions failed: %v\n", err)
		errCount++
	}

	if err := CreateGitHubTables(); err != nil {
		fmt.Printf("migration: CreateGitHubTables failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddGitHubOAuth(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddGitHubOAuth failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddJoinRequests(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddJoinRequests failed: %v\n", err)
		errCount++
	}
	if err := CreateJoinRequestsTable(); err != nil {
		fmt.Printf("migration: CreateJoinRequestsTable failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddEmailAuditRetention(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddEmailAuditRetention failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddImageHosting(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddImageHosting failed: %v\n", err)
		errCount++
	}
	if err := CreateEmailAuditTable(); err != nil {
		fmt.Printf("migration: CreateEmailAuditTable failed: %v\n", err)
		errCount++
	}
	if err := MigrateEmailAuditAddRateLimitedStatus(); err != nil {
		fmt.Printf("migration: MigrateEmailAuditAddRateLimitedStatus failed: %v\n", err)
		errCount++
	}
	if err := CreateAdminEventsTable(); err != nil {
		fmt.Printf("migration: CreateAdminEventsTable failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddAuditRetention(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddAuditRetention failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddUserInvitesAndExpiration(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddUserInvitesAndExpiration failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddInboundWebhooks(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddInboundWebhooks failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddTaskTextLimits(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddTaskTextLimits failed: %v\n", err)
		errCount++
	}
	if err := MigrateInvitesAddFields(); err != nil {
		fmt.Printf("migration: MigrateInvitesAddFields failed: %v\n", err)
		errCount++
	}

	if err := CreateExtensionTables(); err != nil {
		fmt.Printf("migration: CreateExtensionTables failed: %v\n", err)
		errCount++
	}
	if err := CreateCustomFieldTables(); err != nil {
		fmt.Printf("migration: CreateCustomFieldTables failed: %v\n", err)
		errCount++
	}
	if err := CreateTaskRecurrenceTables(); err != nil {
		fmt.Printf("migration: CreateTaskRecurrenceTables failed: %v\n", err)
		errCount++
	}
	if err := CreateWatchAndLinkTables(); err != nil {
		fmt.Printf("migration: CreateWatchAndLinkTables failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersAddIsAgent(); err != nil {
		fmt.Printf("migration: MigrateUsersAddIsAgent failed: %v\n", err)
		errCount++
	}
	if err := CreateProjectAgentTables(); err != nil {
		fmt.Printf("migration: CreateProjectAgentTables failed: %v\n", err)
		errCount++
	}

	if err := MigrateUsersAddSessionVersion(); err != nil {
		fmt.Printf("migration: MigrateUsersAddSessionVersion failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersEmailCaseInsensitive(); err != nil {
		fmt.Printf("migration: MigrateUsersEmailCaseInsensitive failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersAddEmailVerified(); err != nil {
		fmt.Printf("migration: MigrateUsersAddEmailVerified failed: %v\n", err)
		errCount++
	}
	if err := CreateEmailVerificationsTable(); err != nil {
		fmt.Printf("migration: CreateEmailVerificationsTable failed: %v\n", err)
		errCount++
	}

	// Ensure password_reset table exists
	if err := CreatePasswordResetTable(); err != nil {
		fmt.Printf("migration: CreatePasswordResetTable failed: %v\n", err)
		errCount++
	}
	if err := MigratePasswordResetHashTokens(); err != nil {
		fmt.Printf("migration: MigratePasswordResetHashTokens failed: %v\n", err)
		errCount++
	}

	// Ensure 'admin' permission exists on the admin role
	if err := MigrateEnsureAdminPermission(); err != nil {
		fmt.Printf("migration: MigrateEnsureAdminPermission failed: %v\n", err)
		errCount++
	}

	// Ensure default 'user' role exists for signups
	if err := MigrateEnsureUserRole(); err != nil {
		fmt.Printf("migration: MigrateEnsureUserRole failed: %v\n", err)
		errCount++
	}

	// Ensure tasks.user_id foreign key exists
	if err := MigrateTasksUserFK(); err != nil {
		fmt.Printf("migration: MigrateTasksUserFK failed: %v\n", err)
		errCount++
	}

	// Project automation rules and the protected @automation account (needs the 'user' role).
	if err := CreateAutomationTables(); err != nil {
		fmt.Printf("migration: CreateAutomationTables failed: %v\n", err)
		errCount++
	} else if _, err := EnsureSystemUser(); err != nil {
		fmt.Printf("migration: EnsureSystemUser failed: %v\n", err)
		errCount++
	}

	if err := CreateTaskTemplatesTable(); err != nil {
		fmt.Printf("migration: CreateTaskTemplatesTable failed: %v\n", err)
		errCount++
	}
	if err := CreateTaskAttachmentsTable(); err != nil {
		fmt.Printf("migration: CreateTaskAttachmentsTable failed: %v\n", err)
		errCount++
	}
	if err := CreateFeedbackTables(); err != nil {
		fmt.Printf("migration: CreateFeedbackTables failed: %v\n", err)
		errCount++
	}

	// Last, so every table that can reference a role slug exists.
	if err := MigrateLegacySiteRoles(); err != nil {
		fmt.Printf("migration: MigrateLegacySiteRoles failed: %v\n", err)
		errCount++
	}
	if err := EnsureSearchIndexes(); err != nil {
		fmt.Printf("migration: EnsureSearchIndexes failed: %v\n", err)
		errCount++
	}
	if err := MigrateGrantInsightsPeopleToManagers(); err != nil {
		fmt.Printf("migration: MigrateGrantInsightsPeopleToManagers failed: %v\n", err)
		errCount++
	}
	if err := MigrateGrantQueriesManageToManagers(); err != nil {
		fmt.Printf("migration: MigrateGrantQueriesManageToManagers failed: %v\n", err)
		errCount++
	}
	if err := MigrateGrantSiteCreatePermissions(); err != nil {
		fmt.Printf("migration: MigrateGrantSiteCreatePermissions failed: %v\n", err)
		errCount++
	}
	if err := MigrateGrantAgentPermissions(); err != nil {
		fmt.Printf("migration: MigrateGrantAgentPermissions failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddSiteMode(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddSiteMode failed: %v\n", err)
		errCount++
	}
	if err := MigrateOrganizationsAddCompany(); err != nil {
		fmt.Printf("migration: MigrateOrganizationsAddCompany failed: %v\n", err)
		errCount++
	}
	if err := MigrateCompanyProjectAccess(); err != nil {
		fmt.Printf("migration: MigrateCompanyProjectAccess failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddOwner(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddOwner failed: %v\n", err)
		errCount++
	}
	if err := MigrateRolesAddDisplayName(); err != nil {
		fmt.Printf("migration: MigrateRolesAddDisplayName failed: %v\n", err)
		errCount++
	}
	if err := MigrateUsersAddNames(); err != nil {
		fmt.Printf("migration: MigrateUsersAddNames failed: %v\n", err)
		errCount++
	}
	if err := MigrateSiteSettingsAddCompanyHome(); err != nil {
		fmt.Printf("migration: MigrateSiteSettingsAddCompanyHome failed: %v\n", err)
		errCount++
	}
	if err := CreateProjectSlugTables(); err != nil {
		fmt.Printf("migration: CreateProjectSlugTables failed: %v\n", err)
		errCount++
	} else if err := MigrateBackfillProjectSlugs(); err != nil {
		fmt.Printf("migration: MigrateBackfillProjectSlugs failed: %v\n", err)
		errCount++
	}
	// Needs organizations and projects.organization_id, so it runs after them.
	if err := MigrateProjectStatusUpdates(); err != nil {
		fmt.Printf("migration: MigrateProjectStatusUpdates failed: %v\n", err)
		errCount++
	}
	if err := MigrateSavedViewsForQueries(); err != nil {
		fmt.Printf("migration: MigrateSavedViewsForQueries failed: %v\n", err)
		errCount++
	}
	if err := MigrateSSO(); err != nil {
		fmt.Printf("migration: MigrateSSO failed: %v\n", err)
		errCount++
	}
	if err := MigrateSecurityPolicy(); err != nil {
		fmt.Printf("migration: MigrateSecurityPolicy failed: %v\n", err)
		errCount++
	}

	if err := CreatePasskeyTables(); err != nil {
		fmt.Printf("migration: CreatePasskeyTables failed: %v\n", err)
		errCount++
	}

	if err := MigrateGuests(); err != nil {
		fmt.Printf("migration: MigrateGuests failed: %v\n", err)
		errCount++
	}
	if err := MigrateMaintenance(); err != nil {
		fmt.Printf("migration: MigrateMaintenance failed: %v\n", err)
		errCount++
	}
	if err := MigrateAuditStream(); err != nil {
		fmt.Printf("migration: MigrateAuditStream failed: %v\n", err)
		errCount++
	}

	if err := MigrateTasksAddReviewer(); err != nil {
		fmt.Printf("migration: MigrateTasksAddReviewer failed: %v\n", err)
		errCount++
	}

	if err := MigrateTasksAddStartDate(); err != nil {
		fmt.Printf("migration: MigrateTasksAddStartDate failed: %v\n", err)
		errCount++
	}

	if err := CreateTaskSnoozesTable(); err != nil {
		fmt.Printf("migration: CreateTaskSnoozesTable failed: %v\n", err)
		errCount++
	}

	if err := CreateRequestFormTables(); err != nil {
		fmt.Printf("migration: CreateRequestFormTables failed: %v\n", err)
		errCount++
	}

	if err := MigrateUsersAddOnboarding(); err != nil {
		fmt.Printf("migration: MigrateUsersAddOnboarding failed: %v\n", err)
		errCount++
	}

	// Needs project_members, tasks (claims, reviewers), custom fields and watches.
	if err := MigrateReleaseLostProjectAccess(); err != nil {
		fmt.Printf("migration: MigrateReleaseLostProjectAccess failed: %v\n", err)
		errCount++
	}

	// Needs projects, users and project_sprints.
	if err := CreateCeremonyTables(); err != nil {
		fmt.Printf("migration: CreateCeremonyTables failed: %v\n", err)
		errCount++
	}
	if err := CreateCeremonyItemTables(); err != nil {
		fmt.Printf("migration: CreateCeremonyItemTables failed: %v\n", err)
		errCount++
	}

	// Needs tasks, projects, task_templates and custom_field_values.
	if err := MigrateTasksAddEstimateHours(); err != nil {
		fmt.Printf("migration: MigrateTasksAddEstimateHours failed: %v\n", err)
		errCount++
	}

	// Needs task_time_entries, tasks and users.
	if err := CreateTimeBlockTables(); err != nil {
		fmt.Printf("migration: CreateTimeBlockTables failed: %v\n", err)
		errCount++
	}

	// Needs tasks and tags.
	if err := MigrateSearchWords(); err != nil {
		fmt.Printf("migration: MigrateSearchWords failed: %v\n", err)
		errCount++
	}
	// Needs tasks, task_tags, custom_field_values and task_recurrence.
	if err := MigrateTasksAddVersion(); err != nil {
		fmt.Printf("migration: MigrateTasksAddVersion failed: %v\n", err)
		errCount++
	}
	if err := CreateChatServersTables(); err != nil {
		fmt.Printf("migration: CreateChatServersTables failed: %v\n", err)
		errCount++
	}
	// Needs task_comments, api_keys and user_notifications.
	if err := MigrateLocalAgentAttribution(); err != nil {
		fmt.Printf("migration: MigrateLocalAgentAttribution failed: %v\n", err)
		errCount++
	}
	// Needs project_role_defs and roles, after every step that seeds roles.
	if err := MigrateGrantLocalAgentsUse(); err != nil {
		fmt.Printf("migration: MigrateGrantLocalAgentsUse failed: %v\n", err)
		errCount++
	}

	if errCount == 0 {
		return nil
	}
	return fmt.Errorf("migrations completed with %d errors (see logs)", errCount)
}

// MigrateEnsureAdminPermission ensures the roles table contains an 'admin' role
// and that its permissions array includes the "admin" permission.
func MigrateEnsureAdminPermission() error {
	pool, err := OpenDatabase()
	if err != nil {
		return fmt.Errorf("failed to open database: %v", err)
	}
	defer CloseDatabase(pool)

	// Required permissions for admin role
	required := []string{"add", "edit", "delete", "viewall", "createinvites", "admin"}

	// Try to read existing permissions for role 'admin'
	var perms []string
	err = pool.QueryRow(context.Background(), "SELECT permissions FROM roles WHERE name = 'admin'").Scan(&perms)
	if err != nil {
		// Role doesn't exist (or other error) — attempt to create it with full permission set
		_, insErr := pool.Exec(context.Background(), "INSERT INTO roles (name, permissions) VALUES ($1, $2)", "admin", required)
		if insErr != nil {
			return fmt.Errorf("failed to create admin role: %v (scan error: %v)", insErr, err)
		}
		return nil
	}

	// Compute missing permissions and append them individually to avoid duplicates
	have := map[string]bool{}
	for _, p := range perms {
		have[p] = true
	}
	missing := make([]string, 0)
	for _, r := range required {
		if !have[r] {
			missing = append(missing, r)
		}
	}
	if len(missing) == 0 {
		return nil
	}

	for _, m := range missing {
		// Append only if not present (WHERE clause protects against duplicates)
		_, err = pool.Exec(context.Background(), "UPDATE roles SET permissions = array_append(permissions, $1) WHERE name = 'admin' AND NOT (permissions @> $2)", m, []string{m})
		if err != nil {
			return fmt.Errorf("failed to append permission %s: %v", m, err)
		}
	}
	return nil
}

// MigrateEnsureUserRole ensures the roles table contains a 'user' role with
// standard task permissions for new signups.
func MigrateEnsureUserRole() error {
	pool, err := OpenDatabase()
	if err != nil {
		return fmt.Errorf("failed to open database: %v", err)
	}
	defer CloseDatabase(pool)

	perms := []string{"add", "edit", "delete"}
	var existingID int
	err = pool.QueryRow(context.Background(), "SELECT id FROM roles WHERE name = 'user'").Scan(&existingID)
	if err == nil {
		return nil
	}

	_, insErr := pool.Exec(context.Background(), "INSERT INTO roles (name, permissions) VALUES ($1, $2)", "user", perms)
	if insErr != nil {
		return fmt.Errorf("failed to create user role: %v", insErr)
	}
	return nil
}

// MigrateTasksUserFK adds a foreign key from tasks.user_id to users.id when missing.
func MigrateTasksUserFK() error {
	pool, err := OpenDatabase()
	if err != nil {
		return fmt.Errorf("failed to open database: %v", err)
	}
	defer CloseDatabase(pool)

	var exists bool
	err = pool.QueryRow(context.Background(),
		"SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_tasks_users')",
	).Scan(&exists)
	if err != nil {
		return fmt.Errorf("failed to check tasks user fk: %v", err)
	}
	if exists {
		return nil
	}

	_, err = pool.Exec(context.Background(), "ALTER TABLE tasks ADD COLUMN IF NOT EXISTS user_id INTEGER")
	if err != nil {
		return fmt.Errorf("failed to ensure user_id column on tasks: %v", err)
	}

	_, err = pool.Exec(context.Background(),
		"ALTER TABLE tasks ADD CONSTRAINT fk_tasks_users FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE",
	)
	if err != nil {
		return fmt.Errorf("failed to add tasks user foreign key: %v", err)
	}
	return nil
}

// MigrateUsersAddAvatarURL adds the avatar_url column to users when missing.
func MigrateUsersAddAvatarURL() error {
	pool, err := OpenDatabase()
	if err != nil {
		return fmt.Errorf("failed to open database: %v", err)
	}
	defer CloseDatabase(pool)

	_, err = pool.Exec(context.Background(),
		"ALTER TABLE users ADD COLUMN IF NOT EXISTS avatar_url TEXT DEFAULT ''")
	if err != nil {
		return fmt.Errorf("failed to ensure avatar_url column on users: %v", err)
	}
	return nil
}

// MigrateInvitesAddFields adds created_by, created_at, expires_at, and is_join_request columns to invites.
func MigrateInvitesAddFields() error {
	pool, err := OpenDatabase()
	if err != nil {
		return fmt.Errorf("failed to open database: %v", err)
	}
	defer CloseDatabase(pool)

	queries := []string{
		"ALTER TABLE invites ADD COLUMN IF NOT EXISTS created_by INTEGER REFERENCES users(id) ON DELETE SET NULL",
		"ALTER TABLE invites ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()",
		"ALTER TABLE invites ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ",
		"ALTER TABLE invites ADD COLUMN IF NOT EXISTS is_join_request BOOLEAN NOT NULL DEFAULT FALSE",
		`UPDATE invites SET is_join_request = TRUE 
		 WHERE id IN (SELECT invite_id FROM join_requests WHERE invite_id IS NOT NULL)`,
	}
	for _, q := range queries {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			return fmt.Errorf("migration failed on %q: %w", q, err)
		}
	}
	return nil
}
