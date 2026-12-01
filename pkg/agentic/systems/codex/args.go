package codex

import (
	"fmt"
	"slices"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
	"github.com/relux-works/haligward-pantheon/pkg/agentic"
)

// Render is the gateway policy's canonical contribution through the canonical
// Codex argv construction file. Caller-supplied arbitrary TOML is never input.
func (g gatewayPolicy) Render(b agentic.CodexGatewayBinding, original []string) ([]string, error) {
	r := g.request
	r.CodexGateway = &b
	if args, err := Args(r, g.mode); err != nil {
		return nil, agentic.RefuseCodexGateway(agentic.CodexGatewayBindingNotCanonical)
	} else {
		ownedArgs := gatewayOwnedArgs
		if b.SupportsStandaloneWebSearch {
			ownedArgs += 2 // one additional -c key/value pair
		}
		if len(args) < ownedArgs || !slices.Equal(args[ownedArgs:], original) {
			return nil, agentic.RefuseCodexGateway(agentic.CodexGatewayBindingNotCanonical)
		}
		// Codex lets a later override win, so the owned switches hold only
		// while nothing after the owned prefix sets what they set.
		if selectsOwnedSetting(args[ownedArgs:]) {
			return nil, agentic.RefuseCodexGateway(agentic.CodexGatewayBindingNotCanonical)
		}
		return args, nil
	}
}

// The gateway-owned settings are rendered in the provider table and fixed
// config prefix; the final-argument verifier requires their canonical argv.
// Source inspection identifies these keys, but this package does not prove
// runtime effects by launching Codex.
const (
	// gatewayAppsOff is rendered for the built-in Apps connection, the
	// ChatGPT-hosted MCP server the client adds itself.
	gatewayAppsOff = "features.apps=false"
	// gatewayPluginsOff is rendered for the remote-catalog suppression goal:
	// by its source the client refreshes the remote plugin catalog at every
	// start. The key names the plugin feature as a whole; only the rendered
	// value is verified, not the behavior of installed Codex releases or of
	// homes with local plugins.
	gatewayPluginsOff = "features.plugins=false"
	// gatewayAnalyticsOff is rendered for the client's built-in metrics
	// exporter and its analytics events.
	gatewayAnalyticsOff = "analytics.enabled=false"
	// gatewayUpdateCheckOff is rendered for the look-up of a newer client
	// release at start.
	gatewayUpdateCheckOff = "check_for_update_on_startup=false"
	// gatewayStandaloneSearchFeature enables the separate web-search tool
	// when the finalized gateway binding explicitly opts in.
	gatewayStandaloneSearchFeature = "features.standalone_web_search=true"
)

// gatewayOwnedArgs counts the leading arguments a default gateway launch owns:
// the provider table, the provider selection and four switches, one `-c` pair
// each. Standalone search adds one feature pair when the binding opts in.
const gatewayOwnedArgs = 12

// selectsOwnedSetting reports an argument that sets what the owned switches
// set: the `--enable` and `--disable` flags, and a `-c`/`--config` override
// whose top-level key is `features`, `analytics`, `otel` or
// `check_for_update_on_startup`, quoted or not. The gateway emits one
// override for each switch and admits no other suffix override. The short
// option is read separated (`-c key=value`), joined (`-ckey=value`) and with
// the equals sign a command-line parser strips after a short option (`-c=key=value`).
// `otel` is among the keys because `analytics.enabled` concerns only the
// client's built-in metrics exporter; an `otel` override names another one.
// A profile flag is not a selector: the Curator MCP channel renders `-p` in
// gateway launches, and the client reads these settings from the merged
// configuration, where a `-c` override ranks above a selected profile.
func selectsOwnedSetting(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		value, config := "", false
		switch {
		case arg == "--enable" || arg == "--disable" || strings.HasPrefix(arg, "--enable=") || strings.HasPrefix(arg, "--disable="):
			return true
		case arg == "-c" || arg == "--config":
			if i+1 < len(args) {
				value, config = args[i+1], true
			}
			i++
		case strings.HasPrefix(arg, "--config="):
			value, config = strings.TrimPrefix(arg, "--config="), true
		case strings.HasPrefix(arg, "-c") && !strings.HasPrefix(arg, "--"):
			value, config = strings.TrimPrefix(strings.TrimPrefix(arg, "-c"), "="), true
		}
		if !config {
			continue
		}
		key, _, _ := strings.Cut(value, "=")
		top, _, _ := strings.Cut(strings.TrimLeft(key, " \t"), ".")
		switch strings.Trim(top, " \t\"'") {
		case "features", "analytics", "otel", "check_for_update_on_startup":
			return true
		}
	}
	return false
}

// selectsGatewayStandaloneSearchSetting refuses gateway-owned search keys in
// caller-supplied args unless the finalized gateway binding owns their values.
func selectsGatewayStandaloneSearchSetting(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		value, config := "", false
		switch {
		case arg == "-c" || arg == "--config":
			if i+1 < len(args) {
				value, config = args[i+1], true
			}
			i++
		case strings.HasPrefix(arg, "--config="):
			value, config = strings.TrimPrefix(arg, "--config="), true
		case strings.HasPrefix(arg, "-c") && !strings.HasPrefix(arg, "--"):
			value, config = strings.TrimPrefix(strings.TrimPrefix(arg, "-c"), "="), true
		}
		if config && isGatewayStandaloneSearchSetting(value) {
			return true
		}
	}
	return false
}

func isGatewayStandaloneSearchSetting(value string) bool {
	key, _, _ := strings.Cut(value, "=")
	parts := strings.Split(key, ".")
	for i := range parts {
		parts[i] = strings.Trim(parts[i], " \t\"'")
	}
	if (len(parts) == 2 && parts[0] == "features" && parts[1] == "standalone_web_search") ||
		(len(parts) == 3 && parts[0] == "model_providers" && parts[1] == GatewayProviderID && parts[2] == "supports_standalone_web_search") {
		return true
	}

	var config map[string]any
	if err := toml.Unmarshal([]byte(value), &config); err != nil {
		return false
	}
	return hasTOMLPath(config, "features", "standalone_web_search") ||
		hasTOMLPath(config, "model_providers", GatewayProviderID, "supports_standalone_web_search")
}

func hasTOMLPath(value any, path ...string) bool {
	if len(path) == 0 {
		return true
	}
	table, ok := value.(map[string]any)
	if !ok {
		return false
	}
	child, ok := table[path[0]]
	return ok && hasTOMLPath(child, path[1:]...)
}

// THIS FILE IS THE ONE PLACE CODEX CLI FLAGS ARE SPELLED.
//
// The extraction source paid a whole task (skill-project-management,
// TASK-260817-1v9v95) to collapse three independently-drifted spellings —
// buildCodexCommand, BuildArgs' Codex case, and cmd.managedCodexSpawnArgs —
// into one CodexArgs. They had already drifted in production: the managed
// session spelled `--model` / `--sandbox danger-full-access` /
// `--ask-for-approval never` where the other two spelled `-m` /
// `--dangerously-bypass-approvals-and-sandbox` for the same intent, so two
// codex launches from one binary disagreed about what they were asking for.
//
// The unification survives the port as ONE function. argvguard_test.go fails
// the build if a second site in this module starts spelling codex flags, and
// it proves it can by narrowing itself onto this file's own Args.

// LaunchModeArgs is the pair of argv grammars codex has, expressed against
// this repository's launch modes.
//
// agentic.LaunchModeExec and agentic.LaunchModeDryRun map onto the SAME
// grammar, which is the source's shape restated rather than a simplification:
// the source's codexDryRunArgs body is `return CodexArgs(cfg,
// CodexLaunchModeExec)`. Codex is the system that proves why the core made
// dry-run a mode instead of a sibling method — there is nothing for a dry run
// to spell differently, so there was nothing for a second function to get
// wrong except by existing.
//
// agentic.LaunchModeManagedSession is the provider-args FRAGMENT handed to an
// external composer that owns the PTY. It is not a complete argv and this
// module never execs it.
//
// agentic.LaunchModeInteractive (curator-spec Decision 0013 §5) is the
// interactive `codex` session a human drives, as a COMPLETE argv the launcher
// hands to a terminal: `-m <model>` plus the `-c model_reasoning_effort=…`
// override when an effort was requested — and, when the request carries
// PermissionMode "yolo", the ONE bypass flag below (curator-spec Decision
// 0018's codex_cli row). Nothing else: no `exec`, no sandbox or approval
// policy, no profile, no service tier, no composition prefix, no `-` prompt
// marker. Typed context descriptors are validated and rendered by this plugin;
// callers do not rebuild the provider grammar. The yolo flag is mapped here
// from the typed permission posture. Both spellings were checked against
// `codex --help` at 0.153.2: `-m, --model <MODEL>` and `-c, --config
// <key=value>` are top-level flags of the interactive invocation, not `exec`
// subcommand flags.

// bypassApprovalsAndSandboxFlag is the ONE spelling of codex's
// permission-bypass flag in this plugin. The exec grammar emits it
// unconditionally (the source's construction, golden-captured); the
// interactive grammar emits it exactly when the request carries PermissionMode
// "yolo". The spelling is the module's own exec spelling, corroborated by
// `codex --help` at installed 0.153.4 ("Skip all confirmation prompts and
// execute commands without sandboxing") and by Decision 0018's verification at
// 0.153.4; the (environment, tool release) capability table that re-verifies
// it per release is F-M1b's. Both branches reference this const rather than
// repeating the literal, so the yolo mapping is one site and the argvguard
// proof — whose signature carries this flag — holds it.
const bypassApprovalsAndSandboxFlag = "--dangerously-bypass-approvals-and-sandbox"

// yoloAliasFlag is a provider-owned alias accepted by Codex for the same
// native option. It is recognized when classifying caller args but is never
// emitted by this module.
const yoloAliasFlag = "--yolo"

// Args builds the codex argv for one launch mode, excluding the binary.
//
// It is the single construction site. Every surface of this plugin that needs
// codex flags calls it: System.Argv for all four modes, and nothing else.
func Args(req agentic.LaunchRequest, mode agentic.LaunchMode) ([]string, error) {
	if req.CodexGateway == nil && selectsGatewayStandaloneSearchSetting(req.NativeArgs) {
		return nil, agentic.ErrCodexGatewayRefused
	}
	if b := req.CodexGateway; b != nil {
		if mode != agentic.LaunchModeInteractive || req.LocalProvider != nil || req.CodexRemoteClient != nil || !req.Network.IsZero() || !validGatewayBinding(*b) || !gatewayNativeSuffix(req.NativeArgs) {
			return nil, agentic.ErrCodexGatewayRefused
		}
	}
	if err := New().ValidateManagedLaunch(req, mode); err != nil {
		return nil, err
	}
	if target := req.CodexRemoteClient; target != nil {
		args := []string{"--remote", target.Endpoint, "resume", target.ThreadID}
		return append(args, req.NativeArgs...), nil
	}
	if _, err := req.PermissionMode.Resolve(); err != nil {
		return nil, fmt.Errorf("codex: %w", err)
	}
	if mode != agentic.LaunchModeInteractive && !req.PermissionMode.IsZero() {
		return nil, fmt.Errorf("codex: %w: permission mode %q is valid only for interactive launches",
			agentic.ErrPermissionModeNotInteractive, strings.TrimSpace(string(req.PermissionMode)))
	}
	if mode != agentic.LaunchModeInteractive && len(req.NativeArgs) != 0 {
		return nil, fmt.Errorf("codex: %w: %d native argument(s) reach no verbatim suffix outside an interactive launch",
			agentic.ErrNativeArgsNotInteractive, len(req.NativeArgs))
	}
	// The network admission second line: BuildPlan's gate refuses first, and
	// a scope that reaches here admitted carries the codex-env-v1 injection
	// below. An unadmitted scope is refused rather than launched without it.
	if err := refuseUnadmittedNetwork(req.Network); err != nil {
		return nil, err
	}
	var localProvider []string

	if localProviderValue, err := localProviderArgs(req, mode); err != nil {
		return nil, err
	} else {
		localProvider = localProviderValue
	}
	var context contextValues

	if contextValue, err := buildContextValues(req, mode); err != nil {
		return nil, err
	} else {
		context = contextValue
	}
	// The codex-env-v1 argv half: the set half reaches every MCP server
	// entry's env block, in every mode that renders MCP pairs. The generic
	// process patch is BuildPlan's application point, not this function's;
	// the two halves compose there, as ChildEnv and Args always have.
	//
	// The file half — the entries codex loads from its own config — is read
	// once here and spliced per mode below. It runs for every mode because
	// every mode launches the same files; unmanaged launches skip it
	// entirely and never touch the filesystem.
	var fileServerPairs []string
	if !req.Network.IsZero() {
		if overrides, err := injectNetworkEnvIntoOverrides(context.mcpOverrides, context.mcpServers, req.Network.Patch); err != nil {
			return nil, err
		} else {
			context.mcpOverrides = overrides
		}
		if pairs, err := managedFileServerEnvPairs(req, context, mode); err != nil {
			return nil, err
		} else {
			fileServerPairs = pairs
		}
	}
	switch mode {
	case agentic.LaunchModeExec, agentic.LaunchModeDryRun:
		args := compositionArgvPrefix(req)
		if !req.Network.IsZero() {
			if injected, err := injectNetworkEnvIntoPrefix(args, req.Composition.Servers, req.Network.Patch); err != nil {
				return nil, err
			} else {
				args = injected
			}
		}
		args = appendContextConfigOverrides(args, context)
		args = append(args, fileServerPairs...)
		args = append(args, "--search", "-a", "never")
		args = append(args, context.curatorMCPArgs...)
		if profile := strings.TrimSpace(req.Profile); profile != "" {
			args = append(args, "-p", profile)
		}
		args = appendModelSelection(append(args, "exec"), req, mode)
		args = append(args, localProvider...)
		args = appendReasoningAndTier(args, req)
		args = append(args, bypassApprovalsAndSandboxFlag)
		args = append(args, "--skip-git-repo-check")
		args = append(args, "-C", strings.TrimSpace(req.WorkDir))
		if boardDir := strings.TrimSpace(req.Run.BoardDir); boardDir != "" {
			args = append(args, "--add-dir", boardDir)
		}
		// The prompt is read from stdin; "-" is codex's marker for it. The
		// stdin bytes themselves are System.Stdin's business, and the two are
		// only consistent because BuildPlan drives both from one request.
		args = append(args, "-")
		return args, nil
	case agentic.LaunchModeManagedSession:
		args := appendContextConfigOverrides([]string{}, context)
		args = append(args, fileServerPairs...)
		args = append(args, context.curatorMCPArgs...)
		args = appendModelSelection(args, req, mode)
		args = append(args,
			"--search",
			"--sandbox", "danger-full-access",
			"--ask-for-approval", "never",
		)
		if profile := strings.TrimSpace(req.Profile); profile != "" {
			args = append(args, "--profile", profile)
		}
		args = appendReasoningAndTier(args, req)
		return args, nil
	case agentic.LaunchModeInteractive:
		// The profile and tier refusals are BuildPlan's too (a tier, through
		// ErrParameterNotInteractive), and are repeated here because a caller
		// holding the plugin directly meets this function first. A profile is
		// codex's own fact and no core rule names it, so this is its ONLY
		// refusal: the interactive grammar has no `-p`, and an admitted
		// profile that reached no flag would be a configured profile dropped.
		if profile := strings.TrimSpace(req.Profile); profile != "" {
			return nil, fmt.Errorf("codex: an interactive launch carries no profile; %q would reach no flag", profile)
		}
		if tier := strings.TrimSpace(req.ServiceTier); tier != "" {
			return nil, fmt.Errorf("codex: an interactive launch carries no service tier; %q would reach no override", tier)
		}
		args := []string{}
		if b := req.CodexGateway; b != nil {
			standaloneSearchCapability := ""
			if b.SupportsStandaloneWebSearch {
				standaloneSearchCapability = ",supports_standalone_web_search=true"
			}
			encoded := fmt.Sprintf(`{name="Curator filtering gateway",base_url=%q,wire_api="responses",requires_openai_auth=true,supports_websockets=false%s,env_http_headers={%q=%q}}`, b.BaseURL, standaloneSearchCapability, b.HeaderName, b.TokenEnv)
			args = append(args, "-c", "model_providers."+b.ProviderID+"="+encoded, "-c", "model_provider="+fmt.Sprintf("%q", b.ProviderID), "-c", gatewayAppsOff, "-c", gatewayPluginsOff, "-c", gatewayAnalyticsOff, "-c", gatewayUpdateCheckOff)
			if b.SupportsStandaloneWebSearch {
				args = append(args, "-c", gatewayStandaloneSearchFeature)
			}
		}
		args = appendContextConfigOverrides(args, context)
		args = append(args, fileServerPairs...)
		args = append(args, context.curatorMCPArgs...)
		if len(req.AdditionalWritableRoots) > 0 {
			if roots, err := encodeTOMLValue(req.AdditionalWritableRoots); err != nil {
				return nil, managedRefusal("writable roots cannot be encoded")
			} else {
				args = append(args, "-c", "sandbox_workspace_write.writable_roots="+roots)
			}
		}
		resumeID := strings.TrimSpace(req.InteractiveSession.ResumeID)
		if req.InteractiveSession.Continue && resumeID != "" {
			return nil, &agentic.ResumeInvalidError{Reason: "cannot combine continue and resume"}
		}
		// Queue sends a message to an existing thread, whose model, effort
		// and execution policy are already selected. Codex 0.167.0 rejects
		// launch-only model and bypass flags on this command. Keep validated
		// context configuration and the native suffix; never strip caller args.
		command, _ := codexRootCommand(req.NativeArgs, req.ToolRelease)
		if !req.InteractiveSession.IsZero() {
			switch command {
			case "resume", "fork", "exec", "e", "queue":
				return nil, &agentic.ResumeInvalidError{Reason: fmt.Sprintf("conflicting %q subcommand in native arguments", command)}
			}
			for _, tok := range req.NativeArgs {
				if tok == "--" {
					break
				}
				if tok == "--last" {
					return nil, &agentic.ResumeInvalidError{Reason: "conflicting --last selector in native arguments"}
				}
			}
		}
		var continuation []string
		if req.InteractiveSession.Continue {
			continuation = []string{"resume", "--last"}
		} else if resumeID != "" {
			continuation = []string{"resume", resumeID}
		}
		queue := command == "queue"
		if !queue {
			args = appendModelSelection(args, req, mode)
			// With the tier refused above, appendReasoningAndTier contributes the
			// effort override alone — the same spelling the other two grammars use,
			// from the same fragment, so the three cannot drift.
			args = appendReasoningAndTier(args, req)
		}
		if context.permission != agentic.PermissionModeYolo {
			// Native forwards the caller's arguments with no inspection
			// at all: the raw contract is unchanged and no claim is made
			// over them (curator-spec Decision 0018 item 4).
			return append(append(args, continuation...), nativeArgsSuffix(req)...), nil
		}
		// Yolo appends the bypass flag AFTER model and effort, mirroring the
		// exec grammar's relative order (model, effort, bypass) and landing
		// before the caller's verbatim suffix (curator-spec Decision 0018
		// item 1). A composition prefix that already holds the flag is
		// refused, not de-duplicated: through BuildPlan the composition is
		// refused first anyway, so this fires for a caller holding the
		// plugin directly, where it is the only line. It stays the first
		// yolo check — an exact, release-independent match — so the
		// capability lookup below only ever classifies requests this one
		// admitted.
		for _, arg := range req.Composition.Prefix {
			if arg == bypassApprovalsAndSandboxFlag {
				return nil, fmt.Errorf("codex: %w: the composition prefix already carries %q; refusing rather than emitting it twice",
					agentic.ErrPermissionModeDuplicate, bypassApprovalsAndSandboxFlag)
			}
		}
		// The capability lookup establishes the verified grammar before the
		// scan classifies against it: an unpinned or newer release, and an
		// empty one, fail closed here, and the scan below never reasons
		// under a grammar no release verified.
		if mapping, err := permissionMapping(req.ToolRelease, context.permission); err != nil {
			return nil, err
		} else {
			if err := scanNativePolicy(req.NativeArgs, mapping.Grammar); err != nil {
				return nil, fmt.Errorf("codex: %w", err)
			}
			if queue {
				return append(args, nativeArgsSuffix(req)...), nil
			}
			return append(append(append(args, mapping.Flag), continuation...), nativeArgsSuffix(req)...), nil
		}
	default:
		return nil, fmt.Errorf("codex: unsupported launch mode %s", mode)
	}
}

// appendContextConfigOverrides emits plugin-validated channel values through
// the one Codex argv construction path. It does not start the CLI.
func appendContextConfigOverrides(args []string, context contextValues) []string {
	if context.hasSystemPrompt {
		args = append(args, "-c", developerInstructionsConfigKey+"="+context.systemPrompt)
	}
	if context.curatorSystemPrompt != nil {
		args = append(args, "-c", context.curatorSystemPrompt.key+"="+context.curatorSystemPrompt.value)
	}
	for _, override := range context.mcpOverrides {
		args = append(args, "-c", override.key+"="+override.value)
	}
	return args
}

// appendReasoningAndTier appends the `-c` config overrides both codex launch
// modes splice in identically.
//
// It is NOT a second construction site and the guard's allowlist says so with
// a reason: it carries no mode-specific flag, only the effort/service-tier
// fragment. Inlining it into both branches of Args is what would create a
// second spelling, one branch at a time.
//
// Effort here is pure TRANSPORT. The word itself — "high", "xhigh", whatever a
// model's vocabulary contains — arrives on the request from the vendor layer
// and is quoted verbatim into the override. This plugin does not know which
// words are legal for which model and must not learn: that is invariant 4 of
// docs/architecture.md, and a system enumerating a vocabulary is how a model
// that gains an effort level becomes a launch that silently refuses it.
func appendReasoningAndTier(args []string, req agentic.LaunchRequest) []string {
	if effort := strings.TrimSpace(req.Effort); effort != "" {
		args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", effort))
	}
	if tier := NormalizeServiceTier(req.ServiceTier); tier != "" {
		args = append(args, "-c", fmt.Sprintf("service_tier=%q", tier))
	}
	return args
}

// NormalizeServiceTier maps the runtime's service-tier vocabulary onto the
// catalog tier id `codex exec -c service_tier=` accepts.
//
// This mapping is a HARNESS fact, not a vendor one — it is what the codex CLI
// takes — which is why it lives in this plugin and is exported for the
// caller that has to display the resolved value.
//
// An unrecognized tier normalizes to the empty string, which drops the
// override. That is the source's behaviour (NormalizeCodexServiceTier,
// spawn.go), ported deliberately rather than improved: dropping is a silent
// downgrade of an operator's configured tier, and TestAnUnknownServiceTierIsDropped
// pins it so the residual is visible instead of implied. Changing it to a
// refusal is a behaviour change no golden covers, and it belongs to whoever
// owns the tier vocabulary, not to this port.
func NormalizeServiceTier(tier string) string {
	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "fast", "priority":
		return "priority"
	case "default", "standard":
		return "default"
	default:
		return ""
	}
}

// compositionArgvPrefix returns the already-composed MCP prefix a launch
// carries, copied so a plugin cannot hand a caller's backing array to a
// process launcher that appends to it.
func compositionArgvPrefix(req agentic.LaunchRequest) []string {
	return append([]string{}, req.Composition.Prefix...)
}

// nativeArgsSuffix returns the caller's native arguments for the verbatim
// interactive suffix, copied for the same reason: the plan's argv must not
// alias the request's backing array.
func nativeArgsSuffix(req agentic.LaunchRequest) []string {
	return append([]string{}, req.NativeArgs...)
}

// appendModelSelection is the model fragment used by Args and by the carried
// settings ownership classifier. Ownership therefore follows emitted argv.
func appendModelSelection(args []string, req agentic.LaunchRequest, mode agentic.LaunchMode) []string {
	model := strings.TrimSpace(req.Model.ID)
	if mode == agentic.LaunchModeInteractive && model == "" {
		return args
	}
	flag := "-m"
	if mode == agentic.LaunchModeManagedSession {
		flag = "--model"
	}
	return append(args, flag, model)
}
