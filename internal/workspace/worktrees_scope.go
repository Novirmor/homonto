package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/Novirmor/homonto/internal/tomlutil"
	"github.com/Novirmor/homonto/internal/workflowroot"
	"github.com/pelletier/go-toml/v2"
)

func LoadScopeRoot(root string, aliases []string) (l Layout, err error) {
	root, err = filepath.Abs(root)
	if err != nil {
		return l, err
	}
	l = Layout{ConfigPath: filepath.Join(root, "homonto.toml"), ConfigRoot: root, WorkflowRoot: filepath.Join(root, "docs"), GitMode: "existing"}
	defer func() {
		if err != nil {
			err = fmt.Errorf("config %q: %w", l.ConfigPath, err)
		}
	}()
	data, err := os.ReadFile(l.ConfigPath)
	if err != nil {
		if _, statErr := os.Lstat(l.ConfigPath); !os.IsNotExist(statErr) || !errors.Is(err, os.ErrNotExist) {
			return l, err
		}
		return l, workflowroot.ValidateLayout(l.ConfigPath, "docs", l.GitMode, 0)
	}
	var c struct {
		SchemaVersion int `toml:"schema_version"`
		Workflow      struct {
			Root string  `toml:"root"`
			Git  *string `toml:"git"`
		} `toml:"workflow"`
		Worktrees *struct {
			Dir string `toml:"dir"`
		} `toml:"worktrees"`
		Repos map[string]string `toml:"repos"`
	}
	if err := toml.Unmarshal(tomlutil.StripBOM(data), &c); err != nil {
		return l, fmt.Errorf("parse config: %w", err)
	}
	if c.SchemaVersion < 0 || c.SchemaVersion >= 2 || len(aliases) != 0 || c.Workflow.Git != nil || c.Worktrees != nil {
		return LoadRoot(root)
	}
	l.SchemaVersion = c.SchemaVersion
	workflow := strings.TrimSpace(c.Workflow.Root)
	if workflow == "" {
		workflow = "docs"
	}
	workflow = filepath.Clean(workflow)
	if filepath.IsAbs(workflow) || workflow == "." || workflow == ".." || strings.HasPrefix(workflow, ".."+string(filepath.Separator)) || strings.Contains(workflow, `\`) || strings.IndexFunc(workflow, unicode.IsControl) >= 0 {
		return l, fmt.Errorf("workflow.root %q must be a safe relative path below the configuration repository", c.Workflow.Root)
	}
	l.WorkflowRoot = filepath.Join(root, workflow)
	resolved, err := canonical(l.WorkflowRoot)
	if err != nil {
		return l, err
	}
	base, err := canonical(root)
	if err != nil {
		return l, err
	}
	if !within(base, resolved) {
		return l, fmt.Errorf("workflow.root resolves outside the configuration repository through symlink")
	}
	return l, workflowroot.ValidateLayout(l.ConfigPath, workflow, l.GitMode, l.SchemaVersion)
}

// SourceDirs resolves only a change's selected authorities to execution paths.
// A missing config is the legacy root-only case; malformed config never falls back.
func SourceDirs(configRoot, workflow, change string, aliases []string) (map[string]string, error) {
	if err := checkWorktreeNames(workflow, change); err != nil {
		return nil, err
	}
	l, err := LoadScopeRoot(configRoot, aliases)
	if err != nil {
		return nil, err
	}
	return SourceDirsForLayout(context.Background(), l, workflow, change, aliases)
}

func SourceDirsForLayout(ctx context.Context, l Layout, workflow, change string, aliases []string) (map[string]string, error) {
	if err := checkWorktreeNames(workflow, change); err != nil {
		return nil, err
	}
	selected, err := worktreeAliases(l, aliases)
	if err != nil {
		return nil, err
	}
	r, err := readWorktreeRegistry(l)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(selected))
	for _, alias := range selected {
		path, err := worktreeAuthority(l, alias)
		if err != nil {
			return nil, err
		}
		for _, w := range r.Entries {
			if w.Workflow == workflow && w.Change == change && w.Repo == alias && w.Role != "receiver" {
				if err := validateWorktree(ctx, l, w); err != nil {
					return nil, err
				}
				path = w.Path
			}
		}
		out[alias] = path
	}
	return out, nil
}

// SourceAnchor is a lifecycle-owned immutable source base and integration target.
type SourceAnchor struct {
	Commit string
	Branch string
}

// SourceAnchors returns the recorded generation and bases without modifying state.
// A supplied identity also permits terminal/archived resume of that generation.
func SourceAnchors(l Layout, workflow, change, identity string) (string, map[string]SourceAnchor, error) {
	if err := checkWorktreeNames(workflow, change); err != nil {
		return "", nil, err
	}
	s, err := bindingState(l, workflow, change, identity, identity == "")
	if err != nil {
		return "", nil, err
	}
	anchors := make(map[string]SourceAnchor, len(s.RepoBases))
	for alias, base := range s.RepoBases {
		anchors[alias] = SourceAnchor{Commit: base.BaseRef, Branch: base.BaseBranch}
	}
	return s.identity, anchors, nil
}

func SourceDirsForActiveState(ctx context.Context, l Layout, workflow, change string) (map[string]string, error) {
	if err := checkWorktreeNames(workflow, change); err != nil {
		return nil, err
	}
	s, err := bindingState(l, workflow, change, "", true)
	if err != nil {
		return nil, err
	}
	if s.RepoMode != "explicit" && len(s.Repos) == 0 && len(s.RepoBases) == 0 {
		l.SchemaVersion = 1
	} else if (s.RepoMode == "explicit") != l.ExplicitRepos() {
		return nil, fmt.Errorf("worktree: source scope changed between legacy and explicit configuration; restore the recorded configuration")
	}
	selected, err := worktreeAliases(l, s.Repos)
	if err != nil {
		return nil, err
	}
	for _, alias := range selected {
		path, err := worktreeAuthority(l, alias)
		if err != nil {
			return nil, err
		}
		if err := realWorktreePath(path, true); err != nil {
			return nil, err
		}
		if s.RepoBases[alias].GitCommonDir != "" {
			common, err := worktreeCommon(ctx, path)
			if err != nil {
				return nil, err
			}
			if err := s.checkAuthority(l, alias, common); err != nil {
				return nil, err
			}
		}
	}
	r, err := readWorktreeRegistry(l)
	if err != nil {
		return nil, err
	}
	for _, w := range r.Entries {
		if w.Workflow == workflow && w.Change == change {
			if w.StateID != s.identity {
				return nil, fmt.Errorf("worktree: ownership: state identity mismatch for %s/%s", workflow, change)
			}
			if err := validateWorktree(ctx, l, w); err != nil {
				return nil, err
			}
		}
	}
	return SourceDirsForLayout(ctx, l, workflow, change, s.Repos)
}

// CreateWorktree registers and creates an isolated checkout without touching the
// declared checkout's HEAD, index, or working files. Repeating a ready binding is
// idempotent; an interrupted operation remains visible and fails closed.
