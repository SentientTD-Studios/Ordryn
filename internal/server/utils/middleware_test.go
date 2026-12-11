package utils

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"GoTodo/internal/imagehost"
	"GoTodo/internal/storage"
)

func TestImageSrcCSPDefault(t *testing.T) {
	got := ImageSrcCSP()
	if !strings.HasPrefix(got, "img-src 'self' data: blob:") {
		t.Fatalf("got %q", got)
	}
	if !strings.HasSuffix(strings.TrimSpace(got), ";") {
		t.Fatalf("directive should end with semicolon: %q", got)
	}
}

func TestImagePublicOriginInCSP(t *testing.T) {
	s := &storage.SiteSettings{
		Image: imagehost.Config{
			Provider:    imagehost.ProviderS3,
			S3PublicURL: "https://cdn.example.com/uploads",
		},
	}
	if origin := s.Image.PublicOrigin(); origin != "https://cdn.example.com" {
		t.Fatalf("origin=%q", origin)
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := SecurityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Header().Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
		t.Fatalf("Referrer-Policy = %q", got)
	}
	if got := rec.Header().Get("Permissions-Policy"); !strings.Contains(got, "camera=()") {
		t.Fatalf("Permissions-Policy = %q", got)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self'") {
		t.Fatalf("CSP has no form-action: %q", csp)
	}
}
