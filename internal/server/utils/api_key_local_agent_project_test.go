package utils

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"GoTodo/internal/actorctx"
	"GoTodo/internal/storage"
)

// stubLocalAgentBlocked makes ids the projects that keep the key owner's local
// agent out for the duration of a test.
func stubLocalAgentBlocked(t *testing.T, ids ...int) {
	t.Helper()
	prev := localAgentBlockedProjects
	localAgentBlockedProjects = func(userID int) ([]int, error) { return ids, nil }
	t.Cleanup(func() { localAgentBlockedProjects = prev })
}

func TestLocalAgentKeyStaysOutOfBlockedProjects(t *testing.T) {
	stubTaskProjects(t, map[int]int{100: 10, 200: 20, 300: 0})
	stubLocalAgentBlocked(t, 20)
	p := localKey(0, allScopes...)
	for _, c := range []struct {
		method, target, body string
		want                 int
	}{
		// Project 10 and personal tasks are untouched.
		{http.MethodGet, "/api/v2/tasks/100", "", http.StatusOK},
		{http.MethodGet, "/api/v2/tasks/300", "", http.StatusOK},
		{http.MethodGet, "/api/v2/projects/10", "", http.StatusOK},
		{http.MethodPost, "/api/v2/tasks", `{"title":"x","project_id":10}`, http.StatusOK},
		{http.MethodPost, "/api/v2/tasks", `{"title":"x"}`, http.StatusOK},
		{http.MethodPatch, "/api/v2/tasks/100", `{"project_id":null}`, http.StatusOK},
		{http.MethodPatch, "/api/v2/tasks/100", `{"parent_id":100}`, http.StatusOK},
		// A task the handler will 404 anyway is left to the handler.
		{http.MethodGet, "/api/v2/tasks/999", "", http.StatusOK},

		// Project 20 looks like it doesn't exist.
		{http.MethodGet, "/api/v2/tasks/200", "", http.StatusNotFound},
		{http.MethodPatch, "/api/v2/tasks/200", `{"title":"x"}`, http.StatusNotFound},
		{http.MethodGet, "/api/v2/tasks/200/comments", "", http.StatusNotFound},
		{http.MethodPost, "/api/v2/tasks/200/comments", `{"body":"x"}`, http.StatusNotFound},
		{http.MethodPost, "/api/v2/tasks/200/claim", "", http.StatusNotFound},
		{http.MethodPut, "/api/v2/tasks/200/reviewer", "", http.StatusNotFound},
		{http.MethodGet, "/api/v2/projects/20", "", http.StatusNotFound},
		{http.MethodGet, "/api/v2/projects/20/statuses", "", http.StatusNotFound},
		{http.MethodGet, "/api/v2/tags?project_id=20", "", http.StatusNotFound},
		{http.MethodGet, "/api/v2/tasks?project=20", "", http.StatusNotFound},
		{http.MethodGet, "/api/v2/search?q=bug&project=20", "", http.StatusNotFound},
		// Creating or moving work into it, in any spelling the handler accepts.
		{http.MethodPost, "/api/v2/tasks", `{"title":"x","project_id":20}`, http.StatusNotFound},
		{http.MethodPost, "/api/v2/tasks", `{"title":"x","Project_ID":20}`, http.StatusNotFound},
		{http.MethodPost, "/api/v2/tasks", `{"title":"x","parent_id":200}`, http.StatusNotFound},
		{http.MethodPatch, "/api/v2/tasks/100", `{"project_id":20}`, http.StatusNotFound},
		{http.MethodPatch, "/api/v2/tasks/100", `{"PARENT_ID":200}`, http.StatusNotFound},
		// A body the check can't read is never passed on.
		{http.MethodPatch, "/api/v2/tasks/100", `[1]`, http.StatusBadRequest},
	} {
		if got := localStatus(t, p, c.method, c.target, c.body); got != c.want {
			t.Errorf("%s %s %s: status %d, want %d", c.method, c.target, c.body, got, c.want)
		}
	}
}

func TestLocalAgentKeyListsLeaveOutBlockedProjects(t *testing.T) {
	stubLocalAgentBlocked(t, 20, 30)
	p := localKey(0, allScopes...)
	for _, target := range []string{
		"/api/v2/tasks?claimed=me",
		"/api/v2/projects",
		"/api/v2/tags",
		"/api/v2/search?q=bug",
	} {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		if err := authorizeLocalAgentKeyRequest(r, p); err != nil {
			t.Fatalf("%s: %v", target, err)
		}
		if got := LocalAgentBlockedProjectIDs(r); !reflect.DeepEqual(got, []int{20, 30}) {
			t.Errorf("%s: blocked = %v, want [20 30]", target, got)
		}
	}

	// Search used to pin keys for all projects to project=0, which the handler rejects.
	r := httptest.NewRequest(http.MethodGet, "/api/v2/search?q=bug", nil)
	if err := authorizeLocalAgentKeyRequest(r, p); err != nil {
		t.Fatal(err)
	}
	if r.URL.Query().Has("project") {
		t.Errorf("search query = %q, want no project pin", r.URL.RawQuery)
	}

	// Nothing to leave out: the request carries nothing.
	stubLocalAgentBlocked(t)
	r = httptest.NewRequest(http.MethodGet, "/api/v2/projects", nil)
	if err := authorizeLocalAgentKeyRequest(r, p); err != nil {
		t.Fatal(err)
	}
	if got := LocalAgentBlockedProjectIDs(r); got != nil {
		t.Errorf("blocked = %v, want none", got)
	}
}

func TestLocalAgentKeyBlockedLookupFailsClosed(t *testing.T) {
	stubTaskProjects(t, map[int]int{100: 10})
	prev := localAgentBlockedProjects
	localAgentBlockedProjects = func(int) ([]int, error) { return nil, errors.New("db down") }
	t.Cleanup(func() { localAgentBlockedProjects = prev })

	all := localKey(0, allScopes...)
	for _, target := range []string{"/api/v2/tasks", "/api/v2/tasks/100", "/api/v2/projects/10"} {
		if got := localStatus(t, all, http.MethodGet, target, ""); got != http.StatusInternalServerError {
			t.Errorf("%s: status %d, want 500", target, got)
		}
	}
	// A key limited to one project was already checked in authenticateBearer
	// and never needs the list.
	limited := localKey(10, allScopes...)
	if got := localStatus(t, limited, http.MethodGet, "/api/v2/tasks/100", ""); got != http.StatusOK {
		t.Errorf("limited key: status %d, want 200", got)
	}
}

func TestLocalAgentKeyLimitedToBlockedProjectIsRefused(t *testing.T) {
	stubTaskProjects(t, map[int]int{100: 10})
	prevSite, prevProject := localAgentSiteAllowed, localAgentProjectAllowed
	t.Cleanup(func() { localAgentSiteAllowed, localAgentProjectAllowed = prevSite, prevProject })
	siteOK, projectOK := true, true
	localAgentSiteAllowed = func(int) bool { return siteOK }
	localAgentProjectAllowed = func(projectID, userID int) bool { return projectOK && projectID == 10 && userID == 7 }

	status := func(p *storage.APIKeyPrincipal) (int, string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/v2/tasks/100", nil)
		err := checkLocalAgentKey(r, p)
		if err == nil {
			return http.StatusOK, ""
		}
		var se *scopedKeyError
		if !errors.As(err, &se) {
			t.Fatalf("unexpected error type %T: %v", err, err)
		}
		return se.status, se.code
	}

	limited := localKey(10, allScopes...)
	if got, _ := status(limited); got != http.StatusOK {
		t.Fatalf("allowed project: status %d", got)
	}
	// The project turns local agents off (or the owner's role there loses them):
	// the whole key stops, not just some routes.
	projectOK = false
	if got, code := status(limited); got != http.StatusForbidden || code != "agents_disabled" {
		t.Fatalf("blocked project: %d %s, want 403 agents_disabled", got, code)
	}
	// The site permission is still checked first.
	projectOK, siteOK = true, false
	if got, code := status(limited); got != http.StatusForbidden || code != "agents_disabled" {
		t.Fatalf("no site permission: %d %s, want 403 agents_disabled", got, code)
	}
}

func TestLocalAgentKeyMarksRequestViaAgent(t *testing.T) {
	stubTaskProjects(t, map[int]int{100: 10})
	stubLocalAgentBlocked(t)
	prevSite, prevProject := localAgentSiteAllowed, localAgentProjectAllowed
	t.Cleanup(func() { localAgentSiteAllowed, localAgentProjectAllowed = prevSite, prevProject })
	localAgentSiteAllowed = func(int) bool { return true }
	localAgentProjectAllowed = func(int, int) bool { return true }

	r := httptest.NewRequest(http.MethodPost, "/api/v2/tasks/100/comments", strings.NewReader(`{"body":"x"}`))
	if err := checkLocalAgentKey(r, localKey(0, allScopes...)); err != nil {
		t.Fatal(err)
	}
	if kind, keyID := actorctx.Via(r.Context()); kind != actorctx.ViaLocalAgent || keyID != 2 {
		t.Fatalf("via = %q key %d, want local_agent key 2", kind, keyID)
	}

	// A refused request is not marked.
	r = httptest.NewRequest(http.MethodGet, "/api/v2/api-keys", nil)
	if err := checkLocalAgentKey(r, localKey(0, allScopes...)); err == nil {
		t.Fatal("want api-keys refused")
	}
	if kind, _ := actorctx.Via(r.Context()); kind != "" {
		t.Fatalf("refused request marked %q", kind)
	}
}
