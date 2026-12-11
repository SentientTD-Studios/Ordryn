package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"GoTodo/internal/config"
	"GoTodo/internal/crypto/secret"
	"GoTodo/internal/domain"
	"GoTodo/internal/imagehost"
	"GoTodo/internal/server/utils"
	"GoTodo/internal/storage"
	"GoTodo/internal/version"
)

type adminSettingsJSON struct {
	SiteName                 string `json:"site_name"`
	DefaultTimezone          string `json:"default_timezone"`
	ShowChangelog            bool   `json:"show_changelog"`
	SiteVersion              string `json:"site_version"`
	EnableRegistration       bool   `json:"enable_registration"`
	InviteOnly               bool   `json:"invite_only"`
	EnableJoinRequests       bool   `json:"enable_join_requests"`
	MetaDescription          string `json:"meta_description"`
	EnableGlobalAnnouncement bool   `json:"enable_global_announcement"`
	GlobalAnnouncementText   string `json:"global_announcement_text"`
	EnableAPI                bool   `json:"enable_api"`
	EnableInboundWebhooks    bool   `json:"enable_inbound_webhooks"`
	AllowUserInvites         bool   `json:"allow_user_invites"`
	UserInviteLimit          int    `json:"user_invite_limit"`
	InviteExpirationDays     int    `json:"invite_expiration_days"`
	MaxDescriptionLength     int    `json:"max_description_length"`
	MaxCommentLength         int    `json:"max_comment_length"`

	NotificationEmailsEnabled bool  `json:"notification_emails_enabled"`
	TrashRetentionDays        int   `json:"trash_retention_days"`
	AttachmentsEnabled        bool  `json:"attachments_enabled"`
	AttachmentMaxBytes        int64 `json:"attachment_max_bytes"`

	// Stored on the member site role, not site_settings; admins can always create both.
	MembersCanCreateProjects      bool `json:"members_can_create_projects"`
	MembersCanCreateOrganizations bool `json:"members_can_create_organizations"`
	// AI agent permissions on the member site role; admins always have both.
	MembersCanUseLocalAgents   bool `json:"members_can_use_local_agents"`
	MembersCanAddProjectAgents bool `json:"members_can_add_project_agents"`

	// Ceremonies are built-in team ceremonies (refinement, ...) switched on site-wide; projects opt in.
	Ceremonies map[string]bool `json:"ceremonies"`

	// SiteMode can change only while SiteModeLocked is false (no projects or organizations yet).
	SiteMode       string `json:"site_mode"`
	SiteModeLocked bool   `json:"site_mode_locked"`
	// CompanyHome is Markdown shown in company mode to people with no projects yet.
	CompanyHome string `json:"company_home"`

	EmailProvider           string `json:"email_provider"`
	EmailFromAddress        string `json:"email_from_address"`
	EmailFromName           string `json:"email_from_name"`
	EmailMailgunDomain      string `json:"email_mailgun_domain"`
	EmailMailgunAPIKeySet   bool   `json:"email_mailgun_api_key_set"`
	EmailSMTPHost           string `json:"email_smtp_host"`
	EmailSMTPPort           int    `json:"email_smtp_port"`
	EmailSMTPUsername       string `json:"email_smtp_username"`
	EmailSMTPPasswordSet    bool   `json:"email_smtp_password_set"`
	EmailSMTPTLS            bool   `json:"email_smtp_tls"`
	EmailAuditRetentionDays int    `json:"email_audit_retention_days"`
	AuditRetentionDays      int    `json:"audit_retention_days"`

	GitHubOAuthClientID        string `json:"github_oauth_client_id"`
	GitHubOAuthClientSecretSet bool   `json:"github_oauth_client_secret_set"`
	GitHubOAuthConfigured      bool   `json:"github_oauth_configured"`

	ImageHostingProvider  string `json:"image_hosting_provider"`
	ImageMaxBytes         int64  `json:"image_max_bytes"`
	ImageS3Endpoint       string `json:"image_s3_endpoint"`
	ImageS3Region         string `json:"image_s3_region"`
	ImageS3Bucket         string `json:"image_s3_bucket"`
	ImageS3AccessKey      string `json:"image_s3_access_key"`
	ImageS3SecretKeySet   bool   `json:"image_s3_secret_key_set"`
	ImageS3PublicURL      string `json:"image_s3_public_url"`
	ImageS3ForcePathStyle bool   `json:"image_s3_force_path_style"`
	ImageLocalPath        string `json:"image_local_path"`
}

type adminSettingsPatch struct {
	SiteName                 *string `json:"site_name"`
	DefaultTimezone          *string `json:"default_timezone"`
	ShowChangelog            *bool   `json:"show_changelog"`
	EnableRegistration       *bool   `json:"enable_registration"`
	InviteOnly               *bool   `json:"invite_only"`
	EnableJoinRequests       *bool   `json:"enable_join_requests"`
	MetaDescription          *string `json:"meta_description"`
	EnableGlobalAnnouncement *bool   `json:"enable_global_announcement"`
	GlobalAnnouncementText   *string `json:"global_announcement_text"`
	EnableAPI                *bool   `json:"enable_api"`
	EnableInboundWebhooks    *bool   `json:"enable_inbound_webhooks"`
	AllowUserInvites         *bool   `json:"allow_user_invites"`
	UserInviteLimit          *int    `json:"user_invite_limit"`
	InviteExpirationDays     *int    `json:"invite_expiration_days"`
	MaxDescriptionLength     *int    `json:"max_description_length"`
	MaxCommentLength         *int    `json:"max_comment_length"`

	NotificationEmailsEnabled *bool  `json:"notification_emails_enabled"`
	TrashRetentionDays        *int   `json:"trash_retention_days"`
	AttachmentsEnabled        *bool  `json:"attachments_enabled"`
	AttachmentMaxBytes        *int64 `json:"attachment_max_bytes"`

	MembersCanCreateProjects      *bool           `json:"members_can_create_projects"`
	MembersCanCreateOrganizations *bool           `json:"members_can_create_organizations"`
	MembersCanUseLocalAgents      *bool           `json:"members_can_use_local_agents"`
	MembersCanAddProjectAgents    *bool           `json:"members_can_add_project_agents"`
	Ceremonies                    map[string]bool `json:"ceremonies"`

	SiteMode    *string `json:"site_mode"`
	CompanyHome *string `json:"company_home"`

	EmailProvider           *string `json:"email_provider"`
	EmailFromAddress        *string `json:"email_from_address"`
	EmailFromName           *string `json:"email_from_name"`
	EmailMailgunDomain      *string `json:"email_mailgun_domain"`
	EmailMailgunAPIKey      *string `json:"email_mailgun_api_key"`
	EmailSMTPHost           *string `json:"email_smtp_host"`
	EmailSMTPPort           *int    `json:"email_smtp_port"`
	EmailSMTPUsername       *string `json:"email_smtp_username"`
	EmailSMTPPassword       *string `json:"email_smtp_password"`
	EmailSMTPTLS            *bool   `json:"email_smtp_tls"`
	EmailAuditRetentionDays *int    `json:"email_audit_retention_days"`
	AuditRetentionDays      *int    `json:"audit_retention_days"`

	GitHubOAuthClientID     *string `json:"github_oauth_client_id"`
	GitHubOAuthClientSecret *string `json:"github_oauth_client_secret"`

	ImageHostingProvider  *string `json:"image_hosting_provider"`
	ImageMaxBytes         *int64  `json:"image_max_bytes"`
	ImageS3Endpoint       *string `json:"image_s3_endpoint"`
	ImageS3Region         *string `json:"image_s3_region"`
	ImageS3Bucket         *string `json:"image_s3_bucket"`
	ImageS3AccessKey      *string `json:"image_s3_access_key"`
	ImageS3SecretKey      *string `json:"image_s3_secret_key"`
	ImageS3PublicURL      *string `json:"image_s3_public_url"`
	ImageS3ForcePathStyle *bool   `json:"image_s3_force_path_style"`
	ImageLocalPath        *string `json:"image_local_path"`
}

// APIV1AdminSettings handles GET/PATCH /api/v2/admin/settings.
func APIV1AdminSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		apiV1GetAdminSettings(w, r)
	case http.MethodPatch:
		apiV1PatchAdminSettings(w, r)
	default:
		utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	}
}

func apiV1GetAdminSettings(w http.ResponseWriter, r *http.Request) {
	_ = r
	s, err := storage.GetSiteSettings()
	if err != nil || s == nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to load settings.")
		return
	}
	perms, err := loadAdminSettingsExtras()
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to load settings.")
		return
	}
	writeAdminSettings(w, s, perms)
}

func apiV1PatchAdminSettings(w http.ResponseWriter, r *http.Request) {
	current, err := storage.GetSiteSettings()
	if err != nil || current == nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to load settings.")
		return
	}
	currentPerms, err := loadAdminSettingsExtras()
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to load settings.")
		return
	}
	var req adminSettingsPatch
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	// Site settings managers aren't admins: the site mode and what the User role may
	// create or use stay with admins.
	if req.SiteMode != nil || req.MembersCanCreateProjects != nil || req.MembersCanCreateOrganizations != nil ||
		req.MembersCanUseLocalAgents != nil || req.MembersCanAddProjectAgents != nil {
		if actorID, ok := apiUserFromRequest(r); !ok || !storage.UserHasSitePermission(actorID, storage.SitePermAdmin) {
			utils.APIJSONError(w, http.StatusForbidden, "forbidden", "Only admins can change the site mode or what new accounts can create or use.")
			return
		}
	}
	// Image hosting decides where the server sends requests (the S3 endpoint and
	// public URL) and which folder it writes to, so changing it is for admins.
	// The settings form resends these fields on every save, so only a change counts.
	if imageHostingChanged(&current.Image, &req) {
		if actorID, ok := apiUserFromRequest(r); !ok || !storage.UserHasSitePermission(actorID, storage.SitePermAdmin) {
			utils.APIJSONError(w, http.StatusForbidden, "forbidden", "Only admins can change image hosting.")
			return
		}
	}
	next := *current
	if req.SiteName != nil {
		next.SiteName = strings.TrimSpace(*req.SiteName)
	}
	if req.DefaultTimezone != nil {
		next.DefaultTimezone = strings.TrimSpace(*req.DefaultTimezone)
	}
	if req.ShowChangelog != nil {
		next.ShowChangelog = *req.ShowChangelog
	}
	if req.EnableRegistration != nil {
		next.EnableRegistration = *req.EnableRegistration
	}
	if req.InviteOnly != nil {
		next.InviteOnly = *req.InviteOnly
	}
	if req.EnableJoinRequests != nil {
		next.EnableJoinRequests = *req.EnableJoinRequests
	}
	if req.MetaDescription != nil {
		next.MetaDescription = strings.TrimSpace(*req.MetaDescription)
	}
	if req.EnableGlobalAnnouncement != nil {
		next.EnableGlobalAnnouncement = *req.EnableGlobalAnnouncement
	}
	if req.GlobalAnnouncementText != nil {
		next.GlobalAnnouncementText = strings.TrimSpace(*req.GlobalAnnouncementText)
	}
	if req.EnableAPI != nil {
		next.EnableAPI = *req.EnableAPI
	}
	if req.EnableInboundWebhooks != nil {
		next.EnableInboundWebhooks = *req.EnableInboundWebhooks
	}
	if req.NotificationEmailsEnabled != nil {
		next.NotificationEmailsEnabled = *req.NotificationEmailsEnabled
	}
	if req.TrashRetentionDays != nil {
		next.TrashRetentionDays = storage.ClampTrashRetentionDays(*req.TrashRetentionDays)
	}
	if req.AttachmentsEnabled != nil {
		next.AttachmentsEnabled = *req.AttachmentsEnabled
	}
	if req.AttachmentMaxBytes != nil {
		next.AttachmentMaxBytes = storage.ClampAttachmentMaxBytes(*req.AttachmentMaxBytes)
	}
	if req.AllowUserInvites != nil {
		next.AllowUserInvites = *req.AllowUserInvites
	}
	if req.UserInviteLimit != nil {
		next.UserInviteLimit = *req.UserInviteLimit
		if next.UserInviteLimit < 0 {
			next.UserInviteLimit = 0
		}
	}
	if req.InviteExpirationDays != nil {
		next.InviteExpirationDays = *req.InviteExpirationDays
		if next.InviteExpirationDays < 0 {
			next.InviteExpirationDays = 0
		}
	}
	if req.MaxDescriptionLength != nil {
		n, ok := taskTextLengthFromPatch(w, "max_description_length", *req.MaxDescriptionLength)
		if !ok {
			return
		}
		next.MaxDescriptionLength = n
	}
	if req.MaxCommentLength != nil {
		n, ok := taskTextLengthFromPatch(w, "max_comment_length", *req.MaxCommentLength)
		if !ok {
			return
		}
		next.MaxCommentLength = n
	}
	if req.EmailProvider != nil {
		next.Email.Provider = normalizeEmailProvider(*req.EmailProvider)
	}
	if req.EmailFromAddress != nil {
		next.Email.FromAddress = strings.TrimSpace(*req.EmailFromAddress)
	}
	if req.EmailFromName != nil {
		next.Email.FromName = strings.TrimSpace(*req.EmailFromName)
	}
	if req.EmailMailgunDomain != nil {
		next.Email.MailgunDomain = strings.TrimSpace(*req.EmailMailgunDomain)
	}
	if req.EmailMailgunAPIKey != nil {
		key := *req.EmailMailgunAPIKey
		if key == "" {
			next.Email.MailgunAPIKeyEnc = ""
		} else {
			enc, err := secret.Encrypt(key)
			if err != nil {
				utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to encrypt mailgun API key.")
				return
			}
			next.Email.MailgunAPIKeyEnc = enc
		}
	}
	if req.EmailSMTPHost != nil {
		next.Email.SMTPHost = strings.TrimSpace(*req.EmailSMTPHost)
	}
	if req.EmailSMTPPort != nil {
		next.Email.SMTPPort = *req.EmailSMTPPort
	}
	if req.EmailSMTPUsername != nil {
		next.Email.SMTPUsername = strings.TrimSpace(*req.EmailSMTPUsername)
	}
	if req.EmailSMTPPassword != nil {
		pass := *req.EmailSMTPPassword
		if pass == "" {
			next.Email.SMTPPasswordEnc = ""
		} else {
			enc, err := secret.Encrypt(pass)
			if err != nil {
				utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to encrypt SMTP password.")
				return
			}
			next.Email.SMTPPasswordEnc = enc
		}
	}
	if req.EmailSMTPTLS != nil {
		next.Email.SMTPTLS = *req.EmailSMTPTLS
	}
	if req.EmailAuditRetentionDays != nil {
		d := *req.EmailAuditRetentionDays
		if d < storage.MinEmailAuditRetentionDays || d > storage.MaxEmailAuditRetentionDays {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request",
				"email_audit_retention_days must be between 1 and 90.")
			return
		}
		next.EmailAuditRetentionDays = d
	}
	if req.AuditRetentionDays != nil {
		d := *req.AuditRetentionDays
		if d < 0 || d > storage.MaxAuditRetentionDays {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request",
				fmt.Sprintf("audit_retention_days must be between 0 (keep forever) and %d.", storage.MaxAuditRetentionDays))
			return
		}
		next.AuditRetentionDays = d
	}
	if req.GitHubOAuthClientID != nil {
		next.GitHubOAuthClientID = strings.TrimSpace(*req.GitHubOAuthClientID)
	}
	if req.GitHubOAuthClientSecret != nil {
		sec := *req.GitHubOAuthClientSecret
		if sec == "" {
			next.GitHubOAuthClientSecretEnc = ""
		} else {
			enc, err := secret.Encrypt(sec)
			if err != nil {
				utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to encrypt GitHub OAuth client secret.")
				return
			}
			next.GitHubOAuthClientSecretEnc = enc
		}
	}
	if req.ImageHostingProvider != nil {
		next.Image.Provider = imagehost.NormalizeProvider(*req.ImageHostingProvider)
	}
	if req.ImageMaxBytes != nil {
		next.Image.MaxBytes = imagehost.NormalizeMaxBytes(*req.ImageMaxBytes)
	}
	if req.ImageS3Endpoint != nil {
		next.Image.S3Endpoint = strings.TrimSpace(*req.ImageS3Endpoint)
	}
	if req.ImageS3Region != nil {
		next.Image.S3Region = strings.TrimSpace(*req.ImageS3Region)
	}
	if req.ImageS3Bucket != nil {
		next.Image.S3Bucket = strings.TrimSpace(*req.ImageS3Bucket)
	}
	if req.ImageS3AccessKey != nil {
		next.Image.S3AccessKey = strings.TrimSpace(*req.ImageS3AccessKey)
	}
	if req.ImageS3SecretKey != nil {
		sec := strings.TrimSpace(*req.ImageS3SecretKey)
		if sec != "" {
			enc, err := secret.Encrypt(sec)
			if err != nil {
				utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to encrypt S3 secret key.")
				return
			}
			next.ImageS3SecretKeyEnc = enc
		}
		// Blank means keep the stored secret (the form placeholder says leave blank to keep).
	}
	if req.ImageS3PublicURL != nil {
		next.Image.S3PublicURL = strings.TrimSpace(*req.ImageS3PublicURL)
	}
	if req.ImageS3ForcePathStyle != nil {
		next.Image.S3ForcePathStyle = *req.ImageS3ForcePathStyle
	}
	if req.ImageLocalPath != nil {
		p := strings.TrimSpace(*req.ImageLocalPath)
		// Only a changed path is checked, so a legacy path set before this rule
		// still saves when the form resends it unchanged.
		if p != current.Image.LocalPath {
			if msg := imagehost.ValidateSettableLocalPath(p); msg != "" {
				utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", msg)
				return
			}
		}
		next.Image.LocalPath = p
	}
	if next.SiteName == "" || next.DefaultTimezone == "" {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "site_name and default_timezone are required.")
		return
	}
	if !utils.IsValidTimezone(next.DefaultTimezone) {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid timezone.")
		return
	}
	if len(next.GlobalAnnouncementText) > 500 {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Global announcement text must be 500 characters or less.")
		return
	}
	if next.EnableAPI && !utils.StateStoreAvailable() {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Cannot enable the REST API without a state store (Redis or Postgres).")
		return
	}
	if errMsg := validateEmailSettings(&next); errMsg != "" {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", errMsg)
		return
	}
	if errMsg := validateImageHostingSettings(&next); errMsg != "" {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", errMsg)
		return
	}
	if req.CompanyHome != nil && len([]rune(*req.CompanyHome)) > storage.MaxCompanyHomeLen {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request",
			fmt.Sprintf("company_home must be %d characters or less.", storage.MaxCompanyHomeLen))
		return
	}
	if req.SiteMode != nil {
		mode := storage.NormalizeSiteMode(*req.SiteMode)
		if mode == "" {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "site_mode must be multi or company.")
			return
		}
		// Applied first so a locked mode refuses the whole request instead of saving half of it.
		if err := storage.ChangeSiteMode(mode); err != nil {
			if errors.Is(err, storage.ErrSiteModeLocked) {
				utils.APIJSONError(w, http.StatusConflict, "conflict",
					"The site mode can't change once projects or organizations exist.")
				return
			}
			utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to save settings.")
			return
		}
	}
	if err := storage.UpsertSiteSettings(next); err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to save settings.")
		return
	}
	if err := saveMemberCreatePerms(req); err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to save settings.")
		return
	}
	if len(req.Ceremonies) > 0 {
		if err := domain.SetSiteCeremonies(req.Ceremonies); err != nil {
			if errors.Is(err, domain.ErrValidation) {
				utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", sharingClientMessage(err, "Invalid request."))
				return
			}
			utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to save settings.")
			return
		}
	}
	if req.CompanyHome != nil {
		if err := storage.SetCompanyHome(strings.TrimSpace(*req.CompanyHome)); err != nil {
			utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to save settings.")
			return
		}
	}
	config.Cfg.SiteName = next.SiteName
	config.Cfg.DefaultTimezone = next.DefaultTimezone
	config.Cfg.ShowChangelog = next.ShowChangelog
	saved, _ := storage.GetSiteSettings()
	if saved == nil {
		saved = &next
	}
	savedPerms, err := loadAdminSettingsExtras()
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to load settings.")
		return
	}
	if changes := siteSettingsAuditDiff(current, saved, currentPerms, savedPerms); len(changes) > 0 {
		logAdminEvent(r, "site_settings_updated", "site_settings", 0, "Site settings",
			map[string]interface{}{"changes": changes})
	}
	writeAdminSettings(w, saved, savedPerms)
}

// siteSettingsAuditDiff returns {field: {from, to}} for changed settings. Secret
// values are never recorded; a rotated secret shows only {"changed": true}.
func siteSettingsAuditDiff(before, after *storage.SiteSettings, beforePerms, afterPerms adminSettingsExtras) map[string]interface{} {
	toMap := func(s *storage.SiteSettings, p adminSettingsExtras) map[string]interface{} {
		m := map[string]interface{}{}
		if b, err := json.Marshal(adminSettingsView(s, p)); err == nil {
			_ = json.Unmarshal(b, &m)
		}
		return m
	}
	from, to := toMap(before, beforePerms), toMap(after, afterPerms)
	changes := map[string]interface{}{}
	for k, v := range to {
		if strings.HasSuffix(k, "_set") {
			continue // covered by the secrets check below
		}
		if fmt.Sprint(from[k]) != fmt.Sprint(v) {
			changes[k] = map[string]interface{}{"from": from[k], "to": v}
		}
	}
	secrets := map[string][2]string{
		"email_mailgun_api_key":      {before.Email.MailgunAPIKeyEnc, after.Email.MailgunAPIKeyEnc},
		"email_smtp_password":        {before.Email.SMTPPasswordEnc, after.Email.SMTPPasswordEnc},
		"github_oauth_client_secret": {before.GitHubOAuthClientSecretEnc, after.GitHubOAuthClientSecretEnc},
		"image_s3_secret_key":        {before.ImageS3SecretKeyEnc, after.ImageS3SecretKeyEnc},
	}
	for k, pair := range secrets {
		if pair[0] != pair[1] {
			changes[k] = map[string]interface{}{"changed": true}
		}
	}
	return changes
}

func normalizeEmailProvider(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	switch p {
	case storage.EmailProviderMailgun, storage.EmailProviderSMTP:
		return p
	case "none", "":
		return storage.EmailProviderNone
	default:
		return p
	}
}

func validateEmailSettings(s *storage.SiteSettings) string {
	provider := normalizeEmailProvider(s.Email.Provider)
	s.Email.Provider = provider
	switch provider {
	case storage.EmailProviderNone:
		return ""
	case storage.EmailProviderMailgun:
		if s.Email.FromAddress == "" {
			return "email_from_address is required for Mailgun."
		}
		if s.Email.MailgunDomain == "" {
			return "email_mailgun_domain is required for Mailgun."
		}
		if s.Email.MailgunAPIKeyEnc == "" {
			return "email_mailgun_api_key is required for Mailgun."
		}
	case storage.EmailProviderSMTP:
		if s.Email.FromAddress == "" {
			return "email_from_address is required for SMTP."
		}
		if s.Email.SMTPHost == "" {
			return "email_smtp_host is required for SMTP."
		}
		if s.Email.SMTPPort <= 0 {
			return "email_smtp_port must be a positive integer."
		}
		if s.Email.SMTPUsername == "" {
			return "email_smtp_username is required for SMTP."
		}
		if s.Email.SMTPPasswordEnc == "" {
			return "email_smtp_password is required for SMTP."
		}
	default:
		return "email_provider must be none, mailgun, or smtp."
	}
	return ""
}

func validateImageHostingSettings(s *storage.SiteSettings) string {
	cfg := s.Image
	if imagehost.NormalizeProvider(cfg.Provider) == imagehost.ProviderS3 && s.ImageS3SecretKeyEnc != "" {
		cfg.S3SecretKey = "set"
	}
	msg := cfg.Validate()
	secret := s.Image.S3SecretKey
	s.Image = cfg
	s.Image.S3SecretKey = secret
	return msg
}

// taskTextLengthFromPatch validates a description/comment character limit,
// writing a 400 and returning ok=false when out of range.
func taskTextLengthFromPatch(w http.ResponseWriter, field string, n int) (int, bool) {
	if n < storage.MinTaskTextLength || n > storage.MaxTaskTextLengthCap {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request",
			fmt.Sprintf("%s must be between %d and %d.", field, storage.MinTaskTextLength, storage.MaxTaskTextLengthCap))
		return 0, false
	}
	return n, true
}

// adminSettingsExtras holds admin settings that live outside site_settings' upserted
// fields: create permissions on the member site role, and whether the site mode is locked.
type adminSettingsExtras struct {
	Projects       bool
	Organizations  bool
	LocalAgents    bool
	ProjectAgents  bool
	SiteModeLocked bool
	CompanyHome    string
	Ceremonies     map[string]bool
}

func loadAdminSettingsExtras() (adminSettingsExtras, error) {
	var p adminSettingsExtras
	var err error
	if p.LocalAgents, err = storage.RoleHasPermission(storage.MemberRoleName, storage.SitePermAgentsLocal); err != nil {
		return p, err
	}
	if p.ProjectAgents, err = storage.RoleHasPermission(storage.MemberRoleName, storage.SitePermAgentsProject); err != nil {
		return p, err
	}
	if p.Projects, err = storage.RoleHasPermission(storage.MemberRoleName, storage.SitePermProjectsCreate); err != nil {
		return p, err
	}
	if p.Organizations, err = storage.RoleHasPermission(storage.MemberRoleName, storage.SitePermOrgsCreate); err != nil {
		return p, err
	}
	if p.SiteModeLocked, err = storage.SiteModeLocked(); err != nil {
		return p, err
	}
	if p.Ceremonies, err = storage.GetSiteCeremonyFeatures(); err != nil {
		return p, err
	}
	if p.CompanyHome, err = storage.GetCompanyHome(); err != nil {
		return p, err
	}
	return p, nil
}

func saveMemberCreatePerms(req adminSettingsPatch) error {
	if req.MembersCanCreateProjects != nil {
		if err := storage.SetRolePermission(storage.MemberRoleName, storage.SitePermProjectsCreate, *req.MembersCanCreateProjects); err != nil {
			return err
		}
	}
	// Nobody creates organizations in company mode; teams come from Manage teams.
	if req.MembersCanCreateOrganizations != nil && !storage.IsCompanyMode() {
		if err := storage.SetRolePermission(storage.MemberRoleName, storage.SitePermOrgsCreate, *req.MembersCanCreateOrganizations); err != nil {
			return err
		}
	}
	if req.MembersCanUseLocalAgents != nil {
		if err := storage.SetRolePermission(storage.MemberRoleName, storage.SitePermAgentsLocal, *req.MembersCanUseLocalAgents); err != nil {
			return err
		}
	}
	if req.MembersCanAddProjectAgents != nil {
		if err := storage.SetRolePermission(storage.MemberRoleName, storage.SitePermAgentsProject, *req.MembersCanAddProjectAgents); err != nil {
			return err
		}
	}
	return nil
}

func writeAdminSettings(w http.ResponseWriter, s *storage.SiteSettings, perms adminSettingsExtras) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(adminSettingsView(s, perms))
}

func adminSettingsView(s *storage.SiteSettings, perms adminSettingsExtras) adminSettingsJSON {
	return adminSettingsJSON{
		SiteName:                      s.SiteName,
		DefaultTimezone:               s.DefaultTimezone,
		ShowChangelog:                 s.ShowChangelog,
		SiteVersion:                   version.Version, // baked into binary; not from DB
		EnableRegistration:            s.EnableRegistration,
		InviteOnly:                    s.InviteOnly,
		EnableJoinRequests:            s.EnableJoinRequests,
		MetaDescription:               s.MetaDescription,
		EnableGlobalAnnouncement:      s.EnableGlobalAnnouncement,
		GlobalAnnouncementText:        s.GlobalAnnouncementText,
		EnableAPI:                     s.EnableAPI,
		EnableInboundWebhooks:         s.EnableInboundWebhooks,
		AllowUserInvites:              s.AllowUserInvites,
		UserInviteLimit:               s.UserInviteLimit,
		InviteExpirationDays:          s.InviteExpirationDays,
		MaxDescriptionLength:          storage.ClampTaskTextLength(s.MaxDescriptionLength),
		MaxCommentLength:              storage.ClampTaskTextLength(s.MaxCommentLength),
		NotificationEmailsEnabled:     s.NotificationEmailsEnabled,
		TrashRetentionDays:            storage.ClampTrashRetentionDays(s.TrashRetentionDays),
		AttachmentsEnabled:            s.AttachmentsEnabled,
		AttachmentMaxBytes:            storage.ClampAttachmentMaxBytes(s.AttachmentMaxBytes),
		MembersCanCreateProjects:      perms.Projects,
		MembersCanCreateOrganizations: perms.Organizations,
		MembersCanUseLocalAgents:      perms.LocalAgents,
		MembersCanAddProjectAgents:    perms.ProjectAgents,
		SiteMode:                      s.SiteMode,
		SiteModeLocked:                perms.SiteModeLocked,
		CompanyHome:                   perms.CompanyHome,
		Ceremonies:                    perms.Ceremonies,
		EmailProvider:                 s.Email.Provider,
		EmailFromAddress:              s.Email.FromAddress,
		EmailFromName:                 s.Email.FromName,
		EmailMailgunDomain:            s.Email.MailgunDomain,
		EmailMailgunAPIKeySet:         s.Email.MailgunAPIKeyEnc != "",
		EmailSMTPHost:                 s.Email.SMTPHost,
		EmailSMTPPort:                 s.Email.SMTPPort,
		EmailSMTPUsername:             s.Email.SMTPUsername,
		EmailSMTPPasswordSet:          s.Email.SMTPPasswordEnc != "",
		EmailSMTPTLS:                  s.Email.SMTPTLS,
		EmailAuditRetentionDays:       storage.ClampEmailAuditRetentionDays(s.EmailAuditRetentionDays),
		AuditRetentionDays:            storage.ClampAuditRetentionDays(s.AuditRetentionDays),
		GitHubOAuthClientID:           s.GitHubOAuthClientID,
		GitHubOAuthClientSecretSet:    s.GitHubOAuthClientSecretEnc != "",
		GitHubOAuthConfigured:         strings.TrimSpace(s.GitHubOAuthClientID) != "" && s.GitHubOAuthClientSecretEnc != "",
		ImageHostingProvider:          imagehost.NormalizeProvider(s.Image.Provider),
		ImageMaxBytes:                 imagehost.ClampMaxBytes(s.Image.MaxBytes),
		ImageS3Endpoint:               s.Image.S3Endpoint,
		ImageS3Region:                 s.Image.S3Region,
		ImageS3Bucket:                 s.Image.S3Bucket,
		ImageS3AccessKey:              s.Image.S3AccessKey,
		ImageS3SecretKeySet:           s.ImageS3SecretKeyEnc != "",
		ImageS3PublicURL:              s.Image.S3PublicURL,
		ImageS3ForcePathStyle:         s.Image.S3ForcePathStyle,
		ImageLocalPath:                s.Image.LocalPath,
	}
}

// APIV1AdminUsersRouter handles /api/v2/admin/users and ban/unban.
func APIV1AdminUsersRouter(w http.ResponseWriter, r *http.Request) {
	sub := utils.ParseAPIV1Subpath(r, "admin/users")
	if sub == "" {
		if r.Method != http.MethodGet {
			utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
			return
		}
		users, err := storage.ListUsers()
		if err != nil {
			utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to list users.")
			return
		}
		ownerID, _ := storage.SiteOwnerID()
		out := make([]map[string]interface{}, 0, len(users))
		for _, u := range users {
			out = append(out, map[string]interface{}{
				"id":        u.ID,
				"email":     u.Email,
				"user_name": u.UserName,
				"full_name": u.FullName,
				"is_banned": u.IsBanned,
				"role_id":   u.RoleID,
				"role_name": u.RoleName,
				"is_owner":  u.ID == ownerID,
			})
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(out)
		return
	}

	parts := strings.Split(sub, "/")
	if len(parts) == 2 {
		id, err := strconv.Atoi(parts[0])
		if err != nil || id <= 0 {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid user id.")
			return
		}
		if storage.IsSystemUser(id) {
			utils.APIJSONError(w, http.StatusForbidden, "protected_account", "The automation account is managed by the system and cannot be changed.")
			return
		}
		switch parts[1] {
		case "ban":
			if r.Method != http.MethodPost {
				utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
				return
			}
			actorID, _ := apiUserFromRequest(r)
			if err := domain.SetAccountActiveForUser(r.Context(), actorID, id, false); err != nil {
				writePeopleDomainError(w, err)
				return
			}
			logAdminEvent(r, "user_banned", "user", int64(id), storage.UserAuditLabel(id),
				map[string]interface{}{"from": "active", "to": "banned"})
		case "unban":
			if r.Method != http.MethodPost {
				utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
				return
			}
			actorID, _ := apiUserFromRequest(r)
			if err := domain.SetAccountActiveForUser(r.Context(), actorID, id, true); err != nil {
				writePeopleDomainError(w, err)
				return
			}
			logAdminEvent(r, "user_unbanned", "user", int64(id), storage.UserAuditLabel(id),
				map[string]interface{}{"from": "banned", "to": "active"})
		case "username":
			if r.Method != http.MethodPatch {
				utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
				return
			}
			actorID, _ := apiUserFromRequest(r)
			if err := domain.RequireCanEditAdminAccount(actorID, id); err != nil {
				writePeopleDomainError(w, err)
				return
			}
			apiV1AdminSetUsername(w, r, id)
			return
		case "owner":
			if r.Method != http.MethodPost {
				utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
				return
			}
			actorID, _ := apiUserFromRequest(r)
			if err := domain.TransferSiteOwnership(r.Context(), actorID, id); err != nil {
				writePeopleDomainError(w, err)
				return
			}
			logAdminEvent(r, "site_owner_transferred", "user", int64(id), storage.UserAuditLabel(id),
				map[string]interface{}{"from": storage.UserAuditLabel(actorID), "to": storage.UserAuditLabel(id)})
		case "role":
			if r.Method != http.MethodPut {
				utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
				return
			}
			apiV1AdminSetUserSiteRole(w, r, id)
			return
		default:
			utils.APIJSONError(w, http.StatusNotFound, "not_found", "Unknown action.")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
		return
	}

	utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid user path.")
}

type adminSetUsernameRequest struct {
	UserName string `json:"user_name"`
}

func apiV1AdminSetUsername(w http.ResponseWriter, r *http.Request, userID int) {
	var req adminSetUsernameRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	oldName, _ := storage.UserNameAndEmail(userID)
	profile, err := domain.AdminSetUsername(r.Context(), userID, req.UserName)
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			if strings.Contains(err.Error(), "already taken") {
				utils.APIJSONError(w, http.StatusConflict, "username_taken", "That username is already taken.")
				return
			}
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to update username.")
		return
	}
	if oldName != profile.UserName {
		logAdminEvent(r, "username_changed", "user", int64(userID), storage.UserAuditLabel(userID),
			map[string]interface{}{"from": oldName, "to": profile.UserName})
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":        true,
		"id":        profile.ID,
		"user_name": profile.UserName,
	})
}

// imageHostingChanged reports whether req would change any image hosting
// setting. The maximum size is included so the API matches the admin-only card.
func imageHostingChanged(cur *imagehost.Config, req *adminSettingsPatch) bool {
	differs := func(sent *string, saved string) bool {
		return sent != nil && strings.TrimSpace(*sent) != saved
	}
	if req.ImageMaxBytes != nil && imagehost.NormalizeMaxBytes(*req.ImageMaxBytes) != imagehost.NormalizeMaxBytes(cur.MaxBytes) {
		return true
	}
	if req.ImageHostingProvider != nil && imagehost.NormalizeProvider(*req.ImageHostingProvider) != imagehost.NormalizeProvider(cur.Provider) {
		return true
	}
	if req.ImageS3SecretKey != nil && strings.TrimSpace(*req.ImageS3SecretKey) != "" {
		return true
	}
	if req.ImageS3ForcePathStyle != nil && *req.ImageS3ForcePathStyle != cur.S3ForcePathStyle {
		return true
	}
	return differs(req.ImageS3Endpoint, cur.S3Endpoint) || differs(req.ImageS3Region, cur.S3Region) ||
		differs(req.ImageS3Bucket, cur.S3Bucket) || differs(req.ImageS3AccessKey, cur.S3AccessKey) ||
		differs(req.ImageS3PublicURL, cur.S3PublicURL) || differs(req.ImageLocalPath, cur.LocalPath)
}
