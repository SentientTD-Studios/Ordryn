package utils

import (
	"net/http/httptest"
	"testing"
)

func TestAbsoluteURLForRequestWithFullBasePath(t *testing.T) {
	t.Setenv("PUBLIC_URL", "")
	origBase := BasePath
	t.Cleanup(func() {
		BasePath = origBase
	})
	BasePath = "https://demo.ryanmalacina.com/gotodo"

	req := httptest.NewRequest("POST", "/api/v2/auth/device/code", nil)
	req.Host = "demo.ryanmalacina.com"
	req.Header.Set("X-Forwarded-Proto", "https")

	got := AbsoluteURLForRequest(req, "/auth/device?user_code=9GGJ-PHGG")
	want := "https://demo.ryanmalacina.com/gotodo/auth/device?user_code=9GGJ-PHGG"
	if got != want {
		t.Fatalf("AbsoluteURLForRequest() = %q, want %q", got, want)
	}
}

func TestAbsoluteURLForRequestWithPathBase(t *testing.T) {
	t.Setenv("PUBLIC_URL", "")
	origBase := BasePath
	t.Cleanup(func() {
		BasePath = origBase
	})
	BasePath = "/gotodo"

	req := httptest.NewRequest("POST", "/api/v2/auth/device/code", nil)
	req.Host = "demo.ryanmalacina.com"
	req.Header.Set("X-Forwarded-Proto", "https")

	got := AbsoluteURLForRequest(req, "/auth/device?user_code=9GGJ-PHGG")
	want := "https://demo.ryanmalacina.com/gotodo/auth/device?user_code=9GGJ-PHGG"
	if got != want {
		t.Fatalf("AbsoluteURLForRequest() = %q, want %q", got, want)
	}
}

func TestAbsoluteURLForRequestPrefersPublicURL(t *testing.T) {
	t.Setenv("PUBLIC_URL", "https://todo.example.com/gotodo/")
	origBase := BasePath
	t.Cleanup(func() {
		BasePath = origBase
	})
	BasePath = "/gotodo"

	req := httptest.NewRequest("POST", "/api/v2/auth/forgot-password", nil)
	req.Host = "attacker.example"

	got := AbsoluteURLForRequest(req, "/reset-password")
	want := "https://todo.example.com/gotodo/reset-password"
	if got != want {
		t.Fatalf("AbsoluteURLForRequest() = %q, want %q", got, want)
	}
}

func TestPublicURLIgnoresNonAbsoluteValues(t *testing.T) {
	for _, v := range []string{"", "/gotodo", "todo.example.com", "javascript:alert(1)"} {
		t.Setenv("PUBLIC_URL", v)
		if got := PublicURL(); got != "" {
			t.Fatalf("PublicURL() with %q = %q, want empty", v, got)
		}
	}
}

func TestTrimPublicPrefix(t *testing.T) {
	origBase := BasePath
	t.Cleanup(func() { BasePath = origBase })
	BasePath = "/gotodo"
	if got := TrimPublicPrefix("/gotodo/uploads/a.png"); got != "/uploads/a.png" {
		t.Fatalf("got %q", got)
	}
	BasePath = "/"
	if got := TrimPublicPrefix("/uploads/a.png"); got != "/uploads/a.png" {
		t.Fatalf("got %q", got)
	}
}

func TestRequestSchemeOnlyAcceptsHTTPOrHTTPS(t *testing.T) {
	cases := map[string]string{
		"https":                   "https",
		"HTTPS, http":             "https",
		"http":                    "http",
		"https://evil.example/?x": "http",
		"javascript":              "http",
		"":                        "http",
	}
	for header, want := range cases {
		req := httptest.NewRequest("GET", "/", nil)
		if header != "" {
			req.Header.Set("X-Forwarded-Proto", header)
		}
		if got := RequestScheme(req); got != want {
			t.Fatalf("RequestScheme(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestAbsoluteURLForRequestIgnoresInjectedProto(t *testing.T) {
	t.Setenv("PUBLIC_URL", "")
	origBase := BasePath
	t.Cleanup(func() { BasePath = origBase })
	BasePath = "/"

	req := httptest.NewRequest("POST", "/api/v2/auth/forgot-password", nil)
	req.Host = "todo.example.com"
	req.Header.Set("X-Forwarded-Proto", "https://evil.example/?")

	got := AbsoluteURLForRequest(req, "/reset-password")
	if want := "http://todo.example.com/reset-password"; got != want {
		t.Fatalf("AbsoluteURLForRequest() = %q, want %q", got, want)
	}
}
