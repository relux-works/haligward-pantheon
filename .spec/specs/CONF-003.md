<!-- axiloom-spec-sync: key=CONF-003 type=conformance state=accepted rev_no=1 rev_id=rev_lt4idlta7w4scbom7ydzbfprdq -->

> **Key:** `CONF-003` · **Type:** `conformance` · **State:** `accepted` · **Support:** `supported` · **Revision:** `r1` (`rev_lt4idlta7w4scbom7ydzbfprdq`)
> **Grounded On:** [SPEC-003](./SPEC-003.md)

# CONF-003: RuntimeProvider Closed JSON CLI Wire Contract Conformance Suite (SPEC-003)

- **Governing SPEC:** `SPEC-003` (`HP-WIRE-001..009`), `REG-001`
- **Vector Paths (`props.vector_path`):** `cmd/haligward-pantheon/main_test.go`
- **Runner Tool (`props.runner_tool`):** `TOOL-002` (`go test -race -count=1 ./cmd/haligward-pantheon/...`)

## Positive & Negative Test Vectors
1. **`capabilities` & `drift`:** Deterministic sorted JSON catalog (`runtime-provider/v1`), clean stdout / stderr separation, `--strict` exit code `1` on `SeverityError`.
2. **`home-plan` & `launch-compile`:** Pure read-only compilation for all registered systems, strict `DisallowUnknownFields` refusal (`invalid_request_json`, exit `1`/`2`), and unknown harness refusal (`unknown_harness`).
3. **`driver` NDJSON Streaming:** Full `begin`/`prepare`/`observe`/`snapshot`/`notice_encode`/`notice_applied` lifecycle on `json-fixture`, `claude`, and `codex` drivers; oversized frame (`>256 KiB`) rejection (`request_too_large`); clean exit `0` on `stdin` EOF.
