> **Pre-Alpha.** This page describes behavior that may change.

The host inventory provides hardware detection, SMART health data for block devices, and a hardware tuning engine. It exposes system hardware state through CLI commands and Prometheus metrics. Detection is read-only (sysfs and procfs): `show host` is served by the daemon when it is reachable and falls back to the same detection in-process when no daemon runs. Output is JSON by default.

## CLI

```
show host                  # Full hardware inventory (JSON)
show host cpu              # CPU details (model, cores, frequency)
show host nic              # Network interface hardware (speed, carrier, firmware)
show host memory           # DIMM layout, ECC status
show host dmi              # DMI/SMBIOS data (vendor, model, serial)
show host thermal          # Temperature sensors
show host storage          # Disk capacity, SMART health, wear level
show host kernel           # Kernel version, loaded modules
show host platform         # Runtime platform type and capability flags (read-only root, systemd, gokrazy, reboot-allowed, FD limits)
show host all              # All sections combined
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

## Source

`internal/component/host/` (detection and tuning), `internal/plugins/host-cmd/` (the `show host` and `set system` commands), `internal/plugins/host/` (the offline fallback).
