> **Pre-Alpha.** This page describes behavior that may change.

Cross-protocol RIB selector. Takes per-protocol best-path selections and picks the winner by admin distance, then hands the result to the FIB programmer.

## Category

Infrastructure.

## Configuration

The plugin registers as `rib` (`bgp-rib` is a different plugin: it stores BGP routes). It can run inside the daemon or as a subprocess; choose one block:

```text
plugin {
    internal system-rib { use rib; }
}
```

```text
plugin {
    external system-rib { run "ze plugin rib"; }
}
```

Not bound to peers. Both placements use the daemon's Loc-RIB for import policy, distance and selection: the plugin consumes the selected routes, resolves next hops and builds FIB output with the same forwarding worker. The same `rib` block, source import chains and `policy` instances apply to either placement, and the commands below answer the same way. At startup and after a distance change, the worker waits for the daemon to acknowledge the complete distance table. A reset stops publication until a fresh selected snapshot completes, process loss withdraws that generation's published output, and a replacement rebuilds current state before it publishes again.

## Behaviour

For each prefix, `sysrib` collects the best path from every source protocol and picks the one with the lowest admin distance. Sources include BGP, OSPF, IS-IS, main-table static routes, and connected interface prefixes.

`rib { distance { ... } }` is the one place every protocol's distance is declared; a BGP-level distance container no longer exists. The defaults apply even with no `rib` block. The Loc-RIB owns the distance: producers stamp none, and the Loc-RIB looks the number up each time it ranks. A commit or reload that changes only a distance therefore re-ranks every route already installed, in every distance table, and the FIB moves to the new winner. Two things override the table for one route: a static route's own `distance` leaf, and a `set distance` from a Loc-RIB import chain (below).

| Leaf | Default |
|---|---|
| `connected` | 0 |
| `static` | 10 |
| `ebgp` | 20 |
| `ospf` | 110 |
| `isis` | 115 |
| `ibgp` | 200 |

```text
rib {
    distance {
        static 250
    }
    fib-withhold [ bgp isis ]
}
```

**Connected prefixes.** An interface address makes its prefix a Loc-RIB path with source `connected`, no next-hop, and the `connected` distance, so it competes for its prefix like any other protocol. The kernel already created the route when the address was assigned, so a connected winner installs nothing; instead Ze withdraws any route it had programmed for a previous winner of that prefix, so one prefix never carries both a Ze route and the kernel's connected route.

**Withholding from the FIB.** `fib-withhold` names protocols whose winning routes Ze does not program. Selection is unchanged: the route still wins its prefix, still appears in `show rib`, and is still offered to redistribution. Ze holds the prefix off the stream every FIB writer reads (kernel, VPP, P4) and releases its next-hop tracking, so `show nexthop-table` stops listing it. Values are the protocol names this build registered; the editor completes them. An empty list withholds nothing.

After admin-distance selection, `sysrib` runs two additional phases before publishing.

**Recursive next-hop resolution.** Next-hops that are not directly connected are resolved by walking the unified Loc-RIB by longest-prefix-match, up to a maximum depth of 8 levels, accumulating the IGP metric along the chain. The resolver tracks the dependents of each next-hop so that when a covering route changes (reachability or metric) every dependent prefix is re-evaluated by cascade. The accumulated metric feeds best-path step 7.

**ECMP grouping.** Protocol routes for a prefix that share the winner's effective priority and metric are collected into one nexthop group rather than emitting separate single-path events. A group holds up to 128 members. FIB backends receive one event per prefix carrying the full set of paths. When the winner's gateway is unreachable and an equal-cost member is promoted, the member carries its own MPLS labels and SRv6 SID, not the winner's.

**On-link next hops.** Paths carry an on-link flag, an outgoing interface and a weight, and `sysrib` keeps them through ECMP grouping and recursive resolution (resolution stops at a discard route). This is how an IGP next hop on another logical subnet reaches the kernel as an on-link gateway.

The plugin then publishes selection change events for `fib-kernel`, `fib-vpp`, or `fib-p4` to install into the actual forwarding table.

**Gateway after its device route.** Each publication is ordered so that a route whose gateway is reachable only through a device route in the same publication goes out after that device route, and families go out in a fixed order. Before, the FIB writer could receive the gateway route first, and Linux refused it with `network is unreachable`. A publication that cannot be ordered is refused and the worker fails with its doctor code.

## Loc-RIB import chains and hidden paths

Every route entering the Loc-RIB can be judged by a filter chain. Each source has its own chain, and one central chain judges routes from every source, BGP included:

| Config | Chain | Routes it judges |
|---|---|---|
| `connected filter import` | source | Connected routes |
| `static filter import` | source | Static routes |
| `ospf filter import` | source | Routes OSPF installs |
| `isis filter import` | source | Routes IS-IS installs |
| `rib filter import` | central | Routes from every source |

A chain is a `filters [ ... ]` list of instances from the top-level `policy { }` root and a mandatory `final accept` or `final reject`. A filter on these chains may match the fields its routes carry (prefix, family, protocol, next-hop, interface, metric, tag, and the IS-IS level or OSPF route type) and may set `distance` and `tag`.

```text
isis {
    filter {
        import {
            filters [ ISIS-IN-PREFIXES ];
            final accept;
        }
    }
}
```

**The protocol's own database is never filtered.** IS-IS and OSPF keep the prefix in their LSDB and keep flooding it. The chain judges the route only as it enters the Loc-RIB.

**A rejected route stays as a hidden path.** A hidden path is never selected and never reaches the FIB; when every path for a prefix is hidden, the prefix has no best path and Ze removes its FIB entry. A reload re-judges every stored path from the values its protocol offered, hidden ones included: relax the filter and the hidden path is installed with no IGP event and no SPF run; tighten it and the path is withdrawn.

`show rib` lists only selected paths. `show rib candidates [prefix <prefix>]` lists every path each protocol offered, hidden ones included, with source, next hop, interface, distance, metric and tag. `selected` marks the chosen path; a hidden path has `hidden` true, `hidden-by` set to `source` or `central`, and `chain` naming the attachment (`isis import`, `rib import`). The chain shown is the one whose verdict the Loc-RIB acted on, so a reload in flight cannot make the answer disagree with what was installed.

**An IGP filter can blackhole transit traffic.** Neighbours keep sending traffic for a prefix you filtered locally. When the hidden prefix is the route a selected next hop resolves through, `show doctor` warns with `doctor-policy-igp-import-hides-nexthop`, naming the chain, the hidden prefix, the next hop and the route. The check reads the running daemon's Loc-RIB, so `ze doctor` before a start does not report it.

## Forwarding action

A route carries a forwarding action beside its next-hop: `unicast`, `blackhole`, `unreachable`, or `prohibit`. The protocol RIB sets it, `sysrib` copies it onto the winning route, and it rides out on every emitted change, a replay included, so the FIB backend programs a discard rather than a next-hop.

The action takes no part in selection. Admin distance, priority and metric decide the winner exactly as before, so a route never wins for being a discard. It IS part of the change test: a prefix that becomes a discard with its next-hop, metric and labels unchanged is still emitted, because the FIB must hear about it.

An unset action means the producer stated nothing, and the backend installs an ordinary unicast route. Today the only producer is the BGP RIB honoring the RFC 7999 BLACKHOLE community for a peer that is configured and authorized for it.

## Commands

| Command | Output |
|---|---|
| `show rib` | Cross-protocol selected routes: `prefix`, `family`, `next-hop`, `protocol`, `priority`, `route-type`, and `ecmp-paths`. |
| `show rib candidates [prefix <prefix>]` | Every path each protocol offered, hidden ones included, with `selected`, `hidden`, `hidden-by` and `chain`. |
| `show nexthop-table` | Resolver tracking table: per next-hop `next-hop`, `resolved`, `direct-nh`, `igp-metric`, and `dependents`. |
| `show ecmp-groups` | Active groups: `prefix`, `family`, and a `paths` array of `next-hop` / `weight` / `labels`. |

All return JSON.

`route-type` names the forwarding action by name (`blackhole`, `unreachable`, `prohibit`), not as the Linux `RTN_` number the wire contract carries. The key is OMITTED for an ordinary route, so finding the discards in a table is a search for the key rather than a read of every value.

## Routing view health

`show doctor` carries the runtime check `rib-routing-view` in both placements. It reports `doctor-rib-routing-view-unavailable` while the view is initializing, reconstructing, stopped or failed, and names the configured instance's restart command, such as `ze request plugin restart system-rib`. Ready means the view and its emitted output are synchronized; it does not confirm that a backend installed the routes in the kernel.

## Metrics

Registered via `ConfigureMetrics`.

| Metric | Type | Meaning |
|---|---|---|
| `ze_systemrib_routes_best` | gauge | Current system-wide best-route count. |
| `ze_systemrib_route_changes_total{action}` | counter | Best-path changes emitted, labelled by `action`. |
| `ze_systemrib_events_received_total` | counter | Protocol RIB events received. |
| `ze_rib_policy_hidden_paths{source}` | gauge | Paths of that source the Loc-RIB holds hidden now. |
| `ze_rib_view_ready` | gauge | 1 once the authoritative view and its output are synchronized. |
| `ze_rib_view_resync_total` | counter | Routing-view reconstructions started after initialization. |
| `ze_rib_view_pending_prefixes` | gauge | Prefixes held for snapshot or forwarding reconciliation. |
| `ze_rib_policy_rejected_total{source,chain}` | counter | Rejections by a Loc-RIB import chain (`chain` is `source` or `central`). A reload counts a stored path again only when its verdict changes. |

See [plugin metrics](go-plugins#prometheus-metrics).

## Interactions

- Consumes the daemon Loc-RIB's selection, which BGP, OSPF, IS-IS, `static` (main table) and `connected` feed through daemon admission.
- Publishes selection events for `fib-kernel` or `fib-p4`.

## Source

`main/internal/component/sysrib/`, with the forwarding-action vocabulary in `main/internal/core/rib/routetype/`.
