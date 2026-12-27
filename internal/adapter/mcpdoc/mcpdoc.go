// Package mcpdoc reconciles a single stdio server in a shared JSON file.
// Only the managed value, never the surrounding config, enters a checkpoint.
package mcpdoc

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/jsonutil"
	"github.com/Novirmor/homonto/internal/secret"
	"github.com/Novirmor/homonto/internal/snapshot"
	"github.com/tailscale/hujson"
)

// Target remembers which empty containers predated installation.
type Target struct {
	Path     string `json:"path"`
	Format   string `json:"format"`
	KeepFile bool   `json:"keepFile,omitempty"`
	KeepMap  bool   `json:"keepMap,omitempty"`
}

// Edit is reversible even if other servers change between apply and undo.
type Edit struct {
	Target
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

func (t Target) key() string { return t.Format + ".homonto" }

// Hash matches the single-server documents written by the original adapter.
func (t Target) Hash(server string) string {
	if server == "" {
		return ""
	}
	doc, _ := json.MarshalIndent(map[string]map[string]json.RawMessage{
		t.Format: {"homonto": json.RawMessage(server)},
	}, "", "  ")
	return secret.Hash(string(doc) + "\n")
}

func (t Target) read(root string) (*hujson.Value, bool, error) {
	dir := filepath.Dir(t.Path)
	rel, err := filepath.Rel(root, t.Path)
	if root == "" || err != nil || t.Path != filepath.Clean(t.Path) ||
		strings.Contains("/"+filepath.ToSlash(rel)+"/", "/.git/") ||
		(t.Format != "mcp" && t.Format != "mcpServers") {
		return nil, false, fmt.Errorf("invalid MCP destination %q", t.Path)
	}
	if err := fsutil.RequireRealParents(root, dir); err != nil {
		return nil, false, err
	}
	info, err := os.Lstat(t.Path)
	exists := !os.IsNotExist(err)
	if exists && err != nil {
		return nil, false, err
	}
	var data []byte
	if exists {
		if !info.Mode().IsRegular() {
			return nil, false, fmt.Errorf("refusing non-regular MCP file %s", t.Path)
		}
		data, err = os.ReadFile(t.Path)
		if err != nil {
			return nil, false, err
		}
	}
	if len(data) == 0 {
		data = []byte("{}")
	}
	doc, err := hujson.Parse(data)
	if err != nil || doc.Value.Kind() != '{' {
		return nil, false, fmt.Errorf("%s: expected a JSON object", t.Path)
	}
	// Refuse ambiguous ownership: JSON consumers disagree on which duplicate
	// key wins. Only inspect the path we manage.
	parent := &doc
	for _, name := range []string{t.Format, "homonto"} {
		obj, ok := parent.Value.(*hujson.Object)
		if !ok {
			return nil, false, fmt.Errorf("%s: expected %s to be an object", t.Path, t.Format)
		}
		var found *hujson.Value
		for i, member := range obj.Members {
			if member.Name.Value.(hujson.Literal).String() == name {
				if found != nil {
					return nil, false, fmt.Errorf("%s: duplicate key %q", t.Path, name)
				}
				found = &obj.Members[i].Value
			}
		}
		if found == nil {
			break
		}
		parent = found
	}
	return &doc, exists, nil
}

func (t Target) server(doc *hujson.Value) string {
	v := doc.Find("/" + t.Format + "/homonto")
	if v == nil {
		return ""
	}
	// Strip comments only from the value used for comparison and journaling.
	server := v.Clone()
	server.Standardize()
	return jsonutil.Canonical(string(server.Pack()))
}

// Inspect returns the current server and the presence of its containers.
func (t Target) Inspect(root string) (Edit, error) {
	doc, exists, err := t.read(root)
	if err != nil {
		return Edit{}, err
	}
	t.KeepFile = exists
	t.KeepMap = doc.Find("/"+t.Format) != nil
	return Edit{Target: t, Before: t.server(doc)}, nil
}

// Check verifies the managed after-image before undo. Recovery may also find
// the before-image when a write did not happen.
func (e Edit) Check(root string, recovery bool) error {
	current, err := e.Inspect(root)
	if err != nil {
		return err
	}
	if current.Before != e.After && !(recovery && current.Before == e.Before) {
		return fmt.Errorf("%s: %s changed; refusing to overwrite a user edit", e.Path, e.key())
	}
	return nil
}

// Write re-reads the document so unrelated edits made since plan survive.
func (e Edit) Write(root string, reverse bool) error {
	if reverse {
		e.Before, e.After = e.After, e.Before
	}
	doc, _, err := e.read(root)
	if err != nil {
		return err
	}
	got := e.server(doc)
	if got == e.After {
		return nil
	}
	if got != e.Before {
		return fmt.Errorf("%s: %s changed before apply", e.Path, e.key())
	}
	path := "/" + e.Format
	servers := doc.Find(path)
	op := map[string]any{"op": "remove", "path": path + "/homonto"}
	if e.After != "" {
		op["op"], op["value"] = "add", json.RawMessage(e.After)
		if servers == nil {
			op["path"], op["value"] = path, map[string]any{"homonto": op["value"]}
		}
	} else if !e.KeepMap && len(servers.Value.(*hujson.Object).Members) == 1 {
		op["path"] = path
	}
	patch, err := json.Marshal([]any{op})
	if err != nil {
		return err
	}
	if err := doc.Patch(patch); err != nil {
		return err
	}
	if !e.KeepFile && len(doc.Value.(*hujson.Object).Members) == 0 && doc.IsStandard() {
		return os.Remove(e.Path)
	}
	doc.Format()
	return fsutil.WriteAtomic(e.Path, doc.Pack())
}

func FromCheckpoint(e snapshot.SharedEntry) Edit {
	return Edit{Target: Target{Path: e.Path, Format: e.Format, KeepFile: e.KeepFile, KeepMap: e.KeepMap}, Before: e.Before, After: e.After}
}

func (e Edit) Checkpoint() snapshot.SharedEntry {
	return snapshot.SharedEntry{Path: e.Path, Format: e.Format, KeepFile: e.KeepFile, KeepMap: e.KeepMap, Before: e.Before, After: e.After}
}
