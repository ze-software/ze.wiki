> **Pre-Alpha.** This page describes behavior that may change.

Ze can automatically detect volumetric DDoS attacks on its interfaces, mitigate them on the host or upstream, and report incidents to the Flowtriq cloud. Detection learns a per-interface baseline, characterizes the attack, and routes the response by direction so a surgical rule lands where it can actually help.

This page covers the volumetric (rate and bandwidth) subsystem. For the behavioral, per-source detector that is a separate domain, see [Behavioral anomaly detection](anomaly).

## Components

The subsystem is a set of independent plugins, each enabled separately. You can run any combination: detector alone (monitoring only), detector plus local (on-host protection), detector plus flowspec (upstream), or all of them.

| Plugin | Role |
|--------|------|
| `ddos-detect` | Watches interface rates, learns a baseline, triggers on the dynamic threshold, characterizes the attack |
| `ddos-observe` | Holds the incident ring and serves `show ddos \| status` / `show ddos \| incidents` |
| `ddos-local` | Installs an nftables drop rule on the host when an attack is detected |
| `ddos-flowspec` | Announces a surgical FlowSpec (or RTBH) rule upstream over BGP |
| `ddos-flowtriq` | Reports incidents to the Flowtriq cloud API for dashboarding. It only reports: nothing the service answers starts a mitigation |

A responder acts only on what the detector reports. `ze doctor` warns when `ddos local` or `ddos flowspec` is set to `enforce` without `ddos detect enabled true` (`doctor-ddos-local-no-detector`, `doctor-ddos-flowspec-no-detector`).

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

The detector saves both baselines in the shared ZeFS state store on shutdown, on reconfigure, and periodically, and restores them on startup. A full restored bandwidth window arms the BPS trigger on the first evaluation. A valid partial snapshot can restore with at least 50 samples (or `baseline-window` when smaller), leaving the BPS trigger unarmed until the remaining samples fill the window. A missing, corrupt, or incompatible state starts cold: at default settings (`startup-grace` 90 s and `baseline-window` 300 samples), cold BPS warm-up takes about 391 seconds before the first armed evaluation plus `confirm-duration` evaluations, while PPS always enforces `absolute-floor`.

After a restore the oldest sample is the next one retired. Earlier builds overwrote an arbitrary mid-age slot for one full window after every restart, so some samples outlived the window.

### Incident confidence

On characterization the detector computes a 0 to 100 confidence from the peak-to-threshold ratio, family specificity, and source spread. It is stored on the incident (shown in `show ddos | incidents`), reported to Flowtriq, and can gate the responders with `confidence-min`. Confidence is computed once at attack start, so attack duration is not a factor.

Each signal also carries a graded severity from the peak-to-threshold ratio: `medium` (at least 1x), `high` (at least 2x), `critical` (at least 5x). The FlowSpec responder can use `critical` to engage an immediate blackhole.

The severity is graded once, when the detector triggers, from the highest rate seen above the threshold up to that moment. It is not revised while the attack continues: the `AttackOngoing` events that follow carry the current rates and no severity.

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

The detector sees that an interface receives too much traffic. It reads the attacked address, the victim, from one of two flow sources. Both cover IPv4 and IPv6.

**`flow-export conntrack` is the one to use.** It records the destination of each flow, so it can name an address of the router and a host behind it, and it feeds the classifier (protocol, ports, TCP flags, top sources). No collector is needed. The kernel must track connections and count their packets: load `nf_conntrack`, have a firewall rule that reads the connection state, and set the sysctl `net.netfilter.nf_conntrack_acct` to 1. The Ze appliance does this itself.

**`traffic usage` with `track-ip` can name the wrong victim.** It counts the destination of the packets that *leave* an interface. An attack on the router itself leaves by no interface, so the detector finds no victim, or takes the destination of other traffic. It also ranks bytes counted since the counters were attached, so an address that was busy for days can win over one attacked for seconds. In `enforce`, a wrong victim means that the attack continues, or, with `forward-mitigation` or `ddos flowspec`, that traffic to an innocent address is dropped. Conntrack does not correct it: when `traffic usage` names an address, the detector reads only the flows to that address.

So enable `flow-export conntrack` and leave `track-ip` off. If you do use `track-ip`, list every interface of the router under `traffic usage interfaces`, both the ones an attack arrives on and the ones traffic leaves by. In all cases, protect the addresses that must never be blocked with `allow` rules in the [traffic policy](#traffic-policy).

With conntrack alone there is no coarse first drop: the drop goes in when characterization names the victim. **Without any flow source, the attack is reported with no victim, so `ddos local` installs no drop and `ddos flowspec` announces no rule.**

| `ze doctor` code | Meaning |
|---|---|
| `doctor-ddos-detect-no-flow-source` | Characterization is enabled and neither source is |
| `doctor-ddos-flowspec-no-flow-data` | `ddos flowspec` is configured without conntrack export or without characterization |
| `doctor-ddos-flowspec-fallback-no-victim` | `blackhole-fallback` is on and no `traffic usage` interface can name a victim that early, so the fallback rule is never announced |

On VPP the detector works and reports attacks, but Ze has no flow source there, so an attack has no victim and no responder acts. VPP is not supported in the first release.

### When the detector is blind

Detection itself does not read the flow sources. Its only input is the per-interface receive rate from the trafficstat rate feed (the older interface counter-poll feed is gone). A feed that delivers nothing, or reports zero traffic, fills the baseline with zeros: the baseline reads as ready, the threshold sits at `absolute-floor`, and the detector cannot tell an attack from no traffic. When this lasts one baseline window (`baseline-window` times `check-interval` seconds, 300 s by default), `ze doctor` reports `doctor-ddos-detect-blind` as a warning, and the log carries one WARN line at the onset and one INFO line when traffic returns.

| Case | What to check |
|------|---------------|
| ddos-detect runs as an external endpoint | Remove the `bus { endpoint ddos-detect { external { ... } } }` block. The feed is a same-process subscription, so the plugin works only inside the daemon: an external one exits 1, and a commit refuses `process separate;` for it |
| No sample from the feed for a whole window | `ze show interface rate` |
| The feed reports no interface | `ze show interface` |
| Zero received packets and bytes on every interface | `ze show interface rate`. An idle lab or standby router shows this legitimately |

The warning clears on the first sample with traffic. `ddos detect enabled false` silences it.

The flow sources are the `traffic-usage` plugin (build tag `ze_trafficusage`) and `flow-export` (`ze_flowexport`). A build that carries neither refuses `ddos detect enabled true` at `ze config validate`, at commit, at daemon start and at reload, naming both tags in its fix line. `ddos flowspec response-level enforce` announces through BGP, so a build without `ze_bgp` refuses it the same way; `response-level alert` announces nothing and is accepted in every build.

### Conntrack dump on attack detect

The recent-flow ring is normally refreshed only at each conntrack dump (every `flow-export` `active-timeout` seconds, default 60s). To avoid classifying against a pre-attack ring, detection forces the refresh: `ddos-detect` emits `AttackDetected`, `flow-export` responds with an immediate out-of-band conntrack dump, and the classifier polls the ring for up to `characterize-timeout` until it reflects the attack. A just-started flood is therefore characterized promptly regardless of `active-timeout`.

### Appliance conntrack init

On the gokrazy appliance nothing but `ze` runs, so nothing else loads `nf_conntrack`, registers a tracking hook, or enables accounting. Without those the ctnetlink dump reads an empty table and characterization has no data. On the appliance build `flow-export` performs a one-time `nf_conntrack` init: it best-effort loads the conntrack modules, enables `nf_conntrack_acct`, and installs a minimal `ct state` nftables rule whose presence registers the conntrack tracking hooks for the netns. It is best-effort throughout and degrades to the empty-ring behavior on failure rather than blocking startup.

## Direction-aware mitigation

The detector classifies each attack victim as **local** (an address the box terminates, for example control-plane traffic, on the netfilter INPUT hook) or **remote** (a downstream host it forwards, on the FORWARD hook). The class is shown in `show ddos | incidents` as `direction`, and mitigation is routed by it:

- Local victim: `ddos-local` installs an INPUT-hook drop.
- Remote victim: `ddos-flowspec` announces upstream. `ddos-local` additionally installs a FORWARD-hook drop only when `ddos local forward-mitigation` is enabled.
- Unresolved victim: treated as remote, since a local INPUT drop cannot protect an address the box does not own. No drop rule is installed for it.

That last case fails closed by refusing to act. An unresolved victim carries an invalid destination prefix, and building a drop term from it produced a rule with *no match criteria at all* on the FORWARD hook: an unconditional blackhole of every forwarded packet, logged as `drop rule installed`. The responder now refuses the install and logs at ERROR when the destination prefix is invalid, leaving any narrower rule already in place untouched.

The victim was also unresolvable more often than it should have been on a forwarding topology, and the lookup now widens instead. The detector attributes an attack to the interface with the highest *received* traffic, but `traffic usage` records destination addresses for packets *leaving* an interface. On a transit path where the attack arrives on A and is forwarded out B, the victim is a destination that A never egresses, so it is B's data that holds it. When the attacked interface reports no destination, the victim pick is re-run across every monitored interface. This is strictly additive: a topology whose attacked interface does report a destination never reaches the wider pass, so its result is unchanged.

## Traffic policy

Detection carries a single allow/deny policy, indexed by prefix, that governs how detected attacks are handled. It replaces the old per-responder `allowlist` leaves (a config still using them fails validation). The detector is the single enforcement point and encodes the decision on the emitted event, so every responder honors one policy without duplicating it.

Each `rule` is keyed by a prefix, a bare host, or a static [`@address-group`](address-groups), which stands for one rule per member. Two rules that give the same prefix different settings are refused. A rule carries:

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
flow-export {
    conntrack { enabled true; }
}
firewall {
    backend kernel;
}
```

Start `ddos-local` in `alert` mode (log only, no rules installed) until you trust detection accuracy, then switch to `enforce`.

When the kernel does not confirm that a rule was installed or removed, Ze tries again every 10 seconds. `show ddos local` answers `active true` only for a drop the kernel confirmed. Until then `waiting` and `waiting-target` name the change being tried, `error` says why the last try failed, and `show doctor` reports `doctor-ddos-local-drop-not-applied`. The cause can be a table of another feature, because the firewall applies all tables together.

### How long a drop rule lives

A local drop rule is bounded even when the attack's clear never arrives:

| Event | What happens to the drop rule |
|---|---|
| The attack clears | Removed |
| The rule reaches `max-mitigation-duration` (default 3600 s, checked once a second) | Removed. `0` means no cap, and the rule then stays until the attack clears |
| A config apply that keeps `ddos local` in `enforce` | The live rule is kept and stays bounded by the cap (including a shortened `max-mitigation-duration`) and the clear |
| A commit setting `response-level alert` | Removed at once. Returning to `enforce` later does not re-install a drop for an attack that is already running |
| A commit setting `forward-mitigation false` | A live FORWARD-hook drop (remote victim) is removed at once. A live INPUT-hook drop (local victim) is kept |
| The `ddos local` block, or its parent `ddos` block, is deleted | Removed at once |
| The daemon starts | A drop rule left by a previous process is swept on the `kernel` firewall backend before the plugin subscribes to events |

Earlier builds parsed `max-mitigation-duration` and enforced nothing, so an attack whose clear never came blackholed the victim prefix for the life of the daemon. Ze makes no claim at shutdown: the rule is not saved, and after a restart protection comes from detection running again, inside the `startup-grace` rules above.

## Upstream FlowSpec mitigation

Once the attack is characterized, `ddos-flowspec` announces a surgical BGP FlowSpec rule to the configured upstream, matching the attack protocol, ports, and flags. Once a `flowspec` block is present, its `action` is mandatory (no default, because neither choice is universally safe; a `ddos` block without `flowspec` needs none): `rate-limit` announces an RFC 8955 traffic-rate of `rate-limit-bytes` bytes per second, while `discard` drops the whole characterized flow. A `rate-limit-bytes` of `0` is valid and equals `discard`.

```text
flow-export {
    conntrack { enabled true; }
}
ddos {
    detect { enabled true; }
    flowspec {
        response-level enforce;
        action rate-limit;
        rate-limit-bytes 1000000;
        hold-down 300;
        probe-interval 60;
    }
}
```

**Blackhole fallback.** With `blackhole-fallback true`, a `critical` attack (peak at least 5x threshold) engages an immediate upstream `discard` on the fast signal without waiting for characterization. This fast path is never gated by `confidence-min`. Because the grade is fixed when the detector triggers, an attack that triggers below five times the threshold and then grows is not treated as `critical`, and blackhole-fallback does not fire for it.

**When characterization does not happen.** ddos-flowspec announces on the fast signal only when `blackhole-fallback` is `true` and the attack is `critical`. Every other detection waits for the characterized event. With `characterize-enable false`, or when characterization finds no classifiable flows within `characterize-timeout`, no characterized event comes, so a `medium` or `high` attack is never announced upstream. The only trace is the INFO line `ddos-flowspec: awaiting characterization before announcing`; a run with no flows also counts in `ze_ddos_detect_characterize_fallback_total`. If you rely on FlowSpec below `critical`, keep `characterize-enable true` with a flow source configured. ddos local does not wait: it installs its coarse drop on the fast signal, when `traffic usage` names a victim it covers.

**A detection while the plugin starts.** ddos-flowspec acts on detections only after its start has withdrawn any rule a previous run left recorded (see below). A detection that fires before that, during the startup handshake, is not seen; that attack is announced only if its characterized event arrives later, or once it clears and triggers again.

**Leak-probe.** Once the upstream drops the attack, Ze's local sensors go blind (the traffic never arrives), so the detector's clear signal is not trustworthy. The responder ignores it and runs its own leak-probe cycle: after `hold-down` it periodically narrows the rule to a small non-zero rate (`probe-rate`, default 1 Mbps) and observes whether the leaked traffic saturates it. If it does, the flood is still arriving and the rule is re-tightened with exponential backoff. If not, the rule is withdrawn.

The probe reads the detector's attack-ongoing events, which carry the bandwidth measured behind the filter, so it compares a real observation against `probe-rate` rather than a synthetic tick.

**Withdraw paths.** An announce is withdrawn when any of these happens:

| Trigger | What it means |
|---|---|
| The leak-probe sees no leak at `probe-rate` | The flood has stopped |
| `max-mitigation-duration` expires | The wall-clock cap fires even when the attack goes quiet and the ongoing events stop arriving. Checked once a second; `0` means no cap |
| Characterization carries the exemption decision | The traffic policy exempts this attack from the mitigation action, so a blackhole fallback installed on the fast signal is taken back |
| Characterization reclassifies the victim as local | The box is mitigating it on-host, so the upstream rule must not stand for it |

Committing `response-level alert`, or deleting the `ddos flowspec` block or its parent `ddos` block, withdraws the live announcement at once.

The last two table rows follow the detector's contract: the characterized event is authoritative, so a responder withdraws whatever the fast detect path installed. The reclassification case is real rather than theoretical, because characterization re-derives direction from the narrowed victim: a /24 that looked remote can narrow to a box-owned /32 after the blackhole fallback is already announced.

### The live-announcement record and the plugin's exit

`ddos-flowspec` works the same inside the daemon and as `internal ddos-flowspec; process separate;`: the daemon delivers the detector's events to the separate process. A foreign program named `ddos-flowspec` receives no grant to read the compiled plugin's record.

Each announcement is recorded in the runtime state key `meta/ddos-flowspec/announcement` before the plugin goes on, and every withdrawal the BGP engine accepts removes the record. A withdrawal the engine refuses (for example, no peer gives the plugin permission to send) leaves the record. One record holds one rule: a new announcement first withdraws a rule still recorded, and if that fails, nothing new is announced and the plugin logs `not announcing, because an earlier FlowSpec rule is still recorded` at WARN.

When the plugin starts and finds a record, it withdraws that rule, logs `a previous run left a FlowSpec rule announced, withdrawing it` at WARN with the victim, and removes the record. It adopts nothing: protection after a restart comes from fresh detection. If that withdrawal fails, the rule stays recorded and the WARN line carries the plugin restart as its fix.

| How the plugin ends | The live announcement |
|---------------------|-----------------------|
| Removed while the daemon runs (the engine's `bye`) | Withdrawn before the plugin answers the `bye` (400 ms budget inside the engine's 500 ms wait). A withdrawal that fails leaves the record, and the plugin logs one WARN line with code `doctor-ddos-flowspec-orphan-announcement` and the exact withdrawal to send by hand under `fix` |
| A daemon stop | Not withdrawn: the daemon refuses the plugin's calls before its run ends. The record stays, the next start withdraws the rule, and the plugin logs one INFO line saying the rule stays recorded. The BGP sessions end with the daemon, so a peer drops the rule with the session, or keeps it stale under graceful restart until its timer runs out |
| The plugin stops on its own (a panic, a failed run) | Not withdrawn. The plugin logs a WARN line with `doctor-ddos-flowspec-orphan-announcement`. It declares no failure policy, so the daemon does not start it again: `ze show doctor` reports it under `doctor-plugin-stopped` and the recorded rule under `doctor-ddos-flowspec-orphan-announcement`, both fixed by `ze request plugin restart ddos-flowspec` |
| The plugin is killed | Not withdrawn. The rule stays recorded, and the next start withdraws it |

When the record cannot be written, the announcement still goes out (refusing to mitigate would be worse), and the WARN line carries the withdrawal to send by hand. If the plugin then ends without withdrawing the rule, its exit line says it could not confirm a record of it.

#### The orphan record report

`ze doctor` reports a recorded rule that no running responder holds under `doctor-ddos-flowspec-orphan-announcement`, naming the victim and why the rule may still be at the peers. A record beside a running plugin's live announcement is the normal state of a mitigation and is not reported. Doctor decides "configured" from the saved configuration it reads, never the one the daemon runs.

| `ddos flowspec` | Fix |
|-----------------|-----|
| Configured, the plugin runs and its withdrawal failed | `ze request plugin restart ddos-flowspec`. If the cause is still there, the restart fails the same way and the report stays |
| Configured, the plugin is not running | `ze request plugin restart ddos-flowspec`; its start withdraws the recorded rule. While a stopped process has not finished its cleanup, ze refuses the restart and the report says so |
| Configured, the daemon has not started its plugins yet | `ze show doctor` again once they have |
| Configured, `ze doctor` runs without a daemon | No check judges the record; the `doctor-runtime-not-checked` row says why (see [Health Checks](health-checks)) |
| Not configured in the saved configuration | The exact withdrawal, `ze cli -c "send bgp * update text mp ipv4/flow del ..."`. It removes the rule from the peers, not the record |
| Configured, but the daemon holds no process named `ddos-flowspec` | `ze show config running`: doctor cannot tell whether the daemon runs another configuration or a block runs the plugin under another name, so it offers no withdrawal |

To remove the record by hand, send the withdrawal first, then run `ze data rm meta/ddos-flowspec/announcement`, which works while ze runs. Keep that order: a record removed before its rule is withdrawn leaves the rule at the peers with no trace. ze refuses the removal while a `ddos-flowspec` plugin runs, because the plugin manages the record; restart the plugin instead.

A record that does not decode is reported as corrupt and never sent. A restart does not clear it: `ze data cat meta/ddos-flowspec/announcement` prints it so the victim can be withdrawn by hand, then remove it with `ze data rm`.

## Receiving a FlowSpec route from a peer

`flowspec-firewall` is the receiving direction of FlowSpec: a peer announces a route, and the plugin installs a local nftables drop or rate-limit for it, the shape an upstream mitigation controller uses to push a rule onto this router. See [Firewall: FlowSpec-to-firewall bridge](firewall#flowspec-to-firewall-bridge) for its config. (`ddos-flowspec`, described above, is the opposite direction: it announces upstream.)

The bridge parsed the daemon's own event envelope incorrectly and dropped every announced route in silence, with no error, log, or counter: it had never enforced a route end to end. It now shares the same parser the rest of the daemon uses for its BGP event stream.

A route is enforced exactly as announced, or refused; it is never widened. A component listing several values (several protocols, an ICMP-type list) used to enforce only the first and silently drop the constraint on the rest, and a destination port of `0` lost its match entirely, both turning a narrow rule into a drop of everything on that protocol. Each listed value now becomes its own term, and a rule the bridge cannot translate is refused rather than installed loosely: the refusal is counted by reason and logged with the peer and the route, so a route enforcing nothing is visible rather than invisible.

### FlowSpec origination

FlowSpec rules are originated onto the wire through the BGP reactor. `ddos-flowspec` renders an `update text` command carrying the RFC 8955 traffic-rate extended community and the FlowSpec NLRI. The same origination is available manually through `send bgp <selector> flowspec`, where the selector names the peers (`*` for all of them):

```text
send bgp * flowspec destination-ipv4 203.0.113.42/32 protocol udp source-port 53 rate-limit 1000000 tag attack dns for 1h
send bgp * flowspec destination-ipv4 203.0.113.42/32 protocol udp discard
send bgp * withdraw tag attack
```

The match components are encoded into a FlowSpec NLRI through the family registration seam (the same encoder the `update text` path uses). A rule takes exactly one action: `rate-limit <bytes-per-second>` maps to a traffic-rate function, `discard` to a traffic-rate of 0, and `community <value>` attaches a community. `tag <key> <value>` names the announcement and `for <duration>` ends it by itself. `show announcements` lists what is still announced, and `withdraw` takes a `tag`, an `id` or `all`.

## Flowtriq cloud reporting

`ddos-flowtriq` reports incidents to the Flowtriq cloud API in real time: it opens an incident on detection, updates it every few seconds with current rates, and resolves it when the attack ends. The dashboard provides historical analysis and alerting. Mitigation stays with the responders on the router.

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

Each request carries the bearer token, so Ze is strict about where it goes. `api-base` must be an `https` URL naming a host; an `http` URL is refused at verify, a loopback one included. Ze follows no redirect: a 3xx answer is a failure counted on the circuit breaker, and its error names the `Location` so you configure the final `api-base`. Only a 2xx answer is success.

## Control-plane protection

Detection and mitigation defend forwarded and box-local traffic. Three lower-level features keep the BGP control plane itself alive under load.

### GTSM / TTL-security (RFC 5082)

Per-peer TTL settings implement the Generalized TTL Security Mechanism. The peer's `connection ttl` block says how many hops away the peer can be, so the kernel drops a spoofed packet from further away (`IP_MINTTL` / `IPV6_MINHOPCOUNT`):

```text
bgp {
    peer upstream {
        connection {
            ttl { max 1; }   # the peer is one hop away
        }
    }
}
```

`max` is a hop count: Ze sends with TTL 255 and refuses a packet that arrives below 256 minus the value, so `max 1` accepts only 255. To write the two sides yourself instead, use `min` for the lowest TTL accepted and `set` for the TTL Ze sends. `max` cannot stand beside either.

The TTL rule also covers ICMP errors about a GTSM session (RFC 5082 Sections 3 and 6.1). An ICMP error about the session is accepted only when its own TTL meets the session's minimum: on IPv6 the kernel's minimum hop count already checks the error's own hop limit, and on IPv4 a `ze_gtsm` nftables table drops an error that fails it, because the kernel compares only the quoted header, which the sender chooses. A spoofed error from off the link therefore cannot reach the session. Ze's own ICMP errors to a GTSM peer leave with TTL 255 rather than 64, through a host route carrying hop limit 255. A host route the kernel refused is retried on the next reconcile, and `ze doctor` reports a GTSM peer whose kernel state did not install.

### CoPP policing on TCP/179

The `copp` plugin builds an access list on the BGP listen port (`ze_copp` on the `kernel` firewall backend, Linux nftables): it accepts established/related sessions, accepts configured `trusted-source` prefixes, accepts configured BGP neighbors (static peers and dynamic groups), and drops every other source. An optional `rate` limits new TCP connections from configured BGP neighbors without affecting established sessions or trusted sources.

```text
control-plane-protection {
    bgp {
        rate 100/second;
        burst 20;
        trusted-source 192.0.2.1/32;
        trusted-source 198.51.100.0/24;
        over-limit-policy drop;     # default; set accept to observe without dropping
    }
}
```

`trusted-source` also takes a static [`@address-group`](address-groups).

`protected-port` defaults to 179 and is only needed when the BGP listener uses an alternate port. `rate` is optional: omitting it keeps the neighbor access list with no rate limit (`burst` without `rate` is refused). `over-limit-policy` defaults to `drop` and applies only to neighbor connections exceeding `rate`. Non-neighbor sources are dropped under either setting.

### Egress CS6 scheduling

Ze marks its own BGP TCP traffic with DSCP CS6 (Internet Control, `IP_TOS` / `IPV6_TCLASS` = `0xC0`) on every session socket, as RFC 4271 recommends. Network devices with QoS policies prioritize CS6 over ordinary data, which reduces the risk of a hold-timer expiry when the link is congested by an attack.

## Viewing DDoS state

Each view is owned by the plugin holding the data, so it appears only while its plugin is loaded. The status and the incidents are pipes on `show ddos`.

| Command | Owner | Shows |
|---------|-------|-------|
| `show ddos \| status` | `ddos-observe` | Whether observation is running, active attack count, incidents held in the ring |
| `show ddos \| incidents` | `ddos-observe` | The incident ring (newest first): target vector, family, top sources, peak pps/bps, confidence, direction, start/end |
| `show ddos local` | `ddos-local` | Whether an on-host nft drop is installed and the vector it covers |
| `show ddos flowspec` | `ddos-flowspec` | Whether an upstream FlowSpec rule is announced, its vector, and whether the leak-probe is running |

`show ddos local` and `show ddos flowspec` read an immutable snapshot that the writer publishes under its own lock, so neither command waits on a netlink reconcile or on an RPC round trip to the BGP engine. A status command answers while mitigation is being applied.

Inspect the flow ring directly with `show flow recent` and `show flow recent | limit dst <prefix>`.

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
| `characterize-window` | `10` | 1-60 s | Time span of recent flows read to classify an attack |
| `top-n-sources` | `10` | 1-100 | Top sources kept on an incident |
| `entropy-threshold` | `2.00` | 0-16 | Source-address entropy, in bits, that marks an attack as spread over many sources |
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
| `probe-window` | `10` | 1-300 s | How long a leak-probe watches the leaked traffic |
| `probe-rate` | `1000000` | 1+ bps | Bits per second allowed during a leak-probe |
| `backoff-cap` | `3600` | 1-604800 s | Longest wait between two leak-probes |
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
| `api-base` | `https://flowtriq.com/api/v1` | https URL | API base URL. An `http` URL is refused, and no redirect is followed |

## See also

- [Behavioral anomaly detection](anomaly) for the report-only per-source detector, a separate domain from volumetric DDoS.
- [FlowSpec injection](flowspec-injection) for hand-constructing and injecting FlowSpec rules.
- [Firewall](firewall) for the `kernel` firewall backend (Linux nftables) that local drops and CoPP lower onto.
- [Traffic Control](traffic-control) for per-interface queueing and scheduling.

> Adapted from [main/docs/guide/ddos-mitigation.md](https://github.com/ze-software/ze/blob/main/docs/guide/ddos-mitigation.md).
