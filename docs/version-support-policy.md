# Haligward Pantheon CLI Version-Support Policy

## Normative Sliding Window (`HW-VER-001`)

Haligward Pantheon enforces a strict, bounded sliding compatibility window across all supported agent CLI harnesses (`agy`, `claude`, `codex`, `kimi`, `pi`):

1. **Zero Exact or Narrow-Minor Upper Pins:**
   - Active harness capability rows MUST NOT pin a single exact CLI release (`== X.Y.Z`) or a minor upper bound (`< X.(Y+1).0`).
   - Only feature-floor lower bounds (`MinRelease`) and major-version cutovers (`MaxReleaseExclusive: "<major+1>.0.0"`) are permitted on active ranges.
2. **Sliding Minor Window (`[current - 2 .. current]`) & Window-Mode vs Exact Qualification:**
   - For each harness's current latest verified minor version `M.N`, Haligward Pantheon actively qualifies minor releases `M.(N-2)` through `M.N` (bounded below by the minimum feature floor when newer flags were introduced).
   - Installed CLI versions older than `M.(N-2)` (yet `>= feature_floor`) emit an explicit `out_of_sliding_window` warning in `haligward doctor` and `haligward-sanctuary doctor`, advising upgrade.
   - **Window-Mode `--yolo` Ceiling vs Exact Qualification:** Active permission policy ranges use a window-mode major ceiling (`[feature_floor, next_major)`, e.g. Codex `[0.163.0, 1.0.0)` and Claude `[2.1.312, 3.0.0)`) rather than locking out every routine same-major CLI update. However, same-major releases strictly newer than `current_release` (`detected_release > current_release`) are NOT silently green: `capabilitydrift.EvaluateRelease` emits an explicit `unverified_newer_minor` warning (`warn`, exit `0` under `drift --strict`) while dynamic `--help` flag/subcommand probes fail closed (`error`, exit `1` under `drift --strict`) on any removed flag or subcommand, and bundled model schema drift emits an explicit `capability_drift_schema` warning (`warn`, exit `0` under `drift --strict`).
3. **Clean Major-Version Cutover:**
   - On any major version bump (`M.x -> (M+1).0`), Pantheon cuts over completely to major `(M+1)` and drops support for major `M` and all of its minor releases.
   - Detecting a CLI whose major version is `>= (M+1)` before cutover (or `< M` after cutover) fails closed with an explicit `major_version_cutover` diagnostic naming the detected release and supported range.

## Capability-Drift Diagnostics (`HW-VER-002`)

Because minor releases within `[current - 2 .. current]` can rename or remove CLI flags or alter bundled model schemas:

- `pkg/capabilitydrift` dynamically derives the exact flags and subcommands emitted by each Pantheon plugin and verifies them against live `<binary> --help` (and subcommand `--help` where applicable) plus bundled model schema probes (`codex debug models --bundled`).
- Any missing flag, removed subcommand, or incompatible schema field produces an explicit diagnostic naming the detected CLI version and exact missing token/field—never an opaque child exit code.
- Both `haligward doctor` and `haligward-sanctuary doctor` surface these diagnostics directly.

## Current Verified Baselines

| Harness | Binary | Current Verified Release | Sliding Window (`[current-2..current]`) | Major Cutover |
|---------|--------|--------------------------|-----------------------------------------|---------------|
| `antigravity` (`agy`) | `agy` | `1.5.21` | `1.5.16` .. `1.5.x` (`1.3`–`1.5`, floored at `1.5.16`) | `< 2.0.0` |
| `claude-code` (`claude`) | `claude` | `2.1.333` | `2.1.312` .. `2.1.x` (`2.0`–`2.1`, floored at `2.1.312`) | `< 3.0.0` |
| `codex` (`codex_cli`) | `codex` | `0.174.0` | `0.172.0` .. `0.174.x` (feature floor `0.163.0`) | `< 1.0.0` |
| `kimi` (`kimi_code`) | `kimi` | `2.8.1` | `2.6.3` .. `2.8.x` (`2.6`–`2.8`, floored at `2.6.3`) | `< 3.0.0` |
