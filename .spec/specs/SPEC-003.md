<!-- axiloom-spec-sync: key=SPEC-003 type=spec state=accepted rev_no=1 rev_id=rev_nayvzywlr5zn6hwckpyzgxcyie -->

> **Key:** `SPEC-003` · **Type:** `spec` · **State:** `accepted` · **Support:** `supported` · **Revision:** `r1` (`rev_nayvzywlr5zn6hwckpyzgxcyie`)
> **Grounded On:** [SPEC-001](./SPEC-001.md), [SPEC-002](./SPEC-002.md)
> **Supports:** [CONF-003](./CONF-003.md), [REG-001](./REG-001.md)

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
