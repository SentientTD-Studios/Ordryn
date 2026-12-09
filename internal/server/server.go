package server

import (
	"GoTodo/internal/domain"
	"GoTodo/internal/extensions"
	"GoTodo/internal/hooks"
	"GoTodo/internal/live"
	"GoTodo/internal/mailer"
	"GoTodo/internal/metrics"
	"GoTodo/internal/server/handlers"
	"GoTodo/internal/server/utils"
	"GoTodo/internal/sessionstore"
	"GoTodo/internal/statestore"
	"GoTodo/internal/storage"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

func serveFavicon(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "internal/server/public/favicon.svg")
}

func routePaths() []string {
	base := utils.PublicPathPrefix()
	if base == "" {
		return []string{""}
	}
	return []string{"", base}
}

func handle(path string, fn http.HandlerFunc) {
	http.HandleFunc(path, fn)
}

func handleBoth(suffix string, fn http.HandlerFunc) {
	for _, prefix := range routePaths() {
		handle(prefix+suffix, fn)
	}
}

// handleAPI registers a REST path on the canonical /api/v2 prefix and the
// /api/v1 compatibility alias, including BASE_PATH mounts. Every API route
// rejects state-changing requests sent from other websites, and writes from
// non-admins while the site is in maintenance mode.
func handleAPI(suffix string, fn http.HandlerFunc) {
	fn = metrics.Instrument(suffix, utils.RejectCrossSite(utils.MaintenanceGuard(fn)))
	handleBoth("/api/v2"+suffix, fn)
	handleBoth("/api/v1"+suffix, fn)
}

func StartServer() error {
	if err := utils.LoadRuntimeConfig(); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	sessionstore.Configure()

	mode := utils.ResolveMode(os.Args[1:])
	utils.SetRuntimeMode(mode)

	host := os.Getenv("HOST")
	if host == "" {
		host = "127.0.0.1"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := net.JoinHostPort(host, port)
	//addr := fmt.Sprintf(":%s", port)

	store, err := statestore.Init(context.Background())
	if err != nil {
		return err
	}
	fmt.Printf("State store: %s\n", store.Backend())
	live.Init(store)

	if err := storage.RunMigrations(); err != nil {
		fmt.Printf("Warning: migrations completed with errors: %v\n", err)
	}
	handlers.CheckRegistrationConfig()

	extensions.Load()
	if err := domain.SyncCustomFieldDefs(); err != nil {
		fmt.Printf("Warning: custom field sync failed: %v\n", err)
	}

	utils.CheckNetworkConfig()
	announceSetup(mode)
	// Creates the company once the first account exists and enrolls anyone missed.
	if err := storage.EnsureCompanyReady(); err != nil {
		fmt.Printf("Warning: company setup failed: %v\n", err)
	}

	mailer.SetAuditor(storage.RecordEmailAudit)
	storage.StartEmailAuditPurgeWorker()
	storage.StartAuditPurgeWorker()
	storage.StartTrashPurgeWorker()
	domain.StartAutoSprintWorker()
	hooks.StartOverdueHookWorker()
	hooks.StartDeliveryWorker()
	domain.StartAgentDispatcher()
	hooks.StartChatSink()
	domain.StartAutomation()
	domain.StartDueReminderWorker()
	domain.StartNotificationEmailWorker()
	domain.StartBackupWorker()
	domain.StartAuditStreamer()

	registerAPIV1Routes()

	if mode == utils.ModeFull {
		if err := handlers.PreloadChangelog(); err != nil {
			fmt.Printf("Warning: Preloading changelog failed: %v\n", err)
		}
		registerSPARoutes()
		registerFullModeRoutes()
	}

	fmt.Printf("Starting server on %s (mode=%s)\n", addr, mode)
	return newHTTPServer(addr, utils.SecurityHeadersMiddleware(http.DefaultServeMux)).ListenAndServe()
}

// newHTTPServer sets connection-level timeouts so slow or abandoned clients
// can't hold sockets and goroutines open forever. There is deliberately no
// WriteTimeout or ReadTimeout: /api/v2/events is a long-lived SSE stream, and
// backup downloads and uploads can legitimately take minutes.
func newHTTPServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}

func registerAPIV1Routes() {
	// Prometheus scrape target; 404 unless METRICS_TOKEN is set.
	handleBoth("/metrics", handlers.Metrics)
	handleAPI("/health", handlers.APIV1Health)
	handleAPI("/site", handlers.APIV1Site)
	handleAPI("/setup", utils.AuthPublicChain(handlers.APIV1Setup))

	authPublic := utils.AuthPublicChain
	handleAPI("/auth/register", authPublic(handlers.APIV1AuthRegister))
	handleAPI("/auth/login", authPublic(handlers.APIV1AuthLogin))
	handleAPI("/auth/mfa/verify", authPublic(handlers.APIV1AuthMFAVerify))
	handleAPI("/auth/passkey/begin", authPublic(handlers.APIV1AuthPasskeyBegin))
	handleAPI("/auth/passkey/finish", authPublic(handlers.APIV1AuthPasskeyFinish))
	handleAPI("/auth/logout", handlers.APIV1AuthLogout)
	handleAPI("/auth/username-available", authPublic(handlers.APIV1UsernameAvailable))
	handleAPI("/auth/forgot-password", utils.RateLimitMiddleware(5, 0.05, 900, utils.KeyByIP)(handlers.APIV1ForgotPassword))
	handleAPI("/join-requests", utils.NotInCompanyMode(utils.RateLimitMiddleware(5, 0.05, 900, utils.KeyByIP)(handlers.APIV1JoinRequestsCreate)))
	handleAPI("/auth/reset-password", utils.RateLimitMiddleware(10, 0.1, 900, utils.KeyByIP)(handlers.APIV1ResetPasswordRouter))
	handleAPI("/auth/verify-email", authPublic(handlers.APIV1VerifyEmail))
	handleAPI("/auth/resend-verification", utils.RateLimitMiddleware(5, 0.05, 900, utils.KeyByIP)(handlers.APIV1ResendVerification))
	handleAPI("/me", utils.AuthMeChain(handlers.APIV1Me))
	// Endpoints that check a password or MFA code share a per-account budget;
	// password, MFA and sign-out changes also need a browser session, not an API
	// key: a leaked key must not be able to lock its owner out or keep access.
	handleAPI("/me/password", utils.AccountSecurityChain(utils.RequireBrowserSession(handlers.APIV1ChangePassword)))
	handleAPI("/me/sign-out-others", utils.AuthSessionChain(utils.RequireBrowserSession(handlers.APIV1SignOutOtherDevices)))
	handleAPI("/me/mfa", utils.AuthSessionChain(handlers.APIV1MeMFA))
	handleAPI("/me/mfa/setup", utils.AuthSessionChain(utils.RequireBrowserSession(handlers.APIV1MeMFASetup)))
	handleAPI("/me/mfa/enable", utils.AccountSecurityChain(utils.RequireBrowserSession(handlers.APIV1MeMFAEnable)))
	handleAPI("/me/mfa/disable", utils.AccountSecurityChain(utils.RequireBrowserSession(handlers.APIV1MeMFADisable)))
	handleAPI("/me/mfa/recovery-codes", utils.AccountSecurityChain(utils.RequireBrowserSession(handlers.APIV1MeMFARecoveryCodes)))
	handleAPI("/me/username", utils.AuthSessionChain(handlers.APIV1ClaimUsername))
	handleAPI("/me/avatar", utils.AuthSessionChain(handlers.APIV1MeAvatar))
	handleAPI("/me/passkeys", utils.AuthSessionChain(handlers.APIV1MePasskeys))
	handleAPI("/me/passkeys/", utils.AuthSessionChain(handlers.APIV1MePasskeys))
	handleAPI("/me/onboarding", utils.AuthSessionChain(handlers.APIV1MeOnboarding))
	handleAPI("/me/notification-preferences", utils.AuthSessionChain(handlers.APIV1MeNotificationPreferences))
	handleAPI("/me/github", utils.AuthSessionChain(handlers.APIV1MeGitHub))
	handleAPI("/me/github/pat", utils.AuthSessionChain(handlers.APIV1MeGitHubPAT))
	handleAPI("/me/github/oauth/start", utils.AuthSessionChain(handlers.APIV1MeGitHubOAuthStart))
	handleAPI("/me/extensions", utils.AuthSessionChain(handlers.APIV1MeExtensions))
	handleAPI("/me/extensions/", utils.AuthSessionChain(handlers.APIV1MeExtensions))
	handleAPI("/auth/github/callback", utils.RateLimitMiddleware(20, 0.2, 300, utils.KeyByIP)(handlers.APIV1GitHubOAuthCallback))
	handleAPI("/auth/sso/start", utils.RateLimitMiddleware(20, 0.2, 300, utils.KeyByIP)(handlers.APIV1SSOStart))
	handleAPI("/auth/sso/callback", utils.RateLimitMiddleware(20, 0.2, 300, utils.KeyByIP)(handlers.APIV1SSOCallback))
	// Generous: GitHub sends from a shared pool of addresses, sometimes in bursts.
	handleAPI("/webhooks/github", utils.RateLimitMiddleware(120, 2.0, 60, utils.KeyByIP)(handlers.APIV1GitHubWebhook))
	handleAPI("/webhooks/inbound", utils.RateLimitMiddleware(30, 0.5, 60, utils.KeyByIP)(handlers.APIV1InboundWebhook))
	handleAPI("/ext/callback", utils.RateLimitMiddleware(60, 1.0, 60, utils.KeyByIPAndBearer)(handlers.APIV1ExtCallback))
	handleAPI("/api-keys", utils.AuthSessionChain(handlers.APIV1APIKeysRouter))
	handleAPI("/api-keys/", utils.AuthSessionChain(handlers.APIV1APIKeysRouter))

	devicePublic := handlers.DeviceAuthPublicChain
	handleAPI("/auth/device/code", devicePublic(handlers.APIDeviceCode))
	handleAPI("/auth/device/token", devicePublic(handlers.APIDeviceToken))
	handleAPI("/auth/device/status", utils.RequireAPIEnabled(utils.RequireStateStore(utils.RateLimitMiddleware(60, 1.0, 60, utils.KeyByIP)(handlers.APIV1DeviceStatus))))
	handleAPI("/auth/device/approve", utils.AuthSessionChain(utils.RequireBrowserSession(handlers.APIV1DeviceApprove)))
	handleAPI("/auth/device/deny", utils.AuthSessionChain(utils.RequireBrowserSession(handlers.APIV1DeviceDeny)))

	v1 := utils.APIChain
	handleAPI("/tasks", v1(handlers.APIV1TasksRouter))
	handleAPI("/tasks/", v1(handlers.APIV1TasksRouter))
	handleAPI("/notifications", v1(handlers.APIV1NotificationsRouter))
	handleAPI("/notifications/", v1(handlers.APIV1NotificationsRouter))
	handleAPI("/search", v1(handlers.APIV1Search))
	handleAPI("/users/search", v1(utils.RateLimitMiddleware(20, 0.4, 60, utils.KeyByUser)(handlers.APIV1UsersSearch)))
	handleAPI("/project-roles", v1(handlers.APIV1ProjectRolesCatalog))
	handleAPI("/organizations", v1(handlers.APIV1OrganizationsRouter))
	handleAPI("/organizations/", v1(handlers.APIV1OrganizationsRouter))
	handleAPI("/organization-invites", v1(handlers.APIV1OrganizationInvitesRouter))
	handleAPI("/organization-invites/", v1(handlers.APIV1OrganizationInvitesRouter))
	handleAPI("/projects", v1(handlers.APIV1ProjectsRouter))
	handleAPI("/projects/", v1(handlers.APIV1ProjectsRouter))
	handleAPI("/project-invites", v1(handlers.APIV1ProjectInvitesRouter))
	handleAPI("/project-invites/", v1(handlers.APIV1ProjectInvitesRouter))
	handleAPI("/share-links/view/", utils.RateLimitMiddleware(60, 1.0, 60, utils.KeyByIP)(handlers.APIV1ShareLinkViewPublic))
	// Password-gated public feedback boards: no session or API key; the handler
	// applies its own per-IP, per-visitor and per-board limits.
	handleAPI("/public/feedback/", handlers.APIV1PublicFeedback)
	handleAPI("/share-links", v1(handlers.APIV1ShareLinksRouter))
	handleAPI("/share-links/", v1(handlers.APIV1ShareLinksRouter))
	handleAPI("/tags", v1(handlers.APIV1TagsRouter))
	handleAPI("/tags/", v1(handlers.APIV1TagsRouter))
	handleAPI("/saved-views", v1(handlers.APIV1SavedViewsRouter))
	handleAPI("/saved-views/", v1(handlers.APIV1SavedViewsRouter))
	handleAPI("/queries/", v1(handlers.APIV1QueriesRouter))
	handleAPI("/task-templates", v1(handlers.APIV1TaskTemplatesRouter))
	handleAPI("/task-templates/", v1(handlers.APIV1TaskTemplatesRouter))
	handleAPI("/trash", v1(handlers.APIV1TrashRouter))
	handleAPI("/trash/", v1(handlers.APIV1TrashRouter))
	handleAPI("/dashboard", v1(handlers.APIV1Dashboard))
	handleAPI("/planner", v1(handlers.APIV1Planner))
	handleAPI("/forms/", v1(handlers.APIV1RequestForms))
	handleAPI("/events", v1(handlers.APIV1Events))
	handleAPI("/agent", v1(handlers.APIV1AgentRouter))
	handleAPI("/agent/", v1(handlers.APIV1AgentRouter))
	// MCP tool calls are replayed through the REST API, which applies the key's
	// normal rate limits; the envelope only gets a light per-key limit.
	handleAPI("/mcp", utils.RequireStateStore(utils.RequireSessionOrAPIKey(
		utils.RateLimitMiddleware(240, 4.0, 60, utils.KeyByIPAndBearer)(handlers.APIV1MCP))))
	handleAPI("/calendar", v1(handlers.APIV1CalendarRouter))
	handleAPI("/calendar/", v1(handlers.APIV1CalendarRouter))
	handleAPI("/time-blocks", v1(handlers.APIV1TimeBlocksRouter))
	handleAPI("/time-blocks/", v1(handlers.APIV1TimeBlocksRouter))
	handleAPI("/export", v1(handlers.APIV1Export))
	handleAPI("/import", v1(handlers.APIV1ImportRouter))
	handleAPI("/import/", v1(handlers.APIV1ImportRouter))
	handleAPI("/images", v1(handlers.APIV1Images))
	handleBoth("/uploads/", handlers.ServeLocalImage)
	handleAPI("/invites", utils.NotInCompanyMode(utils.InviteAPIChain(handlers.APIV1InvitesRouter)))
	handleAPI("/invites/", utils.NotInCompanyMode(utils.InviteAPIChain(handlers.APIV1InvitesRouter)))
	handleAPI("/admin/project-roles", utils.AdminAPIChain(handlers.APIV1AdminProjectRolesRouter))
	handleAPI("/admin/project-roles/", utils.AdminAPIChain(handlers.APIV1AdminProjectRolesRouter))
	handleAPI("/admin/settings", utils.SitePermAPIChain(storage.SitePermSettingsManage, handlers.APIV1AdminSettings))
	handleAPI("/admin/sso", utils.AdminAPIChain(handlers.APIV1AdminSSO))
	handleAPI("/admin/sso/test", utils.AdminAPIChain(handlers.APIV1AdminSSOTest))
	handleAPI("/admin/security-policy", utils.AdminAPIChain(handlers.APIV1AdminSecurityPolicy))
	handleAPI("/admin/maintenance", utils.AdminAPIChain(handlers.APIV1AdminMaintenance))
	handleAPI("/admin/system/health", utils.AdminAPIChain(handlers.APIV1AdminSystemHealth))
	handleAPI("/admin/backups", utils.AdminAPIChain(handlers.APIV1AdminBackups))
	handleAPI("/admin/backups/", utils.AdminAPIChain(handlers.APIV1AdminBackups))
	handleAPI("/admin/audit-stream", utils.AdminAPIChain(handlers.APIV1AdminAuditStream))
	handleAPI("/admin/audit-stream/test", utils.AdminAPIChain(handlers.APIV1AdminAuditStream))
	handleAPI("/admin/image-hosting/test", utils.AdminAPIChain(handlers.APIV1AdminImageHostingTest))
	// Admins only: chat server credentials can act as any user (directory,
	// project links, task creation), which is more than settings:manage grants.
	handleAPI("/admin/chat", utils.AdminAPIChain(handlers.APIV1AdminChatRouter))
	handleAPI("/admin/chat/", utils.AdminAPIChain(handlers.APIV1AdminChatRouter))
	handleAPI("/chat/directory", handlers.ChatDirectoryChain(handlers.APIV2ChatDirectory))
	handleAPI("/chat/projects", handlers.ChatEventsChain(handlers.APIV2ChatProjects))
	handleAPI("/chat/links/", handlers.ChatEventsChain(handlers.APIV2ChatLinks))
	handleAPI("/chat/events", handlers.ChatEventsChain(handlers.APIV2ChatEvents))
	handleAPI("/chat/accounts", handlers.ChatDirectoryChain(handlers.APIV2ChatAccounts))
	handleAPI("/company-home", v1(handlers.APIV1CompanyHome))
	handleAPI("/project-templates", v1(handlers.APIV1ProjectTemplatesRouter))
	handleAPI("/project-templates/", v1(handlers.APIV1ProjectTemplatesRouter))
	handleAPI("/portfolio", v1(handlers.APIV1Portfolio))
	handleAPI("/reports/", v1(handlers.APIV1ReportsRouter))
	handleAPI("/people", utils.APIChain(handlers.APIV1PeopleRouter))
	handleAPI("/people/", utils.APIChain(handlers.APIV1PeopleRouter))
	handleAPI("/admin/users", utils.AdminAPIChain(handlers.APIV1AdminUsersRouter))
	handleAPI("/admin/organization-memberships", utils.AdminAPIChain(handlers.APIV1AdminOrganizationMemberships))
	handleAPI("/admin/guest-policy", utils.AdminAPIChain(handlers.APIV1AdminGuestPolicy))
	handleAPI("/admin/users/", utils.AdminAPIChain(handlers.APIV1AdminUsersRouter))
	handleAPI("/admin/site-roles", utils.SitePermAPIChain(storage.SitePermRolesManage, handlers.APIV1AdminSiteRolesRouter))
	handleAPI("/admin/site-roles/", utils.SitePermAPIChain(storage.SitePermRolesManage, handlers.APIV1AdminSiteRolesRouter))
	handleAPI("/admin/join-requests", utils.NotInCompanyMode(utils.AdminAPIChain(handlers.APIV1AdminJoinRequestsRouter)))
	handleAPI("/admin/join-requests/", utils.NotInCompanyMode(utils.AdminAPIChain(handlers.APIV1AdminJoinRequestsRouter)))
	handleAPI("/admin/invites", utils.NotInCompanyMode(utils.AdminAPIChain(handlers.APIV1AdminInvitesRouter)))
	handleAPI("/admin/invites/", utils.NotInCompanyMode(utils.AdminAPIChain(handlers.APIV1AdminInvitesRouter)))
	handleAPI("/admin/email-audit", utils.SitePermAPIChain(storage.SitePermAuditView, handlers.APIV1AdminEmailAudit))
	handleAPI("/admin/comment-audit", utils.SitePermAPIChain(storage.SitePermAuditView, handlers.APIV1AdminCommentAuditRouter))
	handleAPI("/admin/comment-audit/", utils.SitePermAPIChain(storage.SitePermAuditView, handlers.APIV1AdminCommentAuditRouter))
	handleAPI("/admin/audit", utils.SitePermAPIChain(storage.SitePermAuditView, handlers.APIV1AdminAuditRouter))
	handleAPI("/admin/audit/", utils.SitePermAPIChain(storage.SitePermAuditView, handlers.APIV1AdminAuditRouter))
	handleAPI("/admin/extensions", utils.SitePermAPIChain(storage.SitePermSettingsManage, handlers.APIV1AdminExtensionsRouter))
	handleAPI("/admin/extensions/", utils.SitePermAPIChain(storage.SitePermSettingsManage, handlers.APIV1AdminExtensionsRouter))
	handleAPI("/extensions/", v1(handlers.APIV1ExtensionsStatic))
	handleAPI("/announcements/dismiss", utils.AuthSessionChain(handlers.APIV1DismissAnnouncement))

	handleBoth("/cal/", handlers.CalendarFeedHandler)
}

func registerFullModeRoutes() {
	handleBoth("/favicon.ico", serveFavicon)
	handleBoth("/changelog", handlers.ChangelogHandler)
	handleBoth("/openapi.yaml", handlers.OpenAPISpecHandler)
	handleBoth("/documentation/api/v2", documentationAPIV1Redirect)
	handleBoth("/documentation/api/v1", documentationAPIV1Redirect)

	// Aliases that are not Vue routes (SPA catch-all serves real routes directly).
	for from, to := range map[string]string{
		"/signup":         "/register",
		"/profile":        "/settings",
		"/password-reset": "/reset-password",
		"/createinvite":   "/invites",
	} {
		handleBoth(from, spaAliasRedirect(to))
	}
}

func spaAliasRedirect(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		target := utils.PublicPath(path)
		if q := r.URL.RawQuery; q != "" {
			target += "?" + q
		}
		http.Redirect(w, r, target, http.StatusTemporaryRedirect)
	}
}

// documentationAPIV1Redirect sends the legacy docs URL to the SPA API reference page.
// The OpenAPI contract remains at /openapi.yaml.
func documentationAPIV1Redirect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	target := utils.PublicPath("/docs/api/v2")
	if q := r.URL.RawQuery; q != "" {
		target += "?" + q
	}
	http.Redirect(w, r, target, http.StatusTemporaryRedirect)
}
