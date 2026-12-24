> **Pre-Alpha.** This page describes behavior that may change.

Ze can expose internal metrics in Prometheus format over HTTP. The `telemetry { prometheus { } }` block configures the listener, the HTTP path, and whether the endpoint is active. When enabled, any Prometheus-compatible scraper can collect counters and gauges from Ze without extra exporters. The same listener also serves OS metrics from `/proc` and `/sys`, named after Netdata's exporter, and a `/health` endpoint.

## A minimal setup

```text
telemetry {
    prometheus {
        enabled true;

        server default {
            ip 0.0.0.0;
            port 9273;
        }
    }
}
```

With this configuration, Ze serves metrics at `http://0.0.0.0:9273/metrics` on every interface. Without an explicit `ip`, the listener binds `127.0.0.1` only.

## Configuration reference

| Path | Type | Default | Description |
|---|---|---|---|
| `telemetry/prometheus/enabled` | boolean | `false` | Enable the Prometheus metrics endpoint. |
| `telemetry/prometheus/server <name>` | list | -- | Named listen endpoint, keyed by instance name. |
| `telemetry/prometheus/server/ip` | ip-address | `127.0.0.1` | Listen IP address (IPv4 or IPv6). |
| `telemetry/prometheus/server/port` | uint16 | `9273` | Listen TCP port. |
| `telemetry/prometheus/path` | string | `/metrics` | HTTP path where metrics are served. `/health` is served beside it. |
| `telemetry/prometheus/allow-from`, `deny-from` | leaf-list | -- | Client addresses that may, or may not, connect. See below. |
| `telemetry/prometheus/netdata` | container | -- | Netdata-compatible OS collectors; see below. |

Multiple server entries are supported. Each creates a separate HTTP listener, useful when you need metrics on both a management VRF address and a loopback.

## HTTP Basic authentication

`telemetry/prometheus/basic-auth` guards every handler on the Prometheus service, `/metrics` and `/health` both.

| Path | Type | Default | Description |
|---|---|---|---|
| `basic-auth/enabled` | boolean | `false` | Require HTTP Basic Authentication. |
| `basic-auth/realm` | string | `ze prometheus` | The realm sent in the challenge. |
| `basic-auth/username` | string | -- | The username. |
| `basic-auth/password` | string | -- | Hashed password: bcrypt (for example from `ze passwd`), or a SHA-crypt `$6$` or `$5$` hash kept from another system. |
| `basic-auth/plaintext-password` | string | -- | Write-only input. Ze hashes it into `password` and removes this leaf. |

The plaintext leaf is hashed at two moments, not one. The config editor hashes it at commit and writes only the hash. A config **file** loaded at daemon start or at SIGHUP gets the same transform in memory, and Ze then warns that the plaintext is still on disk. Your file is not rewritten.

Before that second path existed, a file carrying `plaintext-password` loaded with an empty `password`, every authentication attempt for that user failed, and `ze config validate` called the file valid. The same transform applies to every `ze:bcrypt` leaf in the schema, not only this one.

After 10 refused credentials in a minute from one client, Ze answers that client HTTP `429` with `Retry-After` until the minute ends, even when the password is right. A request with no credential is not counted, and a loopback client is never limited. The exporter writes no audit record for a refused credential: the log line `doctor-login-limited`, at most one a minute for each client, is the only trace.

Basic Auth does not encrypt the transport. Keep the listener on loopback or a trusted management network, or put TLS in front of it.

## Restricting who can scrape

`allow-from` and `deny-from` take host addresses, CIDR prefixes, or `@name` for a `policy address-group`:

```text
telemetry {
    prometheus {
        enabled true;
        allow-from [ 192.0.2.0/24 ];
        deny-from [ 192.0.2.66 ];
        server main { ip 192.0.2.1; port 9273; }
    }
}
```

Ze closes a refused connection before it reads any HTTP and counts it in `ze_prometheus_source_refused_total`. An edit to either list applies on commit without rebinding the listener. See [source access lists](source-access-lists).

## YANG structure

The YANG module `ze-telemetry-conf` defines the schema (abridged):

```yang
container telemetry {
    container prometheus {
        leaf enabled    { type boolean; default false; }

        list server {
            key "name";
            leaf name { type string; }
            leaf ip   { type ip-address; default "127.0.0.1"; }
            leaf port { type uint16;     default 9273; }
        }

        leaf path { type string; default "/metrics"; }

        container basic-auth { ... }

        container netdata {
            leaf enabled  { type boolean; default true; }
            leaf prefix   { type string;  default "netdata"; }
            leaf interval { type uint16 { range "1..60"; } default 1; }
            list collector {
                key "name";
                leaf enabled  { type boolean; default true; }
                leaf interval { type uint16 { range "1..60"; } }
            }
        }
    }
}
```

`prefix`, `interval`, and `collector` belong under `netdata`. Ze refuses a config that still sets them directly under `prometheus`.

## OS metrics (Netdata-compatible)

Ze samples `/proc` and `/sys` and exports the result with Netdata's metric names and labels, in the form `{prefix}_{context}_{units}_average{chart="...",dimension="...",family="..."}`, so dashboards written against Netdata's Prometheus exporter can read them. No test compares the names, values, or count against a running Netdata, so treat it as name-compatible rather than a drop-in replacement.

Coverage includes CPU, cpufreq, cpuidle, memory, load, processes, softirqs, pressure (PSI), per-interface and aggregate network, IPv4 and IPv6 protocol counters, sockets, conntrack, softnet, disk I/O and space, mdstat, ZFS, btrfs, vmstat, SCTP, IPVS, wireless, uptime, entropy, and file descriptors. A collector whose source is absent (no ZFS, no wireless NIC) is skipped.

The `netdata` block only governs these OS metrics: it never renames Ze-native `ze_*` metrics.

```text
telemetry {
    prometheus {
        enabled true;
        netdata {
            interval 1;
            collector diskspace { enabled false; }
            collector snmp6 { interval 10; }
        }
    }
}
```

The names `collector` accepts are `cpu`, `memory`, `loadavg`, `netdev`, `diskstats`, `stat`, `snmp`, `snmp6`, `conntrack`, `vmstat`, `sockstat`, `sockstat6`, `softnet`, `softirqs`, `pressure`, `entropy`, `filenr`, `uptime`, and `diskspace`. `netdata { enabled false; }` exports the Ze-native metrics alone.

## CLI startup alternative

The `--pprof` flag starts a Go pprof HTTP server on a given address, but it is separate from the Prometheus endpoint. pprof exposes Go runtime profiling data (goroutines, heap, CPU profiles) and is meant for debugging, not operational monitoring.

```bash
ze --pprof 127.0.0.1:6060
```

The pprof address must be `127.0.0.1`, `::1`, or `localhost` with a port; any other address, an empty host included, is refused at startup. It does not serve Prometheus metrics. For Prometheus metrics, use the `telemetry { prometheus { } }` configuration block.

## What metrics are exposed

The Prometheus endpoint exports counters and gauges from these sources:

- **Engine metrics.** BGP sessions, prefix counts, message rates, RPKI validation states, forwarding pool utilization, per-peer overflow depth, system resource usage. These ship with the core binary.
- **Plugin-owned metrics.** Each Go plugin can register its own counters and gauges through a `ConfigureMetrics` callback. The plugin keeps ownership of the metric objects and updates them directly. Many plugins ship their own metric sets this way (for example `bgp-rib`, `bgp-watchdog`, `bgp-rpki`, `fib-kernel`, `sysrib`, `as112`, `cos`, `flow-export`, and `traffic-usage`), all exposed on the same endpoint, so a single scrape gets everything.
- **Traffic control qdisc and class stats.** On Linux, a 1-second push collector exports 14 `ze_traffic_qdisc_*` and `ze_traffic_class_*` gauges whenever `telemetry { prometheus { enabled true; } }` is on, independent of `netdata.enabled` and without requiring a `traffic { control { } }` block. See [Traffic Control](traffic-control).
- **Traffic usage.** When `traffic { usage { enabled true; ... } }` is active on Linux, the eBPF TCX plugin exports 5 `ze_traffic_usage_*` gauges covering IPv4 and IPv6 per-port and optional per-IP byte totals. See [Traffic Usage](traffic-usage).
- **Managed fleet metrics.** Experimental and post-release: a hub serving managed clients exports `ze_managed_*` session, fetch, hash-chain, and device-record metrics, and managed clients export `ze_managed_client_*` hash-chain counters. See [Monitoring](monitoring).
- **Containers.** `ze_container_*` gauges and counters for state, restarts, health checks and out-of-memory kills of configured containers. See [Monitoring](monitoring#container-metrics).
- **Host inventory.** `ze_host_*` gauges for memory, CPUs, uptime, ECC, NIC speed and carrier, block device size, and thermal sensors. See [Host inventory](host-inventory).
- **Without BGP.** A config with `telemetry` and no `bgp` block (an OSPF-only router, for example) gets its metrics registry installed before the engine and the plugins start, so a plugin's startup counters land in the same registry the exporter serves.

The exporter is compiled in by default and can be left out with the `ze_telemetry` build tag; such a build rejects the `telemetry {}` block as unknown, but still records every `ze_*` metric internally.

Metric names follow the `ze_{scope}_{subject}_{detail}` convention. Counters usually end in `_total`, though not every one does (the `ze_cos_dynamic_*` counters), and the two `ze_host_ecc_*_total` gauges mirror kernel counters. The plugin authoring side is documented under [Go plugins: Prometheus metrics](go-plugins#prometheus-metrics). The full catalogue of exposed metrics is in [Monitoring](monitoring).

A quick test:

```bash
curl -s http://127.0.0.1:9273/metrics | head -20
```

## Custom path and port

Override the defaults when the standard `/metrics` path or port 9273 conflicts with other services on the host:

```text
telemetry {
    prometheus {
        enabled true;
        path "/ze/metrics";

        server mgmt {
            ip 10.255.0.1;
            port 9274;
        }
    }
}
```

## See also

- [Overview](overview) for the surrounding config model.
- [Monitoring](monitoring) for the full list of exposed metrics.
- [System](system) for listener configuration patterns.

> Adapted from [main/docs/guide/monitoring.md](https://github.com/ze-software/ze/blob/main/docs/guide/monitoring.md).
