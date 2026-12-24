> **Pre-Alpha.** This page describes behavior that may change.

> **Experimental.** Traffic usage accounting is an experimental feature.

Ze counts bytes per port and protocol, and optionally per IP address, on operator-selected interfaces. It uses eBPF programs attached through TCX (traffic-control express). The counters appear in Prometheus metrics and in `show traffic usage`. The `trafficusage` plugin loads only when a `traffic { usage { } }` block is present in the config.

Traffic usage is monitoring only. The eBPF programs read packet headers, update LRU maps, and pass every packet on (`TCX_NEXT`). They never drop, redirect, or modify traffic. Traffic-control policers, sFlow sampling, and port mirrors on the same interface continue to run.

## Architecture and requirements

The eBPF programs are assembled in pure Go as `asm.Instructions` with `github.com/cilium/ebpf` and loaded directly from memory. There is no C source, no committed `.o` file, and no `clang` or LLVM toolchain dependency. The hand-written assembly is verified by `BPF_PROG_TEST_RUN` tests.

Requirements and build options:

- **Linux 6.6 or later** with `CONFIG_NET_XGRESS` for TCX attachment. On non-Linux platforms the plugin is a no-op.
- **Capabilities:** the daemon needs `CAP_BPF` and `CAP_NET_ADMIN` to load and attach the eBPF programs.
- **Build tag:** `ze_trafficusage` controls compilation. It is enabled by default in full builds (`ZE_FEATURES`) and omitted from bare `ze_core` or stripped builds, which reject the `traffic { usage { } }` block as unknown.

## How accounting works

Ze attaches one ingress and one egress eBPF program to each enabled interface and polls the kernel maps every `interval` milliseconds:

- **Per-port and protocol (always on):** ingress traffic is keyed by destination port and protocol across IPv4 and IPv6. Egress traffic is keyed by source port and protocol. Packets without an L4 port (`icmp`, `icmpv6`, `gre`, `esp`, `ah`, or other non-port protocols) aggregate under port `0`.
- **Per-IP (opt-in via `track-ip`):** ingress traffic is also keyed by source IP address, and egress traffic by destination IP address. Ze uses separate 4-byte IPv4 maps (`tu_ip_in`, `tu_ip_out`) and 16-byte IPv6 maps (`tu_ip6_in`, `tu_ip6_out`). IPv6 addresses format in canonical RFC 5952 notation. Per-IP tracking is off by default to bound map memory and metric cardinality. With `track-ip` on, the DDoS detector also reads these counters to name a victim, and can name the wrong one: read [Where the target comes from](ddos#where-the-target-comes-from) before you enable it on a router with DDoS responders.
- **Bounded cardinality:** each BPF map is an LRU of capacity `max-entries`. When a map fills, the kernel evicts the least recently used keys and retains current top talkers. User space removes Prometheus series unseen for longer than `stale-timeout`.

### IPv6 extension headers

The eBPF programs inspect only the fixed 40-byte IPv6 base header. Packets carrying IPv6 extension headers before TCP or UDP still count per-IP when `track-ip` is enabled, and they aggregate under port `0` with their first `Next Header` protocol number.

### IPsec bare ESP fast-path interaction

When Ze's IPsec ESP form fast path runs on an interface, it attaches at the head of the TCX ingress chain and rewrites bare ESP for a Child SA on UDP port 4500 into ESP-in-UDP before XFRM decrypts it. Because the traffic-usage ingress program runs behind it, those packets appear in `ze_traffic_usage_ingress_port_bytes_total` under `protocol="udp"` and `dst_port="4500"` instead of `esp`, and each packet counts 8 extra bytes for the added UDP header.

Only ingress traffic rewritten by the fast path is affected. Bare ESP for other SPIs, or when the fast path is off, stays under `esp`. Per-IP counters still key on the peer IP address. Use `ze show vpn ipsec` (`bytes-in` and `packets-in`) for exact Child SA ESP totals.

## Configuration

All settings live under `traffic { usage { } }`.

```text
traffic {
    usage {
        enabled true;
        interval 1000;
        track-ip true;
        stale-timeout 300000;
        max-entries 10240;
        interfaces {
            interface eth0 {
            }
            interface wan {
                track-ip false;
                max-entries 65536;
            }
        }
    }
}
```

Each entry under `interfaces` names a Ze interface, which Ze resolves to its kernel device (honoring `os-name` and `mac { match }`). When `enabled` is `true`, at least one enabled interface must be listed, or the commit is refused.

`track-ip`, `stale-timeout`, and `max-entries` act as global defaults that each interface inherits unless overridden. Changing `track-ip` or `max-entries` on an interface detaches and re-attaches its eBPF programs and resets its counters. Changing `interval` takes effect on the next poll.

| Field | Type | Default | Range | Description |
|---|---|---|---|---|
| `enabled` | boolean | `false` | - | Enable traffic-usage accounting. |
| `interfaces/interface <name>` | list | - | - | Ze interface name to account on. |
| `interfaces/interface/enabled` | boolean | `true` | - | Account traffic on this interface. |
| `interfaces/interface/track-ip` | boolean | global | - | Per-interface override for `track-ip`. |
| `interfaces/interface/stale-timeout` | uint32 (ms) | global | `0` disables | Per-interface override for `stale-timeout`. Non-zero values under 1000 ms are refused at commit. |
| `interfaces/interface/max-entries` | uint32 | global | `1..4294967295` | Per-interface override for `max-entries`. |
| `interval` | uint32 (ms) | `1000` | `100..3600000` | Global map poll interval in milliseconds. |
| `stale-timeout` | uint32 (ms) | `300000` | `0` disables | Remove metric series unseen within this duration. |
| `track-ip` | boolean | `false` | - | Account bytes per source (ingress) and destination (egress) IPv4 and IPv6 address. |
| `max-entries` | uint32 | `10240` | `1..4294967295` | Per-map LRU capacity. |

## Operational command

`show traffic usage` prints the current per-interface byte counters.

```bash
ze cli -c 'show traffic usage'
ze cli -c 'show traffic usage | limit name eth0 | json'
```

Without a pipe, it lists every monitored interface. With `| limit name <interface>`, it returns that interface, or an error listing the monitored ones when it is not among them. When traffic usage is not active, the command returns `{"status": "not-configured"}`.

Each interface object carries `ingress-ports`, `egress-ports`, and `map-entries`, plus `ingress-ips` and `egress-ips` when `track-ip` is enabled. Output follows `environment cli format default` (`text` by default) and supports pipe operators such as `| json`, `| table`, `| yaml`, and `| ndjson`.

## Prometheus metrics

All five series are `GaugeVec` metrics carrying absolute cumulative byte totals or live map entry counts.

| Metric | Labels | When | Description |
|---|---|---|---|
| `ze_traffic_usage_ingress_port_bytes_total` | `interface`, `dst_port`, `protocol` | always | Ingress bytes per destination port and protocol. |
| `ze_traffic_usage_egress_port_bytes_total` | `interface`, `src_port`, `protocol` | always | Egress bytes per source port and protocol. |
| `ze_traffic_usage_ingress_bytes_total` | `interface`, `src_ip` | `track-ip` only | Ingress bytes per source IP (IPv4 or IPv6). |
| `ze_traffic_usage_egress_bytes_total` | `interface`, `dst_ip` | `track-ip` only | Egress bytes per destination IP (IPv4 or IPv6). |
| `ze_traffic_usage_map_entries` | `interface`, `map` | always | Live entries per BPF map (`port_ingress`, `port_egress`, plus `ip_ingress`, `ip_egress`, `ip6_ingress`, `ip6_egress` when `track-ip` is enabled). |

The `protocol` label renders known protocols as `tcp`, `udp`, `icmp`, `gre`, `esp`, `ah`, or `icmpv6`, and unknown protocols as their decimal number.

## Doctor checks

`show doctor` runs a runtime check (`traffic-usage-attach`) for every configured interface while traffic usage is enabled.

| Code | Meaning | Fix |
|---|---|---|
| `doctor-traffic-usage-attach-refused` | The kernel refused permission to load or attach eBPF programs (`CAP_BPF` or `CAP_NET_ADMIN` missing). | Repair systemd service capabilities or start Ze with `CAP_BPF` and `CAP_NET_ADMIN`. |
| `doctor-traffic-usage-tcx-absent` | The kernel lacks TCX support (requires Linux 6.6 or later with `CONFIG_NET_XGRESS`). | `set traffic usage enabled false` |
| `doctor-traffic-usage-attach-unknown` | Attachment failed with an unclassified kernel error. | `ze show log recent \| limit level error \| limit component traffic.usage` |
| `doctor-traffic-usage-interface-missing` | No interface with the configured name exists yet. Ze attaches automatically when it appears. | `delete traffic usage interfaces interface <name>` |

The daemon logs each condition once when the outcome changes. It does not retry permission refusals or missing TCX support every second. A config reload retries them.

## See also

- [Traffic Control](traffic-control) for per-interface queueing disciplines and shaping.
- [Flow Export](flow-export) for sFlow, NetFlow v9, and IPFIX export.
- [Monitoring](monitoring) for live streams and Prometheus metrics.
- [Telemetry](telemetry) for Prometheus endpoint configuration.

> Adapted from [main/docs/guide/traffic-usage.md](https://github.com/ze-software/ze/blob/main/docs/guide/traffic-usage.md).
