package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Novirmor/homonto/internal/factory/pipeline"
	"github.com/Novirmor/homonto/internal/factory/runner"
	"github.com/Novirmor/homonto/internal/factory/scheduler"
	"github.com/Novirmor/homonto/internal/factory/store"
	"github.com/Novirmor/homonto/internal/factory/web"
)

// Options configures the factory HTTP/SSE server.
type Options struct {
	Addr      string
	Token     string
	DryRun    bool
	Registry  *store.Registry
	Runners   *runner.Registry
	Scheduler *scheduler.Scheduler
}

// Server serves the REST API, SSE streams, and embedded web cockpit.
type Server struct {
	opts Options
	http *http.Server
	dist fs.FS
}

// IsLoopbackAddr reports whether addr binds strictly to a loopback host.
func IsLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.TrimSpace(host)
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// New constructs a Server, failing closed if a non-loopback address is requested without a token.
func New(opts Options) (*Server, error) {
	if opts.Addr == "" {
		opts.Addr = "127.0.0.1:4321"
	}
	if !IsLoopbackAddr(opts.Addr) && opts.Token == "" {
		return nil, fmt.Errorf("factory server: refusing non-loopback bind %q without --token", opts.Addr)
	}
	if opts.Runners == nil {
		opts.Runners = runner.DefaultRegistry()
	}
	dist, err := web.DistFS()
	if err != nil {
		return nil, err
	}
	s := &Server{opts: opts, dist: dist}
	mux := http.NewServeMux()
	s.routes(mux)
	s.http = &http.Server{
		Addr:              opts.Addr,
		Handler:           s.authMiddleware(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	return s, nil
}

// Handler returns the HTTP handler for testing with httptest.
func (s *Server) Handler() http.Handler { return s.http.Handler }

// ListenAndServe binds and serves until Shutdown or error.
func (s *Server) ListenAndServe() error {
	ln, err := net.Listen("tcp", s.opts.Addr)
	if err != nil {
		return err
	}
	return s.http.Serve(ln)
}

// Shutdown gracefully stops the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	if s.opts.Token == "" {
		return next
	}
	want := []byte(s.opts.Token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		got := ""
		if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			got = strings.TrimPrefix(auth, "Bearer ")
		} else if q := r.URL.Query().Get("token"); q != "" {
			got = q
		}
		if subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/projects", s.handleListProjects)
	mux.HandleFunc("POST /api/projects", s.handleAddProject)
	mux.HandleFunc("DELETE /api/projects/{id}", s.handleDeleteProject)

	mux.HandleFunc("GET /api/events", s.handleGlobalSSE)

	mux.HandleFunc("GET /api/p/{project}/workflows", s.handleListWorkflows)
	mux.HandleFunc("GET /api/p/{project}/runs", s.handleListRuns)
	mux.HandleFunc("POST /api/p/{project}/runs", s.handleSubmitRun)
	mux.HandleFunc("GET /api/p/{project}/runs/{id}", s.handleGetRun)
	mux.HandleFunc("DELETE /api/p/{project}/runs/{id}", s.handleDeleteRun)
	mux.HandleFunc("POST /api/p/{project}/runs/{id}/cancel", s.handleCancelRun)
	mux.HandleFunc("POST /api/p/{project}/runs/{id}/run-first", s.handleRunFirst)
	mux.HandleFunc("POST /api/p/{project}/runs/{id}/archive", s.handleArchiveRun)
	mux.HandleFunc("POST /api/p/{project}/runs/{id}/remove-worktree", s.handleRemoveWorktree)
	mux.HandleFunc("POST /api/p/{project}/runs/{id}/pr", s.handleCreatePR)
	mux.HandleFunc("GET /api/p/{project}/runs/{id}/diff", s.handleGetDiff)
	mux.HandleFunc("GET /api/p/{project}/runs/{id}/events", s.handleRunSSE)
	mux.HandleFunc("POST /api/p/{project}/groups/{groupId}/pick", s.handlePickVariant)

	fileServer := http.FileServer(http.FS(s.dist))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if f, err := s.dist.Open(p); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		fileServer.ServeHTTP(w, r2)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"dryRun":        s.opts.DryRun,
		"runners":       s.opts.Runners.Available(),
		"defaultRunner": s.opts.Runners.Default(),
	})
}

func (s *Server) handleListProjects(w http.ResponseWriter, _ *http.Request) {
	list, err := s.opts.Registry.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []store.ProjectEntry{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAddProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r.Body, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	entry, err := s.opts.Registry.Register(body.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	if err := s.opts.Registry.Remove(r.PathValue("id")); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleListWorkflows(w http.ResponseWriter, r *http.Request) {
	entry, ok, err := s.opts.Registry.Get(r.PathValue("project"))
	if err != nil || !ok {
		writeError(w, http.StatusNotFound, "unknown project")
		return
	}
	wfs, err := pipeline.LoadWorkflows(entry.Path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, wfs)
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := s.opts.Scheduler.ListRuns(r.PathValue("project"))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if runs == nil {
		runs = []store.RunRecord{}
	}
	writeJSON(w, http.StatusOK, runs)
}

func (s *Server) handleSubmitRun(w http.ResponseWriter, r *http.Request) {
	var req scheduler.SubmitRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.ProjectID = r.PathValue("project")
	runs, err := s.opts.Scheduler.Submit(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, runs)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	rec, ok, err := s.opts.Scheduler.GetRun(r.PathValue("project"), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "run not found")
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleDeleteRun(w http.ResponseWriter, r *http.Request) {
	if err := s.opts.Scheduler.Delete(r.PathValue("project"), r.PathValue("id")); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	if err := s.opts.Scheduler.Cancel(r.PathValue("project"), r.PathValue("id")); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRunFirst(w http.ResponseWriter, r *http.Request) {
	rec, err := s.opts.Scheduler.RunFirst(r.PathValue("project"), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleArchiveRun(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Archived bool `json:"archived"`
	}
	if err := decodeJSON(r.Body, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rec, err := s.opts.Scheduler.Archive(r.PathValue("project"), r.PathValue("id"), body.Archived)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleRemoveWorktree(w http.ResponseWriter, r *http.Request) {
	if err := s.opts.Scheduler.RemoveWorktree(r.PathValue("project"), r.PathValue("id")); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleCreatePR(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DryRun bool `json:"dryRun"`
	}
	_ = decodeJSON(r.Body, &body)
	url, err := s.opts.Scheduler.CreateDraftPR(r.Context(), r.PathValue("project"), r.PathValue("id"), body.DryRun)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"url": url})
}

func (s *Server) handleGetDiff(w http.ResponseWriter, r *http.Request) {
	diff, err := s.opts.Scheduler.Diff(r.PathValue("project"), r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, diff)
}

func (s *Server) handlePickVariant(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RunID string `json:"runId"`
	}
	if err := decodeJSON(r.Body, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	winner, err := s.opts.Scheduler.PickVariant(r.PathValue("project"), r.PathValue("groupId"), body.RunID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, winner)
}

func (s *Server) handleGlobalSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := prepareSSE(w)
	if !ok {
		return
	}
	ch, unsub := s.opts.Scheduler.SubscribeGlobal()
	defer unsub()

	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			_, _ = io.WriteString(w, "event: ping\ndata: {}\n\n")
			flusher.Flush()
		case msg, open := <-ch:
			if !open {
				return
			}
			b, _ := json.Marshal(msg.Data)
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", msg.Event, b)
			flusher.Flush()
		}
	}
}

func (s *Server) handleRunSSE(w http.ResponseWriter, r *http.Request) {
	projID, runID := r.PathValue("project"), r.PathValue("id")
	if err := store.ValidateID(runID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	flusher, ok := prepareSSE(w)
	if !ok {
		return
	}
	ch, unsub := s.opts.Scheduler.SubscribeRun(projID, runID)
	defer unsub()

	gch, gunsub := s.opts.Scheduler.SubscribeGlobal()
	defer gunsub()

	var maxSeq int64
	if past, err := s.opts.Scheduler.ReadEvents(projID, runID); err == nil {
		for _, ev := range past {
			if ev.Seq > maxSeq {
				maxSeq = ev.Seq
			}
			b, _ := json.Marshal(ev)
			_, _ = fmt.Fprintf(w, "event: run-event\ndata: %s\n\n", b)
		}
		flusher.Flush()
	}

	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			_, _ = io.WriteString(w, "event: ping\ndata: {}\n\n")
			flusher.Flush()
		case ev, open := <-ch:
			if !open {
				return
			}
			if ev.Seq > 0 && ev.Seq <= maxSeq {
				continue
			}
			if ev.Seq > maxSeq {
				maxSeq = ev.Seq
			}
			b, _ := json.Marshal(ev)
			_, _ = fmt.Fprintf(w, "event: run-event\ndata: %s\n\n", b)
			flusher.Flush()
		case msg, open := <-gch:
			if !open {
				return
			}
			if msg.Event == "run" {
				if rec, ok := msg.Data.(store.RunRecord); ok && rec.ProjectID == projID && rec.ID == runID {
					b, _ := json.Marshal(rec)
					_, _ = fmt.Fprintf(w, "event: run\ndata: %s\n\n", b)
					flusher.Flush()
				}
			}
		}
	}
}

func prepareSSE(w http.ResponseWriter) (http.Flusher, bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return nil, false
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher.Flush()
	return flusher, true
}

func decodeJSON(r io.Reader, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r, 1<<20))
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
