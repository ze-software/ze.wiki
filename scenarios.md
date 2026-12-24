> **Pre-Alpha.** This page describes behavior that may change.

A chaos scenario in Ze is a configuration of the chaos orchestrator, `./le chaos run`: the number of mock peers, the address families they negotiate, the duration, the chaos seed and rate, and any explicit chaos actions. You build one by combining `./le chaos run` flags, and you can save and replay the exact event sequence through event logs. The orchestrator is part of `le`, the development launcher; the old standalone `ze-chaos` program is gone.

This page covers the operator view of writing and running scenarios. If you want the deeper material about the orchestrator design, the convergence tracker, or the property model, read the [in-tree chaos testing guide](https://github.com/ze-software/ze/blob/main/docs/guide/chaos-testing.md).

## The two running modes

`./le chaos run` has two modes, and the choice matters because they target different kinds of bugs.

**Real-network mode.** The orchestrator runs mock peers over real TCP sockets against a real daemon. Slower than in-process, but it exercises the kernel network path, which is where a handful of Ze's known edge cases live. By default it forks the daemon itself: the `ze` that `--binary` names, else the `ze` on `PATH`.

```bash
./le chaos run --seed 42 --peers 8 --duration 60s
./le chaos run --binary ./bin/ze --seed 42 --peers 8 --duration 60s
```

`--application frr` or `--application bird` forks FRR's bgpd or BIRD instead, so the same scenario runs against another implementation.

If you would rather start the daemon yourself, `--pipe` writes the Ze config to stdout and the diagnostics to stderr, so a pipe feeds the config directly into the daemon. `--config-out` writes it to a file instead. Both are for `--application ze` only, and neither can be combined with the other.

```bash
./le chaos run --pipe --seed 42 --peers 8 --duration 60s | ./bin/ze -

./le chaos run --config-out chaos.conf --seed 42 --peers 8
ze start chaos.conf
```

`--config-only` generates the config to stdout and exits without running anything.

**In-process mode.** Mock network, virtual clock, fully deterministic. This is the mode you want in CI: it is fast, it does not need root, and it produces the same fault sequence on every run.

```bash
./le chaos run --in-process --seed 42 --duration 30s
```

In-process mode runs the reactor inside the orchestrator, so it starts no daemon and works with `--application ze` only.

## Building a scenario

The most common flags, in the order you usually reach for them:

| Flag | Purpose |
|---|---|
| `--seed <N>` | PRNG seed. Same seed plus same rate equals same fault sequence. |
| `--peers <N>` | Number of mock peers, 1 to 50 (default 4). |
| `--duration <dur>` | How long the run lasts. |
| `--families <list>` | Only these families (comma-separated). `--exclude-families` removes families instead. |
| `--chaos-rate <0-1>` | Per-peer probability of a chaos action per interval (default 0.1). `--chaos-interval` sets the interval (default 1s). |
| `--convergence-deadline <dur>` | Deadline for the convergence property check. |
| `--properties <list>` | Which property validators to run. `all` runs all of them, `list` prints them. Off by default. |
| `--event-log <file>` | Record the run as an NDJSON event log. |
| `--replay <file>` | Replay a recorded event log through the validation model. |
| `--shrink <file>` | Reduce a recorded run to its minimal reproduction. |
| `--chaos-actions <list>` | Enable the parameterized (v2) chaos actions by name. |

A full-family deterministic run that validates all properties and records everything:

```bash
./le chaos run --in-process --seed 42 --duration 60s \
         --peers 8 --families ipv4/unicast,ipv6/unicast \
         --chaos-rate 0.2 \
         --properties all \
         --convergence-deadline 5s \
         --event-log run.ndjson
```

## Replay and shrink

A failing run from the event log can be replayed deterministically. Replay feeds the recorded event stream through the validation model, without starting a daemon, so the same stream reproduces the same verdict every time.

```bash
./le chaos run --replay run.ndjson
```

When a failing run is too long to debug, shrink it. The shrinker repeatedly removes events and replays the result to find the smallest subset that still breaks the property. It prints the event counts and the minimal reproduction, one numbered step per line (peer, event type, prefix), on stderr. It does not write a new event log.

```bash
./le chaos run --shrink run.ndjson
```

`--shrink`, `--replay` and `--diff` are mutually exclusive. The shrunk step list is what you turn into a test.

## Properties

`--properties all` validates five protocol-level invariants while the run is happening. You can also list them individually.

| Property | What it checks |
|---|---|
| `convergence-deadline` | Every route reaches every peer that should see it within the deadline, despite the faults. |
| `route-consistency` | The RIB matches the peers' adj-RIB-out after recovery. |
| `no-duplicate-routes` | No peer receives duplicate announcements for the same prefix. |
| `hold-timer-enforcement` | Hold timers are enforced correctly under fault conditions. |
| `message-ordering` | Messages are delivered in the correct order. |

`./le chaos run --properties list` shows the current list from the running binary. Adding a property in the code makes it appear here automatically.

## Chaos actions

The orchestrator injects chaos from the peer side. Its actions are `tcp-disconnect`, `notification-cease`, `hold-timer-expiry`, `disconnect-during-burst`, `reconnect-storm`, `connection-collision`, `malformed-update`, `config-reload`, `slow-read`, `clock-drift`, `route-burst`, `withdrawal-burst`, `route-flap`, `slow-peer`, `zero-window`, `iface-link-flap` and `iface-addr-remove`. `./le chaos run --help` lists the parameterized ones that `--chaos-actions` enables.

## Fault categories inside the daemon

Separately, the daemon itself can inject faults: `ze --chaos-seed <N> --chaos-rate <f> start <config>` wraps its own operations. The same seed gives the same random choices, but on a real clock and network they can land on different operations in each run. Seed `0` disables it, `-1` uses the current time. They touch three things.

| What | Fault |
|---|---|
| Clock and timers | The time read is off by up to 50 ms, a timer runs for 0.8 to 1.2 times its duration, a sleep lasts up to twice as long. |
| Outgoing connections | Refused, delayed by 1 to 5 seconds, or closed after the first bytes are written. |
| Listeners | The bind fails, or a connection is accepted late. |

It does not corrupt messages or drop routes. The simulated peers of `./le chaos run` send malformed updates.

The daemon's `--chaos-rate` controls how often any of these trigger. `0.0` means never. `1.0` means every operation. `0.1` (the default) is the one you want for a reasonable balance between stress and progress.

## When to use which

The honest list.

- **Deterministic repro of a failing test.** `--in-process --seed <N>` with the same flags as the failing run, or `--replay failing.ndjson` to re-check the recorded stream.
- **Fast CI smoke test.** `--in-process --seed <fixed>` with a short duration and `--properties convergence-deadline`.
- **Exercising the real network path before a release.** Real-network mode, longer duration, `--properties all`.
- **Hunting a specific bug.** Record with `--event-log`, fail, shrink, commit the shrunk scenario as a test.

## Additional flags

These flags extend the scenario model with comparison, backpressure, load, and observability controls.

### Event log comparison

`--diff` and `--diff2` compare two event logs and report the first point where they diverge. Each requires the other. Useful for understanding what changed between two runs with different seeds or code versions.

```bash
./le chaos run --diff run-a.ndjson --diff2 run-b.ndjson
```

### Slow-reader simulation

`--slow-peers` and `--slow-read-delay` simulate peers that read slowly, exercising backpressure paths in the route server. The specified number of peers will delay every read by the given duration.

```bash
./le chaos run --seed 42 --peers 8 --slow-peers 2 --slow-read-delay 1s
```

### Heavy peer simulation

`--heavy-peers` (percentage) and `--heavy-routes` (count) designate a fraction of peers as heavy senders. Heavy peers inject far more routes than the base count, simulating full-table peers in a mixed environment.

```bash
./le chaos run --seed 42 --peers 10 --heavy-peers 10 --heavy-routes 1000000
```

### Route churn

`--churn-rate` sets the percentage of routes churning per second per peer. When `--route-rate` is not explicitly set, it is derived from the churn rate. This controls how much route dynamics stress the convergence path.

```bash
./le chaos run --seed 42 --peers 8 --churn-rate 0.05
```

### Warmup delay

`--warmup` sets the delay before chaos events start firing (default 5s). This gives the route server time to establish sessions and converge before faults are injected.

```bash
./le chaos run --seed 42 --peers 8 --warmup 10s
```

### Observability endpoints

`--metrics` starts a Prometheus metrics endpoint for the orchestrator itself, exposing per-peer and per-property counters. `--pprof` starts a pprof HTTP server for profiling the orchestrator during long runs, and `--ze-pprof` injects one into the generated Ze config. `--web` serves the live dashboard and `--mcp` an MCP server for AI queries.

```bash
./le chaos run --seed 42 --peers 8 --metrics :9090 --pprof :6060
```

## See also

- [Chaos testing index](chaos-testing) for the why and the overall shape.
- [Dashboard](dashboard) for the live web UI that watches runs in real time.
- [Property verification](property-verification) for what the invariants actually check.

> Adapted from [main/docs/guide/chaos-testing.md](https://github.com/ze-software/ze/blob/main/docs/guide/chaos-testing.md).
