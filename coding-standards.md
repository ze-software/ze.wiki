> **Pre-Alpha.** This page describes behavior that may change.

Ze has a set of coding rules that apply to every contribution, whether you write the code by hand or with AI assistance. They live in `ai/rules/` in the repo, and the generated `CLAUDE.md` and `AGENTS.md` point to them. This page summarises the ones most contributors trip over. The files in `ai/rules/` are the authoritative version.

## The load-bearing rules

**TDD.** Tests are written before the implementation. The test exists, fails for the right reason, then the implementation makes it pass. No exceptions. This is not a style preference, it is the method by which the codebase stays coherent under heavy AI-assisted development.

**Specs drive the work.** No code without a spec. The spec is written under `plan/` before any code is written, and it defines what "done" looks like. The maintainer reviews specs before implementation starts.

**The tests your change reaches must pass before submission.** Run the tests of the packages and the functional suites the change touches, and report the exact commands and results. GitHub CI verifies each pushed commit. Contributors and AI agents do not run `./le verify current`: it is the maintainer's release check.

**No partial deliveries.** Code, tests, and documentation land in one piece. A change without tests is not a change. A change without documentation is not a change.

**Registration, not imports.** Components and plugins register themselves at startup. Core code discovers them through registries and never imports them directly. If you find yourself adding a direct import from one component to another, you are probably violating a boundary.

## File structure rules

**`register.go` at the top of each plugin and each component.** The `init()` function registers the plugin with the family, capability, schema, and command registries. This is the unifying pattern.

**Small files.** Ze does not have a hard limit, but files that grow past about 500 lines typically need to be split along a natural seam. The existing files are the benchmark.

**One concern per package.** `internal/component/bgp/reactor/` is the reactor. `internal/component/bgp/wire/` is the wire parser. When a package starts doing two things, split it.

**Tests next to code.** `foo.go` has `foo_test.go` next to it. Functional tests live under `test/` as `.ci` files. Do not mix the two styles.

## Code rules

**Buffer-first encoding.** Every BGP wire write goes into a pre-allocated buffer with a signature like `WriteTo(buf, off) int`. Allocating a new buffer per write is a performance regression. The rule is `ai/rules/performance.md` and the review process catches violations.

**No naked `panic` on user input.** Panics are for programming errors, not for malformed peers. BGP peers are hostile until proven otherwise, and the wire parser must return errors, not panic.

**Context everywhere.** Any function that does I/O takes a `context.Context` as its first argument. Cancellation propagates. No background goroutines without a context.

**Structured logging.** `slog` with hierarchical subsystem names. Every log line has a subsystem tag. No `fmt.Println`, no `log.Print`.

**Errors wrap.** `fmt.Errorf("parse config: %w", err)` is the pattern. Bare `return err` loses the call stack, which makes production debugging harder.

**No `ioutil`.** It has been deprecated for years. Use `os`, `io`, and `fs`.

## Linting

```bash
./le go lint run
```

CI runs the linters and two formatters (`gofmt`, `goimports`) on every pushed commit. The `.golangci.yml` at the root is the authoritative list. Do not disable linters in your PR to make it green. Fix the finding, or if the finding is wrong, fix the linter rule separately.

`./le go lint run changed` is the one to run while you work: it lints only the packages your change set reaches. `./le go lint run scope <packages>` names the packages yourself.

## Testing rules

**Unit tests are cheap.** Every public function has unit tests.

**Functional tests are `.ci` files.** Expected wire bytes, expected exit codes, expected log lines. The `.ci` format is documented under `docs/functional-tests.md`.

**Fuzz every external-input parser.** If your code reads bytes from a peer, a script, or the network, it has a fuzz harness in the same package.

**No flaky tests.** A flake is a bug. `./le test bgp encode --count 10 <test>` repeats one test, and `./le test stress-repro run` repeats it under load.

**Run the scoped tests as you go.** `./le test unit pkg changed` tests the packages your change reaches, and `./le repo changed scope print both` names the tests that cover it.

## Commit rules

**Sign every commit.** `git commit -s` to certify acceptance of the CLA.

**One logical change per commit.** Do not bundle a feature and a refactor.

**Commit message bodies are paragraphs, not bullet lists.** The "why" goes in the body, the "what" goes in the subject.

**Never commit secrets.** The `.git/hooks/pre-commit` hook catches obvious cases but is not foolproof.

**Never force push to main.** Force pushing is fine on your own branch before review, but main is sacrosanct.

## Review rules

The maintainer reviews contributions through Claude Code's `/ze-review-deep` workflow, which runs up to eleven specialised review agents in parallel. Running the same workflow on your own branch before submission catches most of what the maintainer would have asked you to fix.

```text
/ze-review-deep                    # Full branch review
/ze-review-deep path/to/file.go    # Focused on one file
/ze-review-spec                    # Check implementation against spec
/ze-review-docs                    # Check documentation
```

The [Claude Code cheat sheet](claude-code) lists every command.

## The rules in `ai/rules/`

One file per topic. Start at the generated `ai/rules/TRIGGERS.md`, which names every rule with the situation that makes it apply. `ai/rules/CORE.md` carries in full the rules that always apply. These are the ones most contributors reach for.

| Rule file | Covers |
|---|---|
| `architecture.md` | Where a package belongs, and what to grep before proposing a design. |
| `testing.md` | Test-first, coverage expectations, and which suite proves what. |
| `planning.md` | Specs, phases, and the review gate. |
| `completion.md` | What "done" means, and why a blocker is never parked. |
| `rfc-compliance.md` | RFC adherence and the requirement tags. |
| `git-safety.md` | Commit and push rules. |
| `performance.md` | Buffer-first encoding, allocation, and string building. |
| `writing.md` | Simplified Technical English for docs, comments, errors, and CLI output. |
| `commands.md` | Which `./le` command to run, and why a bare `go test` drops feature tags. |
| `evidence.md` | Read the producer before stating what code does. |

Long rules are assembled from one-instruction files under `ai/rules/points/`, which is what lets a check bind to the exact instruction it enforces.

The `ai/patterns/` directory has the "how to add a thing" templates: CLI command, config option, plugin, web endpoint, BGP family, registration, functional test. Read the pattern before you add a new one.

Recurring defects are counted rather than narrated. `plan/journal/<class>.md` holds one row per occurrence of a problem class, and a class that collects rows is what earns a deliberate fix pass. It replaced the older prose corpus of lessons.

## See also

- [Contributing](contributing) for the contribution workflow.
- [Building](building) for the `./le` commands.
- [Claude Code](claude-code) for the project-specific slash commands.
- [`ai/rules/TRIGGERS.md`](https://github.com/ze-software/ze/blob/main/ai/rules/TRIGGERS.md) for the rule dispatch.

> Adapted from [main/ai/rules/](https://github.com/ze-software/ze/tree/main/ai/rules) and [main/CONTRIBUTING.md](https://github.com/ze-software/ze/blob/main/CONTRIBUTING.md).
