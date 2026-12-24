> **Pre-Alpha.** This page describes behavior that may change.

The FIB pipeline in Ze takes BGP best-path output and programs the forwarding table. The pipeline is three plugins in a line: `bgp-rib` does per-protocol best-path tracking, `sysrib` (with unified Loc-RIB) does cross-protocol admin-distance selection, and a FIB backend programs the forwarding plane. Three FIB backends are available: `fib-kernel` programs the Linux kernel via netlink, `fib-vpp` programs VPP's FIB via the GoVPP binary API (it works but is not supported in the first release, and is built behind `ze_vpp`), and `fib-dummy` holds selected routes in memory without programming any forwarding table (see [fib-dummy](fib-dummy)). `fib-kernel` and `fib-vpp` can run side by side under `interface backend vpp`.

This page covers the operational and configuration side. The deep architecture lives in [route-selection](https://github.com/ze-software/ze/blob/main/docs/architecture/route-selection.md) in the main repo.

## The three plugins

**`bgp-rib`.** The BGP RIB plugin runs best-path selection per prefix per family. When the best-path changes, it publishes a change event that the downstream plugins consume. This is also the plugin responsible for the BGP half of Graceful Restart: holding stale routes during a session restart, clearing them when EOR arrives.

**`sysrib`.** The system RIB is a cross-protocol selector. For a given prefix, it receives best-path changes from every source (BGP, OSPF, IS-IS, main-table static routes and connected interface prefixes) and picks the winner by admin distance. Selection itself happens once, in the daemon's Loc-RIB, and the system RIB plugin (registered as `rib`) consumes that selection, resolves next hops and publishes the forwarding changes. See [sysrib](sysrib) for placement, connected-prefix handling and `fib-withhold`.

**`fib-kernel`.** The kernel programmer. It consumes sysrib selections and installs, updates, or withdraws routes in the kernel forwarding table via netlink. Routes are tagged with protocol `RTPROT_ZE=250` so Ze's routes are distinguishable from static routes, DHCP routes, and other daemons' routes.

## A minimal FIB setup

```text
bgp {
    router-id 10.0.0.100;
    peer upstream {
        connection {
            remote { ip 10.0.0.1; }
            local  { ip 10.0.0.100; }
        }
        session {
            asn { local 65000; remote 65001; }
            family { ipv4/unicast { prefix { maximum 1000000; } } }
        }
        filter {
            import { final accept; }
        }
    }
}
```

The `filter { import { final accept; } }` block matters: `upstream` is an eBGP peer, and with no import policy Ze accepts no routes from an eBGP peer (RFC 8212), so nothing would reach the RIB or the kernel.

`fib-kernel`, `sysrib`, and `bgp-rib` are internal plugins loaded automatically, and none of them needs a declaration or a per-peer setting. With no `fib { ... }` block, Ze loads the FIB writer for the data plane `interface { backend }` selects: `fib-kernel` for `kernel` (the default) and `fib-vpp` for `vpp`. Write `fib { kernel { } }`, `fib { vpp { } }`, or `fib { dummy { } }` to set that plugin's leaves or choose another writer; your block always wins.

Data-plane writer rules are enforced across `ze config validate`, commits, live reloads, startup, and `ze doctor` (`doctor-dataplane-mismatch`):

- `fib vpp` is refused under `interface backend kernel`.
- `fib kernel` alone is refused under `interface backend vpp` (fix: add `fib vpp`). Writing both `fib kernel` and `fib vpp` under `interface backend vpp` is accepted so Linux keeps host routes beside VPP's forwarding table.
- `fib dummy` is accepted under `kernel` or `vpp`, and is refused beside any other FIB plugin (`fib kernel`, `fib vpp`, `fib p4`, a FIB bus endpoint, or `--plugin`). See [Features by Data Plane](dataplane-features).

Live reloads add, stop, and swap FIB plugins without restarting the daemon. Adding an explicit `fib` block starts that writer and stops any displaced writer. Removing the last explicit `fib` block falls back to the data-plane writer while route producers remain active, or stops the FIB writer when no route producer remains. Because `fib-kernel` defaults to `flush-on-stop false`, commit `fib { kernel { flush-on-stop true; } }` before swapping away from `fib kernel` if you want Ze to flush its kernel routes on stop.

The `connected` plugin automatically pulls the `interface` component ahead of itself so the address monitor and replay handler are active before `connected` requests the initial address inventory.

## Route tables

The system RIB selects one route per prefix in each route table, and every change it publishes names the table. The main table is 254. A FIB writer owns a route by its prefix and its table together, so the same prefix in two tables is two routes, and withdrawing one leaves the other. A writer refuses a change that names no table.

`show rib` lists the main table and counts the rest in `other-tables-total`; `| limit table <name>` or `| limit table-id <n>` shows another one. BGP looks its next hops up in the main table alone. Static routes written in a named table are programmed by the static plugin itself: see [static routes](static-routes).

## Best-path selection

Ze's best-path implementation follows RFC 4271 Section 9.1.2, with the RFC 4456 and RFC 9494 additions. Routes are removed from consideration in criterion order; the first difference decides.

| Step | Reason tag | Comparison | Notes |
|---|---|---|---|
| 1 | `stale-deprioritized` | Stale route loses to a fresh route. | GR/LLGR stale level, threshold 2 (RFC 9494). A route received carrying LLGR_STALE from a neighbour Ze sent the LLGR capability to enters at the threshold. |
| 2 | `lost-local-pref` | Highest LOCAL_PREF wins. | Default 100 if absent. |
| 3 | `lost-as-path-length` | Shortest AS_PATH wins. | AS_SET counts as 1. |
| 4 | `lost-origin` | Lowest ORIGIN wins. | IGP (0), EGP (1), INCOMPLETE (2). |
| 5 | `lost-med` | Lowest MED wins. | Same neighbour AS only (below). A route with no MED counts as 0. |
| 6 | `lost-ebgp-over-ibgp` | eBGP over iBGP. | eBGP = peer ASN different from local ASN. |
| 7 | `lost-igp-cost` | Lowest resolved interior distance to the next hop. | Recursive BGP hops contribute received AIGP (RFC 7311), not MED. An unresolved next hop ranks last, distinct from a zero cost. |
| 8 | `lost-router-id` | Lowest router-id or ORIGINATOR_ID wins. | Numeric IP comparison (RFC 4271 / 4456). |
| 9 | `lost-cluster-list-length` | Shortest CLUSTER_LIST wins. | RFC 4456 Section 9; an absent attribute counts zero. |
| 10 | `lost-peer-address` | Lowest peer address wins. | Numeric IP comparison. |
| 11 | `lost-path-id` | Lowest received ADD-PATH path identifier wins. | Final tiebreak. Not RFC text (RFC 7911 gives the identifier no rank): it orders two paths of one session that tie on every step above, so the result never depends on storage order. |

Step 1 runs before the rest so stale routes always lose to fresh routes, except when every candidate is stale.

**MED is a whole-set step.** Before the later tie-breaks, MED removes each route whose MED exceeds another surviving route's MED from the same neighbouring AS, so the result does not depend on the order routes arrived in. The neighbour AS is the leftmost AS of the AS_PATH. An iBGP route with an empty AS_PATH, or one led by an AS_SET, takes the local AS, so two such routes compare MED. An eBGP route with no leftmost AS compares no MED. Only MED survivors can become multipath siblings.

**ADD-PATH paths compete in one election.** Under ADD-PATH (RFC 7911) every path a session holds for a prefix is a candidate of the one selection for that prefix, so the RIB elects one best per prefix across every peer and every path, and the best change names the winning path by its path id.

**Selection reruns without an UPDATE.** The RIB subscribes to Loc-RIB changes and reruns selection over the retained routes after each change, so a change of interior cost alone moves the best path. A config reload that changes a selection rule (`maximum-paths`, `relax-as-path`, the blackhole honoring rules) reselects in the commit's apply phase, and a rollback reselects again. A re-announcement that changes only an attribute (a COMMUNITY, a LOCAL_PREF) publishes a best change, so BMP's Loc-RIB follows it.

A route that loses gets tagged with the step that eliminated it (`lost-local-pref`, `lost-as-path-length`, ...) so the operator can see why it was not selected: `show rib bgp | best | reason`.

## Recursive next-hop resolution

After admin-distance selection, `sysrib` resolves next-hops that are not directly connected. It walks the unified Loc-RIB by longest-prefix-match, up to a maximum depth of 8 levels, accumulating the IGP metric along the chain. A next hop resolves in the route's own table, or in the table the next hop names. The resolver tracks the dependents of each next-hop, so when a covering route changes (reachability or metric) every dependent prefix is re-evaluated by cascade. The accumulated IGP metric feeds best-path step 7.

Inspect the resolver with `show rib nexthop`. Each entry reports `next-hop`, `table-id` (the table it is looked up in), `resolved` (bool), `direct-next-hop` (the directly-connected next-hop the chain resolves to), `igp-metric`, and the `dependents`, each with its `prefix` and `table-id`.

## ECMP

When multiple best paths share the winner's effective priority and admin distance and metric, `sysrib` collects them into a single nexthop group rather than emitting separate single-path events. A group holds up to 128 members. FIB backends receive one event per prefix carrying the full `ECMPPaths[]` set, and program it as a multi-path forwarding entry.

Inspect the active groups with `show rib | ecmp`. It prints one row per group member, and `ecmp-paths` is the number of members in the group. Full ECMP tuning (hash policy, per-flow vs per-packet) is not implemented.

## Rich route programming

Beyond a plain destination and next-hop, the FIB pipeline carries richer route attributes end to end:

| Attribute | Meaning |
|---|---|
| Route type | The forwarding action: `unicast`, `blackhole`, `unreachable`, or `prohibit`. |
| Metric | Route metric / priority. `fib-kernel` writes the route's resolved admin distance as the kernel metric. |
| Table | The route table the route belongs to. The main table is 254. |
| MPLS labels | Label stack for labeled-unicast forwarding. |
| SRv6 SID | Segment Routing over IPv6 segment identifier. |

The kernel backend programs these via netlink (route type, metric, table, MPLS lwtunnel, SRv6 seg6). The VPP backend programs them through GoVPP with multi-path, route-type, metric, and table parity.

### The forwarding action

The route type travels the whole pipeline. The protocol RIB sets it on the winning path, `sysrib` copies it onto the selected route and emits it on every change (a replay included), and the FIB backend programs a discard instead of a next-hop. Today the only producer is the BGP RIB honoring the RFC 7999 BLACKHOLE community for a peer that is configured and authorized for it. An unset action means the producer stated nothing, and the backend installs an ordinary unicast route.

The action never decides the winner: best-path arbitration and admin distance ignore it, so a route cannot win for being a discard. It is part of the change test, so a prefix that turns into a discard with its next-hop, metric and labels unchanged still reaches the FIB.

On Linux, `fib-kernel` drops the gateway, the output device, the multipath set and the encap when the action discards. The kernel refuses a `blackhole`, `unreachable` or `prohibit` route that carries any of them (`fib_create_info` returns `EINVAL`), and every BGP path resolves a next-hop, so the whole netlink message would be rejected and nothing programmed. The next-hop stays on the selection, where `show rib` and the VPP backend both read it.

`show rib` reports the action as `forwarding-action` under a row's `attributes`, by name and not as the Linux `RTN_` number. The `route-type` column is something else: the OSPF path type.

## The `fib-kernel` plugin

`fib-kernel` is a Linux-only netlink backend that installs, updates, and withdraws routes in the kernel forwarding table. A few operational notes worth knowing:

- Routes are tagged with `RTPROT_ZE=250`. You can see them with `ip route show proto 250`, or with `show fib kernel`.
- Stale-mark-sweep on startup: `fib-kernel` marks every pre-existing `RTPROT_ZE` route as stale when it starts, then sweeps any routes that were not re-programmed within a timeout. This is the crash recovery path: if Ze dies and restarts, the kernel routes that Ze owned and that BGP has not re-computed are cleared. The sweep and the stop flush cover every routing table; a delete the kernel refuses is reported as `doctor-fib-sweep-incomplete` or `doctor-fib-flush-incomplete` (see [fib-kernel](fib-kernel)).
- `fib-vpp` does the same in VPP: it installs under a FIB source of its own, `ze-fib-vpp`, lists that source's routes when it opens, and removes those nobody announced again after 30 seconds (see [VPP](vpp#routes-a-previous-run-left-in-vpp)).
- Fast-reroute backups are computed but not programmed into the kernel; `doctor-fib-backup-not-programmed` counts the routes that hold one.
- External change monitoring: `fib-kernel` subscribes to netlink multicast and detects when an external process (another daemon, a human with `ip route`) modifies a Ze-owned route. A Ze route deleted externally is restored. `fib-kernel` refuses to replace a route another protocol owns.
- On-link and cross-family gateways: an on-link next hop is programmed with the on-link flag on its interface, and a gateway of the other address family is encoded with `RTA_VIA`. MPLS labels are removed per source.

## The `fib-p4` plugin (experimental)

`fib-p4` consumes the same sysrib output as `fib-kernel` and programs nothing today: it has no connection to a P4 switch, keeps each route in memory and writes it to the log. Do not deploy it. See [fib-p4](fib-p4).

## CLI and verification

```bash
ze cli -c "show rib bgp | status"       # bgp-rib state and counters
ze cli -c "show rib bgp | received"     # per-peer Adj-RIB-In
ze cli -c "show rib bgp | advertised"   # per-peer Adj-RIB-Out
ze cli -c "show rib bgp | best"         # BGP best paths
```

For the sysrib side:

```bash
ze cli -c "show rib"                # every offered path, hidden ones included
ze cli -c "show rib | best"         # the selected route of each prefix
ze cli -c "show rib nexthop"        # recursive next-hop resolver tracking
ze cli -c "show rib | ecmp"         # active equal-cost multipath groups
```

For the forwarding side:

```bash
ze cli -c "show fib kernel"         # what fib-kernel programmed (vpp, p4 and dummy have their own)
ip route show proto 250             # the same, asked of the kernel
```

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| Routes in `show rib bgp \| status` but not in the kernel | `fib-kernel` not loaded, or not receiving the events. | Check `show fib kernel`, and `show config running \| implied` for the endpoints Ze loaded. |
| Routes in the kernel that should not be there | Another daemon is writing to `RTPROT_ZE`. | Check the output of `ip route show proto 250` and correlate with peer state. |
| Route selection unexpected | An earlier best-path step eliminated the route. | `show rib bgp \| best \| reason` for the BGP winner, `show rib <prefix>` for every path the Loc-RIB was offered. |
| A prefix has no selected route | A Loc-RIB import chain hid it, or an eBGP peer has no import policy (RFC 8212). | `show rib <prefix>` shows `hidden` and `hidden-reason`, and `show rib bgp \| hidden` the BGP paths held back; add `filter { import { ... final accept; } }` to the eBGP peer. |

## Admin distance (`rib { distance }`)

The `sysrib` plugin selects the winning route across protocols using administrative distance. Lower values win. A commit or reload that changes a distance re-ranks the installed routes at once. The defaults apply with no `rib` block. `rib { distance }` is the only place any protocol's distance is declared.

```text
rib {
    distance {
        connected 5;
        static    10;
        ebgp      20;
        rsvp-te   100;
        ospf      110;
        isis      115;
        ibgp      200;
    }
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `connected` | uint8 | `5` | Directly connected networks. The only leaf that accepts 0. |
| `static` | uint8 | `10` | Static routes. |
| `ebgp` | uint8 | `20` | External BGP routes. |
| `rsvp-te` | uint8 | `100` | RSVP-TE LSP routes. |
| `ospf` | uint8 | `110` | OSPF routes. |
| `isis` | uint8 | `115` | IS-IS routes. |
| `ibgp` | uint8 | `200` | Internal BGP routes. |

Override a single value to change the selection priority. For example, to prefer iBGP over OSPF:

```text
rib {
    distance {
        ibgp 100;
    }
}
```

### Keeping a protocol out of the FIB

`rib { fib-withhold [ bgp isis ]; }` names protocols whose winning routes Ze does not program into any FIB (kernel, VPP or P4). The route still wins its prefix, still appears in `show rib`, and still redistributes.

## Kernel FIB configuration (`fib { kernel { } }`)

The `fib { kernel { } }` block controls the Linux netlink backend that programs routes into the kernel forwarding table.

```text
fib {
    kernel {
        flush-on-stop false;
        sweep-delay   30;
    }
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `flush-on-stop` | boolean | `false` | Remove all Ze-installed routes when the plugin stops. When `false`, routes persist in the kernel after shutdown for graceful restart support. |
| `sweep-delay` | uint16 (seconds) | `30` | Time to wait after startup before sweeping stale routes. Allows BGP reconvergence to refresh matching routes before orphans are removed. |

## Dummy FIB configuration (`fib { dummy { } }`) (experimental)

`fib { dummy { } }` holds selected `sysrib` routes in memory and writes them to no forwarding table, refusing MPLS label batches so label protocols never advertise unforwarded labels. See [fib-dummy](fib-dummy) for commands, metrics, scope boundaries, and doctor codes.

## P4 FIB configuration (`fib { p4 { } }`) (experimental)

The `fib { p4 { } }` block loads the experimental P4 backend. Ze accepts the leaves below, and no value reaches a switch: the backend opens no P4Runtime session.

```text
fib {
    p4 {
        target       127.0.0.1:9559;
        device-id    1;
        flush-on-stop false;
    }
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `target` | string | none | P4Runtime gRPC target address (`host:port`). |
| `device-id` | uint64 | `1` | P4Runtime device ID. |
| `flush-on-stop` | boolean | `false` | Remove all entries when the plugin stops. |

## See also

- [Features by Data Plane](dataplane-features) for FIB writer compatibility across `kernel` and `vpp`.
- [fib-dummy](fib-dummy) for holding selected routes in memory without programming any forwarding table.
- [BGP peers](peers) for the peer-level configuration.
- [Plugins](plugins) for the `bgp-rib`, `sysrib`, `fib-kernel`, `fib-dummy`, `fib-p4` reference.
- [In-tree route selection](https://github.com/ze-software/ze/blob/main/docs/architecture/route-selection.md) for the full best-path detail.

> Adapted from [main/docs/architecture/route-selection.md](https://github.com/ze-software/ze/blob/main/docs/architecture/route-selection.md).
