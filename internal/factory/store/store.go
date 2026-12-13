package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"

	"github.com/Novirmor/homonto/internal/fsutil"
)

var validID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// ValidateID checks that a run or group ID is safe for filesystem paths.
func ValidateID(id string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("factory store: invalid id %q", id)
	}
	return nil
}

// Store persists runs, events, and config under <projectRoot>/.homonto/factory/.
type Store struct {
	root string
	mu   sync.Mutex
}

// Open returns a Store rooted at <projectRoot>/.homonto/factory/.
func Open(projectRoot string) (*Store, error) {
	if projectRoot == "" {
		return nil, errors.New("factory store: project root is required")
	}
	abs, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}
	return &Store{root: filepath.Join(abs, ".homonto", "factory")}, nil
}

// Root returns the .homonto/factory directory path.
func (s *Store) Root() string { return s.root }

func (s *Store) runsFile() string   { return filepath.Join(s.root, "runs.json") }
func (s *Store) configFile() string { return filepath.Join(s.root, "config.json") }
func (s *Store) eventsFile(runID string) (string, error) {
	if err := ValidateID(runID); err != nil {
		return "", err
	}
	return filepath.Join(s.root, "runs", runID+".ndjson"), nil
}

func (s *Store) ensureDir(dir string) error {
	return os.MkdirAll(dir, 0o755)
}

// LoadRuns returns all persisted runs sorted newest-first by CreatedAt.
func (s *Store) LoadRuns() ([]RunRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadRunsLocked()
}

func (s *Store) loadRunsLocked() ([]RunRecord, error) {
	data, err := os.ReadFile(s.runsFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var runs []RunRecord
	if err := json.Unmarshal(data, &runs); err != nil {
		return nil, fmt.Errorf("factory store: parse runs.json: %w", err)
	}
	sort.Slice(runs, func(i, j int) bool {
		return runs[i].CreatedAt.After(runs[j].CreatedAt)
	})
	return runs, nil
}

func (s *Store) writeRunsLocked(runs []RunRecord) error {
	if err := s.ensureDir(s.root); err != nil {
		return err
	}
	clean := make([]RunRecord, len(runs))
	for i, r := range runs {
		r.Usage = nil // live-only
		clean[i] = r
	}
	data, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(s.runsFile(), append(data, '\n'))
}

// SaveRun inserts or updates a run record atomically.
func (s *Store) SaveRun(r RunRecord) error {
	if err := ValidateID(r.ID); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	runs, err := s.loadRunsLocked()
	if err != nil {
		return err
	}
	replaced := false
	for i := range runs {
		if runs[i].ID == r.ID {
			runs[i] = r
			replaced = true
			break
		}
	}
	if !replaced {
		runs = append(runs, r)
	}
	return s.writeRunsLocked(runs)
}

// GetRun returns one run by ID.
func (s *Store) GetRun(id string) (RunRecord, bool, error) {
	if err := ValidateID(id); err != nil {
		return RunRecord{}, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	runs, err := s.loadRunsLocked()
	if err != nil {
		return RunRecord{}, false, err
	}
	for _, r := range runs {
		if r.ID == id {
			return r, true, nil
		}
	}
	return RunRecord{}, false, nil
}

// DeleteRun removes a run record and its NDJSON event log.
func (s *Store) DeleteRun(id string) error {
	evPath, err := s.eventsFile(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	runs, err := s.loadRunsLocked()
	if err != nil {
		return err
	}
	kept := make([]RunRecord, 0, len(runs))
	for _, r := range runs {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	if err := s.writeRunsLocked(kept); err != nil {
		return err
	}
	if err := os.Remove(evPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// AppendEvent appends a single event line to runs/<id>.ndjson.
func (s *Store) AppendEvent(runID string, ev Event) error {
	evPath, err := s.eventsFile(runID)
	if err != nil {
		return err
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureDir(filepath.Dir(evPath)); err != nil {
		return err
	}
	f, err := os.OpenFile(evPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = f.Write(append(line, '\n'))
	return err
}

// ReadEvents reads all events from runs/<id>.ndjson in order.
func (s *Store) ReadEvents(runID string) ([]Event, error) {
	evPath, err := s.eventsFile(runID)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.Open(evPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var out []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			continue
		}
		out = append(out, ev)
	}
	return out, sc.Err()
}

// LoadConfig reads .homonto/factory/config.json, falling back to defaults.
func (s *Store) LoadConfig() (ProjectConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg := DefaultProjectConfig()
	data, err := os.ReadFile(s.configFile())
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultProjectConfig(), fmt.Errorf("factory store: parse config.json: %w", err)
	}
	if cfg.MaxParallel <= 0 {
		cfg.MaxParallel = 2
	}
	if cfg.WorktreeRetention < 0 {
		cfg.WorktreeRetention = 10
	}
	return cfg, nil
}

// SaveConfig writes .homonto/factory/config.json atomically.
func (s *Store) SaveConfig(cfg ProjectConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureDir(s.root); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(s.configFile(), append(data, '\n'))
}
