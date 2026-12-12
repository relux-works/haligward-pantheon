// Package unmeasured shares the availability catalog format between the
// generator and parity tests. Production model accessors use compiled data.
package unmeasured

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	begin = "// BEGIN GENERATED UNMEASURED"
	end   = "// END GENERATED UNMEASURED"
)

// Bindings are relative to pkg/vendorplugin. Each path identifies its vendor.
var Bindings = []string{
	"benchdata/openai.go",
	"benchdata/anthropic.go",
	"benchdata/google.go",
	"vendors/moonshot/models.go",
}

type Row struct {
	Vendor              string   `json:"vendor"`
	ID                  string   `json:"id"`
	Description         string   `json:"description"`
	AsOf                string   `json:"as_of"`
	Source              string   `json:"source"`
	Observation         string   `json:"observation"`
	Lifecycle           string   `json:"lifecycle"`
	Effort              Effort   `json:"effort"`
	ContextWindowTokens int      `json:"context_window_tokens"`
	Systems             []string `json:"systems"`
	Publisher           string   `json:"publisher"`
}

type Effort struct {
	Support     string   `json:"support"`
	Vocabulary  []string `json:"vocabulary"`
	Recommended string   `json:"recommended"`
}

func bindingVendor(path string) string {
	if filepath.Base(path) == "models.go" {
		return filepath.Base(filepath.Dir(path))
	}
	return strings.TrimSuffix(filepath.Base(path), ".go")
}

// Decode accepts a single strict JSON array and validates the fields needed
// for generation. The vendor tests also run full model validation.
func Decode(data []byte) ([]Row, error) {
	var rows []Row
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rows); err != nil {
		return nil, err
	}
	if dec.Decode(new(any)) != io.EOF || len(rows) == 0 {
		return nil, fmt.Errorf("expected one non-empty model array")
	}
	known := make(map[string]bool)
	for _, path := range Bindings {
		known[bindingVendor(path)] = true
	}
	seen := make(map[string]bool)
	for _, row := range rows {
		if !known[row.Vendor] || row.ID == "" || seen[row.ID] {
			return nil, fmt.Errorf("unknown vendor or missing/duplicate model %q/%q", row.Vendor, row.ID)
		}
		seen[row.ID] = true
		if _, err := time.Parse(time.DateOnly, row.AsOf); err != nil || strings.TrimSpace(row.Source) == "" || strings.TrimSpace(row.Observation) == "" {
			return nil, fmt.Errorf("%s: invalid availability evidence", row.ID)
		}
		if strings.TrimSpace(row.Description) == "" || !slices.Contains([]string{"current", "preview", "legacy"}, row.Lifecycle) || len(row.Systems) == 0 || row.ContextWindowTokens < 0 {
			return nil, fmt.Errorf("%s: invalid model metadata", row.ID)
		}
		switch row.Effort.Support {
		case "none":
			if len(row.Effort.Vocabulary) != 0 || row.Effort.Recommended != "" {
				return nil, fmt.Errorf("%s: unexpected effort vocabulary or recommendation", row.ID)
			}
		case "required":
			if row.Effort.Recommended == "" || !slices.Contains(row.Effort.Vocabulary, row.Effort.Recommended) {
				return nil, fmt.Errorf("%s: missing effort vocabulary or recommendation", row.ID)
			}
		default:
			return nil, fmt.Errorf("%s: invalid effort support", row.ID)
		}
	}
	return rows, nil
}

// Render preserves catalog order within each vendor and replaces only the
// marked slice elements. Quoting every data value keeps input out of Go syntax.
func Render(path string, source []byte, rows []Row) ([]byte, error) {
	before, rest, found := strings.Cut(string(source), begin+"\n")
	_, after, closed := strings.Cut(rest, end)
	if !found || !closed || bytes.Count(source, []byte(begin)) != 1 || bytes.Count(source, []byte(end)) != 1 {
		return nil, fmt.Errorf("%s: expected one generated block", path)
	}
	vendor := bindingVendor(path)
	prefix, systems, support := "", "[]string", "Effort"
	if filepath.Base(path) == "models.go" {
		prefix, systems, support = "vendorplugin.", "[]agentic.SystemID", "agentic.EffortSupport"
	}
	var out strings.Builder
	// Format a temporary declaration so unrelated source stays byte-identical.
	out.WriteString("package generated\nvar models = []Model{\n" + begin + "\n")
	for _, row := range rows {
		if row.Vendor != vendor {
			continue
		}
		fmt.Fprintf(&out, "{\nID: %q,\nDescription: %q,\n", row.ID, row.Description)
		fmt.Fprintf(&out, "Unmeasured: &%sUnmeasuredClaim{\nKind: \"unmeasured\", AsOf: %q,\nSource: %q,\nObservation: %q,\n},\n", prefix, row.AsOf, row.Source, row.Observation)
		fmt.Fprintf(&out, "Lifecycle: %q,\nEffort: %sEffortDeclaration{", row.Lifecycle, prefix)
		if row.Effort.Support == "required" {
			fmt.Fprintf(&out, "Support: %sRequired, Vocabulary: %#v, Recommended: %q", support, row.Effort.Vocabulary, row.Effort.Recommended)
		} else {
			fmt.Fprintf(&out, "Support: %sNone", support)
		}
		out.WriteString("},\n")
		if row.ContextWindowTokens != 0 {
			fmt.Fprintf(&out, "ContextWindowTokens: %d,\n", row.ContextWindowTokens)
		}
		fmt.Fprintf(&out, "Systems: %s,\n", strings.Replace(fmt.Sprintf("%#v", row.Systems), "[]string", systems, 1))
		if prefix != "" {
			fmt.Fprintf(&out, "Publisher: %q,\n", row.Publisher)
		} else if row.Publisher != "" {
			return nil, fmt.Errorf("%s: benchdata cannot declare a publisher", row.ID)
		}
		out.WriteString("},\n")
	}
	out.WriteString(end + "\n}\n")
	formatted, err := format.Source([]byte(out.String()))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	_, block, _ := strings.Cut(string(formatted), begin)
	block, _, _ = strings.Cut(block, end)
	return []byte(before + begin + block + end + after), nil
}
