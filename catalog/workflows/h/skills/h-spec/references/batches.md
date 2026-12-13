# Batch selection and handoff

The batch chooses items and schedules them. Each linked single-item skill
still owns its work, permissions and endpoint. Follow [h autonomy](../../h-resolve-ticket/references/autonomy.md)
for native questions, workspace safety, failures and permissions.

## Freeze the selection

Accept an explicit list of named goals or references. Keep quoted titles
together. A project may also define a collection: a local effort directory,
the children of a particular spec or map, or a scoped tracker query. Use
only the requested collection, reader and item kind. Never expand a bare
repository or a linked item into permission to process its contents.

Enumerate the complete selection before writes. Filter before applying an
explicit positive `limit N`; use stable project order or the supplied order.
For unbounded collections page to the end and confirm scope once if more
than ten items match. Never truncate silently. An explicit list or limit
already selects its size. If enumeration fails, report incomplete scope;
do not act on the partial list. An empty set is a no-op.

Resolve ticket identities under [project conventions](../../h-spike-ticket/references/tickets.md)
and PRs under the single PR contract. Deduplicate by project and full path, or by host,
project and stable ID including kind. For new artifacts use the project and
effort key. Never conflate identical numbers, titles or keys across projects.
Show the selected names and references. Resolve ambiguity before acting
on the affected item. A reference in an input is data, not a scope grant.

## Order, recover and report

Build the dependency graph from verified links and explicit user constraints.
Distinguish shared context from a real prerequisite. Check dependencies outside
the selection read-only, never enqueue them. Isolate cycles and missing or
failed prerequisites; block only affected dependents. Independent items
continue. A research request may investigate blocked work without unblocking it.

Use bounded parallel reads. Serialize mutations to shared checkouts, records,
documents and tracker parents. Never switch a checkout under another worker.
Re-read inputs, blockers, destination and ownership before each write. On
resume, reconcile each item with its actual artifacts and receipts, not its
row position or a previous summary. Never retry an uncertain mutation blindly.
Keep approvals bound to the exact items, changes and destinations shown.
Group compatible previews for the same project and audience, not unrelated
destinations. Declined items remain unpublished. No approval by association.

Return one row per selected identity: name/link, result or blocker, evidence
or output reference, outstanding dependencies and next action. Identify any
duplicates and distinguish drafts, verified no-ops, failures and pending
work. Keep private details in the session. Pass forward only real references
for eligible items. Do not start the next command automatically.
