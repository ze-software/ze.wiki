> **Pre-Alpha.** This page describes behavior that may change.

Ze programs per-interface queueing disciplines, classes, and filters from a single `traffic { control { } }` YANG section. The same config is consumed by two backends; the operator chooses one via the `backend` leaf.

## Backends

| Backend | Platform | Default | Mechanism |
|---------|----------|---------|-----------|
| `kernel` | Linux | yes | vishvananda/netlink traffic-control calls (HTB, HFSC, FQ, TBF, netem, ...) |
| `vpp` | Linux with VPP | no | GoVPP binary API (policers, QoS egress maps) |

The first release supports the `kernel` data plane. The `vpp` backend works, but it is post-release and is not supported in the first release.

`traffic control backend` must match `interface backend` whenever a `traffic control` block is configured or `backend` is set explicitly. Under `interface backend vpp`, leaving `traffic control backend` at `kernel` is refused at `ze config validate`, commit, reload, and daemon start, with `set traffic control backend vpp` as the fix. Under `interface backend kernel`, setting `traffic control backend vpp` is refused with `set traffic control backend kernel` or `set interface backend vpp` as the fix. `ze doctor` reports these mismatches under `doctor-dataplane-mismatch`.

`backend vpp` needs the VPP component, which only a build with the `ze_vpp` tag carries. Selecting it starts that component with the traffic plugin. In a build without `ze_vpp`, `ze config validate`, a commit, and daemon boot all refuse the config before anything is applied, and the error names the build tag or tells you to remove `traffic control backend vpp`.

## Configuration

```
traffic {
    control {
        backend kernel;
        interface eth0 {
            qdisc {
                type htb;
                class fast {
                    rate 10mbit;
                    ceil 20mbit;
                }
            }
        }
    }
}
```

A rate is a whole number followed by a unit: `bit`, `kbit`, `mbit`, `gbit`, `bps`, `kbps`, `mbps` or `gbps`. A value too large to count in bits per second is refused rather than wrapping round to a smaller rate. The same check applies to rates received from RADIUS.

An interface entry with no `qdisc` block attaches no root discipline. Once a `qdisc` block is present its `type` is required. `default-class` names the class that takes the traffic no filter classifies; it is a leafref to the qdisc's classes, so a name that is not configured is refused at validate and commit, naming the classes that exist (it used to be accepted and ignored).

### TBF root rate

TBF is classless on Linux, so its rate belongs to the root qdisc:

```
traffic {
    control {
        backend kernel;
        interface eth0 {
            qdisc {
                type tbf;
                rate 10mbit;
            }
        }
    }
}
```

For `backend kernel`, a TBF root requires `rate` and refuses `class` and `default-class`. A root `rate` on another qdisc type is refused. HTB keeps its class `rate` and `ceil`. Rates are bits per second in config and readback. The backend divides by eight for the kernel, and TBF, HTB, and the ingress policer refuse zero and fractional-byte rates rather than truncate. TBF's queue limit is one second of traffic in bytes and its burst is 125 ms, each with a 2048-byte minimum. A rate above 34,359,738,360 bit/s, or a burst that does not fit the scheduler's 32-bit tick field, is refused at verify and again before a dynamic subscriber apply. `show traffic control` reports the TBF root as `rate-bps`. The VPP backend refuses the root `rate` leaf.

The kernel backend attaches exactly one root qdisc per link, at handle `1:0`, and hangs
every class off it as `1:<minor>`. The major is an invariant of the backend, not a
choice: a qdisc tree under any other major is one this backend cannot reconcile.

## The kernel backend and the existing root qdisc

Ze snapshots the interface's original root qdisc before installing its own, so the interface can be restored exactly. A qdisc the backend cannot reproduce is refused rather than approximated, and the commit fails naming it.

`noqueue` is accepted, and matters: it is the default root on every virtual interface (veth, dummy, bridge, anything the kernel gives no real queue), so it is the state a QoS config is most often applied *from*, not a corner case. It is exactly restorable despite carrying no reconstructable parameters, because it is the absence of a discipline: restore deletes whatever root Ze installed rather than replacing it, which returns the interface to `noqueue`.

Other generic qdiscs (`mq`, `clsact`, and so on) stay rejected, because those do carry state this backend cannot reproduce.

`clsact` and `ingress` are not in the `qdisc-type` enumeration on any backend. Neither is a root discipline, and the ingress hook belongs to port mirroring and flow sampling. A config naming either type is refused at validation, though Ze still names both when it reads back an interface that already carries one.

## Filter priorities

The kernel keeps exactly one filter instance per (parent, priority) pair, and that instance carries a single link-layer protocol. Ze therefore allocates a distinct priority per protocol: the IPv4 (`ETH_P_IP`) and IPv6 (`ETH_P_IPV6`) halves of a DSCP or protocol match no longer share one priority, and neither does a mark filter (`ETH_P_ALL`). With a shared priority the kernel accepted the first filter and refused the second outright.

## Live qdisc and class statistics

Ze reads live queueing discipline and per-class statistics from the Linux kernel over netlink (`RTM_GETQDISC` and `RTM_GETTCLASS`):

```bash
ze show traffic control                             # Summary across all interfaces
ze show traffic control | limit name eth0 | json    # Root and per-class counters for eth0
ze traffic control show interface eth0              # Offline human-readable QoS and stats view
```

Each view reports live Linux netlink counters (`bytes`, `packets`, `qlen`, `backlog`, `drops`, `overlimits`, and `requeues`), real kernel qdisc kinds (`noqueue`, `pfifo_fast`, `mq`, `htb`, and others), handles, and configured Ze class names. Unmanaged classes fall back to their kernel handle (such as `1:1`).

On Linux, readback works on unshaped routers even without `traffic { control { } }` or `interface { }` configuration. The `kernel` backend registers a read-only reader at startup, so `show traffic control` reports every Linux interface with its real qdisc kind and live counters. Under `backend vpp`, `show traffic control` keeps configured qdisc types and class names and omits queue statistics.

## Prometheus metrics

Whenever `telemetry { prometheus { enabled true; } }` is active on Linux, a 1-second push collector exports live kernel qdisc and class statistics. This collector runs independently of `netdata.enabled` and requires no `traffic { control { } }` block.

It exports 14 `GaugeVec` series:

- 7 qdisc series with labels `interface`, `qdisc`, and `handle`:
  `ze_traffic_qdisc_bytes_total`, `ze_traffic_qdisc_packets_total`, `ze_traffic_qdisc_qlen`, `ze_traffic_qdisc_backlog_bytes`, `ze_traffic_qdisc_drops_total`, `ze_traffic_qdisc_overlimits_total`, and `ze_traffic_qdisc_requeues_total`.
- 7 class series with labels `interface`, `qdisc`, `class`, and `handle`:
  `ze_traffic_class_bytes_total`, `ze_traffic_class_packets_total`, `ze_traffic_class_qlen`, `ze_traffic_class_backlog_bytes`, `ze_traffic_class_drops_total`, `ze_traffic_class_overlimits_total`, and `ze_traffic_class_requeues_total`.

Cumulative kernel counters use `GaugeVec` because Linux traffic control counters reset on qdisc replacement and wrap at 32 bits. Stale label tuples are removed automatically when interfaces, qdiscs, or classes disappear. Read errors raise `doctor-traffic-qdisc-metrics-read-failed`. Under VPP, Ze omits these series instead of publishing fake zeros.

## VPP backend compatibility

VPP works, but it is post-release and is not supported in the first release. The first release supports the `kernel` data plane.

The VPP backend rejects qdisc and filter types that cannot be represented faithfully in VPP. Rejection fires at commit with a descriptive error. See [Features by Data Plane](dataplane-features) for the other subsystems.

| qdisc type | vpp | Notes |
|-----------|-----|-------|
| `htb` with exactly 1 class | accepted | One policer: CIR = Rate kbps, EIR = Ceil kbps (2R3C RFC 2698). The one class may be unfiltered: that is the interface-wide rate limit. |
| `tbf` with exactly 1 class | accepted | One policer: CIR = EIR = Rate kbps (1R2C). |
| `htb` / `tbf` with more than 1 class | accepted when every class carries a `protocol` or `dscp` steering filter | Each class steers its own traffic to its own policer. Two classes may not carry the same filter type and value. |
| `htb` / `tbf` with more than 1 class, any class unfiltered | rejected | Two unfiltered classes stack in series on the egress arc: the effective rate becomes the smallest of them. |
| `htb` / `tbf` with 0 classes | rejected | No class policer rate to program. A root `rate` is kernel-only and is refused, not ignored. |
| `prio` | rejected | Class-index to DSCP-value mapping needs explicit design. |
| `hfsc`, `fq`, `sfq`, `fq_codel`, `netem` | rejected | No VPP equivalent. |

| filter type | vpp | Notes |
|------------|-----|-------|
| `protocol` | accepted | Per-family classify tables bound to `policer-classify`. Values 0-255. |
| `dscp` | accepted | Same pipeline, matching the DiffServ Code Point. Values 0-63. This polices DSCP-matched traffic; it is not a QoS remark. |
| `mark` | rejected | VPP's classifier matches packet-header bytes, not Linux SKB metadata. |

## Operational notes

- **VPP must be running when traffic-control config applies.** If VPP is not reachable, `Apply` waits up to 5 seconds and then fails the commit with `vpp not connected after 5s`.
- **Every VPP binary-API round-trip is bounded once connected.** The `ze.traffic.vpp.reply-timeout` environment variable sets the reply deadline for each call the backend makes into VPP, separate from the 5-second initial connect wait above. It defaults to 10s and clamps to 1s..60s; a wedged VPP fails the apply instead of blocking the backend for the life of the process.
- **Rates round up.** Ze uses bps internally; VPP uses kbps.
- **Interface must exist in VPP.** Unknown interface names fail the apply.

## See also

- [Traffic Usage](traffic-usage) for eBPF TCX byte accounting.
- [Firewall](firewall) for stateful packet filtering.
- [VPP](vpp) for the VPP data plane story.
- [In-tree traffic control guide](https://github.com/ze-software/ze/blob/main/docs/guide/traffic-control.md) for the full reference.

> Adapted from [main/docs/guide/traffic-control.md](https://github.com/ze-software/ze/blob/main/docs/guide/traffic-control.md).
