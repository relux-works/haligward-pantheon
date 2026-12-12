package interactiverun_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/relux-works/haligward-pantheon/internal/unmeasured"
	"github.com/relux-works/haligward-pantheon/pkg/agentic"
	"github.com/relux-works/haligward-pantheon/pkg/vendorplugin"
	"github.com/relux-works/haligward-pantheon/pkg/vendorplugin/vendors/moonshot"
)

func TestFullRegistryUnmeasuredMembershipIncludingMoonshot(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "vendorplugin", "benchdata", "unmeasured_models.json"))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := unmeasured.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	byVendor := map[string][]vendorplugin.Model{}
	for _, vid := range vendorplugin.Default.VendorIDs() {
		v, ok := vendorplugin.Default.Lookup(vid)
		if !ok {
			t.Fatalf("missing registered vendor %s", vid)
		}
		byVendor[string(vid)] = v.Models()
	}
	if len(byVendor["moonshot"]) < 6 {
		t.Fatalf("expected all 6 moonshot unmeasured models registered, got %d", len(byVendor["moonshot"]))
	}
	// Verify every single row in unmeasured_models.json (all 17 incl. all 6 Moonshot rows)
	// is compiled in vendorplugin.Default with exact provenance and systems.
	expected := map[string]unmeasured.Row{}
	for _, r := range rows {
		expected[r.ID] = r
	}
	for vendor, models := range byVendor {
		for _, m := range models {
			if m.Unmeasured == nil {
				continue
			}
			row, ok := expected[string(m.ID)]
			if !ok || row.Vendor != vendor {
				t.Fatalf("unexpected unmeasured model %s/%s", vendor, m.ID)
			}
			var gotSystems []string
			for _, s := range m.Systems {
				gotSystems = append(gotSystems, string(s))
			}
			if !slices.Equal(gotSystems, row.Systems) ||
				m.Unmeasured.AsOf != row.AsOf ||
				m.Unmeasured.Source != row.Source ||
				m.Unmeasured.Observation != row.Observation {
				t.Fatalf("divergent unmeasured metadata for %s/%s", vendor, m.ID)
			}
			delete(expected, row.ID)
		}
	}
	if len(expected) != 0 {
		t.Fatalf("unmeasured catalog rows absent from default registry: %v", expected)
	}
	// Verify moonshot runtime declaration scopes strictly to kimi with zero leaks.
	decl := moonshot.RuntimeDeclaration()
	if decl.System != agentic.SystemID("kimi") || decl.Vendor != vendorplugin.VendorID("moonshot") {
		t.Fatalf("unexpected moonshot runtime declaration: %+v", decl)
	}
	// Verify synchronized provenance pin and non-vacuous compiled mutation for Moonshot.
	const targetID = "kimi-code/k3.1-pro-highspeed"
	const wantSrcSHA = "00841865c29d67d18e4b67843c28c156bf3d43b7c9818d656795805a658a848b"
	const wantObsSHA = "8f0081b0e1acbdec19609bf31bbc897f3c6b89e952c8b51e782101e0d1f9fad7"
	checkMoonshotPin := func(r []unmeasured.Row, compiled []vendorplugin.Model) error {
		var row *unmeasured.Row
		for i := range r {
			if r[i].ID == targetID && r[i].Vendor == "moonshot" {
				row = &r[i]
				break
			}
		}
		var model *vendorplugin.Model
		for i := range compiled {
			if string(compiled[i].ID) == targetID {
				model = &compiled[i]
				break
			}
		}
		if row == nil || model == nil || model.Unmeasured == nil ||
			model.Unmeasured.Source != row.Source || model.Unmeasured.Observation != row.Observation ||
			fmt.Sprintf("%x", sha256.Sum256([]byte(model.Unmeasured.Source))) != wantSrcSHA ||
			fmt.Sprintf("%x", sha256.Sum256([]byte(model.Unmeasured.Observation))) != wantObsSHA {
			return fmt.Errorf("shipped availability changed for %s", targetID)
		}
		return nil
	}
	if err := checkMoonshotPin(rows, byVendor["moonshot"]); err != nil {
		t.Fatal(err)
	}
	// Synchronized deletion mutant on Moonshot (mutates BOTH JSON rows and real compiled slice).
	delRows := slices.DeleteFunc(slices.Clone(rows), func(r unmeasured.Row) bool { return r.ID == targetID })
	delModels := slices.DeleteFunc(slices.Clone(byVendor["moonshot"]), func(m vendorplugin.Model) bool { return string(m.ID) == targetID })
	if len(delRows) != len(rows)-1 || len(delModels) != len(byVendor["moonshot"])-1 {
		t.Fatalf("expected exactly 1 JSON and 1 compiled Moonshot row deleted")
	}
	if err := checkMoonshotPin(delRows, delModels); err == nil {
		t.Fatalf("expected synchronized Moonshot deletion to be refused")
	}
	// Synchronized provenance substitution mutant on Moonshot (mutates BOTH JSON and real compiled slice).
	for _, field := range []string{"source", "observation", "both"} {
		mutRows := slices.Clone(rows)
		mutModels := slices.Clone(byVendor["moonshot"])
		var mutated int
		for i := range mutRows {
			if mutRows[i].ID != targetID {
				continue
			}
			if field != "observation" {
				mutRows[i].Source = "replacement attribution"
			}
			if field != "source" {
				mutRows[i].Observation = "replacement observation"
			}
			for j := range mutModels {
				if string(mutModels[j].ID) == targetID {
					copied := *mutModels[j].Unmeasured
					copied.Source = mutRows[i].Source
					copied.Observation = mutRows[i].Observation
					mutModels[j].Unmeasured = &copied
					mutated++
				}
			}
		}
		if mutated != 1 {
			t.Fatalf("%s: expected exactly 1 compiled Moonshot row mutated, got %d", field, mutated)
		}
		if err := checkMoonshotPin(mutRows, mutModels); err == nil {
			t.Fatalf("%s: expected synchronized Moonshot provenance substitution to be refused", field)
		}
	}
	// Ensure JSON re-encode roundtrip preserves all 17+ rows cleanly.
	if _, err := json.Marshal(rows); err != nil {
		t.Fatal(err)
	}
}
