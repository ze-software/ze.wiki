> **Pre-Alpha.** This page describes behavior that may change.

Ze's CI runs the same `./le` actions that you run locally, so that "works locally" and "passes CI" are the same statement. CI runs on GitHub Actions, and the workflows live in the repository under `.github/workflows/`. Validation previously ran on Codeberg's shared Woodpecker runners; that pipeline is gone.

This page covers what actually runs when you push a branch, what to expect, and what to do when it fails.

## The workflows

| Workflow | Trigger | What it runs |
|---|---|---|
| `verify.yml` | Every push and pull request, plus manual | The stages of `./le verify list full`, split over thirteen shards. The merge gate. A branch push is skipped when its open pull request already has a run for the same commit. |
| `govulncheck.yml` | Nightly, plus manual | `./le verify deps vulnerability`. Dependency vulnerability scan. |
| `evidence-nightly.yml` | Nightly, plus manual | Fuzz, Docker peers, live RPKI, kernel integration, and the BGP, IPsec, RADIUS, L2TP and PPPoE interop suites. Advisory. |
| `qemu-nightly.yml` | Nightly, plus manual | The Linux-only functional surface, inside a QEMU VM. Advisory. |
| `perf-nightly.yml` | Nightly, plus manual | Checks the committed performance history for a regression. It measures nothing itself. |
| `codeql.yml` | Push and pull request on `main`, plus weekly | CodeQL static analysis across the shipped build-tag combinations. |
| `dependabot-vendor-patches.yml` | Pushes to Dependabot's Go module branches | Re-applies Ze's patches to vendored third-party modules, which a plain `go mod vendor` from Dependabot drops, and pushes the result to Dependabot's branch. |
| `preview.yml` | Manual | Prepares and checks an unpublished preview build. |
| `release-rebuild.yml` | A release tag | Rebuilds the unsigned release artifacts and their hash list from the tag. |

### What the verify runner needs

Two of the merge gate's requirements are easy to miss when reading the workflow.

**A full clone.** `actions/checkout` is pinned to `fetch-depth: 0`. A shallow clone attributes every file to the graft commit, so the test-health collector cannot derive package age and answers `unknown`, which never matches the `ok` committed in the tree. The regeneration gate was then red on every run with a diagnostic that could not fix it.

**A second loopback address.** The runner adds `fd00::2/128` to `lo` before it reads the stage list. A BGP session needs a different address at each end, and a host is given exactly `::1` in IPv6, so the IPv6 fixtures have nowhere to put the far end. The IPv4 fixtures spend `127.0.0.0/8`, which Linux already routes to `lo`. `./le setup install` adds the same address on a developer machine.

## What gates a merge

`verify.yml` reads the ordered stage list, splits it round-robin over thirteen shards, and runs each stage as its own `./le` action. Each shard gets one heavy stage: lint, six Staticcheck pieces, two cached unit passes, three race passes, and the gating functional suites. A red shard does not cancel the others. The list is deliberately not duplicated in the workflow: it lives in `StagesForMode` (`internal/le/verify/engine/stages.go`) and nowhere else, so a gate missing from that function runs nowhere. Read the live list with `./le verify list full`. Besides the heavy stages it holds the architecture, plugin, config, doc and rule gates, the tracked-tree compile check, the generated-artifact checks, the dependency and vulnerability stages, the unit and race passes, ExaBGP, and the gating functional suites.

That single-source arrangement is the point. Registering a new `./le` action is not enough; it has to be in the stage list to actually gate anything.

## What runs on a schedule instead

Three kinds of work run nightly rather than on every push.

**Vulnerability scanning.** `./le verify deps vulnerability` runs govulncheck against the Go vulnerability database and reports issues reachable from Ze's own call graph. This one is not kept off the merge path: it is a stage of full verification as well. The nightly run repeats the same action, which is what catches an advisory published after a commit passed its gate. The other supply-chain guard is the vendored-updater fix-marker test in the unit suite.

**Heavy evidence.** Fuzz targets and the kernel integration suites need root and `CAP_NET_ADMIN`, so they run nightly on a runner that has them, and each job is advisory. `evidence-nightly.yml` also runs the BGP interop suite and the IPsec interop suite, which had a runner and no automated caller.

**The Linux-only functional surface.** `qemu-nightly.yml` is its own scheduled, advisory workflow with three jobs: `needs-linux` (`./le test qemu guest-binaries`, then every Linux-only functional test inside the guest), `protocol-labs` (LDP and IS-IS against FRR, VRRP against keepalived), and `runtime-kernel-labs` (L2TP, PPPoE against accel-ppp, traffic usage). It is not a merge gate: one job boots a VM, cross-compiles four Linux binaries, and runs every functional suite inside it, on a budget of 5400 seconds.

Two things make it work on a hosted runner. A udev rule grants the runner user `/dev/kvm` when the device is present, and QEMU is started with `-machine accel=hvf:kvm:tcg`, so an unusable `/dev/kvm` costs time rather than stopping the run. Every job that runs a kernel-guarded target stages the kernel first with `./le build host-driver run` and `./ze-host appliance kernel --target runtime --arch amd64`; a wiring test refuses a job that does not.

**Everything else on demand.**

- `gomu run`. Mutation testing via [gomu](https://github.com/sivchari/gomu), driven directly; `./le test mutation record` and `./le test health record` are the two steps after it. Advisory only. See [Testing](testing#mutation-testing).
- `./le test integration interop`. Docker-based interop against FRR, BIRD, GoBGP. The evidence nightly runs it inside a QEMU guest on Ze's own kernel through `./le test qemu docker-lab`.
- `./le test integration live-rpki`. Live BGP tests against real RPKI caches and looking glasses.
- `./le test integration stress`. Long-duration stress runs.

Ask the maintainer to run these if your change touches the relevant area.

## How to read a failing CI run

The first thing to look at is which stage failed, since every shard runs to its end whatever the others do. Several shards can be red for one cause: fix a lint or compile failure first, because it often explains the test failures beside it.

If the failure is in a unit test, the test output names the package and the test. `go test` output is not the friendliest, but the structure is predictable. Look for the `--- FAIL:` lines.

If the failure is in a functional test, the runner prints a diff between the expected output and the actual output. Look at the diff first: most functional failures are either "encoder produced different bytes" (real bug) or "expected output is stale" (the `.ci` file needs updating).

If the failure is in a fuzz test, the fuzzer saved a reproducer under `testdata/fuzz/<target>/`. Add it to your local corpus, reproduce it, fix the parser, and commit the reproducer alongside the fix.

## Reproducing CI failures locally

The whole pipeline runs from `./le`. The same action will reproduce the same failure locally.

```bash
./le go lint run                 # Reproduce the lint failure
./le test unit <group>           # Reproduce the unit failure in one component group
./le test functional <suite>     # Reproduce one functional suite
./le test fuzz run
```

Each CI stage is an `./le` action of the same name, so a red stage names the command that reproduces it.

If something passes locally and fails in CI, the usual culprit is a flaky test. Rerun the specific test with `--count 10` to make the flake visible.

```bash
./le test bgp encode --count 10 <test-index>
```

A test that passes nine out of ten times is a bug, not a flake. Find the race, fix it, do not mark the test as "known flaky".

## Full verification and scoped runs

`./le verify current` is the full run: every stage CI runs, in a fresh detached worktree at HEAD (`fast` runs the changed-files population in place instead). It takes hours and loads the whole machine, so it refuses to start unless stdin and stdout are terminals, and it is the release check rather than a per-change step. `./le verify changed` runs the scoped population of one change set (the tests, vet, lint, Staticcheck rows, race groups and functional suites it reaches) in a fresh worktree.

```bash
./le verify list full         # The live stage list CI shards
./le verify list fast         # The changed-files population
./le repo changed packages    # The packages this change set reaches
```

Day to day, run the stages and tests your change reaches by name: `./le go lint run`, `./le test unit <group>`, `./le test functional <suite>`. GitHub CI verifies every pushed commit.

## What neither the gate nor the schedule runs

`./le` registers many more gates, reports and generated-artifact checks than CI and the nightly workflows run, so a large set is run by nobody unless you ask for it. That set is deliberately outside the merge gate: the gate must be fast and decisive, while most of what these surface is a census with no verdict to give. Each is an action you run by name, for example `./le repo check`, `./le doc ste`, `./le spec status`, `./le spec journal`, `./le setup check`, `./le doc consistency`, `./le test health record`. `./le help` lists the whole population. See [Building](building#checks-outside-the-merge-gate).

`./le repo compiles check` compiles what git holds rather than the working tree, so it judges HEAD after a commit lands. It is a stage of the full verification.

## Doc drift

```bash
./le doc consistency
```

`./le doc consistency` scans the in-tree documentation for claims that no longer match the code: a flag that was removed, a command name that changed, a plugin that is no longer shipped. If your change renames a flag or moves a command, run this action locally and fix whatever it surfaces.

## When the build fails for no obvious reason

If a build fails and the failure does not come from your changes:

1. Pull the latest `main` and rebase.
2. Check the disk. A wave of unrelated build failures, `no space left on device` or `cache entry not found` means the cache disk is full: run `./le scratch trim`, then `./le scratch clean`, which removes only entries older than three hours.
3. Check if the vendored third-party code is out of sync (`./le web vendor check`, and `./le setup install` for the Go `vendor/` tree).
4. Check if there is a known issue in the maintainer's status.

If none of those fix it, ask the maintainer. It is often faster than debugging CI flakes alone.

## See also

- [Building](building) for the build and test actions.
- [Testing](testing) for what the test suites actually do.
- [Contributing](contributing) for the pre-submission checklist.

> Adapted from [main/docs/contributing/ci-test-coverage.md](https://github.com/ze-software/ze/blob/main/docs/contributing/ci-test-coverage.md) and [main/.github/workflows/](https://github.com/ze-software/ze/tree/main/.github/workflows).
