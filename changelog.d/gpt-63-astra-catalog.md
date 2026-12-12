- Add `gpt-6.3-astra` to the OpenAI Codex catalog and refresh current
  `Unmeasured` catalog provenance from the `codex-cli 0.177.3`
  `models_cache.json` read of 2026-12-12 (`context_window 272000`,
  `max_context_window 872000`, `default_reasoning_level "medium"`, accepted
  ordered effort vocabulary `low..max`, `LifecycleCurrent`, `Unmeasured`, no
  alias retargeting so `astra` → `gpt-6-astra` and `sol` → `gpt-6.1-sol` stay
  unchanged).
- Exclude `persistent` alongside `ultra` from Pantheon's accepted ordered
  reasoning-depth vocabulary (`minimal..max`): like `ultra` (sub-agent
  delegation mode), `persistent` on `gpt-6.3-astra` is an orthogonal 24-hour
  persistent turn-budget autonomous execution mode (`persistent_turn_budget` /
  `persistent_instructions`) rather than an ordered reasoning-depth step. Both
  refuse with `ErrEffortNotInVocabulary` and zero partial plan.
