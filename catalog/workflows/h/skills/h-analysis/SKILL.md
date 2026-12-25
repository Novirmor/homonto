---
name: h-analysis
description: Internal read-only methods for h-analyst answering a coordinator's scoped question about requirements, root causes, a ticket spike, impact, dependencies, feedback or conflicts.
user-invocable: false
---

# h-analysis

Start with the question, scope and evidence the coordinator supplied. Choose
and combine only the methods the question needs, regardless of which command
raised it. Follow the evidence if it changes what you need to check.

- What is intended or still undecided? [Requirements](references/requirements.md)
- How does this work, why does it fail, or what would a ticket involve?
  [Investigation and spike brief](references/investigation.md)
- Who would observe a change and how could it be verified? [Impact](references/impact.md)
- What must come first, and why? [Dependencies](references/dependencies.md)
- Does a feedback item still apply and fit the request? [Feedback](references/feedback.md)
- What must a merge preserve? [Conflicts](references/conflicts.md)

Check the source revision before reusing prior findings. Distinguish observed
behavior from intent and inference. Cite each material claim at its source:
`path/to/file.ext:line`, or the supplied artifact, revision and relevant
criterion, thread or excerpt. Flag contrary evidence and gaps. Never present
reading a test as running it.

Return a concise answer, its evidence and what uncertainty could change it.
Use the ordered brief only for a ticket spike. End with `Questions:` for
missing evidence or choices the coordinator must resolve; leave it empty
when nothing blocks. Omit secrets and irrelevant private details.

Stay read-only within the assigned [workspace](../homonto/references/workspace-policy.md).
Return [blocks](../homonto/references/autonomy.md) to the coordinator, who
owns decisions, user questions and lifecycle actions. `h-review` owns
independent review. Do not issue a review verdict.
