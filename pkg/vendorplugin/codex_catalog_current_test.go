package vendorplugin_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/relux-works/haligward-pantheon/pkg/agentic"
	"github.com/relux-works/haligward-pantheon/pkg/vendorplugin"
	_ "github.com/relux-works/haligward-pantheon/pkg/vendorplugin/vendors/openai"
)

// This compatibility table proves the current Codex catalog's model ids are
// admitted through codex_cli with their exact ids, contexts, provenance, and
// declared efforts.
func TestCurrentCodexCatalogRowsResolveThroughCodexCLI(t *testing.T) {
	cases := []struct {
		model         vendorplugin.ModelID
		effort        string
		contextWindow int
		unmeasured    bool
	}{
		{"gpt-6.3-astra", "medium", 272_000, true},
		{"gpt-6.2-sol", "low", 500_000, true},
		{"gpt-6.2-astra", "low", 272_000, true},
		{"gpt-6.1-terra", "low", 500_000, true},
		{"gpt-reserve", "medium", 272_000, true},
		{"codex-auto-review", "medium", 272_000, true},
		// The ranked neighbour; its window follows the codex-cli 0.174.0 cache.
		{"gpt-6.1-sol", "medium", 500_000, false},
	}

	runtime, err := vendorplugin.Default.ResolveRuntime("codex")
	if err != nil {
		t.Fatalf("ResolveRuntime(codex): %v", err)
	}
	if runtime.SystemID != "codex" || runtime.VendorID != "openai" {
		t.Fatalf("codex runtime resolved to system/vendor %q/%q, want codex/openai", runtime.SystemID, runtime.VendorID)
	}

	for _, tc := range cases {
		t.Run(string(tc.model), func(t *testing.T) {
			req := vendorCuratorRequest(t, curatorVendorCase{
				runtime: "codex", model: tc.model, environment: "codex_cli", homeVariable: "CODEX_HOME",
			})
			req.Effort = tc.effort
			result, err := vendorplugin.BuildLaunchWithEnvironment(context.Background(), vendorplugin.Default, req, agentic.LaunchModeExec)
			if err != nil {
				t.Fatalf("BuildLaunchWithEnvironment(%q, effort=%q): %v", tc.model, tc.effort, err)
			}

			plan := result.Plan
			if plan.System != "codex" {
				t.Fatalf("plan resolved system %q, want codex", plan.System)
			}
			if plan.ModelIdentity.Requested != string(tc.model) || plan.ModelIdentity.Launched != string(tc.model) {
				t.Fatalf("model identity = %+v, want exact id %q with no alias", plan.ModelIdentity, tc.model)
			}
			argv := strings.Join(plan.Argv, " ")
			if !strings.Contains(argv, "-m "+string(tc.model)) || !strings.Contains(argv, `model_reasoning_effort="`+tc.effort+`"`) {
				t.Fatalf("argv %q does not carry the exact model and explicit catalog effort", plan.Argv)
			}
			provenance, ok := plan.CuratorContextProvenanceSnapshot()
			if !ok || provenance.Fragment.Environment != "codex_cli" {
				t.Fatalf("Curator context environment provenance = (%+v, %v), want codex_cli", provenance, ok)
			}

			var model vendorplugin.Model
			found := false
			for _, candidate := range runtime.Vendor.Models() {
				if candidate.ID == tc.model {
					model, found = candidate, true
					break
				}
			}
			if !found {
				t.Fatalf("resolved OpenAI vendor does not declare %q", tc.model)
			}
			if model.Effort.Recommended != tc.effort || !slices.Equal(model.Effort.Vocabulary, []string{"low", "medium", "high", "xhigh", "max"}) {
				t.Fatalf("effort declaration = %+v, want recommendation %q and the established non-ultra axis", model.Effort, tc.effort)
			}
			if model.ContextWindowTokens != tc.contextWindow || len(model.Systems) != 1 || model.Systems[0] != "codex" {
				t.Fatalf("model context/systems = %d/%v, want %d/[codex]", model.ContextWindowTokens, model.Systems, tc.contextWindow)
			}
			if model.AliasOf != "" {
				t.Fatalf("catalog row %q invents alias %q", tc.model, model.AliasOf)
			}
			if tc.unmeasured && (model.Unmeasured == nil || model.Rank != nil) {
				t.Fatalf("catalog-only row %q has rank/measurement claims: rank=%+v unmeasured=%+v", tc.model, model.Rank, model.Unmeasured)
			}
			if tc.unmeasured {
				if model.Unmeasured.Kind != vendorplugin.UnmeasuredClaimKind || model.Unmeasured.AsOf != "2026-12-12" || model.Unmeasured.Source != "OpenAI Codex CLI models_cache.json (codex-cli 0.177.3, read 2026-12-12)" {
					t.Fatalf("catalog provenance = %+v, want the current Codex CLI model-cache read", model.Unmeasured)
				}
				for _, want := range []string{
					string(tc.model),
					`default_reasoning_level "` + tc.effort + `"`,
					"context_window " + strconv.Itoa(tc.contextWindow),
				} {
					if !strings.Contains(model.Unmeasured.Observation, want) {
						t.Errorf("catalog observation %q omits source field %q", model.Unmeasured.Observation, want)
					}
				}
			}
			if !tc.unmeasured && (model.Unmeasured != nil || model.Rank == nil) {
				t.Fatalf("neighbor row %q changed its ranked declaration: rank=%+v unmeasured=%+v", tc.model, model.Rank, model.Unmeasured)
			}
		})
	}
}

// Unmeasured catalog rows use the vendor's declared recommendation when the
// caller omits effort. This table pins the source defaults through argv.
func TestCurrentCodexCatalogRowsUseDeclaredDefaultWhenEffortOmitted(t *testing.T) {
	for _, tc := range []struct {
		model  vendorplugin.ModelID
		effort string
	}{
		{"gpt-6.3-astra", "medium"},
		{"gpt-6.2-sol", "low"},
		{"gpt-6.2-astra", "low"},
		{"gpt-6.1-terra", "low"},
		{"gpt-reserve", "medium"},
		{"codex-auto-review", "medium"},
	} {
		t.Run(string(tc.model), func(t *testing.T) {
			req := vendorCuratorRequest(t, curatorVendorCase{
				runtime: "codex", model: tc.model, environment: "codex_cli", homeVariable: "CODEX_HOME",
			})
			req.Effort = ""
			result, err := vendorplugin.BuildLaunchWithEnvironment(context.Background(), vendorplugin.Default, req, agentic.LaunchModeExec)
			if err != nil {
				t.Fatalf("BuildLaunchWithEnvironment(%q, no effort): %v", tc.model, err)
			}
			argv := strings.Join(result.Plan.Argv, " ")
			if !strings.Contains(argv, `model_reasoning_effort="`+tc.effort+`"`) {
				t.Fatalf("omitted effort did not resolve to declared default %q: %v", tc.effort, result.Plan.Argv)
			}
		})
	}
}

// Ranked rows do not use Effort.Recommended as a fallback; the new unmeasured
// behavior must not change the neighboring gpt-6.1-sol contract.
func TestRankedCodexNeighborStillRequiresExplicitEffort(t *testing.T) {
	req := vendorCuratorRequest(t, curatorVendorCase{
		runtime: "codex", model: "gpt-6.1-sol", environment: "codex_cli", homeVariable: "CODEX_HOME",
	})
	req.Effort = ""
	result, err := vendorplugin.BuildLaunchWithEnvironment(context.Background(), vendorplugin.Default, req, agentic.LaunchModeExec)
	if !errors.Is(err, vendorplugin.ErrEffortMissing) {
		t.Fatalf("BuildLaunchWithEnvironment(gpt-6.1-sol, no effort) error = %v, want ErrEffortMissing", err)
	}
	if !reflect.DeepEqual(result, vendorplugin.BuildLaunchResult{}) {
		t.Fatalf("missing-effort refusal returned a partial plan: %+v", result)
	}
}

// The cache lists ultra for these models (and persistent for gpt-6.3-astra),
// but the module's accepted ordered reasoning-depth vocabulary excludes both
// because ultra is a delegation mode and persistent is a 24-hour persistent
// turn-budget autonomous mode.
func TestCurrentCodexCatalogRowsRefuseUltraEffort(t *testing.T) {
	for _, model := range []vendorplugin.ModelID{"gpt-6.3-astra", "gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.1-terra"} {
		t.Run(string(model), func(t *testing.T) {
			req := vendorCuratorRequest(t, curatorVendorCase{
				runtime: "codex", model: model, environment: "codex_cli", homeVariable: "CODEX_HOME",
			})
			req.Effort = "ultra"
			result, err := vendorplugin.BuildLaunchWithEnvironment(context.Background(), vendorplugin.Default, req, agentic.LaunchModeExec)
			if !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) {
				t.Fatalf("BuildLaunchWithEnvironment(%q, effort=ultra) error = %v, want ErrEffortNotInVocabulary", model, err)
			}
			if !reflect.DeepEqual(result, vendorplugin.BuildLaunchResult{}) {
				t.Fatalf("unsupported-effort refusal returned a partial plan: %+v", result)
			}
		})
	}
}

func TestCurrentCodexCatalogRowsRefusePersistentEffort(t *testing.T) {
	for _, mode := range []agentic.LaunchMode{agentic.LaunchModeExec, agentic.LaunchModeInteractive} {
		t.Run(mode.String(), func(t *testing.T) {
			// Positive control on 0.177.3: max and xhigh plan cleanly before asserting persistent refuses.
			for _, okEffort := range []string{"xhigh", "max"} {
				okReq := codexExecRequest(t, "gpt-6.3-astra", okEffort, codex0177)
				if mode == agentic.LaunchModeInteractive {
					okReq = codexCurrentRequest(t, "gpt-6.3-astra", okEffort, codex0177)
				}
				okRes, err := vendorplugin.BuildLaunchWithEnvironment(context.Background(), vendorplugin.Default, okReq, mode)
				if err != nil {
					t.Fatalf("positive control (gpt-6.3-astra, effort=%s, mode=%s, release=%s): %v", okEffort, mode, codex0177, err)
				}
				if !argvPair(okRes.Plan.Argv, "-m", "gpt-6.3-astra") || !argvPair(okRes.Plan.Argv, "-c", `model_reasoning_effort="`+okEffort+`"`) {
					t.Fatalf("positive control argv = %v, want -m gpt-6.3-astra and effort %s", okRes.Plan.Argv, okEffort)
				}
			}

			req := codexExecRequest(t, "gpt-6.3-astra", "persistent", codex0177)
			if mode == agentic.LaunchModeInteractive {
				req = codexCurrentRequest(t, "gpt-6.3-astra", "persistent", codex0177)
			}
			result, err := vendorplugin.BuildLaunchWithEnvironment(context.Background(), vendorplugin.Default, req, mode)
			if !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) {
				t.Fatalf("BuildLaunchWithEnvironment(gpt-6.3-astra, effort=persistent, mode=%s) error = %v, want ErrEffortNotInVocabulary", mode, err)
			}
			if !reflect.DeepEqual(result, vendorplugin.BuildLaunchResult{}) {
				t.Fatalf("persistent refusal returned a partial plan: %+v", result)
			}
		})
	}
}

// The neighboring unknown id is a negative control: catalog refresh must not
// make version-shaped or prefix-matched spellings resolve.
func TestUnknownCodexCatalogModelStillRefuses(t *testing.T) {
	req := vendorCuratorRequest(t, curatorVendorCase{
		runtime: "codex", model: "gpt-6.9-sol", environment: "codex_cli", homeVariable: "CODEX_HOME",
	})
	req.Effort = "low"
	result, err := vendorplugin.BuildLaunchWithEnvironment(context.Background(), vendorplugin.Default, req, agentic.LaunchModeExec)
	if !errors.Is(err, vendorplugin.ErrUnknownModel) {
		t.Fatalf("BuildLaunchWithEnvironment(gpt-6.9-sol) error = %v, want ErrUnknownModel", err)
	}
	if !reflect.DeepEqual(result, vendorplugin.BuildLaunchResult{}) {
		t.Fatalf("unknown model refusal returned a partial plan: %+v", result)
	}
}

// codex0174 is the exact-release Codex CLI baseline, and codex0177 is the
// release whose models_cache.json the current catalog rows cite (codex-cli
// 0.177.3, read 2026-12-12).
const (
	codex0174 = "0.174.0"
	codex0177 = "0.177.3"
)

// currentCodexExplicitIDRows are the visible current rows in the 0.177.3 cache
// (gpt-6.3-astra, gpt-6.2-sol, gpt-6.2-astra, gpt-6.1-terra). This module
// admits them by exact id only: availability evidence, no rank, never an alias
// and never an alias target.
var currentCodexExplicitIDRows = []vendorplugin.ModelID{"gpt-6.3-astra", "gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.1-terra"}

// codexCurrentRequest is an interactive codex_cli request for model at effort
// on release under yolo, so the release's permission row is consulted. The
// exec assignment prompt has no interactive channel and is cleared.
func codexCurrentRequest(t *testing.T, model vendorplugin.ModelID, effort, release string) vendorplugin.SpawnRequest {
	t.Helper()
	req := vendorCuratorRequest(t, curatorVendorCase{
		runtime: "codex", model: model, environment: "codex_cli", homeVariable: "CODEX_HOME",
	})
	req.Effort, req.ToolRelease, req.PermissionMode = effort, release, agentic.PermissionModeYolo
	req.Prompt, req.PromptPath = nil, ""
	return req
}

// codexExecRequest is the exec twin of codexCurrentRequest: the assignment
// prompt stays and no permission mode is set, because exec owns its bypass.
func codexExecRequest(t *testing.T, model vendorplugin.ModelID, effort, release string) vendorplugin.SpawnRequest {
	t.Helper()
	req := vendorCuratorRequest(t, curatorVendorCase{
		runtime: "codex", model: model, environment: "codex_cli", homeVariable: "CODEX_HOME",
	})
	req.Effort, req.ToolRelease = effort, release
	return req
}

// Each current explicit-ID row plans through codex_cli on release 0.174.0 at
// xhigh, high and low, in both exec and interactive yolo: the exact id is both
// Requested and Launched, `-m <id>` and the given effort reach argv, and the
// interactive plan carries the release's one bypass flag. Planning only; no
// model is executed and no capability is claimed.
func TestCurrentCodexExplicitIDRowsPlanOn0174AtProbedEfforts(t *testing.T) {
	for _, model := range currentCodexExplicitIDRows {
		for _, effort := range []string{"max", "xhigh", "high", "low"} {
			t.Run(string(model)+"/"+effort, func(t *testing.T) {
				for _, mode := range []agentic.LaunchMode{agentic.LaunchModeExec, agentic.LaunchModeInteractive} {
					req := codexCurrentRequest(t, model, effort, codex0174)
					if mode == agentic.LaunchModeExec {
						req = codexExecRequest(t, model, effort, codex0174)
					}
					result, err := vendorplugin.BuildLaunchWithEnvironment(context.Background(), vendorplugin.Default, req, mode)
					if err != nil {
						t.Fatalf("BuildLaunchWithEnvironment(%q, effort=%q, release=%s, mode=%s): %v", model, effort, codex0174, mode, err)
					}
					plan := result.Plan
					if plan.System != "codex" {
						t.Fatalf("%s plan resolved system %q, want codex", mode, plan.System)
					}
					if plan.ModelIdentity.Requested != string(model) || plan.ModelIdentity.Launched != string(model) {
						t.Fatalf("%s model identity = %+v, want exact id %q requested and launched", mode, plan.ModelIdentity, model)
					}
					if !argvPair(plan.Argv, "-m", string(model)) {
						t.Fatalf("%s argv %q does not select exact model %q", mode, plan.Argv, model)
					}
					if !argvPair(plan.Argv, "-c", `model_reasoning_effort="`+effort+`"`) {
						t.Fatalf("%s argv %q does not carry effort %q", mode, plan.Argv, effort)
					}
					if got := countArg(plan.Argv, "--dangerously-bypass-approvals-and-sandbox"); got != 1 {
						t.Fatalf("%s argv %q carries %d bypass flags, want exactly one", mode, plan.Argv, got)
					}
				}
			})
		}
	}
}

// The three rows remain current explicit-ID rows after the refresh: current
// lifecycle, availability-only (no rank, no bench observation), not in the
// ranked lineup, not an alias, and no row of any spelling aliases to them.
func TestCurrentCodexExplicitIDRowsStayUnrankedAndAliasFree(t *testing.T) {
	v, ok := vendorplugin.Default.Lookup("openai")
	if !ok {
		t.Fatal("openai vendor is not registered")
	}
	byID := map[vendorplugin.ModelID]vendorplugin.Model{}
	for _, m := range v.Models() {
		byID[m.ID] = m
	}
	lineup := map[vendorplugin.ModelID]bool{}
	for _, ranked := range vendorplugin.LineupOf(v) {
		lineup[ranked.Model.ID] = true
	}
	for _, id := range currentCodexExplicitIDRows {
		m, found := byID[id]
		if !found {
			t.Fatalf("openai does not declare %q", id)
		}
		if m.Lifecycle != vendorplugin.LifecycleCurrent || m.Rank != nil || m.Unmeasured == nil || m.AliasOf != "" || m.Recommended {
			t.Errorf("%q is not a current, unranked, alias-free explicit-ID row: %+v", id, m)
		}
		if lineup[id] {
			t.Errorf("%q entered the ranked lineup", id)
		}
		for _, other := range v.Models() {
			if other.AliasOf == id {
				t.Errorf("%q aliases to the unmeasured row %q", other.ID, id)
			}
		}
	}
	// Positive control: the lineup is not empty and holds the ranked heads, so
	// the absence above is not an empty-lineup artefact.
	for _, ranked := range []vendorplugin.ModelID{"gpt-6-astra", "gpt-6.1-sol"} {
		if !lineup[ranked] {
			t.Errorf("ranked head %q is missing from the lineup", ranked)
		}
	}
}

// The floating spellings keep their declared targets on 0.174.0: `astra` and
// `sol` launch as gpt-6-astra and gpt-6.1-sol, never as the newer explicit-ID
// rows, and `sol` mirrors gpt-6.1-sol's refreshed 500000-token window.
func TestCodexAliasesKeepTheirTargetsOn0174(t *testing.T) {
	v, ok := vendorplugin.Default.Lookup("openai")
	if !ok {
		t.Fatal("openai vendor is not registered")
	}
	windows := map[vendorplugin.ModelID]int{}
	for _, m := range v.Models() {
		windows[m.ID] = m.ContextWindowTokens
	}
	for _, tc := range []struct {
		alias, target vendorplugin.ModelID
		window        int
	}{
		{"astra", "gpt-6-astra", 272_000},
		{"sol", "gpt-6.1-sol", 500_000},
	} {
		t.Run(string(tc.alias), func(t *testing.T) {
			if windows[tc.alias] != tc.window || windows[tc.target] != tc.window {
				t.Fatalf("context windows %s=%d %s=%d, want both %d", tc.alias, windows[tc.alias], tc.target, windows[tc.target], tc.window)
			}
			req := codexCurrentRequest(t, tc.alias, "high", codex0174)
			result, err := vendorplugin.BuildLaunchWithEnvironment(context.Background(), vendorplugin.Default, req, agentic.LaunchModeInteractive)
			if err != nil {
				t.Fatalf("BuildLaunchWithEnvironment(%q): %v", tc.alias, err)
			}
			identity := result.Plan.ModelIdentity
			if identity.Requested != string(tc.alias) || identity.Launched != string(tc.target) {
				t.Fatalf("model identity = %+v, want %q launched as %q", identity, tc.alias, tc.target)
			}
			if !argvPair(result.Plan.Argv, "-m", string(tc.target)) || slices.Contains(result.Plan.Argv, string(tc.alias)) {
				t.Fatalf("argv %q must select %q and never the alias spelling %q", result.Plan.Argv, tc.target, tc.alias)
			}
		})
	}
}

// ultra stays refused on the 0.174.0 release even though the cache lists it,
// and a release outside the qualified Codex range refuses yolo for the same
// rows with no partial plan. The 0.174.0 plans above are the positive control.
func TestCurrentCodexExplicitIDRowsRefuseOn0174(t *testing.T) {
	for _, model := range currentCodexExplicitIDRows {
		t.Run(string(model)+"/ultra", func(t *testing.T) {
			req := codexCurrentRequest(t, model, "ultra", codex0174)
			result, err := vendorplugin.BuildLaunchWithEnvironment(context.Background(), vendorplugin.Default, req, agentic.LaunchModeInteractive)
			if !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) {
				t.Fatalf("effort=ultra error = %v, want ErrEffortNotInVocabulary", err)
			}
			if !reflect.DeepEqual(result, vendorplugin.BuildLaunchResult{}) {
				t.Fatalf("ultra refusal returned a partial plan: %+v", result)
			}
		})
		t.Run(string(model)+"/unqualified-release", func(t *testing.T) {
			req := codexCurrentRequest(t, model, "high", "1.0.0")
			result, err := vendorplugin.BuildLaunchWithEnvironment(context.Background(), vendorplugin.Default, req, agentic.LaunchModeInteractive)
			if !errors.Is(err, agentic.ErrPermissionModeUnverifiedRelease) {
				t.Fatalf("release 1.0.0 error = %v, want ErrPermissionModeUnverifiedRelease", err)
			}
			if !reflect.DeepEqual(result, vendorplugin.BuildLaunchResult{}) {
				t.Fatalf("unqualified-release refusal returned a partial plan: %+v", result)
			}
		})
	}
}

// countArg counts exact occurrences of arg in argv.
func countArg(argv []string, arg string) int {
	n := 0
	for _, a := range argv {
		if a == arg {
			n++
		}
	}
	return n
}
