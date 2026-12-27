package generic

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter/fileproj"
	"github.com/Novirmor/homonto/internal/adapter/mcpdoc"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/link"
)

// Warnings describes the support level without guessing whether a host
// actually loaded its project settings or has a compatible extension.
func (p ProjectionContext) Warnings() []string {
	label := Tool
	if cli := p.Cfg.GenericLayout().CLI; cli != "" {
		label += " (" + cli + ")"
	}
	note := label + ": best-effort projection; host loading and policy enforcement are unverified"
	if p.Cfg != nil && p.Cfg.GenericLayout().HooksFormat == config.GenericHooksGrouped && BindingFor(p.Cfg).PolicyHook {
		note += "; connect the generated hooks through a role-aware extension"
	}
	return []string{note}
}

// ResourceDiagnostics checks the same paths and sources as the projector.
func (p ProjectionContext) ResourceDiagnostics() []string {
	if p.Cfg == nil {
		return nil
	}
	a := New(p.Home, p.ContentDir).WithProjectRoot(p.ProjectRoot).WithConfigPath(p.ConfigPath).
		WithCatalogRoot(p.CatalogRoot).WithCommandCatalogRoot(p.CommandCatalogRoot).
		WithSubagentCatalogRoot(p.SubagentCatalogRoot).WithRemoteSubagentRoot(p.RemoteSubagentDir)
	out := a.RuntimeFindings(p.Cfg, exec.LookPath)
	check := func() {
		if err := a.Expand(p.Cfg); err != nil {
			out = append(out, "warn: generic: "+err.Error())
			return
		}
		for _, group := range [][]fileproj.Link{a.SkillFileLinks(), a.CommandFileLinks(), a.SubagentFileLinks()} {
			for _, l := range group {
				target, err := os.Readlink(l.Dst)
				content := l.Dst
				if strings.HasPrefix(l.Key, "skill.") {
					content = filepath.Join(content, "SKILL.md")
				}
				info, statErr := os.Stat(content)
				if err != nil || !link.SameTarget(l.Dst, l.Src, target) || statErr != nil || !info.Mode().IsRegular() {
					out = append(out, fmt.Sprintf("warn: generic: %s missing or incorrectly linked at %s (run `homonto apply`)", l.Key, l.Dst))
				} else {
					out = append(out, fmt.Sprintf("ok: generic: %s linked at %s", l.Key, l.Dst))
				}
			}
		}
		for _, agent := range a.Subagents {
			if a.SkipsSubagent(agent) {
				out = append(out, "warn: generic: missing rendered agent "+agent.Name)
			} else if agent.Mode == "copy" {
				path := filepath.Join(a.SubagentsDir(agent.Resource.Scope), agent.Name+".md")
				if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
					out = append(out, "warn: generic: missing agent copy "+path)
				}
			}
		}
	}
	check()
	for repo, root := range p.Cfg.RepoDirs() {
		a.WithRepo(repo).WithProjectRoot(root)
		check()
	}
	slices.Sort(out)
	return out
}

// RuntimeFindings checks local prerequisites only; it never starts a host.
func (a *Adapter) RuntimeFindings(c *config.Config, lookPath func(string) (string, error)) []string {
	layout := a.applyLayout(c)
	var out []string
	if cli := layout.CLI; cli != "" {
		if _, err := lookPath(cli); err != nil {
			out = append(out, fmt.Sprintf("warn: generic: `%s` is not on PATH", cli))
		} else {
			out = append(out, fmt.Sprintf("ok: generic: `%s` is on PATH", cli))
		}
	}
	if err := a.Expand(c); err != nil {
		return append(out, "warn: generic: "+err.Error())
	}
	b := a.binding(c)
	if !b.PolicyHook && !b.Runtime {
		return out
	}
	if _, err := lookPath("homonto"); err != nil {
		out = append(out, "warn: generic: `homonto` is not on PATH; cannot start the runtime or hooks")
	}
	for key, want := range b.desiredFiles() {
		path := filePath(a.ProjectRoot, layout, key)
		info, err := os.Lstat(path)
		if err == nil && info.Mode().IsRegular() && a.checkProjectDir(filepath.Dir(path)) == nil {
			if got, err := os.ReadFile(path); err == nil && string(got) == want {
				out = append(out, "ok: generic: "+key+" matches "+path)
				continue
			}
		}
		out = append(out, "warn: generic: "+key+" missing or changed at "+path)
	}
	if b.Runtime {
		path := filePath(a.ProjectRoot, layout, mcpKey)
		entry, err := (mcpdoc.Target{Path: path, Format: layout.MCPFormat}).Inspect(a.ProjectRoot)
		switch {
		case err != nil:
			out = append(out, "warn: generic: runtime MCP server: "+err.Error())
		case entry.Before != b.server(layout.MCPFormat):
			out = append(out, fmt.Sprintf("warn: generic: %s.homonto missing or changed in %s", layout.MCPFormat, path))
		default:
			out = append(out, fmt.Sprintf("ok: generic: %s.homonto configured in %s", layout.MCPFormat, path))
		}
	}
	return out
}
