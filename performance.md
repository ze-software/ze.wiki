> **Pre-Alpha.** This page describes behavior that may change.

`./le perf` is the BGP propagation latency benchmark tool. It was a separate `ze-perf` program; it now lives in the `le` development launcher, and `./le perf send` is the old `ze-perf run`. It measures how long it takes for BGP UPDATE messages to propagate through a device under test (DUT) by establishing sender and receiver sessions, injecting routes from the sender, and timing their arrival at the receiver. The tool produces per-route latency distributions, convergence times, and throughput numbers.

## Subcommands

### run

Run a benchmark against a BGP DUT. The sender establishes a BGP session with the DUT and injects a set of routes. The receiver establishes a separate session and measures how long each route takes to arrive. Multiple iterations are run and the results are aggregated.

```bash
./le perf send --dut-addr 172.31.0.2 --dut-asn 65000
./le perf send --dut-addr 172.31.0.2 --dut-asn 65000 --routes 10000 --json
./le perf send --dut-addr 172.31.0.2 --dut-asn 65000 --family ipv6/unicast
./le perf send --dut-addr 172.31.0.2 --dut-asn 65000 --force-mp --repeat 10
```

### report

Generate a comparison report from one or more result JSON files. Supports Markdown tables (default), self-contained HTML, and full documentation with methodology disclaimers.

```bash
./le perf compare result-ze.json result-gobgp.json
./le perf compare --html result-ze.json result-gobgp.json > report.html
./le perf compare --doc result-*.json > docs/performance.md
```

### track

Track performance history over time from an NDJSON file and detect regressions. In `--check` mode, exits non-zero if any metric has regressed beyond the configured threshold.

```bash
./le perf track history.ndjson
./le perf track --check history.ndjson
./le perf track --html history.ndjson > trend.html
./le perf track --check --threshold-convergence 15 history.ndjson
```

## Key flags for `run`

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
| `--repeat` | `5` | Number of benchmark iterations. |
| `--warmup-runs` | `1` | Warmup iterations (discarded from results). |
| `--warmup` | `2s` | Delay after session establishment before injecting. |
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

### Route-path variant (`fib dummy`)

The stock Ze DUT runs the route-server path (`bgp-rs` and `bgp-adj-rib-in`). Its routes do not pass through the protocol RIB, the system RIB, or a FIB writer. To exercise the full control-plane route path without kernel FIB programming, select the route-path overlay:

```bash
PERF_CONFIGS_DIR=test/perf/configs-route-path ./le perf run dut ze
```

The overlay runs `bgp-rib`, `rib` (loaded by `fib { dummy { } }`), a covering static route for the sender next hop, and `fib-dummy`. Neither peer sets `rs-client true`, so `bgp-rib` owns best-path selection and dissemination. Around each pass (`live-forwarding` and `rib-propagation`), the perf runner reads `show fib dummy counters | json` before and after the pass. It fails the pass as incomplete unless `routes-held` returns to its pre-pass value and both `installs` and `removals` rise by `routes * (1 + repeat)`.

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

The Loc-RIB uses attribute bundling to reduce memory consumption. Non-AS_PATH attributes (ORIGIN, MED, LOCAL_PREF, COMMUNITY, EXTENDED_COMMUNITY, LARGE_COMMUNITY, etc.) are stored in a shared BundlePool that deduplicates via content hashing. Each RouteEntry holds a bundle handle (4 bytes) plus a separate AS_PATH handle (8 bytes), instead of 13 inline attribute handles (56 bytes).

In real-world RIBs, 97% of routes share identical non-AS_PATH attributes, so most entries point to the same few bundles. Measured on a 100K-entry RIB:

| Metric | Before | After | Improvement |
|---|---|---|---|
| Scan latency | 1,930 us | 1,586 us | -18% |
| Scan memory per op | 10,853 B | 2,281 B | -79% |
| Insert no-op latency | 56,517 us | 48,482 us | -14% |

The bundling is transparent to callers: the RIB API returns the same attribute values as before. The only observable difference is reduced memory footprint and improved cache locality.

## ribOut compact storage

The per-peer Adj-RIB-Out (ribOut) was the dominant per-peer cost. Phase 2 replaced the full per-peer `*Route` (288 B struct, 385 to 741 B measured per route) with a 16-byte `ribOutEntry`: `MsgID` (8 B) + attribute pool handle (4 B) + stale level (1 B) + padding (3 B). Wire attribute bytes are deduplicated in a shared pool (`pool.RibOut`), so the same UPDATE sent to N peers stores one pool copy and N four-byte handles. The full `*Route` is reconstructed on demand on cold paths only (replay, show, refresh).

Measured at 100K IPv4 /32 routes on an Apple M4 Max with Go 1.26 (TotalAlloc / routes, including struct, backing data, and map overhead):

| Layer | Struct | Measured | Allocs | Per-peer |
|---|---|---|---|---|
| Plugin RIB (adj-rib-in) | 32 B | 69 B | 1.0 | No |
| Plugin ribOut (before) | 288 B | 385 to 741 B | 6 to 10 | Yes |
| Plugin ribOut (after) | 16 B | ~16 B + shared pool | 0 | Entry yes, pool no |

Scaling impact across the three storage layers:

| Scenario | Plugin RIB | Plugin ribOut | Shared pool | Total |
|---|---|---|---|---|
| 100K routes, 1 peer | 7 MB | 2 MB | ~7 MB | 16 MB |
| 100K routes, 10 peers | 7 MB | 15 MB | ~7 MB | 29 MB |
| 1M routes, 10 peers | 66 MB | 153 MB | ~70 MB | 289 MB |
| 1M routes, 50 peers | 66 MB | 763 MB | ~70 MB | 899 MB |

## AttrPool sharding

The attribute deduplication pool (`AttrPool`) uses per-pool shard counts tuned to each attribute type's cardinality. High-cardinality pools (AS_PATH, communities) get more shards; low-cardinality pools (ORIGIN, ATOMIC_AGGREGATE) get fewer. Per-shard compaction runs independently, reducing lock contention and GC pressure proportionally.

## One attribute encoder

Ze had two attribute encoders: one for a route it built itself and one for a route it relays. Two encoders that emit the same route are two chances to disagree, and they did, on attribute order among other things. The second encoder is retired. A route Ze originates is now an edit set over an empty base, and a relayed route makes the received bytes the base; both go through the same writer. The two rails agree byte for byte, proven before and after the change, and no golden output moved.

The same rework removed a second full payload copy per destination on the forward rails. The AS-path prepend and the ASN4 width transcode became generate slots resolved during one exactly-sized rebuild, rather than a separate borrow and copy each.

Measured as read-pool buffers in use per destination:

| Case | Before | After |
|---|---|---|
| General eBGP rail, dual-AS prepend | 1 | 0 |
| Route-server rail, dual-AS prepend and RS client | 2 | 0 |
| In-flight hold | 1 | 0 |

Full payload copies per destination go from 2 to 1 on the general rail, and from 3 to 1 for a route-server client that needs both transforms.

## Forward-path pooling

| Change | Effect |
|---|---|
| Pooled transcode buffer | A cross-context forward allocated `len(payload) * 2 + 1024` off the heap on every UPDATE. It now takes the buffer from the read pool and adopts it onto the received UPDATE, so it is released at cache eviction rather than by the garbage collector. The buffer is aliased into an asynchronous TCP write, so it cannot be returned on function exit. |
| One attribute-section walk | The RFC 7606 validation walk and the RFC 8669 PrefixSID lookup each walked the attribute section. The validation walk now reports PrefixSID presence, so the second walk is gone. |
| Pooled buffer returned on stop | A forward pool that is stopped returns its pooled buffer instead of leaking it. |
| Bounded pooled writes | Every write into a pooled build buffer on both announce rails is bounded, thirteen in total. An unbounded write resliced into the neighbouring slab slot, which transmitted another session's memory. The build now fails loudly instead, and the refusal is counted on `ze_bgp_announce_dropped_oversize_total`. |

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

The benchmark suite (`./le perf`) tests 8 implementations: Ze, FRR, BIRD, GoBGP, rustbgpd, RustyBGP, FreeRtr, and OpenBGPD.

## See also

- [Testing](testing) for the full test suite overview.
- [Building](building) for the commands that produce the binaries.
