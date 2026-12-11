package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"GoTodo/internal/server/utils"
	"GoTodo/internal/storage"
)

// pointDBAtUnreachableServer redirects the shared pool at a closed port so tag
// queries fail at execution time. pgxpool.NewWithConfig does not connect until
// the first query, so this exercises the DB-failure path rather than a startup
// failure. t.Setenv restores the original DB_* values before cleanups run.
func pointDBAtUnreachableServer(t *testing.T) {
	t.Helper()
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("DB_PORT", "1")
	t.Setenv("DB_USER", "postgres")
	t.Setenv("DB_PASSWORD", "postgres")
	t.Setenv("DB_NAME", "gotodo_test")
	t.Setenv("DB_SSLMODE", "disable")
	storage.ResetSharedPoolForTests()
	t.Cleanup(storage.ResetSharedPoolForTests)
}

func TestAPIV1TagEndpointsDatabaseFailureReturns500(t *testing.T) {
	pointDBAtUnreachableServer(t)

	patch := httptest.NewRequest(http.MethodPatch, "/api/v2/tags/1", bytes.NewBufferString(`{"name":"renamed"}`))
	patch.Header.Set("Content-Type", "application/json")
	patch = utils.SetAPIUserID(patch, 1)
	patchRec := httptest.NewRecorder()
	APIV1TagsRouter(patchRec, patch)
	if patchRec.Code != http.StatusInternalServerError {
		t.Fatalf("patch status = %d, want %d; body=%s", patchRec.Code, http.StatusInternalServerError, patchRec.Body.String())
	}

	del := httptest.NewRequest(http.MethodDelete, "/api/v2/tags/1", nil)
	del = utils.SetAPIUserID(del, 1)
	delRec := httptest.NewRecorder()
	APIV1TagsRouter(delRec, del)
	if delRec.Code != http.StatusInternalServerError {
		t.Fatalf("delete status = %d, want %d; body=%s", delRec.Code, http.StatusInternalServerError, delRec.Body.String())
	}

	usage := httptest.NewRequest(http.MethodGet, "/api/v2/tags/1/usage", nil)
	usage = utils.SetAPIUserID(usage, 1)
	usageRec := httptest.NewRecorder()
	APIV1TagsRouter(usageRec, usage)
	if usageRec.Code != http.StatusInternalServerError {
		t.Fatalf("usage status = %d, want %d; body=%s", usageRec.Code, http.StatusInternalServerError, usageRec.Body.String())
	}
}