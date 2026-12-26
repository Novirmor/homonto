package worktask

import (
	"context"
	"errors"
	"testing"
	"time"
)

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("output is gone") }

func TestCheckFinishesWhenOutputFails(t *testing.T) {
	s := fixture(t)
	task := createNo(t, s, "existing")
	check := s.Config.Integration["pair"]
	// More than a pipe holds, so the check blocks unless it is still read.
	check.Command = []string{"sh", "-c", "head -c 1000000 /dev/zero"}
	s.Config.Integration["pair"] = check
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, err := s.RunCheck(ctx, task, "pair", brokenWriter{})
	if ctx.Err() != nil {
		t.Fatal("check blocked on its unread output")
	}
	if err == nil || r.Status != "failed" || r.ExitCode != 0 {
		t.Fatalf("check = %+v, %v; want the write failure and exit code 0", r, err)
	}
}
