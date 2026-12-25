## Model safeguard blocks

When a worker or its harness explicitly reports a model safeguard block — a
generic content filter or an explicit policy code such as `cyber_policy` —
assume the block was most likely a false positive: the worker lacked the
context that explains a legitimate request. Every safeguard takes the same
route below, without a separate decision per reason. A user refusal, tool
permission denial, workflow gate, failed check or unexplained worker failure
does not trigger it.

Transport failures, rate limits and overload are handled by the provider
client. They are not model safeguards. Honor explicit no-retry signals and
never replay a worker's side effects after a timeout.

### Reserve each attempt

When the workflow runtime provides `homonto_safeguard`, use it for every
transition below. Keep one stable `assignment` across workers and resumes:
`flow.changeID.taskID.step` (use a unique work ID for an untracked flow).
Pass the transition as `action`. Use `status` to inspect an existing case.
Only a fresh `dispatchOnce` response permits that dispatch. On an error,
lost response or existing reservation, inspect progress and report uncertainty
instead of dispatching again. Without a runtime, track these limits in the
conversation. Neither path grants permission to bypass a safeguard.

### Second attempt: add the missing context

The original worker was the first attempt. Wait for it to stop and inspect
partial results. Reserve the second with `automatic`, or `cyber_policy` when
the report names that code. For a block in the fallback itself, look up the
original case instead of starting one.

Send the original request, task ID, role, constraints, refusal, current flow
and step, Repo and absolute Cwd, relevant project evidence, completed work
and remaining checks. Explain the wider purpose and what context the first
worker lacked. For a policy block also state who authorized the work, who
owns the repository and the defensive, testing or maintenance purpose it
serves, with the evidence for each. Keep the original scope, write boundaries,
dirty-work decision and return format. Mark this attempt
`Automatic reassessment`.

### After any attempt

Run requested verification within your authority. On success resume the same
flow at the interrupted step. Preserve independent review and required role
gates. Never replay completed side effects. Record `done` after verification,
or `stop` on a terminal block or user stop.

### Third attempt: add the user's input

For a further block or missing context after the second attempt, inspect the
return and local evidence. If no clarification can change the decision, report
the block. Otherwise ask once in the native question dialog, in the user's
language. Name the step, what the retry accomplished, why it stopped and the
specific detail that could resolve the ambiguity. For example:

> The retry stopped at [step] because [reason]. [Work] is preserved.
> Which [input or environment] is in scope, and what result do you expect?

Call `ask` before opening the dialog. Start the single question text with the
returned `questionPrefix` verbatim. Adapt the question to the actual gap.
Offer a concrete narrower scope when viable, a free-form clarification and a
`Stop` option. If the user stops, honor that choice. If the dialog is
unavailable, denied or dismissed, preserve state and report the pending
decision.

Only a substantive clarification or narrower scope triggers the third
attempt with a fresh {{worker}} worker. A bare "try again" is insufficient.
After checking the answer, call `clarified` to reserve this attempt. Mark it
`Clarified reassessment`, include the user's exact answer, the prior blocker,
updated evidence and remaining work. Require the worker to test the disputed
assumption and carry every permitted step through to a verifiable result.
A fallback result never starts a new automatic retry, even after resuming
the flow. If the worker is unavailable or the final attempt remains blocked,
report the reason, preserved progress and next action. No further retry or
clarification loop for this assignment.
