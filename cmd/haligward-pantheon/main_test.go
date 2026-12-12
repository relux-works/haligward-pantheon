package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCapabilitiesPositiveAndNegative(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"capabilities"}, strings.NewReader(""), &out, &errBuf)
	if code != 0 {
		t.Fatalf("capabilities exit=%d out=%s", code, out.String())
	}
	var resp struct {
		Protocol         string            `json:"protocol"`
		Provider         string            `json:"provider"`
		DefaultID        string            `json:"default_id"`
		Harnesses        []json.RawMessage `json:"harnesses"`
		ManagedHomeSpecs []json.RawMessage `json:"managed_home_specs"`
		SessionDrivers   []json.RawMessage `json:"session_drivers"`
	}
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal capabilities: %v", err)
	}
	if resp.Protocol != protocolVersion || resp.Provider != providerName {
		t.Fatalf("unexpected header: %+v", resp)
	}
	if resp.DefaultID != "codex_cli" || len(resp.Harnesses) < 8 || len(resp.ManagedHomeSpecs) < 2 || len(resp.SessionDrivers) < 2 {
		t.Fatalf("unexpected catalog counts: default=%q harnesses=%d managed=%d drivers=%d",
			resp.DefaultID, len(resp.Harnesses), len(resp.ManagedHomeSpecs), len(resp.SessionDrivers))
	}

	// Single harness filter (alias normalization)
	out.Reset()
	code = run([]string{"capabilities", "--harness", "claude"}, strings.NewReader(""), &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), `"claude_code"`) {
		t.Fatalf("capabilities --harness claude failed: code=%d out=%s", code, out.String())
	}

	// Negative: unknown harness
	out.Reset()
	code = run([]string{"capabilities", "--harness", "no_such_harness"}, strings.NewReader(""), &out, &errBuf)
	if code == 0 || !strings.Contains(out.String(), `"unknown_harness"`) {
		t.Fatalf("expected unknown_harness refusal, got code=%d out=%s", code, out.String())
	}
}

func TestHomePlanPositiveAndNegative(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"home-plan"}, strings.NewReader(`{"harness":"agy","op":"managed_spec"}`), &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), `"antigravity"`) || !strings.Contains(out.String(), `"HomeFlag"`) {
		t.Fatalf("home-plan managed_spec failed: code=%d out=%s", code, out.String())
	}

	out.Reset()
	code = run([]string{"home-plan"}, strings.NewReader(`{"harness":"claude","op":"release_probe"}`), &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), `"executable":"claude"`) {
		t.Fatalf("home-plan release_probe failed: code=%d out=%s", code, out.String())
	}

	// Negative: unknown field rejected by DisallowUnknownFields
	out.Reset()
	code = run([]string{"home-plan"}, strings.NewReader(`{"harness":"claude","op":"release_probe","extra":1}`), &out, &errBuf)
	if code != 2 || !strings.Contains(out.String(), `"invalid_request"`) {
		t.Fatalf("expected invalid_request for unknown field, got code=%d out=%s", code, out.String())
	}
}

func TestDriftUnknownHarnessStrict(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"drift", "--harness", "unknown_xyz", "--strict"}, strings.NewReader(""), &out, &errBuf)
	if code == 0 || !strings.Contains(out.String(), `"unknown_harness"`) {
		t.Fatalf("expected non-zero drift for unknown harness, got code=%d out=%s", code, out.String())
	}
}

func TestLaunchCompilePositiveAndNegative(t *testing.T) {
	binDir := t.TempDir()
	fakeClaude := filepath.Join(binDir, "claude")
	if err := os.WriteFile(fakeClaude, []byte("#!/bin/sh\necho 2.1.333\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	req := fmt.Sprintf(`{
		"spec": {
			"version": "launch-spec/v1",
			"seat": "lead-1",
			"harness": "claude",
			"model": "claude-opus-4-6",
			"effort": "high",
			"permissions": "native",
			"cwd": "/tmp/work"
		},
		"home": "/tmp/managed-home",
		"env": ["PATH=%s:/usr/bin:/bin"],
		"tool_release": "2.1.333",
		"banner_mode": "up"
	}`, binDir)
	code := run([]string{"launch-compile"}, strings.NewReader(req), &out, &errBuf)
	if code != 0 {
		t.Fatalf("launch-compile failed: code=%d out=%s", code, out.String())
	}
	if !strings.Contains(out.String(), `"protocol":"runtime-provider/v1"`) ||
		!strings.Contains(out.String(), `"claude-opus-4-6"`) ||
		!strings.Contains(out.String(), `"seat=lead-1 harness=claude_code`) {
		t.Fatalf("unexpected launch-compile output: %s", out.String())
	}

	// Negative: unknown field inside launch-compile request fails closed
	out.Reset()
	code = run([]string{"launch-compile"}, strings.NewReader(`{"spec":{"version":"launch-spec/v1","seat":"s","harness":"claude","raw_cmd":"rm -rf /"}}`), &out, &errBuf)
	if code != 2 || !strings.Contains(out.String(), `"invalid_request"`) {
		t.Fatalf("expected invalid_request on raw_cmd, got code=%d out=%s", code, out.String())
	}

	// Positive: spec.resume="continue" compiles to --continue (never --resume continue).
	out.Reset()
	reqContAlias := fmt.Sprintf(`{
		"spec": {"version":"launch-spec/v1","seat":"lead-1","harness":"claude","resume":"continue","cwd":"/tmp/work"},
		"home": "/tmp/managed-home",
		"env": ["PATH=%s:/usr/bin:/bin"],
		"tool_release": "2.1.333"
	}`, binDir)
	code = run([]string{"launch-compile"}, strings.NewReader(reqContAlias), &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), `"--continue"`) || strings.Contains(out.String(), `"--resume"`) {
		t.Fatalf("spec.resume=continue failed: code=%d out=%s", code, out.String())
	}

	// Positive: top-level continue=true overrides spec.resume="new".
	out.Reset()
	reqContOverride := fmt.Sprintf(`{
		"spec": {"version":"launch-spec/v1","seat":"lead-1","harness":"claude","resume":"new","cwd":"/tmp/work"},
		"continue": true,
		"home": "/tmp/managed-home",
		"env": ["PATH=%s:/usr/bin:/bin"],
		"tool_release": "2.1.333"
	}`, binDir)
	code = run([]string{"launch-compile"}, strings.NewReader(reqContOverride), &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), `"--continue"`) || !strings.Contains(out.String(), `resume=last`) {
		t.Fatalf("top-level continue override failed: code=%d out=%s", code, out.String())
	}

	// Negative: combining top-level continue=true and resume_id with spec fails closed.
	out.Reset()
	reqConflict := fmt.Sprintf(`{
		"spec": {"version":"launch-spec/v1","seat":"lead-1","harness":"claude","cwd":"/tmp/work"},
		"continue": true,
		"resume_id": "conv-1",
		"home": "/tmp/managed-home",
		"env": ["PATH=%s:/usr/bin:/bin"],
		"tool_release": "2.1.333"
	}`, binDir)
	code = run([]string{"launch-compile"}, strings.NewReader(reqConflict), &out, &errBuf)
	if code != 2 || !strings.Contains(out.String(), `"invalid_request"`) {
		t.Fatalf("expected invalid_request on continue+resume_id conflict, got code=%d out=%s", code, out.String())
	}
}

func TestLaunchCompileDoesNotLeakParentEnvSecrets(t *testing.T) {
	binDir := t.TempDir()
	fakeClaude := filepath.Join(binDir, "claude")
	if err := os.WriteFile(fakeClaude, []byte("#!/bin/sh\necho 2.1.333\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	fakeCodex := filepath.Join(binDir, "codex")
	if err := os.WriteFile(fakeCodex, []byte("#!/bin/sh\necho codex-cli 0.174.0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "/tmp/codex-path:"+binDir+":/usr/bin:/bin")
	t.Setenv("SECRET_TOKEN", "leak")

	cases := []struct {
		name             string
		harness          string
		model            string
		release          string
		envField         string
		wantNoHostLookup bool
	}{
		{name: "claude_omitted_env", harness: "claude", model: "claude-opus-4-6", release: "2.1.333", envField: "", wantNoHostLookup: false},
		{name: "claude_explicit_empty_env", harness: "claude", model: "claude-opus-4-6", release: "2.1.333", envField: `"env": [],`, wantNoHostLookup: true},
		{name: "codex_explicit_empty_env_rewritten_path", harness: "codex", model: "gpt-6.2-astra", release: "0.174.0", envField: `"env": [],`, wantNoHostLookup: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			req := fmt.Sprintf(`{
				"spec": {
					"version": "launch-spec/v1",
					"seat": "lead-1",
					"harness": %q,
					"model": %q,
					"effort": "high",
					"permissions": "native",
					"cwd": "/tmp/work"
				},
				"home": %q,
				%s
				"tool_release": %q
			}`, tc.harness, tc.model, t.TempDir(), tc.envField, tc.release)
			code := run([]string{"launch-compile"}, strings.NewReader(req), &out, &errBuf)
			if code != 0 {
				t.Fatalf("launch-compile failed: code=%d", code)
			}
			var resp struct {
				Env        []string          `json:"env"`
				EnvOverlay map[string]string `json:"env_overlay"`
			}
			if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			for _, entry := range resp.Env {
				k, v, _ := strings.Cut(entry, "=")
				if k == "SECRET_TOKEN" || strings.Contains(v, "leak") {
					t.Fatalf("parent host secret key %q leaked in res.Env", k)
				}
				if tc.wantNoHostLookup && (k == "PATH" || k == "HOME" || k == "USER") {
					t.Fatalf("explicit empty env leaked host lookup key %q in res.Env", k)
				}
			}
			for k, v := range resp.EnvOverlay {
				if k == "SECRET_TOKEN" || strings.Contains(v, "leak") {
					t.Fatalf("parent host secret key %q leaked in res.EnvOverlay", k)
				}
				if tc.wantNoHostLookup && (k == "PATH" || k == "HOME" || k == "USER") {
					t.Fatalf("explicit empty env leaked host lookup key %q in res.EnvOverlay", k)
				}
			}
		})
	}
}

func TestLaunchCompileGPT63AstraEffortsAndRefusals(t *testing.T) {
	binDir := t.TempDir()
	fakeCodex := filepath.Join(binDir, "codex")
	if err := os.WriteFile(fakeCodex, []byte("#!/bin/sh\necho codex-cli 0.177.3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", binDir+":/usr/bin:/bin")

	for _, tc := range []struct {
		name       string
		effort     string
		wantEffort string
	}{
		{name: "xhigh", effort: "xhigh", wantEffort: "xhigh"},
		{name: "max", effort: "max", wantEffort: "max"},
		{name: "omitted_preserves_native_default", effort: "", wantEffort: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			req := fmt.Sprintf(`{
				"spec": {
					"version": "launch-spec/v1",
					"seat": "lead-1",
					"harness": "codex",
					"model": "gpt-6.3-astra",
					"effort": %q,
					"permissions": "native",
					"cwd": "/tmp/work"
				},
				"home": %q,
				"tool_release": "0.177.3"
			}`, tc.effort, t.TempDir())
			code := run([]string{"launch-compile"}, strings.NewReader(req), &out, &errBuf)
			if code != 0 {
				t.Fatalf("launch-compile gpt-6.3-astra (%s) failed: code=%d out=%s err=%s", tc.name, code, out.String(), errBuf.String())
			}
			var resp struct {
				Argv []string `json:"argv"`
			}
			if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			argv := strings.Join(resp.Argv, " ")
			if !strings.Contains(argv, "-m gpt-6.3-astra") {
				t.Fatalf("unexpected argv for %s (missing model): %v", tc.name, resp.Argv)
			}
			if tc.wantEffort != "" && !strings.Contains(argv, `model_reasoning_effort="`+tc.wantEffort+`"`) {
				t.Fatalf("unexpected argv for %s (missing effort %q): %v", tc.name, tc.wantEffort, resp.Argv)
			}
			if tc.wantEffort == "" && strings.Contains(argv, "model_reasoning_effort") {
				t.Fatalf("omitted effort unexpectedly injected model_reasoning_effort: %v", resp.Argv)
			}
		})
	}

	for _, badEffort := range []string{"persistent", "ultra", "bogus"} {
		t.Run("refuse_"+badEffort, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			req := fmt.Sprintf(`{
				"spec": {
					"version": "launch-spec/v1",
					"seat": "lead-1",
					"harness": "codex",
					"model": "gpt-6.3-astra",
					"effort": %q,
					"permissions": "native",
					"cwd": "/tmp/work"
				},
				"home": %q,
				"tool_release": "0.177.3"
			}`, badEffort, t.TempDir())
			code := run([]string{"launch-compile"}, strings.NewReader(req), &out, &errBuf)
			if code != 1 || !strings.Contains(out.String(), `"code":"effort_not_in_vocabulary"`) {
				t.Fatalf("expected exit 1 + effort_not_in_vocabulary for effort=%q, got code=%d out=%s", badEffort, code, out.String())
			}
			if strings.Contains(out.String(), `"argv"`) {
				t.Fatalf("refused effort=%q leaked argv: %s", badEffort, out.String())
			}
		})
	}
}

func TestDriverNDJSONClaudeAndNegative(t *testing.T) {
	var out, errBuf bytes.Buffer
	stdin := strings.Join([]string{
		`{"op":"descriptor"}`,
		`{"op":"begin"}`,
		`{"op":"snapshot"}`,
		`{"op":"bogus"}`,
		`{"op":"close"}`,
	}, "\n") + "\n"
	cfg := `{"Lifecycle":"create","NativeSession":"sess-1","NativeRelease":"2.1.312"}`
	code := run([]string{"driver", "--driver", "claude", "--config", cfg}, strings.NewReader(stdin), &out, &errBuf)
	if code != 0 {
		t.Fatalf("driver claude failed: code=%d out=%s", code, out.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 6 {
		t.Fatalf("expected 6 NDJSON lines (ready + 5 responses), got %d: %s", len(lines), out.String())
	}
	if !strings.Contains(lines[0], `"op":"ready"`) || !strings.Contains(lines[0], `"claude-stream-json"`) {
		t.Fatalf("unexpected ready line: %s", lines[0])
	}
	if !strings.Contains(lines[4], `"unsupported_op"`) {
		t.Fatalf("expected unsupported_op for bogus op, got: %s", lines[4])
	}

	// Negative: unknown driver fails closed
	out.Reset()
	code = run([]string{"driver", "--driver", "no-such-driver"}, strings.NewReader(""), &out, &errBuf)
	if code == 0 || !strings.Contains(out.String(), `"unknown_driver"`) {
		t.Fatalf("expected unknown_driver error, got code=%d out=%s", code, out.String())
	}
}
