> **Pre-Alpha.** This page describes behavior that may change.

Cross-protocol RIB selector. Takes per-protocol best-path selections and picks the winner by admin distance, then hands the result to the FIB programmer.

## Category

Infrastructure.

## Configuration

Ze loads the system RIB when a route producer needs it, so most configurations declare nothing. The plugin registers as `rib` (`bgp-rib` is a different plugin: it stores BGP routes). To name the instance, or to run it in a process of its own, declare one endpoint:

```text
bus {
    endpoint system-rib {
        internal rib;
        process separate;
    }
}
```

Leave out `process separate` to keep it inside the daemon. An `external { run ... }` block does not place this plugin: it starts a foreign program and leaves the configured `rib` where it is.

Not bound to peers. Both placements use the daemon's Loc-RIB for import policy, distance and selection: the plugin consumes the selected routes, resolves next hops and builds FIB output with the same forwarding worker. The same `rib` block, source import chains and `policy` instances apply to either placement, and the commands below answer the same way. At startup and after a distance change, the worker waits for the daemon to acknowledge the complete distance table. A reset stops publication until a fresh selected snapshot completes, process loss withdraws that generation's published output, and a replacement rebuilds current state before it publishes again.

## Behaviour

For each prefix, `sysrib` collects the best path from every source protocol and picks the one with the lowest admin distance. Sources include BGP, OSPF, IS-IS, main-table static routes, and connected interface prefixes.

**One selection per route table.** The Loc-RIB keeps one store per route table, and one prefix is selected separately in each. A next hop resolves in the route's own table, or in the table the next hop names; an SRv6 SID always resolves in the main table. Every change published to a FIB writer names its table, and the main table is 254. BGP looks its next hops up in the main table alone.

`rib { distance { ... } }` is the one place every protocol's distance is declared; a BGP-level distance container no longer exists. The defaults apply even with no `rib` block. The Loc-RIB owns the distance: producers stamp none, and the Loc-RIB looks the number up each time it ranks. A commit or reload that changes only a distance therefore re-ranks every route already installed, in every distance table, and the FIB moves to the new winner. Two things override the table for one route: a static route's own `distance` leaf, and a `set distance` from a Loc-RIB import chain (below).

| Leaf | Default |
|---|---|
| `connected` | 5 |
| `static` | 10 |
| `ebgp` | 20 |
| `rsvp-te` | 100 |
| `ospf` | 110 |
| `isis` | 115 |
| `ibgp` | 200 |

Only `connected` accepts 0.

```text
rib {
    distance {
        static 250
    }
    fib-withhold [ bgp isis ]
}
```

**Connected prefixes.** An interface address makes its prefix a Loc-RIB path with source `connected`, no next-hop, and the `connected` distance, so it competes for its prefix like any other protocol. The kernel already created the route when the address was assigned, so a connected winner installs nothing; instead Ze withdraws any route it had programmed for a previous winner of that prefix, so one prefix never carries both a Ze route and the kernel's connected route.

**Withholding from the FIB.** `fib-withhold` names protocols whose winning routes Ze does not program. Selection is unchanged: the route still wins its prefix, still appears in `show rib`, and is still offered to redistribution. Ze holds the prefix off the stream every FIB writer reads (kernel, VPP, P4) and releases its next-hop tracking, so `show rib nexthop` stops listing it. Values are the protocol names this build registered; the editor completes them. An empty list withholds nothing.

After admin-distance selection, `sysrib` runs two additional phases before publishing.

**Recursive next-hop resolution.** Next-hops that are not directly connected are resolved by walking the unified Loc-RIB by longest-prefix-match, up to a maximum depth of 8 levels, accumulating the IGP metric along the chain. The resolver tracks the dependents of each next-hop so that when a covering route changes (reachability or metric) every dependent prefix is re-evaluated by cascade. The accumulated metric feeds best-path step 7.

**ECMP grouping.** Protocol routes for a prefix that share the winner's effective priority and metric are collected into one nexthop group rather than emitting separate single-path events. A group holds up to 128 members. FIB backends receive one event per prefix carrying the full set of paths. When the winner's gateway is unreachable and an equal-cost member is promoted, the member carries its own MPLS labels and SRv6 SID, not the winner's.

**On-link next hops.** Paths carry an on-link flag, an outgoing interface and a weight, and `sysrib` keeps them through ECMP grouping and recursive resolution (resolution stops at a discard route). This is how an IGP next hop on another logical subnet reaches the kernel as an on-link gateway.

The plugin then publishes selection change events for the FIB writer (`fib-kernel`, `fib-vpp`, `fib-p4` or `fib-dummy`). VPP works but is not supported in the first release.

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

A chain is a `filters [ ... ]` list and a mandatory `final accept` or `final deny`. The list names `statement` and `family-filter` instances from the top-level `policy { }` root. A pure match list, such as a `prefix-list`, does not go in `filters`: a `statement` rule names it under `when`. A rule may match the fields the routes carry (prefix, family, protocol, next-hop, interface, metric, tag, and the IS-IS level or OSPF route type) and may set `distance` and `tag`. `accept` ends the chain at once; `continue` hands the route to the next filter.

This chain accepts one prefix from IS-IS and denies the rest:

```text
policy {
    prefix-list ISIS-IN {
        entry allowed { prefix 10.0.0.0/24; }
    }
    statement ISIS-IN-PREFIXES {
        rule allow-listed {
            when { prefix-list ISIS-IN; }
            action accept;
        }
        default continue;
    }
}

isis {
    filter {
        import {
            filters [ ISIS-IN-PREFIXES ];
            final deny;
        }
    }
}
```

**The protocol's own database is never filtered.** IS-IS and OSPF keep the prefix in their LSDB and keep flooding it. The chain judges the route only as it enters the Loc-RIB.

**A rejected route stays as a hidden path.** A hidden path is never selected and never reaches the FIB; when every path for a prefix is hidden, the prefix has no best path and Ze removes its FIB entry. A reload re-judges every stored path from the values its protocol offered, hidden ones included: relax the filter and the hidden path is installed with no IGP event and no SPF run; tighten it and the path is withdrawn.

`show rib` lists every path each protocol offered, hidden ones included: `selected` marks the chosen path, and a hidden path has `hidden` true and a `hidden-reason`, with `hidden-by` under `attributes`. `show rib | best` keeps the selected rows and `show rib | hidden` the hidden ones. The verdict shown is the one the Loc-RIB acted on, so a reload in flight cannot make the answer disagree with what was installed.

**An IGP filter can blackhole transit traffic.** Neighbours keep sending traffic for a prefix you filtered locally. When the hidden prefix is the route a selected next hop resolves through, `show doctor` warns with `doctor-policy-igp-import-hides-nexthop`, naming the chain, the hidden prefix, the next hop and the route. The check reads the running daemon's Loc-RIB, so `ze doctor` before a start does not report it.

## Forwarding action

A route carries a forwarding action beside its next-hop: `unicast`, `blackhole`, `unreachable`, or `prohibit`. The protocol RIB sets it, `sysrib` copies it onto the winning route, and it rides out on every emitted change, a replay included, so the FIB backend programs a discard rather than a next-hop.

The action takes no part in selection. Admin distance, priority and metric decide the winner exactly as before, so a route never wins for being a discard. It IS part of the change test: a prefix that becomes a discard with its next-hop, metric and labels unchanged is still emitted, because the FIB must hear about it.

An unset action means the producer stated nothing, and the backend installs an ordinary unicast route. Today the only producer is the BGP RIB honoring the RFC 7999 BLACKHOLE community for a peer that is configured and authorized for it.

## Commands

| Command | Output |
|---|---|
| `show rib` | Every path every protocol offered in the main table, one row per path and per equal-cost next hop. |
| `show rib <word>` | The same, narrowed: an address runs the longest match, a prefix the exact match, and `bgp`, `ospf`, `isis`, `static`, `connected` or `bmp` that protocol's routes. |
| `show rib \| best`, `\| hidden`, `\| ecmp` | The selected rows, the hidden rows, and the selected rows of equal-cost groups. |
| `show rib \| limit table <name>`, `\| limit table-id <n>` | The rows of another route table, by name or by kernel number (254 is main). |
| `show rib \| totals`, `\| histogram` | Counts by protocol and family, and prefixes by prefix length. |
| `show rib nexthop` | The next hops the resolver tracks: `next-hop`, `table-id`, `resolved`, `direct-next-hop`, `igp-metric`, and `dependents`, each with its `prefix` and `table-id`. |
| `show rib rpf family <family> address <address>` | The selected route a reverse-path check of the address uses. |

`show rib candidates`, `show nexthop-table` and `show ecmp-groups` are gone: use `show rib`, `show rib nexthop` and `show rib | ecmp`.

`show rib` answers `{"routes": [...], "routes-total", "prefixes-total", "routes-selected", "other-tables-total"}`. `other-tables-total` counts the rows held in other tables, which the answer leaves out. Every row has the same core keys, whatever the protocol: `prefix`, `family`, `protocol`, `selected`, `next-hop`, `interface`, `distance`, `metric`, `age`, `table`, `route-type`, `hidden`, `hidden-reason`, `ecmp-paths`. A key that does not apply is null. `ecmp-paths` is the number of members in the row's equal-cost group. Anything else sits under `attributes`.

`route-type` is the OSPF path type. The forwarding action is `forwarding-action` under `attributes`, by name (`blackhole`, `unreachable`, `prohibit`) and not as the Linux `RTN_` number the wire contract carries.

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
- Publishes selection events for the FIB writer.

## See also

- [FIB](fib) for the whole pipeline and the FIB writers.
- [Route policy](route-policy) for statements and match lists.
- [bgp-rib](bgp-rib) for BGP best-path selection.

## Source

`main/internal/component/sysrib/`, with the forwarding-action vocabulary in `main/internal/core/rib/routetype/`.

> Adapted from [main/docs/guide/route-policy.md](https://github.com/ze-software/ze/blob/main/docs/guide/route-policy.md) and [main/docs/guide/command-reference.md](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md).
