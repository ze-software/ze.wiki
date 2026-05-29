> **Pre-Alpha.** This page describes behavior that may change.

Cross-protocol RIB selector. Takes per-protocol best-path selections and picks the winner by admin distance, then hands the result to the FIB programmer.

## Category

Infrastructure.

## Configuration

```text
plugin {
    external sysrib { use sysrib; encoder json; }
}
```

Not bound to peers. `sysrib` sits between `bgp-rib` and `fib-kernel` in the FIB pipeline and subscribes to per-protocol selection events from the bus.

## Behaviour

For each prefix, `sysrib` collects the best path from every source protocol and picks the one with the lowest admin distance. Ze only has BGP as a source today, so admin distance is not particularly interesting in practice.

Admin distances match the values every other routing daemon uses.

| Protocol | Admin distance |
|---|---|
| Static | 10 |
| eBGP | 20 |
| iBGP | 200 |

After admin-distance selection, `sysrib` runs two additional phases before publishing.

**Recursive next-hop resolution.** Next-hops that are not directly connected are resolved by walking the unified Loc-RIB by longest-prefix-match, up to a maximum depth of 8 levels, accumulating the IGP metric along the chain. The resolver tracks the dependents of each next-hop so that when a covering route changes (reachability or metric) every dependent prefix is re-evaluated by cascade. The accumulated metric feeds best-path step 7.

**ECMP grouping.** Protocol routes for a prefix that share the winner's effective priority and metric are collected into one nexthop group rather than emitting separate single-path events. A group holds up to 128 members. FIB backends receive one event per prefix carrying the full set of paths.

The plugin then publishes selection change events for `fib-kernel`, `fib-vpp`, or `fib-p4` to install into the actual forwarding table.

## Commands

| Command | Output |
|---|---|
| `show rib` | Cross-protocol selected routes: `prefix`, `family`, `next-hop`, `protocol`, `priority`, and `ecmp-paths`. |
| `show nexthop-table` | Resolver tracking table: per next-hop `next-hop`, `resolved`, `direct-nh`, `igp-metric`, and `dependents`. |
| `show ecmp-groups` | Active groups: `prefix`, `family`, and a `paths` array of `next-hop` / `weight` / `labels`. |

All return JSON.

## Metrics

Registered via `ConfigureMetrics`.

| Metric | Type | Meaning |
|---|---|---|
| `ze_systemrib_routes_best` | gauge | Current system-wide best-route count. |
| `ze_systemrib_route_changes_total{action}` | counter | Best-path changes emitted, labelled by `action`. |
| `ze_systemrib_events_received_total` | counter | Protocol RIB events received. |

See [plugin metrics](go-plugins#prometheus-metrics).

## Interactions

- Consumes best-path change events from `bgp-rib`.
- Publishes selection events for `fib-kernel` or `fib-p4`.

## Source

`main/internal/plugins/sysrib/`
