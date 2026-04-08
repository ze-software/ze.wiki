> **Pre-Alpha.** This section describes behavior that may change.

This is the developer's section. The audience is people writing Go code in the Ze repo: building from source, running the test suites, sending patches.

## Pages

- [Building](building). Build Ze from source. Targets, prerequisites, common Make targets.
- [Repo Layout](repo-layout). The directory tour: `cmd/`, `internal/`, `pkg/`, and the rest.
- [Coding Standards](coding-standards). The rules in `.claude/rules/` and what reviewers check.
- [Testing](testing). Unit, functional, fuzz, and chaos suites, plus the Make targets.
- [Debugging](debugging). Tools, logs, pprof, and goroutine dumps.
- [CI](ci). What runs on every push and how to reproduce a failure locally.
- [RFC Implementation](rfc-implementation). How RFCs are tracked and implemented in Ze.
- [Contributing](contributing). The contribution workflow, the CLA, and the spec-driven process.
- [Claude Code](claude-code). The project-specific slash commands.
- [Performance](performance). The ze-perf benchmark tool for BGP propagation latency.
- [Mock Servers](mock-servers). The ze-test mock servers for functional testing.

## See also

- [Plugin development](../plugin-development/index) if you are writing a plugin rather than touching the core.
- [In-tree docs](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs) for reference material that is not in the wiki.
- [`main/CONTRIBUTING.md`](https://codeberg.org/thomas-mangin/ze/src/branch/main/CONTRIBUTING.md) for the canonical contribution rules.
