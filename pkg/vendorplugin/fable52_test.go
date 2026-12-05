package vendorplugin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/relux-works/haligward-pantheon/pkg/agentic"
	"github.com/relux-works/haligward-pantheon/pkg/vendorplugin"
	"github.com/relux-works/haligward-pantheon/pkg/vendorplugin/benchdata"
)

// Explicit Fable 5.2 plans use the declared recommendation when effort is absent,
// and preserve an explicit xhigh. Planning checks argv only; no model is executed.
func TestExplicitFable52Plan(t *testing.T) {
	registry := isolatedRegistry(t, nil)
	for _, tc := range []struct{ effort, want string }{{"", "high"}, {"xhigh", "xhigh"}} {
		t.Run(tc.want, func(t *testing.T) {
			plan, err := vendorplugin.BuildLaunch(context.Background(), registry, opusRequest(t, "claude-fable-5-2", tc.effort), agentic.LaunchModeExec)
			if err != nil {
				t.Fatalf("explicit Fable 5.2 plan: %v", err)
			}
			if !museArgvPair(plan.Argv, "--model", "claude-fable-5-2") || !museArgvPair(plan.Argv, "--effort", tc.want) {
				t.Fatalf("expected exact model and effort %s in argv: %v", tc.want, plan.Argv)
			}
		})
	}
}

// The refusal cases return no partial plan; nearby valid plans above prevent
// rejection of every request from satisfying these checks.
func TestFable52RefusesWrongSystemAndEffort(t *testing.T) {
	registry := isolatedRegistry(t, nil)

	for _, tc := range []struct {
		model   vendorplugin.ModelID
		runtime vendorplugin.RuntimeID
		effort  string
		want    error
	}{
		{"claude-fable-5-2", "pi-anthropic", "high", vendorplugin.ErrModelNotDrivenBySystem},
		{"claude-fable-5-2", "claude", "ultra", vendorplugin.ErrEffortNotInVocabulary},
		{"claude-fable-5-1", "claude", "", vendorplugin.ErrEffortMissing},
		{"", "claude", "high", vendorplugin.ErrUnknownModel},
	} {
		req := opusRequest(t, tc.model, tc.effort)
		req.Runtime = tc.runtime
		plan, err := vendorplugin.BuildLaunch(context.Background(), registry, req, agentic.LaunchModeExec)
		if !errors.Is(err, tc.want) || !reflect.DeepEqual(plan, agentic.Plan{}) {
			t.Errorf("%+v: plan=%+v err=%v, want zero plan and %v", tc, plan, err, tc.want)
		}
	}
}

// postCaptureCorrection is a presentation fact of a ranked row that a later,
// independently sourced read changed after the frozen capture was taken. The
// capture files are never rewritten: each correction is applied to the decoded
// capture, and only where the capture holds its From value exactly once per
// vendor key, so a stale or misdirected correction fails instead of masking.
type postCaptureCorrection struct {
	vendor   string
	model    vendorplugin.ModelID
	from, to int // ContextWindowTokens
	source   string
}

// postCaptureCorrections is the complete list of ranked-row facts that moved
// since the capture. Anything not listed here must still match it byte for byte.
var postCaptureCorrections = []postCaptureCorrection{
	{"openai", "gpt-6.1-sol", 272_000, 500_000, "OpenAI Codex CLI models_cache.json (codex-cli 0.174.0, read 2026-12-05)"},
	{"openai", "sol", 272_000, 500_000, "alias of gpt-6.1-sol; an alias mirrors its target's context window"},
}

// applyPostCaptureCorrections applies corrections to the model rows of each
// vendor key, refusing a correction whose row is absent, repeated, or does not
// hold the From value.
func applyPostCaptureCorrections(models map[string][]*vendorplugin.Model, corrections []postCaptureCorrection) error {
	for _, c := range corrections {
		hits := 0
		for _, m := range models[c.vendor] {
			if m.ID != c.model {
				continue
			}
			hits++
			if m.ContextWindowTokens != c.from {
				return fmt.Errorf("capture %s/%s context window = %d, correction expects %d", c.vendor, c.model, m.ContextWindowTokens, c.from)
			}
			m.ContextWindowTokens = c.to
		}
		if hits != 1 {
			return fmt.Errorf("capture %s/%s appears %d times, correction expects exactly one", c.vendor, c.model, hits)
		}
	}
	return nil
}

// correctedCapture decodes a frozen capture, proves the decode is lossless by
// re-encoding it to the identical bytes, applies corrections and re-encodes.
func correctedCapture(name string, raw []byte, corrections []postCaptureCorrection) ([]byte, error) {
	models := map[string][]*vendorplugin.Model{}
	var value any
	switch name {
	case "rows":
		var capture map[string][]vendorplugin.Model
		if err := json.Unmarshal(raw, &capture); err != nil {
			return nil, err
		}
		for key := range capture {
			for i := range capture[key] {
				models[key] = append(models[key], &capture[key][i])
			}
		}
		value = capture
	case "lineups":
		var capture map[string][]vendorplugin.RankedModel
		if err := json.Unmarshal(raw, &capture); err != nil {
			return nil, err
		}
		for key := range capture {
			for i := range capture[key] {
				models[key] = append(models[key], &capture[key][i].Model)
			}
		}
		value = capture
	default:
		return nil, fmt.Errorf("unknown capture %q", name)
	}
	if again, err := json.Marshal(value); err != nil || !bytes.Equal(again, raw) {
		return nil, fmt.Errorf("capture %s does not round-trip losslessly (err=%v)", name, err)
	}
	if err := applyPostCaptureCorrections(models, corrections); err != nil {
		return nil, fmt.Errorf("capture %s: %w", name, err)
	}
	return json.Marshal(value)
}

// Captured from clean main 25a9f97d84a6fb709b1c9a34dd623bc31c446751 before
// implementation. Byte comparisons pin every old field, declaration order,
// lineup/default top row, preference order and Tied flag across all vendors
// and the vendor-unresolved runtime. No golden is regenerated by this test;
// the only differences admitted are postCaptureCorrections.
func TestUnmeasuredPreservesAllExistingRowsAndLineups(t *testing.T) {
	rows := map[string][]vendorplugin.Model{}
	lineups := map[string][]vendorplugin.RankedModel{}
	for _, id := range []vendorplugin.VendorID{"alibaba", "anthropic", "google", "openai"} {
		v, ok := vendorplugin.Default.Lookup(id)
		if !ok {
			t.Fatal(id)
		}
		old := []vendorplugin.Model{}
		for _, m := range v.Models() {
			if m.Unmeasured != nil {
				continue // The snapshot preserves the pre-unmeasured ranked rows.
			}
			old = append(old, m)
		}
		rows[string(id)] = old
		lineups[string(id)] = vendorplugin.LineupOf(v)
	}
	for _, d := range vendorplugin.Default.RuntimeDeclarations() {
		if d.Vendor != "" {
			continue
		}
		rows["runtime:"+string(d.ID)] = d.Models
		lineups["runtime:"+string(d.ID)] = d.LineupOfDeclaration()
	}
	for name, value := range map[string]any{"rows": rows, "lineups": lineups} {
		got, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile("testdata/pre-unmeasured-" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		want, err := correctedCapture(name, raw, postCaptureCorrections)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s changed from pre-unmeasured main beyond the declared post-capture corrections", name)
		}
	}
}

// The correction overlay is a checker, so it must refuse what it exists to
// refuse: a correction whose From the capture does not hold, and one naming a
// row the capture or vendor key lacks. The real corrections applying cleanly
// to both captures, and actually changing them, is the positive control.
func TestPostCaptureCorrectionsRefuseStaleOrMisdirectedEntries(t *testing.T) {
	for _, name := range []string{"rows", "lineups"} {
		raw, err := os.ReadFile("testdata/pre-unmeasured-" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		corrected, err := correctedCapture(name, raw, postCaptureCorrections)
		if err != nil {
			t.Fatalf("%s: real corrections refused: %v", name, err)
		}
		if bytes.Equal(corrected, raw) {
			t.Fatalf("%s: the corrections changed nothing in the capture", name)
		}
		for _, tc := range []struct {
			label string
			bad   postCaptureCorrection
			want  string
		}{
			{"stale from", postCaptureCorrection{"openai", "gpt-6.1-sol", 128_000, 500_000, "control"}, "correction expects 128000"},
			{"absent row", postCaptureCorrection{"openai", "gpt-6.9-sol", 272_000, 500_000, "control"}, "appears 0 times"},
			{"wrong vendor", postCaptureCorrection{"anthropic", "gpt-6.1-sol", 272_000, 500_000, "control"}, "appears 0 times"},
		} {
			if _, err := correctedCapture(name, raw, []postCaptureCorrection{tc.bad}); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("%s/%s: err = %v, want a refusal containing %q", name, tc.label, err, tc.want)
			}
		}
	}
}

// The compiled row carries availability evidence and a declared vocabulary,
// and exports no rank/score, benchmark result, alias, or recommendation.
func TestFable52HasOnlyAnUnmeasuredClaim(t *testing.T) {
	v, _ := vendorplugin.Default.Lookup("anthropic")
	var row vendorplugin.Model
	for _, m := range v.Models() {
		if m.ID == "claude-fable-5-2" {
			row = m
		}
	}
	if row.ID == "" || row.Rank != nil || row.Unmeasured == nil || row.Unmeasured.Kind != "unmeasured" || row.Unmeasured.AsOf != "2026-11-10" || row.AliasOf != "" || row.Recommended {
		t.Fatalf("bad availability-only row: %+v", row)
	}
	if !strings.Contains(row.Unmeasured.Source, "Curator orchestrator") || !strings.Contains(row.Unmeasured.Observation, "exit 0") {
		t.Fatal("missing attributed availability observation")
	}
	if !reflect.DeepEqual(row.Systems, []agentic.SystemID{"claude-code"}) || row.Effort.Recommended != "high" || !reflect.DeepEqual(row.Effort.Vocabulary, []string{"low", "medium", "high", "xhigh", "max"}) {
		t.Fatalf("changed declaration: %+v", row)
	}
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"Score"`)) || bytes.Contains(raw, []byte(`"Rank"`)) {
		t.Fatalf("unmeasured row exported a score: %s", raw)
	}
	for _, result := range benchdata.BugHuntRows() {
		if result.ModelID == string(row.ID) {
			t.Fatal("availability was exported as benchmark evidence")
		}
	}
}
