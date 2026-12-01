package agentic_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/relux-works/haligward-pantheon/pkg/agentic"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/agy"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/claude"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/codex"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/kimi"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/muse"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/pi"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/pinative"
)

func interactiveStubEnv(t *testing.T, binaries ...string) []string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range binaries {
		binPath := filepath.Join(dir, name)
		body := "#!/bin/sh\nexit 0\n"
		if name == "muse" {
			body = "#!/bin/sh\necho 'Muse Code 1.4.2 (1.4.2-R4684.1)'\n"
		}
		if err := os.WriteFile(binPath, []byte(body), 0o755); err != nil {
			t.Fatalf("write stub %s: %v", name, err)
		}
	}
	return []string{"HOME=" + t.TempDir(), "PATH=" + dir}
}

func interactiveAllSystemsRegistry(t *testing.T) *agentic.Registry {
	t.Helper()
	reg := agentic.NewRegistry()
	for _, sys := range []agentic.System{
		agy.NewWithRuntime(agy.Runtime{Executable: "/opt/agy/bin/agy", Version: "1.5.21"}),
		claude.New(),
		codex.New(),
		kimi.New(),
		muse.New(),
		pi.New(nil),
		pinative.New(),
	} {
		if err := reg.Register(sys); err != nil {
			t.Fatalf("register %s: %v", sys.ID(), err)
		}
	}
	return reg
}

func TestBuildPlanInteractiveDefaultModelAndSession(t *testing.T) {
	reg := interactiveAllSystemsRegistry(t)
	env := interactiveStubEnv(t, "claude", "codex", "kimi", "muse", "pi")

	cases := []struct {
		name     string
		req      agentic.LaunchRequest
		wantArgv []string
	}{
		{
			name: "agy-default-model-yolo-resume",
			req: agentic.LaunchRequest{
				System:             "antigravity",
				DefaultModel:       true,
				Home:               "/managed/antigravity",
				WorkDir:            "/work/repo",
				PermissionMode:     agentic.PermissionModeYolo,
				ToolRelease:        "1.5.21",
				InteractiveSession: agentic.InteractiveSession{ResumeID: "conv-123"},
				Env:                env,
			},
			wantArgv: []string{"--gemini_dir", "/managed/antigravity", "--dangerously-skip-permissions", "--resume", "conv-123"},
		},
		{
			name: "agy-model-effort-continue",
			req: agentic.LaunchRequest{
				System:             "antigravity",
				Model:              agentic.Model{ID: "gemini-4-neon-xhigh", Effort: agentic.EffortSupportRequired},
				Effort:             "xhigh",
				Home:               "/managed/antigravity",
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{Continue: true},
				Env:                env,
			},
			wantArgv: []string{"--gemini_dir", "/managed/antigravity", "--model", "gemini-4-neon-xhigh", "--effort", "xhigh", "--continue"},
		},
		{
			name: "claude-default-model-yolo-continue",
			req: agentic.LaunchRequest{
				System:             "claude-code",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				PermissionMode:     agentic.PermissionModeYolo,
				ToolRelease:        "2.1.333",
				InteractiveSession: agentic.InteractiveSession{Continue: true},
				Env:                env,
			},
			wantArgv: []string{"--disallowedTools=AskUserQuestion", "--dangerously-skip-permissions", "--continue"},
		},
		{
			name: "claude-model-effort-resume",
			req: agentic.LaunchRequest{
				System:             "claude-code",
				Model:              agentic.Model{ID: "claude-opus-5-5", Effort: agentic.EffortSupportRequired},
				Effort:             "high",
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{ResumeID: "sess-9"},
				Env:                env,
			},
			wantArgv: []string{"--model", "claude-opus-5-5", "--effort", "high", "--disallowedTools=AskUserQuestion", "--resume", "sess-9"},
		},
		{
			name: "codex-default-model-yolo-continue",
			req: agentic.LaunchRequest{
				System:             "codex",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				PermissionMode:     agentic.PermissionModeYolo,
				ToolRelease:        "0.167.0",
				InteractiveSession: agentic.InteractiveSession{Continue: true},
				Env:                env,
			},
			wantArgv: []string{"--dangerously-bypass-approvals-and-sandbox", "resume", "--last"},
		},
		{
			name: "codex-model-effort-resume-with-prompt",
			req: agentic.LaunchRequest{
				System:             "codex",
				Model:              agentic.Model{ID: "gpt-6.1-sol", Effort: agentic.EffortSupportRequired},
				Effort:             "high",
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{ResumeID: "thread-7"},
				NativeArgs:         []string{"continue fixing tests"},
				Env:                env,
			},
			wantArgv: []string{"-m", "gpt-6.1-sol", "-c", `model_reasoning_effort="high"`, "resume", "thread-7", "continue fixing tests"},
		},
		{
			name: "kimi-default-model-yolo-continue",
			req: agentic.LaunchRequest{
				System:             "kimi",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				PermissionMode:     agentic.PermissionModeYolo,
				ToolRelease:        "2.6.3",
				InteractiveSession: agentic.InteractiveSession{Continue: true},
				Env:                env,
			},
			wantArgv: []string{"--yolo", "--continue"},
		},
		{
			name: "kimi-resume",
			req: agentic.LaunchRequest{
				System:             "kimi",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{ResumeID: "k-42"},
				Env:                env,
			},
			wantArgv: []string{"--session", "k-42"},
		},
		{
			name: "muse-default-model-resume",
			req: agentic.LaunchRequest{
				System:             "muse",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{ResumeID: "m-1"},
				Env:                env,
			},
			wantArgv: []string{"--workspace", "/work/repo", "resume", "m-1"},
		},
		{
			name: "pi-default-model",
			req: agentic.LaunchRequest{
				System:       "pi",
				DefaultModel: true,
				WorkDir:      "/work/repo",
				Env:          env,
			},
			wantArgv: []string{},
		},
		{
			name: "pinative-default-model",
			req: agentic.LaunchRequest{
				System:       "pi-native",
				DefaultModel: true,
				WorkDir:      "/work/repo",
				Env:          env,
			},
			wantArgv: []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := agentic.BuildPlan(reg, tc.req, agentic.LaunchModeInteractive)
			if err != nil {
				t.Fatalf("BuildPlan err = %v", err)
			}
			if !slices.Equal(plan.Argv, tc.wantArgv) {
				t.Fatalf("Argv = %v, want %v", plan.Argv, tc.wantArgv)
			}
		})
	}
}

func TestBuildPlanInteractiveSessionRefusals(t *testing.T) {
	reg := interactiveAllSystemsRegistry(t)
	env := interactiveStubEnv(t, "claude", "codex", "kimi", "muse", "pi")

	cases := []struct {
		name      string
		mode      agentic.LaunchMode
		req       agentic.LaunchRequest
		wantErr   error
		wantResum bool
	}{
		{
			name: "default-model-outside-interactive",
			mode: agentic.LaunchModeExec,
			req: agentic.LaunchRequest{
				System:       "claude-code",
				DefaultModel: true,
				WorkDir:      "/work/repo",
				Env:          env,
			},
			wantErr: agentic.ErrParameterNotInteractive,
		},
		{
			name: "default-model-combined-with-model-id",
			mode: agentic.LaunchModeInteractive,
			req: agentic.LaunchRequest{
				System:       "claude-code",
				DefaultModel: true,
				Model:        agentic.Model{ID: "claude-opus-5-5"},
				WorkDir:      "/work/repo",
				Env:          env,
			},
			wantErr: agentic.ErrParameterNotInteractive,
		},
		{
			name: "interactive-session-outside-interactive",
			mode: agentic.LaunchModeExec,
			req: agentic.LaunchRequest{
				System:             "claude-code",
				Model:              agentic.Model{ID: "claude-opus-5-5"},
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{Continue: true},
				Env:                env,
			},
			wantErr: agentic.ErrParameterNotInteractive,
		},
		{
			name: "combine-continue-and-resume",
			mode: agentic.LaunchModeInteractive,
			req: agentic.LaunchRequest{
				System:             "claude-code",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{Continue: true, ResumeID: "id-1"},
				Env:                env,
			},
			wantResum: true,
		},
		{
			name: "agy-conflicting-native-resume",
			mode: agentic.LaunchModeInteractive,
			req: agentic.LaunchRequest{
				System:             "antigravity",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{Continue: true},
				NativeArgs:         []string{"--resume", "other"},
				Env:                env,
			},
			wantResum: true,
		},
		{
			name: "claude-conflicting-native-resume",
			mode: agentic.LaunchModeInteractive,
			req: agentic.LaunchRequest{
				System:             "claude-code",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{ResumeID: "id-1"},
				NativeArgs:         []string{"-c"},
				Env:                env,
			},
			wantResum: true,
		},
		{
			name: "codex-conflicting-native-subcommand",
			mode: agentic.LaunchModeInteractive,
			req: agentic.LaunchRequest{
				System:             "codex",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{Continue: true},
				NativeArgs:         []string{"resume", "other"},
				Env:                env,
			},
			wantResum: true,
		},
		{
			name: "codex-conflicting-native-last",
			mode: agentic.LaunchModeInteractive,
			req: agentic.LaunchRequest{
				System:             "codex",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{ResumeID: "thread-1"},
				NativeArgs:         []string{"--last"},
				Env:                env,
			},
			wantResum: true,
		},
		{
			name: "kimi-conflicting-native-continue",
			mode: agentic.LaunchModeInteractive,
			req: agentic.LaunchRequest{
				System:             "kimi",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{Continue: true},
				NativeArgs:         []string{"--resume", "other"},
				Env:                env,
			},
			wantResum: true,
		},
		{
			name: "muse-conflicting-native-resume",
			mode: agentic.LaunchModeInteractive,
			req: agentic.LaunchRequest{
				System:             "muse",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{Continue: true},
				NativeArgs:         []string{"resume", "other"},
				Env:                env,
			},
			wantResum: true,
		},
		{
			name: "pi-refuses-interactive-session",
			mode: agentic.LaunchModeInteractive,
			req: agentic.LaunchRequest{
				System:             "pi",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{Continue: true},
				Env:                env,
			},
			wantResum: true,
		},
		{
			name: "pinative-refuses-interactive-session",
			mode: agentic.LaunchModeInteractive,
			req: agentic.LaunchRequest{
				System:             "pi-native",
				DefaultModel:       true,
				WorkDir:            "/work/repo",
				InteractiveSession: agentic.InteractiveSession{ResumeID: "id-1"},
				Env:                env,
			},
			wantResum: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := agentic.BuildPlan(reg, tc.req, tc.mode)
			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantResum {
				var resumeErr *agentic.ResumeInvalidError
				if !errors.As(err, &resumeErr) {
					t.Fatalf("err = %v, want *agentic.ResumeInvalidError", err)
				}
			}
		})
	}

	// Direct-API parity checks for plugins that refuse combined Continue+ResumeID
	// even if called outside BuildPlan.
	combinedReq := agentic.LaunchRequest{
		DefaultModel:       true,
		WorkDir:            "/work/repo",
		InteractiveSession: agentic.InteractiveSession{Continue: true, ResumeID: "id-1"},
	}
	for _, sys := range []agentic.System{
		agy.NewWithRuntime(agy.Runtime{Executable: "/opt/agy/bin/agy", Version: "1.5.21"}),
		claude.New(),
		codex.New(),
		kimi.New(),
		muse.New(),
	} {
		if _, err := sys.Argv(combinedReq, agentic.LaunchModeInteractive); err == nil {
			t.Fatalf("%s.Argv accepted combined Continue+ResumeID", sys.ID())
		} else {
			var resumeErr *agentic.ResumeInvalidError
			if !errors.As(err, &resumeErr) {
				t.Fatalf("%s.Argv err = %v, want *agentic.ResumeInvalidError", sys.ID(), err)
			}
		}
	}
}
