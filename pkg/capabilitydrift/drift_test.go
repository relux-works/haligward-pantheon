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

// The Codex window is [0.172.0 .. 0.174.0] (HW-VER-001, current 0.174.0) above
// the 0.163.0 feature floor and below the 1.0.0 cutover: both window edges and
// a patch inside it are clean, the minor just below warns, a release below the
// floor and a major bump are errors. Each verdict is one finding with its code.
func TestEvaluateReleaseSlidingWindowAndMajorCutover(t *testing.T) {
	w, ok := capabilitydrift.WindowFor("codex")
	if !ok {
		t.Fatal("missing codex window")
	}
	if w.CurrentRelease != "0.174.0" || w.MinWindowRelease != "0.172.0" || w.FeatureFloorRelease != "0.163.0" || w.MaxReleaseExclusive != "1.0.0" {
		t.Fatalf("codex window = %+v, want current 0.174.0, window floor 0.172.0, feature floor 0.163.0, cutover 1.0.0", w)
	}
	for _, release := range []string{"0.174.0", "0.172.0", "0.173.2"} {
		if findings := capabilitydrift.EvaluateRelease(w, release); len(findings) != 0 {
			t.Fatalf("%s findings = %+v, want none", release, findings)
		}
	}
	// Inside the feature floor (0.163.0) but below the window (0.172.0) -> warn.
	for _, release := range []string{"0.171.0", "0.170.0", "0.167.0"} {
		warnFindings := capabilitydrift.EvaluateRelease(w, release)
		if len(warnFindings) != 1 || warnFindings[0].Code != "out_of_sliding_window" || warnFindings[0].Severity != capabilitydrift.SeverityWarn {
			t.Fatalf("%s findings = %+v, want out_of_sliding_window warn", release, warnFindings)
		}
	}
	// Below feature floor -> error.
	for _, release := range []string{"0.162.0", "0.159.0"} {
		floorFindings := capabilitydrift.EvaluateRelease(w, release)
		if len(floorFindings) != 1 || floorFindings[0].Code != "below_feature_floor" || floorFindings[0].Severity != capabilitydrift.SeverityError {
			t.Fatalf("%s findings = %+v, want below_feature_floor error", release, floorFindings)
		}
	}
	// Same-major release newer than current_release (0.174.0) -> explicit warn.
	for _, release := range []string{"0.174.1", "0.175.0"} {
		newerFindings := capabilitydrift.EvaluateRelease(w, release)
		if len(newerFindings) != 1 || newerFindings[0].Code != "unverified_newer_minor" || newerFindings[0].Severity != capabilitydrift.SeverityWarn {
			t.Fatalf("%s findings = %+v, want unverified_newer_minor warn", release, newerFindings)
		}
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
if [ "$1" = "--version" ]; then echo "codex-cli 0.174.0"; exit 0; fi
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
	if rep.Healthy || rep.ErrorCount != 1 || rep.WarnCount != 1 {
		t.Fatalf("expected exactly 1 drift error (claude missing --effort) and 1 warn (claude 2.2.0 > 2.1.333), got %+v", rep)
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
if [ "$1" = "--version" ]; then echo "codex-cli 0.174.0"; exit 0; fi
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

// A probed Codex binary just below the 0.172.0 window edge, with every flag
// and a valid model schema, reports exactly one out_of_sliding_window warn;
// the same script at 0.174.0 is the clean control. Fake binaries only.
func TestProbeCodexWindowEdgeThroughHarnessProbe(t *testing.T) {
	for _, tc := range []struct {
		release string
		status  capabilitydrift.Severity
		codes   []string
	}{
		{"0.174.0", capabilitydrift.SeverityOK, nil},
		{"0.171.0", capabilitydrift.SeverityWarn, []string{"out_of_sliding_window"}},
		{"0.175.0", capabilitydrift.SeverityWarn, []string{"unverified_newer_minor"}},
	} {
		t.Run(tc.release, func(t *testing.T) {
			dir := t.TempDir()
			writeFakeCLI(t, dir, "codex", `#!/bin/sh
if [ "$1" = "--version" ]; then echo "codex-cli `+tc.release+`"; exit 0; fi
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
			env := []string{"HOME=" + t.TempDir(), "PATH=" + dir + ":/bin:/usr/bin"}
			hr := capabilitydrift.ProbeHarness(context.Background(), "codex", env)
			if !hr.Installed || hr.DetectedRelease != tc.release || hr.Status != tc.status {
				t.Fatalf("report = %+v, want installed release %s with status %s", hr, tc.release, tc.status)
			}
			var codes []string
			for _, f := range hr.Findings {
				codes = append(codes, f.Code)
			}
			if strings.Join(codes, ",") != strings.Join(tc.codes, ",") {
				t.Fatalf("finding codes = %v, want %v", codes, tc.codes)
			}
		})
	}
}
