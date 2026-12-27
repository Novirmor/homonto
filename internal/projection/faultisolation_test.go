package projection

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/config"
	"github.com/Novirmor/homonto/internal/state"

	"github.com/Novirmor/homonto/internal/secret"
)

// An unparseable file skips that adapter with a warning and no changes.
func TestUnparseableToolFileSkipsAdapterWithWarning(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "homonto.toml"), []byte(`
[settings.opencode]
share = "manual"
`), 0o644)
	// broken JSONC that Standardize cannot parse
	ocDir := filepath.Join(home, ".config", "opencode")
	os.MkdirAll(ocDir, 0o755)
	os.WriteFile(filepath.Join(ocDir, "opencode.jsonc"), []byte(`{ "plugin": [ this is not json `), 0o644)

	e, err := Build(context.Background(), filepath.Join(repo, "homonto.toml"), home, filepath.Join(repo, "content"))
	if err != nil {
		t.Fatal(err)
	}
	e.Resolver = &secret.Resolver{Getenv: func(string) string { return "" }, Pass: func(string) (string, error) { return "", nil }}

	sets, err := e.Plan()
	if err != nil {
		t.Fatalf("plan should not hard-fail on a broken tool file: %v", err)
	}
	if len(e.Warnings) == 0 || !strings.Contains(strings.Join(e.Warnings, "\n"), "opencode") {
		t.Fatalf("expected a skip warning naming the opencode adapter, got %v", e.Warnings)
	}
	if len(sets) != 0 {
		t.Fatalf("a skipped adapter must contribute no changes, got %+v", sets)
	}
	// The corrupt file is never touched by a skipped adapter.
	if b, rerr := os.ReadFile(filepath.Join(ocDir, "opencode.jsonc")); rerr != nil || !strings.Contains(string(b), "this is not json") {
		t.Fatalf("skipped adapter's tool file must be left untouched, got %q (%v)", string(b), rerr)
	}
}

type brokenPlan struct {
	failingAdapter
	failure error
}

func (a brokenPlan) Plan(*config.Config, *state.State) (adapter.ChangeSet, error) {
	return adapter.ChangeSet{}, a.failure
}

func TestStatusStillReportsDriftAfterPlanError(t *testing.T) {
	for _, failure := range []error{adapter.ErrInvalidPlan, adapter.ErrOwnership, errors.New("unclassified")} {
		home, _, e := snapSetup(t)
		if err := e.Apply(t.Context(), mustPlan(t, e)); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(home, ".config/opencode/opencode.jsonc")); err != nil {
			t.Fatal(err)
		}
		e.Adapters = append([]adapter.Adapter{brokenPlan{failure: failure}}, e.Adapters...)
		if _, err := e.Plan(); !errors.Is(err, failure) {
			t.Fatalf("plan: %v", err)
		}
		drift, _, err := e.Status()
		if err != nil || len(e.Warnings) == 0 || !strings.Contains(strings.Join(drift, " "), "opencode") {
			t.Fatalf("status: %v %v %v", drift, e.Warnings, err)
		}
	}
}
