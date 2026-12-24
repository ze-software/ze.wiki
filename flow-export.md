> **Pre-Alpha.** This page describes behavior that may change.

> **Experimental.** Flow export is an experimental feature.

Ze exports interface counters and per-flow records to external collectors over UDP. The `flow-export` plugin is registered and loads only when a `flow-export { }` section is present in the config. Counter polling is driven by the interface rate tracker's snapshot callback; per-flow records come from packet sampling and from periodic conntrack table dumps.

Configuring `flow-export { }` automatically pulls in the interface plugin (a registered dependency), because counter export consumes the interface rate tracker. You do not need a separate `interface { }` section just to get counter datagrams flowing.

## Protocols

Three export protocols are supported, selected per collector.

| Protocol | Reference | Carries |
|----------|-----------|---------|
| `sflow` | sFlow v5 | Interface counters, packet samples (flow samples) |
| `netflow9` | NetFlow v9 (RFC 3954) | Interface counters, per-flow records (template-based) |
| `ipfix` | IPFIX (RFC 7011) | Interface counters, per-flow records (template-based) |

Per-flow records cover both IPv4 and IPv6, using separate templates.

## Configuration

All flow export configuration lives under a single `flow-export { }` section.

### Collectors

A collector is an export endpoint. Each collector names one protocol; you may configure several collectors at once (for example one sFlow and one IPFIX).

| Field | Default | Description |
|-------|---------|-------------|
| `name` | - | Collector name (list key) |
| `address` | - | Collector IP address (mandatory) |
| `port` | 6343 | Collector UDP port |
| `protocol` | - | `sflow`, `netflow9`, or `ipfix` (mandatory) |
| `polling-interval` | 20 | Maximum time between two counter polls, in seconds (1-3600). Snapshots arrive once a second, so Ze polls from one second before the interval ends |
| `template-refresh` | 600 | Template refresh interval in seconds, NetFlow v9 / IPFIX (1-86400) |
| `sub-agent-id` | 0 | sFlow sub-agent identifier. Every sflow collector exports every interface, so all sflow collectors must name the same value |
| `observation-domain` | 0 | IPFIX / NetFlow v9 observation domain ID |
| `agent-address` | - | sFlow agent address (the device's own stable IP, for example a loopback). Mandatory for `sflow`. `0.0.0.0` and `::` are refused, and all sflow collectors must name the same address (compared parsed, so `2001:db8::1` and `2001:DB8:0::1` are one) |
| `source-address` | - | Local source IP for this collector's UDP socket. Left out, the kernel picks one from its route to the collector. It does not change the sFlow datagram header, which carries `agent-address` |
| `max-datagram-size` | 464 | Largest UDP payload sent to this collector in bytes, padding included (464-1400) |

The default of 464 bytes keeps an IPv6 packet, with its IP and UDP headers, within 512 bytes, the size RFC 7011 recommends when the path MTU is unknown. Raise it only when you know the path MTU, and subtract every IP, UDP and tunnel header first. The encoders split batches, or cut sampled packet headers short, to stay within the bound, and a send that would still exceed it fails and counts as an error.

sFlow uses the expanded counter and flow sample formats for every interface, so interface indexes too large for the compact 24-bit form are kept whole. Compact and expanded formats are never mixed in one export.

An sFlow counter collector:

```text
flow-export {
    collector edge-sflow {
        address 192.0.2.10;
        port 6343;
        protocol sflow;
        polling-interval 20;
        sub-agent-id 0;
        agent-address 198.51.100.1;
    }
}
```

A NetFlow v9 collector plus an IPFIX collector on the same device:

```text
flow-export {
    collector nf9 {
        address 192.0.2.20;
        port 2055;
        protocol netflow9;
        polling-interval 30;
        template-refresh 600;
        observation-domain 1;
    }
    collector ipfix {
        address 192.0.2.21;
        port 4739;
        protocol ipfix;
        polling-interval 30;
        template-refresh 600;
        observation-domain 1;
    }
}
```

The agent address is how a collector tells this router from every other agent, and sFlow v5 asks a router with several routed interfaces to use a loopback address. When the plugin applies the config it logs a warning naming the fix when no interface holds the address, or when the router has more than one routed interface and the address is not on a loopback. A dummy interface counts as a loopback, so `create interface dummy name agent0 address 198.51.100.1/32` silences both. The warning never refuses the config.

NetFlow v9 `sysUpTime` (with flow `FIRST_SWITCHED` and `LAST_SWITCHED`) and sFlow v5 datagram `uptime` report milliseconds since boot from the Linux boot clock (`CLOCK_BOOTTIME`). Config reloads and daemon restarts do not reset them. Both 32-bit fields wrap after about 49.7 days, as defined by the protocols. IPFIX carries absolute timestamps instead. When the boot clock cannot be read (off Linux), the exporter counts from its own start, logs `doctor-flowexport-boot-clock-unread`, and reports the same warning in `ze doctor`.

### Sampling

Packet sampling uses the Linux `tc sample` action plus the kernel `psample` module and exports sampled packet headers as sFlow flow samples. For each sampled interface, Ze reports `sample_pool` as a per-source accumulated rate estimate that wraps modulo `2^32`. It never saturates at `0xFFFFFFFF` (reserved by sFlow v5 for an unavailable counter) and resets with `sequence_number` when the encoder restarts.

Because packet sampling installs a Linux kernel traffic-control filter, configuring `flow-export sampling` under `interface backend vpp` is refused at `ze config validate`, commit, reload, and daemon start. `ze doctor` reports the same conflict under `doctor-dataplane-mismatch`, with `set interface backend kernel` as the fix.

| Field | Default | Description |
|-------|---------|-------------|
| `name` | - | Interface to sample (list key) |
| `rate` | - | Sampling rate, 1-in-N packets (1-1000000) |
| `trunc-size` | 128 | Bytes of each sampled packet header to capture (64-1500) |
| `group` | 1 | psample group ID (1-2147483647). Give each interface its own group to count its drops |

```text
flow-export {
    sampling {
        interface eth0 {
            rate 1024;
            trunc-size 128;
            group 1;
        }
    }
}
```

What a collector receives for a sampled packet:

| Case | What the sample says |
|------|----------------------|
| Ethernet interface | The Ethernet frame |
| WireGuard, tun, PPP, IPIP, SIT or GRE interface | The IP packet. Any other packet there, such as MPLS, is not exported |
| Another link type, such as InfiniBand | Nothing. `ze show errors` lists `doctor-flowexport-sampling-setup-failed` |
| Frame with a VLAN tag | The frame without its outer tag, because Linux removes it first |
| Receive offload (GRO) is on | One packet as long as all the frames Linux merged, so the rate counts merged packets. Set `offload { gro false; }` on the interface to sample frames as they arrived, at a cost in CPU time |

**Give each sampled interface its own `group`.** Linux numbers the samples of a group and not of an interface, so Ze can count lost samples (`drops`) only for an interface that is alone in its group. Interfaces that share one, as they do with the default, report 0. Use a group no other program on the host samples into.

An interface that appears later is sampled with no reload, and so is one that is deleted and created again, such as a PPP session that reconnects. Ze also exports samples that another program on the host takes, such as Open vSwitch, when it can tell their interface. Samples Ze cannot read are reported under `doctor-flowexport-sample-read-failed` in `ze show errors`.

### Conntrack

Conntrack-based per-flow records are exported via NetFlow v9 and IPFIX. The exporter walks the conntrack table on a fixed interval and emits one record per tracked flow.

Ze also subscribes to kernel conntrack destroy multicast events (`NFNLGRP_CONNTRACK_DESTROY`) to export residual counters immediately when flows end between dumps. If the kernel refuses that subscription, flow export continues with periodic dumps and reports `doctor-flowexport-conntrack-destroy-unavailable` in `ze show warnings`. Short-lived flows between dumps may be missed while that warning is active.

Linux kernel conntrack does not observe VPP-forwarded flows. Setting `flow-export conntrack enabled true` under `interface backend vpp` is refused at `ze config validate`, commit, reload, and daemon start, and reported by `ze doctor` under `doctor-dataplane-mismatch`. Counter-only flow export (with neither sampling nor conntrack enabled) commits on both `kernel` and `vpp`. Note that VPP is post-release and is not supported in the first release.

| Field | Default | Description |
|-------|---------|-------------|
| `enabled` | false | Export per-flow records from the conntrack table |
| `active-timeout` | 60 | Seconds between conntrack table dumps (1-3600) |
| `recent-flow-ring` | 4096 | Capacity of the recent-flow ring in flow records (64-65536). Allocated only when `enabled` is true. Feeds `show flow recent` and on-box DDoS characterization |

```text
flow-export {
    conntrack {
        enabled true;
        active-timeout 60;
        recent-flow-ring 4096;
    }
}
```

### Enrichment

Flow records can be enriched from the BGP RIB. With `bgp true`, the exporter consumes the RIB best-change event and attaches the next-hop for each flow's destination prefix, and the origin AS for each flow's source prefix.

The resolved origin AS also rides the internal observation feed as `Observation.SrcAS`, so another component (for example the traffic feature layer) reads it off the feed instead of querying the BGP RIB itself. `SrcAS` is `0`, which RFC 7607 reserves, when enrichment is off or the RIB holds no matching prefix for the source address.

| Field | Default | Description |
|-------|---------|-------------|
| `bgp` | false | Enrich flow records with the BGP next-hop |

```text
flow-export {
    enrichment {
        bgp true;
    }
}
```

The BGP RIB is the `bgp-rib` plugin, which only a build with the `ze_bgp` tag carries. `bgp true` starts it when the build has it, even with no `bgp {}` block; with enrichment off, flow export never starts it. A build without `ze_bgp` still runs flow export, and refuses `bgp true` at validate, commit, daemon start and reload, naming the setting and the fix (rebuild with `ze_bgp`, or remove the setting). Such a build used to accept the setting and silently receive no RIB data.

## Operational commands

`show flow export` reports per-collector export statistics. Without a pipe it lists every collector. With `| limit name <collector>` it returns that one collector, or an error listing the configured names. When no `flow-export` section is configured, the command returns `{"status": "not-configured"}`.

```bash
ze cli -c 'show flow export'
ze cli -c 'show flow export | limit name edge-sflow | json'
```

Output follows `environment cli format default`, whose registered value is `text`. Append `| json` for JSON output, or use any other pipe operator. The rows are under `collectors`:

```json
{
  "collectors": [
    {
      "name": "edge-sflow",
      "address": "192.0.2.10",
      "port": 6343,
      "protocol": "sflow",
      "datagrams-sent": 1842,
      "bytes-sent": 1325760,
      "errors": 0,
      "sequence": 1842,
      "last-export-time": 1748430000
    }
  ]
}
```

| Field | Description |
|-------|-------------|
| `name` | Collector name |
| `address` | Collector IP address |
| `port` | Collector UDP port |
| `protocol` | Export protocol |
| `datagrams-sent` | UDP datagrams sent to this collector |
| `bytes-sent` | Total bytes sent to this collector |
| `errors` | Send errors |
| `sequence` | Sequence number shared by counter and flow export: data records sent for IPFIX, packets sent for NetFlow v9, datagrams generated for sFlow |
| `last-export-time` | Unix timestamp of the most recent successful counter poll (omitted before the first successful one) |

The datagram and byte totals include templates that were sent, and any packets that went out before a later error in the same batch. When a template fails to send, the data batch that needed it is not sent either, and export resumes once a later template send succeeds. A configuration reload starts a new transport session.

### Recent flows

`show flow recent` returns recent conntrack flow records from the bounded recent-flow ring, under `flows`, ordered oldest to newest up to `recent-flow-ring`. Without a pipe it lists all records in the ring. With `| limit dst <prefix>` it filters to flows whose destination falls inside that CIDR prefix or bare IP address (treated as `/32` or `/128`).

```bash
ze cli -c 'show flow recent'
ze cli -c 'show flow recent | limit dst 203.0.113.0/24 | json'
```

When no `flow-export` section is configured, it returns `{"status": "not-configured"}`. The ring is populated only while `flow-export conntrack enabled true` is active. Each record carries `src-addr`, `dst-addr`, `src-port`, `dst-port`, `protocol`, `bytes`, `packets`, `tcp-state`, `first-ms`, and `last-ms`, plus `src-as` and `dst-as` when non-zero.

## Prometheus metrics

The component registers the following metrics.

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `ze_flowexport_datagrams_total` | counter | collector, protocol | Flow export datagrams sent |
| `ze_flowexport_bytes_total` | counter | collector, protocol | Flow export bytes sent |
| `ze_flowexport_errors_total` | counter | collector, protocol | Flow export send errors |
| `ze_flowexport_samples_total` | counter | interface | Packet samples received and exported |
| `ze_flowexport_flows_total` | counter | collector | Per-flow records exported |
| `ze_flowexport_flows_active` | gauge | - | Conntrack flows currently tracked for export |
| `ze_flowexport_recent_ring_drops` | gauge | - | Recent-flow ring entries overwritten before being read (cumulative) |

## Limitations

- sFlow, NetFlow v9 and IPFIX are unencrypted UDP and carry no authentication. Send them over a dedicated management network.
- Packet sampling requires Linux with `CAP_NET_ADMIN` and the kernel `psample` module. On platforms without these, the sampling worker degrades and no flow samples are produced.
- sFlow counter samples carry `0xFFFFFFFF`, the value sFlow uses for a counter that is not available, for outbound multicast, inbound and outbound broadcast, and inbound unknown-protocol packets. Linux does not expose these counters. IPFIX packet totals use the full 64-bit receive and transmit counts and are not affected.
- BGP enrichment looks up the source address and the destination address separately. A flow whose source or destination has no matching RIB prefix gets a zero value for that side only.

## Scale: conntrack vs packet sampling

Conntrack per-flow export gives exact accounting and fits edge or moderate scale (up to a few thousand new flows per second). Its CPU, netlink, and memory cost scales with flow churn and `active-timeout`, so keep `active-timeout` modest on busy routers.

For high-rate links with tens of thousands to millions of new flows per second, use packet sampling (`sampling { }`, sFlow flow samples) instead of conntrack export. Packet sampling processes 1-in-N packets, so its overhead stays independent of flow creation rate.

## See also

- [Monitoring](monitoring)
- [Telemetry](telemetry)
- [Firewall](firewall)
- [Interface](interface)

> Adapted from [main/docs/guide/flow-export.md](https://github.com/ze-software/ze/blob/main/docs/guide/flow-export.md).
