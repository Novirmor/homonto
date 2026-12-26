package registry

import (
	"testing"

	"github.com/Novirmor/homonto/internal/adapter"
)

// TestBuiltins_BuildsTheHarnessAdapters verifies the built-in registry builds
// exactly the registered built-ins in order: OpenCode, then the Claude Code
// adapter — and that no removed adapter quietly re-registers.
func TestBuiltins_BuildsTheHarnessAdapters(t *testing.T) {
	adapters := Builtins().Build(Deps{Home: "/home/u", ContentDir: "/repo/content"})
	got := make([]string, len(adapters))
	for i, a := range adapters {
		got[i] = a.Name()
	}
	want := []string{"opencode", "claude", "antigravity", "generic"}
	if len(got) != len(want) {
		t.Fatalf("built %d adapters %v, want %v", len(got), got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("adapter[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestRegister_PanicsOnDuplicateID(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Errorf("Register of a duplicate id should panic")
		}
	}()
	r := New()
	r.Register("opencode", func(Deps) adapter.Adapter { return nil })
	r.Register("opencode", func(Deps) adapter.Adapter { return nil })
}

func TestBuildOne_ScopesAdapterToRepository(t *testing.T) {
	r := Builtins()
	a, err := r.BuildOne("opencode", Deps{Home: "/home/u", ProjectRoot: "/repo/api", Repo: "api"})
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Name(); got != "opencode@api" {
		t.Fatalf("adapter name = %q, want opencode@api", got)
	}
	if _, err := r.BuildOne("unknown", Deps{}); err == nil {
		t.Fatal("unknown harness was accepted")
	}
}

func TestRegistry_IDsPreservesOrder(t *testing.T) {
	r := New()
	r.Register("alpha", func(Deps) adapter.Adapter { return nil })
	r.Register("beta", func(Deps) adapter.Adapter { return nil })
	ids := r.IDs()
	if len(ids) != 2 || ids[0] != "alpha" || ids[1] != "beta" {
		t.Fatalf("IDs = %v, want [alpha beta]", ids)
	}
	ids[0] = "mutated"
	if again := r.IDs(); again[0] != "alpha" {
		t.Fatalf("IDs leaked internal slice: %v", again)
	}
}

func TestBuildActive_SkipsInactiveHarnesses(t *testing.T) {
	adapters := Builtins().BuildActive(Deps{Home: "/home/u"}, func(id string) bool { return id == "opencode" })
	if len(adapters) != 1 || adapters[0].Name() != "opencode" {
		t.Fatalf("built %v, want only the active opencode adapter", adapters)
	}
}
