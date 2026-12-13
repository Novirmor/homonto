package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/factory/runner"
	"github.com/Novirmor/homonto/internal/factory/scheduler"
	"github.com/Novirmor/homonto/internal/factory/store"
)

func TestNonLoopbackBindRequiresToken(t *testing.T) {
	t.Parallel()
	if _, err := New(Options{Addr: "0.0.0.0:4321"}); err == nil {
		t.Fatal("expected non-loopback bind without token to be refused")
	}
	if _, err := New(Options{Addr: "0.0.0.0:4321", Token: "secret"}); err != nil {
		t.Fatalf("non-loopback bind with token failed: %v", err)
	}
}

func TestTokenAuthAndEmbeddedCockpit(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	reg, err := store.OpenRegistry(filepath.Join(root, "factory.json"))
	if err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(root, "proj")
	// Use root as project dir (already exists).
	entry, err := reg.Register(root)
	if err != nil {
		t.Fatal(err)
	}
	_ = proj

	sched := scheduler.New(reg, runner.DefaultRegistry(), scheduler.Options{DryRun: true})
	defer func() { _ = sched.Shutdown(context.Background()) }()

	srv, err := New(Options{
		Addr:      "127.0.0.1:0",
		Token:     "tok-123",
		DryRun:    true,
		Registry:  reg,
		Scheduler: sched,
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// Embedded UI serves on / without API token.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "homonto factory") {
		t.Fatalf("GET / = %d, body len=%d", w.Code, w.Body.Len())
	}

	// API rejects unauthenticated requests.
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/projects", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/projects without token = %d, want 401", w.Code)
	}

	// Authenticated POST run succeeds.
	req := httptest.NewRequest("POST", "/api/p/"+entry.ID+"/runs", bytes.NewBufferString(`{"task":"hello","workflow":"quick","runner":"mock"}`))
	req.Header.Set("Authorization", "Bearer tok-123")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("POST run = %d: %s", w.Code, w.Body.String())
	}
	var created []store.RunRecord
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || len(created) != 1 {
		t.Fatalf("unexpected response: %s", w.Body.String())
	}
}
