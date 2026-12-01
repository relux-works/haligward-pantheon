package harnessregistry

import (
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/agy"
	"github.com/relux-works/haligward-pantheon/pkg/agentic/systems/kimi"
	"github.com/relux-works/haligward-pantheon/pkg/harnessapi"
)

// ManagedHomeSpecs returns the pure adapter-owned managed-home specifications
// admitted beyond the frozen legacy parity set.
func ManagedHomeSpecs() []harnessapi.ManagedHomeSpec {
	return []harnessapi.ManagedHomeSpec{
		agy.ManagedHomeSpec(),
		kimi.ManagedHomeSpec(),
	}
}

// ManagedHomeFlag returns the CLI flag used to relocate the managed home for a
// flag-transported harness, derived from its registered ManagedHomeSpec.
func ManagedHomeFlag(id harnessapi.ID) string {
	canonical := string(CanonicalID(id))
	for _, spec := range ManagedHomeSpecs() {
		if spec.ID == canonical || (spec.Alias != "" && spec.Alias == string(id)) {
			return spec.HomeFlag
		}
	}
	return ""
}
