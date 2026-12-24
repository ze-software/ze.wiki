> **Pre-Alpha.** This page describes behavior that may change.

Cross-protocol route redistribution. Moves the routes one protocol holds into another: static, connected, kernel, L2TP, AS112, IPsec, IS-IS, OSPF and BGP routes into BGP, OSPF or IS-IS. It runs without BGP too: a router that runs only IS-IS or OSPF redistributes between them.

## Category

Policy.

**Fixed defect.** Before 2026-09-04, one `redistribute` block anywhere in the configuration discarded every UPDATE received from every BGP peer, not only redistributed routes, with no log line. The plugin's ingress filter accepted routes with an empty destination that no production rule could match. Received routes now reach the RIB and the other plugins as usual.

## Configuration

```text
policy {
    statement redistribute-bgp-l2tp {
        rule unicast {
            when { family [ ipv4/unicast ipv6/unicast ]; }
            action accept;
        }
    }
}
redistribute {
    destination bgp {
        import static
        import kernel
        import l2tp {
            filters [ redistribute-bgp-l2tp ];
            final deny;
        }
        import connected
    }
}
```

A `destination <protocol>` block names the protocol that receives the routes: `bgp`, `ospf` or `isis`. Each `import <source>` under it names where they come from. A rule with no `filters` imports every route the source holds. To narrow it, name filter instances from the top-level `policy` root in `filters [ ... ]` and end the chain with `final accept` or `final deny`; `filters` without a `final` is refused. A `statement` rule narrows with a `when` block (`family`, `tag`, `prefix`, `protocol`, `next-hop`, `metric`) and can `set { metric <n>; }` or `set { tag <n>; }`. In the example, the rule accepts the unicast L2TP routes and `final deny` refuses every other one. See [Policies](policies) and [Route policy](route-policy).

This is an excerpt: the configuration must also hold the block of each protocol it names, here `bgp` and `l2tp`.

The per-import `family` and `tag` leaves are gone, and so are the `policy { match }` and `policy { modify }` blocks. A `statement` rule holds both the conditions and the edits.

### Available sources

A source is a name a component registers at startup, so which names a build accepts depends on which components it carries. A name the build does not carry is refused at load.

| Source | What it redistributes |
|---|---|
| `bgp`, `ibgp`, `ebgp` | Loc-RIB best paths: all sessions, internal only, or external only. A locally originated path moves through `bgp` alone. |
| `static` | Forward static routes in the default table. |
| `kernel` | Routes another program installed in the main table (DHCP, PPP, manual). A route in any other table is not imported, nor is an IPv6 route limited to a source prefix (`from`). When a prefix has several such routes, the one with the lowest metric is announced. |
| `connected` | Prefixes of addresses the active interface provider reports, except loopback, link-local, multicast and zero-network prefixes. |
| `isis`, `ospf` | That protocol's SPF-selected routes. |
| `l2tp`, `as112` | Per-session subscriber routes, and the AS112 covering prefixes. |
| `ipsec` | Each remote traffic selector of every established Child SA. |

A protocol is never redistributed into itself: `destination isis { import isis }` parses and moves nothing.

**Connected needs an interface provider.** An empty `interface { }` root is enough: it starts the configured backend's monitor, addresses already on the host included. When `connected` starts or restarts it subscribes before it asks for that inventory, so existing addresses reach the Loc-RIB and redistribution without waiting for a new change, for the internal and the external plugin alike. Without a provider, `connected` has no initial inventory and carries on without waiting. When the internal plugin stops, it removes its own Loc-RIB paths and keeps the paths other protocols hold for the same prefixes. A live removal drains accepted address changes and replays first, then withdraws the connected prefixes before acknowledging, so a late event cannot announce them again; if that publication fails, the plugin tries to restore its announcements, refuses the removal and keeps running so a later removal can retry. A failed connected-route replay logs the prefix and raises an active "Event handler failed" warning naming the error and the log command to inspect it; a complete successful replay clears it.

**A kernel route can take a moment to go.** Linux does not report the IPv4 routes it drops when a link goes down or loses its address, so Ze reads the table to find out. The next best route takes over within about a second, and a prefix with no other route is withdrawn within about two. A table that is slow to read adds to both. Linux reports the loss of an IPv6 route and Ze follows it at once, unless `net.ipv6.route.skip_notify_on_dev_down` is 1 or `net.ipv4.nexthop_compat_mode` is 0.

### Next hop toward each BGP peer

A redistributed route with a gateway gets its next hop chosen per destination peer. An internal peer normally keeps the gateway. An external peer gets this router's address on its BGP session, so a gateway on another internal link does not make the announcement unusable. When the gateway is the internal peer itself, or an IGP IPv6 link-local gateway (whose interface scope does not carry across sessions), the session address is used for internal and external peers alike. A route with no gateway, such as a connected prefix, uses the session address. The peer's configured next-hop policy can override the default, and every selected address must still pass the wire-format and negotiated-capability checks.

### Metric and MED

| Destination | A `set metric` becomes | With no `set metric` |
|---|---|---|
| `bgp` | the route's MULTI_EXIT_DISC | no MULTI_EXIT_DISC |
| `isis` | the TLV 135 or 236 prefix metric | 100 |
| `ospf` | the AS-external LSA metric | 20 |

### Reload

A reload that changes an import's `filters` or `final` judges the routes each destination already holds again, at once: a route the new chain rejects is withdrawn, a route it now accepts is dispatched, and a changed tag or metric is sent again. A route whose verdict and attributes did not change is not sent again. Changing a static route's tag re-announces it with no withdrawal first.

### Refusals

The daemon refuses to start on a `redistribute` block it cannot turn into rules: an unknown source, a destination with no import, a destination no protocol in the build declares, or a rule naming `bgp`, `isis` or `ospf` when the config has no block for that protocol. `ze config validate` and a commit refuse the same configs, and `ze doctor` reports them as `doctor-config-parse`.

## Architecture

One plugin, `redistribute-orchestrator`, auto-loads when the `redistribute` root is present. It needs no `bus` endpoint and no `bgp` block. It discovers producers, receives their route events, runs each rule's chain, and dispatches to the destination's consumer. OSPF and IS-IS register their consumers when their plugins start; BGP declares a consumer factory the orchestrator builds over its own engine connection.

A consumer that registers after its producers already emitted asks for a replay, and every producer re-emits its current set, so startup order does not change the outcome. The same replay serves a BGP peer that establishes after an injection.

Ze derives the message delivery the rules imply, so you write no `bus` block for it. With `import bgp`, `bgp-rib` sees the UPDATEs sent and received, the peer state changes and the received ROUTE-REFRESH messages. With `destination bgp`, `redistribute-orchestrator` sees peer state and sends UPDATEs. A `bus` filter of your own must still let `redistribute-orchestrator` send `bgp:update` to the peer.

The kernel source (`internal/plugins/kernel/`) registers as a routewatch consumer. The shared routewatch infrastructure (`internal/core/routewatch/`) provides netlink route subscription with synchronous fanout to all registered consumers.

### Counters

| Counter | What it counts |
|---|---|
| `ze_bgp_redistribute_events_received` | Route-change batches the orchestrator received |
| `ze_bgp_redistribute_announcements` | Accepted add entries dispatched to a consumer |
| `ze_bgp_redistribute_withdrawals` | Withdrawals dispatched, including held routes a rejection or reload removes |
| `ze_bgp_redistribute_filtered_protocol_total` | Batches skipped by the loop guard |
| `ze_redistribute_chain_rejected_total{destination,source}` | Routes an import rule's chain rejected |
| `ze_bgp_redistribute_replay_total{source}` | Routes replayed to a new peer, a late consumer, or after a reload |

## See also

- [Static Routes](static-routes) for static route redistribution.
- [L2TP/PPP](l2tp) for subscriber route redistribution.
- [Route filters](redistribution) for the filter chain syntax.

## Source

`internal/plugins/redistribute/`, `internal/component/bgp/redistribute/`, `internal/component/config/redistribute/`, `internal/plugins/kernel/`

> Adapted from [main/docs/guide/redistribution.md](https://github.com/ze-software/ze/blob/main/docs/guide/redistribution.md).
