- Refresh the OpenAI Codex catalog from the codex-cli 0.174.0
  `models_cache.json` (read 2026-12-05). `gpt-6.2-sol`, `gpt-6.2-astra` and
  `gpt-6.1-terra` remain current explicit-id `Unmeasured` rows, now citing
  that read; they have no rank and are never alias targets, so `astra` →
  `gpt-6-astra` and `sol` → `gpt-6.1-sol` are unchanged. `gpt-6.1-sol` and
  its `sol` alias declare a 500000-token context window (was 272000); their
  rank is unchanged.
- Move the Codex CLI support window to current `0.174.0`, window
  `0.172.0`..`0.174.x`, feature floor `0.163.0`, cutover `< 1.0.0`. A
  detected 0.171.x now reports `out_of_sliding_window`. Exact-release planner
  tests cover 0.174.0 under `permission-grammar-v3`, interactive
  `resume --last`, `exec`, `-m`, `-c` and the bypass flag. A help-contract
  test checks an installed codex-cli 0.174.x and skips when none is present.
- Security hardening (`cmd/haligward-pantheon` & `pkg/capabilitydrift`):
  `launch-compile` no longer falls back to `os.Environ()` when `req.Env` is
  omitted or empty (uses strictly a minimal `PATH`/`HOME`/`USER` lookup
  allowlist and strips host lookup vars from `res.Env` when `req.Env` is
  explicitly empty `[]`, preventing arbitrary parent host secrets from leaking
  into compiled launch environments). `capabilitydrift.EvaluateRelease` now
  emits an explicit `unverified_newer_minor` warning whenever a same-major
  installed release exceeds `current_release`.
