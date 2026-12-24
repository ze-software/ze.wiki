> **Pre-Alpha.** This page describes behavior that may change.

> **Experimental.** `fib-dummy` is an experimental FIB backend that holds selected system RIB routes in memory and writes them to no forwarding table.

`fib { dummy { } }` loads the `fib-dummy` plugin. Use it on a control-plane-only node (such as a route reflector or route server) where selected routes should not enter the kernel or VPP forwarding table, or when benchmarking the route path without forwarding-plane programming cost.

## Configuration

The `fib dummy` container carries no leaves:

```text
fib {
    dummy { }
}
```

The plugin registers `ProgramsFIB` and `NoDataPlaneChoice` with no `DataPlane`. Because `fib dummy` is an explicit operator choice to program no forwarding table, Ze adds no data-plane writer beside it.

### Compatibility rules

- Accepted under both `interface backend kernel` and `interface backend vpp`.
- Refused at commit, reload, startup, and `ze config validate` beside any other `ProgramsFIB` plugin (`fib kernel`, `fib vpp`, `fib p4`, a FIB `bus` endpoint, or `--plugin`), reported under `doctor-dataplane-mismatch`.
- Registers no `PreservesForwardingState` callback, so BGP Graceful Restart leaves its Forwarding State bit clear.

### Choosing between `fib dummy` and `rib fib-withhold`

- Use `fib dummy` when no protocol should program routes into the kernel or VPP forwarding table.
- Use `rib { fib-withhold [ bgp ]; }` when some protocols (for example OSPF or static routes) must still program the forwarding table while BGP routes stay out of it.

### Switching a running node from `fib kernel`

`fib-kernel` defaults to `flush-on-stop false`, so stopping it leaves its routes in the Linux kernel. To replace `fib kernel` with `fib dummy` on a running router and clear Ze-installed kernel routes without restarting the daemon:

1. Commit `fib { kernel { flush-on-stop true; } }` so the running `fib-kernel` plugin removes its owned routes on stop.
2. Replace `fib kernel` with `fib dummy` (or add `fib dummy` when Ze loaded `fib-kernel` automatically) and commit.

If routes from an earlier `fib-kernel` run remain in the kernel, clear them with `ip route flush proto 250 table all` and `ip -6 route flush proto 250 table all`.

## Runtime behavior and scope boundary

`fib-dummy` subscribes to `(system-rib, best-change)` and requests a system RIB replay at startup. It stores each selected route in memory keyed by `(table, prefix)`, counts installs, replaces, removals, and invalid changes, and writes nothing to any forwarding table.

This contract covers routes selected by `sysrib` only. Features that write forwarding state through their own paths stay untouched:

- Named-table static routes
- Policy routing (`policy route`)
- The IPsec tunnel-source guard
- Interface addresses and their connected routes

## MPLS label refusal

`fib-dummy` subscribes to `(mpls-fib, entry)` and requests a targeted label replay at startup. It refuses every addressed label batch so LDP, RSVP-TE, OSPF Segment Routing, and BGP EPE never advertise labels that no data plane forwards. Each label source reports that refusal under `doctor-fib-mpls-no-writer`, and `fib-dummy` increments `ze_fibdummy_label_entries_refused_total`.

## Commands

| Command | Output |
|---------|--------|
| `show fib dummy` | Table of routes held in memory with columns `table`, `prefix`, `protocol`, `route-type`, `next-hop`, `interface`, `paths`, and `programmed` (always `no`). |
| `show fib dummy \| counters` | Document with `forwarding` (always `none`), `routes-held`, `installs`, `replaces`, `removals`, `invalid-changes`, `label-entries-refused`, and `since`. |

Both commands support generic output pipes such as `| json` and `| count`.

## Prometheus metrics

| Metric | Type | Description |
|--------|------|-------------|
| `ze_fibdummy_routes_held` | gauge | Current number of system RIB routes held in memory and written nowhere. |
| `ze_fibdummy_route_installs_total` | counter | Route install changes received since startup. |
| `ze_fibdummy_route_replaces_total` | counter | Route replace changes received since startup. |
| `ze_fibdummy_route_removals_total` | counter | Route removal changes received since startup. |
| `ze_fibdummy_label_entries_refused_total` | counter | MPLS label entries refused since startup. |

## Doctor diagnostics

| Code | Severity | Meaning |
|------|----------|---------|
| `doctor-fib-dummy-holds-routes` | warning or info | `fib-dummy` is active and holds routes in memory without forwarding them. Reported as a warning when any `NeedsDataPlane` producer is selected, and as info otherwise. |
| `doctor-fib-dummy-invalid-change` | warning | Raised once at runtime when `fib-dummy` receives a `system-rib` best-change entry with an invalid prefix. Inspect with `ze show fib dummy '\|' counters`. |
| `doctor-fib-mpls-no-writer` | warning or error | Reported by MPLS label producers (LDP, RSVP-TE, OSPF Segment Routing, BGP EPE) when `fib-dummy` refuses their label batches. |

## See also

- [FIB](fib) for the full FIB pipeline and writer selection rules.
- [Features by Data Plane](dataplane-features) for FIB writer compatibility across `kernel` and `vpp`.
- [fib-kernel](fib-kernel) for the Linux kernel FIB writer.
- [Static Routes](static-routes) for main-table versus named-table route programming.

> Adapted from [main/features/fib-dummy.md](https://github.com/ze-software/ze/blob/main/features/fib-dummy.md).
