<!-- axiloom-spec-sync: key=SPEC-002 type=spec state=accepted rev_no=1 rev_id=rev_zjefjxdmsvolelk26xb2fuoqq4 -->

> **Key:** `SPEC-002` · **Type:** `spec` · **State:** `accepted` · **Support:** `supported` · **Revision:** `r1` (`rev_zjefjxdmsvolelk26xb2fuoqq4`)
> **Grounded On:** [AXIOM-001](./AXIOM-001.md)
> **Supports:** [CONF-002](./CONF-002.md), [REG-001](./REG-001.md), [SPEC-003](./SPEC-003.md)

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
