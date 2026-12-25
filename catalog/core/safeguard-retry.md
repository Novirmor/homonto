## Model safeguard blocks

Check the reason first. An explicit `cyber_policy` stop takes precedence
over a generic content filter, including during reassessment. Record action
`cyber_policy` with `homonto_safeguard` when available. Stop that assignment
without retrying or rerouting it. Report the interrupted step and preserved
work. If a distinct permitted goal is unclear, ask the user to clarify its
scope in the native dialog. An answer does not reopen the blocked assignment.

For a generic model safeguard block explicitly reported by a worker or harness,
automatically retry that assignment once with a fresh {{worker}} worker.
A user refusal, tool permission denial, workflow gate, failed check or
unexplained worker failure does not trigger this route.

### Reserve each attempt

When the workflow runtime provides `homonto_safeguard`, use it for every
transition below. Keep one stable `assignment` across workers and resumes:
`flow.changeID.taskID.step` (use a unique work ID for an untracked flow).
Pass the transition as `action`. Use `status` to inspect an existing case.
Only a fresh `dispatchOnce` response permits that dispatch. On an error,
lost response or existing reservation, inspect progress and report uncertainty
instead of dispatching again. Without a runtime, track these limits in the
conversation. Neither path grants permission to bypass a safeguard.

Call `automatic` before the first reassessment. For a block in the fallback
itself, look up the original case instead of starting one.

Wait for the original worker to stop and inspect partial results. Send the
original request, task ID, role, constraints, refusal, current flow and step,
Repo and absolute Cwd, relevant project evidence, completed work and remaining
checks. Explain the wider purpose and what context the first worker lacked.
Keep the original scope, write boundaries, dirty-work decision and return format.
Mark this attempt `Automatic reassessment`. A fallback result never starts a
new automatic retry, even after resuming the flow.

After either attempt, run requested verification within your authority.
On success resume the same flow at the interrupted step. Preserve independent
review and required role gates. Never replay completed side effects.
Record `done` after verification, or `stop` on a terminal block or user stop.

### If the automatic attempt is still blocked

For a further model block or missing context, inspect the return and local
evidence. If no clarification can change the decision, report the block.
Otherwise ask once in the native question dialog, in the user's language.
Name the step, what the first retry accomplished, why it stopped and the
specific detail that could resolve the ambiguity. For example:

> The retry stopped at [step] because [reason]. [Work] is preserved.
> Which [input or environment] is in scope, and what result do you expect?

Call `ask` before opening the dialog. Start the single question text with the
returned `questionPrefix` verbatim. Offer a concrete narrower scope when
viable, a free-form clarification and a `Stop` option. If the user stops, honor
that choice. If the dialog is unavailable, denied or dismissed, preserve state
and report the pending decision.

Only a substantive clarification or narrower scope triggers one final attempt
with a fresh {{worker}} worker. A bare "try again" is insufficient. After
checking the answer, call `clarified` to reserve this attempt. Mark it
`Clarified reassessment`, include the user's exact answer, the prior blocker,
updated evidence and remaining work. Require the worker to test the disputed
assumption and carry every permitted step through to a verifiable result.
If the worker is unavailable or the final attempt remains blocked, report the
reason, preserved progress and next action. No further retry or clarification
loop for this assignment.
