> **Pre-Alpha.** This page describes behavior that may change.

Ze's CI runs the same `./le` actions that you run locally, so that "works locally" and "passes CI" are the same statement. CI runs on GitHub Actions, and the workflows live in the repository under `.github/workflows/`. Validation previously ran on Codeberg's shared Woodpecker runners; that pipeline is gone.

This page covers what actually runs when you push a branch, what to expect, and what to do when it fails.

## The workflows

| Workflow | Trigger | What it runs |
|---|---|---|
| `verify.yml` | Every push and pull request | The stages of `./le verify list mode full`, split over six shards. The merge gate. |
| `govulncheck.yml` | Nightly, plus manual | `./le verify deps vulnerability`. Dependency vulnerability scan. |
| `evidence-nightly.yml` | Nightly, plus manual | Fuzz, kernel integration, BGP interop, and IPsec interop. Advisory. |
| `qemu-nightly.yml` | Nightly, plus manual | The Linux-only functional surface, inside a QEMU VM. Advisory. |
| `perf-nightly.yml` | Nightly, plus manual | Performance benchmarks. |
| `codeql.yml` | Scheduled and on push | CodeQL static analysis across the shipped build-tag combinations. |

### What the verify runner needs

Two of the merge gate's requirements are easy to miss when reading the workflow.

**A full clone.** `actions/checkout` is pinned to `fetch-depth: 0`. A shallow clone attributes every file to the graft commit, so the test-health collector cannot derive package age and answers `unknown`, which never matches the `ok` committed in the tree. The regeneration gate was then red on every run with a diagnostic that could not fix it.

**A second loopback address.** The runner adds `fd00::2/128` to `lo` before it reads the stage list. A BGP session needs a different address at each end, and a host is given exactly `::1` in IPv6, so the IPv6 fixtures have nowhere to put the far end. The IPv4 fixtures spend `127.0.0.0/8`, which Linux already routes to `lo`. `./le setup install` adds the same address on a developer machine.

## What gates a merge

`verify.yml` reads the ordered stage list, splits it round-robin over six shards, and runs each stage as its own `./le` action. The list is deliberately not duplicated in the workflow: it lives in `StagesForMode` (`internal/le/verify/engine/stages.go`) and nowhere else, so a gate missing from that function runs nowhere. Read the live list with `./le verify list mode full`.

That single-source arrangement is the point. Registering a new `./le` action is not enough; it has to be in the stage list to actually gate anything.

## What runs on a schedule instead

Three kinds of work run nightly rather than on every push.

**Vulnerability scanning.** `./le verify deps vulnerability` runs govulncheck against the Go vulnerability database and reports issues reachable from Ze's own call graph. This one is not kept off the merge path: it is a stage of full verification as well. The nightly run repeats the same action, which is what catches an advisory published after a commit passed its gate. The other supply-chain guard is the vendored-updater fix-marker test in the unit suite.

**Heavy evidence.** Fuzz targets and the kernel integration suites need root and `CAP_NET_ADMIN`, so they run nightly on a runner that has them, and each job is advisory. `evidence-nightly.yml` also runs the BGP interop suite and the IPsec interop suite, which had a runner and no automated caller.

**The Linux-only functional surface.** `qemu-nightly.yml` is its own scheduled, advisory workflow with three jobs: `needs-linux` (`./le qemu all-tests`, run inside the guest with `ZE_QEMU_LINUX_ONLY=1`), `protocol-labs` (LDP and IS-IS against FRR, VRRP against keepalived), and `runtime-kernel-labs` (L2TP, PPPoE against accel-ppp, traffic usage). It is not a merge gate: one job boots a VM, cross-compiles four Linux binaries, and runs every functional suite inside it, on a budget of 5400 seconds.

Two things make it work on a hosted runner. A udev rule grants the runner user `/dev/kvm` when the device is present, and QEMU is started with `-machine accel=hvf:kvm:tcg`, so an unusable `/dev/kvm` costs time rather than stopping the run. Every job that runs a kernel-guarded target stages the kernel first with `./le build-artifacts host` and `./ze-host appliance kernel --target runtime --arch amd64`; a wiring test refuses a job that does not.

**Everything else on demand.**

- `gomu run`. Mutation testing via [gomu](https://github.com/sivchari/gomu), driven directly; `./le mutation record-history` and `./le test-health record` are the two steps after it. Advisory only. See [Testing](testing#mutation-testing).
- `./le integration interop`. Docker-based interop against FRR, BIRD, GoBGP.
- `./le integration live-rpki`. Live BGP tests against real RPKI caches and looking glasses.
- `./le integration stress`. Long-duration stress runs.

Ask the maintainer to run these if your change touches the relevant area.

## How to read a failing CI run

The first thing to look at is whether the failure happened before or after `./le verify lint run`. If lint failed, the run did not get far enough to run tests, and the fix is in the lint output.

If the failure is in a unit test, the test output names the package and the test. `go test` output is not the friendliest, but the structure is predictable. Look for the `--- FAIL:` lines.

If the failure is in a functional test, the runner prints a diff between the expected output and the actual output. Look at the diff first: most functional failures are either "encoder produced different bytes" (real bug) or "expected output is stale" (the `.ci` file needs updating).

If the failure is in a fuzz test, the fuzzer saved a reproducer under `testdata/fuzz/<target>/`. Add it to your local corpus, reproduce it, fix the parser, and commit the reproducer alongside the fix.

## Reproducing CI failures locally

The whole pipeline runs from `./le`. The same action will reproduce the same failure locally.

```bash
./le verify lint run   # Reproduce the lint failure
./le test-unit         # Reproduce the unit failure
./le functional
./le fuzz run
```

If something passes locally and fails in CI, the usual culprit is a flaky test. Rerun the specific test with `--count 10` to make the flake visible.

```bash
ze-test bgp encode --count 10 <test-nick>
```

A test that passes nine out of ten times is a bug, not a flake. Find the race, fix it, do not mark the test as "known flaky".

## `mode full` vs `mode changed`

`./le verify current mode full` is the thorough run: lint, the static and wiring gates, the generated-artifact checks, unit tests, functional tests, and ExaBGP. It is what the merge gate runs and what you should run before submitting. `mode changed` is the finest-grained iteration target: it drops the three whole-tree stages (the evidence vet, the full cached unit pass, and the allocation benchmarks) and runs the race pass over the package groups your branch has touched. Use it on every save during development.

```bash
./le verify current mode full      # What CI runs: lint, static gates, unit, functional, ExaBGP
./le verify current mode changed   # The same gate, scoped to what you touched
./le verify list mode full         # The live stage list
```

There is no lighter aggregate action. For a quick sanity check, run the stages you want by name: `./le verify lint run`, then `./le test-unit`.

## What neither the gate nor the schedule runs

`./le verify current mode full` runs 43 stages and the nightly workflows run about a dozen more. `./le` registers many more gates, reports and generated-artifact checks than that, so a large set is in neither and is run by nobody unless you ask for it. That set is deliberately outside the merge gate: the gate must be fast and decisive, while most of what these surface is a census with no verdict to give. The three cadence targets that used to collect them went with the rest of the Make tree, and each member is now an action you run by name: `./le repository check`, `./le ste review`, `./le spec status`, `./le journal report`, `./le setup check`, `./le consistency`, `./le test-health record`. Run `./le` with no arguments for the whole population. See [Building](building#cadence-targets).

One check belongs to neither list for a different reason. `./le repository tracked-build check` compiles what git holds rather than the working tree, so it judges HEAD after a commit lands. It is a stage of `./le verify current` in both modes and a structural gate on the commit path.

## Doc drift

```bash
./le docvalid doc-drift
```

`./le docvalid doc-drift` scans the in-tree documentation for claims that no longer match the code: a flag that was removed, a command name that changed, a plugin that is no longer shipped. If your change renames a flag or moves a command, run this action locally and fix whatever it surfaces.

## When the build fails for no obvious reason

If a build fails and the failure does not come from your changes:

1. Pull the latest `main` and rebase.
2. `./le session reap` and `go clean -cache`, then rebuild from scratch.
3. Check if the vendored third-party code is out of sync (`./le vendor-web check`).
4. Check if there is a known issue in the maintainer's status.

If none of those fix it, ask the maintainer. It is often faster than debugging CI flakes alone.

## See also

- [Building](building) for the build and test actions.
- [Testing](testing) for what the test suites actually do.
- [Contributing](contributing) for the pre-submission checklist.

> Adapted from [main/docs/contributing/ci-test-coverage.md](https://github.com/ze-software/ze/blob/main/docs/contributing/ci-test-coverage.md) and [main/.github/workflows/](https://github.com/ze-software/ze/tree/main/.github/workflows).
