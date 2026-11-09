> **Pre-Alpha.** This page describes behavior that may change.

Ze can automatically detect volumetric DDoS attacks on its interfaces, mitigate them on the host or upstream, and report incidents to the Flowtriq cloud. Detection learns a per-interface baseline, characterizes the attack, and routes the response by direction so a surgical rule lands where it can actually help.

This page covers the volumetric (rate and bandwidth) subsystem. For the behavioral, per-source detector that is a separate domain, see [Behavioral anomaly detection](anomaly).

## Components

The subsystem is a set of independent plugins, each enabled separately. You can run any combination: detector alone (monitoring only), detector plus local (on-host protection), detector plus flowspec (upstream), or all of them.

| Plugin | Role |
|--------|------|
| `ddos-detect` | Watches interface rates, learns a baseline, triggers on the dynamic threshold, characterizes the attack |
| `ddos-observe` | Holds the incident ring and serves `show ddos status` / `show ddos incidents` |
| `ddos-local` | Installs an nftables drop rule on the host when an attack is detected |
| `ddos-flowspec` | Announces a surgical FlowSpec (or RTBH) rule upstream over BGP |
| `ddos-flowtriq` | Reports incidents to the Flowtriq cloud API for dashboarding and server-driven mitigation |

## Detection triggers

The detector runs two parallel triggers against a rolling per-interface baseline. Samples collected during an active attack, or above the current threshold, are excluded from the baseline so an attack cannot poison it.

### Packet-rate (PPS) trigger

```
threshold = max(baseline_p99 * threshold-multiplier, absolute-floor)
```

The baseline is a rolling window of the last `baseline-window` non-attack samples. The p99 is recalculated every 10 samples. `absolute-floor` (default 5000 PPS) sets a minimum so a very quiet baseline cannot make the detector fire on trivial spikes.

That exclusion has one damped exception. Without it the detector latches: a permanent rise in offered load (a new customer, a migrated service) would hold the threshold below the new level forever, because every above-threshold sample keeps getting excluded from the baseline. One sample in every 3600 consecutive above-threshold samples enters the window anyway, which is one admission per hour at the default `check-interval`. A 300-sample window then follows a sustained new level after 4 to 13 hours, and any flood shorter than that leaves the threshold where it was.

### Bandwidth (BPS) trigger

Amplification floods (NTP, memcached, CLDAP) are low-packet-rate but very high bandwidth, so a packet-rate threshold alone misses them. A parallel bandwidth baseline (same rolling window and poisoning guard, in bytes per second) fires when observed bandwidth exceeds `max(bps_p99 * bps-threshold-multiplier, bps-floor)`.

The bandwidth trigger is evaluated before `startup-grace` decides whether to discard the tick, so an armed bandwidth trigger escapes the grace period on its own. This matters most right after a restart, where a restored bandwidth baseline can already be warm while the packet-rate baseline is still cold: amplification is low packet-rate and high bandwidth, so a packet-rate-only escape would miss exactly the attack shape the bandwidth trigger exists to catch.

The BPS trigger only engages once its baseline has warmed, and `bps-floor` (default 50 Mbps, expressed in bits per second for convenience) keeps it inert below that bandwidth so legitimate high-throughput bursts are not flagged. Set `bps-trigger-enable false` to disable just the bandwidth path.

### Baseline persistence

The detector saves both baselines to `<config-dir>/state/ddos-detect-baseline.json` on shutdown or reconfigure, and periodically, and restores them on startup. A restart or a config change resumes detection without re-warming over `baseline-window`. A stale, too-few-sample, or corrupt file is rejected and the baseline warms fresh.

After a restore the oldest sample is the next one retired. Earlier builds overwrote an arbitrary mid-age slot for one full window after every restart, so some samples outlived the window.

### Incident confidence

On characterization the detector computes a 0 to 100 confidence from the peak-to-threshold ratio, family specificity, and source spread. It is stored on the incident (shown in `show ddos incidents`), reported to Flowtriq, and can gate the responders with `confidence-min`. Confidence is computed once at attack start, so attack duration is not a factor.

Each signal also carries a graded severity from the peak-to-threshold ratio: `medium` (at least 1x), `high` (at least 2x), `critical` (at least 5x). The FlowSpec responder can use `critical` to engage an immediate blackhole.

## Attack characterization

The fast trigger fires first with a coarse target. A second, finer pass then classifies the attack and narrows the rule in place. Characterization feeds the surgical responders so they install a rule that matches the attack, not the whole victim prefix.

| Family | Signature | Match |
|--------|-----------|-------|
| reflection | UDP with a dominant amplifier source port (DNS 53, NTP 123, SNMP 161, CLDAP 389, SSDP 1900, Memcached 11211) | protocol plus source port |
| syn-flood | TCP dominated by half-open conntrack states | protocol plus SYN flag |
| icmp-flood | ICMP dominant | protocol |
| udp-flood | UDP dominant without a reflector | protocol (and dominant destination port) |
| generic-flood | no clear signature (includes fragment floods) | coarse destination-prefix drop |

### Where the target comes from

The attack-target prefix is pulled from live on-box traffic stats. The detector reads the attacked destination from `traffic usage` (with `track-ip` enabled on the exposed interfaces) for the fast IPv4 target, and from the `flow-export` conntrack recent-flow ring for the classifier (protocol, ports, TCP flags, IPv6, top sources). The recent-flow ring is IPv4 and IPv6 capable, so IPv6 victims (invisible to the IPv4-only traffic-usage map) are resolved from the ring.

Without a reachable flow source the detector still fires but emits a generic signal with no target, and the coarse destination-prefix drop is used. If characterization is enabled with neither source configured, `ze doctor` reports `doctor-ddos-detect-no-flow-source`.

The flow sources are the `traffic-usage` plugin (build tag `ze_trafficusage`) and `flow-export` (`ze_flowexport`). A build that carries neither refuses `ddos detect enabled true` at `ze config validate`, at commit, at daemon start and at reload, naming both tags in its fix line. `ddos flowspec response-level enforce` announces through BGP, so a build without `ze_bgp` refuses it the same way; `response-level alert` announces nothing and is accepted in every build.

### Conntrack dump on attack detect

The recent-flow ring is normally refreshed only at each conntrack dump (every `flow-export` `active-timeout` seconds, default 60s). To avoid classifying against a pre-attack ring, detection forces the refresh: `ddos-detect` emits `AttackDetected`, `flow-export` responds with an immediate out-of-band conntrack dump, and the classifier polls the ring for up to `characterize-timeout` until it reflects the attack. A just-started flood is therefore characterized promptly regardless of `active-timeout`.

### Appliance conntrack init

On the gokrazy appliance nothing but `ze` runs, so nothing else loads `nf_conntrack`, registers a tracking hook, or enables accounting. Without those the ctnetlink dump reads an empty table and characterization has no data. On the appliance build `flow-export` performs a one-time `nf_conntrack` init: it best-effort loads the conntrack modules, enables `nf_conntrack_acct`, and installs a minimal `ct state` nftables rule whose presence registers the conntrack tracking hooks for the netns. It is best-effort throughout and degrades to the empty-ring behavior on failure rather than blocking startup.

## Direction-aware mitigation

The detector classifies each attack victim as **local** (an address the box terminates, for example control-plane traffic, on the netfilter INPUT hook) or **remote** (a downstream host it forwards, on the FORWARD hook). The class is shown in `show ddos incidents` as `direction`, and mitigation is routed by it:

- Local victim: `ddos-local` installs an INPUT-hook drop.
- Remote victim: `ddos-flowspec` announces upstream. `ddos-local` additionally installs a FORWARD-hook drop only when `ddos local forward-mitigation` is enabled.
- Unresolved victim: treated as remote, since a local INPUT drop cannot protect an address the box does not own. No drop rule is installed for it.

That last case fails closed by refusing to act. An unresolved victim carries an invalid destination prefix, and building a drop term from it produced a rule with *no match criteria at all* on the FORWARD hook: an unconditional blackhole of every forwarded packet, logged as `drop rule installed`. The responder now refuses the install and logs at ERROR when the destination prefix is invalid, leaving any narrower rule already in place untouched.

The victim was also unresolvable more often than it should have been on a forwarding topology, and the lookup now widens instead. The detector attributes an attack to the interface with the highest *received* traffic, but `traffic usage` records destination addresses for packets *leaving* an interface. On a transit path where the attack arrives on A and is forwarded out B, the victim is a destination that A never egresses, so it is B's data that holds it. When the attacked interface reports no destination, the victim pick is re-run across every monitored interface. This is strictly additive: a topology whose attacked interface does report a destination never reaches the wider pass, so its result is unchanged.

## Traffic policy

Detection carries a single allow/deny policy, indexed by prefix, that governs how detected attacks are handled. It replaces the old per-responder `allowlist` leaves (a config still using them fails validation). The detector is the single enforcement point and encodes the decision on the emitted event, so every responder honors one policy without duplicating it.

Each `rule` is keyed by a prefix and carries:

| Leaf | Values | Meaning |
|------|--------|---------|
| `action` | `allow`, `deny` | `allow` exempts matching traffic; `deny` subjects it to DDoS handling |
| `match` | `source`, `destination`, `any` (default) | Match the prefix against the attack source, the victim, or either |
| `scope` | `detection`, `mitigation` (default) | For `allow`: `detection` suppresses the incident entirely; `mitigation` still records it but never blocks |

`default-action` (default `deny`) applies when no rule matches. Rules are evaluated longest-prefix-match: the most specific rule wins, so a `/24 deny` inside a `/16 allow` is decided by the `/24` with no ordering needed. Ties resolve to `deny`. Configure `allow` rules at minimum for management and SSH prefixes, DNS servers, and BGP session endpoints.

```text
ddos {
    detect {
        enabled true;
        policy {
            default-action deny;
            rule 198.51.100.0/24 { action allow; match destination; scope mitigation; }
            rule 203.0.113.7/32   { action allow; match source;      scope detection;  }
        }
    }
}
```

## Local mitigation

`ddos-local` in `enforce` mode installs an nftables drop for the characterized target and narrows it in place as characterization refines the vector. The rule is removed automatically when the attack stops: nftables drops occur after the kernel NIC RX counter increments, so the detector still sees the arriving flood and clears only when RxPps genuinely falls below threshold.

```text
ddos {
    detect { enabled true; policy { default-action deny; rule 10.0.0.0/8 { action allow; match destination; } } }
    local  { response-level enforce; }
}
traffic {
    usage {
        enabled true;
        track-ip true;
        interfaces { interface eth0 { enabled true; } }
    }
}
```

Start `ddos-local` in `alert` mode (log only, no rules installed) until you trust detection accuracy, then switch to `enforce`.

### How long a drop rule lives

A local drop rule is bounded even when the attack's clear never arrives:

| Event | What happens to the drop rule |
|---|---|
| The attack clears | Removed |
| The rule reaches `max-mitigation-duration` (default 3600 s, checked once a second) | Removed. `0` means no cap, and the rule then stays until the attack clears |
| A config apply that keeps `ddos local` | The live rule is kept and stays bounded by the cap and the clear |
| The `ddos local` block is deleted | Removed with it |
| The daemon starts | A drop rule left by a previous process is swept before the plugin is configured |

Earlier builds parsed `max-mitigation-duration` and enforced nothing, so an attack whose clear never came blackholed the victim prefix for the life of the daemon. Ze makes no claim at shutdown: the rule is not saved, and after a restart protection comes from detection running again, inside the `startup-grace` rules above.

## Upstream FlowSpec mitigation

Once the attack is characterized, `ddos-flowspec` announces a surgical BGP FlowSpec rule to the configured upstream, matching the attack protocol, ports, and flags. Once a `flowspec` block is present, its `action` is mandatory (no default, because neither choice is universally safe; a `ddos` block without `flowspec` needs none): `rate-limit` announces an RFC 8955 traffic-rate of `rate-limit-bytes` bytes per second, while `discard` drops the whole characterized flow. A `rate-limit-bytes` of `0` is valid and equals `discard`.

```text
ddos {
    flowspec {
        response-level enforce;
        action rate-limit;
        rate-limit-bytes 1000000;
        hold-down 300;
        probe-interval 60;
    }
}
```

**Blackhole fallback.** With `blackhole-fallback true`, a `critical` attack (peak at least 5x threshold) engages an immediate upstream `discard` on the fast signal without waiting for characterization. This fast path is never gated by `confidence-min`.

**Leak-probe.** Once the upstream drops the attack, Ze's local sensors go blind (the traffic never arrives), so the detector's clear signal is not trustworthy. The responder ignores it and runs its own leak-probe cycle: after `hold-down` it periodically narrows the rule to a small non-zero rate (`probe-rate`, default 1 Mbps) and observes whether the leaked traffic saturates it. If it does, the flood is still arriving and the rule is re-tightened with exponential backoff. If not, the rule is withdrawn.

The probe reads the detector's attack-ongoing events, which carry the bandwidth measured behind the filter, so it compares a real observation against `probe-rate` rather than a synthetic tick.

**Withdraw paths.** An announce is withdrawn when any of these happens:

| Trigger | What it means |
|---|---|
| The leak-probe sees no leak at `probe-rate` | The flood has stopped |
| `max-mitigation-duration` expires | The wall-clock cap fires even when the attack goes quiet and the ongoing events stop arriving. Checked once a second; `0` means no cap |
| Characterization carries the exemption decision | The traffic policy exempts this attack from the mitigation action, so a blackhole fallback installed on the fast signal is taken back |
| Characterization reclassifies the victim as local | The box is mitigating it on-host, so the upstream rule must not stand for it |

The last two follow the detector's contract: the characterized event is authoritative, so a responder withdraws whatever the fast detect path installed. The reclassification case is real rather than theoretical, because characterization re-derives direction from the narrowed victim: a /24 that looked remote can narrow to a box-owned /32 after the blackhole fallback is already announced.

## Receiving a FlowSpec route from a peer

`flowspec-firewall` is the receiving direction of FlowSpec: a peer announces a route, and the plugin installs a local nftables drop or rate-limit for it, the shape an upstream mitigation controller uses to push a rule onto this router. See [Firewall: FlowSpec-to-firewall bridge](firewall#flowspec-to-firewall-bridge) for its config. (`ddos-flowspec`, described above, is the opposite direction: it announces upstream.)

The bridge parsed the daemon's own event envelope incorrectly and dropped every announced route in silence, with no error, log, or counter: it had never enforced a route end to end. It now shares the same parser the rest of the daemon uses for its BGP event stream.

A route is enforced exactly as announced, or refused; it is never widened. A component listing several values (several protocols, an ICMP-type list) used to enforce only the first and silently drop the constraint on the rest, and a destination port of `0` lost its match entirely, both turning a narrow rule into a drop of everything on that protocol. Each listed value now becomes its own term, and a rule the bridge cannot translate is refused rather than installed loosely: the refusal is counted by reason and logged with the peer and the route, so a route enforcing nothing is visible rather than invisible.

### FlowSpec origination

FlowSpec rules are originated onto the wire through the BGP reactor. `ddos-flowspec` renders an `update text` command carrying the RFC 8955 traffic-rate extended community and the FlowSpec NLRI. The same origination is available manually through the `announce flowspec` CLI verb:

```text
announce flowspec destination 203.0.113.42/32 protocol udp source-port 53 rate-limit 1000000
announce flowspec destination 203.0.113.42/32 protocol udp discard
```

The match components are encoded into a FlowSpec NLRI through the family registration seam (the same encoder the `update text` path uses). An action is mandatory: `rate-limit <bytes-per-sec>` maps to a traffic-rate function, and `discard` to a traffic-rate of 0. Announcements can be tracked and auto-expired with trailing `tag <k> <v>` and `for <duration>` options, and withdrawn with `withdraw`.

## Flowtriq cloud reporting

`ddos-flowtriq` reports incidents to the Flowtriq cloud API in real time: it opens an incident on detection, updates it every few seconds with current rates, and resolves it when the attack ends. The dashboard provides historical analysis, alerting, and optional server-driven mitigation commands.

```text
ddos {
    flowtriq {
        enabled true;
        api-key YOUR_API_KEY;
        node-uuid YOUR_NODE_UUID;
    }
}
```

The reporter authenticates with a bearer `api-key` and an `X-Node-UUID` header, against `api-base` (default `https://flowtriq.com/api/v1`). Incidents flow through open (`POST /agent/incidents`), update (`POST /agent/incidents/{uuid}`), and resolve (`POST /agent/incidents/{uuid}/resolve`) endpoints, carrying peak PPS and BPS, attack family, top source IPs, and top destination ports. See [Flowtriq API reference](https://github.com/ze-software/ze/blob/main/docs/integrations/flowtriq-api.md) for the full field list.

## Control-plane protection

Detection and mitigation defend forwarded and box-local traffic. Three lower-level features keep the BGP control plane itself alive under load.

### GTSM / TTL-security (RFC 5082)

Per-peer TTL settings implement the Generalized TTL Security Mechanism. `ttl-security` sets the minimum accepted TTL (or hop limit) for inbound packets, so a spoofed packet from more than the expected number of hops away is dropped by the kernel (`IP_MINTTL` / `IPV6_MINHOPCOUNT`). `outgoing-ttl` pins the TTL Ze sets on its own outbound packets. Both are configured on the peer:

```text
bgp {
    peer upstream {
        session {
            ttl-security 254;   // accept only packets arriving with TTL >= 254 (one hop)
            outgoing-ttl 255;
        }
    }
}
```

The TTL rule also covers ICMP errors about a GTSM session (RFC 5082 Sections 3 and 6.1). An ICMP error about the session is accepted only when its own TTL meets the session's `ttl-security` minimum: on IPv6 the kernel's minimum hop count already checks the error's own hop limit, and on IPv4 a `ze_gtsm` nftables table drops an error that fails it, because the kernel compares only the quoted header, which the sender chooses. A spoofed error from off the link therefore cannot reach the session. Ze's own ICMP errors to a GTSM peer leave with TTL 255 rather than 64, through a host route carrying hop limit 255. A host route the kernel refused is retried on the next reconcile, and `ze doctor` reports a GTSM peer whose kernel state did not install.

### CoPP policing on TCP/179

The `copp` plugin rate-limits new TCP connections to the BGP listen port so a connection-flood cannot exhaust the control plane, while exempting established sessions and trusted sources. It lowers to an nftables input chain: an accept for established/related, an accept per trusted source, and a rate-limit term for new connections to the protected ports.

```text
control-plane-protection {
    bgp {
        rate 100/second;
        burst 20;
        trusted-source 192.0.2.1/32;
        trusted-source 198.51.100.0/24;
        over-limit-policy accept;   // safe default; drop to police hard
    }
}
```

`protected-port` defaults to 179 and is only needed when the BGP listener uses an alternate port. `over-limit-policy` defaults to `accept` to avoid a lock-out risk.

### Egress CS6 scheduling

Ze marks its own BGP TCP traffic with DSCP CS6 (Internet Control, `IP_TOS` / `IPV6_TCLASS` = `0xC0`) on every session socket, as RFC 4271 recommends. Network devices with QoS policies prioritize CS6 over ordinary data, which reduces the risk of a hold-timer expiry when the link is congested by an attack.

## Viewing DDoS state

`show ddos` is a namespace whose subcommands are owned by the plugin holding the data, so a subcommand appears only while its plugin is loaded.

| Command | Owner | Shows |
|---------|-------|-------|
| `show ddos status` | `ddos-observe` | Whether observation is running, active attack count, incidents held in the ring |
| `show ddos incidents` | `ddos-observe` | The incident ring (newest first): target vector, family, top sources, peak pps/bps, confidence, direction, start/end |
| `show ddos local` | `ddos-local` | Whether an on-host nft drop is installed and the vector it covers |
| `show ddos flowspec` | `ddos-flowspec` | Whether an upstream FlowSpec rule is announced, its vector, and whether the leak-probe is running |

`show ddos local` and `show ddos flowspec` read an immutable snapshot that the writer publishes under its own lock, so neither command waits on a netlink reconcile or on an RPC round trip to the BGP engine. A status command answers while mitigation is being applied.

Inspect the flow ring directly with `show flow recent` and `show flow recent dst <prefix>`.

## Configuration reference

### ddos detect

| Parameter | Default | Range | Description |
|-----------|---------|-------|-------------|
| `enabled` | `false` | bool | Enable the detector |
| `check-interval` | `1` | 1-3600 s | Seconds between detection evaluations. The detector folds this many one-second samples and evaluates their peak, so a flood shorter than the interval still reaches the threshold. Every tick-counting leaf counts evaluations, so its wall-clock meaning is multiplied by this value |
| `confirm-duration` | `3` | 0-3600 | Consecutive ticks above threshold before triggering (0 = immediate) |
| `clear-consecutive-checks` | `10` | 1-100 | Consecutive ticks below threshold before clearing |
| `baseline-window` | `300` | 10-86400 | Rolling baseline window in samples |
| `threshold-multiplier` | `3.00` | 1.00-100.00 | Baseline p99 multiplier for the PPS threshold |
| `absolute-floor` | `5000` | 1+ PPS | Minimum PPS threshold regardless of baseline |
| `startup-grace` | `90` | 0-3600 s | Seconds after startup where only extreme spikes trigger |
| `bps-trigger-enable` | `true` | bool | Enable the bandwidth trigger alongside the PPS threshold |
| `bps-threshold-multiplier` | `3.00` | 1.00-100.00 | Baseline p99 multiplier for the bandwidth trigger |
| `bps-floor` | `50000000` | 1+ bits/s | Bandwidth below which the BPS trigger is inert (default 50 Mbps) |
| `characterize-enable` | `true` | bool | Run Stage-2 flow characterization |
| `characterize-timeout` | `2000` | 50-5000 ms | Budget for the on-trigger flow queries |
| `policy` | default-action `deny` | container | Allow/deny traffic policy (see [Traffic policy](#traffic-policy)) |

### ddos local

| Parameter | Default | Range | Description |
|-----------|---------|-------|-------------|
| `response-level` | `alert` | alert, enforce | `alert` logs only; `enforce` installs nft drop rules |
| `max-mitigation-duration` | `3600` | 0-86400 s | A drop rule that reaches this age is removed. Checked once a second; `0` means no cap |
| `confidence-min` | `0` | 0-100 | Minimum incident confidence to mitigate a characterized attack (0 = no gate) |
| `forward-mitigation` | `false` | bool | Also drop a remote victim's traffic on the FORWARD hook |

### ddos flowspec

| Parameter | Default | Range | Description |
|-----------|---------|-------|-------------|
| `response-level` | `alert` | alert, enforce | `alert` logs only; `enforce` announces FlowSpec |
| `action` | (required) | rate-limit, discard | Mandatory traffic-action. `rate-limit` needs `rate-limit-bytes`; `discard` drops the flow |
| `rate-limit-bytes` | (none) | 0..max bytes/s | Required for `rate-limit`; `0` equals `discard` |
| `hold-down` | `300` | 1-86400 s | Minimum seconds before the first leak-probe |
| `probe-interval` | `60` | 1-3600 s | Seconds between leak-probe attempts |
| `probe-rate` | `1000000` | 1+ bps | Bits per second allowed during a leak-probe |
| `max-mitigation-duration` | `3600` | 0-604800 s | Force-withdraw the announce after this many seconds. Checked once a second; `0` means no cap |
| `announce-rate-limit` | `10` | 1-600 | The most FlowSpec announcements Ze sends in any 60-second window |
| `blackhole-fallback` | `false` | bool | Immediate upstream `discard` on a `critical` fast signal |
| `confidence-min` | `0` | 0-100 | Minimum confidence to announce a characterized rule (fast path never gated) |

### ddos flowtriq

| Parameter | Default | Range | Description |
|-----------|---------|-------|-------------|
| `enabled` | `false` | bool | Enable Flowtriq reporting |
| `api-key` | (required) | 1-512 chars | Flowtriq API bearer token |
| `node-uuid` | (required) | 1-128 chars | Node UUID from Flowtriq setup |
| `api-base` | `https://flowtriq.com/api/v1` | URL | API base URL |

## See also

- [Behavioral anomaly detection](anomaly) for the report-only per-source detector, a separate domain from volumetric DDoS.
- [FlowSpec injection](flowspec-injection) for hand-constructing and injecting FlowSpec rules.
- [Firewall](firewall) for the nftables backend that local drops and CoPP lower onto.
- [Traffic Control](traffic-control) for per-interface queueing and scheduling.

*Adapted from docs/guide/ddos-mitigation.md* .
