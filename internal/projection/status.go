package projection

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/catalog"
	"github.com/Novirmor/homonto/internal/remote"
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
	sets, err := e.Plan()
	if err != nil {
		return nil, 0, err
	}

	// drifted tracks tool -> key -> true for every key reported as drift, so the
	// pending count can exclude them (a drifted key's Plan change is a reset, not
	// pending config work).
	drifted := map[string]map[string]bool{}
	mark := func(tool, key string) {
		if drifted[tool] == nil {
			drifted[tool] = map[string]bool{}
		}
		drifted[tool][key] = true
	}

	for _, a := range e.Adapters {
		observed, oerr := a.ObserveHashes(e.State)
		if oerr != nil {
			e.Warnings = append(e.Warnings, fmt.Sprintf("%s drift skipped: %v", a.Name(), oerr))
			continue
		}
		for _, key := range e.State.Keys(a.Name()) {
			h, ok := observed[key]
			if !ok {
				drift = append(drift, fmt.Sprintf("%s %s missing (deleted out of band)", a.Name(), key))
				mark(a.Name(), key)
				continue
			}
			entry, _ := e.State.Get(a.Name(), key)
			if h != entry.Applied {
				drift = append(drift, fmt.Sprintf("%s %s drifted (will reset on apply)", a.Name(), key))
				mark(a.Name(), key)
			}
		}
	}
	// Per-repo attribution (ADR 0024 stage 2): each declared repository's
	// partition is observed and labeled with its adapter's name, so drift and
	// pending report WHICH repository a finding belongs to. State keys inside a
	// partition live under the plain tool id; the partition file is the scope.
	for _, t := range e.RepoTargets {
		observed, oerr := t.Adapter.ObserveHashes(t.State)
		if oerr != nil {
			e.Warnings = append(e.Warnings, fmt.Sprintf("%s drift skipped: %v", t.Adapter.Name(), oerr))
			continue
		}
		tool, _, _ := strings.Cut(t.Adapter.Name(), "@")
		for _, key := range t.State.Keys(tool) {
			h, ok := observed[key]
			if !ok {
				drift = append(drift, fmt.Sprintf("%s %s missing (deleted out of band)", t.Adapter.Name(), key))
				mark(t.Adapter.Name(), key)
				continue
			}
			entry, _ := t.State.Get(tool, key)
			if h != entry.Applied {
				drift = append(drift, fmt.Sprintf("%s %s drifted (will reset on apply)", t.Adapter.Name(), key))
				mark(t.Adapter.Name(), key)
			}
		}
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
