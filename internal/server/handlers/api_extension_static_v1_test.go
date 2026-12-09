package handlers

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every extension file is served with a CSP sandbox, so opening one directly
// in a tab never runs it on the app's origin (where it would carry the session).
func TestExtensionFilesAreSandboxed(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"index.html":       "<p>panel</p>",
		"pages/other.html": "<script>fetch('/api/v2/me')</script>",
		"logo.svg":         `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		"app.js":           "console.log(1)",
	}
	for rel, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		rel     string
		panel   bool
		scripts bool // whether the sandbox lets the page run script
	}{
		{"index.html", true, true},
		{"pages/other.html", false, true},
		{"logo.svg", false, false},
		{"app.js", false, false},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		serveExtensionFile(rec, httptest.NewRequest("GET", "/x", nil), dir, c.rel, c.panel)
		if rec.Code != 200 {
			t.Fatalf("%s: status %d", c.rel, rec.Code)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "sandbox") {
			t.Fatalf("%s: CSP has no sandbox: %q", c.rel, csp)
		}
		if strings.Contains(csp, "allow-same-origin") {
			t.Fatalf("%s: sandbox must not allow the app's origin: %q", c.rel, csp)
		}
		if got := strings.Contains(csp, "allow-scripts"); got != c.scripts {
			t.Fatalf("%s: allow-scripts=%v want %v (%q)", c.rel, got, c.scripts, csp)
		}
	}
}
