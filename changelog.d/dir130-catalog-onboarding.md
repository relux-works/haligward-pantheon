- Pantheon now reads standalone operator catalogs from `~/.haligward/`.
  Move `catalog.toml`, `runtimes.toml` and `engines.toml` from `~/.curator/`
  and remove the legacy entries to clear migration refusals.
- `capabilities` exposes the compiled model catalog. Interactive launches
  validate the full operator catalog, resolve aliases, apply Claude Code
  context windows and report structured catalog errors. A pinned native
  Antigravity launch resolves the executable without a version probe.
- Availability-only models now come from a declarative JSON catalog with
  generated vendor bindings and independently pinned release provenance.
