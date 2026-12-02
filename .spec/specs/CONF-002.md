<!-- axiloom-spec-sync: key=CONF-002 type=conformance state=accepted rev_no=1 rev_id=rev_5nhn5fttvb6kdrc3a7abalz5ym -->

> **Key:** `CONF-002` · **Type:** `conformance` · **State:** `accepted` · **Support:** `supported` · **Revision:** `r1` (`rev_5nhn5fttvb6kdrc3a7abalz5ym`)
> **Grounded On:** [SPEC-002](./SPEC-002.md)

# CONF-002: ProviderQuota, CapabilityDrift & Sliding Version Policy Conformance Suite (SPEC-002)

- **Governing SPEC:** `SPEC-002` (`HP-QUOTA-001..004`, `HP-VER-001..004`), `REG-001`
- **Vector Paths (`props.vector_path`):** `pkg/providerquota/store_test.go,pkg/providerlimits/testdata/,pkg/capabilitydrift/drift_test.go,internal/releasegrammar/`
- **Runner Tool (`props.runner_tool`):** `TOOL-001` (`go test -race -count=1 ./pkg/providerquota/... ./pkg/providerlimits/... ./pkg/capabilitydrift/... ./internal/releasegrammar/...`)

## Positive & Negative Test Vectors
1. **ProviderQuota Store & Lock Safety:** Verify atomic writes, concurrent lock contention (`ErrLocked`), stale lock recovery after `DeadLockAge`, `ClockTolerance` rejection, and `SafeText` scrubbing.
2. **Sliding Version Window (`HP-VER-001..002`):** Verify in-window minor upgrades pass (`SeverityOK`), `< MinWindowRelease` emits `out_of_sliding_window` (`warn`), `< FeatureFloorRelease` emits `below_feature_floor` (`error`), and `>= MaxReleaseExclusive` emits `major_version_cutover` (`error`).
3. **Live Drift Probes (`HP-VER-003..004`):** Verify missing flag/subcommand and bundled schema drift emit exact `capability_drift_*` codes and `EnrichReleaseError` attaches actionable remediation hints.
