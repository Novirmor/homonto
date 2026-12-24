# Review draft format

List confirmed findings in priority order, one per root cause. Keep each
comment short enough to act on without opening the reviewer's notes.

```markdown
Reviewed: <canonical PR URL>, base <OID>, head <OID>

Findings

- <Priority> · <Blocks merge / Non-blocking>: `path/to/file.ext:123` — <defect and impact>.
  <Trigger → expected vs actual outcome; supporting path or observed result.>
  <Smallest fix or regression check.>

Suggestions (optional)

- Suggestion: <specific non-blocking improvement and why it helps>.

Open Questions

- <Question or assumption, if any.>

Verification

- <Commands run and their outcomes, or `Not run: <reason>`.>

Posting Recommendation

- <Recommend posting / not posting yet, with reason.>
```

Calibrate priority by impact, reach and urgency:

- `P0` — stop release or operations: widespread outage, unrecoverable data
  loss or comparable immediate harm.
- `P1` — urgent: a supported workflow breaks or a material reliability,
  security or compatibility regression affects real users.
- `P2` — normal: a specific reachable case produces a wrong result with
  limited impact or a practical workaround.
- `P3` — low: a concrete, low-impact defect worth correcting.

Decide **Blocks merge** separately: name the unmet merge requirement or
unacceptable risk of shipping as-is. Otherwise mark **Non-blocking**.
Uncertainty belongs in Open Questions, not a lower priority. A `Suggestion`
is optional, never a defect or part of finding counts. Merge advice is
separate from the decision to post.

Rules:

- If there are no findings, state that explicitly and name residual risks or
  testing gaps; never invent nits to fill the section.
- Omit empty optional sections and keep private ticket details and internal
  evidence paths out of public drafts.
- Never claim a check passed without observed passing output; a batch draft
  with no local verification says `Not run: review only`.
- The draft is the only thing a publication decision approves. Changing the
  findings after approval reopens the approval.
- Approval applies to the shown base/head OIDs. Recheck identity, state, and
  refs before posting; changed refs require a new review and approval. Formal
  reviews bind `commit_id` to the reviewed head, as specified in the shared
  [context-pack contract](context-pack.md#publication-freshness).
