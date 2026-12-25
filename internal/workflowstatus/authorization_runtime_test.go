package workflowstatus

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestWorkflowAuthorizationV2(t *testing.T) {
	runWorkflowNode(t, "authorization-runtime.mjs", "authorization.ts")
}

func TestWorkflowRelayIsolatesPermissionRepliesAcrossRestart(t *testing.T) {
	runWorkflowNode(t, "relay-runtime.mjs", "runtime.ts")
}

func runWorkflowNode(t *testing.T, script, module string) {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Node unavailable; V2 permission authorization contract not run")
	}
	source, err := filepath.Abs(filepath.Join("../../catalog/integrations/opencode/plugins/homonto-workflow", module))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join("testdata", script), source)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", script, err, out)
	}
}
