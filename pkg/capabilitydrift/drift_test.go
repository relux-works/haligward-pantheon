package capabilitydrift_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relux-works/haligward-pantheon/pkg/capabilitydrift"
)

func writeFakeCLI(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatalf("write fake %s: %v", name, err)
	}
}

func TestEvaluateReleaseSlidingWindowAndMajorCutover(t *testing.T) {
	w, ok := capabilitydrift.WindowFor("codex")
	if !ok {
		t.Fatal("missing codex window")
	}
	if findings := capabilitydrift.EvaluateRelease(w, "0.172.0"); len(findings) != 0 {
		t.Fatalf("0.172.0 findings = %+v, want none", findings)
	}
	if findings := capabilitydrift.EvaluateRelease(w, "0.170.0"); len(findings) != 0 {
		t.Fatalf("0.170.0 findings = %+v, want none", findings)
	}
	// Inside feature floor (0.163.0) but below sliding window (0.170.0) -> warn.
	warnFindings := capabilitydrift.EvaluateRelease(w, "0.167.0")
	if len(warnFindings) != 1 || warnFindings[0].Code != "out_of_sliding_window" || warnFindings[0].Severity != capabilitydrift.SeverityWarn {
		t.Fatalf("0.167.0 findings = %+v, want out_of_sliding_window warn", warnFindings)
	}
	// Below feature floor -> error.
	floorFindings := capabilitydrift.EvaluateRelease(w, "0.159.0")
	if len(floorFindings) != 1 || floorFindings[0].Code != "below_feature_floor" || floorFindings[0].Severity != capabilitydrift.SeverityError {
		t.Fatalf("0.159.0 findings = %+v, want below_feature_floor error", floorFindings)
	}
	// Major version bump (1.0.0) -> clean cutover error.
	majorFindings := capabilitydrift.EvaluateRelease(w, "1.0.0")
	if len(majorFindings) != 1 || majorFindings[0].Code != "major_version_cutover" || majorFindings[0].Severity != capabilitydrift.SeverityError {
		t.Fatalf("1.0.0 findings = %+v, want major_version_cutover error", majorFindings)
	}
}

func TestProbeHarnessDetectsHealthyAndDriftedCLIs(t *testing.T) {
	dir := t.TempDir()
	writeFakeCLI(t, dir, "agy", `#!/bin/sh
if [ "$1" = "--version" ]; then echo "1.5.21"; exit 0; fi
cat <<'EOF'
  --model
  --effort
  --dangerously-skip-permissions
  --continue
  --resume
EOF
`)
	writeFakeCLI(t, dir, "codex", `#!/bin/sh
if [ "$1" = "--version" ]; then echo "codex-cli 0.172.0"; exit 0; fi
if [ "$1" = "resume" ] && [ "$2" = "--help" ]; then echo "  --last"; exit 0; fi
if [ "$1" = "debug" ] && [ "$2" = "models" ]; then echo '{"models":[{"slug":"gpt-6.2-sol","supported_reasoning_levels":[{"effort":"high"}]}]}'; exit 0; fi
cat <<'EOF'
Commands:
  resume   Resume session
Options:
  -m, --model
  -c, --config
      --dangerously-bypass-approvals-and-sandbox
EOF
`)
	// Drifted claude binary that dropped --effort on a newer minor 2.2.0.
	writeFakeCLI(t, dir, "claude", `#!/bin/sh
if [ "$1" = "--version" ]; then echo "2.2.0 (Claude Code)"; exit 0; fi
cat <<'EOF'
  --model
  --disallowedTools
  --dangerously-skip-permissions
  --continue
  --resume
EOF
`)

	env := []string{"HOME=" + t.TempDir(), "PATH=" + dir + ":/bin:/usr/bin"}
	rep := capabilitydrift.ProbeAll(context.Background(), env)
	if rep.Healthy || rep.ErrorCount != 1 {
		t.Fatalf("expected exactly 1 drift error (claude missing --effort), got %+v", rep)
	}
	bySys := map[string]capabilitydrift.HarnessReport{}
	for _, hr := range rep.Harnesses {
		bySys[string(hr.System)] = hr
	}
	if bySys["antigravity"].Status != capabilitydrift.SeverityOK {
		t.Fatalf("antigravity status = %+v, want ok", bySys["antigravity"])
	}
	if bySys["codex"].Status != capabilitydrift.SeverityOK {
		t.Fatalf("codex status = %+v, want ok", bySys["codex"])
	}
	cl := bySys["claude-code"]
	if cl.Status != capabilitydrift.SeverityError || len(cl.MissingFlags) != 1 || cl.MissingFlags[0] != "--effort" {
		t.Fatalf("claude drift = %+v, want missing --effort", cl)
	}
	rendered := capabilitydrift.RenderReport(rep)
	if !strings.Contains(rendered, "2.2.0") || !strings.Contains(rendered, "--effort") {
		t.Fatalf("rendered report missing release/flag:\n%s", rendered)
	}
}

func TestProbeCodexSchemaDriftWarnsExplicitly(t *testing.T) {
	dir := t.TempDir()
	writeFakeCLI(t, dir, "codex", `#!/bin/sh
if [ "$1" = "--version" ]; then echo "codex-cli 0.172.0"; exit 0; fi
if [ "$1" = "resume" ] && [ "$2" = "--help" ]; then echo "  --last"; exit 0; fi
if [ "$1" = "debug" ] && [ "$2" = "models" ]; then echo '{"models":[]}'; exit 0; fi
cat <<'EOF'
Commands:
  resume   Resume session
Options:
  -m, --model
  -c, --config
      --dangerously-bypass-approvals-and-sandbox
EOF
`)
	env := []string{"HOME=" + t.TempDir(), "PATH=" + dir + ":/bin:/usr/bin"}
	hr := capabilitydrift.ProbeHarness(context.Background(), "codex", env)
	if hr.Status != capabilitydrift.SeverityWarn {
		t.Fatalf("status = %s, want warn (%+v)", hr.Status, hr)
	}
	if len(hr.Findings) != 1 || hr.Findings[0].Code != "capability_drift_schema" {
		t.Fatalf("findings = %+v, want capability_drift_schema", hr.Findings)
	}
}
