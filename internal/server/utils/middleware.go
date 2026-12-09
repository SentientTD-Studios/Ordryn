package utils

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"os"
	"strings"

	"GoTodo/internal/storage"
)

type contextKey string

const cspNonceKey contextKey = "csp-nonce"

func setCSPNonce(r *http.Request, nonce string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), cspNonceKey, nonce))
}

func GetCSPNonce(r *http.Request) string {
	if r == nil {
		return ""
	}
	if v := r.Context().Value(cspNonceKey); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// generateNonce returns a base64-encoded random value for CSP nonces.
func generateNonce() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b[:]), nil
}

// SecurityHeadersMiddleware adds common security headers. Adjust CSP sources to match asset hosts.
func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nonce, err := generateNonce()
		if err == nil {
			r = setCSPNonce(r, nonce)
		}

		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-XSS-Protection", "1; mode=block")
		// Cross-site requests get only the origin, never a path that may hold a
		// reset or verification token.
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		// Features the app never uses (it does use the clipboard and passkeys).
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")

		if strings.EqualFold(strings.TrimSpace(os.Getenv("ENV")), "production") {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}

		cspNonce := ""
		if nonce != "" {
			cspNonce = "'nonce-" + nonce + "' "
		}

		// style-src/font-src allow Google Fonts for Fira Code (web/index.html).
		// Do not put a nonce in style-src: browsers then ignore 'unsafe-inline',
		// which Bootstrap/Vue still need. External stylesheets use host allowlists.
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; "+
				"base-uri 'self'; "+
				"frame-ancestors 'none'; "+
				// Forms only submit to this site (SSO and GitHub sign-in start from links).
				"form-action 'self'; "+
				"script-src 'self' "+cspNonce+"; "+
				"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; "+
				ImageSrcCSP()+
				"font-src 'self' data: https://fonts.gstatic.com; "+
				"connect-src 'self'; "+
				"object-src 'none'",
		)

		next.ServeHTTP(w, r)
	})
}

// ImageSrcCSP is the img-src directive, including a configured S3/CDN origin when set.
func ImageSrcCSP() string {
	src := "img-src 'self' data: blob:"
	s, err := storage.GetSiteSettings()
	if err == nil && s != nil {
		if origin := s.Image.PublicOrigin(); origin != "" {
			src += " " + origin
		}
	}
	return src + "; "
}
