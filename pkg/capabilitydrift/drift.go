// Package capabilitydrift implements Haligward Pantheon's sliding CLI
// version-support window policy ([current-2 .. current] minors; clean cutover
// on major bump) and lightweight capability-drift diagnostics against live
// installed harness binaries.
//
// Expected CLI flags and subcommands are derived dynamically from the Pantheon
// system plugins themselves so this package carries zero duplicated flag
// spellings or hardcoded plugin ID strings.
package capabilitydrift

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/relux-works/haligward-pantheon/internal/releasegrammar"
	"github.com/relux-works/haligward-pantheon/pkg/agentic"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/agy"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/claude"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/codex"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/kimi"
)

const defaultProbeTimeout = 5 * time.Second

// Severity classifies a capability-drift finding.
type Severity string

const (
	SeverityOK    Severity = "ok"
	SeverityWarn  Severity = "warn"
	SeverityError Severity = "error"
)

// VersionWindow defines a harness's sliding [current-2 .. current] minor
// support window and major-version cutover boundary (HW-VER-001).
type VersionWindow struct {
	System              agentic.SystemID `json:"system"`
	CurrentRelease      string           `json:"current_release"`
	MinWindowRelease    string           `json:"min_window_release"`
	FeatureFloorRelease string           `json:"feature_floor_release"`
	MaxReleaseExclusive string           `json:"max_release_exclusive"`
}

// DriftFinding describes a specific version, flag, subcommand, or schema drift.
type DriftFinding struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Detail   string   `json:"detail"`
	Hint     string   `json:"hint,omitempty"`
}

// HarnessReport records the capability-drift probe outcome for one harness CLI.
type HarnessReport struct {
	System          agentic.SystemID `json:"system"`
	Installed       bool             `json:"installed"`
	Binary          string           `json:"binary,omitempty"`
	DetectedRelease string           `json:"detected_release,omitempty"`
	Window          VersionWindow    `json:"window"`
	Status          Severity         `json:"status"`
	CheckedFlags    []string         `json:"checked_flags,omitempty"`
	CheckedSubcmds  []string         `json:"checked_subcommands,omitempty"`
	MissingFlags    []string         `json:"missing_flags,omitempty"`
	Findings        []DriftFinding   `json:"findings"`
}

// Report aggregates capability-drift checks across one or more harnesses.
type Report struct {
	CheckedAt  string          `json:"checked_at"`
	Healthy    bool            `json:"healthy"`
	ErrorCount int             `json:"error_count"`
	WarnCount  int             `json:"warn_count"`
	Harnesses  []HarnessReport `json:"harnesses"`
}

// SupportWindows returns the normative sliding support windows for all
// interactive Pantheon harnesses (sorted by SystemID).
func SupportWindows() []VersionWindow {
	return []VersionWindow{
		{
			System:              agy.New().ID(),
			CurrentRelease:      "1.5.21",
			MinWindowRelease:    "1.5.16",
			FeatureFloorRelease: "1.5.16",
			MaxReleaseExclusive: "2.0.0",
		},
		{
			System:              claude.New().ID(),
			CurrentRelease:      "2.1.333",
			MinWindowRelease:    "2.1.312",
			FeatureFloorRelease: "2.1.312",
			MaxReleaseExclusive: "3.0.0",
		},
		{
			System:              codex.New().ID(),
			CurrentRelease:      "0.174.0",
			MinWindowRelease:    "0.172.0",
			FeatureFloorRelease: "0.163.0",
			MaxReleaseExclusive: "1.0.0",
		},
		{
			System:              kimi.New().ID(),
			CurrentRelease:      "2.8.1",
			MinWindowRelease:    "2.6.3",
			FeatureFloorRelease: "2.6.3",
			MaxReleaseExclusive: "3.0.0",
		},
	}
}

// WindowFor returns the sliding VersionWindow for envID (accepting aliases or
// canonical SystemIDs).
func WindowFor(envID string) (VersionWindow, bool) {
	canonical := agentic.SystemID(agentic.CanonicalSystemID(strings.TrimSpace(envID)))
	for _, w := range SupportWindows() {
		if w.System == canonical {
			return w, true
		}
	}
	return VersionWindow{}, false
}

// EvaluateRelease classifies detectedRelease against w under the sliding
// [current-2 .. current] minor policy + clean major-bump cutover rule.
//
// Pantheon separates window-mode launch admissibility ([feature_floor, next_major),
// e.g. Codex [0.163.0, 1.0.0) and Claude [2.1.312, 3.0.0)) from exact-release
// qualification (<= current_release). Same-major releases newer than
// current_release remain runnable in window mode while live --help/schema
// probes pass, but emit an explicit unverified_newer_minor warning so
// unqualified newer minors are visibly surfaced rather than silently green.
func EvaluateRelease(w VersionWindow, detectedRelease string) []DriftFinding {
	rel := strings.TrimSpace(detectedRelease)
	if rel == "" {
		return []DriftFinding{{
			Code:     "release_undetected",
			Severity: SeverityError,
			Detail:   fmt.Sprintf("%s CLI did not report a valid semver triple", w.System),
			Hint:     "verify the installed binary responds cleanly to --version",
		}}
	}
	detMaj, _, _, ok := parseTriple(rel)
	curMaj, _, _, curOK := parseTriple(w.CurrentRelease)
	if !ok || !curOK {
		return []DriftFinding{{
			Code:     "release_unparseable",
			Severity: SeverityError,
			Detail:   fmt.Sprintf("%s reported unparseable release %q", w.System, rel),
		}}
	}
	if detMaj != curMaj {
		return []DriftFinding{{
			Code:     "major_version_cutover",
			Severity: SeverityError,
			Detail:   fmt.Sprintf("%s %s crosses major boundary (supported major %d.x: >=%s, <%s)", w.System, rel, curMaj, w.FeatureFloorRelease, w.MaxReleaseExclusive),
			Hint:     fmt.Sprintf("upgrade Pantheon adapter for %s major %d or install a %d.x CLI", w.System, detMaj, curMaj),
		}}
	}
	if cmp, ok := releasegrammar.CompareReleaseTriple(rel, w.FeatureFloorRelease); ok && cmp < 0 {
		return []DriftFinding{{
			Code:     "below_feature_floor",
			Severity: SeverityError,
			Detail:   fmt.Sprintf("%s %s is below minimum verified feature floor %s", w.System, rel, w.FeatureFloorRelease),
			Hint:     fmt.Sprintf("upgrade %s CLI to >=%s (current verified: %s)", w.System, w.MinWindowRelease, w.CurrentRelease),
		}}
	}
	if cmp, ok := releasegrammar.CompareReleaseTriple(rel, w.MinWindowRelease); ok && cmp < 0 {
		return []DriftFinding{{
			Code:     "out_of_sliding_window",
			Severity: SeverityWarn,
			Detail:   fmt.Sprintf("%s %s is outside sliding [current-2..current] window [%s .. %s]", w.System, rel, w.MinWindowRelease, w.CurrentRelease),
			Hint:     fmt.Sprintf("upgrade %s CLI toward %s", w.System, w.CurrentRelease),
		}}
	}
	if cmp, ok := releasegrammar.CompareReleaseTriple(rel, w.CurrentRelease); ok && cmp > 0 {
		return []DriftFinding{{
			Code:     "unverified_newer_minor",
			Severity: SeverityWarn,
			Detail:   fmt.Sprintf("%s %s is newer than qualified current_release %s (window-mode ceiling <%s; flags probed dynamically)", w.System, rel, w.CurrentRelease, w.MaxReleaseExclusive),
			Hint:     fmt.Sprintf("qualify %s %s and bump current_release in Pantheon capabilitydrift", w.System, rel),
		}}
	}
	return nil
}

// ProbeAll checks capability drift across all interactive Pantheon harnesses
// present on env's PATH. Missing binaries are reported as installed=false (ok).
func ProbeAll(ctx context.Context, env []string) Report {
	if ctx == nil {
		ctx = context.Background()
	}
	rep := Report{
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
		Healthy:   true,
		Harnesses: []HarnessReport{},
	}
	for _, w := range SupportWindows() {
		hr := ProbeHarness(ctx, string(w.System), env)
		rep.Harnesses = append(rep.Harnesses, hr)
		for _, f := range hr.Findings {
			switch f.Severity {
			case SeverityError:
				rep.ErrorCount++
			case SeverityWarn:
				rep.WarnCount++
			}
		}
	}
	rep.Healthy = rep.ErrorCount == 0
	return rep
}

// ProbeHarness probes one harness CLI for version window compliance, required
// flag/subcommand presence in --help, and bundled model schema integrity.
func ProbeHarness(ctx context.Context, envID string, env []string) HarnessReport {
	if ctx == nil {
		ctx = context.Background()
	}
	w, ok := WindowFor(envID)
	if !ok {
		return HarnessReport{
			System: agentic.SystemID(agentic.CanonicalSystemID(strings.TrimSpace(envID))),
			Status: SeverityError,
			Findings: []DriftFinding{{
				Code:     "unknown_harness",
				Severity: SeverityError,
				Detail:   fmt.Sprintf("no capability-drift baseline registered for %q", envID),
			}},
		}
	}
	hr := HarnessReport{
		System:   w.System,
		Window:   w,
		Status:   SeverityOK,
		Findings: []DriftFinding{},
	}

	sys, binPath, release, installed, probeErr := resolveAndProbeSystem(ctx, w.System, env)
	if !installed {
		return hr
	}
	hr.Installed = true
	hr.Binary = binPath
	hr.DetectedRelease = release
	if probeErr != nil {
		hr.Findings = append(hr.Findings, DriftFinding{
			Code:     "release_probe_failed",
			Severity: SeverityError,
			Detail:   fmt.Sprintf("%s binary %s failed version probe: %v", w.System, binPath, probeErr),
			Hint:     "verify the CLI binary is executable and supports --version",
		})
		hr.Status = SeverityError
		return hr
	}

	hr.Findings = append(hr.Findings, EvaluateRelease(w, release)...)

	// Derive expected flags/subcommands directly from the Pantheon plugin.
	rootFlags, subcmdFlags := extractExpectedContract(sys, release)
	if len(rootFlags) > 0 || len(subcmdFlags) > 0 {
		helpText, helpErr := runCommandOutput(ctx, binPath, []string{"--help"}, env)
		if helpErr != nil {
			hr.Findings = append(hr.Findings, DriftFinding{
				Code:     "help_probe_failed",
				Severity: SeverityError,
				Detail:   fmt.Sprintf("%s %s failed --help probe: %v", w.System, release, helpErr),
			})
		} else {
			for _, fl := range rootFlags {
				hr.CheckedFlags = append(hr.CheckedFlags, fl)
				if !helpMentionsFlag(helpText, fl) {
					hr.MissingFlags = append(hr.MissingFlags, fl)
					hr.Findings = append(hr.Findings, DriftFinding{
						Code:     "capability_drift_missing_flag",
						Severity: SeverityError,
						Detail:   fmt.Sprintf("%s %s --help does not declare required flag %q", w.System, release, fl),
						Hint:     fmt.Sprintf("inspect `%s --help` and update Pantheon %s adapter for release %s", binPath, w.System, release),
					})
				}
			}
			for subcmd, sflags := range subcmdFlags {
				hr.CheckedSubcmds = append(hr.CheckedSubcmds, subcmd)
				if !helpMentionsWord(helpText, subcmd) {
					hr.MissingFlags = append(hr.MissingFlags, subcmd)
					hr.Findings = append(hr.Findings, DriftFinding{
						Code:     "capability_drift_missing_subcommand",
						Severity: SeverityError,
						Detail:   fmt.Sprintf("%s %s --help does not declare required subcommand %q", w.System, release, subcmd),
						Hint:     fmt.Sprintf("inspect `%s --help` and update Pantheon %s adapter for release %s", binPath, w.System, release),
					})
					continue
				}
				subHelp, subErr := runCommandOutput(ctx, binPath, []string{subcmd, "--help"}, env)
				if subErr != nil {
					hr.Findings = append(hr.Findings, DriftFinding{
						Code:     "help_probe_failed",
						Severity: SeverityError,
						Detail:   fmt.Sprintf("%s %s failed `%s --help`: %v", w.System, release, subcmd, subErr),
					})
					continue
				}
				for _, fl := range sflags {
					token := subcmd + " " + fl
					hr.CheckedFlags = append(hr.CheckedFlags, token)
					if !helpMentionsFlag(subHelp, fl) {
						hr.MissingFlags = append(hr.MissingFlags, token)
						hr.Findings = append(hr.Findings, DriftFinding{
							Code:     "capability_drift_missing_flag",
							Severity: SeverityError,
							Detail:   fmt.Sprintf("%s %s `%s --help` does not declare required flag %q", w.System, release, subcmd, fl),
							Hint:     fmt.Sprintf("inspect `%s %s --help` and update Pantheon %s adapter for release %s", binPath, subcmd, w.System, release),
						})
					}
				}
			}
		}
	}

	// For Codex, also probe bundled models schema (`debug models --bundled`).
	if _, isCodex := sys.(*codex.System); isCodex {
		if schemaErr := probeCodexBundledModels(ctx, binPath, release, env); schemaErr != nil {
			hr.Findings = append(hr.Findings, DriftFinding{
				Code:     "capability_drift_schema",
				Severity: SeverityWarn,
				Detail:   schemaErr.Error(),
				Hint:     fmt.Sprintf("inspect `%s debug models --bundled` and update Pantheon codex model schema for %s", binPath, release),
			})
		}
	}

	slices.Sort(hr.CheckedFlags)
	slices.Sort(hr.CheckedSubcmds)
	slices.Sort(hr.MissingFlags)
	for _, f := range hr.Findings {
		if f.Severity == SeverityError {
			hr.Status = SeverityError
			break
		}
		if f.Severity == SeverityWarn {
			hr.Status = SeverityWarn
		}
	}
	return hr
}

// EnrichReleaseError appends explicit sliding-window/capability-drift guidance
// when a launch fails due to an unverified or undetected tool release.
func EnrichReleaseError(envID, detectedRelease string, err error) error {
	if err == nil {
		return nil
	}
	if !errors.Is(err, agentic.ErrPermissionModeUnverifiedRelease) && !errors.Is(err, agentic.ErrToolReleaseUndetected) {
		return err
	}
	w, ok := WindowFor(envID)
	if !ok {
		return err
	}
	if detectedRelease != "" {
		return fmt.Errorf("%w (detected %s %s; supported window [%s .. %s], major cutover <%s; run `haligward doctor` for full drift diagnostics)",
			err, w.System, detectedRelease, w.MinWindowRelease, w.CurrentRelease, w.MaxReleaseExclusive)
	}
	return fmt.Errorf("%w (supported %s window [%s .. %s], major cutover <%s; run `haligward doctor` for full drift diagnostics)",
		err, w.System, w.MinWindowRelease, w.CurrentRelease, w.MaxReleaseExclusive)
}

// RenderReport formats a concise human-readable capability-drift report.
func RenderReport(rep Report) string {
	var b strings.Builder
	state := "OK"
	if rep.ErrorCount > 0 {
		state = "DRIFT"
	} else if rep.WarnCount > 0 {
		state = "WARN"
	}
	fmt.Fprintf(&b, "Pantheon CLI Capability Doctor: %s (errors=%d warnings=%d)\n", state, rep.ErrorCount, rep.WarnCount)
	for _, hr := range rep.Harnesses {
		if !hr.Installed {
			fmt.Fprintf(&b, "  [SKIP] %-12s not installed on PATH (window [%s..%s], <%s)\n",
				hr.System, hr.Window.MinWindowRelease, hr.Window.CurrentRelease, hr.Window.MaxReleaseExclusive)
			continue
		}
		tag := strings.ToUpper(string(hr.Status))
		fmt.Fprintf(&b, "  [%s] %-12s release=%s binary=%s flags_checked=%d (window [%s..%s], <%s)\n",
			tag, hr.System, hr.DetectedRelease, hr.Binary, len(hr.CheckedFlags),
			hr.Window.MinWindowRelease, hr.Window.CurrentRelease, hr.Window.MaxReleaseExclusive)
		for _, f := range hr.Findings {
			fmt.Fprintf(&b, "         [%s] %s: %s\n", strings.ToUpper(string(f.Severity)), f.Code, f.Detail)
			if f.Hint != "" {
				fmt.Fprintf(&b, "           hint: %s\n", f.Hint)
			}
		}
	}
	return b.String()
}

func resolveAndProbeSystem(ctx context.Context, id agentic.SystemID, env []string) (agentic.System, string, string, bool, error) {
	if id == agy.New().ID() {
		rt, err := agy.ProbeRuntime(ctx, env)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "executable file not found") || strings.Contains(strings.ToLower(err.Error()), "not found") {
				return agy.New(), "", "", false, nil
			}
			return agy.New(), "", "", true, err
		}
		return agy.NewWithRuntime(rt), rt.Executable, rt.Version, true, nil
	}
	var sys agentic.System
	switch id {
	case claude.New().ID():
		sys = claude.New()
	case codex.New().ID():
		sys = codex.New()
	case kimi.New().ID():
		sys = kimi.New()
	default:
		return nil, "", "", false, nil
	}
	binPath, err := sys.ResolveBinary(agentic.LaunchRequest{Env: env})
	if err != nil {
		return sys, "", "", false, nil
	}
	rel, perr := agentic.ProbeToolRelease(ctx, sys, env)
	return sys, binPath, rel, true, perr
}

func extractExpectedContract(sys agentic.System, release string) (rootFlags []string, subcmdFlags map[string][]string) {
	subcmdFlags = map[string][]string{}
	rootSet := map[string]bool{}
	caps := sys.Capabilities()
	effort := ""
	if caps.EffortTransport == agentic.EffortTransportArgv {
		effort = "high"
	}
	base := agentic.LaunchRequest{
		System:         sys.ID(),
		Model:          agentic.Model{ID: "probe-model"},
		Effort:         effort,
		WorkDir:        "/probe/work",
		PermissionMode: agentic.PermissionModeYolo,
		ToolRelease:    release,
	}
	// If release failed capability lookup (e.g. major bump), fall back to
	// native mode so we still inspect base flags without panicking.
	probeReqs := []agentic.LaunchRequest{
		func() agentic.LaunchRequest {
			r := base
			r.InteractiveSession = agentic.InteractiveSession{Continue: true}
			return r
		}(),
		func() agentic.LaunchRequest {
			r := base
			r.InteractiveSession = agentic.InteractiveSession{ResumeID: "probe-session"}
			return r
		}(),
	}
	for _, r := range probeReqs {
		argv, err := sys.Argv(r, agentic.LaunchModeInteractive)
		if err != nil {
			r.PermissionMode = agentic.PermissionModeNative
			argv, err = sys.Argv(r, agentic.LaunchModeInteractive)
			if err != nil {
				continue
			}
		}
		collectFlagsFromArgv(argv, rootSet, subcmdFlags)
	}
	for fl := range rootSet {
		rootFlags = append(rootFlags, fl)
	}
	slices.Sort(rootFlags)
	for sub := range subcmdFlags {
		slices.Sort(subcmdFlags[sub])
		subcmdFlags[sub] = slices.Compact(subcmdFlags[sub])
	}
	return rootFlags, subcmdFlags
}

func collectFlagsFromArgv(argv []string, rootSet map[string]bool, subcmdFlags map[string][]string) {
	activeSubcmd := ""
	skipNext := false
	for _, tok := range argv {
		if skipNext {
			skipNext = false
			continue
		}
		if strings.HasPrefix(tok, "-") {
			name, _, hasEq := strings.Cut(tok, "=")
			if activeSubcmd != "" {
				subcmdFlags[activeSubcmd] = append(subcmdFlags[activeSubcmd], name)
			} else {
				rootSet[name] = true
			}
			// Value-taking flags are followed by a probe literal value.
			if !hasEq && isProbeValueFlagNext(argv, tok) {
				skipNext = true
			}
			continue
		}
		// Non-flag token after flags that isn't a probe placeholder is a subcommand (e.g. "resume").
		if tok != "probe-model" && tok != "probe-session" && tok != "high" && !strings.HasPrefix(tok, "/probe") && !strings.Contains(tok, "=") {
			activeSubcmd = tok
			if _, exists := subcmdFlags[activeSubcmd]; !exists {
				subcmdFlags[activeSubcmd] = nil
			}
		}
	}
}

func isProbeValueFlagNext(argv []string, flagTok string) bool {
	for i := 0; i < len(argv)-1; i++ {
		if argv[i] == flagTok {
			next := argv[i+1]
			if next == "probe-model" || next == "probe-session" || next == "high" || strings.HasPrefix(next, "/probe") || strings.Contains(next, "=") {
				return true
			}
		}
	}
	return false
}

func probeCodexBundledModels(ctx context.Context, binary, release string, env []string) error {
	out, err := runCommandOutput(ctx, binary, []string{"debug", "models", "--bundled"}, env)
	if err != nil {
		return fmt.Errorf("codex %s `debug models --bundled` probe failed: %v", release, err)
	}
	var payload struct {
		Models []struct {
			Slug                     string `json:"slug"`
			SupportedReasoningLevels []struct {
				Effort string `json:"effort"`
			} `json:"supported_reasoning_levels"`
		} `json:"models"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		return fmt.Errorf("codex %s bundled models JSON schema drift: %v", release, err)
	}
	if len(payload.Models) == 0 {
		return fmt.Errorf("codex %s bundled models schema drift: empty models array", release)
	}
	for i, m := range payload.Models {
		if strings.TrimSpace(m.Slug) == "" {
			return fmt.Errorf("codex %s bundled models schema drift: models[%d] missing slug", release, i)
		}
	}
	return nil
}

func runCommandOutput(ctx context.Context, binary string, args, env []string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, defaultProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, binary, args...) // #nosec G204 -- read-only --help / debug schema probe on resolved CLI binary
	if len(env) > 0 {
		cmd.Env = env
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		return buf.String(), err
	}
	return buf.String(), nil
}

func helpMentionsFlag(helpText, flag string) bool {
	if strings.Contains(helpText, flag) {
		return true
	}
	// Accept underscore/hyphen equivalence (e.g. --gemini_dir vs --gemini-dir).
	alt := strings.ReplaceAll(flag, "_", "-")
	if alt != flag && strings.Contains(helpText, alt) {
		return true
	}
	return false
}

func helpMentionsWord(helpText, word string) bool {
	for _, line := range strings.Split(helpText, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[0] == word {
			return true
		}
	}
	return false
}

func parseTriple(raw string) (int, int, int, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	maj, err1 := strconv.Atoi(parts[0])
	min, err2 := strconv.Atoi(parts[1])
	pat, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil || maj < 0 || min < 0 || pat < 0 {
		return 0, 0, 0, false
	}
	return maj, min, pat, true
}
