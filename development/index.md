> **Pre-Alpha.** This section describes behavior that may change.

This is the developer's section. The audience is people writing Go code in the Ze repo: building from source, running the test suites, sending patches.

## Pages

- [Building](building.md). Build Ze from source. Targets, prerequisites, common Make targets.
- [Repo Layout](repo-layout.md). The directory tour: `cmd/`, `internal/`, `pkg/`, and the rest.
- [Coding Standards](coding-standards.md). The rules in `.claude/rules/` and what reviewers check.
- [Testing](testing.md). Unit, functional, fuzz, and chaos suites, plus the Make targets.
- [Debugging](debugging.md). Tools, logs, pprof, and goroutine dumps.
- [CI](ci.md). What runs on every push and how to reproduce a failure locally.
- [RFC Implementation](rfc-implementation.md). How RFCs are tracked and implemented in Ze.
- [Contributing](contributing.md). The contribution workflow, the CLA, and the spec-driven process.
- [Claude Code](claude-code.md). The project-specific slash commands.
- [Performance](performance.md). The ze-perf benchmark tool for BGP propagation latency.
- [Mock Servers](mock-servers.md). The ze-test mock servers for functional testing.

## See also

- [Plugin development](../plugin-development/index.md) if you are writing a plugin rather than touching the core.
- [In-tree docs](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs) for reference material that is not in the wiki.
- [`main/CONTRIBUTING.md`](https://codeberg.org/thomas-mangin/ze/src/branch/main/CONTRIBUTING.md) for the canonical contribution rules.
