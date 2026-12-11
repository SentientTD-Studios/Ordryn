package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"GoTodo/internal/domain"
	"GoTodo/internal/mailer"
	"GoTodo/internal/server/utils"
	"GoTodo/internal/sessionstore"
	"GoTodo/internal/storage"
)

type apiMePatchRequest struct {
	Timezone            *string `json:"timezone"`
	ItemsPerPage        *int    `json:"items_per_page"`
	AllowProjectInvites *bool   `json:"allow_project_invites"`
	HomeSplitView       *bool   `json:"home_split_view"`
}

type apiChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
	ConfirmPassword string `json:"confirm_password"`
}

type apiClaimUsernameRequest struct {
	UserName string `json:"user_name"`
}

// APIV1Me handles GET/PATCH /api/v2/me.
func APIV1Me(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		apiV1GetMe(w, r)
	case http.MethodPatch:
		apiV1PatchMe(w, r)
	default:
		utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	}
}

func apiV1GetMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := utils.GetAPIUserID(r)
	if !ok {
		// 200 null so SPA session probes survive proxies that rewrite 401 → HTML.
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("null"))
		return
	}
	profile, err := storage.GetUserProfileByID(userID)
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	writeAPIUserJSON(w, http.StatusOK, profile)
}

func apiV1PatchMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := utils.GetAPIUserID(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiMePatchRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	current, err := storage.GetUserProfileByID(userID)
	if err != nil {
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Internal server error.")
		return
	}
	in := domain.UpdateProfileInput{
		Timezone:            current.Timezone,
		ItemsPerPage:        current.ItemsPerPage,
		AllowProjectInvites: current.AllowProjectInvites,
		HomeSplitView:       current.HomeSplitView,
	}
	if req.HomeSplitView != nil {
		in.HomeSplitView = *req.HomeSplitView
	}
	if req.Timezone != nil {
		in.Timezone = *req.Timezone
	}
	if req.ItemsPerPage != nil {
		in.ItemsPerPage = *req.ItemsPerPage
	}
	if req.AllowProjectInvites != nil {
		in.AllowProjectInvites = *req.AllowProjectInvites
	}

	profile, err := domain.UpdateProfile(r.Context(), userID, in, utils.IsValidTimezone(in.Timezone), utils.ValidItemsPerPage(in.ItemsPerPage))
	if err != nil {
		if errors.Is(err, domain.ErrValidation) {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to update profile.")
		return
	}
	refreshSessionProfile(w, r, profile)
	writeAPIUserJSON(w, http.StatusOK, profile)
}

// APIV1ClaimUsername handles POST /api/v2/me/username (one-time free change).
func APIV1ClaimUsername(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		return
	}
	userID, ok := utils.GetAPIUserID(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiClaimUsernameRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	profile, err := domain.ClaimUsername(r.Context(), userID, req.UserName)
	if err != nil {
		if errors.Is(err, domain.ErrForbidden) {
			utils.APIJSONError(w, http.StatusForbidden, "forbidden", "Username cannot be changed.")
			return
		}
		if errors.Is(err, domain.ErrValidation) {
			code := "invalid_request"
			if err.Error() == "validation: username is already taken" {
				code = "username_taken"
				utils.APIJSONError(w, http.StatusConflict, code, "That username is already taken.")
				return
			}
			utils.APIJSONError(w, http.StatusBadRequest, code, err.Error())
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to set username.")
		return
	}
	refreshSessionProfile(w, r, profile)
	writeAPIUserJSON(w, http.StatusOK, profile)
}

// APIV1ChangePassword handles POST /api/v2/me/password.
func APIV1ChangePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		return
	}
	userID, ok := utils.GetAPIUserID(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	var req apiChangePasswordRequest
	if err := decodeJSONBody(r, &req); err != nil {
		utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", "Invalid JSON body.")
		return
	}
	if err := domain.ChangePassword(r.Context(), userID, req.CurrentPassword, req.NewPassword, req.ConfirmPassword); err != nil {
		if errors.Is(err, domain.ErrValidation) {
			utils.APIJSONError(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to change password.")
		return
	}

	// Changing the password signed out every session, this one included; sign
	// this browser back in so only the other devices are logged out.
	profile, err := storage.GetUserProfileByID(userID)
	if err == nil && profile != nil && utils.GetAPIAuthKind(r) == utils.AuthKindSession {
		if serr := establishSession(w, r, profile); serr != nil {
			fmt.Printf("APIV1ChangePassword session: %v\n", serr)
		}
	}
	if err == nil && profile != nil {
		siteName := "GoTodo"
		settings, serr := storage.GetSiteSettings()
		if serr == nil && settings != nil && settings.SiteName != "" {
			siteName = settings.SiteName
		}
		subject := fmt.Sprintf("%s - Password Changed", siteName)
		body := fmt.Sprintf(`Hello,

Your password has been changed for %s

If you did not request this, please reach out to support.

This email cannot receive replies. Please do not reply to this email.
`, siteName)
		if err := mailer.SendEmail(storage.SiteEmailConfig(settings), mailer.TriggerPasswordChanged, subject, body, profile.Email); err != nil {
			fmt.Printf("Warning: Failed to send password changed email to %s: %v\n", profile.Email, err)
		}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

// APIV1SignOutOtherDevices handles POST /api/v2/me/sign-out-others: it signs out
// every other session of the account and keeps this one signed in.
func APIV1SignOutOtherDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		utils.APIJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		return
	}
	userID, ok := utils.GetAPIUserID(r)
	if !ok {
		utils.APIJSONError(w, http.StatusUnauthorized, "unauthorized", "Not authenticated.")
		return
	}
	if _, err := storage.BumpSessionVersion(userID); err != nil {
		fmt.Printf("APIV1SignOutOtherDevices: %v\n", err)
		utils.APIJSONError(w, http.StatusInternalServerError, "internal_error", "Failed to sign out other devices.")
		return
	}
	if utils.GetAPIAuthKind(r) == utils.AuthKindSession {
		profile, err := storage.GetUserProfileByID(userID)
		if err == nil {
			err = establishSession(w, r, profile)
		}
		if err != nil {
			fmt.Printf("APIV1SignOutOtherDevices session: %v\n", err)
			utils.APIJSONError(w, http.StatusInternalServerError, "session_error",
				"Other devices were signed out, but this one was too. Please sign in again.")
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

// signOutOtherSessions ends every other browser session of userID after a
// change to how the account signs in (MFA on or off, a passkey removed), and
// re-issues this browser's session so the caller stays signed in. The change
// itself already succeeded, so failures here are logged, not returned.
func signOutOtherSessions(w http.ResponseWriter, r *http.Request, userID int, why string) {
	if _, err := storage.BumpSessionVersion(userID); err != nil {
		fmt.Printf("%s: sign out other sessions: %v\n", why, err)
		return
	}
	if utils.GetAPIAuthKind(r) != utils.AuthKindSession {
		return
	}
	profile, err := storage.GetUserProfileByID(userID)
	if err == nil {
		err = establishSession(w, r, profile)
	}
	if err != nil {
		fmt.Printf("%s: re-issue session: %v\n", why, err)
	}
}

func refreshSessionProfile(w http.ResponseWriter, r *http.Request, p *storage.UserProfile) {
	if p == nil {
		return
	}
	if utils.GetSessionUserID(r) == nil {
		return
	}
	session, err := sessionstore.GetSession(r)
	if err != nil {
		return
	}
	session.Values["user_name"] = p.UserName
	session.Values["timezone"] = p.Timezone
	session.Values["items_per_page"] = p.ItemsPerPage
	sessionstore.ApplySecureCookieOptions(session)
	_ = session.Save(r, w)
}
