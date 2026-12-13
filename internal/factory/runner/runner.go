package runner

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Novirmor/homonto/internal/factory/store"
)

// Request configures one agent runner invocation.
type Request struct {
	WorkDir string
	Prompt  string
	Model   string
	Env     []string
	DryRun  bool
}

// EmitFunc receives normalized events as the runner streams output.
type EmitFunc func(store.Event)

// Result summarizes a completed runner invocation.
type Result struct {
	Text      string
	SessionID string
	Tokens    int64
	CostUSD   float64
}

// Runner executes a prompt in an agent CLI backend.
type Runner interface {
	Name() string
	Available() bool
	Run(ctx context.Context, req Request, emit EmitFunc) (Result, error)
}

// Registry holds the available runner backends.
type Registry struct {
	order   []string
	runners map[string]Runner
}

// DefaultRegistry returns a registry with claude, opencode, antigravity, and mock.
func DefaultRegistry() *Registry {
	r := &Registry{runners: map[string]Runner{}}
	r.Register(Claude{})
	r.Register(OpenCode{})
	r.Register(Antigravity{})
	r.Register(Mock{})
	return r
}

// Register adds a runner by name.
func (r *Registry) Register(rn Runner) {
	name := rn.Name()
	if _, ok := r.runners[name]; !ok {
		r.order = append(r.order, name)
	}
	r.runners[name] = rn
}

// Resolve returns the named runner or an error if unknown.
func (r *Registry) Resolve(name string) (Runner, error) {
	if name == "" {
		name = r.Default()
	}
	rn, ok := r.runners[name]
	if !ok {
		return nil, fmt.Errorf("factory runner: unknown runner %q", name)
	}
	return rn, nil
}

// Available returns the names of runners currently available on PATH (always includes mock).
func (r *Registry) Available() []string {
	var out []string
	for _, name := range r.order {
		if r.runners[name].Available() {
			out = append(out, name)
		}
	}
	return out
}

// Default picks the first available real CLI runner, falling back to mock.
func (r *Registry) Default() string {
	for _, name := range r.order {
		if name != "mock" && r.runners[name].Available() {
			return name
		}
	}
	return "mock"
}

// execStream runs cmd in workDir with its own process group so cancelling ctx
// terminates the entire process tree. Each stdout line is passed to onLine.
func execStream(ctx context.Context, bin string, args []string, workDir string, extraEnv []string, onLine func(string)) (string, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = workDir
	if len(extraEnv) > 0 {
		cmd.Env = append(cmd.Environ(), extraEnv...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			if cmd.Process != nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
				select {
				case <-done:
				case <-time.After(2 * time.Second):
					_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
				}
			}
		case <-done:
		}
	}()

	var errBuf strings.Builder
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		scanLines(stdout, onLine)
	}()
	go func() {
		defer wg.Done()
		scanLines(stderr, func(line string) {
			if errBuf.Len() < 64*1024 {
				errBuf.WriteString(line)
				errBuf.WriteByte('\n')
			}
		})
	}()

	wg.Wait()
	waitErr := cmd.Wait()
	close(done)
	if ctx.Err() != nil {
		return errBuf.String(), ctx.Err()
	}
	if waitErr != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			return "", waitErr
		}
		return msg, fmt.Errorf("%w: %s", waitErr, msg)
	}
	return errBuf.String(), nil
}

func scanLines(r io.Reader, fn func(string)) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		if fn != nil {
			fn(sc.Text())
		}
	}
}

func binaryExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

var errCancelled = errors.New("cancelled")
