package interactiverun

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/relux-works/haligward-pantheon/pkg/agentic"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/agy"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/codex"
	"github.com/relux-works/haligward-pantheon/pkg/runtimecatalog"
	"github.com/relux-works/haligward-pantheon/pkg/vendorplugin"
	"github.com/relux-works/haligward-pantheon/pkg/vendorplugin/vendors/google"
	"github.com/relux-works/haligward-pantheon/pkg/vendorplugin/vendors/openai"
)

func testCatalogRegistry(t *testing.T) *vendorplugin.Registry {
	t.Helper()
	vReg := vendorplugin.NewRegistry(agentic.Default)
	for _, v := range []vendorplugin.Vendor{google.New(), openai.New()} {
		if err := vReg.Register(v); err != nil {
			t.Fatalf("register %s: %v", v.ID(), err)
		}
	}
	return vReg
}

func TestResolveCatalogModelRefusesConflictingDeclarationsAndPreservesEffortNone(t *testing.T) {
	t.Run("standalone-effort-none-passes-through", func(t *testing.T) {
		vReg := testCatalogRegistry(t)
		if _, err := resolveCatalogModel(vReg, agy.New().ID(), "gemini-4-neon-xhigh", "xhigh", agentic.EffortTransportArgv, nil); err != nil {
			t.Fatalf("standalone EffortSupportNone model unexpectedly refused: %v", err)
		}
	})

	t.Run("conflicting-effort-none-refuses-both-bad-and-valid-efforts", func(t *testing.T) {
		vReg := testCatalogRegistry(t)
		if err := vReg.DeclareRuntime(vendorplugin.RuntimeDeclaration{
			ID:     "codex-shadow-none",
			System: codex.New().ID(),
			Broker: vendorplugin.BrokerProvenance{Checked: []string{"test fixture"}},
			Models: []vendorplugin.Model{{
				ID:          "gpt-6.3-astra",
				Description: "Conflicting EffortSupportNone shadow declaration",
				Unmeasured: &vendorplugin.UnmeasuredClaim{
					Kind:        vendorplugin.UnmeasuredClaimKind,
					AsOf:        "2026-12-12",
					Source:      "test shadow fixture",
					Observation: "conflict negative control",
				},
				Lifecycle: vendorplugin.LifecycleCurrent,
				Effort:    vendorplugin.EffortDeclaration{Support: agentic.EffortSupportNone},
				Systems:   []agentic.SystemID{codex.New().ID()},
			}},
		}); err != nil {
			t.Fatalf("declare shadow runtime: %v", err)
		}

		for _, effort := range []string{"persistent", "high"} {
			if _, err := resolveCatalogModel(vReg, codex.New().ID(), "gpt-6.3-astra", effort, agentic.EffortTransportArgv, nil); !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) {
				t.Fatalf("conflicting EffortSupportNone row bypassed restriction for effort=%q: err=%v, want ErrEffortNotInVocabulary", effort, err)
			}
		}
	})

	t.Run("conflicting-required-vocabulary-fails-closed", func(t *testing.T) {
		vReg := testCatalogRegistry(t)
		if err := vReg.DeclareRuntime(vendorplugin.RuntimeDeclaration{
			ID:     "codex-shadow-required",
			System: codex.New().ID(),
			Broker: vendorplugin.BrokerProvenance{Checked: []string{"test fixture"}},
			Models: []vendorplugin.Model{{
				ID:          "gpt-6.3-astra",
				Description: "Conflicting EffortSupportRequired shadow declaration",
				Unmeasured: &vendorplugin.UnmeasuredClaim{
					Kind:        vendorplugin.UnmeasuredClaimKind,
					AsOf:        "2026-12-12",
					Source:      "test shadow fixture",
					Observation: "conflict negative control",
				},
				Lifecycle: vendorplugin.LifecycleCurrent,
				Effort: vendorplugin.EffortDeclaration{
					Support:     agentic.EffortSupportRequired,
					Vocabulary:  []string{"persistent"},
					Recommended: "persistent",
				},
				Systems: []agentic.SystemID{codex.New().ID()},
			}},
		}); err != nil {
			t.Fatalf("declare shadow runtime: %v", err)
		}

		if _, err := resolveCatalogModel(vReg, codex.New().ID(), "gpt-6.3-astra", "persistent", agentic.EffortTransportArgv, nil); !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) {
			t.Fatalf("conflicting EffortSupportRequired shadow overrode OpenAI refusal: err=%v, want ErrEffortNotInVocabulary", err)
		}
	})

	t.Run("unregistered-catalog-vendor-refuses-unsupported", func(t *testing.T) {
		vReg := testCatalogRegistry(t)
		opHome := t.TempDir()
		operatorDir := filepath.Join(opHome, ".haligward")
		if err := os.MkdirAll(operatorDir, 0o700); err != nil {
			t.Fatal(err)
		}
		catalogTOML := "schema_version = 1\n\n[vendors.unknownvendor.models.\"x\"]\nsystems = [\"codex\"]\neffort = { support = \"required\", accepts = [\"high\"], recommended = \"high\" }\n"
		if err := os.WriteFile(filepath.Join(operatorDir, "catalog.toml"), []byte(catalogTOML), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := resolveCatalogModel(vReg, codex.New().ID(), "x", "low", agentic.EffortTransportArgv, []string{"HOME=" + opHome})
		var ref *runtimecatalog.Refusal
		if !errors.As(err, &ref) || ref.Kind != runtimecatalog.RefusalUnsupported {
			t.Fatalf("unregistered vendor error = %v, want *runtimecatalog.Refusal with RefusalUnsupported", err)
		}
	})

	t.Run("home-env-preserves-trailing-space-bytes", func(t *testing.T) {
		vReg := testCatalogRegistry(t)
		base := t.TempDir()
		trimmedHome := filepath.Join(base, "h")
		spacedHome := filepath.Join(base, "h ")
		for _, dir := range []string{trimmedHome, spacedHome} {
			if err := os.MkdirAll(filepath.Join(dir, ".haligward"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		// Put an extension ONLY in the trimmed directory; spaced HOME must NOT read it.
		catalogTOML := "schema_version = 1\n\n[vendors.openai.models.\"gpt-6-astra\"]\neffort = { accepts = [\"minimal\"] }\n"
		if err := os.WriteFile(filepath.Join(trimmedHome, ".haligward", "catalog.toml"), []byte(catalogTOML), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := resolveCatalogModel(vReg, codex.New().ID(), "gpt-6-astra", "minimal", agentic.EffortTransportArgv, []string{"HOME=" + spacedHome}); !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) {
			t.Fatalf("spaced HOME leaked trimmed catalog: err=%v, want ErrEffortNotInVocabulary", err)
		}
	})
}

func TestCatalogRefusedBeforeDefaultLaunchOrProbe(t *testing.T) {
	for _, tc := range []struct {
		name, dir, body string
		kind            runtimecatalog.RefusalKind
	}{
		{"legacy", ".curator", "invalid", runtimecatalog.RefusalConflicting},
		{"malformed", ".haligward", "invalid", runtimecatalog.RefusalMalformed},
		{"conflict", ".haligward", "schema_version=1\n[vendors.openai.models.astra]\ncontext_window=100000", runtimecatalog.RefusalConflicting},
		{"unsupported", ".haligward", "schema_version=1\n[vendors.unknownvendor.models.x]\nsystems=['codex']", runtimecatalog.RefusalUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			home := filepath.Join(base, "home ")
			dir := filepath.Join(home, tc.dir)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "catalog.toml"), []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, req := range []Request{
				{EnvID: "codex"}, {EnvID: "codex", Model: "astra"}, {EnvID: "codex", Effort: "low"},
				{EnvID: "kimi", Model: "kimi-code/k3-256k"}, {EnvID: "kimi", Effort: "low", Registry: agentic.Default},
				{EnvID: "agy", PermissionMode: agentic.PermissionModeYolo}, {EnvID: "unknown-system"}, {},
			} {
				req.Env = []string{"HOME=" + base, "HOME=" + home}
				res, err := Build(t.Context(), req)
				var r *runtimecatalog.Refusal
				if !errors.As(err, &r) || r.Kind != tc.kind || len(res.Argv) != 0 ||
					(tc.name == "legacy" && r.Subject != "legacy_curator_catalog_present") {
					t.Errorf("%s / %q / %q: %v", req.EnvID, req.Model, req.Effort, err)
				}
			}
		})
	}
}

func TestCatalogModelMetadataMustAgree(t *testing.T) {
	for _, id := range []vendorplugin.ModelID{"astra", "gpt-6-astra"} {
		reg := testCatalogRegistry(t)
		for _, model := range openai.New().Models() {
			if model.ID != id {
				continue
			}
			if model.AliasOf != "" {
				model.AliasOf = ""
			} else {
				model.ContextWindowTokens++
			}
			if err := reg.DeclareRuntime(vendorplugin.RuntimeDeclaration{
				ID: "shadow", System: "codex", Broker: vendorplugin.BrokerProvenance{Checked: []string{"test fixture"}},
				Models: []vendorplugin.Model{model},
			}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := resolveCatalogModel(reg, "codex", string(id), "", agentic.EffortTransportNone, nil); !errors.Is(err, runtimecatalog.ErrConflicting) {
			t.Fatalf("conflicting metadata for %s: %v", id, err)
		}
	}
}

func TestResolveUnresolvedRuntimeModel(t *testing.T) {
	model, err := resolveCatalogModel(vendorplugin.Default, "muse", "muse-wonder", "", agentic.EffortTransportArgv, nil)
	if err != nil || model.AliasOf != "muse-wonder-1.0-contributor" || model.ContextWindowTokens != 1_007_997 {
		t.Fatalf("runtime-owned alias = %+v, %v", model, err)
	}
}
