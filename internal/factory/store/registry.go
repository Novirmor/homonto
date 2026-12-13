package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Novirmor/homonto/internal/fsutil"
)

var nonSlug = regexp.MustCompile(`[^a-z0-9-]+`)

// Registry manages the global list of known projects (~/.config/homonto/factory.json).
type Registry struct {
	path string
	mu   sync.Mutex
}

// DefaultRegistryPath returns ~/.config/homonto/factory.json.
func DefaultRegistryPath() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", herr
		}
		cfgDir = filepath.Join(home, ".config")
	}
	return filepath.Join(cfgDir, "homonto", "factory.json"), nil
}

// OpenRegistry opens or initializes a project registry at path.
func OpenRegistry(path string) (*Registry, error) {
	if path == "" {
		var err error
		path, err = DefaultRegistryPath()
		if err != nil {
			return nil, err
		}
	}
	return &Registry{path: path}, nil
}

func (r *Registry) loadLocked() ([]ProjectEntry, error) {
	data, err := os.ReadFile(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []ProjectEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("factory registry: parse %s: %w", r.path, err)
	}
	return entries, nil
}

func (r *Registry) saveLocked(entries []ProjectEntry) error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(r.path, append(data, '\n'))
}

// List returns all registered projects.
func (r *Registry) List() ([]ProjectEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.loadLocked()
}

// Get returns a registered project by ID.
func (r *Registry) Get(id string) (ProjectEntry, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entries, err := r.loadLocked()
	if err != nil {
		return ProjectEntry{}, false, err
	}
	for _, e := range entries {
		if e.ID == id {
			return e, true, nil
		}
	}
	return ProjectEntry{}, false, nil
}

// Register adds projectPath if not already registered and returns its entry.
func (r *Registry) Register(projectPath string) (ProjectEntry, error) {
	abs, err := filepath.Abs(projectPath)
	if err != nil {
		return ProjectEntry{}, err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return ProjectEntry{}, fmt.Errorf("factory registry: %q is not an accessible directory", abs)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	entries, err := r.loadLocked()
	if err != nil {
		return ProjectEntry{}, err
	}
	for _, e := range entries {
		if e.Path == abs {
			return e, nil
		}
	}

	base := slugify(filepath.Base(abs))
	id := base
	used := map[string]bool{}
	for _, e := range entries {
		used[e.ID] = true
	}
	for n := 2; used[id]; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}

	entry := ProjectEntry{
		ID:      id,
		Path:    abs,
		Name:    filepath.Base(abs),
		AddedAt: time.Now().UTC(),
	}
	entries = append(entries, entry)
	if err := r.saveLocked(entries); err != nil {
		return ProjectEntry{}, err
	}
	return entry, nil
}

// Remove deletes a project from the registry without touching disk files.
func (r *Registry) Remove(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	entries, err := r.loadLocked()
	if err != nil {
		return err
	}
	kept := make([]ProjectEntry, 0, len(entries))
	found := false
	for _, e := range entries {
		if e.ID == id {
			found = true
			continue
		}
		kept = append(kept, e)
	}
	if !found {
		return fmt.Errorf("factory registry: unknown project %q", id)
	}
	return r.saveLocked(kept)
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = nonSlug.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "project"
	}
	return s
}
