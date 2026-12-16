// Package harness runs homonto with a real OpenCode or Claude Code install
// in an isolated home. The compat and evals lanes share it (ADR 0098).
package harness

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	binDir    string
	buildErr  error
)

// Binaries builds homonto, onto and to from this module once per run.
func Binaries(t testing.TB) string {
	t.Helper()
	buildOnce.Do(func() {
		binDir, buildErr = os.MkdirTemp("", "homonto-harness-bin")
		if buildErr != nil {
			return
		}
		_, file, _, _ := runtime.Caller(0)
		root := filepath.Join(filepath.Dir(file), "..", "..")
		for name, pkg := range map[string]string{"homonto": ".", "onto": "./cmd/onto", "to": "./cmd/to"} {
			cmd := exec.Command("go", "build", "-o", filepath.Join(binDir, name), pkg)
			cmd.Dir = root
			if out, err := cmd.CombinedOutput(); err != nil {
				buildErr = fmt.Errorf("go build %s: %v\n%s", pkg, err, out)
				return
			}
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return binDir
}

// Home is one project and the isolated home a harness runs in.
type Home struct {
	T          testing.TB
	Repo, Home string
	Env        []string
}

// New makes a git repository and an isolated home, with name (opencode or
// claude, or "" for none) on PATH behind the binaries under test. extra joins
// the environment.
func New(t testing.TB, name string, extra ...string) *Home {
	t.Helper()
	if _, err := exec.LookPath(name); name != "" && err != nil {
		t.Fatalf("%s is not installed; run the lane in its image", name)
	}
	h := &Home{T: t, Repo: t.TempDir(), Home: t.TempDir()}
	h.Env = append([]string{
		"HOME=" + h.Home,
		"PATH=" + Binaries(t) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"XDG_CONFIG_HOME=" + filepath.Join(h.Home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(h.Home, ".local", "share"),
		"XDG_CACHE_HOME=" + filepath.Join(h.Home, ".cache"),
		"XDG_STATE_HOME=" + filepath.Join(h.Home, ".local", "state"),
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"DISABLE_AUTOUPDATER=1",
		"GIT_AUTHOR_NAME=lane", "GIT_AUTHOR_EMAIL=lane@example.test",
		"GIT_COMMITTER_NAME=lane", "GIT_COMMITTER_EMAIL=lane@example.test",
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
	}, extra...)
	h.Git("init", "-q", "-b", "main")
	return h
}

// Write writes a file in the repository.
func (h *Home) Write(rel, content string) {
	h.T.Helper()
	path := filepath.Join(h.Repo, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		h.T.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		h.T.Fatal(err)
	}
}

// Read reads a file in the repository ("" when it is missing).
func (h *Home) Read(rel string) string {
	data, _ := os.ReadFile(filepath.Join(h.Repo, rel))
	return string(data)
}

// Git runs git in the repository and returns its trimmed output.
func (h *Home) Git(args ...string) string { return strings.TrimSpace(h.Must("git", args...)) }

// Commit records everything in the repository.
func (h *Home) Commit(message string) {
	h.Git("add", "-A")
	h.Git("commit", "-q", "--allow-empty", "-m", message)
}

// Run starts name in the repository with the isolated environment; the
// binaries under test win over any installed homonto.
func (h *Home) Run(name string, args ...string) (string, error) {
	h.T.Helper()
	path := name
	if built := filepath.Join(Binaries(h.T), name); fileExists(built) {
		path = built
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = h.Repo
	cmd.Env = h.Env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Must is Run, failing the test on an error.
func (h *Home) Must(name string, args ...string) string {
	h.T.Helper()
	out, err := h.Run(name, args...)
	if err != nil {
		h.T.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return out
}

// Apply writes config as homonto.toml and applies it.
func (h *Home) Apply(config string) {
	h.T.Helper()
	h.Write("homonto.toml", config)
	h.Must("homonto", "apply", "--yes")
}

// Trust marks the repository as trusted, as the user does on first start;
// until then Claude Code keeps the project's MCP server pending.
func (h *Home) Trust() {
	h.T.Helper()
	data, _ := json.Marshal(map[string]any{"projects": map[string]any{
		h.Repo: map[string]any{"hasTrustDialogAccepted": true, "hasCompletedProjectOnboarding": true},
	}})
	if err := os.WriteFile(filepath.Join(h.Home, ".claude.json"), data, 0o600); err != nil {
		h.T.Fatal(err)
	}
}

// Separate ports alone do not isolate OpenCode. A second service opening a
// shared session database can resume work that is still running in the first.
// Check the effective environment before even changing the service port.
func (h *Home) checkServiceHome() error {
	for key, dir := range map[string]string{
		"HOME":           h.Home,
		"XDG_DATA_HOME":  filepath.Join(h.Home, ".local", "share"),
		"XDG_STATE_HOME": filepath.Join(h.Home, ".local", "state"),
	} {
		var value string
		for _, entry := range h.Env {
			if v, ok := strings.CutPrefix(entry, key+"="); ok {
				value = v // os/exec keeps the last value for a duplicate key.
			}
		}
		if value != dir {
			return fmt.Errorf("refusing to start OpenCode: %s must belong to the isolated harness home", key)
		}
	}
	return nil
}

// Service starts the home's own OpenCode background service on a free port,
// as a user's OpenCode runs: homonto's tools authorize through it. Since 2.5,
// `opencode run` uses the service only when it is running.
func (h *Home) Service() {
	h.T.Helper()
	if err := h.checkServiceHome(); err != nil {
		h.T.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		h.T.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	h.Must("opencode", "service", "set", "port", strconv.Itoa(port))
	h.T.Cleanup(func() { _, _ = h.Run("opencode", "service", "stop") })
	h.Must("opencode", "service", "start")
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
