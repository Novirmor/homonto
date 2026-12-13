package catalog

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// SubagentPaths indexes embedded subagents in shared and package-owned roots.
// Every builtin role must have one unambiguous source.
func SubagentPaths() (map[string]string, error) {
	out := map[string]string{}
	for _, pattern := range []string{"core/subagents/*.md", "engines/*/subagents/*.md", "workflows/*/subagents/*.md", "experts/*/subagents/*.md"} {
		files, err := fs.Glob(FS, pattern)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			name := strings.TrimSuffix(path.Base(file), ".md")
			if prior, ok := out[name]; ok {
				return nil, fmt.Errorf("catalog: duplicate builtin subagent %q: %s and %s", name, prior, file)
			}
			out[name] = file
		}
	}
	return out, nil
}

// ReadSubagent reads a shipped agent by its installation name.
func ReadSubagent(name string) ([]byte, error) {
	paths, err := SubagentPaths()
	if err != nil {
		return nil, err
	}
	file, ok := paths[name]
	if !ok {
		return nil, fmt.Errorf("catalog: unknown builtin subagent %q", name)
	}
	return fs.ReadFile(FS, file)
}
