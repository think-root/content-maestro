package server

import (
	"content-maestro/internal/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestHealthHandlerFollowsTheDatabase(t *testing.T) {
	s, err := store.NewSQLiteStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	check := func() int {
		rec := httptest.NewRecorder()
		HealthHandler(s)(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		return rec.Code
	}

	if got := check(); got != http.StatusOK {
		t.Errorf("working database: got %d, want 200", got)
	}
	s.Close()
	if got := check(); got != http.StatusServiceUnavailable {
		t.Errorf("closed database: got %d, want 503", got)
	}
}
