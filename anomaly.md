> **Pre-Alpha.** This page describes behavior that may change.

Ze has a behavioral anomaly detector: a report-only subsystem that builds a per-source behavioral baseline, scores how far each source deviates from its own history and from its peers, and correlates weak signals into a single incident. It is a separate domain from the volumetric DDoS subsystem (which reacts to raw packet and bandwidth rates). Where DDoS asks "is this interface being flooded", anomaly asks "is this source behaving unlike itself and unlike its neighbors".

For the volumetric subsystem, see [DDoS detection and mitigation](ddos).

## Turning it on

The detector reads flow records, and conntrack export is the only source of them in Ze. So enable both. No collector is needed:

```text
flow-export {
    conntrack {
        enabled true;
    }
}
anomaly {
    detect {
        enabled true;
    }
}
```

Without conntrack export the detector runs and reports no incident, and `ze doctor` warns with `doctor-anomaly-detect-no-feature-source`. `traffic usage` does not replace it. Ze has no source of flow records on VPP, which is not supported in the first release. See [Flow Export](flow-export) for the conntrack settings.

## Traffic-feature facts layer

The detector reads from a neutral facts layer. The DDoS detector does not use it: it reads interface rates and flow records. `trafficfeature` is an independent consumer of the observation feed that derives domain-neutral per-source feature signals. These are facts (measurable numbers), never verdicts: the detection plugin applies judgment on top, and this layer never decides "attack".

| Feature | Meaning |
|---------|---------|
| fan-out | Count of distinct destinations a source talked to in the window (scanning / spread signal) |
| out-in-ratio | Out-bytes divided by in-bytes for the source (exfiltration signal); a pure sender with no inbound bytes is surfaced as `inf` |
| port-entropy | Shannon entropy (bits) of the source's destination-port byte distribution; near 0 for a single port, higher for a scan |
| new-peer | The source was first observed within the recent new-peer window (never-seen-before) |
| rare-port | The source's dominant destination port is outside the well-known allowlist |
| beaconing | Interval-regularity score in [0,1] over the source's flow arrival times; higher is more clock-like (C2 beacon signal) |

The service is lazy and consumer-refcounted (it costs nothing until a consumer attaches), aggregates on a 1s tick, and bounds memory with per-source cardinality and idle-eviction caps. Operators can read it directly, whole or for one source:

```text
show traffic feature
show traffic feature | limit name 203.0.113.7
```

The output lists the top source IPs by activity with their feature vector and a `degraded` flag when no data has arrived yet.

## How detection scores a source

Each tick the detector folds one traffic-feature snapshot into per-source, per-feature baselines and scores every source two ways:

- **Self-deviation.** A z-score of the current value above the source's own running mean, in units of standard deviation, from an EWMA baseline. Below-baseline values score zero (only excess is anomalous). Each feature has a standard-deviation floor so a near-constant feature does not produce a divide-by-tiny-variance spike.
- **Cohort rarity.** How far the value sits above the source's cohort (other sources in the same source-prefix bucket), computed leave-one-out so an outlier is never compared against a baseline it dominates. Rarity is only scored once the cohort has at least `min-cohort-size` other members.

A continuous feature fires at the larger of its self-deviation and its cohort rarity when that reaches `deviation-threshold`. The binary features (new-peer, rare-port) each contribute exactly one unit of evidence, enough to satisfy the correlation gate but never enough to dominate a continuous signal.

### Correlation into one incident

A source is anomalous this tick only when at least `min-features-to-correlate` features fire together. The fired z-scores are then fused into one incident score: the strongest at full weight plus a discounted sum of the rest (`corroboration-weight`), capped so a benign multi-feature move cannot saturate into a critical incident. The discount prevents correlated, co-moving features from double-counting. The incident carries a graded severity derived from the score.

### Confirm / clear lifecycle

An incident is confirmed only after `confirm-duration` consecutive anomalous ticks, and cleared only after `clear-consecutive` consecutive normal ticks. This drives an `AnomalyDetected` / `AnomalyOngoing` / `AnomalyCleared` event stream and a bounded recent-incident ring.

### Entity axes: source, destination, port

Every tick, the detector scores three independent entity axes, each with its own baselines and its own cardinality cap: a **source** (a sending address, the axis described above), a **destination** (a receiving address), and a **port** (a destination service port, cohort-free, scored on self-deviation alone). The same address can be an anomalous sender on one axis and an ordinary receiver on the other at once; each axis evicts idle entities independently, so one axis filling up never crowds out another.

The destination and port axes reuse the source axis's features (fan-out, out-in-ratio, port-entropy, beaconing) read in the receiving direction, with one deliberate exclusion: `rare-port` never fires on the destination or the port axis. On those axes the port an entity was addressed on, or the port itself, is a property of its whole life rather than something that changed, so firing it there would hand every ordinary receiver half of the correlation gate for free.

## Two guards against poisoning and false positives

**Freeze-learn.** The per-source baseline is updated with the current tick only when the source is not anomalous this tick (or while it is still warming up). A sustained attack therefore cannot drift the source's own baseline upward until it looks normal again, so an attacker cannot slowly train the baseline to accept the attack.

**No first-sight false positive.** A newly-seen source has no baseline to deviate from. Self-deviation is suppressed until the baseline has accumulated a short warmup of samples: the early values seed the baseline first, so a never-seen source is not flagged against an empty baseline the moment it appears.

## Viewing anomaly incidents

```text
show anomaly detect
```

Reports whether the detector is enabled and lists the recent-incident ring: per incident the entity, its cohort, the fused score and severity, the timestamp, and the fired features with their z-scores. An incident's entity carries a kind: a source or a destination renders as an address, a port entity renders as `<proto>/<port>` and carries no cohort.

## Incident lifecycle store

The `anomaly-observe` plugin keeps the other half of an incident's life: it opens a record when an incident is confirmed and closes it with an end time when the incident clears, so a finished incident has a readable duration.

```text
anomaly {
    observe {
        incident-ring-size 1000;        # incidents retained in memory
        stale-incident-timeout 3600;    # seconds before an open incident is closed anyway
    }
}
```

The store is always on when the plugin is loaded, and an empty `observe {}` block takes both defaults.

- **A finished incident stays visible.** Finalized records remain in the ring with their end time until the ring evicts them, which is what makes a duration readable at all.
- **The ring is bounded.** At most `incident-ring-size` records are held; when full, the oldest finalized record is dropped first, so the incident still in progress is never the one lost.
- **An incident that never clears is still closed.** A source that goes silent is evicted by the detector without a clear event. Any record left open longer than `stale-incident-timeout` is finalized by a periodic sweep, so the active count cannot climb forever.

Read the lifecycle with:

```text
show anomaly observe
```

The output reports whether the plugin is running, how many incidents are still active, and the ring newest-first. Each record carries the entity, cohort, fired features, score, severity, start time, active flag, and, once the incident is over, its end time.

## Shadow-first responder

The `anomaly-shape` responder can act on confirmed incidents, but it is shadow-first: by default it only logs the action it would take and installs nothing. It becomes live only when explicitly set to `armed`.

```text
anomaly {
    shape {
        mode shadow;        # default; armed installs live per-source rules
        action limit;       # rate-limit (default) or drop
        limit-rate 1000;
        limit-unit second;
        auto-revert-ttl 300;
        blast-radius-cap 16;
        allowlist [ 192.0.2.0/24 ];
    }
}
```

The responder acts only on incidents the detector of the same router reports. When it is armed and the detector is off, `ze doctor` warns with `doctor-anomaly-shape-no-detector`.

When armed, `anomaly-shape` installs a surgical per-source firewall rule (a rate-limit by default, or a drop) through the active `firewall backend` (such as `kernel`). If `anomaly shape` is in `armed` mode with no `firewall` block configured, the `anomaly-shape-firewall` doctor check raises warning `doctor-anomaly-shape-armed-no-firewall` with the fix `set firewall backend kernel`. Its safety properties:

- **Per-entity arming.** Each source is armed independently as a whole owner set; re-arming an already-armed source refreshes its timer without reinstalling or double-counting.
- **Timed auto-revert.** Every armed rule carries an `auto-revert-ttl`. The rule is withdrawn when the TTL elapses regardless of any clear event, and an ongoing incident extends the deadline. A cleared incident withdraws the rule early.
- **Blast-radius cap.** At most `blast-radius-cap` sources are armed at once; beyond the cap, arming is refused and logged rather than expanding without bound.
- **Kill switch.** Engaging the kill switch reverts every armed rule and forces the responder back to shadow.
- **Allowlist.** Sources that overlap the allowlist are never armed. It takes prefixes, bare hosts and static [`@address-group`](address-groups) references of both families, or `none` alone. A malformed entry, or a prefix with host bits set, is refused at commit. If a file edited by hand holds a bad list at startup, only the responder stays off (`doctor-service-not-started`), rather than run with a shorter allowlist.

Inspect the responder state:

```text
show anomaly shape
```

It reports the mode, the configured action, whether the kill switch is engaged, the armed count, and the list of armed sources. A source is listed as armed only when the kernel confirmed its rule.

When the firewall refuses a rule, or the kernel does not confirm a change, Ze tries again every 10 seconds, and `show anomaly shape` adds what is pending: `refused`, `unconfirmed` and `withdrawing` list the sources, and `error` says why the last change failed. Nothing limits a refused source in the meantime. `ze show doctor` reports it as `doctor-anomaly-shape-rules-not-applied`.

## Configuration reference

### anomaly detect

| Parameter | Default | Range | Description |
|-----------|---------|-------|-------------|
| `enabled` | `false` | bool | Enable the detector |
| `deviation-threshold` | `3.0` | 1.0-100.0 | Sigma at or above which a feature fires |
| `min-features-to-correlate` | `2` | 1-6 | Features that must fire together to form an incident |
| `min-cohort-size` | `4` | 2-1024 | Minimum other cohort members before rarity is scored |
| `corroboration-weight` | `0.5` | 0.0-1.0 | Discount applied to corroborating features in the fused score |
| `confirm-duration` | `3` | 1-3600 | Consecutive anomalous ticks to confirm an incident |
| `clear-consecutive` | `10` | 1-100 | Consecutive normal ticks to clear an incident |
| `baseline-window` | `300` | 10-86400 | Baseline horizon in ticks (derives the EWMA alpha) |
| `cohort-prefix-len-v4` | `24` | 8-32 | Source-prefix bucket length for v4 cohorts |
| `cohort-prefix-len-v6` | `48` | 16-64 | Source-prefix bucket length for v6 cohorts |

A build that carries neither the `traffic-usage` plugin (build tag `ze_trafficusage`) nor `flow-export` (`ze_flowexport`) refuses `anomaly detect enabled true` at `ze config validate`, at commit, at daemon start and at reload, naming both tags in its fix line. A build with `ze_trafficusage` alone accepts the setting, but the detector then has nothing to read.

### anomaly observe

| Parameter | Default | Range | Description |
|-----------|---------|-------|-------------|
| `incident-ring-size` | `1000` | 1-100000 | Incidents retained in memory; the oldest finalized one is evicted first |
| `stale-incident-timeout` | `3600` | 1-86400 s | An incident open longer than this is finalized without a clear event |

### anomaly shape

| Parameter | Default | Range | Description |
|-----------|---------|-------|-------------|
| `mode` | `shadow` | shadow, armed | `shadow` logs the would-be action; `armed` installs live rules |
| `action` | `limit` | limit, drop | `limit` rate-limits the armed source; `drop` drops it |
| `limit-rate` | `1000` | 1+ | Rate for the limit action |
| `limit-unit` | `second` | second, minute, hour, day | Rate unit |
| `limit-burst` | `0` | uint | Burst allowance |
| `auto-revert-ttl` | `300` | 5-3600 s | Safety ceiling; a rule is reverted this long after the last signal |
| `blast-radius-cap` | `16` | 1-1024 | Maximum concurrently-armed live actions |
| `kill-switch` | `false` | bool | Revert all armed rules and force shadow |
| `allowlist` | (none) | list of prefixes, hosts, static `@group`, or `none` | Protected sources never armed |

## See also

- [DDoS detection and mitigation](ddos) for the volumetric subsystem, which has its own inputs.
- [Flow Export](flow-export) for the conntrack export the detector reads.
- [Firewall](firewall) for the `firewall backend` (such as `kernel`) that the shadow-first responder follows to install rate-limits and drops.
- [Traffic Control](traffic-control) for per-interface queueing and scheduling.

> Adapted from [main/docs/guide/anomaly.md](https://github.com/ze-software/ze/blob/main/docs/guide/anomaly.md).
