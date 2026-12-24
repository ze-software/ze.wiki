> **Pre-Alpha.** This page describes behavior that may change.

Programs the Linux kernel forwarding table via netlink. The third stage of the FIB pipeline, after `bgp-rib` (per-protocol best-path) and `sysrib` (cross-protocol selection).

## Category

Infrastructure.

## Configuration

```text
fib {
    kernel { }
}
```

The block is optional. Ze loads `fib-kernel` by itself when `interface { backend }` is `kernel` (the default) and a protocol has routes to install; write the block to set its leaves. The plugin runs inside the daemon only: a commit that places it in a separate process is refused.

`fib-kernel` is not bound to peers. It subscribes to `sysrib` selection events and installs routes in the kernel. `show fib kernel` lists what it programmed.

## Behaviour

Every route installed by the plugin carries the protocol tag `RTPROT_ZE=250` so Ze's routes are distinguishable from static routes, DHCP routes, and other daemons' routes. You can see them with `ip route show proto 250`.

Three operational behaviours worth knowing about:

**Stale-mark-sweep on startup.** When the plugin starts, it marks every existing `RTPROT_ZE` route in the kernel as stale, then sweeps any route that Ze has not re-programmed within a timeout. This is the crash recovery path: if Ze dies and restarts, the kernel routes Ze owned that BGP has not re-computed are cleared.

The sweep lists Ze's routes in every routing table, not only main (the private MPLS push-context tables are left to their own lifecycle), and removes a stale route from the table it was listed in. A route the system RIB refreshed is kept only in the table its change names, so a previous run's route for the same prefix in another table is still removed. The sweep deletes only what startup listed and nothing has removed since: a prefix that was installed or withdrawn in that table in the meantime is left alone.

A stale route the kernel refuses to delete is not counted as removed: the sweep raises one `doctor-fib-sweep-incomplete` error that counts the prefixes left and names the lowest with the kernel's error. A delete answered with `ESRCH` (already absent) does not increment the removed-orphan count. The route stays one of Ze's own, so the stop flush tries its delete again and an install of the same prefix into that table replaces it rather than being refused by it. When the startup listing itself fails, nothing is marked stale and nothing is swept, and startup raises the same error carrying the listing's error, so the stale routes are never left unreported.

**Removal at any scope.** Every removal of a Ze route (a withdraw, the sweep, the stop flush) asks the kernel for Ze's route on that prefix and table at any scope. Linux deletes an IPv4 route only when the request names its scope or names none, so a delete naming universe scope would miss a link-scope route. An IPv4 route whose whole forwarding group names devices without gateways is installed with link scope, so it can resolve a recursive gateway outside the interface's subnet.

**Stop flush.** With `flush-on-stop true`, the stop removes every route the writer installed, from the table it went into, every route a previous run left that the sweep has not yet removed, and all Ze-owned `AF_MPLS` labels. It then lists Ze's routes in every table. A delete the kernel refused, or a flushed prefix the kernel still lists, raises one `doctor-fib-flush-incomplete` error and one WARN line with the counts, the first prefix and its table, and the command that removes what is left: `ip route flush proto 250 table all; ip -6 route flush proto 250 table all`. When the listing fails, the error says the kernel could not be read and gives no count.

**Fast-reroute backups are not programmed.** The kernel has no standby next hop in a multipath route and refuses the link-down flag from userspace, so `fib-kernel` installs the primary path only and no longer sends a backup next hop Linux refuses. While any installed route holds a backup that is not programmed, `show warnings` carries one `doctor-fib-backup-not-programmed` warning with the number of such routes. See [OSPF](ospf) fast reroute.

**MPLS label TTL.** While MPLS is in use on the kernel FIB, the doctor check `mpls-ttl-propagate` reads `net.mpls.ip_ttl_propagate` and reports `0` as `doctor-mpls-ttl-propagate-off` (error), because Linux would then push labels with the default TTL against RFC 3032 Section 2.4.3. See [MPLS](mpls).

**External change monitoring.** `fib-kernel` subscribes to netlink multicast and detects when an external process (another daemon, a human with `ip route`) modifies a route owned by Ze. A Ze route deleted externally is restored.

**Ownership and partial apply.** `fib-kernel` refuses to replace a route another protocol owns (a different `rtm_protocol`). An update that follows a refused install still runs as an exclusive add rather than replacing a foreign route. When a partial apply installs the new route but fails to clean up a superseded entry, `fib-kernel` preserves ownership of the newly installed route and records the superseded table for later cleanup. Main-table static routes are programmed here with `RTPROT_ZE=250`; static routes in named tables are programmed by the static plugin itself with protocol 251.

**Transient install and replace retries.** When an install or replace fails transiently (for example before a next-hop interface or gateway is ready), `fib-kernel` parks the latest change for that prefix and retries it with exponential backoff starting at 500 ms and doubling up to 30 seconds for at most 10 attempts. It also retries parked entries after other route operations make progress. A successful retry (or a later withdrawal) clears the active `fib-sync-failure` warning for that prefix.

**A route is its prefix and its table.** `fib-kernel` owns a route by both together. The same prefix in a second table is a second route, not a move of the first, and withdrawing one leaves the other installed. Every change names its table (254 is main), a change that names none is refused, and the warnings and the sweep and flush reports name the table of a route outside main.

**Kernel metric.** Each route is written with its resolved admin distance as the kernel metric (`RTA_PRIORITY`), so `ip route show proto 250` shows `metric 20` on an eBGP route with the default distances.

**Nonzero table guard on plain backends.** A backend that does not implement the rich route interface (`richRouteBackend`) refuses any nonzero `TableID` on add, replace, and delete rather than silently programming the main table.

**Unified MPLS ingress ownership and `AF_MPLS` reconciliation.** All table-0 MPLS ingress pushes arrive exclusively from `sysrib` under unified Loc-RIB single-writer administrative-distance selection (BGP labeled-unicast SAFI 4 arbitrating in the unicast table alongside SAFI 1, OSPF Segment Routing Prefix-SIDs, RSVP-TE ingress LSPs under `rib { distance { rsvp-te } }` default `100`, and LDP FEC-to-label decorations on unlabeled winning OSPF, IS-IS, and static routes). The direct `mpls-fib` bus carries only `AF_MPLS` transit swap/pop entries and RSVP-TE private-table facility-backup bypasses; table-0 pushes on that channel are refused. `fib-kernel` persists `AF_MPLS` in-label ownership in Ze's state store, reclaims attributed leftover labels in place across a `flush-on-stop false` restart without `EEXIST`, sweeps dropped attributed labels after `sweep-delay` (surfacing unattributed leftovers under `doctor-fib-sweep-incomplete` and requesting post-sweep replay if a late write collided), and flushes all Ze-owned `AF_MPLS` labels on stop when `flush-on-stop true`.

**Targeted MPLS label replay.** At startup, `fib-kernel` emits a targeted `(mpls-fib, replay-request)` carrying its replay token so LDP, RSVP-TE, OSPF Segment Routing, and BGP EPE replay their active `AF_MPLS` transit swap/pop and private-table bypass entries directly to the new writer.

**On-link next hops.** An IGP next hop on another logical subnet is programmed as an on-link gateway on its outgoing interface, and a gateway of the other address family is encoded with `RTA_VIA`. MPLS labels are removed per source.

**Loaded when needed.** A config with no `fib` block still gets `fib-kernel` when `interface { backend }` is `kernel` (the default), so main-table static and IGP routes reach the kernel.

**Multi-path.** When `sysrib` hands the plugin a multi-path entry (multiple equal-cost next hops for the same prefix, up to 128 members), `fib-kernel` installs it as a kernel multi-path route. Full ECMP tuning (hash policy, per-flow vs per-packet) is not implemented.

**Rich route programming.** `fib-kernel` programs more than a plain destination and next-hop. Via netlink it supports route type (`blackhole`, `unreachable`, `prohibit`), route metric, target table (VRF / policy-based installation), MPLS labels (lwtunnel label push), and SRv6 SIDs (seg6). The `fib-vpp` backend programs the same selections into VPP via GoVPP with multi-path, route-type, metric, and table parity.

**A discard route names no next-hop.** Linux refuses a `blackhole`, `unreachable` or `prohibit` route that carries a gateway, a device or a multipath set: `fib_create_info` answers `EINVAL` with "Gateway, device and multipath can not be specified for this route type", and the whole netlink message is rejected, so nothing is programmed. Every BGP path resolves a next-hop, so `fib-kernel` drops the gateway, the output device, the multipath set and the encap when the route type discards. The next-hop stays on the selection itself, where `show rib` and the VPP backend both read it.

A programmed discard appears in `ip route show proto 250` with the route type in front of the prefix and no `via` next-hop.

**MPLS transit path MTU follows the kernel.** An RSVP-TE transit swap or pop carries the downstream path MTU from the ADSPEC as `RTAX_MTU`. An upstream Linux kernel refuses `RTA_METRICS` on an `AF_MPLS` route with `EINVAL`; Ze's own kernel accepts it through its `0002-mpls-ip-mtu.patch`. `fib-kernel` asks the kernel once, with two non-creating route requests for label 16 (a control, then the same with `RTAX_MTU`), and carries the MTU only when the kernel answers that it accepts one. Otherwise it installs every transit route without the MTU, so the LSP comes up and forwards, but an oversized labeled packet is dropped rather than fragmented or answered with ICMP. Push routes keep their MTU. `ze doctor` reports `doctor-mpls-transit-mtu-unenforced` (the kernel refused) or `doctor-mpls-transit-mtu-unknown` (the probe could not ask, for example an unprivileged run) as warnings; neither refuses a start.

## Configuration leaves

| Leaf | Default | Description |
|---|---|---|
| `fib { kernel { flush-on-stop } }` | `false` | Remove every Ze-installed route when the plugin stops. `false` keeps them in the kernel across a restart. |
| `fib { kernel { sweep-delay } }` | `30` (seconds) | Wait after startup before sweeping stale routes, so reconvergence can refresh them first. |

## Metrics

Registered via `ConfigureMetrics`.

| Metric | Type | Meaning |
|---|---|---|
| `ze_fibkernel_routes_installed` | gauge | Ze-installed kernel routes currently present, including a route an update installed where none was. |
| `ze_fibkernel_route_installs_total` | counter | Routes successfully added to the kernel. |
| `ze_fibkernel_route_updates_total` | counter | Routes successfully replaced in the kernel. |
| `ze_fibkernel_route_removals_total` | counter | Routes successfully removed from the kernel. |
| `ze_fibkernel_errors_total{operation}` | counter | Backend operation failures, labelled by operation. |

See [plugin metrics](go-plugins#prometheus-metrics).

## Interactions

- `sysrib` is the upstream source for every route installation.
- `bgp-rib` feeds `sysrib` with best-path selections.
- The Linux kernel's netlink multicast surface for external change detection.

## See also

- [FIB](fib) for the whole pipeline and how Ze picks a FIB writer.
- [sysrib](sysrib) for route selection and admin distance.
- [Static routes](static-routes) for routes in named tables.

## Source

`main/internal/plugins/fib/kernel/`

> Adapted from [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md) and [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
