<!-- axiloom-spec-sync: key=SPEC-001 type=spec state=accepted rev_no=1 rev_id=rev_vpvh6h24sm5qel2h4z2hdje3lm -->

> **Key:** `SPEC-001` · **Type:** `spec` · **State:** `accepted` · **Support:** `supported` · **Revision:** `r1` (`rev_vpvh6h24sm5qel2h4z2hdje3lm`)
> **Grounded On:** [AXIOM-001](./AXIOM-001.md)
> **Supports:** [CONF-001](./CONF-001.md), [REG-001](./REG-001.md), [SPEC-003](./SPEC-003.md)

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
