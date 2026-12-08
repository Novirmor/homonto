package adapter

// Runtime projects the native harness runtime around catalog materialization.
// Core owns the order: preflight, materialize, then ensure the entrypoints.
type Runtime interface {
	Preflight() error
	Present() bool
	Ensure() error
	RequiredPlugins() []string
	PlanCatalog(plugins []string) (RuntimeCatalog, error)
}

// RuntimeCatalog describes generated harness files for a particular catalog
// plan. Fingerprint is appended to the existing catalog fingerprint; Present
// checks the native files, and Materialize writes the generated files after
// the catalog's plugin directories have been materialized.
type RuntimeCatalog interface {
	Fingerprint() string
	Present() bool
	Materialize() error
}
