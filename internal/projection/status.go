package projection

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/catalog"
	"github.com/Novirmor/homonto/internal/remote"
	"github.com/Novirmor/homonto/internal/state"
)

// Status reports two independent facts about the managed surface:
//
//   - drift: state-recorded keys whose CURRENT on-disk value diverges from the
//     value last written by apply (Entry.Applied), or that are missing from disk
//     entirely. Drift comes ONLY from each adapter's ObserveHashes vs Applied —
//     never from the desired-vs-disk Plan comparison — so a pure homonto.toml
//     edit is never mistaken for disk drift.
//   - pending: visible config changes (create/update/delete) that Plan derived
//     from the current desired config and are still awaiting apply, EXCLUDING
//     any key already accounted for as drift.
//
// Plan also populates e.Warnings; a per-adapter ObserveHashes failure is
// appended there and that tool's keys are skipped rather than failing the run.
func (e *Projector) Status() (drift []string, pending int, err error) {
	sets, err := e.plan(true)
	if err != nil {
		return nil, 0, err
	}

	// A drifted key's Plan change is a reset, not pending config work.
	findings, failed := e.observeDrift()
	drifted := map[string]map[string]bool{}
	for _, f := range findings {
		if f.missing {
			drift = append(drift, fmt.Sprintf("%s %s missing (deleted out of band)", f.adapter, f.key))
		} else {
			drift = append(drift, fmt.Sprintf("%s %s drifted (will reset on apply)", f.adapter, f.key))
		}
		if drifted[f.adapter] == nil {
			drifted[f.adapter] = map[string]bool{}
		}
		drifted[f.adapter][f.key] = true
	}
	for _, err := range failed {
		e.Warnings = append(e.Warnings, err.Error())
	}

	for _, cs := range sets {
		for _, c := range cs.Changes {
			switch c.Action {
			case "create", "update", "delete":
				if drifted[cs.Tool][c.Key] {
					continue
				}
				pending++
			}
		}
	}

	sort.Strings(drift)
	return drift, pending, nil
}

// driftFinding is one recorded key whose disk value is not the one last applied.
type driftFinding struct {
	adapter, key string
	missing      bool
}

// observeDrift compares every partition's recorded keys with the disk. A repo
// partition is labeled with its adapter's name (ADR 0024 stage 2), so a finding
// says which repository it belongs to; inside the partition its keys live under
// the plain tool id. An adapter that cannot be observed is reported in failed,
// and its keys are skipped.
func (e *Projector) observeDrift() (findings []driftFinding, failed []error) {
	observe := func(a adapter.Adapter, st *state.State, tool string) {
		observed, err := a.ObserveHashes(st)
		if err != nil {
			failed = append(failed, fmt.Errorf("%s drift skipped: %w", a.Name(), err))
			return
		}
		for _, key := range st.Keys(tool) {
			hash, ok := observed[key]
			entry, _ := st.Get(tool, key)
			if !ok || hash != entry.Applied {
				findings = append(findings, driftFinding{adapter: a.Name(), key: key, missing: !ok})
			}
		}
	}
	for _, a := range e.Adapters {
		observe(a, e.State, a.Name())
	}
	for _, t := range e.RepoTargets {
		tool, _, _ := strings.Cut(t.Adapter.Name(), "@")
		observe(t.Adapter, t.State, tool)
	}
	return findings, failed
}

// Doctor runs environment health checks.
func (e *Projector) Doctor() []string {
	var out []string
	if cl, cerr := catalog.New(); cerr == nil {
		if f, pending := catalogUpgradeFinding(e.State.CatalogVersionRecorded(), cl.Version()); pending {
			out = append(out, f)
		}
	}
	if _, err := exec.LookPath("pass"); err != nil {
		out = append(out, "warn: `pass` not found on PATH (pass: references will fail)")
	} else {
		out = append(out, "ok: pass found")
	}
	out = append(out, e.harnessContext().ConfigDiagnostics()...)

	// Declared [repos] are load-validated; doctor re-reports the current
	// filesystem facts (a repo deleted or de-git'd after load is a finding,
	// not a silent pass) — ADR 0024 stage 1.
	for _, name := range sortedRepoNames(e.Cfg.RepoDirs()) {
		dir := e.Cfg.RepoDirs()[name]
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			out = append(out, fmt.Sprintf("warn: declared repo %s: %s is missing (was present at load)", name, dir))
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			out = append(out, fmt.Sprintf("warn: declared repo %s: %s is no longer a git worktree", name, dir))
			continue
		}
		out = append(out, fmt.Sprintf("ok: declared repo %s at %s", name, dir))
	}
	out = append(out, e.harnessContext().ResourceDiagnostics()...)
	out = append(out, e.doctorTooling()...)
	for _, warning := range e.IntegrationWarnings() {
		out = append(out, "warn: "+warning)
	}
	out = append(out, e.doctorRemoteDigests()...)
	return out
}

// IntegrationWarnings reports advisory native harness diagnostics.
func (e *Projector) IntegrationWarnings() []string {
	return e.harnessContext().Warnings()
}

// doctorRemoteDigests verifies that each locked remote subagent's materialized
// content still matches its pinned digest, catching on-disk tampering that the
// name-based link check cannot see (F30). It re-hashes the cache-backed content
// and compares the active materialized file's bytes against it.
func (e *Projector) doctorRemoteDigests() []string {
	lock, err := remote.LoadLock(e.remoteLockPath())
	if err != nil {
		return []string{fmt.Sprintf("warn: remote lock unreadable: %v", err)}
	}
	cache := &remote.Cache{Root: e.RemoteCacheRoot}
	var names []string
	for _, entry := range lock.Entries {
		if entry.Kind == "subagent" {
			names = append(names, entry.Name)
		}
	}
	sort.Strings(names)
	var out []string
	for _, name := range names {
		entry, _ := lock.Get("subagent", name)
		pin, perr := remote.ParseDigest(entry.Digest)
		if perr != nil {
			out = append(out, fmt.Sprintf("warn: remote subagent %q: unparseable locked digest: %v", name, perr))
			continue
		}
		if verr := cache.VerifyContent(pin); verr != nil {
			out = append(out, fmt.Sprintf("warn: remote subagent %q: %v", name, verr))
			continue
		}
		active := filepath.Join(e.remoteSubagentDir(), name+".md")
		ab, aerr := os.ReadFile(active)
		if aerr != nil {
			out = append(out, fmt.Sprintf("warn: remote subagent %q: materialized content missing (%v)", name, aerr))
			continue
		}
		cb, cerr := os.ReadFile(filepath.Join(cache.Dir(pin), name+".md"))
		if cerr != nil {
			out = append(out, fmt.Sprintf("warn: remote subagent %q: cached content missing (%v)", name, cerr))
			continue
		}
		if !bytes.Equal(ab, cb) {
			out = append(out, fmt.Sprintf("warn: remote subagent %q: materialized content does not match locked digest %s", name, pin))
			continue
		}
		out = append(out, fmt.Sprintf("ok: remote subagent %q digest verified", name))
	}
	return out
}
