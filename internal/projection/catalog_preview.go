package projection

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/agentfm"
)

// CatalogPreview describes catalog work outside the adapter changesets.
type CatalogPreview struct {
	Pending   bool                    `json:"pending"`
	Subagents []CatalogSubagentChange `json:"subagents"`
}

type CatalogSubagentChange struct {
	Path   string   `json:"path"`
	Action string   `json:"action"`
	Detail []string `json:"-"`
}

// PreviewCatalog compares the files an ordinary apply would materialize with
// the current catalog. It never writes files or resolves secrets.
func (e *Projector) PreviewCatalog() (CatalogPreview, error) {
	preview := CatalogPreview{Pending: e.catalogSurfacePending(), Subagents: []CatalogSubagentChange{}}
	p, err := e.planCatalog()
	if err != nil {
		return preview, err
	}
	if p == nil || p.upToDate {
		return preview, nil
	}
	preview.Pending = true
	root, err := os.OpenRoot(e.ProjectRoot)
	if err != nil {
		return preview, err
	}
	defer root.Close()
	dir, err := filepath.Rel(e.ProjectRoot, e.SubagentCatalogRoot)
	if err != nil {
		return preview, err
	}
	desired := make(map[string][]byte)
	for _, name := range p.subagents {
		files, err := p.cl.RenderSubagentFiles(name, p.renderCtx)
		if err != nil {
			return preview, err
		}
		for file, data := range files {
			desired[file] = data
		}
	}
	for file, data := range desired {
		path := filepath.Join(dir, file)
		change, err := previewCatalogSubagent(root, path, data)
		if err != nil {
			return preview, err
		}
		if change.Action != "" {
			preview.Subagents = append(preview.Subagents, change)
		}
	}
	entries, err := fs.ReadDir(root.FS(), filepath.ToSlash(dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return preview, err
	}
	tools := e.adapterTools()
	for _, entry := range entries {
		file := entry.Name()
		if _, ok := desired[file]; ok || !strings.HasSuffix(file, ".md") || entry.IsDir() {
			continue
		}
		owner, variant := catalogSubagentOwner(file, tools)
		_, renderedTool := p.renderCtx[variant]
		if renderedTool || !slices.Contains(p.subagents, owner) {
			preview.Subagents = append(preview.Subagents, CatalogSubagentChange{
				Path: filepath.ToSlash(filepath.Join(dir, file)), Action: "delete",
			})
		}
	}
	slices.SortFunc(preview.Subagents, func(a, b CatalogSubagentChange) int {
		return strings.Compare(a.Path, b.Path)
	})
	return preview, nil
}

func previewCatalogSubagent(root *os.Root, path string, desired []byte) (CatalogSubagentChange, error) {
	change := CatalogSubagentChange{Path: filepath.ToSlash(path)}
	info, err := root.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		change.Action = "create"
		return change, nil
	case err != nil:
		return change, err
	case !info.Mode().IsRegular():
		return change, fmt.Errorf("catalog: expected a regular subagent file at %q", path)
	}
	current, err := root.ReadFile(path)
	if err != nil || bytes.Equal(current, desired) {
		return change, err
	}
	change.Action = "update"
	change.Detail = catalogModelDiff(current, desired)
	return change, nil
}

func catalogModelDiff(current, desired []byte) []string {
	oldModel, oldEffort, oldVariant := agentfm.ModelFields(current)
	newModel, newEffort, newVariant := agentfm.ModelFields(desired)
	var diff []string
	for _, field := range []struct{ key, before, after string }{
		{"model", oldModel, newModel},
		{"effort", oldEffort, newEffort},
		{"variant", oldVariant, newVariant},
	} {
		if field.before == field.after {
			continue
		}
		if field.before != "" {
			diff = append(diff, fmt.Sprintf("- %s: %q", field.key, field.before))
		}
		if field.after != "" {
			diff = append(diff, fmt.Sprintf("+ %s: %q", field.key, field.after))
		}
	}
	return diff
}
