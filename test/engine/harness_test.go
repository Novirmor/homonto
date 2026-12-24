// Package engine is the engine lane: onto and to drive changes through real
// git repositories, and a crash at any write, or any order of commands, must
// leave records the next command can carry on from (ADR 0098).
package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/cli"
	ontocli "github.com/Novirmor/homonto/internal/engines/onto/cli"
	tocli "github.com/Novirmor/homonto/internal/engines/to/cli"
	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/writepoint"
	"github.com/spf13/cobra"
)

// The test binary doubles as onto and to: a child started with childEnv runs
// one command, stopped at the write point childStop names.
const (
	childEnv  = "HOMONTO_ENGINE_LANE_CHILD"
	childArgs = "HOMONTO_ENGINE_LANE_ARGS"
	childStop = "HOMONTO_ENGINE_LANE_STOP"
)

func TestMain(m *testing.M) {
	if engine := os.Getenv(childEnv); engine != "" {
		os.Exit(child(engine))
	}
	os.Exit(m.Run())
}

func child(engine string) int {
	if engine == "homonto" {
		var args []string
		if err := json.Unmarshal([]byte(os.Getenv(childArgs)), &args); err != nil {
			fmt.Fprintln(os.Stderr, "engine lane child:", err)
			return 2
		}
		stop, _ := strconv.Atoi(os.Getenv(childStop))
		_ = fsutil.UseRealWorkingDirectory()
		writepoint.Arm(stop)
		return cli.Execute(args)
	}
	var args []string
	if err := json.Unmarshal([]byte(os.Getenv(childArgs)), &args); err != nil {
		fmt.Fprintln(os.Stderr, "engine lane child:", err)
		return 2
	}
	stop, _ := strconv.Atoi(os.Getenv(childStop))
	_ = fsutil.UseRealWorkingDirectory()
	writepoint.Arm(stop)
	cmd := rootCmd(engine)
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		// As cmd/onto and cmd/to do: doctor --quiet reports by exit code only.
		if !errors.Is(err, ontocli.ErrQuietFindings) && !errors.Is(err, tocli.ErrQuietFindings) {
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		return 1
	}
	return 0
}

func rootCmd(engine string) *cobra.Command {
	if engine == "onto" {
		return ontocli.NewRootCmd()
	}
	return tocli.NewRootCmd()
}

// workspace is a git repository with an engine declared and installed, and
// a home of its own so nothing a command writes there reaches the user's.
type workspace struct {
	t    *testing.T
	root string
	home string
}

func newWorkspace(t *testing.T, engines ...string) *workspace {
	t.Helper()
	w := &workspace{t: t, root: t.TempDir(), home: t.TempDir()}
	var config strings.Builder
	for _, e := range engines {
		fmt.Fprintf(&config, "[engines.%s]\nsource = \"builtin:%s\"\nscope = \"project\"\n\n", e, e)
		w.write(filepath.Join(".homonto", "catalog", "skills", e, "SKILL.md"), "installed\n")
	}
	w.write("homonto.toml", config.String())
	w.initRepo("main")
	w.git("add", "-A")
	w.git("commit", "-q", "-m", "baseline")
	return w
}

func (w *workspace) write(rel, content string) {
	w.t.Helper()
	path := filepath.Join(w.root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

// initRepo makes the workspace a repository on branch. A repository the lane
// creates never runs automatic maintenance: git takes and releases
// objects/maintenance.lock after a commit or a fetch in a repository with a
// remote, and interrupt_test.go saves a workspace with cp -a right after such
// a command.
func (w *workspace) initRepo(branch string) {
	w.git("init", "-q", "-b", branch)
	w.git("config", "gc.auto", "0")
	w.git("config", "maintenance.auto", "false")
}

func (w *workspace) git(args ...string) string {
	w.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=lane", "-c", "user.email=lane@example.test", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = w.root
	cmd.Env = append(isolated(w.home), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		w.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// run starts engine with args in a child process, stopped before write point
// stop (0 runs to the end). It returns the exit code and combined output.
func (w *workspace) run(engine string, stop int, args ...string) (int, string) {
	w.t.Helper()
	encoded, _ := json.Marshal(args)
	cmd := exec.Command(os.Args[0])
	cmd.Dir = w.root
	cmd.Env = append(isolated(w.home), childEnv+"="+engine, childArgs+"="+string(encoded), childStop+"="+strconv.Itoa(stop),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=lane", "GIT_AUTHOR_EMAIL=lane@example.test", "GIT_COMMITTER_NAME=lane", "GIT_COMMITTER_EMAIL=lane@example.test")
	out, err := cmd.CombinedOutput()
	code := 0
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	} else if err != nil {
		w.t.Fatal(err)
	}
	return code, string(out)
}

// isolated is the environment with HOME and the XDG directories in home.
func isolated(home string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "HOME=") && !strings.HasPrefix(kv, "XDG_") {
			env = append(env, kv)
		}
	}
	return append(env, "HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"), "XDG_DATA_HOME="+filepath.Join(home, ".local", "share"),
		"XDG_CACHE_HOME="+filepath.Join(home, ".cache"), "XDG_STATE_HOME="+filepath.Join(home, ".local", "state"))
}

// step is one command of a script, or something the user does in between.
type step struct {
	engine string
	args   []string
	argsOf func(*workspace) []string // args that depend on the workspace, e.g. a commit
	user   func(*workspace)
	// covered marks a command whose writes another interrupted step already
	// exercises through the same code; it runs but is not interrupted.
	covered bool
}

// same marks s as covered by another interrupted step.
func same(s step) step {
	s.covered = true
	return s
}

func cmd(engine string, args ...string) step { return step{engine: engine, args: args} }
func user(f func(*workspace)) step           { return step{user: f} }

func (s step) String() string {
	if s.user != nil {
		return "(user action)"
	}
	return s.engine + " " + strings.Join(s.args, " ")
}

// argv is the step's arguments in w.
func (s step) argv(w *workspace) []string {
	if s.argsOf != nil {
		return append(append([]string(nil), s.args...), s.argsOf(w)...)
	}
	return s.args
}

// commit records the workspace as the user would between commands.
func commit(message string) step {
	return user(func(w *workspace) {
		w.git("add", "-A")
		w.git("commit", "-q", "--allow-empty", "-m", message)
	})
}

// file writes a file as the user (or an agent) would.
func file(rel, content string) step {
	return user(func(w *workspace) { w.write(rel, content) })
}

// do runs a step to completion and fails the test if a command fails.
func (w *workspace) do(s step) {
	w.t.Helper()
	if s.user != nil {
		s.user(w)
		return
	}
	if code, out := w.run(s.engine, 0, s.argv(w)...); code != 0 {
		w.t.Fatalf("%s: exit %d\n%s", s, code, out)
	}
}

var (
	idLine   = regexp.MustCompile(`(?m)^(\s*id:) .+$`)
	hashRE   = regexp.MustCompile(`\b[0-9a-f]{40}\b|\b[0-9a-f]{64}\b`)
	opRE     = regexp.MustCompile(`\b[0-9a-f]{8}\b`)
	timeRE   = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})`)
	dateRE   = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
	tempName = regexp.MustCompile(`^\.homonto-write-[0-9a-f]{64}-\d+\.tmp$`)
)

// records renders the workflow records under the workspace: every file and
// its content, ids and dates normalized (a run may cross midnight). Lock claims and temp files from an
// interrupted atomic write are left out; they are not records.
func (w *workspace) records() string {
	w.t.Helper()
	var paths []string
	root := filepath.Join(w.root, "docs")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() || strings.HasSuffix(d.Name(), ".lock") || tempName.MatchString(d.Name()) {
			return nil
		}
		paths = append(paths, path)
		return nil
	})
	if err != nil {
		w.t.Fatal(err)
	}
	// Operation ids are random, so files named after them are compared as a
	// sorted set of normalized sections.
	var sections []string
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			w.t.Fatal(err)
		}
		data = idLine.ReplaceAll(data, []byte("$1 <id>"))
		data = bytes.ReplaceAll(data, []byte(w.root), []byte("$ROOT"))
		data = hashRE.ReplaceAll(data, []byte("<sha>"))
		data = timeRE.ReplaceAll(data, []byte("<time>"))
		data = dateRE.ReplaceAll(data, []byte("<date>"))
		data = opRE.ReplaceAll(data, []byte("<op>"))
		rel, _ := filepath.Rel(w.root, path)
		rel = opRE.ReplaceAllString(filepath.ToSlash(rel), "<op>")
		rel = dateRE.ReplaceAllString(rel, "<date>")
		sections = append(sections, fmt.Sprintf("-- %s --\n%s", rel, data))
	}
	sort.Strings(sections)
	return strings.Join(sections, "")
}

// strays lists files an interrupted atomic write left behind in the records.
func (w *workspace) strays() []string {
	var found []string
	_ = filepath.WalkDir(filepath.Join(w.root, "docs"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && tempName.MatchString(d.Name()) {
			rel, _ := filepath.Rel(w.root, path)
			found = append(found, rel)
		}
		return nil
	})
	return found
}

func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl {
			return fmt.Sprintf("line %d:\n  want: %s\n  got:  %s", i+1, wl, gl)
		}
	}
	return ""
}
