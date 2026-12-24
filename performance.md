> **Pre-Alpha.** This page describes behavior that may change.

`./le perf` is the BGP propagation latency benchmark tool, part of the `le` development launcher. It measures how long it takes for BGP UPDATE messages to propagate through a device under test (DUT) by establishing sender and receiver sessions, injecting routes from the sender, and timing their arrival at the receiver. The tool produces per-route latency distributions, convergence times, and throughput numbers.

## Subcommands

### send

Run a benchmark against a BGP DUT. The sender establishes a BGP session with the DUT and injects a set of routes. The receiver establishes a separate session and measures how long each route takes to arrive. Multiple iterations are run and the results are aggregated.

```bash
./le perf send --dut-addr 172.31.0.2 --dut-asn 65000
./le perf send --dut-addr 172.31.0.2 --dut-asn 65000 --routes 10000 --json
./le perf send --dut-addr 172.31.0.2 --dut-asn 65000 --family ipv6/unicast
./le perf send --dut-addr 172.31.0.2 --dut-asn 65000 --force-mp --repeat 10
```

### compare

Generate a comparison report from one or more result JSON files. Supports Markdown tables (default), self-contained HTML, and full documentation with methodology disclaimers.

```bash
./le perf compare result-ze.json result-gobgp.json
./le perf compare --html result-ze.json result-gobgp.json > report.html
./le perf compare --doc result-*.json > docs/performance.md
```

A comparison refuses any input in which a route was lost, or in which no convergence time was recorded. An older sample that lost routes is not hidden by a newer clean one.

### track

Track performance history over time from an NDJSON file and detect regressions. In `--check` mode, exits non-zero if any metric has regressed beyond the configured threshold.

```bash
./le perf track history.ndjson
./le perf track --check history.ndjson
./le perf track --html history.ndjson > trend.html
./le perf track --check --threshold-convergence 15 history.ndjson
```

### samples

Run the curated Go benchmarks of the hot paths, with no DUT involved.

```bash
./le perf samples            # Run the benchmark loops
./le perf samples check      # Check them against their ceilings
./le perf samples record     # Append ns/op, B/op and allocs/op to the history (macOS)
./le perf samples report     # Report the recorded history
```

## Key flags for `send`

| Flag | Default | Purpose |
|---|---|---|
| `--dut-addr` | (required) | DUT BGP address. |
| `--dut-asn` | (required) | DUT autonomous system number. |
| `--dut-port` | `179` | DUT BGP port. |
| `--dut-name` | `unknown` | DUT implementation name (for reports). |
| `--dut-version` | | DUT version string (for reports). |
| `--sender-addr` | `127.0.0.1` | Sender local address. |
| `--sender-asn` | `65001` | Sender autonomous system number. |
| `--receiver-addr` | `127.0.0.2` | Receiver local address. |
| `--receiver-asn` | `65002` | Receiver autonomous system number. |
| `--routes` | `1000` | Number of routes to inject. |
| `--family` | `ipv4/unicast` | Address family (`ipv4/unicast` or `ipv6/unicast`). |
| `--force-mp` | `false` | Force MP_REACH_NLRI encoding for IPv4 unicast. |
| `--seed` | `0` (random) | Deterministic PRNG seed for route generation. |
| `--repeat` | `5` | Total iterations, warmup included. |
| `--warmup-runs` | `1` | Warmup iterations (discarded from results). |
| `--warmup` | `2s` | Delay after session establishment before injecting. |
| `--reconnect-wait` | `0` | How long to keep dialing a DUT that refuses the next iteration's session. |
| `--duration` | `60s` | Maximum time to wait for convergence per iteration. |
| `--batch-size` | `0` (auto) | NLRIs per UPDATE message (0 = auto-max within 4096 bytes). |
| `--passive-listen` | `false` | Listen on port 179 for inbound DUT connections (requires root). |
| `--json` | `false` | JSON output. |
| `--output` | | Write JSON results to file (implies `--json`). |

## Benchmark commands

```bash
./le perf run                          # Build the images and run the benchmark
./le perf run dut "ze frr"             # Restrict the run to named DUTs
./le perf run step build               # Only build the DUT images
./le perf compare <result>.json ...    # Generate a comparison report from result files
./le perf record history               # Append each result to the per-DUT history
./le perf suggest                      # Say whether BGP data-plane changes warrant a run
./le perf filter                       # Throughput of the route filter paths
```

## Docker test infrastructure

The `test/perf/` directory holds the DUT configurations and the committed per-DUT history. A run writes one `<dut>.json` into `test/perf/results/`, which is a build output and is gitignored. The runner itself is `./le perf run`, which launches Ze (and optionally other implementations) in containers with isolated networking so that benchmarks are reproducible across machines.

The benchmark suite tests 8 implementations: Ze, FRR, BIRD, GoBGP, rustbgpd, RustyBGP, FreeRtr, and OpenBGPD.

A DUT whose measurement lost a route is failed, because its timings describe a transfer that did not finish.

### Route-path variant (`fib dummy`)

The stock Ze DUT runs the route-server path (`bgp-rs` and `bgp-adj-rib-in`). Its routes do not pass through the protocol RIB, the system RIB, or a FIB writer. To exercise the full control-plane route path without kernel FIB programming, select the route-path overlay:

```bash
PERF_CONFIGS_DIR=test/perf/configs-route-path ./le perf run dut ze
```

The overlay runs `bgp-rib`, `rib` (loaded by `fib { dummy { } }`), a covering static route for the sender next hop, and `fib-dummy`. Neither peer sets `rs-client true`, so `bgp-rib` owns best-path selection and dissemination. Around each pass (`live-forwarding` and `rib-propagation`), the perf runner reads `show fib dummy | counters | json` before and after the pass. It fails the pass as incomplete unless `routes-held` returns to its pre-pass value and both `installs` and `removals` rise by `routes * (1 + repeat)`.

Each result JSON records its configuration directory in `config-dir`. Both `./le perf record history` and `./le perf record evidence` refuse any overlay result. Committed route-server history in `test/perf/history/` never receives a route-path figure.

## Latest benchmark results (2026-11-22)

Measured on `main` commit `6803c60c8a` (`2026-11-22`, `darwin/arm64`, Docker Colima 8 GB RAM / 4 vCPU, `live-forwarding` pass, `100,000` IPv4 unicast routes, seed `42`, `3` measured iterations kept after `1` warmup).

All six DUTs below completed the `live-forwarding` pass with 0 routes lost (`100,000` sent, `100,000` received). `rustbgpd` (out of memory during `cargo build` inside the 8 GB VM) and `freertr` (external `../rtr` checkout not present beside the detached worktree) were not built in this run. Ze's separate `rib-propagation` pass lost routes (`0/100,000` received) and is excluded under the zero-loss comparison rule.

| DUT | Convergence | +/- | Throughput (r/s) | +/- | p99 | +/- | Withdrawal | +/- |
|---|---|---|---|---|---|---|---|---|
| bird | 101ms | 3ms | 990,099 | 29,408 | 67ms | 2ms | 545ms | 1ms |
| ze | 103ms | 3ms | 970,873 | 28,277 | 63ms | 2ms | 592ms | 1ms |
| rustybgp | 129ms | 5ms | 775,193 | 30,046 | 106ms | 3ms | 571ms | 0ms |
| gobgp | 635ms | 8ms | 157,480 | 1,984 | 599ms | 9ms | 1,146ms | 31ms |
| openbgpd | 645ms | 46ms | 155,038 | 11,056 | 616ms | 46ms | 1,037ms | 21ms |
| frr | 847ms | 12ms | 118,063 | 1,672 | 826ms | 12ms | 663ms | 2ms |

These numbers come from a development laptop running Docker containers under Colima. Use them to understand relative behavior, not as absolute claims. See [in-tree performance.md](https://github.com/ze-software/ze/blob/main/docs/performance.md) for historical runs and methodology details.

## RIB attribute bundling

The Loc-RIB uses attribute bundling to reduce memory consumption. Non-AS_PATH attributes (ORIGIN, MED, LOCAL_PREF, COMMUNITY, EXTENDED_COMMUNITY, LARGE_COMMUNITY, etc.) are stored in a shared BundlePool that deduplicates via content hashing. Each RouteEntry holds a bundle handle plus a separate AS_PATH handle, instead of one handle per attribute. Most routes share the same few sets of non-AS_PATH attributes, so most entries point to the same few bundles.

The bundling is transparent to callers: the RIB API returns the same attribute values as before.

## ribOut compact storage

The per-peer Adj-RIB-Out (ribOut) stores a small `ribOutEntry` for each route rather than a full `*Route`. The wire attribute bytes are deduplicated in a shared pool (`pool.RibOut`), so the same UPDATE sent to N peers stores one pool copy and N handles. The full `*Route` is reconstructed on demand on cold paths only (replay, show, refresh).

## AttrPool sharding

The attribute deduplication pool (`AttrPool`) uses per-pool shard counts tuned to each attribute type's cardinality. High-cardinality pools (AS_PATH, communities) get more shards; low-cardinality pools (ORIGIN, ATOMIC_AGGREGATE) get fewer. Per-shard compaction runs independently, reducing lock contention and GC pressure.

## One attribute encoder

A route Ze originates and a route it relays go through the same attribute writer. An originated route is an edit set over an empty base, and a relayed route makes the received bytes the base. The AS-path prepend and the ASN4 width transcode are resolved during one exactly-sized rebuild, so neither needs a separate borrow and copy for each destination.

## Forward-path pooling

| Change | Effect |
|---|---|
| Pooled transcode buffer | A cross-context forward takes its buffer from the read pool and adopts it onto the received UPDATE, so it is released at cache eviction rather than by the garbage collector. The buffer is aliased into an asynchronous TCP write, so it cannot be returned on function exit. |
| One attribute-section walk | The RFC 7606 validation walk also reports PrefixSID presence, so the RFC 8669 lookup needs no second walk. |
| Pooled buffer returned on stop | A forward pool that is stopped returns its pooled buffer instead of leaking it. |
| Bounded pooled writes | Every write into a pooled build buffer on both announce rails is bounded. A route that does not fit is refused and counted on `ze_bgp_announce_dropped_oversize_total`. |

## Hot-path optimization campaign

Ze has undergone a systematic optimization campaign targeting the UPDATE processing pipeline. Key results:

| Optimization | Impact |
|---|---|
| Zero-alloc AS-PATH prepend | Same-encoding eBGP forwarding avoids heap allocation. |
| Lazy monitor delivery | JSON formatting skipped when no monitor subscriber matches. |
| GC pressure reduction | Reduced allocation rate on hot paths (event delivery, RIB insert, forward dispatch). |
| Batch destination resolution | Per-peer forwarding facts precomputed at session lifecycle boundaries, not per-UPDATE. |
| Parse-once RIB insert | Attributes parsed once per UPDATE instead of per NLRI. |
| Zero-filter JSON fast path | Bypasses filter machinery when no attribute filter is set. |
| Typed event delivery | Atomic monitor count and typed delivery for hot-path events. |
| textbuf pooling | sync.Pool for text buffers, freeze-after-extract semantics. |
| appendJSONSafeString | Skips per-byte escape on safe strings. |
| Batch RPKI validation | Typed batch-validate bridge path for RPKI dispatches to adj-rib-in. |
| textbuf.Buffer migration | String building migrated to buffer-based textbuf (safe String). |
| Forwarding variance reduction | opQueue scaling and allocation removal on the forwarding path. |
| Lock-free EBGPWire | eBGP forwarding path avoids mutex contention on the wire cache. |
| Lazy community JSON | Community attributes serialized to JSON only when a consumer requests it. |
| Struct filter parse | Filter expressions parsed into typed structs at config time, not per-UPDATE string matching. |
| Parse-filter-text-once | Filter text on the modify path parsed once and reused across routes. |
| textbuf Slice/Bytes | Hot-path `String()` calls replaced with `Slice()`/`Bytes()` to avoid copy allocations. |

## See also

- [Testing](testing) for the full test suite overview.
- [Building](building) for the commands that produce the binaries.

> Adapted from [main/docs/guide/benchmarking.md](https://github.com/ze-software/ze/blob/main/docs/guide/benchmarking.md) and [main/docs/performance.md](https://github.com/ze-software/ze/blob/main/docs/performance.md).
