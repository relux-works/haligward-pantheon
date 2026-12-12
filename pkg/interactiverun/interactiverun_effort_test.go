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

func TestValidateCatalogEffortRefusesConflictingDeclarationsAndPreservesEffortNone(t *testing.T) {
	t.Run("standalone-effort-none-passes-through", func(t *testing.T) {
		vReg := testCatalogRegistry(t)
		if err := validateCatalogEffort(vReg, agy.New().ID(), "gemini-4-neon-xhigh", "xhigh", nil); err != nil {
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
			if err := validateCatalogEffort(vReg, codex.New().ID(), "gpt-6.3-astra", effort, nil); !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) {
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

		if err := validateCatalogEffort(vReg, codex.New().ID(), "gpt-6.3-astra", "persistent", nil); !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) {
			t.Fatalf("conflicting EffortSupportRequired shadow overrode OpenAI refusal: err=%v, want ErrEffortNotInVocabulary", err)
		}
	})

	t.Run("unregistered-catalog-vendor-refuses-unsupported", func(t *testing.T) {
		vReg := testCatalogRegistry(t)
		opHome := t.TempDir()
		curatorDir := filepath.Join(opHome, ".curator")
		if err := os.MkdirAll(curatorDir, 0o700); err != nil {
			t.Fatal(err)
		}
		catalogTOML := "schema_version = 1\n\n[vendors.unknownvendor.models.\"x\"]\nsystems = [\"codex\"]\neffort = { support = \"required\", accepts = [\"high\"], recommended = \"high\" }\n"
		if err := os.WriteFile(filepath.Join(curatorDir, "catalog.toml"), []byte(catalogTOML), 0o600); err != nil {
			t.Fatal(err)
		}
		err := validateCatalogEffort(vReg, codex.New().ID(), "x", "low", []string{"HOME=" + opHome})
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
			if err := os.MkdirAll(filepath.Join(dir, ".curator"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		// Put an extension ONLY in the trimmed directory; spaced HOME must NOT read it.
		catalogTOML := "schema_version = 1\n\n[vendors.openai.models.\"gpt-6-astra\"]\neffort = { accepts = [\"minimal\"] }\n"
		if err := os.WriteFile(filepath.Join(trimmedHome, ".curator", "catalog.toml"), []byte(catalogTOML), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := validateCatalogEffort(vReg, codex.New().ID(), "gpt-6-astra", "minimal", []string{"HOME=" + spacedHome}); !errors.Is(err, vendorplugin.ErrEffortNotInVocabulary) {
			t.Fatalf("spaced HOME leaked trimmed catalog: err=%v, want ErrEffortNotInVocabulary", err)
		}
	})
}
