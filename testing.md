> **Pre-Alpha.** This page describes behavior that may change.

Ze has five test suites: unit, functional, fuzz, chaos, and mutation. You run them through `./le`, the repository's development entry point. Each suite covers a different layer, and they are independent enough that you can run one without the others while you are iterating, and combined enough that the full verification CI runs on every push covers lint, unit, functional, and ExaBGP tests. Mutation testing is advisory and runs separately.

## The suites, in order

**Unit tests.** Go unit tests in `*_test.go` files alongside the code. These run in milliseconds to seconds and cover the small-scale correctness of every exported function. `./le test unit <group>` runs one component group, `./le test unit all` the whole checkout under the race detector.

**Functional tests.** `.ci` files under `test/`, driven by the functional test runner inside `le` (`./le test bgp`, `./le test ui`, and the other `./le test <suite>` areas). They start real or mocked Ze instances, feed them configuration, drive sessions, and assert against the wire bytes, log lines, and exit codes. `./le test functional <suite>` builds the binaries into your session directory and runs one suite; `./le test functional gating` runs every gating suite.

**Fuzz tests.** Go fuzz targets, one per external-input parser. Peer wire input, config files, command-line arguments, plugin JSON, and every other input from outside the trust boundary has a fuzz harness. `./le test fuzz run` runs each for a bounded time and stops at the first crash.

**Chaos tests.** Deterministic, seed-driven fault injection orchestrated by `./le chaos run`. Validates protocol-level invariants under fault. `./le chaos selftest unit` and `./le chaos selftest cli-unit` run the simulator's own tests, and `./le chaos run --in-process` runs the functional simulation.

## The le actions

```bash
./le test unit bgp                   # One group: bgp, core, plugins, config, cli, installer
./le test unit all                   # The whole checkout, race-instrumented
./le test functional list            # Every functional suite and its budget
./le test functional encode          # Encoding-only functional tests
./le test functional plugin          # Plugin behavior functional tests
./le test functional reload          # Reload-path functional tests
./le test functional parse           # Config parsing tests
./le test functional gating          # Every gating suite under its own budget
./le test fuzz run                   # All fuzz targets, one-shot
./le test fuzz list                  # Every discovered fuzz target
FUZZ=<name> PKG=<path> TIME=<duration> ./le test fuzz run   # A single fuzz target, longer run
./le chaos selftest unit             # Chaos simulator unit tests
./le chaos selftest cli-unit         # Reduced-tag CLI chaos tests
./le test integration interop        # Docker interop against FRR, BIRD, GoBGP
./le test integration live-rpki      # Live RPKI tests
./le test integration stress         # Stress suite
./le test smoke run                  # Start each plugin the change reaches, under the race detector
./le test smoke check                # Every shipped plugin has a valid smoke fixture
./le repo compiles check             # Compile what git holds, not the working tree
```

`./le repo compiles check` is described on the [building](building) page. It is the only action that compiles the committed population; everything else on this page builds your working tree.

Test what your change reaches: its packages, the feature tags they build under, and the functional suites that exercise them. For one package while you develop it:

```bash
./le test unit pkg path ./internal/core/textbuf/                # One package, race detector and feature tags on
./le test unit pkg path ./internal/core/textbuf/ run TestName   # One test in it
./le test unit pkg changed                                      # The packages your change reaches
./le repo changed scope print both                              # Name the tests that cover the change
```

It refuses `./...`, and a run in which no test ran exits 1. For a flag it does not take (`-v`, `-count`, `-bench`), use `./le job run label unit-pkg command go test -race -tags "$tags" ...`.

The full verification, `./le verify current`, is the maintainer's release check: it takes hours and refuses to start without a terminal. GitHub CI runs the same stages on every push. Contributors do not run it, and no AI agent runs any `./le verify` command: the evidence for a change is the scoped tests above.

## Running specific tests

The runner inside `le` drives the functional suite. Listing and running individual tests is a handful of flags. Test ids start at 1, and a test can also be given by its exact name.

```bash
./le test bgp encode --list               # List the encode tests: position, id and name
./le test bgp encode 4 5 6                # Run specific tests by id
./le test bgp parse simple-v4             # Run one test by exact name
./le test bgp encode --all                # Run all encode tests
./le test bgp plugin --pattern lg- --list # List the tests whose name contains "lg-"
./le test bgp plugin --start 42           # Resume at id 42 and run every later test
./le test bgp reload --all
```

These selectors belong to the suite's own runner. `./le test functional <suite>` always runs a whole suite and refuses them.

Stress-testing a flaky test:

```bash
./le test bgp encode --count 10 1 2       # Run tests 1 and 2, ten times each
./le test stress-repro run suite plugin test 42   # Repeat one test under CPU, GC and process pressure
```

If a test passes nine times and fails once, it is flaky and it is a bug. Do not land a PR that introduces a flake.

## Writing functional tests

Functional tests are `.ci` files. The format is a small scripting language: `stdin=...`, `cmd=...`, `expect=...` lines, with terminator-delimited blocks for config and expected output.

A minimal parse test:

```text
stdin=config:terminator=EOF_CONF
bgp {
    peer peer1 {
        connection {
            remote { ip 127.0.0.1; }
            local { ip 127.0.0.1; }
        }
        session {
            asn { local 65533; remote 65533; }
            router-id 10.0.0.2;
        }
    }
}
EOF_CONF

cmd=foreground:seq=1:exec=ze config validate -:stdin=config
expect=exit:code=0
```

The runner parses the file, executes the commands in order, and asserts the expectations. If an expectation fails, the runner prints a diff showing what it expected and what it saw.

The existing `.ci` files under `test/` are the best reference for how to write a new one. Start with the closest existing test, copy it, and edit.

Write a new test as a draft first. Files under `test/draft/<suite>/` are ignored by git and skipped by every gate, and `--draft` runs them:

```bash
./le test bgp plugin --draft --all        # Run only the drafts of the plugin suite
```

Move the file to `test/<suite>/` once it passes under load.

### Exit code 0 is not an assertion

A test whose only assertion is `expect=exit:code=0` proves a config was *accepted*, never that it parsed to the correct tree. A parser that accepts `interval 300` but stores `0`, or silently drops a block, passes such a test green. Add a readback: assert the value the config produced, not merely that nothing errored.

A lint keeps this class from growing. `TestCIAcceptOnlyLint` walks every `test/**/*.ci` and fails on a new accept-only test that is neither strengthened nor annotated. Existing ones are grandfathered in `test/.accept-only-baseline`, a sorted allow-list that only ever shrinks: strengthening or annotating a test removes its line. A test whose real check lives in a `set -e` tmpfs script, and any `reject=` test, are correctly excluded.

### Linux-only tests

Two directives matter when a test touches the kernel:

| Directive | Effect |
|---|---|
| `option=needs-linux` | The test boots a daemon that exercises real kernel features. It skips on non-Linux hosts and runs automatically in the QEMU VM under `./le test qemu all`. |
| `option=needs-linux:caps=net-admin` | Also needs privileged network configuration (creating interfaces, bringing links up, netlink). Without the capability the test skips rather than hanging. |
| `option=netns-link:name=<if>[:address=<cidr>]` | Provisions an interface inside the per-test network namespace before Ze launches: a dummy link, assigned the CIDR when given, then brought up. Only consumed under netns mode; inert and host-safe otherwise. |

`netns-link` exists because the namespace setup brings up loopback and nothing else, so a test that routes through an interface the daemon never creates has nothing to resolve against. A policy-routing next-hop needs a connected route to resolve its gateway, for example.

"This needs real hardware" is almost never true. A Linux-only test that *fails* rather than skips on macOS is missing its `needs-linux` marker, not blocked on the environment.

#### The QEMU targets boot Ze's own kernel

Every QEMU target boots the runtime kernel this tree builds, never the stock Alpine one. Stage it first:

```bash
./le build host-driver run           # builds ze-host, which stages the kernel every QEMU target boots
./le test qemu all
```

The guard fails closed and never falls back. It compares the staged `tmp/kernel/vmlinuz` against the durable cache entry for this host's architecture, so a kernel of the wrong architecture, or one staged before a config fragment changed, is refused by name rather than dying mid-boot.

This is why the firewall suite can run there: `nft` set-element timeouts crash the stock Alpine kernel.

`./le test qemu guest-binaries` builds the daemons a guest tests against, and `./le test qemu all` runs the whole suite inside the VM. `./le test qemu run` boots the same guest and runs one command in it, sharing the tree. Other `./le test qemu` actions boot targeted scenarios: the installer and its ISO, crash capture, VRRP against keepalived, MOBIKE, PPPoE against accel-ppp, and a Docker lab on Ze's image.

The same applies to Go unit tests for Linux-only packages. The installer suite is cross-compiled for Linux, so it cannot exec on a macOS host. `./le test unit installer` runs it for real only when the host is Linux, and elsewhere type-checks the tag-guarded files with `go vet`, which compiles the `_test.go` files without running them. The real execution happens in the QEMU guest running Ze's own kernel under `./le test qemu all`, so the rescue, console, and bootstrap logic is genuinely exercised on every platform's evidence path rather than skipped off Linux. Before that, the unit pass was red on every macOS machine, and with it every composite target that named it.

## Writing fuzz harnesses

```go
func FuzzParseWireUpdate(f *testing.F) {
    // Seed with known-good inputs.
    f.Add([]byte{0x00, 0x18, 0x0a, 0x00, 0x00})

    f.Fuzz(func(t *testing.T, data []byte) {
        // Must not panic, must not infinite-loop.
        _, _ = wireu.ParseUpdate(data)
    })
}
```

Fuzz seeds are defined inline in fuzz test functions. Adding a known-bad input that used to crash the parser keeps the regression covered.

## Interop testing

The interop suite runs Ze against FRR, BIRD, and GoBGP in Docker containers and asserts that every pair negotiates cleanly and exchanges routes correctly. `./le test integration interop` runs it, and naming a scenario directory after `interop` runs that one. Sibling actions cover IKEv2 and IPsec against strongSwan (`interop-ipsec`), RADIUS against FreeRADIUS (`interop-radius`, `interop-radius-subscriber`), RSVP-TE against freeRouter (`interop-rsvpte`) and multi-node topologies (`interop-topology`). This is the slowest suite, and the one that catches "technically RFC-compliant but nobody else expects that" bugs.

## Live testing

`./le test integration live-rpki` runs tests against real RPKI caches (stayrtr container). It requires network access and external services that may be unavailable. It is optional for development and mandatory before a release.

## Mutation testing

Coverage tells you which lines ran. It does not tell you whether the tests would notice if those lines did something different. [gomu](https://github.com/sivchari/gomu) fills that gap: it rewrites the AST (arithmetic, conditional, logical, bitwise, branch, return value, and error handling operators), runs the test suite against each mutation, and reports which mutations survived.

gomu uses overlay-based execution, so it never modifies source files on disk. It runs mutants in parallel and supports incremental mode against a base branch, which keeps iteration fast on a codebase this size.

```bash
# All non-excluded packages (slow on full repo)
go run github.com/sivchari/gomu/cmd/gomu run --output json --incremental=false --fail-on-gate=false
# Changed files only, incremental (fast)
go run github.com/sivchari/gomu/cmd/gomu run --output json --incremental --base-branch=main --fail-on-gate=false
./le test mutation combine     # Combine the per-package JSON reports
./le test mutation record      # Append the scores to the committed history
```

Mutation testing is advisory. It never gates the full verification or CI. A surviving mutant is a signal that a test could be stronger, not a blocking failure. The tool is young (single maintainer, no build tag support), and treating it as a gate would erode trust before a baseline is established.

gomu is vendored in `tools.go` and runs via `go run`, so no separate install is needed. Files with custom build tags and `cmd/ze/` are excluded via `.gomuignore` because gomu cannot handle them. Reports land in `tmp/` (gitignored). Mutation score history is tracked in `test/mutation/history.ndjson`, committed alongside the run that produced it.

Tuning: `GOMU_WORKERS` (default: half the CPU cores), `GOMU_TIMEOUT` (default: 120s per test), `GOMU_THRESHOLD` (default: 0%).

## Coverage

Coverage has no action of its own: it is two Go toolchain commands, `go test -coverprofile=coverage.out` over the packages you care about and `go tool cover -html=coverage.out`. Carry the feature tags, or the run judges a tree in which no gated plugin registers. Coverage is a sanity check, not a target: the goal is that every non-trivial code path has a test, not that a percentage number stays above a threshold. The maintainer cares about whether the test actually exercises the logic, not whether the line is counted.

## Test health

A suite can grow indefinitely while the share of behaviour it would actually catch a regression in falls, and no count of tests can show that. `./le test health update` regenerates [a dashboard](https://github.com/ze-software/ze/blob/main/docs/features/test-health.md) that asks whether the testing is *correct* rather than whether it is large. Every metric on it belongs to one of three questions: would something go red if the code were wrong, what is not covered at all, and what is knowingly broken. Anything that belongs to none of the three is volume and is deliberately left off.

The structural facts on that page (which test files nothing runs, which RFCs have no test pair, every metric's status) are gated by `./le test health check`, a stage of the full verification, and cannot lag the tree. The volume counters are not gated on purpose: a check that fired on the majority of commits that add a test would be routed around rather than read.

Two ratchets enforce sensitivity from the tree itself:

| Ratchet | Fires when | Fix |
|---|---|---|
| assert-nothing | A `Test*` function has no reachable failure call, no assertion-library call, no compile-time assertion, and no panic. It executes code and passes unconditionally. | Add a real assertion, or annotate `// test-asserts-nothing: <why>` when the oracle is genuinely implicit, such as a must-not-panic smoke test. |
| tag-orphan | A `_test.go` build constraint needs a `ze_*` tag that no native `./le` test action supplies, so nothing ever builds it. | Add the tag to a test action, or delete the file. |

```bash
./le test sensitivity check   # The two ratchets, against the committed floor
./le test sensitivity report  # Every inert test and orphaned tag
./le test health update       # Regenerate the dashboard
./le test health record       # Append one KPI sample to the history
```

A test file nothing runs and a test that cannot fail both read as coverage while providing none. That is what these catch.

## Pre-submission checklist

Before you submit a patch:

1. The tests your change reaches are green: its packages under `./le test unit pkg`, and the functional suites that exercise it.
2. `./le repo compiles check` is green once the commit lands.
3. Any new code has unit tests.
4. Any new user-facing behaviour has a functional test.
5. Any new external-input parser has a fuzz harness.
6. Documentation updates land in the same commit.

If all of these are true, run `/ze-review-deep` in Claude Code and fix whatever it surfaces. Then submit.

## See also

- [Building](building) for the commands that produce the binaries.
- [Debugging](debugging) for what to do when a test fails.
- [CI](ci) for what runs automatically on every PR.
- [Performance](performance) for the `./le perf` BGP benchmark tool.
- [Mock Servers](mock-servers) for the `./le mock` servers used in functional tests.
- [In-tree functional tests](https://github.com/ze-software/ze/blob/main/docs/functional-tests.md) for the full `.ci` reference.

> Adapted from [main/docs/functional-tests.md](https://github.com/ze-software/ze/blob/main/docs/functional-tests.md) and [main/docs/contributing/testing.md](https://github.com/ze-software/ze/blob/main/docs/contributing/testing.md).
