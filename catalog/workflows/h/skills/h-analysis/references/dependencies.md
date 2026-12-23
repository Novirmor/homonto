# Dependencies

For each proposed dependency, ask what would fail or remain unverifiable
if the dependent decision, ticket or PR went first. Cite the required answer,
contract or change on the prerequisite side and its use on the other. Shared
files alone do not prove an ordering constraint.

Trace the relevant links by stable key and revision. Compare declared blockers
with supplied current state and the project's completion rule. For connected
PRs, check each pinned base and head. Report the dependency chain, missing
links, cycles or stale evidence. Distinguish confirmed blockers from useful
sequencing; request missing tracker evidence from the coordinator.
