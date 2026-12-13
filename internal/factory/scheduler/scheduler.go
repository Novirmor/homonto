package scheduler

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Novirmor/homonto/internal/factory/pipeline"
	"github.com/Novirmor/homonto/internal/factory/runner"
	"github.com/Novirmor/homonto/internal/factory/store"
	"github.com/Novirmor/homonto/internal/factory/worktree"
)

// Options configures a Scheduler.
type Options struct {
	DryRun      bool
	MaxParallel int
}

// SubmitRequest describes a new task (1..3 variants) to enqueue.
type SubmitRequest struct {
	ProjectID string `json:"projectId"`
	Task      string `json:"task"`
	Workflow  string `json:"workflow"`
	Runner    string `json:"runner"`
	Model     string `json:"model"`
	Variants  int    `json:"variants"`
	DryRun    bool   `json:"dryRun"`
}

// GlobalMessage is broadcast on /api/events.
type GlobalMessage struct {
	Event string `json:"event"` // run | run-deleted
	Data  any    `json:"data"`
}

type queuedItem struct {
	projectID string
	runID     string
	priority  int64
	createdAt time.Time
}

// Scheduler orchestrates queued runs, worktrees, retries, variants, and SSE broadcasts.
type Scheduler struct {
	reg     *store.Registry
	runners *runner.Registry
	opts    Options

	mu         sync.Mutex
	stores     map[string]*store.Store
	queue      []queuedItem
	active     map[string]context.CancelFunc // key: projectID + "/" + runID
	activeProj map[string]int                // projectID -> active count
	nextSeq    map[string]int64              // key -> next event seq
	globalSubs map[chan GlobalMessage]struct{}
	runSubs    map[string]map[chan store.Event]struct{}
	closed     bool
	wg         sync.WaitGroup
}

// New creates a Scheduler.
func New(reg *store.Registry, runners *runner.Registry, opts Options) *Scheduler {
	if runners == nil {
		runners = runner.DefaultRegistry()
	}
	return &Scheduler{
		reg:        reg,
		runners:    runners,
		opts:       opts,
		stores:     map[string]*store.Store{},
		active:     map[string]context.CancelFunc{},
		activeProj: map[string]int{},
		nextSeq:    map[string]int64{},
		globalSubs: map[chan GlobalMessage]struct{}{},
		runSubs:    map[string]map[chan store.Event]struct{}{},
	}
}

func runKey(projectID, runID string) string { return projectID + "/" + runID }

func (s *Scheduler) storeFor(projectID string) (*store.Store, store.ProjectEntry, error) {
	entry, ok, err := s.reg.Get(projectID)
	if err != nil {
		return nil, store.ProjectEntry{}, err
	}
	if !ok {
		return nil, store.ProjectEntry{}, fmt.Errorf("unknown project %q", projectID)
	}
	s.mu.Lock()
	st := s.stores[projectID]
	s.mu.Unlock()
	if st != nil {
		return st, entry, nil
	}
	st, err = store.Open(entry.Path)
	if err != nil {
		return nil, store.ProjectEntry{}, err
	}
	s.mu.Lock()
	s.stores[projectID] = st
	s.mu.Unlock()
	return st, entry, nil
}

// Recover reconciles persisted runs after a server restart: orphaned running
// runs are marked failed, and queued runs are re-enqueued in priority/FIFO order.
func (s *Scheduler) Recover() error {
	projects, err := s.reg.List()
	if err != nil {
		return err
	}
	var toQueue []queuedItem
	for _, p := range projects {
		st, _, err := s.storeFor(p.ID)
		if err != nil {
			continue
		}
		runs, err := st.LoadRuns()
		if err != nil {
			continue
		}
		for _, r := range runs {
			switch r.Status {
			case store.StatusRunning, store.StatusWaiting:
				now := time.Now().UTC()
				r.Status = store.StatusFailed
				r.Error = "interrupted by server restart"
				r.FinishedAt = &now
				_ = st.SaveRun(r)
			case store.StatusQueued:
				toQueue = append(toQueue, queuedItem{
					projectID: p.ID,
					runID:     r.ID,
					priority:  r.Priority,
					createdAt: r.CreatedAt,
				})
			}
		}
	}
	s.mu.Lock()
	s.queue = append(s.queue, toQueue...)
	s.sortQueueLocked()
	s.mu.Unlock()
	s.dispatch()
	return nil
}

// Submit creates 1..3 variant runs and enqueues them.
func (s *Scheduler) Submit(req SubmitRequest) ([]store.RunRecord, error) {
	task := strings.TrimSpace(req.Task)
	if task == "" {
		return nil, errors.New("task description is required")
	}
	if req.Variants <= 0 {
		req.Variants = 1
	}
	if req.Variants > 3 {
		return nil, errors.New("variants must be between 1 and 3")
	}
	st, entry, err := s.storeFor(req.ProjectID)
	if err != nil {
		return nil, err
	}
	if req.Variants > 1 && !worktree.IsGitRepo(entry.Path) {
		return nil, errors.New("parallel variants require a git repository")
	}
	wf, err := pipeline.FindWorkflow(entry.Path, req.Workflow)
	if err != nil {
		return nil, err
	}
	rnName := req.Runner
	if rnName == "" {
		if cfg, cerr := st.LoadConfig(); cerr == nil && cfg.DefaultRunner != "" {
			rnName = cfg.DefaultRunner
		}
	}
	rn, err := s.runners.Resolve(rnName)
	if err != nil {
		return nil, err
	}
	baseBranch, _ := worktree.CurrentBranch(entry.Path)
	groupID := ""
	if req.Variants > 1 {
		groupID = "grp-" + shortID()
	}

	title := firstLine(task, 72)
	now := time.Now().UTC()
	var created []store.RunRecord

	for v := 1; v <= req.Variants; v++ {
		steps := make([]store.StepState, len(wf.Steps))
		for i, sd := range wf.Steps {
			steps[i] = store.StepState{ID: sd.ID, Kind: sd.Kind(), Status: "pending"}
		}
		rec := store.RunRecord{
			ID:         "run-" + shortID(),
			ProjectID:  entry.ID,
			GroupID:    groupID,
			Variant:    v,
			Title:      title,
			Task:       task,
			Workflow:   wf.Name,
			Runner:     rn.Name(),
			Model:      req.Model,
			Status:     store.StatusQueued,
			BaseBranch: baseBranch,
			Steps:      steps,
			CreatedAt:  now.Add(time.Duration(v) * time.Millisecond),
		}
		if err := st.SaveRun(rec); err != nil {
			return nil, err
		}
		created = append(created, rec)

		s.mu.Lock()
		s.queue = append(s.queue, queuedItem{
			projectID: entry.ID,
			runID:     rec.ID,
			priority:  rec.Priority,
			createdAt: rec.CreatedAt,
		})
		s.sortQueueLocked()
		s.mu.Unlock()

		s.broadcastGlobal(GlobalMessage{Event: "run", Data: rec})
	}
	if req.DryRun {
		s.mu.Lock()
		// dryRun is honored per-run or globally; mark in a quick pass via opts or run field?
		// We pass dryRun via context/closure by storing a map or checking s.opts.DryRun.
		s.mu.Unlock()
	}
	s.dispatch()
	return created, nil
}

func (s *Scheduler) sortQueueLocked() {
	sort.SliceStable(s.queue, func(i, j int) bool {
		if s.queue[i].priority != s.queue[j].priority {
			return s.queue[i].priority > s.queue[j].priority
		}
		return s.queue[i].createdAt.Before(s.queue[j].createdAt)
	})
}

func (s *Scheduler) maxParallelFor(projectPath string, st *store.Store) int {
	if !worktree.IsGitRepo(projectPath) {
		return 1
	}
	if s.opts.MaxParallel > 0 {
		return s.opts.MaxParallel
	}
	if cfg, err := st.LoadConfig(); err == nil && cfg.MaxParallel > 0 {
		return cfg.MaxParallel
	}
	return 2
}

func (s *Scheduler) dispatch() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	var remaining []queuedItem
	for _, item := range s.queue {
		st := s.stores[item.projectID]
		entry, ok, _ := s.reg.Get(item.projectID)
		if !ok || st == nil {
			continue
		}
		capProj := s.maxParallelFor(entry.Path, st)
		if s.activeProj[item.projectID] >= capProj {
			remaining = append(remaining, item)
			continue
		}
		key := runKey(item.projectID, item.runID)
		if _, running := s.active[key]; running {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.active[key] = cancel
		s.activeProj[item.projectID]++
		s.wg.Add(1)
		go s.executeRun(ctx, st, entry, item.runID)
	}
	s.queue = remaining
	s.mu.Unlock()
}

func (s *Scheduler) executeRun(ctx context.Context, st *store.Store, entry store.ProjectEntry, runID string) {
	key := runKey(entry.ID, runID)
	defer func() {
		s.mu.Lock()
		if cancel, ok := s.active[key]; ok {
			cancel()
			delete(s.active, key)
		}
		if s.activeProj[entry.ID] > 0 {
			s.activeProj[entry.ID]--
		}
		s.mu.Unlock()
		s.wg.Done()
		s.dispatch()
	}()

	rec, ok, err := st.GetRun(runID)
	if err != nil || !ok || rec.Status != store.StatusQueued {
		return
	}
	now := time.Now().UTC()
	rec.Status = store.StatusRunning
	rec.StartedAt = &now
	_ = st.SaveRun(rec)
	s.broadcastGlobal(GlobalMessage{Event: "run", Data: rec})
	s.emitEvent(st, entry.ID, runID, store.Event{Type: "status", Text: "running"})

	wf, err := pipeline.FindWorkflow(entry.Path, rec.Workflow)
	if err != nil {
		s.failRun(st, &rec, err.Error())
		return
	}
	wtPath, branch, err := worktree.Create(entry.Path, rec.ID, rec.BaseBranch)
	if err != nil {
		s.failRun(st, &rec, err.Error())
		return
	}
	rec.WorktreePath = wtPath
	rec.Branch = branch
	_ = st.SaveRun(rec)
	s.broadcastGlobal(GlobalMessage{Event: "run", Data: rec})

	stepIndex := map[string]int{}
	for i, sd := range wf.Steps {
		stepIndex[sd.ID] = i
	}

	var prevError string
	retryCounts := map[string]int{}
	idx := 0
	for idx < len(wf.Steps) {
		if ctx.Err() != nil {
			s.cancelRun(st, &rec)
			return
		}
		sd := wf.Steps[idx]
		stepStart := time.Now().UTC()
		rec.Steps[idx].Status = "running"
		rec.Steps[idx].Attempts++
		rec.Steps[idx].StartedAt = &stepStart
		_ = st.SaveRun(rec)
		s.broadcastGlobal(GlobalMessage{Event: "run", Data: rec})
		s.emitEvent(st, entry.ID, runID, store.Event{Type: "step_start", StepID: sd.ID, Text: sd.ID})

		var stepErr error
		if sd.Command != "" {
			stepErr = s.runShellStep(ctx, st, entry.ID, runID, sd, wtPath)
		} else {
			rnName := sd.Runner
			if rnName == "" {
				rnName = rec.Runner
			}
			rn, rerr := s.runners.Resolve(rnName)
			if rerr != nil {
				stepErr = rerr
			} else {
				model := sd.Model
				if model == "" {
					model = rec.Model
				}
				prompt := pipeline.RenderPrompt(sd.Prompt, rec.Task, prevError)
				res, rerr := rn.Run(ctx, runner.Request{
					WorkDir: wtPath,
					Prompt:  prompt,
					Model:   model,
					DryRun:  s.opts.DryRun,
				}, func(ev store.Event) {
					ev.StepID = sd.ID
					s.emitEvent(st, entry.ID, runID, ev)
				})
				rec.Steps[idx].Tokens += res.Tokens
				rec.Steps[idx].CostUSD += res.CostUSD
				rec.Steps[idx].SessionID = res.SessionID
				rec.TokensUsed += res.Tokens
				rec.CostUSD += res.CostUSD
				stepErr = rerr
			}
		}

		stepEnd := time.Now().UTC()
		rec.Steps[idx].FinishedAt = &stepEnd
		if stepErr == nil {
			rec.Steps[idx].Status = "done"
			rec.Steps[idx].Error = ""
			prevError = ""
			s.emitEvent(st, entry.ID, runID, store.Event{Type: "step_end", StepID: sd.ID, Text: "done"})
			idx++
			continue
		}

		if ctx.Err() != nil {
			rec.Steps[idx].Status = "cancelled"
			_ = st.SaveRun(rec)
			s.cancelRun(st, &rec)
			return
		}

		rec.Steps[idx].Status = "failed"
		rec.Steps[idx].Error = stepErr.Error()
		s.emitEvent(st, entry.ID, runID, store.Event{Type: "error", StepID: sd.ID, Error: stepErr.Error()})

		if sd.OnFail != nil && sd.OnFail.Max > 0 && retryCounts[sd.ID] < sd.OnFail.Max {
			retryCounts[sd.ID]++
			prevError = stepErr.Error()
			target := sd.ID
			if sd.OnFail.Retry != "" {
				target = sd.OnFail.Retry
			}
			if nextIdx, ok := stepIndex[target]; ok {
				idx = nextIdx
				continue
			}
		}

		s.failRun(st, &rec, stepErr.Error())
		s.pruneWorktrees(st, entry.Path)
		return
	}

	fin := time.Now().UTC()
	rec.FinishedAt = &fin
	if worktree.HasChanges(wtPath, rec.BaseBranch) {
		rec.Status = store.StatusReview
	} else {
		rec.Status = store.StatusDone
	}
	_ = st.SaveRun(rec)
	s.emitEvent(st, entry.ID, runID, store.Event{Type: "status", Text: string(rec.Status)})
	s.broadcastGlobal(GlobalMessage{Event: "run", Data: rec})
	s.pruneWorktrees(st, entry.Path)
}

func (s *Scheduler) runShellStep(ctx context.Context, st *store.Store, projectID, runID string, sd pipeline.StepDef, workDir string) error {
	cmd := exec.Command("sh", "-c", sd.Command)
	cmd.Dir = workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			if cmd.Process != nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
			}
		case <-done:
		}
	}()

	var errBuf strings.Builder
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			s.emitEvent(st, projectID, runID, store.Event{Type: "text", StepID: sd.ID, Text: sc.Text()})
		}
	}()
	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			line := sc.Text()
			if errBuf.Len() < 32*1024 {
				errBuf.WriteString(line)
				errBuf.WriteByte('\n')
			}
			s.emitEvent(st, projectID, runID, store.Event{Type: "text", StepID: sd.ID, Text: line})
		}
	}()
	wg.Wait()
	waitErr := cmd.Wait()
	close(done)
	if waitErr != nil {
		if msg := strings.TrimSpace(errBuf.String()); msg != "" {
			return fmt.Errorf("%w: %s", waitErr, msg)
		}
		return waitErr
	}
	return nil
}

func (s *Scheduler) failRun(st *store.Store, rec *store.RunRecord, msg string) {
	fin := time.Now().UTC()
	rec.Status = store.StatusFailed
	rec.Error = msg
	rec.FinishedAt = &fin
	_ = st.SaveRun(*rec)
	s.emitEvent(st, rec.ProjectID, rec.ID, store.Event{Type: "status", Text: string(store.StatusFailed), Error: msg})
	s.broadcastGlobal(GlobalMessage{Event: "run", Data: *rec})
}

func (s *Scheduler) cancelRun(st *store.Store, rec *store.RunRecord) {
	fin := time.Now().UTC()
	rec.Status = store.StatusCancelled
	rec.FinishedAt = &fin
	_ = st.SaveRun(*rec)
	s.emitEvent(st, rec.ProjectID, rec.ID, store.Event{Type: "status", Text: string(store.StatusCancelled)})
	s.broadcastGlobal(GlobalMessage{Event: "run", Data: *rec})
}

func (s *Scheduler) pruneWorktrees(st *store.Store, repoRoot string) {
	cfg, err := st.LoadConfig()
	if err != nil || cfg.WorktreeRetention <= 0 {
		return
	}
	runs, err := st.LoadRuns()
	if err != nil {
		return
	}
	var finished []worktree.RunRef
	for _, r := range runs {
		if r.Status.IsTerminal() && r.FinishedAt != nil && r.WorktreePath != "" {
			finished = append(finished, worktree.RunRef{
				ID:           r.ID,
				WorktreePath: r.WorktreePath,
				Branch:       r.Branch,
				FinishedAt:   *r.FinishedAt,
			})
		}
	}
	_, _ = worktree.PruneRetention(repoRoot, finished, cfg.WorktreeRetention)
}

// Cancel stops a queued or running run.
func (s *Scheduler) Cancel(projectID, runID string) error {
	st, _, err := s.storeFor(projectID)
	if err != nil {
		return err
	}
	key := runKey(projectID, runID)
	s.mu.Lock()
	// Remove from queue if still queued.
	kept := s.queue[:0]
	wasQueued := false
	for _, q := range s.queue {
		if q.projectID == projectID && q.runID == runID {
			wasQueued = true
			continue
		}
		kept = append(kept, q)
	}
	s.queue = kept
	cancel := s.active[key]
	s.mu.Unlock()

	if cancel != nil {
		cancel()
		return nil
	}
	if wasQueued {
		if rec, ok, err := st.GetRun(runID); err == nil && ok {
			s.cancelRun(st, &rec)
		}
		return nil
	}
	rec, ok, err := st.GetRun(runID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("unknown run %q", runID)
	}
	if !rec.Status.IsTerminal() {
		s.cancelRun(st, &rec)
	}
	return nil
}

// RunFirst bumps a queued run's priority to the front of the queue.
func (s *Scheduler) RunFirst(projectID, runID string) (store.RunRecord, error) {
	st, _, err := s.storeFor(projectID)
	if err != nil {
		return store.RunRecord{}, err
	}
	rec, ok, err := st.GetRun(runID)
	if err != nil || !ok {
		return store.RunRecord{}, fmt.Errorf("unknown run %q", runID)
	}
	if rec.Status != store.StatusQueued {
		return rec, nil
	}
	rec.Priority = time.Now().UnixNano()
	if err := st.SaveRun(rec); err != nil {
		return store.RunRecord{}, err
	}
	s.mu.Lock()
	for i := range s.queue {
		if s.queue[i].projectID == projectID && s.queue[i].runID == runID {
			s.queue[i].priority = rec.Priority
		}
	}
	s.sortQueueLocked()
	s.mu.Unlock()
	s.broadcastGlobal(GlobalMessage{Event: "run", Data: rec})
	return rec, nil
}

// PickVariant selects the winning variant in a group and cancels/archives the losers.
func (s *Scheduler) PickVariant(projectID, groupID, winnerRunID string) (store.RunRecord, error) {
	st, entry, err := s.storeFor(projectID)
	if err != nil {
		return store.RunRecord{}, err
	}
	runs, err := st.LoadRuns()
	if err != nil {
		return store.RunRecord{}, err
	}
	var winner store.RunRecord
	foundWinner := false
	for _, r := range runs {
		if r.GroupID != groupID {
			continue
		}
		if r.ID == winnerRunID {
			winner = r
			foundWinner = true
			continue
		}
		if !r.Status.IsTerminal() {
			_ = s.Cancel(projectID, r.ID)
		}
		_ = worktree.Remove(entry.Path, r.WorktreePath, r.Branch)
		r.Archived = true
		r.WorktreePath = ""
		_ = st.SaveRun(r)
		s.broadcastGlobal(GlobalMessage{Event: "run", Data: r})
	}
	if !foundWinner {
		return store.RunRecord{}, fmt.Errorf("winner %q not in group %q", winnerRunID, groupID)
	}
	return winner, nil
}

// Archive toggles archived state on a run.
func (s *Scheduler) Archive(projectID, runID string, archived bool) (store.RunRecord, error) {
	st, _, err := s.storeFor(projectID)
	if err != nil {
		return store.RunRecord{}, err
	}
	rec, ok, err := st.GetRun(runID)
	if err != nil || !ok {
		return store.RunRecord{}, fmt.Errorf("unknown run %q", runID)
	}
	rec.Archived = archived
	if err := st.SaveRun(rec); err != nil {
		return store.RunRecord{}, err
	}
	s.broadcastGlobal(GlobalMessage{Event: "run", Data: rec})
	return rec, nil
}

// RemoveWorktree explicitly cleans up a run's worktree checkout.
func (s *Scheduler) RemoveWorktree(projectID, runID string) error {
	st, entry, err := s.storeFor(projectID)
	if err != nil {
		return err
	}
	rec, ok, err := st.GetRun(runID)
	if err != nil || !ok {
		return fmt.Errorf("unknown run %q", runID)
	}
	if err := worktree.Remove(entry.Path, rec.WorktreePath, rec.Branch); err != nil {
		return err
	}
	rec.WorktreePath = ""
	if err := st.SaveRun(rec); err != nil {
		return err
	}
	s.broadcastGlobal(GlobalMessage{Event: "run", Data: rec})
	return nil
}

// Delete removes a run, its event log, and its worktree.
func (s *Scheduler) Delete(projectID, runID string) error {
	_ = s.Cancel(projectID, runID)
	st, entry, err := s.storeFor(projectID)
	if err != nil {
		return err
	}
	if rec, ok, _ := st.GetRun(runID); ok {
		_ = worktree.Remove(entry.Path, rec.WorktreePath, rec.Branch)
	}
	if err := st.DeleteRun(runID); err != nil {
		return err
	}
	s.broadcastGlobal(GlobalMessage{Event: "run-deleted", Data: map[string]string{"projectId": projectID, "id": runID}})
	return nil
}

// CreateDraftPR opens a draft PR for a finished run (never merges).
func (s *Scheduler) CreateDraftPR(ctx context.Context, projectID, runID string, dryRun bool) (string, error) {
	st, _, err := s.storeFor(projectID)
	if err != nil {
		return "", err
	}
	rec, ok, err := st.GetRun(runID)
	if err != nil || !ok {
		return "", fmt.Errorf("unknown run %q", runID)
	}
	url, err := worktree.CreateDraftPR(ctx, rec.WorktreePath, rec.Branch, rec.BaseBranch, rec.Title, rec.Task, dryRun || s.opts.DryRun)
	if err != nil {
		return "", err
	}
	rec.PRURL = url
	rec.Status = store.StatusDone
	if err := st.SaveRun(rec); err != nil {
		return "", err
	}
	s.broadcastGlobal(GlobalMessage{Event: "run", Data: rec})
	return url, nil
}

// Diff returns the unified diff for a run's worktree.
func (s *Scheduler) Diff(projectID, runID string) (string, error) {
	st, _, err := s.storeFor(projectID)
	if err != nil {
		return "", err
	}
	rec, ok, err := st.GetRun(runID)
	if err != nil || !ok {
		return "", fmt.Errorf("unknown run %q", runID)
	}
	return worktree.Diff(rec.WorktreePath, rec.BaseBranch)
}

// ListRuns returns all runs for projectID.
func (s *Scheduler) ListRuns(projectID string) ([]store.RunRecord, error) {
	st, _, err := s.storeFor(projectID)
	if err != nil {
		return nil, err
	}
	return st.LoadRuns()
}

// GetRun returns a single run record.
func (s *Scheduler) GetRun(projectID, runID string) (store.RunRecord, bool, error) {
	st, _, err := s.storeFor(projectID)
	if err != nil {
		return store.RunRecord{}, false, err
	}
	return st.GetRun(runID)
}

// ReadEvents reads persisted events for a run.
func (s *Scheduler) ReadEvents(projectID, runID string) ([]store.Event, error) {
	st, _, err := s.storeFor(projectID)
	if err != nil {
		return nil, err
	}
	return st.ReadEvents(runID)
}

// SubscribeGlobal registers a listener for global run updates.
func (s *Scheduler) SubscribeGlobal() (<-chan GlobalMessage, func()) {
	ch := make(chan GlobalMessage, 64)
	s.mu.Lock()
	s.globalSubs[ch] = struct{}{}
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		delete(s.globalSubs, ch)
		close(ch)
		s.mu.Unlock()
	}
}

// SubscribeRun registers a listener for one run's live events.
func (s *Scheduler) SubscribeRun(projectID, runID string) (<-chan store.Event, func()) {
	key := runKey(projectID, runID)
	ch := make(chan store.Event, 128)
	s.mu.Lock()
	if s.runSubs[key] == nil {
		s.runSubs[key] = map[chan store.Event]struct{}{}
	}
	s.runSubs[key][ch] = struct{}{}
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		if subs := s.runSubs[key]; subs != nil {
			delete(subs, ch)
			if len(subs) == 0 {
				delete(s.runSubs, key)
			}
		}
		close(ch)
		s.mu.Unlock()
	}
}

func (s *Scheduler) emitEvent(st *store.Store, projectID, runID string, ev store.Event) {
	key := runKey(projectID, runID)
	s.mu.Lock()
	seq := s.nextSeq[key] + 1
	s.nextSeq[key] = seq
	ev.Seq = seq
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	subs := make([]chan store.Event, 0, len(s.runSubs[key]))
	for ch := range s.runSubs[key] {
		subs = append(subs, ch)
	}
	s.mu.Unlock()

	_ = st.AppendEvent(runID, ev)
	for _, ch := range subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (s *Scheduler) broadcastGlobal(msg GlobalMessage) {
	s.mu.Lock()
	subs := make([]chan GlobalMessage, 0, len(s.globalSubs))
	for ch := range s.globalSubs {
		subs = append(subs, ch)
	}
	s.mu.Unlock()
	for _, ch := range subs {
		select {
		case ch <- msg:
		default:
		}
	}
}

// Shutdown cancels active runs and waits for workers to exit.
func (s *Scheduler) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	for _, cancel := range s.active {
		cancel()
	}
	s.mu.Unlock()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func shortID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func firstLine(s string, max int) string {
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	if len(s) > max {
		return s[:max-1] + "…"
	}
	return s
}
