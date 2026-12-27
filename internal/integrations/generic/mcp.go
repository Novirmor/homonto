package generic

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/adapter/mcpdoc"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/snapshot"
	"github.com/Novirmor/homonto/internal/state"
)

const mcpKey = "genfile.mcp"

func recordedTarget(desired string) (mcpdoc.Target, error) {
	// #156 stored the absolute path and a hash of the single-server file.
	if filepath.IsAbs(desired) {
		return mcpdoc.Target{Path: desired, Format: config.GenericMCPServers}, nil
	}
	var t mcpdoc.Target
	err := json.Unmarshal([]byte(desired), &t)
	return t, err
}

type mcpPlan struct {
	change adapter.Change
	edits  []mcpdoc.Edit
	target mcpdoc.Target
	server string
}

func (a *Adapter) planMCP(cfg *config.Config, st *state.State) (mcpPlan, error) {
	layout := cfg.GenericLayout()
	want := a.binding(cfg).server(layout.MCPFormat)
	dst := filePath(a.ProjectRoot, layout, mcpKey)
	entry, recorded := st.Get(Tool, mcpKey)
	var plan mcpPlan
	var old mcpdoc.Target
	if recorded {
		var err error
		old, err = recordedTarget(entry.Desired)
		if err != nil {
			return plan, err
		}
		if want == "" || old.Path != dst || old.Format != layout.MCPFormat {
			edit, err := old.Inspect(a.ProjectRoot)
			if err != nil {
				return plan, err
			}
			if edit.Before != "" {
				if old.Hash(edit.Before) != entry.Applied {
					return plan, fmt.Errorf("%w: generic: %s: locally edited %s.homonto", adapter.ErrOwnership, old.Path, old.Format)
				}
				edit.Target = old
				plan.edits = append(plan.edits, edit)
			}
		}
	}
	if want == "" {
		if recorded {
			plan.change = adapter.Change{Key: mcpKey, Action: adapter.ActionDelete, Cause: adapter.CauseRemove, Old: old.Path}
		}
		return plan, nil
	}
	// A move would otherwise merge the server into the previous manifest
	// just before whole-file cleanup removes it.
	for _, key := range []string{"genfile.hooks", "genfile.rules"} {
		if previous, ok := st.Get(Tool, key); ok && previous.Desired == dst {
			return plan, fmt.Errorf("generic: %s is still managed as %s; move it before using it for MCP", dst, key)
		}
	}
	edit, err := (mcpdoc.Target{Path: dst, Format: layout.MCPFormat}).Inspect(a.ProjectRoot)
	if err != nil {
		return plan, err
	}
	same := recorded && old.Path == dst && old.Format == layout.MCPFormat
	if same {
		edit.Target = old
	} else if old.Path == dst {
		edit.KeepFile = old.KeepFile
	}
	if edit.Before != "" && edit.Before != want && (!same || edit.Hash(edit.Before) != entry.Applied) {
		return plan, fmt.Errorf("%w: generic: %s: %s.homonto is foreign or locally edited", adapter.ErrOwnership, dst, edit.Format)
	}
	if edit.Before != want {
		edit.After = want
		plan.edits = append(plan.edits, edit)
	}
	plan.target, plan.server = edit.Target, want
	change := adapter.Change{Key: mcpKey, New: dst, Old: old.Path, Action: adapter.ActionUpdate, Cause: adapter.CauseUpdate}
	switch {
	case recorded && !same:
		change.Cause = adapter.CauseRelocate
	case edit.Before == want:
		if same && entry.Applied == edit.Hash(want) {
			return plan, nil
		}
		change.Action, change.Cause = adapter.ActionAdopt, adapter.CauseAdopt
	case !recorded:
		change.Action, change.Cause = adapter.ActionCreate, adapter.CauseDeclare
	case entry.Applied == edit.Hash(want):
		change.Cause = adapter.CauseDriftFix
	}
	plan.change = change
	return plan, nil
}

// SharedCheckpoint captures only validated server entries, not other servers or
// credentials in the same file.
func (a *Adapter) SharedCheckpoint(cfg *config.Config, st *state.State, change adapter.Change) ([]snapshot.SharedEntry, error) {
	p, err := a.planMCP(cfg, st)
	if err != nil {
		return nil, err
	}
	if p.change != change {
		return nil, fmt.Errorf("generic: stale MCP plan")
	}
	entries := make([]snapshot.SharedEntry, len(p.edits))
	for i, edit := range p.edits {
		entries[i] = edit.Checkpoint()
	}
	return entries, nil
}

func (p mcpPlan) apply(root string, st *state.State) error {
	for _, edit := range p.edits {
		if err := edit.Write(root, false); err != nil {
			return err
		}
	}
	if p.change.Action == adapter.ActionDelete {
		st.Delete(Tool, mcpKey)
	} else if p.change.Key != "" {
		ref, _ := json.Marshal(p.target)
		st.Set(Tool, mcpKey, string(ref), p.target.Hash(p.server))
	}
	return nil
}
