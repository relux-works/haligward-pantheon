// Command haligward-pantheon exposes Haligward Pantheon's closed
// runtime-provider/v1 JSON CLI wire contract so external consumers (profile
// managers, supervised session hosts, seat tools) interact strictly across a
// versioned subprocess boundary without Go module coupling.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/relux-works/haligward-pantheon/pkg/agentic"
	claudedriver "github.com/relux-works/haligward-pantheon/pkg/agentic/systems/claude/sessiondriver"
	codexdriver "github.com/relux-works/haligward-pantheon/pkg/agentic/systems/codex/sessiondriver"
	"github.com/relux-works/haligward-pantheon/pkg/capabilitydrift"
	"github.com/relux-works/haligward-pantheon/pkg/harnessapi"
	"github.com/relux-works/haligward-pantheon/pkg/harnessregistry"
	"github.com/relux-works/haligward-pantheon/pkg/harnessvalue"
	"github.com/relux-works/haligward-pantheon/pkg/interactiverun"
	"github.com/relux-works/haligward-pantheon/pkg/launchspec"
	"github.com/relux-works/haligward-pantheon/pkg/runtimecatalog"
	"github.com/relux-works/haligward-pantheon/pkg/sessiondriver"
	"github.com/relux-works/haligward-pantheon/pkg/vendorplugin"
)

const (
	protocolVersion = "runtime-provider/v1"
	providerName    = "haligward-pantheon"
	maxInputBytes   = 256 * 1024
)

type apiError struct {
	Code    string `json:"code"`
	Subject string `json:"subject,omitempty"`
	Message string `json:"message"`
}

type errorEnvelope struct {
	Protocol string   `json:"protocol"`
	Error    apiError `json:"error"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		_, _ = fmt.Fprintln(stdout, "haligward-pantheon (runtime-provider/v1): capabilities | drift | home-plan | launch-compile | driver | version")
		return 0
	}
	switch args[0] {
	case "version", "--version":
		return writeJSON(stdout, map[string]any{
			"protocol": protocolVersion,
			"provider": providerName,
		})
	case "capabilities":
		return cmdCapabilities(args[1:], stdout)
	case "drift":
		return cmdDrift(args[1:], stdout)
	case "home-plan":
		return cmdHomePlan(args[1:], stdin, stdout)
	case "launch-compile":
		return cmdLaunchCompile(args[1:], stdin, stdout)
	case "driver":
		return cmdDriver(args[1:], stdin, stdout)
	default:
		return writeError(stdout, "unknown_subcommand", fmt.Sprintf("unknown subcommand %q", args[0]), 2)
	}
}

func writeJSON(w io.Writer, v any) int {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return 1
	}
	return 0
}

func writeError(w io.Writer, code, msg string, exitCode int) int {
	_ = writeJSON(w, errorEnvelope{
		Protocol: protocolVersion,
		Error:    apiError{Code: code, Message: msg},
	})
	return exitCode
}

func readInputJSON(inputFlag string, stdin io.Reader, dst any) error {
	var r io.Reader = stdin
	if inputFlag != "" && inputFlag != "-" {
		f, err := os.Open(inputFlag)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	raw, err := io.ReadAll(io.LimitReader(r, maxInputBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maxInputBytes {
		return errors.New("input_too_large")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return errors.New("empty_input")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("trailing_json_tokens")
	}
	return nil
}

type probeDTO struct {
	Executable  string            `json:"executable"`
	Arguments   []string          `json:"arguments,omitempty"`
	TimeoutMS   int64             `json:"timeout_ms"`
	Environment map[string]string `json:"environment,omitempty"`
}

type harnessCapabilityDTO struct {
	ID            string                         `json:"id"`
	SystemID      string                         `json:"system_id,omitempty"`
	APIVersion    uint16                         `json:"api_version"`
	Capabilities  []string                       `json:"capabilities"`
	Probe         *probeDTO                      `json:"probe,omitempty"`
	VersionWindow *capabilitydrift.VersionWindow `json:"version_window,omitempty"`
}

func capabilityName(c harnessapi.Capability) string {
	switch c {
	case harnessapi.ManagedHome:
		return "managed_home"
	case harnessapi.InstructionOutput:
		return "instruction_output"
	case harnessapi.SkillProjection:
		return "skill_projection"
	case harnessapi.NativeSkillDiscovery:
		return "native_skill_discovery"
	case harnessapi.MCPInspection:
		return "mcp_inspection"
	case harnessapi.NativeMCPWrite:
		return "native_mcp_write"
	case harnessapi.ProjectContextOutput:
		return "project_context_output"
	case harnessapi.HomeLease:
		return "home_lease"
	case harnessapi.CredentialMetadata:
		return "credential_metadata"
	case harnessapi.TrustObservation:
		return "trust_observation"
	case harnessapi.ReleaseProbing:
		return "release_probing"
	default:
		return fmt.Sprintf("unknown_%d", uint16(c))
	}
}

type modelDTO struct {
	Vendor        vendorplugin.VendorID `json:"vendor"`
	ID            vendorplugin.ModelID  `json:"id"`
	AliasOf       vendorplugin.ModelID  `json:"alias_of"`
	Systems       []agentic.SystemID    `json:"systems"`
	EffortSupport string                `json:"effort_support"`
	Vocabulary    []string              `json:"vocabulary"`
	ContextWindow int                   `json:"context_window"`
}

type runtimeDTO struct {
	ID     vendorplugin.RuntimeID `json:"id"`
	System agentic.SystemID       `json:"system"`
	Vendor vendorplugin.VendorID  `json:"vendor"`
	Models []modelDTO             `json:"models"`
}

type modelCatalogDTO struct {
	SchemaVersion       int                     `json:"schema_version"`
	EffortOrder         []string                `json:"effort_order"`
	Vendors             []vendorplugin.VendorID `json:"vendors"`
	CompiledModels      []modelDTO              `json:"compiled_models"`
	RuntimeDeclarations []runtimeDTO            `json:"runtime_declarations"`
}

func catalogModels(vendor vendorplugin.VendorID, models []vendorplugin.Model) []modelDTO {
	rows := make([]modelDTO, 0, len(models))
	for _, model := range models {
		rows = append(rows, modelDTO{
			Vendor: vendor, ID: model.ID, AliasOf: model.AliasOf, Systems: model.Systems,
			EffortSupport: model.Effort.Support.String(), Vocabulary: append([]string{}, model.Effort.Vocabulary...),
			ContextWindow: model.ContextWindowTokens,
		})
	}
	slices.SortFunc(rows, func(a, b modelDTO) int { return strings.Compare(string(a.ID), string(b.ID)) })
	return rows
}

// The registry returns vendors and runtime declarations in ID order. Only
// vendor-unresolved runtimes carry their own models (for example, Muse).
func compiledModelCatalog(reg *vendorplugin.Registry) modelCatalogDTO {
	catalog := modelCatalogDTO{
		SchemaVersion: 1, EffortOrder: vendorplugin.EffortOrder(), Vendors: reg.VendorIDs(),
		CompiledModels: []modelDTO{}, RuntimeDeclarations: []runtimeDTO{},
	}
	for _, id := range catalog.Vendors {
		if vendor, ok := reg.Lookup(id); ok {
			catalog.CompiledModels = append(catalog.CompiledModels, catalogModels(id, vendor.Models())...)
		}
	}
	for _, decl := range reg.RuntimeDeclarations() {
		catalog.RuntimeDeclarations = append(catalog.RuntimeDeclarations, runtimeDTO{
			ID: decl.ID, System: decl.System, Vendor: decl.Vendor, Models: catalogModels(decl.Vendor, decl.Models),
		})
	}
	return catalog
}

func cmdCapabilities(args []string, stdout io.Writer) int {
	fs := flag.NewFlagSet("capabilities", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	harnessFilter := fs.String("harness", "", "optional harness id or alias")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return writeError(stdout, "invalid_flags", "usage: capabilities [--harness <id>]", 2)
	}

	windows := map[string]capabilitydrift.VersionWindow{}
	for _, w := range capabilitydrift.SupportWindows() {
		windows[string(w.System)] = w
	}
	managedSpecs := harnessregistry.ManagedHomeSpecs()

	want := ""
	if strings.TrimSpace(*harnessFilter) != "" {
		want = string(harnessregistry.CanonicalID(harnessapi.ID(strings.TrimSpace(*harnessFilter))))
	}

	ids := harnessregistry.IDs()
	var harnesses []harnessCapabilityDTO
	found := false
	for _, id := range ids {
		if want != "" && string(id) != want {
			continue
		}
		adapter, err := harnessregistry.Lookup(id)
		if err != nil {
			continue
		}
		found = true
		capNames := []string{}
		for _, c := range adapter.Capabilities().Values() {
			capNames = append(capNames, capabilityName(c))
		}
		dto := harnessCapabilityDTO{
			ID:           string(id),
			APIVersion:   uint16(adapter.APIVersion()),
			Capabilities: capNames,
		}
		if sysID, err := harnessregistry.ResolveSystemID(id); err == nil {
			dto.SystemID = string(sysID)
			if w, ok := windows[string(sysID)]; ok {
				wc := w
				dto.VersionWindow = &wc
			}
		}
		if ps, err := harnessregistry.ProbePolicy(id); err == nil {
			dto.Probe = &probeDTO{
				Executable:  ps.ExecutableAlias(),
				Arguments:   ps.Arguments(),
				TimeoutMS:   ps.Timeout().Milliseconds(),
				Environment: ps.Environment(),
			}
		}
		harnesses = append(harnesses, dto)
	}

	filteredManaged := make([]harnessapi.ManagedHomeSpec, 0, len(managedSpecs))
	for _, ms := range managedSpecs {
		if want != "" && ms.ID != want && ms.Alias != strings.TrimSpace(*harnessFilter) {
			continue
		}
		found = true
		filteredManaged = append(filteredManaged, ms)
	}
	if want != "" && !found {
		return writeError(stdout, "unknown_harness", fmt.Sprintf("unknown harness %q", *harnessFilter), 1)
	}

	drivers := []sessiondriver.Descriptor{
		claudedriver.Descriptor(),
		codexdriver.Descriptor(),
	}
	return writeJSON(stdout, map[string]any{
		"protocol":           protocolVersion,
		"provider":           providerName,
		"default_id":         string(harnessregistry.DefaultID),
		"harnesses":          harnesses,
		"managed_home_specs": filteredManaged,
		"version_windows":    capabilitydrift.SupportWindows(),
		"session_drivers":    drivers,
		"model_catalog":      compiledModelCatalog(vendorplugin.Default),
	})
}

func cmdDrift(args []string, stdout io.Writer) int {
	fs := flag.NewFlagSet("drift", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	harnessFilter := fs.String("harness", "", "optional harness id or alias")
	strict := fs.Bool("strict", false, "exit non-zero if any drift error is reported")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return writeError(stdout, "invalid_flags", "usage: drift [--harness <id>] [--strict]", 2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var rep capabilitydrift.Report
	if strings.TrimSpace(*harnessFilter) != "" {
		hr := capabilitydrift.ProbeHarness(ctx, strings.TrimSpace(*harnessFilter), os.Environ())
		rep = capabilitydrift.Report{
			CheckedAt: time.Now().UTC().Format(time.RFC3339),
			Harnesses: []capabilitydrift.HarnessReport{hr},
		}
		for _, f := range hr.Findings {
			switch f.Severity {
			case capabilitydrift.SeverityError:
				rep.ErrorCount++
			case capabilitydrift.SeverityWarn:
				rep.WarnCount++
			}
		}
		rep.Healthy = rep.ErrorCount == 0
	} else {
		rep = capabilitydrift.ProbeAll(ctx, os.Environ())
	}
	code := writeJSON(stdout, map[string]any{
		"protocol": protocolVersion,
		"provider": providerName,
		"report":   rep,
	})
	if code != 0 {
		return code
	}
	if *strict && !rep.Healthy {
		return 1
	}
	return 0
}

type homePlanRequest struct {
	Harness     string `json:"harness"`
	Op          string `json:"op"`
	Scope       string `json:"scope,omitempty"`
	Form        string `json:"form,omitempty"`
	ProbeOutput *struct {
		Executable string `json:"executable"`
		ExitCode   int    `json:"exit_code"`
		Stdout     string `json:"stdout"`
		Stderr     string `json:"stderr"`
	} `json:"probe_output,omitempty"`
}

func cmdHomePlan(args []string, stdin io.Reader, stdout io.Writer) int {
	fs := flag.NewFlagSet("home-plan", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	inputPath := fs.String("input", "-", "JSON input file or - for stdin")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return writeError(stdout, "invalid_flags", "usage: home-plan [--input <file|->]", 2)
	}
	var req homePlanRequest
	if err := readInputJSON(*inputPath, stdin, &req); err != nil {
		return writeError(stdout, "invalid_request", err.Error(), 2)
	}
	canonical := harnessregistry.CanonicalID(harnessapi.ID(strings.TrimSpace(req.Harness)))
	op := strings.TrimSpace(req.Op)
	if op == "" {
		op = "managed_spec"
	}

	if op == "managed_spec" {
		for _, ms := range harnessregistry.ManagedHomeSpecs() {
			if ms.ID == string(canonical) || (ms.Alias != "" && ms.Alias == strings.TrimSpace(req.Harness)) {
				return writeJSON(stdout, map[string]any{
					"protocol": protocolVersion,
					"harness":  ms.ID,
					"op":       op,
					"result":   ms,
				})
			}
		}
		return writeError(stdout, "unknown_managed_spec", fmt.Sprintf("no managed-home spec for %q", req.Harness), 1)
	}

	adapter, err := harnessregistry.Lookup(canonical)
	if err != nil {
		return writeError(stdout, refusalCode(err, "unknown_harness"), err.Error(), 1)
	}
	hctx := harnessapi.Context{}
	scope := harnessapi.UserScope
	if req.Scope == string(harnessapi.ProjectScope) {
		scope = harnessapi.ProjectScope
	} else if req.Scope != "" && req.Scope != string(harnessapi.UserScope) {
		return writeError(stdout, "harness_scope_unsupported", "scope must be user or project", 1)
	}
	form := harnessapi.Monolithic
	if req.Form == string(harnessapi.Referenced) {
		form = harnessapi.Referenced
	} else if req.Form != "" && req.Form != string(harnessapi.Monolithic) {
		return writeError(stdout, "environment_form_unsupported", "form must be monolithic or referenced", 1)
	}

	switch op {
	case "release_probe":
		ps, err := adapter.ReleaseProbe(hctx)
		if err != nil {
			return writeError(stdout, refusalCode(err, "probe_failed"), err.Error(), 1)
		}
		return writeJSON(stdout, map[string]any{
			"protocol": protocolVersion,
			"harness":  string(canonical),
			"op":       op,
			"result": probeDTO{
				Executable:  ps.ExecutableAlias(),
				Arguments:   ps.Arguments(),
				TimeoutMS:   ps.Timeout().Milliseconds(),
				Environment: ps.Environment(),
			},
		})
	case "parse_release_probe":
		if req.ProbeOutput == nil {
			return writeError(stdout, "invalid_request", "probe_output is required for parse_release_probe", 2)
		}
		po, err := harnessapi.NewProbeOutput([]byte(req.ProbeOutput.Stdout), []byte(req.ProbeOutput.Stderr), req.ProbeOutput.ExitCode)
		if err != nil {
			return writeError(stdout, refusalCode(err, "invalid_probe_output"), err.Error(), 1)
		}
		vr, err := adapter.ParseReleaseProbe(hctx, po)
		if err != nil {
			return writeError(stdout, refusalCode(err, "parse_release_failed"), err.Error(), 1)
		}
		return writeJSON(stdout, map[string]any{
			"protocol": protocolVersion,
			"harness":  string(canonical),
			"op":       op,
			"result": map[string]any{
				"version": vr.Version(),
			},
		})
	case "skills":
		sd, err := adapter.Skills(hctx, scope)
		if err != nil {
			return writeError(stdout, refusalCode(err, "skills_unsupported"), err.Error(), 1)
		}
		return writeJSON(stdout, map[string]any{
			"protocol": protocolVersion,
			"harness":  string(canonical),
			"op":       op,
			"result": map[string]any{
				"paths":            relPathStrings(sd.Paths().Paths()),
				"ignores":          relPathStrings(sd.IgnorePaths().Paths()),
				"scope":            string(sd.Scope()),
				"native_discovery": sd.NativeDiscovery(),
				"mirror":           sd.Mirror(),
			},
		})
	case "mcp":
		mc, err := adapter.MCP(hctx, scope)
		if err != nil {
			return writeError(stdout, refusalCode(err, "mcp_unsupported"), err.Error(), 1)
		}
		return writeJSON(stdout, map[string]any{
			"protocol": protocolVersion,
			"harness":  string(canonical),
			"op":       op,
			"result": map[string]any{
				"paths":          relPathStrings(mc.Paths().Paths()),
				"format":         string(mc.Format()),
				"inspect":        mc.Inspect(),
				"write":          mc.Write(),
				"requires_trust": mc.RequiresTrust(),
			},
		})
	case "home":
		hl, err := adapter.Home(hctx)
		if err != nil {
			return writeError(stdout, refusalCode(err, "home_unsupported"), err.Error(), 1)
		}
		return writeJSON(stdout, map[string]any{
			"protocol": protocolVersion,
			"harness":  string(canonical),
			"op":       op,
			"result": map[string]any{
				"environment":   hl.EnvironmentVariable(),
				"paths":         relPathStrings(hl.Roots().Paths()),
				"parent_valued": hl.ParentValued(),
			},
		})
	case "instructions":
		is, err := adapter.Instructions(hctx, form)
		if err != nil {
			return writeError(stdout, refusalCode(err, "instructions_unsupported"), err.Error(), 1)
		}
		return writeJSON(stdout, map[string]any{
			"protocol": protocolVersion,
			"harness":  string(canonical),
			"op":       op,
			"result": map[string]any{
				"paths": relPathStrings(is.Paths().Paths()),
				"form":  string(is.Form()),
			},
		})
	default:
		return writeError(stdout, "unsupported_op", fmt.Sprintf("unsupported home-plan op %q", op), 2)
	}
}

func relPathStrings(paths []harnessvalue.RelativePath) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		out = append(out, p.String())
	}
	return out
}

type launchCompileRequest struct {
	Spec           *launchspec.LaunchSpec      `json:"spec,omitempty"`
	Runtime        *launchspec.RuntimeSnapshot `json:"runtime,omitempty"`
	EnvID          string                      `json:"env_id,omitempty"`
	Home           string                      `json:"home,omitempty"`
	WorkDir        string                      `json:"work_dir,omitempty"`
	FallbackCwd    string                      `json:"fallback_cwd,omitempty"`
	Model          string                      `json:"model,omitempty"`
	Effort         string                      `json:"effort,omitempty"`
	PermissionMode string                      `json:"permission_mode,omitempty"`
	Continue       bool                        `json:"continue,omitempty"`
	ResumeID       string                      `json:"resume_id,omitempty"`
	NativeArgs     []string                    `json:"native_args,omitempty"`
	Context        *agentic.CuratorContext     `json:"context,omitempty"`
	Env            []string                    `json:"env,omitempty"`
	ToolRelease    string                      `json:"tool_release,omitempty"`
	BannerMode     string                      `json:"banner_mode,omitempty"`
}

func cmdLaunchCompile(args []string, stdin io.Reader, stdout io.Writer) int {
	fs := flag.NewFlagSet("launch-compile", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	inputPath := fs.String("input", "-", "JSON input file or - for stdin")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return writeError(stdout, "invalid_flags", "usage: launch-compile [--input <file|->]", 2)
	}
	var req launchCompileRequest
	if err := readInputJSON(*inputPath, stdin, &req); err != nil {
		return writeError(stdout, "invalid_request", err.Error(), 2)
	}
	// Never fall back to os.Environ(): callers omitting or passing an empty
	// req.Env MUST NOT receive arbitrary parent host secrets in compiled env.
	// Use strictly a minimal non-secret allowlist (PATH/HOME/USER) for binary
	// lookup when req.Env is omitted or empty.
	explicitEmptyEnv := req.Env != nil && len(req.Env) == 0
	env := req.Env
	if len(env) == 0 {
		env = minimalLaunchLookupEnv()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var res interactiverun.Result
	var err error
	banner := ""
	if req.Spec != nil {
		if req.Continue && strings.TrimSpace(req.ResumeID) != "" {
			return writeError(stdout, "invalid_request", "cannot combine continue and resume_id", 2)
		}
		spec := *req.Spec
		if req.Continue {
			spec.Resume = launchspec.ResumeLast
		} else if rid := strings.TrimSpace(req.ResumeID); rid != "" {
			spec.Resume = rid
		}
		res, err = launchspec.Compile(ctx, spec, req.Runtime, launchspec.CompileOptions{
			Home:        req.Home,
			FallbackCwd: req.FallbackCwd,
			Context:     req.Context,
			Env:         env,
			NativeArgs:  req.NativeArgs,
			ToolRelease: req.ToolRelease,
		})
		if err == nil {
			banner = launchspec.FormatBanner(spec, req.Runtime, req.BannerMode)
		}
	} else {
		res, err = interactiverun.Build(ctx, interactiverun.Request{
			EnvID:          req.EnvID,
			Home:           req.Home,
			WorkDir:        req.WorkDir,
			Model:          req.Model,
			Effort:         req.Effort,
			PermissionMode: agentic.PermissionMode(req.PermissionMode),
			Continue:       req.Continue,
			ResumeID:       req.ResumeID,
			NativeArgs:     req.NativeArgs,
			Context:        req.Context,
			Env:            env,
			ToolRelease:    req.ToolRelease,
		})
	}
	if err != nil {
		var refusal *runtimecatalog.Refusal
		if errors.As(err, &refusal) {
			code := "catalog_" + string(refusal.Kind)
			if refusal.Kind == runtimecatalog.RefusalConflicting && refusal.Subject == "legacy_curator_catalog_present" {
				code = refusal.Subject
			}
			_ = writeJSON(stdout, errorEnvelope{Protocol: protocolVersion, Error: apiError{
				Code: code, Subject: refusal.Subject, Message: refusal.Error(),
			}})
			return 1
		}
		return writeError(stdout, launchErrorCode(err), err.Error(), 1)
	}
	outEnv := res.Env
	outOverlay := res.EnvOverlay
	if explicitEmptyEnv {
		outOverlay = stripUnrequestedLookupKeys(res.EnvOverlay, req.Context)
		outEnv = sortedOverlayEnv(outOverlay)
	}
	return writeJSON(stdout, map[string]any{
		"protocol":        protocolVersion,
		"provider":        providerName,
		"system":          string(res.System),
		"binary":          res.Binary,
		"argv":            res.Argv,
		"env":             outEnv,
		"env_overlay":     outOverlay,
		"home":            res.Home,
		"tool_release":    res.ToolRelease,
		"permission_mode": string(res.PermissionMode),
		"banner":          banner,
	})
}

var launchLookupAllowlist = []string{"PATH", "HOME", "USER"}

func minimalLaunchLookupEnv() []string {
	out := make([]string, 0, len(launchLookupAllowlist))
	for _, k := range launchLookupAllowlist {
		if v, ok := os.LookupEnv(k); ok {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func stripUnrequestedLookupKeys(overlay map[string]string, frag *agentic.CuratorContext) map[string]string {
	cleaned := make(map[string]string, len(overlay))
	for k, v := range overlay {
		if slices.Contains(launchLookupAllowlist, k) {
			if frag == nil || frag.Env == nil {
				continue
			}
			if _, declared := frag.Env[k]; !declared {
				continue
			}
		}
		cleaned[k] = v
	}
	return cleaned
}

func sortedOverlayEnv(overlay map[string]string) []string {
	if len(overlay) == 0 {
		return []string{}
	}
	keys := make([]string, 0, len(overlay))
	for k := range overlay {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+overlay[k])
	}
	return out
}

func refusalCode(err error, fallback string) string {
	var r harnessapi.Refusal
	if errors.As(err, &r) && r.Code() != "" {
		return r.Code()
	}
	return fallback
}

func launchErrorCode(err error) string {
	switch {
	case errors.Is(err, interactiverun.ErrPermissionLocked):
		return "permission_locked"
	case errors.Is(err, agentic.ErrPermissionModeUnverifiedRelease):
		return "permission_mode_unverified_release"
	case errors.Is(err, agentic.ErrToolReleaseUndetected):
		return "tool_release_undetected"
	case errors.Is(err, agentic.ErrUnknownSystem):
		return "unknown_system"
	case errors.Is(err, agentic.ErrEffortNotTransportable):
		return "effort_not_transportable"
	case errors.Is(err, agentic.ErrEffortMissing):
		return "effort_missing"
	case errors.Is(err, vendorplugin.ErrEffortNotInVocabulary):
		return "effort_not_in_vocabulary"
	case errors.Is(err, launchspec.ErrInvalidSpec):
		return "invalid_launch_spec"
	case errors.Is(err, launchspec.ErrInvalidSeat):
		return "invalid_seat"
	default:
		return "launch_compile_failed"
	}
}
