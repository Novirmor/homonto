# Impact

Start at the behavior in question. Trace callers, consumers and persisted
data across the affected boundary. Compare current and proposed behavior
for a concrete input, including a failure or compatibility case where it
changes the conclusion.

For each material effect, name the affected consumer, the path that exposes
it and the test or observation that would detect it. Separate demonstrated
effects from plausible risks. Flag out-of-scope consequences for the
coordinator without widening the assignment.
