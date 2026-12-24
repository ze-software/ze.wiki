> **Pre-Alpha.** This page describes behavior that may change.

Chaos testing is built into Ze. It is not a side project or a separate repo. The daemon ships with a chaos mode that can inject faults at runtime, and there is an orchestrator (`./le chaos run`, part of the `le` development launcher) that drives multiple BGP peers against a Ze instance, validates protocol-level invariants under fault, and ships with a web dashboard for watching it happen.

The point is to find bugs that the unit tests cannot. Ze-chaos also includes an MCP server for AI-driven chaos testing and a Watchdog consumer for automated monitoring. Race conditions between the FSM and the RIB. Convergence regressions. Half-open sockets that the parser handles wrong. Plugins that crash when an event arrives in an order they did not expect. The kind of thing you only find in production unless something pushes the system into that state on purpose.

This section is the operator's view of chaos testing. The deeper architecture reference lives in the [in-tree chaos testing guide](https://github.com/ze-software/ze/blob/main/docs/guide/chaos-testing.md) and the [chaos web dashboard architecture](https://github.com/ze-software/ze/blob/main/docs/architecture/chaos-web-dashboard.md).

![Chaos dashboard overview](images/chaos-dashboard-overview.png)

## Two surfaces

There are two ways to enable chaos in Ze.

The first is a flag pair on `ze` itself. The flags are global, so they go before `start`.

```bash
ze --chaos-seed 42 --chaos-rate 0.1 start config.conf
```

`--chaos-seed` is the PRNG seed. `0` disables chaos entirely with zero overhead. `-1` is time-based. Any other value seeds the PRNG, so the random choices repeat. `--chaos-rate` is the per-operation fault probability between `0.0` and `1.0`.

The second is the orchestrator, run with `./le chaos run`. It used to be a separate `ze-chaos` program; it now lives inside `le`, which builds itself, so there is no separate binary to build. It runs a configurable number of mock peers, generates routes, validates that the route table converges, and injects faults along the way. It has both a real-network mode and an in-process mode with a virtual clock for fully deterministic runs.

By default the orchestrator forks the daemon as a child process: you no longer need to pipe a config into a separately started `ze`. Point it at a binary with `--binary` (it auto-discovers one in `PATH` if you do not), and it generates the config, starts the child, drives the run, and detects a crash if the child dies. Auto port allocation (`--port 0`, the default) asks the kernel for a free port so parallel runs do not collide.

```bash
# Fork mode (default): the orchestrator starts ze as a child process
./le chaos run --seed 42 --peers 8 --duration 60s
./le chaos run --binary ./bin/ze --seed 42 --peers 8 --duration 60s

# In-process: mock network + virtual clock, fully deterministic
./le chaos run --in-process --seed 42 --duration 30s

# Pipe mode (legacy): config on stdout, you start ze yourself
./le chaos run --pipe --seed 42 --peers 8 --duration 60s | ./bin/ze -
```

The in-process mode is the one you want in CI. Real network mode is the one you want when you suspect the bug is in the OS network path.

Timed runs (`--duration`) pause automatic fault and route-churn scheduling during a final settle window before the observation cutoff so disconnected peers can finish reconnecting and in-flight withdrawals can converge. Full-table heavy peers are opt-in (`--heavy-peers` defaults to `0`).

## Swarm fuzzing and wire-level faults (VOPR-style)

In `--in-process` mode, `le chaos` supports deterministic wire-level TCP stream faults and online reactor invariant checks inspired by TigerBeetle's VOPR simulator:

- **Wire-level stream faults**: `--stream-fragment-rate` splits BGP reads and writes into chunks up to 19 bytes (mid-header and mid-UPDATE), `--stream-blackhole-rate` stalls one direction on the virtual clock to simulate half-open blackholes, and `--stream-reset-rate` writes truncated frames before abruptly resetting the connection.
- **Online `StateChecker`**: samples every live reactor peer on each virtual tick and at settle. It validates recorded FSM transitions (RFC 4271 Section 8.2.2), checks non-zero `RemoteRouterID` and legal negotiated `HoldTime`/`KeepaliveTime` bounds while Established, asserts monotonic per-peer lifetime counters, queries `show rib bgp | status` at settle, computes a deterministic FNV-64a state hash, and checks `reactor.ReadPoolInUse()` for buffer leaks after teardown.
- **Multi-seed swarm runner (`./le chaos fuzz`)**: sweeps random seeds in fast in-process mode, randomizing peer topology, address families, Graceful Restart negotiation, BGP chaos actions (including RFC 7606 `malformed-update`), and stream fault rates per seed.

```bash
# Sweep 20 seeds across 4 parallel workers with automatic failure shrinking
./le chaos fuzz --seeds 20 --workers 4 --duration 15s --shrink

# Run a 5-minute campaign checking run-to-run state hash determinism
./le chaos fuzz --time-budget 5m --workers 4 --check-determinism --out-dir tmp/fuzz-failures

# Reproduce a single seed with wire-level fragmentation
./le chaos run --in-process --seed 1000 --duration 15s --stream-fragment-rate 0.5 --properties all
```

## Interface faults (Linux netns)

`iface-link-flap` and `iface-addr-remove` send netlink requests to bring a Linux interface down and back up or remove and restore an address. On a loopback run with no target interface set, both actions are no-ops. Inside a Linux network namespace carrying a veth pair between Ze and simulated peers, specify the target interface and source address:

```bash
./le chaos run \
  --local-addr 10.242.0.1 \
  --peer-local-addr 10.242.0.2 \
  --chaos-actions iface-link-flap,iface-addr-remove \
  --fault-iface veth1 \
  --fault-addr 10.242.0.2/24 \
  --fault-iface-cycles 1 \
  --fault-iface-interval 500ms \
  --duration 60s
```

| Flag | Description | Default |
|---|---|---|
| `--fault-iface <name>` | Interface targeted by `iface-link-flap` and `iface-addr-remove`. | empty (no-op) |
| `--fault-addr <cidr>` | IP/prefix cycled on `--fault-iface` by `iface-addr-remove`. | empty (no-op) |
| `--fault-iface-cycles <N>` | Link down/up cycles per `iface-link-flap` (1 to 20). | `1` |
| `--fault-iface-interval <dur>` | Pause between interface fault transitions. | `500ms` |
| `--peer-local-addr <addr>` | Source IP simulated peers bind when dialing Ze. | kernel default |

Configured interface fault flags apply to both automatic scheduled ticks and manual triggers (web dashboard or MCP `chaos_control`) unless a trigger supplies explicit `iface` or `addr` parameters.

## Multi-daemon: FRR and BIRD

The same chaos scenario can run against FRR (`bgpd`) or BIRD instead of Ze. The orchestrator generates the matching daemon config and, in fork mode, starts the daemon itself, so one fault sequence can be replayed across different BGP implementations.

```bash
# Generate config to inspect (no run)
./le chaos run --config-only --application frr  --seed 42 --peers 4
./le chaos run --config-only --application bird --seed 42 --peers 4

# Fork the daemon and run the scenario
./le chaos run --application frr  --seed 42 --peers 4 --duration 60s
./le chaos run --application bird --binary /usr/sbin/bird --seed 42 --peers 4 --duration 60s
```

FRR and BIRD use a single BGP port and identify peers by source IP (`127.0.0.x`), unlike Ze's per-peer port model. On macOS, create loopback aliases (`sudo ifconfig lo0 alias 127.0.0.$i`) for each peer first; Linux routes `127.0.0.0/8` to loopback by default. The [in-tree chaos testing guide](https://github.com/ze-software/ze/blob/main/docs/guide/chaos-testing.md) covers running FRR or BIRD in Docker and validating generated configs without a live session.

## Determinism is the point

An in-process run is reproducible from its seed, because its network is simulated and its clock is virtual. The same seed and the same flags produce the same faults at the same points on every run. That is what makes chaos testing useful for debugging: when run 12 breaks convergence, you take the seed and you reproduce the failure on demand.

```bash
./le chaos run --in-process --seed 42 --duration 30s       # run it twice: identical fault sequence
```

A real daemon and a real network keep their own timing. There the same seed gives the same random choices, but they can land on different operations in each run.

Combined with event logging and replay, this is the part of the chaos surface that pays for itself. You record a failing run, you reduce it to its minimal reproduction with `--shrink`, and you put the smaller scenario in the test suite.

```bash
./le chaos run --pipe --event-log run.ndjson --seed 42 | ./bin/ze -
./le chaos run --replay run.ndjson
./le chaos run --shrink  run.ndjson
```

## MCP integration

With `--mcp :PORT`, `./le chaos run` exposes a stateless MCP server (protocol revision `2026-07-28`) at `/mcp` so AI assistants can inspect state (`chaos_status`, `chaos_problems`, `chaos_peers`, `chaos_scenario`), execute commands (`chaos_execute`), and control scheduling (`chaos_control`). The `chaos_control` tool's `trigger` action dispatches faults synchronously in both fork and `--in-process` modes, reporting real per-peer dispatch outcomes rather than fire-and-forget acknowledgments. The Watchdog consumer monitors per-family convergence during runs, detecting address-family-specific regressions that per-peer convergence checks miss.

## Properties

`./le chaos run --properties all` validates five protocol-level invariants while it is running.

| Property | What it checks |
|---|---|
| Convergence deadline | Every route reaches every peer that should see it within the deadline, despite the faults. |
| Route consistency | The RIB matches the peers' adj-RIB-out after recovery. |
| No duplicate routes | No peer receives duplicate announcements for the same prefix. |
| Hold timer enforcement | Hold timers are enforced correctly under fault conditions. |
| Message ordering | Messages are delivered in the correct order. |

Use `--convergence-deadline 5s` to set the deadline for the convergence check.

## Action types (v2)

Ze-chaos v2 introduced 6 parameterized chaos action types, replacing the flat fault categories. Each action type has configurable parameters for fine-grained fault injection.

## Fault categories

What is injected depends on what you run.

| Command | Faults |
|---|---|
| `ze --chaos-seed <N> start <config>` | In the daemon itself: clock readings and timers that drift, outgoing connections refused, delayed or closed early, listeners that fail to bind or accept late. |
| `./le chaos run` | The actions of the simulated peers, described above. |
| `./le chaos run --in-process` | The same peer actions, plus faults in the byte stream: split reads and writes, a stalled direction, a frame cut short by a reset. |

## When to use it

The honest list is shorter than you might expect.

- Before deployment, to make sure your config tolerates peer failures.
- In CI, to catch races and edge cases on every commit.
- When debugging an intermittent failure, to reproduce it with a fixed seed.
- When benchmarking, to measure convergence under fault.

There is no single chaos command. Each suite runs on its own.

```bash
./le chaos selftest unit       # The chaos simulator unit suite
./le chaos selftest cli-unit   # The orchestrator's command-line tests, through ./le chaos run
./le chaos run --in-process --duration 30s --peers 4 --routes 1000 --seed 1 --quiet
./le test bgp chaos --all      # The chaos .ci integration suite
./le test bgp chaos-web --all  # The dashboard HTTP endpoint suite
```

A help word after `./le chaos run` reaches the orchestrator, which prints its own option list. In CI chaos is not a merge gate.

## See also

- [In-tree chaos testing guide](https://github.com/ze-software/ze/blob/main/docs/guide/chaos-testing.md) for the long version.
- [Chaos web dashboard architecture](https://github.com/ze-software/ze/blob/main/docs/architecture/chaos-web-dashboard.md) for how the dashboard is built.
- [Development: building](building) for the commands that wire chaos into the test suite.

> Adapted from [main/docs/guide/chaos-testing.md](https://github.com/ze-software/ze/blob/main/docs/guide/chaos-testing.md) and [main/docs/architecture/chaos-web-dashboard.md](https://github.com/ze-software/ze/blob/main/docs/architecture/chaos-web-dashboard.md).
