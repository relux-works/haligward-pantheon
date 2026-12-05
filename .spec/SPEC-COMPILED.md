# Haligward Pantheon — Unified Compiled Specification

- **Project ID:** `proj_tytr4p7oogmkymvrrw4tsq7scy`
- **Board Sequence (`board_seq`):** `55`
- **Published Nodes:** `8` (`10` support edges)

## Table of Contents

- **1. Root Axioms (Foundational Invariants)**
  - [`AXIOM-001` — AXIOM-001: Haligward Pantheon Foundation — Isolated Multi-Harness Runtime Adaptation & Provider-Neutral Boundary](./specs/AXIOM-001.md) (`accepted`)
- **3. Normative Specifications (RFC 2119 / RFC 8174)**
  - [`SPEC-001` — SPEC-001: 3-Facet Agent Runtime Contracts (ManagedHome, LaunchSpec, SessionDriver)](./specs/SPEC-001.md) (`accepted`)
  - [`SPEC-002` — SPEC-002: ProviderQuota, CapabilityDrift & Sliding [current-2..current] CLI Version Policy](./specs/SPEC-002.md) (`accepted`)
  - [`SPEC-003` — SPEC-003: RuntimeProvider Closed JSON CLI Wire Contract (cmd/haligward-pantheon)](./specs/SPEC-003.md) (`accepted`)
- **5. SSOT Registries & Schemas**
  - [`REG-001` — REG-001: Haligward Pantheon Closed Schema, Capability, Drift & Refusal Code Registry](./specs/REG-001.md) (`accepted`)
- **7. Executable Conformance Suites**
  - [`CONF-001` — CONF-001: 3-Facet Agent Runtime Contracts Conformance Suite (SPEC-001)](./specs/CONF-001.md) (`accepted`)
  - [`CONF-002` — CONF-002: ProviderQuota, CapabilityDrift & Sliding Version Policy Conformance Suite (SPEC-002)](./specs/CONF-002.md) (`accepted`)
  - [`CONF-003` — CONF-003: RuntimeProvider Closed JSON CLI Wire Contract Conformance Suite (SPEC-003)](./specs/CONF-003.md) (`accepted`)

---

## 1. Root Axioms (Foundational Invariants)

### AXIOM-001: Haligward Pantheon Foundation — Isolated Multi-Harness Runtime Adaptation & Provider-Neutral Boundary

- **Key:** `AXIOM-001` · **Type:** `axiom` · **State:** `accepted` · **Support:** `supported` · **Depth:** `0` · **Revision:** `r1` (`rev_busexn7nlnxuxhwl6ex3fnylcq`)
- **Supports:** `SPEC-001`, `SPEC-002`

Normative root axiom for Haligward Pantheon (github.com/relux-works/haligward-pantheon): all agent harness adaptation, 3-facet runtime projection (ManagedHome, LaunchSpec, SessionDriver), quota observation, capability-drift detection, and CLI version-window enforcement MUST live behind closed, deterministic, provider-neutral contracts. External consumers (profile curators, supervised session hosts, OS seat managers, capability proxies, egress firewalls) are strictly out of scope and MUST integrate solely through the versioned RuntimeProvider CLI wire contract.

---

## 3. Normative Specifications (RFC 2119 / RFC 8174)

### SPEC-001: 3-Facet Agent Runtime Contracts (ManagedHome, LaunchSpec, SessionDriver)

- **Key:** `SPEC-001` · **Type:** `spec` · **State:** `accepted` · **Support:** `supported` · **Depth:** `1` · **Revision:** `r1` (`rev_vpvh6h24sm5qel2h4z2hdje3lm`)
- **Grounded On:** `AXIOM-001`
- **Supports:** `CONF-001`, `REG-001`, `SPEC-003`

# SPEC-001: 3-Facet Agent Runtime Contracts (ManagedHome, LaunchSpec, SessionDriver)

## 1. Abstract, Scope & Non-Goals
This specification defines the normative 3-facet runtime adaptation model implemented by Haligward Pantheon: (1) **ManagedHome** layout, credential metadata, instruction/skill/MCP projection, and release probing (`pkg/harnessapi`, `pkg/harnessregistry`); (2) **LaunchSpec** declarative session-launch compilation and runtime snapshot resolution (`pkg/launchspec`, `pkg/interactiverun`); and (3) **SessionDriver** protocol-state machines for persistent agent sessions (`pkg/sessiondriver` and concrete harness drivers).

The key words `MUST`, `MUST NOT`, `REQUIRED`, `SHALL`, `SHOULD`, and `MAY` are to be interpreted as described in RFC 2119 and RFC 8174.

**Non-Goals & Out-of-Scope Boundaries:** Profile composition/materialization (e.g., an external profile curator such as `haligward`), supervised process hosting and PTY/tmux multiplexing (e.g., an external session host such as `haligward-sanctuary`), OS-level user isolation (e.g., a seat provider), credential-injecting network proxies, and egress firewalls are strictly **out of scope** for this project and interact solely through the abstract contracts defined in this specification and `SPEC-003`.

## 2. Terminology & Numbered Rule Inventory
- `HP-FACET-001` (`decided`): Every registered runtime system MUST expose a canonical lowercase system identifier (`CanonicalID`), closed `AdapterAPIVersionV1 = 1`, and explicit `CapabilitySet` bitmask (`ManagedHome`, `InstructionOutput`, `SkillProjection`, `NativeSkillDiscovery`, `MCPInspection`, `NativeMCPWrite`, `ProjectContextOutput`, `HomeLease`, `CredentialMetadata`, `TrustObservation`, `ReleaseProbing`).
- `HP-FACET-002` (`decided`): A runtime system MUST declare its home transport mode as either `env` (environment variable such as `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `XDG_CONFIG_HOME`) or `flag` (CLI directory flag such as `--gemini_dir`); `HomeTransport` MUST NOT be silently inferred at launch time.
- `HP-FACET-003` (`decided`): Every `ManagedHomeSpec` MUST declare `ForbiddenHomeBasename`, `RootTarget`, `SkillsDir`, allowed instruction `Forms` (`monolithic`, `referenced`), `DefaultForm`, `MCPFilename`/`MCPFormat`, `ForbiddenMCPEnvNames`, `Passthrough`, `Shadows`, and credential store constraints (`ForcedCredentialStore`, `ForcedCredentialEnvVar`, `ForcedCredentialEnvValue`, `RequireLiveNativeCredentialTarget`).
- `HP-FACET-004` (`decided`): `LaunchSpec` (`launch-spec/v1`) MUST validate `seat` (`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`), non-empty `harness`, closed `backend` (`native` default | `tmux`), closed `permissions` (`default` | `accept_edits` | `bypass` | `plan` | `native`), closed `resume` (`last` | `new` | explicit session ID), and compile deterministically into concrete CLI `argv` + `env` via `LaunchSpec.Compile`.
- `HP-FACET-005` (`decided`): `LaunchSpec.ApplyOverrides` MUST distinguish sticky overrides (persisted to `launch.json`) from `--once` overrides (applied in memory only) and MUST NOT mutate `runtime.json` (`seat-runtime/v1`) during dry-run compilation.
- `HP-FACET-006` (`decided`): Every `SessionDriver` MUST implement `Descriptor()`, `Begin()`, `Prepare(Input)`, `Observe(Chunk)`, and `Snapshot()`, strictly bounding every `Transition` to `MaxActions = 4`, `MaxFacts = 16`, `MaxWrite = 4096` bytes, and `MaxCheckpoint = 8192` bytes.
- `HP-FACET-007` (`decided`): `SessionDriver` implementations MUST validate every emitted `Transition` against `sessiondriver.Validate(Descriptor, Transition)`, failing closed on unknown `InputMode`, unsupported `Lifecycle`, or out-of-bounds write/checkpoint frames.
- `HP-FACET-008` (`decided`): Concrete harness adapters MUST NOT hardcode legacy third-party engine directories (e.g., `~/.curator/catalog.toml` or `curator-engines`); local inference endpoints MUST be resolved strictly via explicit operator configuration or environment bindings.
- `HP-FACET-009` (`open`): Multi-session fork trees with shared copy-on-write transcripts remain `open`; implementations MUST fail closed with `ErrUnsupported` when `Lifecycle == Fork` is requested on a driver whose `Descriptor.SupportsLifecycle` returns `false`.

## 3. State Machine, Verdict Semantics & Data Model
### Three-Valued Verdict Semantics
- **`Admit`:** Request matches a registered canonical `ID`, passes `LaunchSpec.Validate()`, satisfies capability and version-window checks, and produces a bounded `HomeLayout` / `SeedPlan` / `interactiverun.Result` / `Transition`.
- **`Refuse`:** Unknown system ID, unsupported `APIVersion`, missing capability, forbidden home basename, invalid `LaunchSpec` field, or `SessionDriver` invariant violation MUST fail closed with a deterministic refusal code and zero side effects.
- **`Close`:** `SessionDriver` transitions reaching `Activity == SecurityStop` or terminal `TurnFailed`/`TurnInterrupted` close active turn submission until explicit recovery or new session creation.

### Core Data Models
- **`ManagedHomeSpec`:** `{id, alias, home_transport ("env"|"flag"), home_flag, env_var, managed_only, native_default_dir, forbidden_home_basename, root_target, skills_dir, forms, default_form, mcp_filename, mcp_format, forbidden_mcp_env_names, passthrough, shadows, forced_credential_store, forced_credential_env_var, forced_credential_env_value}`.
- **`LaunchSpec` (`launch-spec/v1`):** `{version, seat, environment, harness, model, effort, permissions, cwd, workspaces[], resume, supervisor, backend, tags[]}`.
- **`RuntimeSnapshot` (`seat-runtime/v1`):** `{version, seat, last_session_id, last_harness, last_model, last_effort, updated_at}`.
- **`SessionDriver.Transition`:** `{view: {activity, session_id, turn_id, input_state}, actions[<=4], facts[<=16], attention[], usage, checkpoint[<=8192B]}` where `activity` in `{unknown, idle, busy, draft, approval, security_stop}` and `facts[].kind` in `{input_accepted, turn_completed, turn_failed, turn_interrupted}`.

## 4. Closed Wire / CLI / Config Contract & Deterministic Refusal Codes
- All adapter identifiers and flag vocabularies are closed inside `pkg/harnessregistry` and `pkg/agentic/systems/*`.
- `LaunchSpec` files MUST be decoded strictly (`DisallowUnknownFields`); unknown fields MUST be refused with `ErrInvalidSpec`.
- **Deterministic Refusal Codes:** `unknown_id`, `api_version_unsupported`, `capability_unsupported`, `probe_spec_unsupported`, `runtime_missing`, `registry_mismatch`, `operation_not_ported`, `invalid_spec`, `invalid_seat`, `invalid_runtime`, `unsupported_lifecycle`, `unsupported_input_mode`, `transition_bounds_exceeded`.
- **Bounded Limits:** `harnessvalue.MaxItems`, `MaxPathBytes`, `MaxTextBytes`; `ProbeTimeoutV1`; `sessiondriver.MaxWrite = 4096`, `MaxCheckpoint = 8192`, `codex/sessiondriver.MaxFrame = 65536`.

## 5. Honest Threat Model & Security Invariants
- **Host/Home Confusion:** A misconfigured or untrusted `ManagedHome` path matching `ForbiddenHomeBasename` could leak or overwrite operator dotfiles. Mitigation: `HomeLayout` and `Preflight` MUST refuse forbidden basenames and unvalidated relative paths.
- **Argv / Env Injection:** Untrusted `LaunchSpec` model/effort/workspace values MUST NOT be interpolated through a shell; `LaunchSpec.Compile` MUST emit explicit `argv[]` arrays and validate flags via `internal/argvguard`.
- **Credential Exposure:** `ManagedHomeSpec` declares credential-store constraints and passthrough metadata ONLY; Pantheon MUST NEVER read macOS Keychain, copy raw secrets into `LaunchSpec`, or log credential bytes into `SessionDriver` checkpoints.
- **Residual Risk:** Pantheon translates intent into argv/protocol frames; actual OS process sandboxing and network egress containment belong to out-of-scope host/seat/proxy/firewall layers.

## 6. Conformance Matrix & Verification Gates
| Rule IDs | Verification Target | Conformance Suite |
|---|---|---|
| `HP-FACET-001..003` | `pkg/harnessapi`, `pkg/harnessregistry`, `pkg/agentic/systems/*` | `CONF-001` |
| `HP-FACET-004..005` | `pkg/launchspec/launchspec_test.go`, `pkg/interactiverun` | `CONF-001` |
| `HP-FACET-006..009` | `pkg/sessiondriver`, `pkg/sessiondriver/adaptercorpus`, `systems/{claude,codex}/sessiondriver` | `CONF-001` |
- Gate: `go vet ./... && go test -race -count=1 ./pkg/harnessapi/... ./pkg/harnessregistry/... ./pkg/launchspec/... ./pkg/interactiverun/... ./pkg/sessiondriver/... ./pkg/agentic/...`.

---

### SPEC-002: ProviderQuota, CapabilityDrift & Sliding [current-2..current] CLI Version Policy

- **Key:** `SPEC-002` · **Type:** `spec` · **State:** `accepted` · **Support:** `supported` · **Depth:** `1` · **Revision:** `r1` (`rev_zjefjxdmsvolelk26xb2fuoqq4`)
- **Grounded On:** `AXIOM-001`
- **Supports:** `CONF-002`, `REG-001`, `SPEC-003`

# SPEC-002: ProviderQuota, CapabilityDrift & Sliding [current-2..current] CLI Version Policy

## 1. Abstract, Scope & Non-Goals
This specification defines: (1) **ProviderQuota** (`pkg/providerquota`) pull/push quota observation, locked atomic storage, router projection, and refusal semantics across supported harnesses; (2) **CapabilityDrift** (`pkg/capabilitydrift`) live CLI release, `--help` flag/subcommand, and bundled schema inspection; and (3) the **Sliding `[current-2..current]` CLI Version Support Policy** (`HP-VER-001`, `HP-VER-002`) banning brittle exact/max minor version pins while enforcing clean major-version cutovers.

The key words `MUST`, `MUST NOT`, `REQUIRED`, `SHALL`, `SHOULD`, and `MAY` are to be interpreted as described in RFC 2119 and RFC 8174.

**Non-Goals & Out-of-Scope Boundaries:** Scheduled fleet polling, binary upgrading, or routing policy enforcement across workstations belong to external operator/fleet orchestrators (strictly **out of scope**). Pantheon owns solely the deterministic observation, comparison, storage, and diagnostic contracts.

## 2. Terminology & Numbered Rule Inventory
- `HP-QUOTA-001` (`decided`): Every `QuotaRecord` (`schema_version = 1`) MUST record `state` in `{exact, percent_only, last_observed, not_supported, unavailable}`, `auth_status` in `{yes, no, unknown}`, `update_kind` in `{pull, push, failed}`, `observed_at` (RFC 3339 UTC), `ttl_seconds` (default `DefaultTTLS = 600`), bounded `failures` (`<= MaxFailures = 16`), and deterministic `WindowsDigest`.
- `HP-QUOTA-002` (`decided`): `providerquota.Store` MUST guard concurrent reads/writes using a lockfile (`LockFile`) with stale-lock recovery only after `DeadLockAge = 30s`, atomic temp-file rename writes, and clock-skew validation bounded by `ClockTolerance = 30s`.
- `HP-QUOTA-003` (`decided`): Quota probes (`Reader.QuotaPlan`) MUST execute strictly in `ScratchCwd` without mutating user workspaces, MUST resolve binaries via `BinaryFS` (rejecting broken/untrusted symlinks), and MUST sanitize all error text via `SafeText` so zero tokens or cookies leak into `QuotaRecord`.
- `HP-QUOTA-004` (`decided`): `QuotaRecord.RouterProjection()` MUST project deterministic availability summaries for external consumers without exposing raw provider HTTP payloads or credentials.
- `HP-VER-001` (`decided`): Runtime adapters MUST NOT pin an exact CLI release or reject minor upgrades within the active major line. Every tracked harness MUST define a `VersionWindow{System, CurrentRelease, MinWindowRelease, FeatureFloorRelease, MaxReleaseExclusive}` supporting `[current - 2 .. current]` minor versions (or explicit feature floor) and rejecting `>= MaxReleaseExclusive` on a major bump (`major_version_cutover`).
- `HP-VER-002` (`decided`): `EvaluateRelease(window, detected)` MUST classify: empty release -> `release_undetected` (`warn`); malformed semver -> `release_unparseable` (`warn`); `detected >= MaxReleaseExclusive` -> `major_version_cutover` (`error`); `detected < FeatureFloorRelease` -> `below_feature_floor` (`error`); `detected < MinWindowRelease` -> `out_of_sliding_window` (`warn`); otherwise `SeverityOK`.
- `HP-VER-003` (`decided`): `ProbeHarness` / `ProbeAll` MUST execute live release probing, `--help` flag/subcommand verification, and bundled schema checks (e.g., Codex `debug models --bundled`), emitting structured `DriftFinding` codes (`capability_drift_missing_flag`, `capability_drift_missing_subcommand`, `capability_drift_schema`) rather than crashing silently when upstream CLIs evolve.
- `HP-VER-004` (`decided`): `EnrichReleaseError(envID, detected, err)` MUST annotate downstream launch failures with version-window/drift remediation hints whenever `detected` falls outside the active window or triggers major cutover.

## 3. State Machine, Verdict Semantics & Data Model
### Verdict Semantics
- **`Admit`:** `QuotaRecord` passes `Validate()`, or `CapabilityDrift.HarnessReport` reports zero `SeverityError` findings (`SeverityOK` or advisory `SeverityWarn`).
- **`Refuse`:** Missing/corrupt `QuotaRecord` (`ErrAbsent`), active lock contention (`ErrLocked`), invalid timestamp/schema (`Refusal`), `major_version_cutover`, `below_feature_floor`, or `unknown_harness` MUST fail closed with structured diagnostic findings.
- **`Close`:** Records older than `observed_at + ttl_seconds` degrade from `exact`/`percent_only` to `last_observed` or trigger a fresh pull without fabricating quota availability.

### Closed Data Models
- **`VersionWindow`:** `{system, current_release, min_window_release, feature_floor_release, max_release_exclusive}`.
  - Reference baselines: `agy` (`1.5.16..1.5.21`, `<2.0.0`), `claude` (`2.1.312..2.1.333`, `<3.0.0`), `codex` (`0.170.0..0.172.0`, floor `0.163.0`, `<1.0.0`), `kimi` (`2.6.3..2.8.1`, `<3.0.0`).
- **`DriftFinding`:** `{code, severity ("ok"|"warn"|"error"), detail, hint}`.
- **`HarnessReport`:** `{system, binary, detected_release, window, severity, findings[]}`.
- **`QuotaRecord`:** `{schema_version: 1, system, account_key, state, auth_status, update_kind, observed_at, ttl_seconds, windows[], credits, failures[<=16]}`.

## 4. Closed Wire / CLI / Config Contract & Deterministic Refusal Codes
- All semver triples MUST parse via `internal/releasegrammar.ParseReleaseTriple` (`MAJOR.MINOR.PATCH`).
- **Closed Finding & Refusal Codes:**
  - Drift: `release_undetected`, `release_unparseable`, `major_version_cutover`, `below_feature_floor`, `out_of_sliding_window`, `unknown_harness`, `release_probe_failed`, `help_probe_failed`, `capability_drift_missing_flag`, `capability_drift_missing_subcommand`, `capability_drift_schema`.
  - Quota: `ErrAbsent`, `ErrLocked`, `quota_invalid_schema`, `quota_clock_skew`, `quota_binary_unresolved`, `quota_parse_failed`.
- CLI exposure: `haligward-pantheon drift [--harness <id>] [--json]` (defined normatively in `SPEC-003`).

## 5. Honest Threat Model & Security Invariants
- **Browser/Auth Side Effects During Probes:** Probing CLI `--version` and `--help` MUST pass non-interactive flags and MUST NOT trigger interactive OAuth login flows or read operator Keychains.
- **Secret Scrubbing:** `QuotaRecord` files stored on disk MUST NOT contain OAuth bearer tokens, session cookies, or raw HTTP `Authorization` headers; `SafeText` truncates and strips sensitive substrings before persistence.
- **Stale Lock DoS:** Crashed quota probes leave lockfiles; `Store.Acquire` bounds lock staleness strictly to `DeadLockAge = 30s` and rejects symlink lockfiles.

## 6. Conformance Matrix & Verification Gates
| Rule IDs | Verification Target | Conformance Suite |
|---|---|---|
| `HP-QUOTA-001..004` | `pkg/providerquota/*_test.go`, `pkg/providerlimits/*_test.go` | `CONF-002` |
| `HP-VER-001..004` | `pkg/capabilitydrift/drift_test.go`, `internal/releasegrammar/*_test.go`, `pkg/agentic/systems/*/policy.go` | `CONF-002` |
- Gate: `go vet ./... && go test -race -count=1 ./pkg/providerquota/... ./pkg/providerlimits/... ./pkg/capabilitydrift/... ./internal/releasegrammar/...`.

---

### SPEC-003: RuntimeProvider Closed JSON CLI Wire Contract (cmd/haligward-pantheon)

- **Key:** `SPEC-003` · **Type:** `spec` · **State:** `accepted` · **Support:** `supported` · **Depth:** `2` · **Revision:** `r1` (`rev_nayvzywlr5zn6hwckpyzgxcyie`)
- **Grounded On:** `SPEC-001`, `SPEC-002`
- **Supports:** `CONF-003`, `REG-001`

# SPEC-003: RuntimeProvider Closed JSON CLI Wire Contract (cmd/haligward-pantheon)

## 1. Abstract, Scope & Non-Goals
This specification defines the closed, versioned, language-agnostic **RuntimeProvider CLI Wire Contract** (`runtime-provider/v1`) exposed by `cmd/haligward-pantheon` so that any external consumer (such as a profile curator like `haligward` or a supervised session host like `haligward-sanctuary`) can query harness capabilities, detect CLI drift, plan managed homes, compile launch specs, and drive interactive/persistent sessions **strictly over subprocess JSON stdin/stdout** with **zero Go module compile-time coupling**.

The key words `MUST`, `MUST NOT`, `REQUIRED`, `SHALL`, `SHOULD`, and `MAY` are to be interpreted as described in RFC 2119 and RFC 8174.

**Non-Goals & Out-of-Scope Boundaries:** Provider selection, machine configuration (`providers.runtime_provider`), profile composition, OS seat user management, supervised session persistence, and capability proxies are strictly **out of scope** for Haligward Pantheon. Any alternative provider binary (including test mocks such as `figantheon`) implementing this wire contract is a valid drop-in replacement.

## 2. Terminology & Numbered Rule Inventory
- `HP-WIRE-001` (`decided`): Every `RuntimeProvider` CLI MUST implement the closed 5-subcommand surface: `capabilities`, `drift`, `home-plan`, `launch-compile`, and `driver`, plus `version` / `--help`.
- `HP-WIRE-002` (`decided`): All structured responses MUST be written exclusively to `stdout` as UTF-8 JSON with envelope `{"protocol":"runtime-provider/v1","ok":true|false,"result":...,"error":{"code":"...","message":"..."}}`; human diagnostics MUST be written strictly to `stderr`.
- `HP-WIRE-003` (`decided`): Request payloads supplied via `stdin` (or `--input <path>`) MUST be decoded with strict unknown-field rejection (`DisallowUnknownFields`) and bounded to `<= 256 KiB` per invocation (or per NDJSON frame in `driver` streaming mode).
- `HP-WIRE-004` (`decided`): `capabilities` MUST return the complete closed catalog of supported runtime systems (`id`, `canonical_id`, `aliases`, `capabilities[]`, `managed_home_spec`, `version_window`) deterministically sorted by canonical `id`.
- `HP-WIRE-005` (`decided`): `drift` MUST accept optional `--harness <id>` (default: all) and return `capabilitydrift.Report` (`severity`, `harnesses[]`, `findings[]`), exiting `0` on `ok`/`warn` and `1` when `--strict` is set and any `SeverityError` finding exists.
- `HP-WIRE-006` (`decided`): `home-plan` MUST accept a closed JSON request (`{harness, home, form, mode, action: "home_spec"|"preflight"|"seed_plan"|"project_context"|"status"|"drift", snapshot, request}`) and return the exact `ManagedHomeSpec`, `HomeLayout`, `SeedPlan`, `ProjectContextPlan`, `Status`, `DriftReport`, or `Refusal[]` without mutating disk directly.
- `HP-WIRE-007` (`decided`): `launch-compile` MUST accept a closed JSON request (`{spec: LaunchSpec, runtime?: RuntimeSnapshot, overrides?: Overrides, options?: CompileOptions}`) and return `{argv[], env{}, cwd, binary, effective_spec, banner, resume_applied, session_id}` deterministically without spawning the target agent CLI.
- `HP-WIRE-008` (`decided`): `driver` MUST run a persistent NDJSON request/response loop over `stdin`/`stdout` supporting `{op: "descriptor"|"begin"|"prepare"|"observe"|"snapshot"|"notice_encode"|"notice_applied"}` bound to a single driver (`--driver <name>`, optional `--config <json>`), returning bounded `sessiondriver.Transition` or `NoticeAdapter` frames until `stdin` EOF.
- `HP-WIRE-009` (`decided`): Exit codes MUST be deterministic: `0` (`ok`), `1` (domain refusal / validation failure with structured `error.code` on stdout), `2` (CLI usage / unknown subcommand / malformed JSON request).

## 3. State Machine, Verdict Semantics & Data Model
### One-Shot Subcommands (`capabilities`, `drift`, `home-plan`, `launch-compile`)
`Idle -> DecodeRequest -> Dispatch -> EmitJSONEnvelope -> Exit(0|1|2)`

### Streaming Subcommand (`driver`)
`Init(OpenDriver) -> Ready -> {ReadNDJSONLine -> Dispatch(begin|prepare|observe|snapshot|notice_*) -> WriteNDJSONEnvelope}* -> EOF -> Exit(0)`

### Three-Valued Verdict Semantics
- **`Admit`:** Valid JSON request for a known harness/driver -> `{"protocol":"runtime-provider/v1","ok":true,"result":{...}}`, exit `0`.
- **`Refuse`:** Unknown harness/driver, unknown JSON field, oversized frame (>256 KiB), invalid `LaunchSpec`, or domain refusal -> `{"protocol":"runtime-provider/v1","ok":false,"error":{"code":"...","message":"..."}}`, exit `1` (or `2` on CLI syntax error).
- **`Close`:** `driver` closes cleanly with exit `0` upon `stdin` EOF or explicit `{"op":"close"}`.

## 4. Closed Wire / CLI / Config Contract & Deterministic Refusal Codes
### Subcommand Invocation Contract
```text
haligward-pantheon capabilities [--harness <id>]
haligward-pantheon drift [--harness <id>] [--strict]
haligward-pantheon home-plan [--input <file|->]
haligward-pantheon launch-compile [--input <file|->]
haligward-pantheon driver --driver <name> [--mode synthetic|work-reference] [--config <json>]
```
### Deterministic Wire Refusal Codes
- `unknown_command`, `invalid_request_json`, `request_too_large`, `unknown_harness`, `unknown_driver`, `invalid_launch_spec`, `invalid_home_request`, `unsupported_driver_op`, `driver_init_failed`, `driver_transition_failed`, `capability_drift_error`.

## 5. Honest Threat Model & Security Invariants
- **Zero Side-Effect Compilation:** `capabilities`, `home-plan`, and `launch-compile` MUST be pure/read-only (except non-interactive `--version`/`--help` probes in `drift`) and MUST NEVER execute target agent binaries, write user homes, or read macOS Keychain.
- **Process Boundary Safety:** Because consumers invoke `RuntimeProvider` as an external subprocess, a rogue or buggy adapter cannot corrupt the consumer's Go heap or smuggle hidden in-process imports. Consumers MUST pass explicit `argv` (never shell strings) and enforce subprocess timeouts.
- **Clean stdout Framing:** Diagnostic logs MUST NEVER pollute `stdout`; parsers MUST reject non-JSON stdout lines fail-closed.

## 6. Conformance Matrix & Verification Gates
| Rule IDs | Verification Target | Conformance Suite |
|---|---|---|
| `HP-WIRE-001..005` | `capabilities` & `drift` CLI JSON envelopes, exit codes, strict mode | `CONF-003` |
| `HP-WIRE-006..007` | `home-plan` & `launch-compile` positive/negative vectors, unknown-field refusal | `CONF-003` |
| `HP-WIRE-008..009` | `driver` NDJSON loop (`json-fixture`, `claude`, `codex` drivers), bounded frames, EOF close | `CONF-003` |
- Drop-in replaceability gate: mock provider `figantheon` implementing `runtime-provider/v1` passes consumer integration suites in out-of-scope consumers.
- Gate: `go vet ./... && go test -race -count=1 ./cmd/haligward-pantheon/...`.

---

## 5. SSOT Registries & Schemas

### REG-001: Haligward Pantheon Closed Schema, Capability, Drift & Refusal Code Registry

- **Key:** `REG-001` · **Type:** `registry` · **State:** `accepted` · **Support:** `supported` · **Depth:** `3` · **Revision:** `r1` (`rev_j5cvvbthbdpovv6xl7lezgqdhq`)
- **Grounded On:** `SPEC-001`, `SPEC-002`, `SPEC-003`

# REG-001: Haligward Pantheon Closed Schema, Capability, Drift & Refusal Code Registry

## 1. Abstract & Registry Governance
This closed registry is the machine-readable single source of truth (SSOT) for all identifiers, protocol versions, bounds, drift codes, and refusal codes in Haligward Pantheon (`SPEC-001`, `SPEC-002`, `SPEC-003`). Implementations MUST NOT silently repair, alias, or accept unlisted identifiers.

The key words `MUST`, `MUST NOT`, and `REQUIRED` follow RFC 2119 and RFC 8174.

## 2. Closed Schema & Protocol Versions
| Artifact / Wire Protocol | Closed Identifier | Governing SPEC |
|---|---|---|
| RuntimeProvider CLI Wire | `runtime-provider/v1` | `SPEC-003` |
| Adapter API | `AdapterAPIVersionV1` (`1`) | `SPEC-001` |
| LaunchSpec | `launch-spec/v1` | `SPEC-001` |
| Seat Runtime Snapshot | `seat-runtime/v1` | `SPEC-001` |
| SessionDriver Protocol | `Version = 1` | `SPEC-001` |
| ProviderQuota Record | `SchemaVersion = 1` | `SPEC-002` |

## 3. Closed Registered Systems & Capabilities
- **Registered Harness Adapters (`pkg/harnessregistry`):** `claude`, `codex`, `cursor`, `gemini`, `muse`, `opencode`, `pi`, `windsurf`, plus `ManagedHomeSpecs` for `agy` (`antigravity`, `HomeTransport = "flag"`, `HomeFlag = "--gemini_dir"`) and `kimi` (`kimi_code`).
- **Closed `Capability` Enum (`pkg/harnessapi`):** `ManagedHome`, `InstructionOutput`, `SkillProjection`, `NativeSkillDiscovery`, `MCPInspection`, `NativeMCPWrite`, `ProjectContextOutput`, `HomeLease`, `CredentialMetadata`, `TrustObservation`, `ReleaseProbing`.
- **Closed `HomeTransport` Enum:** `env`, `flag`.
- **Closed `LaunchSpec.Backend` Enum:** `native` (default), `tmux`.
- **Closed `SessionDriver.Activity` Enum:** `unknown`, `idle`, `busy`, `draft`, `approval`, `security_stop`.
- **Closed `SessionDriver.InputMode` Enum:** `next_turn`, `steer`, `interrupt`, `request_exit`, `set_native_goal`, `clear_native_goal`.
- **Closed `ProviderQuota.State` Enum:** `exact`, `percent_only`, `last_observed`, `not_supported`, `unavailable`.

## 4. Closed Bounds & Refusal Codes
- **Bounds:** `MaxActions = 4`, `MaxFacts = 16`, `MaxWrite = 4096` B, `MaxCheckpoint = 8192` B, `codex.MaxFrame = 65536` B, `WireMaxFrame = 262144` B, `DefaultTTLS = 600` s, `ClockTolerance = 30` s, `DeadLockAge = 30` s, `MaxFailures = 16`.
- **Adapter & Launch Refusals:** `unknown_id`, `api_version_unsupported`, `capability_unsupported`, `probe_spec_unsupported`, `runtime_missing`, `registry_mismatch`, `operation_not_ported`, `invalid_spec`, `invalid_seat`, `invalid_runtime`, `unsupported_lifecycle`, `unsupported_input_mode`, `transition_bounds_exceeded`.
- **Drift Findings:** `release_undetected`, `release_unparseable`, `major_version_cutover`, `below_feature_floor`, `out_of_sliding_window`, `unknown_harness`, `release_probe_failed`, `help_probe_failed`, `capability_drift_missing_flag`, `capability_drift_missing_subcommand`, `capability_drift_schema`.
- **CLI Wire Refusals (`runtime-provider/v1`):** `unknown_command`, `invalid_request_json`, `request_too_large`, `unknown_harness`, `unknown_driver`, `invalid_launch_spec`, `invalid_home_request`, `unsupported_driver_op`, `driver_init_failed`, `driver_transition_failed`, `capability_drift_error`.

---

## 7. Executable Conformance Suites

### CONF-001: 3-Facet Agent Runtime Contracts Conformance Suite (SPEC-001)

- **Key:** `CONF-001` · **Type:** `conformance` · **State:** `accepted` · **Support:** `supported` · **Depth:** `2` · **Revision:** `r1` (`rev_uan3gclmopgyjjqgy4uvivuhoq`)
- **Grounded On:** `SPEC-001`

# CONF-001: 3-Facet Agent Runtime Contracts Conformance Suite (SPEC-001)

- **Governing SPEC:** `SPEC-001` (`HP-FACET-001..009`), `REG-001`
- **Vector Paths (`props.vector_path`):** `pkg/harnessapi/api_test.go,pkg/harnessregistry/registry_test.go,pkg/launchspec/launchspec_test.go,pkg/sessiondriver/driver_test.go,pkg/agentic/testdata/curator-launch-env-fragment-v4/index.json`
- **Runner Tool (`props.runner_tool`):** `TOOL-001` (`go test -race -count=1 ./pkg/harnessapi/... ./pkg/harnessregistry/... ./pkg/launchspec/... ./pkg/interactiverun/... ./pkg/sessiondriver/... ./pkg/agentic/...`)

## Positive & Negative Test Vectors
1. **ManagedHome Layout & Transport:** Verify `env` vs `flag` (`--gemini_dir`) home layouts, `ForbiddenHomeBasename` rejection, and closed `CapabilitySet` reporting across all registered adapters.
2. **LaunchSpec Compilation & Overrides:** Verify `launch-spec/v1` strict decoding (`DisallowUnknownFields`), `BackendNative` default, sticky vs `--once` override separation, and `seat-runtime/v1` resume resolution.
3. **SessionDriver Bounds & Corpus:** Verify `Validate()` rejects `>MaxActions`, `>MaxFacts`, `>MaxWrite`, `>MaxCheckpoint`, and unsupported `Fork` lifecycle; verify `adaptercorpus` round-trip and corruption rejection on Claude & Codex drivers.

---

### CONF-002: ProviderQuota, CapabilityDrift & Sliding Version Policy Conformance Suite (SPEC-002)

- **Key:** `CONF-002` · **Type:** `conformance` · **State:** `accepted` · **Support:** `supported` · **Depth:** `2` · **Revision:** `r1` (`rev_5nhn5fttvb6kdrc3a7abalz5ym`)
- **Grounded On:** `SPEC-002`

# CONF-002: ProviderQuota, CapabilityDrift & Sliding Version Policy Conformance Suite (SPEC-002)

- **Governing SPEC:** `SPEC-002` (`HP-QUOTA-001..004`, `HP-VER-001..004`), `REG-001`
- **Vector Paths (`props.vector_path`):** `pkg/providerquota/store_test.go,pkg/providerlimits/testdata/,pkg/capabilitydrift/drift_test.go,internal/releasegrammar/`
- **Runner Tool (`props.runner_tool`):** `TOOL-001` (`go test -race -count=1 ./pkg/providerquota/... ./pkg/providerlimits/... ./pkg/capabilitydrift/... ./internal/releasegrammar/...`)

## Positive & Negative Test Vectors
1. **ProviderQuota Store & Lock Safety:** Verify atomic writes, concurrent lock contention (`ErrLocked`), stale lock recovery after `DeadLockAge`, `ClockTolerance` rejection, and `SafeText` scrubbing.
2. **Sliding Version Window (`HP-VER-001..002`):** Verify in-window minor upgrades pass (`SeverityOK`), `< MinWindowRelease` emits `out_of_sliding_window` (`warn`), `< FeatureFloorRelease` emits `below_feature_floor` (`error`), and `>= MaxReleaseExclusive` emits `major_version_cutover` (`error`).
3. **Live Drift Probes (`HP-VER-003..004`):** Verify missing flag/subcommand and bundled schema drift emit exact `capability_drift_*` codes and `EnrichReleaseError` attaches actionable remediation hints.

---

### CONF-003: RuntimeProvider Closed JSON CLI Wire Contract Conformance Suite (SPEC-003)

- **Key:** `CONF-003` · **Type:** `conformance` · **State:** `accepted` · **Support:** `supported` · **Depth:** `3` · **Revision:** `r1` (`rev_lt4idlta7w4scbom7ydzbfprdq`)
- **Grounded On:** `SPEC-003`

# CONF-003: RuntimeProvider Closed JSON CLI Wire Contract Conformance Suite (SPEC-003)

- **Governing SPEC:** `SPEC-003` (`HP-WIRE-001..009`), `REG-001`
- **Vector Paths (`props.vector_path`):** `cmd/haligward-pantheon/main_test.go`
- **Runner Tool (`props.runner_tool`):** `TOOL-002` (`go test -race -count=1 ./cmd/haligward-pantheon/...`)

## Positive & Negative Test Vectors
1. **`capabilities` & `drift`:** Deterministic sorted JSON catalog (`runtime-provider/v1`), clean stdout / stderr separation, `--strict` exit code `1` on `SeverityError`.
2. **`home-plan` & `launch-compile`:** Pure read-only compilation for all registered systems, strict `DisallowUnknownFields` refusal (`invalid_request_json`, exit `1`/`2`), and unknown harness refusal (`unknown_harness`).
3. **`driver` NDJSON Streaming:** Full `begin`/`prepare`/`observe`/`snapshot`/`notice_encode`/`notice_applied` lifecycle on `json-fixture`, `claude`, and `codex` drivers; oversized frame (`>256 KiB`) rejection (`request_too_large`); clean exit `0` on `stdin` EOF.

---

