<!-- axiloom-spec-sync: key=CONF-001 type=conformance state=accepted rev_no=1 rev_id=rev_uan3gclmopgyjjqgy4uvivuhoq -->

> **Key:** `CONF-001` · **Type:** `conformance` · **State:** `accepted` · **Support:** `supported` · **Revision:** `r1` (`rev_uan3gclmopgyjjqgy4uvivuhoq`)
> **Grounded On:** [SPEC-001](./SPEC-001.md)

# CONF-001: 3-Facet Agent Runtime Contracts Conformance Suite (SPEC-001)

- **Governing SPEC:** `SPEC-001` (`HP-FACET-001..009`), `REG-001`
- **Vector Paths (`props.vector_path`):** `pkg/harnessapi/api_test.go,pkg/harnessregistry/registry_test.go,pkg/launchspec/launchspec_test.go,pkg/sessiondriver/driver_test.go,pkg/agentic/testdata/curator-launch-env-fragment-v4/index.json`
- **Runner Tool (`props.runner_tool`):** `TOOL-001` (`go test -race -count=1 ./pkg/harnessapi/... ./pkg/harnessregistry/... ./pkg/launchspec/... ./pkg/interactiverun/... ./pkg/sessiondriver/... ./pkg/agentic/...`)

## Positive & Negative Test Vectors
1. **ManagedHome Layout & Transport:** Verify `env` vs `flag` (`--gemini_dir`) home layouts, `ForbiddenHomeBasename` rejection, and closed `CapabilitySet` reporting across all registered adapters.
2. **LaunchSpec Compilation & Overrides:** Verify `launch-spec/v1` strict decoding (`DisallowUnknownFields`), `BackendNative` default, sticky vs `--once` override separation, and `seat-runtime/v1` resume resolution.
3. **SessionDriver Bounds & Corpus:** Verify `Validate()` rejects `>MaxActions`, `>MaxFacts`, `>MaxWrite`, `>MaxCheckpoint`, and unsupported `Fork` lifecycle; verify `adaptercorpus` round-trip and corruption rejection on Claude & Codex drivers.
