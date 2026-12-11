package catalog

import (
	"io/fs"
	"path"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

// Read the actual indexed resources in the flat namespace used after
// installation. Relative links and prompt tests should not depend on source
// directory ownership, nor silently omit resources that moved into a package.
var installedPromptFS = sync.OnceValues(func() (fstest.MapFS, error) {
	c, err := New()
	if err != nil {
		return nil, err
	}
	out := fstest.MapFS{}
	copyResource := func(src fs.FS, source, dest string) error {
		return fs.WalkDir(src, source, func(file string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := fs.ReadFile(src, file)
			if err != nil {
				return err
			}
			out[path.Join(dest, strings.TrimPrefix(file, source))] = &fstest.MapFile{Data: data}
			return nil
		})
	}
	for _, group := range []struct {
		dir, suffix string
		paths       map[string]string
		sources     map[string]fs.FS
	}{
		{"skills", "", c.skills, c.skillFS},
		{"commands", ".md", c.commands, c.commandFS},
		{"subagents", ".md", c.subagents, c.subagentFS},
		{"plugins", "", c.plugins, c.pluginFS},
	} {
		for name, source := range group.paths {
			if err := copyResource(group.sources[name], source, path.Join(group.dir, name+group.suffix)); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
})

func promptFS(t *testing.T) fs.FS {
	t.Helper()
	f, err := installedPromptFS()
	if err != nil {
		t.Fatal(err)
	}
	return f
}
