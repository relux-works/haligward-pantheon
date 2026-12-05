package codex

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/relux-works/haligward-pantheon/pkg/agentic"
)

// codex0174 is the Codex CLI release this file qualifies. Its root, `resume`
// and `exec` help were read on 2026-12-05 from codex-cli 0.174.0 on macOS
// arm64. The planner tests below run against a stub binary; only
// TestCodex0174LiveCLIContract reads an installed binary, and it skips when
// none at 0.174.x is on PATH.
const codex0174 = "0.174.0"

// The V3 permission mapping holds on 0.174.0: yolo emits the one bypass flag
// before an unchanged caller suffix, native emits none. Planner assertions only.
func TestCodex0174ExactPermissionMapping(t *testing.T) {
	checkCodexExactPermissionMapping(t, codex0174)
}

// Every known policy selector refuses under yolo with its typed conflict or
// duplicate and no partial argv, at root and after exec; native forwards it.
func TestCodex0174PolicyConflictMatrix(t *testing.T) {
	checkCodexExactPolicyConflictMatrix(t, codex0174)
}

// Unqualified aliases, malformed overrides and unknown values refuse beside
// valid controls; prompt bytes after -- keep their meaning.
func TestCodex0174ClosedPolicyForms(t *testing.T) {
	checkCodexExactClosedPolicyForms(t, codex0174)
}

// exec and its `e` alias classify only in modeled command positions, and
// `--remote-auth-token-env` (listed with a value in 0.174.0 help) is parsed
// as value-taking; unmodeled options stay indeterminate.
func TestCodex0174Classification(t *testing.T) {
	checkCodexExactClassification(t, codex0174)
}

// A context-owned yolo selection emits one bypass; unqualified policy aliases
// in the suffix refuse through BuildPlan with no partial argv.
func TestCodex0174ContextPermissionSelection(t *testing.T) {
	checkCodexExactContextPermissionSelection(t, codex0174)
}

// Stored config relaxations are reported, restrictive and malformed controls
// stay distinct, and inspection never modifies the source.
func TestCodex0174StoredPolicyInspection(t *testing.T) {
	checkCodexStoredPolicyInspection(t, codex0174)
}

// Interactive continuation on 0.174.0 renders `resume --last` after the model,
// effort and (under yolo only) the one bypass flag. Continue combined with a
// resume id or a native `--last` refuses with ResumeInvalidError and no argv.
func TestCodex0174InteractiveResumeLast(t *testing.T) {
	t.Parallel()
	for _, mode := range []agentic.PermissionMode{agentic.PermissionModeNative, agentic.PermissionModeYolo} {
		t.Run(string(mode), func(t *testing.T) {
			req := interactiveRequest(tempSlot(t))
			req.ToolRelease, req.PermissionMode = codex0174, mode
			req.InteractiveSession = agentic.InteractiveSession{Continue: true}
			plan, _ := interactivePlan(t, req, agentic.LaunchModeInteractive)
			want := []string{"-m", parityModel, "-c", `model_reasoning_effort="high"`}
			if mode == agentic.PermissionModeYolo {
				want = append(want, bypassApprovalsAndSandboxFlag)
			}
			want = append(want, "resume", "--last")
			if !reflect.DeepEqual(plan.Argv, want) {
				t.Fatalf("argv=%q want=%q", plan.Argv, want)
			}
		})
	}
	for _, tc := range []struct {
		name   string
		mutate func(*agentic.LaunchRequest)
	}{
		{"continue-and-resume-id", func(r *agentic.LaunchRequest) { r.InteractiveSession.ResumeID = "thread-7" }},
		{"continue-and-native-last", func(r *agentic.LaunchRequest) { r.NativeArgs = []string{"--last"} }},
		{"continue-and-native-resume", func(r *agentic.LaunchRequest) { r.NativeArgs = []string{"resume", "thread-7"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := interactiveRequest(tempSlot(t))
			req.ToolRelease, req.PermissionMode = codex0174, agentic.PermissionModeYolo
			req.InteractiveSession = agentic.InteractiveSession{Continue: true}
			tc.mutate(&req)
			var invalid *agentic.ResumeInvalidError
			if err := interactivePlanError(t, req); !errors.As(err, &invalid) {
				t.Fatalf("plan err=%v, want ResumeInvalidError", err)
			}
			if argv, err := New().Argv(req, agentic.LaunchModeInteractive); !errors.As(err, &invalid) || len(argv) != 0 {
				t.Fatalf("argv=%q err=%v, want ResumeInvalidError and no argv", argv, err)
			}
		})
	}
}

// The exec grammar on 0.174.0 selects the model with -m and the effort with
// -c after `exec`, and carries exactly one bypass flag of its own; an exec
// request that also names a permission mode refuses with no argv.
func TestCodex0174ExecGrammar(t *testing.T) {
	t.Parallel()
	req := parityRequest("/tmp/project")
	req.ToolRelease = codex0174
	argv, err := Args(req, agentic.LaunchModeExec)
	if err != nil {
		t.Fatalf("Args(exec): %v", err)
	}
	at := slices.Index(argv, "exec")
	if at < 0 || at+5 > len(argv) || !slices.Equal(argv[at+1:at+5], []string{"-m", parityModel, "-c", `model_reasoning_effort="high"`}) {
		t.Fatalf("argv=%q, want exec followed by -m %s and the effort override", argv, parityModel)
	}
	if n := countToken(argv, bypassApprovalsAndSandboxFlag); n != 1 {
		t.Fatalf("argv=%q carries %d bypass flags, want 1", argv, n)
	}

	req.PermissionMode = agentic.PermissionModeYolo
	if refused, err := Args(req, agentic.LaunchModeExec); !errors.Is(err, agentic.ErrPermissionModeNotInteractive) || len(refused) != 0 {
		t.Fatalf("exec with yolo: argv=%q err=%v, want ErrPermissionModeNotInteractive", refused, err)
	}
}

// Root options first listed by 0.174.0 help (`--cloud`, `--env <ENV_ID>`) are
// not modeled, so `exec` after them stays indeterminate rather than guessed;
// a modeled value option before `exec` is the positive control.
func TestCodex0174UnmodeledRootOptionsStayIndeterminate(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"--cloud", "exec"},
		{"--env", "cloud-env", "exec"},
		{"--env=cloud-env", "exec"},
	} {
		got, err := New().ClassifyNonInteractiveArgs(codex0174, args)
		if !errors.Is(err, agentic.ErrNativeArgsClassificationIndeterminate) || got.IsNonInteractive() {
			t.Errorf("%q: classification=%#v err=%v, want indeterminate", args, got, err)
		}
	}
	got, err := New().ClassifyNonInteractiveArgs(codex0174, []string{"-c", "model_reasoning_effort=high", "exec"})
	if err != nil || got.Form != agentic.NonInteractiveFormExec || got.Grammar != agentic.PermissionGrammarV3 {
		t.Fatalf("control classification=%#v err=%v, want exec under V3", got, err)
	}
}

// 0.174.0 is admitted by the V3 range while its prerelease and build-metadata
// spellings, a release below the 0.163.0 floor and the 1.0.0 major refuse
// mapping, classification and yolo argv.
func TestCodex0174NeighboursRemainUnverified(t *testing.T) {
	t.Parallel()
	for _, release := range []string{codex0174, "0.174.1", "0.174.0-dev", "0.174.0+different", "0.162.9", "1.0.0"} {
		t.Run(release, func(t *testing.T) {
			req := interactiveRequest(tempSlot(t))
			req.ToolRelease, req.PermissionMode = release, agentic.PermissionModeYolo
			mapping, err := New().PermissionMapping(release, req.PermissionMode)
			if release == codex0174 || release == "0.174.1" {
				if err != nil || mapping != (agentic.PermissionMapping{Grammar: agentic.PermissionGrammarV3, Flag: bypassApprovalsAndSandboxFlag}) {
					t.Fatalf("mapping=%#v err=%v", mapping, err)
				}
				interactivePlan(t, req, agentic.LaunchModeInteractive)
				return
			}
			if !errors.Is(err, agentic.ErrPermissionModeUnverifiedRelease) || mapping != (agentic.PermissionMapping{}) {
				t.Fatalf("mapping=%#v err=%v", mapping, err)
			}
			if got, err := New().ClassifyNonInteractiveArgs(release, []string{"exec"}); !errors.Is(err, agentic.ErrPermissionModeUnverifiedRelease) || got.IsNonInteractive() {
				t.Fatalf("classification=%#v err=%v", got, err)
			}
			if argv, err := New().Argv(req, agentic.LaunchModeInteractive); !errors.Is(err, agentic.ErrPermissionModeUnverifiedRelease) || len(argv) != 0 {
				t.Fatalf("argv=%q err=%v", argv, err)
			}
		})
	}
}

// An installed codex-cli 0.174.0 still declares every flag and subcommand the
// plugin emits for 0.174.0: the interactive yolo `resume --last` argv against
// root and `resume --help`, the exec argv against root and `exec --help`, the
// `e` alias, and the closed approval and sandbox value sets. It reads help
// only, with HOME and CODEX_HOME in a temp directory, and skips when no exact
// codex-cli 0.174.0 binary is on PATH, so CI without Codex stays green.
func TestCodex0174LiveCLIContract(t *testing.T) {
	binary, err := exec.LookPath("codex")
	if err != nil {
		t.Skip("codex is not on PATH; the live 0.174.0 contract is not checked")
	}
	run := liveCodexRunner(t, binary)
	version := strings.Fields(run("--version"))
	if len(version) != 2 || version[0] != "codex-cli" || version[1] != codex0174 {
		t.Skipf("installed codex reports %q, want exact %q; the live contract is not checked", strings.Join(version, " "), "codex-cli "+codex0174)
	}
	root, resume, execHelp := run("--help"), run("resume", "--help"), run("exec", "--help")

	for _, command := range []string{"exec", "resume"} {
		if !regexp.MustCompile(`(?m)^\s+` + command + `\s`).MatchString(root) {
			t.Errorf("root help does not list the %q subcommand", command)
		}
	}
	if !regexp.MustCompile(`(?m)^\s+exec\s.*\[aliases: e\]`).MatchString(root) {
		t.Error("root help does not list `e` as the exec alias the classifier accepts")
	}

	interactive := interactiveRequest(tempSlot(t))
	interactive.ToolRelease, interactive.PermissionMode = codex0174, agentic.PermissionModeYolo
	interactive.InteractiveSession = agentic.InteractiveSession{Continue: true}
	plan, _ := interactivePlan(t, interactive, agentic.LaunchModeInteractive)
	at := slices.Index(plan.Argv, "resume")
	if at < 0 || !slices.Equal(plan.Argv[at:], []string{"resume", "--last"}) {
		t.Fatalf("interactive argv=%q, want a trailing resume --last", plan.Argv)
	}
	requireHelpDeclares(t, "root", root, argvFlags(plan.Argv[:at]))
	requireHelpDeclares(t, "resume", resume, []string{"--last"})
	// 0.174.0 `resume --help` lists the same launch flags; requiring them
	// there catches a release that drops them from the subcommand.
	requireHelpDeclares(t, "resume", resume, argvFlags(plan.Argv[:at]))

	execReq := parityRequest("/tmp/project")
	execReq.ToolRelease = codex0174
	execReq.Run.BoardDir = "/tmp/project/.task-board"
	execArgv, err := Args(execReq, agentic.LaunchModeExec)
	if err != nil {
		t.Fatalf("Args(exec): %v", err)
	}
	split := slices.Index(execArgv, "exec")
	if split < 0 {
		t.Fatalf("exec argv=%q has no exec subcommand", execArgv)
	}
	requireHelpDeclares(t, "root", root, argvFlags(execArgv[:split]))
	requireHelpDeclares(t, "exec", execHelp, argvFlags(execArgv[split+1:]))

	if got := helpPossibleValues(t, root, "--ask-for-approval"); !slices.Equal(got, sortedKeys(knownApprovalValues)) {
		t.Errorf("live approval values %q, closed set %q", got, sortedKeys(knownApprovalValues))
	}
	if got := helpPossibleValues(t, root, "--sandbox"); !slices.Equal(got, sortedKeys(knownSandboxValues)) {
		t.Errorf("live sandbox values %q, closed set %q", got, sortedKeys(knownSandboxValues))
	}
}

// liveCodexRunner returns a help reader for binary that runs with the parent
// PATH (codex may be a node shim) and HOME/CODEX_HOME in a temp directory.
func liveCodexRunner(t *testing.T, binary string) func(args ...string) string {
	t.Helper()
	home := t.TempDir()
	codexHome := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexHome, 0o700); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "CODEX_HOME=" + codexHome}
	return func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Env = env
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("codex %s: %v", strings.Join(args, " "), err)
		}
		return string(out)
	}
}

// argvFlags returns the option tokens of argv, skipping the values of the
// options this plugin emits with a separate value. The arity list is written
// here from the help text rather than read from the plugin's parser.
func argvFlags(argv []string) []string {
	takesValue := map[string]bool{"-m": true, "-c": true, "-a": true, "-p": true, "-C": true, "--add-dir": true}
	var flags []string
	for i := 0; i < len(argv); i++ {
		token := argv[i]
		if len(token) < 2 || token[0] != '-' {
			continue
		}
		flags = append(flags, token)
		if takesValue[token] {
			i++
		}
	}
	return flags
}

// requireHelpDeclares fails for every flag helpUndeclared reports.
func requireHelpDeclares(t *testing.T, surface, help string, flags []string) {
	t.Helper()
	if len(flags) == 0 {
		t.Fatalf("%s: no flags to check; the argv split is wrong", surface)
	}
	for _, flag := range helpUndeclared(help, flags) {
		t.Errorf("%s help does not declare %q", surface, flag)
	}
}

// helpUndeclared returns the flags the help text does not list at the start
// of an option line (`-m, --model <X>`, `--model <X>`, `--search`).
func helpUndeclared(help string, flags []string) []string {
	var missing []string
	for _, flag := range flags {
		if !regexp.MustCompile(`(?m)^\s+(-[A-Za-z], )?` + regexp.QuoteMeta(flag) + `([ ,]|$)`).MatchString(help) {
			missing = append(missing, flag)
		}
	}
	return missing
}

// codex0174HelpExcerpt is an excerpt of codex-cli 0.174.0 root `--help`
// (2026-12-05) used to control the live-contract checkers without a binary.
const codex0174HelpExcerpt = `Commands:
  exec              Run Codex non-interactively [aliases: e]
  resume            Resume a previous interactive session

Options:
  -c, --config <key=value>
          Override a configuration value
  -m, --model <MODEL>
          Model the agent should use
  -s, --sandbox <SANDBOX_MODE>
          Select the sandbox policy to use when executing model-generated shell commands

          [possible values: read-only, workspace-write, danger-full-access]

      --dangerously-bypass-approvals-and-sandbox
          Skip all confirmation prompts and execute commands without sandboxing
  -a, --ask-for-approval <APPROVAL_POLICY>
          Configure when the model requires human approval before executing a command

          Possible values:
          - on-request: The model decides when to ask the user for approval
          - never:      Never ask for user approval

      --search
          Enable live web search
`

// The live-contract checkers bite without a binary: a flag absent from the
// help, or present only inside description text, is reported, while the
// declared option spellings are not; both clap value-list forms parse to the
// closed sets. This is the control for TestCodex0174LiveCLIContract's checks.
func TestCodex0174HelpCheckersDetectDrift(t *testing.T) {
	t.Parallel()
	declared := []string{"-m", "-c", "-a", "--search", bypassApprovalsAndSandboxFlag}
	if missing := helpUndeclared(codex0174HelpExcerpt, declared); len(missing) != 0 {
		t.Fatalf("declared flags reported missing: %q", missing)
	}
	drifted := strings.Replace(codex0174HelpExcerpt, "      --dangerously-bypass-approvals-and-sandbox\n", "", 1)
	if missing := helpUndeclared(drifted, declared); !slices.Equal(missing, []string{bypassApprovalsAndSandboxFlag}) {
		t.Fatalf("removed bypass flag: missing=%q, want only the bypass flag", missing)
	}
	// "--skip-git-repo-check" and "-p" do not start any option line here,
	// and "sandboxing" in a description must not count as "--sandbox".
	if missing := helpUndeclared(codex0174HelpExcerpt, []string{"--skip-git-repo-check", "-p", "--sandboxing"}); len(missing) != 3 {
		t.Fatalf("undeclared flags missing=%q, want all three reported", missing)
	}
	if got := helpPossibleValues(t, codex0174HelpExcerpt, "--ask-for-approval"); !slices.Equal(got, []string{"never", "on-request"}) {
		t.Fatalf("approval values = %q", got)
	}
	if got := helpPossibleValues(t, codex0174HelpExcerpt, "--sandbox"); !slices.Equal(got, []string{"danger-full-access", "read-only", "workspace-write"}) {
		t.Fatalf("sandbox values = %q", got)
	}
	widened := strings.Replace(codex0174HelpExcerpt, "danger-full-access]", "danger-full-access, external]", 1)
	if got := helpPossibleValues(t, widened, "--sandbox"); slices.Equal(got, sortedKeys(knownSandboxValues)) {
		t.Fatalf("a widened sandbox value set %q still equals the closed set", got)
	}
	widenedApproval := strings.Replace(codex0174HelpExcerpt, "- never:      Never ask for user approval\n", "- never:      Never ask for user approval\n          - policy-v2:  Fixture mode\n", 1)
	if got := helpPossibleValues(t, widenedApproval, "--ask-for-approval"); slices.Equal(got, sortedKeys(knownApprovalValues)) {
		t.Fatalf("a widened approval value set %q still equals the closed set", got)
	}
}

// helpPossibleValues returns the sorted closed values the help lists for
// option, in either clap form (`[possible values: a, b]` or a `- a:` list).
func helpPossibleValues(t *testing.T, help, option string) []string {
	t.Helper()
	start := strings.Index(help, option+" <")
	if start < 0 {
		t.Fatalf("help does not declare %s", option)
	}
	section := help[start:]
	if next := regexp.MustCompile(`(?m)^ {2,6}-`).FindStringIndex(section[1:]); next != nil {
		section = section[:next[0]+1]
	}
	var values []string
	if m := regexp.MustCompile(`\[possible values: ([^\]]+)\]`).FindStringSubmatch(section); m != nil {
		for _, v := range strings.Split(m[1], ",") {
			values = append(values, strings.TrimSpace(v))
		}
	}
	if pv := strings.Index(section, "Possible values:"); pv >= 0 {
		for _, line := range strings.Split(section[pv+len("Possible values:"):], "\n") {
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(trimmed, "- ") {
				continue
			}
			val, _, ok := strings.Cut(strings.TrimPrefix(trimmed, "- "), ":")
			val = strings.TrimSpace(val)
			if !ok || val == "" {
				t.Fatalf("unrecognized possible-value bullet under %s: %q", option, line)
			}
			values = append(values, val)
		}
	}
	slices.Sort(values)
	return values
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func countToken(argv []string, token string) int {
	n := 0
	for _, a := range argv {
		if a == token {
			n++
		}
	}
	return n
}
