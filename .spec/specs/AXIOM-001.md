# AXIOM-001: Haligward Pantheon Foundation — Isolated Multi-Harness Runtime Adaptation & Provider-Neutral Boundary

<!-- axiloom-spec-sync: key=AXIOM-001 type=axiom state=accepted rev_no=1 rev_id=rev_busexn7nlnxuxhwl6ex3fnylcq -->

> **Key:** `AXIOM-001` · **Type:** `axiom` · **State:** `accepted` · **Support:** `supported` · **Revision:** `r1` (`rev_busexn7nlnxuxhwl6ex3fnylcq`)
> **Supports:** [SPEC-001](./SPEC-001.md), [SPEC-002](./SPEC-002.md)

Normative root axiom for Haligward Pantheon (github.com/relux-works/haligward-pantheon): all agent harness adaptation, 3-facet runtime projection (ManagedHome, LaunchSpec, SessionDriver), quota observation, capability-drift detection, and CLI version-window enforcement MUST live behind closed, deterministic, provider-neutral contracts. External consumers (profile curators, supervised session hosts, OS seat managers, capability proxies, egress firewalls) are strictly out of scope and MUST integrate solely through the versioned RuntimeProvider CLI wire contract.
