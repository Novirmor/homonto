package projection

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Novirmor/homonto/internal/config"
)

// toolingProbe describes how to detect one provider. Detection is LookPath and
// directory existence ONLY — nothing is executed. Running a provider to see if
// it works would put an unbounded external process on the doctor path, which is
// exactly what the v0.7.0 exec-timeout hardening exists to avoid.
type toolingProbe struct {
	// binaries are candidate executable names; any one on PATH counts.
	binaries []string
	// markers are project-root-relative directories; any one present counts.
	// An index or bundle is what grounding actually reads, so it counts as
	// present even when the generator itself is not installed.
	markers []string
}

var toolingProbes = map[string]toolingProbe{
	"rtk":      {binaries: []string{"rtk"}},
	"graphify": {binaries: []string{"graphify"}, markers: []string{"graphify-out", ".codegraph"}},
	"okf":      {binaries: []string{"okf_lookup.py", "okf"}, markers: []string{".okf", "okf-out"}},
}

// toolingFindings reports one advisory line per DECLARED provider. An
// undeclared slot ("none") produces nothing: there is no such thing as a
// missing provider the user never asked for.
//
// lookPath is injected so tests do not depend on what happens to be installed
// on the machine running them.
func toolingFindings(t config.Tooling, projectRoot string, repoDirs map[string]string, lookPath func(string) (string, error)) []string {
	var out []string
	for _, slot := range []struct{ key, provider string }{
		{"shell_proxy", t.ShellProxy},
		{"code_intel", t.CodeIntel},
	} {
		if slot.provider == "" || slot.provider == config.ToolingNone {
			continue
		}
		probe, known := toolingProbes[slot.provider]
		if !known {
			// Config validation rejects unknown providers, so this is a
			// belt-and-braces line rather than a reachable user error.
			out = append(out, fmt.Sprintf("warn: tooling.%s declares unknown provider %q", slot.key, slot.provider))
			continue
		}
		if detail, ok := detectToolingProvider(probe, projectRoot, repoDirs, lookPath); ok {
			out = append(out, fmt.Sprintf("ok: tooling.%s provider %s detected (%s)", slot.key, slot.provider, detail))
			continue
		}
		out = append(out, fmt.Sprintf(
			"warn: tooling.%s declares %q but it was not detected (checked %s) — the workflow will warn and fall back; install it or set the key to \"none\"",
			slot.key, slot.provider, describeToolingProbe(probe, repoDirs)))
	}
	return out
}

func detectToolingProvider(p toolingProbe, projectRoot string, repoDirs map[string]string, lookPath func(string) (string, error)) (string, bool) {
	for _, b := range p.binaries {
		if binPath, err := lookPath(b); err == nil {
			return fmt.Sprintf("binary %s", binPath), true
		}
	}
	for _, m := range p.markers {
		if fi, err := os.Stat(filepath.Join(projectRoot, m)); err == nil && fi.IsDir() {
			return fmt.Sprintf("index directory %s", m), true
		}
	}
	for _, alias := range sortedRepoNames(repoDirs) {
		dir := repoDirs[alias]
		for _, m := range p.markers {
			if fi, err := os.Stat(filepath.Join(dir, m)); err == nil && fi.IsDir() {
				return fmt.Sprintf("index directory %s/%s", alias, m), true
			}
		}
	}
	return "", false
}

func describeToolingProbe(p toolingProbe, repoDirs map[string]string) string {
	var parts []string
	if len(p.binaries) > 0 {
		parts = append(parts, "PATH: "+strings.Join(p.binaries, ", "))
	}
	if len(p.markers) > 0 {
		dirs := strings.Join(p.markers, ", ")
		for _, alias := range sortedRepoNames(repoDirs) {
			for _, m := range p.markers {
				dirs += ", " + alias + "/" + m
			}
		}
		parts = append(parts, "dirs: "+dirs)
	}
	return strings.Join(parts, "; ")
}

// doctorTooling is the Projector-bound wrapper Doctor calls.
func (e *Projector) doctorTooling() []string {
	return toolingFindings(e.Cfg.ResolvedTooling(), e.ProjectRoot, e.Cfg.RepoDirs(), exec.LookPath)
}
