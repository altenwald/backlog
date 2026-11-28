package server_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/altenwald/backlog/pkg/server"
	"github.com/altenwald/backlog/pkg/store"
	"github.com/go-chi/chi/v5"
)

// The desktop already watches tasks and sends due notifications. The embedded
// HTTP server must not start a second scheduler over the same store.
type watchedStore struct {
	*store.Store
	watches atomic.Int32
}

func (s *watchedStore) Watch() (<-chan store.Event, func()) {
	s.watches.Add(1)
	return s.Store.Watch()
}

func TestServerLifecycle(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "backlog-server-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	st, err := store.NewStore(tmpDir)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	// Use an ephemeral port
	backend := &watchedStore{Store: st}
	srv := server.NewServer(backend, 18484)
	if srv.GetMCPServer() == nil {
		t.Fatal("expected MCP server to be initialized")
	}

	go func() {
		_ = srv.Start()
	}()

	time.Sleep(100 * time.Millisecond)

	if backend.watches.Load() != 0 {
		t.Fatal("HTTP server started a duplicate task watcher/scheduler")
	}

	// Stop server
	err = srv.Stop(context.Background())
	if err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
}

func TestAPIHandlerErrors(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "backlog-api-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	st, err := store.NewStore(tmpDir)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}

	r := chi.NewRouter()
	h := server.NewAPIHandler(st)
	h.RegisterRoutes(r)

	// 1. Invalid JSON body on create project
	req := httptest.NewRequest("POST", "/api/projects", bytes.NewReader([]byte("not json")))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad json, got %d", rec.Code)
	}

	// 2. Non-existent project 404
	req = httptest.NewRequest("GET", "/api/projects/unknown-proj", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown project, got %d", rec.Code)
	}

	// 3. Non-existent task 404
	req = httptest.NewRequest("GET", "/api/projects/unknown-proj/tasks/999", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown task, got %d", rec.Code)
	}

	// 4. Bad JSON on task create
	req = httptest.NewRequest("POST", "/api/projects/unknown-proj/tasks", bytes.NewReader([]byte("{invalid")))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid json, got %d", rec.Code)
	}
}
