package interactiverun_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/relux-works/haligward-pantheon/pkg/agentic"
	"github.com/relux-works/haligward-pantheon/pkg/interactiverun"
	"github.com/relux-works/haligward-pantheon/pkg/vendorplugin"
)

func writeStubBinaries(t *testing.T) (string, []string) {
	t.Helper()
	binDir := t.TempDir()
	stubs := map[string]string{
		"agy":    "#!/bin/sh\necho '1.5.21'\n",
		"claude": "#!/bin/sh\necho '2.1.333 (Claude Code)'\n",
		"codex":  "#!/bin/sh\necho 'codex-cli 0.167.0'\n",
		"kimi":   "#!/bin/sh\necho '2.6.3'\n",
		"pi":     "#!/bin/sh\necho '0.84.2'\n",
	}
	for name, body := range stubs {
		p := filepath.Join(binDir, name)
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatalf("write stub %s: %v", name, err)
		}
	}
	env := []string{
		"HOME=" + t.TempDir(),
		"PATH=" + binDir,
		"SUPER_SECRET_TOKEN=must-not-leak-in-overlay",
		"GEMINI_API_KEY=must-be-stripped-for-agy",
	}
	return binDir, env
}

func v7AgyKeychainFragment(home string) *agentic.CuratorContext {
	return &agentic.CuratorContext{
		Revision:    agentic.CuratorLaunchFragmentV7,
		Environment: "antigravity",
		Profile: agentic.CuratorProfilePin{
			Name:       "lead",
			LockSHA256: strings.Repeat("a", 64),
		},
		Precedence: agentic.CuratorPrecedence{
			Winner:    "higher-weight",
			Placement: "winner-last",
		},
		Home: &agentic.CuratorHomeBinding{
			Path:      home,
			Transport: agentic.CuratorHomeTransportFlag,
		},
		Env: map[string]string{},
		Permissions: &agentic.CuratorPermissions{
			Mode:   agentic.CuratorPermissionNative,
			Locked: false,
			Source: agentic.CuratorPermissionSourceDefault,
		},
		CredentialStore: &agentic.CuratorCredentialStore{
			Selection: agentic.CuratorCredentialStoreKeychain,
		},
	}
}

func v2EnvFragment(envName, envVar, home string) *agentic.CuratorContext {
	return &agentic.CuratorContext{
		Revision:    agentic.CuratorLaunchFragmentV2,
		Environment: envName,
		Profile: agentic.CuratorProfilePin{
			Name:       "lead",
			LockSHA256: strings.Repeat("b", 64),
		},
		Precedence: agentic.CuratorPrecedence{
			Winner:    "higher-weight",
			Placement: "winner-last",
		},
		Env: map[string]string{envVar: home},
		Permissions: &agentic.CuratorPermissions{
			Mode:   agentic.CuratorPermissionNative,
			Locked: false,
			Source: agentic.CuratorPermissionSourceDefault,
		},
	}
}

func TestBuildInteractiveRunAcrossHarnesses(t *testing.T) {
	binDir, env := writeStubBinaries(t)
	ctx := context.Background()

	t.Run("agy-keychain-yolo-resume-and-overlay-hygiene", func(t *testing.T) {
		home := "/managed/lead/antigravity"
		res, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:          "agy",
			WorkDir:        "/work/repo",
			PermissionMode: agentic.PermissionModeYolo,
			ResumeID:       "conv-abc",
			Context:        v7AgyKeychainFragment(home),
			Env:            env,
		})
		if err != nil {
			t.Fatalf("Build err = %v", err)
		}
		if res.Binary != filepath.Join(binDir, "agy") {
			t.Fatalf("Binary = %q, want %q", res.Binary, filepath.Join(binDir, "agy"))
		}
		if res.ToolRelease != "1.5.21" {
			t.Fatalf("ToolRelease = %q, want 1.5.21", res.ToolRelease)
		}
		wantArgv := []string{"--gemini_dir", home, "--dangerously-skip-permissions", "--resume", "conv-abc"}
		if !slices.Equal(res.Argv, wantArgv) {
			t.Fatalf("Argv = %v, want %v", res.Argv, wantArgv)
		}
		if _, leaked := res.EnvOverlay["SUPER_SECRET_TOKEN"]; leaked {
			t.Fatalf("EnvOverlay leaked parent secret: %v", res.EnvOverlay)
		}
		if res.EnvOverlay["AGY_CLI_DISABLE_AUTO_UPDATE"] != "true" {
			t.Fatalf("EnvOverlay missing AGY_CLI_DISABLE_AUTO_UPDATE=true: %v", res.EnvOverlay)
		}
		for _, entry := range res.Env {
			if strings.HasPrefix(entry, "GEMINI_API_KEY=") || strings.HasPrefix(entry, "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=") {
				t.Fatalf("child env leaked %q", entry)
			}
		}
	})

	t.Run("claude-model-effort-yolo-continue", func(t *testing.T) {
		home := "/managed/lead/claude_code"
		res, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:          "claude",
			WorkDir:        "/work/repo",
			Model:          "claude-opus-5-5",
			Effort:         "high",
			PermissionMode: agentic.PermissionModeYolo,
			Continue:       true,
			Context:        v2EnvFragment("claude_code", "CLAUDE_CONFIG_DIR", home),
			Env:            env,
		})
		if err != nil {
			t.Fatalf("Build err = %v", err)
		}
		wantArgv := []string{"--model", "claude-opus-5-5", "--effort", "high", "--disallowedTools=AskUserQuestion", "--dangerously-skip-permissions", "--continue"}
		if !slices.Equal(res.Argv, wantArgv) {
			t.Fatalf("Argv = %v, want %v", res.Argv, wantArgv)
		}
		if res.EnvOverlay["CLAUDE_CONFIG_DIR"] != home {
			t.Fatalf("EnvOverlay missing CLAUDE_CONFIG_DIR=%q: %v", home, res.EnvOverlay)
		}
		if _, leaked := res.EnvOverlay["SUPER_SECRET_TOKEN"]; leaked {
			t.Fatalf("EnvOverlay leaked parent secret: %v", res.EnvOverlay)
		}
	})

	t.Run("codex-model-effort-yolo-continue", func(t *testing.T) {
		home := "/managed/lead/codex_cli"
		res, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:          "codex_cli",
			WorkDir:        "/work/repo",
			Model:          "gpt-6.1-sol",
			Effort:         "high",
			PermissionMode: agentic.PermissionModeYolo,
			Continue:       true,
			Context:        v2EnvFragment("codex_cli", "CODEX_HOME", home),
			Env:            env,
		})
		if err != nil {
			t.Fatalf("Build err = %v", err)
		}
		wantArgv := []string{"-m", "gpt-6.1-sol", "-c", `model_reasoning_effort="high"`, "--dangerously-bypass-approvals-and-sandbox", "resume", "--last"}
		if !slices.Equal(res.Argv, wantArgv) {
			t.Fatalf("Argv = %v, want %v", res.Argv, wantArgv)
		}
		if res.EnvOverlay["CODEX_HOME"] != home {
			t.Fatalf("EnvOverlay missing CODEX_HOME=%q: %v", home, res.EnvOverlay)
		}
	})

	t.Run("kimi-default-model-yolo-resume", func(t *testing.T) {
		home := "/managed/lead/kimi_code"
		res, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:          "kimi",
			WorkDir:        "/work/repo",
			PermissionMode: agentic.PermissionModeYolo,
			ResumeID:       "k-9",
			Context:        v2EnvFragment("kimi_code", "KIMI_CODE_HOME", home),
			Env:            env,
		})
		if err != nil {
			t.Fatalf("Build err = %v", err)
		}
		wantArgv := []string{"--yolo", "--session", "k-9"}
		if !slices.Equal(res.Argv, wantArgv) {
			t.Fatalf("Argv = %v, want %v", res.Argv, wantArgv)
		}
		if res.EnvOverlay["KIMI_CODE_HOME"] != home {
			t.Fatalf("EnvOverlay missing KIMI_CODE_HOME=%q: %v", home, res.EnvOverlay)
		}
	})

	t.Run("pi-default-model-applies-fragment-env", func(t *testing.T) {
		home := "/managed/lead/pi"
		res, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:   "pi",
			WorkDir: "/work/repo",
			Context: v2EnvFragment("pi", "PI_CODING_AGENT_DIR", home),
			Env:     env,
		})
		if err != nil {
			t.Fatalf("Build err = %v", err)
		}
		if len(res.Argv) != 0 {
			t.Fatalf("Argv = %v, want empty", res.Argv)
		}
		if res.EnvOverlay["PI_CODING_AGENT_DIR"] != home {
			t.Fatalf("EnvOverlay missing PI_CODING_AGENT_DIR=%q: %v", home, res.EnvOverlay)
		}
	})
}

func TestBuildInteractiveRunRefusals(t *testing.T) {
	binDir, env := writeStubBinaries(t)
	ctx := context.Background()

	t.Run("unknown-system", func(t *testing.T) {
		_, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:   "opencode",
			WorkDir: "/work/repo",
			Env:     env,
		})
		if !errors.Is(err, agentic.ErrUnknownSystem) {
			t.Fatalf("err = %v, want ErrUnknownSystem", err)
		}
	})

	t.Run("kimi-refuses-effort", func(t *testing.T) {
		_, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:   "kimi",
			WorkDir: "/work/repo",
			Effort:  "high",
			Env:     env,
		})
		if !errors.Is(err, agentic.ErrEffortNotTransportable) {
			t.Fatalf("err = %v, want ErrEffortNotTransportable", err)
		}
	})

	t.Run("pi-refuses-yolo-verified", func(t *testing.T) {
		_, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:          "pi",
			WorkDir:        "/work/repo",
			PermissionMode: agentic.PermissionModeYolo,
			ToolRelease:    "0.84.2",
			Env:            env,
		})
		if !errors.Is(err, agentic.ErrPermissionModeUnsupported) {
			t.Fatalf("err = %v, want ErrPermissionModeUnsupported", err)
		}
	})

	t.Run("pi-refuses-yolo-unprobed", func(t *testing.T) {
		_, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:          "pi",
			WorkDir:        "/work/repo",
			PermissionMode: agentic.PermissionModeYolo,
			Env:            env,
		})
		if !errors.Is(err, agentic.ErrPermissionModeUnverifiedRelease) {
			t.Fatalf("err = %v, want ErrPermissionModeUnverifiedRelease", err)
		}
	})

	t.Run("combine-continue-and-resume", func(t *testing.T) {
		_, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:    "claude",
			WorkDir:  "/work/repo",
			Continue: true,
			ResumeID: "sess-1",
			Env:      env,
		})
		var resumeErr *agentic.ResumeInvalidError
		if !errors.As(err, &resumeErr) {
			t.Fatalf("err = %v, want *agentic.ResumeInvalidError", err)
		}
	})

	t.Run("locked-context-refuses-yolo", func(t *testing.T) {
		frag := v2EnvFragment("claude_code", "CLAUDE_CONFIG_DIR", "/managed/lead/claude_code")
		frag.Permissions = &agentic.CuratorPermissions{
			Mode:   agentic.CuratorPermissionNative,
			Locked: true,
			Source: agentic.CuratorPermissionSourceGlobal,
		}
		_, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:          "claude",
			WorkDir:        "/work/repo",
			PermissionMode: agentic.PermissionModeYolo,
			Context:        frag,
			Env:            env,
		})
		if !errors.Is(err, interactiverun.ErrPermissionLocked) {
			t.Fatalf("err = %v, want ErrPermissionLocked", err)
		}
	})

	t.Run("gpt-6.3-astra-effort-validation-and-unknown-passthrough", func(t *testing.T) {
		for _, okEffort := range []string{"xhigh", "max"} {
			res, err := interactiverun.Build(ctx, interactiverun.Request{
				EnvID:   "codex_cli",
				WorkDir: "/work/repo",
				Model:   "gpt-6.3-astra",
				Effort:  okEffort,
				Env:     env,
			})
			if err != nil {
				t.Fatalf("gpt-6.3-astra effort=%q: %v", okEffort, err)
			}
			want := []string{"-m", "gpt-6.3-astra", "-c", `model_reasoning_effort="` + okEffort + `"`}
			if !slices.Equal(res.Argv, want) {
				t.Fatalf("gpt-6.3-astra effort=%q argv=%v, want %v", okEffort, res.Argv, want)
			}
		}
		for _, badEffort := range []string{"persistent", "ultra", "bogus"} {
			res, err := interactiverun.Build(ctx, interactiverun.Request{
				EnvID:   "codex_cli",
				WorkDir: "/work/repo",
				Model:   "gpt-6.3-astra",
				Effort:  badEffort,
				Env:     env,
			})
			if !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) || len(res.Argv) != 0 {
				t.Fatalf("gpt-6.3-astra effort=%q: res=%+v err=%v, want ErrEffortNotInVocabulary and empty argv", badEffort, res, err)
			}
			for _, token := range []string{"gpt-6.3-astra", "codex", "medium"} {
				if !strings.Contains(err.Error(), token) {
					t.Fatalf("refusal diagnostic %q missing required token %q", err.Error(), token)
				}
			}
		}
		// Explicitly passing agentic.Default must still enforce catalog effort validation.
		if res, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:    "codex_cli",
			WorkDir:  "/work/repo",
			Model:    "gpt-6.3-astra",
			Effort:   "persistent",
			Registry: agentic.Default,
			Env:      env,
		}); !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) || len(res.Argv) != 0 {
			t.Fatalf("agentic.Default bypass: res=%+v err=%v, want ErrEffortNotInVocabulary", res, err)
		}
		// Operator catalog.toml effort extension on an existing model is honored.
		opHome := t.TempDir()
		curatorDir := filepath.Join(opHome, ".curator")
		if err := os.MkdirAll(curatorDir, 0o700); err != nil {
			t.Fatal(err)
		}
		catalogTOML := "schema_version = 1\n\n[vendors.openai.models.\"gpt-6-astra\"]\neffort = { accepts = [\"minimal\"] }\n"
		if err := os.WriteFile(filepath.Join(curatorDir, "catalog.toml"), []byte(catalogTOML), 0o600); err != nil {
			t.Fatal(err)
		}
		opEnv := []string{"HOME=" + opHome, "PATH=" + binDir}
		if res, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:   "codex_cli",
			WorkDir: "/work/repo",
			Model:   "gpt-6-astra",
			Effort:  "minimal",
			Env:     opEnv,
		}); err != nil || !slices.Equal(res.Argv, []string{"-m", "gpt-6-astra", "-c", `model_reasoning_effort="minimal"`}) {
			t.Fatalf("operator catalog effort extension failed: res=%+v err=%v", res, err)
		}
		if res, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:   "codex_cli",
			WorkDir: "/work/repo",
			Model:   "gpt-6-astra",
			Effort:  "persistent",
			Env:     opEnv,
		}); !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) || len(res.Argv) != 0 {
			t.Fatalf("operator catalog should still refuse undeclared effort: res=%+v err=%v", res, err)
		}
		// Operator-declared future model not yet in compiled catalog still passes through.
		if res, err := interactiverun.Build(ctx, interactiverun.Request{
			EnvID:   "codex_cli",
			WorkDir: "/work/repo",
			Model:   "gpt-9.9-future",
			Effort:  "high",
			Env:     env,
		}); err != nil || !slices.Equal(res.Argv, []string{"-m", "gpt-9.9-future", "-c", `model_reasoning_effort="high"`}) {
			t.Fatalf("future model passthrough failed: res=%+v err=%v", res, err)
		}
	})
}
