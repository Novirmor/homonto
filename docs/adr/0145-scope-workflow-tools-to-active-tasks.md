# Scope workflow tools to active tasks

- **Status:** Accepted
- **Date:** 2026-12-27

## Context

One coordinator serves several packages. Installing an engine alone exposed instructions to use workflow agents that did not exist.

## Decision

Load workflow doctrine from its entry skills. While an engine owns execution, use its roles and return evidence to the caller. A package target determines availability on a host, not authority to use every installed tool.

## Consequences

A workflow can delegate to an engine without making that engine depend on its caller. Host enforcement needs an observable task boundary; instructions alone are not a host guarantee.
