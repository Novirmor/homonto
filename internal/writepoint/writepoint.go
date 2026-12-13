// Package writepoint marks every durable write a workflow command makes —
// each file, directory, rename and git commit — so the engine lane can stop a
// command at any one of them and check that the next command recovers
// (ADR 0098). The wrappers have os's signatures; outside a test, Before is a
// counter check and nothing else.
package writepoint

import (
	"fmt"
	"os"
	"sync"
)

// ExitCode is the status a process stopped at a write point exits with.
const ExitCode = 86

var (
	mu   sync.Mutex
	stop int
	seen int
)

// Arm stops the process, as a crash would, just before its nth write from
// now: no deferred function runs and no later write happens. Only the engine
// lane calls it; n <= 0 disarms.
func Arm(n int) {
	mu.Lock()
	defer mu.Unlock()
	stop, seen = n, 0
}

// Before marks a write the command is about to make.
func Before(op, path string) {
	mu.Lock()
	defer mu.Unlock()
	if stop <= 0 {
		return
	}
	seen++
	if seen == stop {
		fmt.Fprintf(os.Stderr, "writepoint %d: stopped before %s %s\n", seen, op, path)
		os.Exit(ExitCode)
	}
}

func WriteFile(name string, data []byte, perm os.FileMode) error {
	Before("write", name)
	return os.WriteFile(name, data, perm)
}

func Rename(oldpath, newpath string) error {
	Before("rename", oldpath+" -> "+newpath)
	return os.Rename(oldpath, newpath)
}

func Remove(name string) error {
	Before("remove", name)
	return os.Remove(name)
}

func RemoveAll(path string) error {
	Before("remove-all", path)
	return os.RemoveAll(path)
}

func Mkdir(name string, perm os.FileMode) error {
	Before("mkdir", name)
	return os.Mkdir(name, perm)
}

func MkdirAll(path string, perm os.FileMode) error {
	Before("mkdir", path)
	return os.MkdirAll(path, perm)
}

func Create(name string) (*os.File, error) {
	Before("create", name)
	return os.Create(name)
}

// OpenFile marks only opens that can change the file system.
func OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	if flag&(os.O_WRONLY|os.O_RDWR|os.O_CREATE|os.O_TRUNC|os.O_APPEND) != 0 {
		Before("open", name)
	}
	return os.OpenFile(name, flag, perm)
}

func Symlink(oldname, newname string) error {
	Before("symlink", newname)
	return os.Symlink(oldname, newname)
}

func Link(oldname, newname string) error {
	Before("link", newname)
	return os.Link(oldname, newname)
}

func Chmod(name string, mode os.FileMode) error {
	Before("chmod", name)
	return os.Chmod(name, mode)
}
