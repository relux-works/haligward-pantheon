package vendorplugin_test

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/relux-works/haligward-pantheon/internal/unmeasured"
	"github.com/relux-works/haligward-pantheon/pkg/agentic"
	"github.com/relux-works/haligward-pantheon/pkg/vendorplugin"
)

//go:embed benchdata/unmeasured_models.json
var unmeasuredJSON []byte

type vendorModels map[vendorplugin.VendorID][]vendorplugin.Model

func availabilityRows(t *testing.T) []unmeasured.Row {
	t.Helper()
	rows, err := unmeasured.Decode(unmeasuredJSON)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func compiledVendors(t *testing.T) vendorModels {
	t.Helper()
	out := vendorModels{}
	for _, id := range vendorplugin.Default.VendorIDs() {
		out[id] = mustModels(t, vendorplugin.Default, id)
	}
	return out
}

func availabilityModel(row unmeasured.Row) vendorplugin.Model {
	model := vendorplugin.Model{
		ID: vendorplugin.ModelID(row.ID), Description: vendorplugin.UsageDescription(row.Description),
		Unmeasured: &vendorplugin.UnmeasuredClaim{
			Kind: vendorplugin.UnmeasuredClaimKind, AsOf: row.AsOf, Source: row.Source, Observation: row.Observation,
		},
		Lifecycle: vendorplugin.Lifecycle(row.Lifecycle),
		Effort: vendorplugin.EffortDeclaration{
			Vocabulary: append([]string(nil), row.Effort.Vocabulary...), Recommended: row.Effort.Recommended,
		},
		ContextWindowTokens: row.ContextWindowTokens, Publisher: row.Publisher,
	}
	if row.Effort.Support == "required" {
		model.Effort.Support = agentic.EffortSupportRequired
	}
	for _, system := range row.Systems {
		model.Systems = append(model.Systems, agentic.SystemID(system))
	}
	return model
}

// The independent release floor survives synchronized changes to the catalog
// and the generated slices. New availability claims need no entry here.
type availabilityPin struct {
	Vendor, ID                            string
	Systems                               []string
	AsOf, SourceSHA256, ObservationSHA256 string
}

var shippedAvailability = []availabilityPin{
	{"openai", "gpt-6.3-astra", []string{"codex"}, "2026-12-12",
		"42c7206b9fa505e44f6103768d932fb8f48ed3983b03afa52c1df14b4cb1b873", "1b9e3ffecead8d2aadf5180460f083afbfbebe2c4168f1e50c9b936235042486"},
	{"openai", "gpt-6.2-sol", []string{"codex"}, "2026-12-12",
		"42c7206b9fa505e44f6103768d932fb8f48ed3983b03afa52c1df14b4cb1b873", "7e6ae198c60b356ae7e3a0d661331b1a1009c2a11a2dfc7d2900d18a830a2ff6"},
	{"openai", "gpt-6.2-astra", []string{"codex"}, "2026-12-12",
		"42c7206b9fa505e44f6103768d932fb8f48ed3983b03afa52c1df14b4cb1b873", "ac4eaf20eb7bf31b259bbfff0ffbb436a63212e443232d1171f44fce398899f2"},
	{"openai", "gpt-6.1-terra", []string{"codex"}, "2026-12-12",
		"42c7206b9fa505e44f6103768d932fb8f48ed3983b03afa52c1df14b4cb1b873", "1063510c50f89ca8b7979421b1f708a8ca57237b31ccc3330b53e3277eca1c2c"},
	{"openai", "gpt-reserve", []string{"codex"}, "2026-12-12",
		"42c7206b9fa505e44f6103768d932fb8f48ed3983b03afa52c1df14b4cb1b873", "2dec7aeae625854c793d3e5136d17e2115e34082fa018c5863173c7b124a1fc2"},
	{"openai", "codex-auto-review", []string{"codex"}, "2026-12-12",
		"42c7206b9fa505e44f6103768d932fb8f48ed3983b03afa52c1df14b4cb1b873", "9a63cfddb5e920fb646755ed56431d919eda979013cd129cc82f24868b5f4e6a"},
	{"anthropic", "claude-fable-5-2", []string{"claude-code"}, "2026-11-10",
		"b52c50e9698c1cadd3b6205a530df46f4e52f9175cbaad8eda20b3c3797d24a4", "65733701726464baa81827d48ad0a91a46d4e16e258ac01e7c1efe13384637ac"},
	{"google", "gemini-4-neon-xhigh", []string{"antigravity"}, "2026-11-24",
		"a491747568f8bca5bedb163759d9f237ebb221790d29b4c0846404ec1af1cc69", "3da3d19ea79da3d0e9f55494445b282e9edaa41374406494918044bc029677ba"},
	{"google", "gemini-4-neon-high", []string{"antigravity"}, "2026-11-24",
		"a491747568f8bca5bedb163759d9f237ebb221790d29b4c0846404ec1af1cc69", "e5648cadd02fb9bd58ab82b7e6712609de4419176f0905d611a66e5631653452"},
	{"google", "gemini-4-neon-medium", []string{"antigravity"}, "2026-11-24",
		"a491747568f8bca5bedb163759d9f237ebb221790d29b4c0846404ec1af1cc69", "60b1853022ffae499fc6a9789a6d29805f5109873a4041864e793747d6ceb732"},
	{"google", "gemini-4-neon-low", []string{"antigravity"}, "2026-11-24",
		"a491747568f8bca5bedb163759d9f237ebb221790d29b4c0846404ec1af1cc69", "3fead5523bbdc4ecc920f8e63a34adab02909127006217860587248c43d95dc7"},
	{"moonshot", "kimi-code/kimi-for-coding", []string{"kimi"}, "2026-11-26",
		"00841865c29d67d18e4b67843c28c156bf3d43b7c9818d656795805a658a848b", "b7cffef29c6292cfca7cb56e64130bc96abb0cd10c88d9030f44c2ba5ae59921"},
	{"moonshot", "kimi-code/kimi-for-coding-highspeed", []string{"kimi"}, "2026-11-26",
		"00841865c29d67d18e4b67843c28c156bf3d43b7c9818d656795805a658a848b", "9f8bc5f1100b10446d855a868012aac5294f5a05d5e654bf93b236dec3c0b98e"},
	{"moonshot", "kimi-code/k3.1-pro", []string{"kimi"}, "2026-11-26",
		"00841865c29d67d18e4b67843c28c156bf3d43b7c9818d656795805a658a848b", "4ea1d4983e132d1261601b81d9cc99bee2b19ea3708e85493825cc9b5f1a0709"},
	{"moonshot", "kimi-code/k3.1-pro-highspeed", []string{"kimi"}, "2026-11-26",
		"00841865c29d67d18e4b67843c28c156bf3d43b7c9818d656795805a658a848b", "8f0081b0e1acbdec19609bf31bbc897f3c6b89e952c8b51e782101e0d1f9fad7"},
	{"moonshot", "kimi-code/k3", []string{"kimi"}, "2026-11-26",
		"00841865c29d67d18e4b67843c28c156bf3d43b7c9818d656795805a658a848b", "c07c461efc62bdf9f673bd3e1d5df72a0b79ff8b12c76c5cc5c7cffc87b0e4ed"},
	{"moonshot", "kimi-code/k3-256k", []string{"kimi"}, "2026-11-26",
		"00841865c29d67d18e4b67843c28c156bf3d43b7c9818d656795805a658a848b", "67cf91b09d20a9ee5b7d617512a8f1733f784aff0459bbe9eab7fe1b0584b5bb"},
}

func checkAvailability(rows []unmeasured.Row, vendors vendorModels) error {
	expected := map[string]unmeasured.Row{}
	for _, row := range rows {
		if _, duplicate := expected[row.ID]; duplicate {
			return fmt.Errorf("duplicate catalog row %s", row.ID)
		}
		expected[row.ID] = row
	}
	for _, pin := range shippedAvailability {
		row, ok := expected[pin.ID]
		if !ok || row.Vendor != pin.Vendor || !slices.Equal(row.Systems, pin.Systems) || row.AsOf != pin.AsOf ||
			fmt.Sprintf("%x", sha256.Sum256([]byte(row.Source))) != pin.SourceSHA256 ||
			fmt.Sprintf("%x", sha256.Sum256([]byte(row.Observation))) != pin.ObservationSHA256 {
			return fmt.Errorf("shipped availability changed for %s", pin.ID)
		}
	}
	seen := map[vendorplugin.ModelID]bool{}
	for vendor, models := range vendors {
		for _, model := range models {
			if seen[model.ID] {
				return fmt.Errorf("duplicate compiled row %s", model.ID)
			}
			seen[model.ID] = true
			if err := model.Validate(); err != nil {
				return err
			}
			if model.Unmeasured == nil {
				continue
			}
			row, ok := expected[string(model.ID)]
			if !ok || row.Vendor != string(vendor) || !reflect.DeepEqual(model, availabilityModel(row)) {
				return fmt.Errorf("unexpected or divergent unmeasured row %s/%s", vendor, model.ID)
			}
			delete(expected, row.ID)
		}
	}
	for id, row := range expected {
		if _, registered := vendors[vendorplugin.VendorID(row.Vendor)]; registered {
			return fmt.Errorf("catalog row %s missing from compiled vendor %s", id, row.Vendor)
		}
	}
	return nil
}

func TestUnmeasuredMembership(t *testing.T) {
	if err := checkAvailability(availabilityRows(t), compiledVendors(t)); err != nil {
		t.Fatal(err)
	}
}

// Exercise the same strict decoder with edits to both representations.
func requireFloorRefusal(t *testing.T, rows []unmeasured.Row, vendors vendorModels, id string) {
	t.Helper()
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	edited, err := unmeasured.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkAvailability(edited, vendors); err == nil || !strings.Contains(err.Error(), "shipped availability changed for "+id) {
		t.Fatalf("expected independent provenance refusal for %s, got %v", id, err)
	}
}

func TestSynchronizedUnmeasuredDeletionRefused(t *testing.T) {
	registered := compiledVendors(t)
	var tested int
	for _, pin := range shippedAvailability {
		vendor := vendorplugin.VendorID(pin.Vendor)
		if _, ok := registered[vendor]; !ok {
			continue
		}
		tested++
		t.Run(pin.ID, func(t *testing.T) {
			rows := slices.DeleteFunc(availabilityRows(t), func(row unmeasured.Row) bool { return row.ID == pin.ID })
			vendors := compiledVendors(t)
			before := len(vendors[vendor])
			vendors[vendor] = dropRow(t, vendors[vendor], vendorplugin.ModelID(pin.ID))
			if len(vendors[vendor]) != before-1 {
				t.Fatalf("expected exactly 1 compiled row removed for %s", pin.ID)
			}
			requireFloorRefusal(t, rows, vendors, pin.ID)
		})
	}
	if tested != 11 {
		t.Fatalf("expected 11 compiled vendorplugin availability pins tested, got %d", tested)
	}
}

func TestSynchronizedUnmeasuredProvenanceSubstitutionRefused(t *testing.T) {
	const id = "gpt-6.3-astra"
	for _, field := range []string{"source", "observation", "both"} {
		t.Run(field, func(t *testing.T) {
			rows, vendors := availabilityRows(t), compiledVendors(t)
			var mutated int
			for i := range rows {
				if rows[i].ID != id {
					continue
				}
				if field != "observation" {
					rows[i].Source = "replacement attribution"
				}
				if field != "source" {
					rows[i].Observation = "replacement observation"
				}
				for j, model := range vendors["openai"] {
					if model.ID == id {
						copied := *model.Unmeasured
						copied.Source = rows[i].Source
						copied.Observation = rows[i].Observation
						vendors["openai"][j].Unmeasured = &copied
						mutated++
					}
				}
			}
			if mutated != 1 {
				t.Fatalf("expected exactly 1 compiled row mutated for %s, got %d", id, mutated)
			}
			requireFloorRefusal(t, rows, vendors, id)
		})
	}
}

func TestAdditive18thUnmeasuredModelAdmitted(t *testing.T) {
	vendors, catalog := compiledVendors(t), availabilityRows(t)
	extra := unmeasured.Row{
		Vendor: "openai", ID: "catalog-addition-test", Description: "Explicit availability test model",
		AsOf: "2026-12-12", Source: "Independent availability fixture", Observation: "Explicit selection confirmed",
		Lifecycle: "current", Systems: []string{"codex"}, ContextWindowTokens: 200000,
		Effort: unmeasured.Effort{Support: "required", Vocabulary: []string{"low", "high"}, Recommended: "low"},
	}
	data, err := json.Marshal(append(catalog, extra))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err = unmeasured.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	vendors["openai"] = append(vendors["openai"], availabilityModel(extra))
	checkHarnessMembership(t, vendors, catalog)
	ranked := rankedPort(vendors)
	for _, problem := range comparePort(loadSourceRegistry(t), declaredRuntimes(t), ranked) {
		t.Error(problem)
	}
	for _, problem := range compareBoardFacts(loadBoardFacts(t), rankedBoardRows(t, ranked)) {
		t.Error(problem)
	}
	checkDeclaredTies(t, vendors)
	rows, facts := adapterBenchProjection(t, vendors)
	checkHistoricalProjection(t, rows, facts, catalog)
}
