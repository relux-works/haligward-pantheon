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

func TestLaunchSpecModeExtraArgsAndAttachments(t *testing.T) {
	// 1. Existing 13-field spec without optional fields round-trips without emitting mode/extra_args/attachments.
	legacy := []byte(`{"version":"launch-spec/v1","seat":"cto","environment":"cto","harness":"antigravity","backend":"native"}`)
	spec, err := launchspec.DecodeSpec(legacy)
	if err != nil {
		t.Fatalf("DecodeSpec(legacy): %v", err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, launchspec.SpecFilename)
	if err := launchspec.SaveSpec(path, spec); err != nil {
		t.Fatalf("SaveSpec(legacy): %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, absent := range []string{`"attachments"`, `"mode"`, `"extra_args"`, `"interactive_delivery"`} {
		if strings.Contains(string(raw), absent) {
			t.Fatalf("legacy spec unexpectedly serialized %s:\n%s", absent, raw)
		}
	}
	for _, delivery := range []string{launchspec.InteractiveDeliveryAuto, launchspec.InteractiveDeliveryWaitOnly} {
		dec, err := launchspec.DecodeSpec([]byte(`{"version":"launch-spec/v1","seat":"lead","harness":"antigravity","backend":"native","interactive_delivery":"` + delivery + `"}`))
		if err != nil {
			t.Fatalf("DecodeSpec(interactive_delivery=%s): %v", delivery, err)
		}
		if dec.InteractiveDelivery != delivery {
			t.Fatalf("unexpected interactive_delivery: %q", dec.InteractiveDelivery)
		}
	}

	// 2. Valid mode, extra_args, and abstract attachment slots decode and round-trip.
	withAtt := []byte(`{
		"version": "launch-spec/v1",
		"seat": "lead",
		"environment": "lead",
		"harness": "antigravity",
		"backend": "native",
		"mode": "interactive",
		"extra_args": ["--flag", "value"],
		"attachments": [
			{ "slot": "comms" },
			{ "slot": "board", "required": true },
			{ "slot": "identity", "params": { "profile_id": "id/owner.lead" } }
		]
	}`)
	loaded, err := launchspec.DecodeSpec(withAtt)
	if err != nil {
		t.Fatalf("DecodeSpec(attachments): %v", err)
	}
	if loaded.Mode != launchspec.ModeInteractive || len(loaded.ExtraArgs) != 2 || len(loaded.Attachments) != 3 {
		t.Fatalf("unexpected decoded spec: %+v", loaded)
	}
	if loaded.Attachments[0].Required || !loaded.Attachments[1].Required || loaded.Attachments[2].Params["profile_id"] != "id/owner.lead" {
		t.Fatalf("unexpected attachments: %+v", loaded.Attachments)
	}
	// Saved extra_args MUST be compiled into argv before invocation NativeArgs.
	compiled, err := launchspec.Compile(context.Background(), loaded, nil, launchspec.CompileOptions{
		Home:       "/managed/lead/antigravity",
		Env:        writeStubs(t),
		NativeArgs: []string{"--tail"},
	})
	if err != nil {
		t.Fatalf("Compile(extra_args): %v", err)
	}
	if len(compiled.Argv) < 3 || !slices.Equal(compiled.Argv[len(compiled.Argv)-3:], []string{"--flag", "value", "--tail"}) {
		t.Fatalf("compiled argv missing extra_args + native_args: %v", compiled.Argv)
	}

	// 3. Negative vectors: invalid slot, duplicate slot, >16 attachments, unknown field,
	// invalid param key, >16 params, >512B value, control bytes, headless+backend.
	tooManySlots := make([]string, 0, 17)
	for i := 0; i < 17; i++ {
		tooManySlots = append(tooManySlots, `{"slot":"s`+string(rune('a'+i))+`"}`)
	}
	tooManyParams := make([]string, 0, 17)
	for i := 0; i < 17; i++ {
		tooManyParams = append(tooManyParams, `"p`+string(rune('a'+i))+`":"v"`)
	}
	badCases := []struct {
		name string
		json string
	}{
		{"unknown_attachment_field", `{"version":"launch-spec/v1","seat":"s","harness":"codex","attachments":[{"slot":"comms","extra":1}]}`},
		{"uppercase_slot", `{"version":"launch-spec/v1","seat":"s","harness":"codex","attachments":[{"slot":"Comms"}]}`},
		{"digit_start_slot", `{"version":"launch-spec/v1","seat":"s","harness":"codex","attachments":[{"slot":"1comms"}]}`},
		{"oversized_slot", `{"version":"launch-spec/v1","seat":"s","harness":"codex","attachments":[{"slot":"a12345678901234567890123456789012"}]}`},
		{"duplicate_slot", `{"version":"launch-spec/v1","seat":"s","harness":"codex","attachments":[{"slot":"comms"},{"slot":"comms"}]}`},
		{"too_many_attachments", `{"version":"launch-spec/v1","seat":"s","harness":"codex","attachments":[` + strings.Join(tooManySlots, ",") + `]}`},
		{"invalid_param_key", `{"version":"launch-spec/v1","seat":"s","harness":"codex","attachments":[{"slot":"comms","params":{"BadKey":"v"}}]}`},
		{"too_many_params", `{"version":"launch-spec/v1","seat":"s","harness":"codex","attachments":[{"slot":"comms","params":{` + strings.Join(tooManyParams, ",") + `}}]}`},
		{"oversized_param_val", `{"version":"launch-spec/v1","seat":"s","harness":"codex","attachments":[{"slot":"comms","params":{"k":"` + strings.Repeat("a", 513) + `"}}]}`},
		{"control_param_val", `{"version":"launch-spec/v1","seat":"s","harness":"codex","attachments":[{"slot":"comms","params":{"k":"bad\nval"}}]}`},
		{"del_param_val", `{"version":"launch-spec/v1","seat":"s","harness":"codex","attachments":[{"slot":"comms","params":{"k":"bad` + "\x7f" + `val"}}]}`},
		{"headless_with_backend", `{"version":"launch-spec/v1","seat":"s","harness":"codex","mode":"headless","backend":"native"}`},
		{"invalid_mode", `{"version":"launch-spec/v1","seat":"s","harness":"codex","mode":"daemon"}`},
		{"padded_mode", `{"version":"launch-spec/v1","seat":"s","harness":"codex","mode":" interactive "}`},
		{"extra_args_control", `{"version":"launch-spec/v1","seat":"s","harness":"codex","extra_args":["ok","bad\narg"]}`},
		{"invalid_interactive_delivery", `{"version":"launch-spec/v1","seat":"s","harness":"codex","interactive_delivery":"invalid"}`},
		{"padded_interactive_delivery", `{"version":"launch-spec/v1","seat":"s","harness":"codex","interactive_delivery":" wait_only "}`},
		{"upper_interactive_delivery", `{"version":"launch-spec/v1","seat":"s","harness":"codex","interactive_delivery":"AUTO"}`},
	}
	for _, tc := range badCases {
		if _, err := launchspec.DecodeSpec([]byte(tc.json)); !errors.Is(err, launchspec.ErrInvalidSpec) {
			t.Errorf("case %s: expected ErrInvalidSpec, got %v", tc.name, err)
		}
	}
}

func TestResolveResumeContinueAlias(t *testing.T) {
	rt := &launchspec.RuntimeSnapshot{
		Seat:               "lead",
		LastConversationID: "conv-42",
	}
	for _, raw := range []string{launchspec.ResumeContinue, "CONTINUE", "  Continue  ", launchspec.ResumeLast} {
		cont, rid, label := launchspec.ResolveResume(launchspec.LaunchSpec{Resume: raw}, nil)
		if !cont || rid != "" || label != launchspec.ResumeLast {
			t.Fatalf("ResolveResume(%q, nil) = (%v, %q, %q), want (true, \"\", %q)", raw, cont, rid, label, launchspec.ResumeLast)
		}
		cont, rid, label = launchspec.ResolveResume(launchspec.LaunchSpec{Resume: raw}, rt)
		if cont || rid != "conv-42" || label != "conv-42" {
			t.Fatalf("ResolveResume(%q, rt) = (%v, %q, %q), want (false, \"conv-42\", \"conv-42\")", raw, cont, rid, label)
		}
	}
	// Non-alias IDs containing "continue" as a substring MUST stay literal session IDs.
	cont, rid, label := launchspec.ResolveResume(launchspec.LaunchSpec{Resume: "sess-continue-1"}, nil)
	if cont || rid != "sess-continue-1" || label != "sess-continue-1" {
		t.Fatalf("ResolveResume(sess-continue-1, nil) = (%v, %q, %q), want literal ID", cont, rid, label)
	}
	// New / empty MUST NOT continue.
	for _, raw := range []string{"", "new", "NEW"} {
		cont, rid, label := launchspec.ResolveResume(launchspec.LaunchSpec{Resume: raw}, rt)
		if cont || rid != "" || label != launchspec.ResumeNew {
			t.Fatalf("ResolveResume(%q, rt) = (%v, %q, %q), want (false, \"\", %q)", raw, cont, rid, label, launchspec.ResumeNew)
		}
	}

	// End-to-end Compile: resume="continue" MUST emit --continue / resume --last, NEVER --resume continue.
	env := writeStubs(t)
	agyRes, err := launchspec.Compile(context.Background(), launchspec.LaunchSpec{
		Seat: "lead", Harness: "antigravity", Resume: launchspec.ResumeContinue,
	}, nil, launchspec.CompileOptions{Home: "/managed/lead/antigravity", Env: env})
	if err != nil {
		t.Fatalf("Compile(antigravity continue): %v", err)
	}
	if !slices.Contains(agyRes.Argv, "--continue") || slices.Contains(agyRes.Argv, "--resume") {
		t.Fatalf("antigravity resume=continue compiled wrong argv: %v", agyRes.Argv)
	}
	codexRes, err := launchspec.Compile(context.Background(), launchspec.LaunchSpec{
		Seat: "lead", Harness: "codex", Resume: "CONTINUE",
	}, nil, launchspec.CompileOptions{Home: "/managed/lead/codex_cli", Env: env})
	if err != nil {
		t.Fatalf("Compile(codex CONTINUE): %v", err)
	}
	if len(codexRes.Argv) < 2 || !slices.Equal(codexRes.Argv[len(codexRes.Argv)-2:], []string{"resume", "--last"}) {
		t.Fatalf("codex resume=CONTINUE compiled wrong argv: %v", codexRes.Argv)
	}
}
