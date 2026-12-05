package launchspec_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/relux-works/haligward-pantheon/pkg/agentic"
	"github.com/relux-works/haligward-pantheon/pkg/launchspec"
)

func writeStubs(t *testing.T) []string {
	t.Helper()
	dir := t.TempDir()
	stubs := map[string]string{
		"agy":    "#!/bin/sh\necho '1.5.21'\n",
		"claude": "#!/bin/sh\necho '2.1.333 (Claude Code)'\n",
		"codex":  "#!/bin/sh\necho 'codex-cli 0.174.0'\n",
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"HOME=" + t.TempDir(), "PATH=" + dir}
}

func TestLaunchSpecSaveLoadCompileAndBanner(t *testing.T) {
	env := writeStubs(t)
	dir := t.TempDir()
	specPath := filepath.Join(dir, launchspec.SpecFilename)
	rtPath := filepath.Join(dir, launchspec.RuntimeFilename)

	spec := launchspec.LaunchSpec{
		Seat:        "cto",
		Environment: "cto",
		Harness:     "agy",
		Model:       "gemini-4-neon-xhigh",
		Effort:      "xhigh",
		Permissions: "yolo",
		Cwd:         "/work/repo",
		Resume:      launchspec.ResumeLast,
		Tags:        []string{"leads", "leads"},
	}
	if err := launchspec.SaveSpec(specPath, spec); err != nil {
		t.Fatalf("SaveSpec: %v", err)
	}
	info, err := os.Stat(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("launch.json mode = %o, want 0600", info.Mode().Perm())
	}

	loaded, err := launchspec.LoadSpec(specPath)
	if err != nil {
		t.Fatalf("LoadSpec: %v", err)
	}
	if loaded.Version != launchspec.CurrentVersion || loaded.Harness != "antigravity" || loaded.EffectiveBackend() != launchspec.BackendNative {
		t.Fatalf("unexpected normalized spec: %+v", loaded)
	}
	if !slices.Equal(loaded.Tags, []string{"leads"}) || !loaded.HasTag("LEADS") {
		t.Fatalf("unexpected tags: %v", loaded.Tags)
	}

	exitZero := 0
	rt := launchspec.RuntimeSnapshot{
		Seat:               "cto",
		LastConversationID: "conv-999",
		ProfileRev:         "sha256:abc",
		StartedAt:          "2026-12-01T13:00:00Z",
		ExitStatus:         &exitZero,
	}
	if err := launchspec.SaveRuntime(rtPath, rt); err != nil {
		t.Fatalf("SaveRuntime: %v", err)
	}
	loadedRT, err := launchspec.LoadRuntime(rtPath)
	if err != nil {
		t.Fatalf("LoadRuntime: %v", err)
	}

	// Resume "last" with RuntimeSnapshot.LastConversationID compiles to --resume conv-999.
	res, err := launchspec.Compile(context.Background(), loaded, &loadedRT, launchspec.CompileOptions{
		Home: "/managed/cto/antigravity",
		Env:  env,
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	wantArgv := []string{"--gemini_dir", "/managed/cto/antigravity", "--model", "gemini-4-neon-xhigh", "--effort", "xhigh", "--dangerously-skip-permissions", "--resume", "conv-999"}
	if !slices.Equal(res.Argv, wantArgv) {
		t.Fatalf("argv = %v, want %v", res.Argv, wantArgv)
	}

	// Without RuntimeSnapshot, Resume "last" falls back to --continue.
	resCont, err := launchspec.Compile(context.Background(), loaded, nil, launchspec.CompileOptions{
		Home: "/managed/cto/antigravity",
		Env:  env,
	})
	if err != nil {
		t.Fatalf("Compile(no runtime): %v", err)
	}
	if resCont.Argv[len(resCont.Argv)-1] != "--continue" {
		t.Fatalf("expected trailing --continue, got %v", resCont.Argv)
	}

	banner := launchspec.FormatBanner(loaded, &loadedRT, "saved")
	wantBanner := "seat=cto harness=antigravity model=gemini-4-neon-xhigh effort=xhigh perms=yolo backend=native cwd=/work/repo resume=conv-999 [saved]"
	if banner != wantBanner {
		t.Fatalf("banner = %q, want %q", banner, wantBanner)
	}
}

func TestLaunchSpecApplyOverridesAndRefusals(t *testing.T) {
	base := launchspec.LaunchSpec{
		Seat:        "worker-1",
		Environment: "default",
		Harness:     "codex",
		Model:       "gpt-6.1-sol",
		Effort:      "medium",
		Permissions: "native",
	}
	newModel := "gpt-6.2-sol"
	newEffort := "high"
	newBackend := "tmux"
	updated, changed := launchspec.ApplyOverrides(base, launchspec.Overrides{
		Model:   &newModel,
		Effort:  &newEffort,
		Backend: &newBackend,
	})
	if !changed || updated.Model != "gpt-6.2-sol" || updated.Effort != "high" || updated.EffectiveBackend() != launchspec.BackendTmux {
		t.Fatalf("ApplyOverrides mismatch: changed=%v updated=%+v", changed, updated)
	}
	if _, changedAgain := launchspec.ApplyOverrides(updated, launchspec.Overrides{Model: &newModel}); changedAgain {
		t.Fatalf("expected identical override to report changed=false")
	}

	// Unknown / raw shell command fields MUST be refused.
	rawShellJSON := []byte(`{"version":"launch-spec/v1","seat":"bad","harness":"codex","command":"rm -rf /"}`)
	if _, err := launchspec.DecodeSpec(rawShellJSON); !errors.Is(err, launchspec.ErrInvalidSpec) {
		t.Fatalf("expected ErrInvalidSpec for raw command field, got %v", err)
	}

	// Path traversal in seat name MUST be refused.
	badSeatJSON := []byte(`{"version":"launch-spec/v1","seat":"../escape","harness":"codex"}`)
	if _, err := launchspec.DecodeSpec(badSeatJSON); !errors.Is(err, launchspec.ErrInvalidSeat) {
		t.Fatalf("expected ErrInvalidSeat for traversal seat, got %v", err)
	}

	// Unknown backend MUST be refused.
	badBackend := []byte(`{"version":"launch-spec/v1","seat":"ok","harness":"codex","backend":"screen"}`)
	if _, err := launchspec.DecodeSpec(badBackend); !errors.Is(err, launchspec.ErrInvalidSpec) || !strings.Contains(err.Error(), "backend") {
		t.Fatalf("expected invalid backend refusal, got %v", err)
	}
}

// A saved Codex spec compiles against the probed 0.174.0 stub to the exact
// model, effort, the one yolo bypass and `resume --last`; the same spec on a
// stub reporting 1.0.0 (past the major cutover) refuses with the unverified
// release error and no argv. Planning only; the stub never runs a session.
func TestLaunchSpecCompilesCodexResumeLastOn0174(t *testing.T) {
	spec := launchspec.LaunchSpec{
		Seat:        "worker-1",
		Environment: "default",
		Harness:     "codex",
		Model:       "gpt-6.2-sol",
		Effort:      "high",
		Permissions: "yolo",
		Resume:      launchspec.ResumeLast,
	}
	opts := launchspec.CompileOptions{Home: "/managed/worker-1/codex_cli", Env: writeStubs(t)}
	res, err := launchspec.Compile(context.Background(), spec, nil, opts)
	if err != nil {
		t.Fatalf("Compile(codex 0.174.0): %v", err)
	}
	want := []string{"-m", "gpt-6.2-sol", "-c", `model_reasoning_effort="high"`, "--dangerously-bypass-approvals-and-sandbox", "resume", "--last"}
	if !slices.Equal(res.Argv, want) {
		t.Fatalf("argv = %v, want %v", res.Argv, want)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte("#!/bin/sh\necho 'codex-cli 1.0.0'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	opts.Env = []string{"HOME=" + t.TempDir(), "PATH=" + dir}
	refused, err := launchspec.Compile(context.Background(), spec, nil, opts)
	if !errors.Is(err, agentic.ErrPermissionModeUnverifiedRelease) {
		t.Fatalf("Compile(codex 1.0.0) err = %v, want ErrPermissionModeUnverifiedRelease", err)
	}
	if len(refused.Argv) != 0 {
		t.Fatalf("refused compile returned argv %v", refused.Argv)
	}
}
