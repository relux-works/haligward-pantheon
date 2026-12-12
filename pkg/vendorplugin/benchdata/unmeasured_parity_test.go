package benchdata

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/relux-works/haligward-pantheon/internal/unmeasured"
)

//go:embed unmeasured_models.json
var unmeasuredJSON []byte

func TestUnmeasuredBenchdataParity(t *testing.T) {
	rows, err := unmeasured.Decode(unmeasuredJSON)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]Model{}
	for _, row := range rows {
		if row.Vendor == "moonshot" {
			continue // This vendor binds its own models outside benchdata.
		}
		want[row.Vendor] = append(want[row.Vendor], Model{
			ID: row.ID, Description: row.Description, Lifecycle: row.Lifecycle,
			Unmeasured:          &UnmeasuredClaim{Kind: "unmeasured", AsOf: row.AsOf, Source: row.Source, Observation: row.Observation},
			Effort:              EffortDeclaration{Support: row.Effort.Support, Vocabulary: append([]string(nil), row.Effort.Vocabulary...), Recommended: row.Effort.Recommended},
			ContextWindowTokens: row.ContextWindowTokens, Systems: row.Systems,
		})
	}
	got := map[string][]Model{}
	for vendor, models := range map[string][]Model{
		"openai": OpenAIModels(), "anthropic": AnthropicModels(), "google": GoogleModels(),
		"alibaba": AlibabaModels(), "muse": MuseModels(),
	} {
		for _, model := range models {
			if model.Unmeasured != nil {
				got[vendor] = append(got[vendor], model)
			}
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("compiled availability rows differ from the catalog: got %+v, want %+v", got, want)
	}
}

func TestGeneratedUnmeasuredBlocksAreCurrent(t *testing.T) {
	rows, err := unmeasured.Decode(unmeasuredJSON)
	if err != nil {
		t.Fatal(err)
	}
	for _, binding := range unmeasured.Bindings {
		t.Run(binding, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("..", binding))
			if err != nil {
				t.Fatal(err)
			}
			want, err := unmeasured.Render(binding, src, rows)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(src, want) {
				t.Fatal("stale generated block, run go run ./tools/gen-unmeasured from the module root")
			}
		})
	}
}

func TestUnmeasuredCatalogStrictJSON(t *testing.T) {
	for _, data := range [][]byte{
		bytes.Replace(unmeasuredJSON, []byte(`"support":`), []byte(`"unknown":true,"support":`), 1),
		append(bytes.Clone(unmeasuredJSON), []byte("{}")...),
	} {
		if _, err := unmeasured.Decode(data); err == nil {
			t.Fatal("invalid catalog accepted")
		}
	}
}
