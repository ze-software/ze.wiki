> **Pre-Alpha.** This page describes behavior that may change.

The host inventory provides hardware detection, SMART health data for block devices, and a hardware tuning engine. It exposes system hardware state through CLI commands and Prometheus metrics. Detection is read-only (sysfs and procfs): `show host` is served by the daemon when it is reachable and falls back to the same detection in-process when no daemon runs. Output follows `environment cli format default`, whose registered value is `text`. Append `| json` for JSON output.

## CLI

```
show host                  # Full hardware inventory
show host cpu              # CPU details (model, cores, frequency)
show host nic              # Network interface hardware (speed, carrier, firmware)
show host memory           # DIMM layout, ECC status
show host dmi              # DMI/SMBIOS data (vendor, model, serial)
show host thermal          # Temperature sensors
show host storage          # Disk capacity, SMART health, wear level
show host kernel           # Kernel version, loaded modules
show host platform         # Runtime platform type and capability flags (read-only root, systemd, gokrazy, reboot-allowed, FD limits)
show host all              # All inventory sections combined (excludes trend)
show host trend            # Host resource trend rules (daemon-only, experimental)
show system kernel-log [level <level>] [count <n>]   # Kernel log from /dev/kmsg (default: every level, 50 messages)
set system file-descriptors limit <n|max>             # Raise the daemon's file descriptor limit
```

## Prometheus metrics

When the telemetry Prometheus exporter starts, Ze registers the host gauges, collects them, and refreshes them every 30 seconds from a detection cache that lives 60 seconds, so a value can be up to a minute old:

| Metric | Labels | Description |
|---|---|---|
| `ze_host_memory_total_bytes` | | Total physical memory |
| `ze_host_memory_available_bytes` | | Available physical memory |
| `ze_host_cpu_logical_count` | | Logical CPUs |
| `ze_host_cpu_physical_cores` | | Physical CPU cores |
| `ze_host_uptime_seconds` | | Host uptime |
| `ze_host_ecc_correctable_errors_total` | | ECC correctable errors (a gauge mirroring the kernel counter) |
| `ze_host_ecc_uncorrectable_errors_total` | | ECC uncorrectable errors (same) |
| `ze_host_nic_link_speed_mbps` | `name` | NIC link speed |
| `ze_host_nic_carrier` | `name` | Carrier state, 1 up and 0 down |
| `ze_host_storage_size_bytes` | `name` | Block device size |
| `ze_host_thermal_temp_mc` | `name`, `device` | Sensor reading in millicelsius |

SMART health and NIC firmware are reported by `show host storage` and `show host nic`, not as metrics.

## Hardware tuning

`system { tuning { } }` holds the desired hardware state. Ze applies it at startup and again on config reload. Tuning is best effort: a failure is logged as a warning and never blocks startup.

```
system {
    tuning {
        cpu {
            governor performance;     # performance, powersave, ondemand, conservative, schedutil
        }
        irq-affinity eth0 {
            cpus 0,2,4-7;             # pin the NIC's IRQs to these CPUs
        }
        ethtool eth0 {
            ring {
                rx 4096;
                tx 4096;
            }
        }
    }
}
```

An unset leaf leaves that setting untouched. Kernel parameters are not part of tuning; they belong to [sysctl](sysctl).

## Host resource trends

> **Experimental.** Host resource trend monitoring is an experimental feature.

The daemon runs a built-in host resource trend monitor automatically at startup with no configuration required. It starts whether or not `telemetry` or `bgp` is configured, and config reloads preserve its in-memory history.

### Inspecting trends

Run `show host trend` to view every rule with its state, observed duration, current level and limit, measured growth, projected exhaustion time, and active warning. Fields the rule does not have yet are omitted rather than shown as zero.

`show host trend` is not part of `show host all`, and it is daemon-only. When no daemon is reachable, the offline fallback refuses the command, explains why the daemon did not answer, and prints the matching fix. When the daemon runs without an active trend monitor, the command refuses and prints the daemon restart remedy.

### Built-in `kernel-memory` rule

The first version ships one built-in rule named `kernel-memory`:

- **Counters:** watches unreclaimable kernel memory (`SUnreclaim` from `/proc/meminfo`) against a limit of `SUnreclaim + MemAvailable`.
- **Sampling and history:** samples every 60 seconds into 168 hourly buckets (7 days of history), tracking each hour's floor.
- **Trigger:** checks whether the hourly floor rose for 6 consecutive hours by at least 1% of `MemTotal`, on a trajectory that reaches the limit within 7 days.
- **Hysteresis:** confirms after 3 consecutive holding judgments and clears after 3 consecutive quiet judgments.

### Rule states

Each rule reports one of six states:

| State | Meaning |
|---|---|
| `not-present` | The resource does not exist on this host. |
| `warming-up` | Too few consecutive hourly buckets exist to judge a trend. |
| `quiet` | Enough history exists and no exhaustion trend is active. |
| `confirming` | A growth trend met the threshold and is counting toward confirmation. |
| `active` | A confirmed warning is standing on the report bus (including while counting down to clear). |
| `unreadable` | The latest sample failed to read its kernel source file. |

### Warnings and doctor checks

When a rule confirms, Ze raises a warning on the report bus (`show warnings`, source `host`, fix `show host trend`). Two runtime `show doctor` checks (`host-trend-monitor` and `host-trend-kernel-memory`) surface three diagnostic codes:

- `doctor-host-trend-not-running`: the trend monitor is not running in the daemon.
- `doctor-host-trend-unreadable`: a rule could not read its `/proc` source file.
- `doctor-host-kernel-memory-growth`: the `kernel-memory` rule has a confirmed growth warning.

### Current scope gaps

File descriptor, conntrack, and disk rules, kernel slab cache names, fill-pattern classification, history persistence across daemon restarts, a dedicated `host-trend` health row, and `ze_host_trend_*` Prometheus metrics are not yet implemented.

## Source

`internal/component/host/` (detection and tuning), `internal/component/host/trend/` (trend monitor and `kernel-memory` rule), `internal/plugins/host-cmd/` (the `show host` and `set system` commands), `internal/plugins/host/` (the offline fallback).
