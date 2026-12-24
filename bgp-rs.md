> **Pre-Alpha.** This page describes behavior that may change.

RFC 7947 route server: forwards every received route to every other peer, with zero-copy wire forwarding when peers share an encoding context. Supports dynamic peers for IXP deployments.

## Category

Policy.

## Configuration

The `bgp` section loads the route server and the `bgp-adj-rib-in` store it replays from. Mark each client with `rs-client true`:

```text
bgp {
    router-id 10.0.0.254;
    peer client-a {
        connection {
            remote { ip 10.0.0.1; }
            local  { ip 10.0.0.254; }
        }
        session {
            rs-client true;
            asn    { local 65000; remote 65001; }
            family { ipv4/unicast { prefix { maximum 100000; } } }
        }
        filter {
            import { final accept; }
            export { final accept; }
        }
    }
}
```

The route server receives the UPDATEs and OPENs each peer sends, plus peer state changes, with nothing to write. A `bus` block is needed only to narrow that. When you narrow a client's `bus` `send > to` list to one that names `bgp-rs`, name `bgp-adj-rib-in` too: a new client is sent the routes that store holds, so Ze refuses the commit otherwise. A client's ROUTE-REFRESH is answered by `bgp-rib` from what Ze sent that client; the route server does not receive `bgp:refresh`.

A route-server client is an external peer, so RFC 8212 applies: without an explicit import and export policy (a `final` verdict on each chain, or a role), the session exchanges no routes. The `filter` block above is the smallest explicit policy; real deployments put IRR, RPKI and community filters in it.

See [route reflection](route-reflection) for the full reference.

## Dynamic peers

For IXP deployments, the route server supports dynamic peers. Instead of configuring each peer individually, define a peer template and let peers connect dynamically:

```text
bgp {
    group ixp-clients {
        connection {
            remote { ip dynamic; connect false; range 192.0.2.0/24; max-peers 500; }
            local  { ip 192.0.2.254; accept true; }
        }
        session {
            asn { local 65000; }
            router-id 192.0.2.254;
            rs-client true;
            family { ipv4/unicast { prefix { maximum 100000; } } }
        }
        filter {
            import { final accept; }
            export { final accept; }
        }
    }
}
```

`ip dynamic` is valid at the group level alone: a connection from an address inside one of the `range` prefixes creates a peer, which inherits the group's configuration (filters, families, role capability). A dynamic group must set its own `router-id`. RS-client role and community filtering apply per peer.

## Behaviour

The plugin receives every UPDATE from every peer and forwards it to every other peer. When two peers share a `ContextID` (same ADD-PATH mode, same ASN format, same extended message support), the wire bytes go out unchanged. When contexts differ, the reactor walks the cached attributes and re-encodes for the destination.

What a client holds depends on ADD-PATH:

- **With ADD-PATH**, the client gets the distinct paths of every source and chooses for itself.
- **Without ADD-PATH**, the client holds one path per prefix. The first route of a prefix is written as it arrives. When another source announces the same prefix, the `bgp-rib` election decides which one the client holds, not the order of arrival.

When the source of a client's route withdraws it, a client without ADD-PATH is sent the best remaining route from another source, or the withdrawal when none remains. A withdrawal goes only to a client whose route came from that source.

A peer that comes up gets a convergent replay of the other peers' routes: a snapshot of non-FlowSpec routes from `bgp-adj-rib-in`, a delta loop for routes received during the replay, the authorized FlowSpec rules from `bgp-rib`, then End-of-RIB. The replay reads the store only once it has taken in the last UPDATE each source had sent. Replayed routes still pass authorization and export policy. While the replay runs, the engine holds that peer's live forwards and validation changes in its forward queue and releases them, in arrival order, after the replay's End-of-RIB; other peers are not held.

### Attribute transparency

For a session marked `rs-client true`, received optional attributes keep their received flags and values for transparent redistribution (RFC 7947 Section 2.2), unknown transitive and unknown non-transitive attributes included, and no Partial bit is added. Forwarding from a client to an ordinary peer applies the ordinary rules (Partial on unknown transitive, unknown non-transitive dropped) to a separate outgoing copy, never to the bytes shared with other clients.

Transparency is a step in the destination's export chain: `bgp-rs` declares an export filter, `bgp-rs:transparency`, and inserts it on every `rs-client` peer's export list, where it shows like any other member. The same step serves the route server whether it runs in process or forked.

To preserve RFC 7947 Section 2.2.2.1 AS_PATH transparency, `bgp-rs` refuses any peer or dynamic group with effective `session { rs-client true; }` whose active import filter chain (at global, group, or peer level) references a `policy { statement }` whose rules set `as-path-prepend`. Both `ze config validate` and live reloads enforce this refusal.

### Filtered update retention (RFC 7947 Section 2.1)

When `bgp-adj-rib-in` runs alongside `bgp-rs`, routes received from an `rs-client true` peer that an import filter denies are still retained pre-policy in `bgp-adj-rib-in` via `bgp:update-filtered`. Those retained entries are marked `"filtered": true` with `"filter-step"` in `show rib bgp | adj-rib-in`, counted in `filtered-routes` in `show rib bgp | adj-rib-in | status`, and exported on the `ze_adjribin_routes_filtered{peer}` Prometheus gauge. Filtered entries are never selected or replayed to other route-server clients.

### Fast path

`behavior { rs-fast-path true; }` forwards a client's UPDATE inside the reactor, bypassing the plugin dispatch chain, for lower latency. The fast path runs the export chain itself and obeys the peer's `bus` delivery: when a `bus` block excludes the route server from a peer in either direction, that peer is handed back to the normal path and Ze reports one `doctor-bgp-route-server-not-attached` warning.

The fast path writes under the same write budget as every other writer: it never waits for a busy destination (the UPDATE goes to that destination's forward worker instead), and a destination that stops reading is dropped and reported as `doctor-bgp-peer-not-reading` while the source's read loop carries on to its other destinations. See [Peers](peers#session-end-conditions).

```text
peer client-a {
    behavior { rs-fast-path true; }
}
```

### Reload

Changing a receive-only `bus` filter on a peer whose session is up does not reset it. An endpoint that starts receiving from the peer gets a `state up` with reason `attached`, and when its filter covers routes the peer sent, Ze sends one ROUTE-REFRESH per negotiated family so it learns them. When the endpoint that stops receiving is `bgp-rs`, the other peers lose the routes it forwarded from that peer (each replaced by the best remaining route, or withdrawn) though the session stays up. Two changes do restart the session: a change to what an endpoint may send to the peer, and an endpoint that starts to receive `bgp:open`.

### Departures

When a source peer leaves, the route server withdraws only that session's routes, deciding each prefix by the same `bgp-rib` election as an owner withdrawal, so a surviving route replaces the departed best where one exists. Departures run on a fixed pool of workers, never one goroutine per peer-down. ADD-PATH unicast paths are keyed by prefix and Path Identifier, so a departure withdraws the identifier that was advertised.

`bgp-rs` runs in process or forked (as an external process); Graceful Restart retention verdicts reach it as the `bgp-gr/retention` event on both transports.

Community filtering is applied per peer when configured, allowing selective route filtering based on standard, large, or extended communities.

## Control communities

A client steers its own routes by tagging them with communities the route server reads and then removes. The tags are interpreted only for a peer marked `rs-client true` under its `session` block.

| Community | Meaning |
|---|---|
| `0:<asn>` | Do not advertise this route to `<asn>`. |
| `<rs-asn>:<asn>` | Advertise this route ONLY to the listed ASNs. |
| `<rs-asn>:0` | Do not advertise this route to any client. |
| `<rs-asn>:101:<asn>` | Large community. Prepend the route server's ASN once to the AS_PATH sent to `<asn>`. |
| `<rs-asn>:102:<asn>`, `<rs-asn>:103:<asn>` | Large community. The same, two or three times. |

A whitelist wins over a blacklist: if a route carries any `<rs-asn>:<asn>` tag, only the listed ASNs receive it. A standard community's high half is 16 bits, so a route server with a 4-octet ASN matches `<rs-asn>:<asn>` on the low 16 bits of its ASN alone.

A prepend request whose `<asn>` is `0` applies to every client. A request that names a client wins over the one for every client, and the larger count wins when a route carries two for the same client. Without a request, a client receives the AS_PATH exactly as the route server received it.

`65535:666` is not a control community here. RFC 7999 BLACKHOLE steers no route-server forwarding and is never stripped, so a client's blackhole request reaches the other clients as the client wrote it. Ze's own answer to a received BLACKHOLE is the per-session `blackhole` container and the ingress `blackhole-propagation` leaf. See [community filters](community-filters#blackhole-honoring-rfc-7999).

Every control community on the route is removed before forwarding, not just the first one, and with them every large community whose first field is the route server's own ASN, whatever its other two fields hold. Communities the route server does not recognise are forwarded untouched and in their original order.

A control community decides about a ROUTE, not about a MESSAGE. One UPDATE can carry withdrawn routes and an announcement together, and the withdrawn routes carry no attribute. A client the announcement excludes therefore still receives the withdrawals in that UPDATE. Without that, an excluded client would keep a prefix an earlier UPDATE did advertise to it, and the route server could not take it back until the session reset. RFC 1997 suppression on the same rail behaves the same way.

RFC 1997 is asked BEFORE any operator policy on both rails. A route-server client is an external peer, so a route received carrying `NO_EXPORT` reaches none of them.

## Opaque NLRI withdrawal

On peer-down the route server emits a withdrawal for every route the departing peer contributed. For a family with no dedicated parser, such as BGP-LS, the NLRI is recorded as hex and emitted in its wire form, and one blob is split into its individual NLRIs with the same sizer the wire parser uses.

Both halves are the fix. Recording the parsed value's text rendered a size summary that carried none of the data bytes, so the text parser rejected it and the routes were never withdrawn from the other clients. Keeping one key for a whole UPDATE meant a later MP_UNREACH naming one NLRI missed the key and left the rest announced. Batches are sorted, so one peer-down emits the same bytes on every run.

## The peer-up cut

Replay and live forwarding are two writers to one session, so a route arriving in the establishment window could go out twice, in scheduling order. Because replay carries announcements only, a replayed announce landing after a live withdrawal resurrected a withdrawn route permanently.

The two rails are partitioned at a cut expressed in the reactor's MessageID, which is the only quantity both plugins observe per route. When a peer comes up, the route server records that peer as a live forward target and captures the current MessageID as its cut, in one critical section, so no forward-target selection can see a peer that is a target without its matching cut. A message at or below the cut belongs to the replay; above it, to the live rail. A session bounce recaptures the cut.

The cut is carried as presence plus value, not as a bare number: zero is the ordinary value, not a sentinel (the route server's counter is zero until it takes delivery of its first UPDATE), so "bounded at zero" and "unbounded" must not share a bit pattern.

Forwarding to a peer that is Established but whose peer-up event has not yet arrived is deliberately not added: under the cut such an UPDATE is by definition at or below that peer's cut, so the replay owns it.

When a forward matches no target, the discard log names each peer and its reason (`not-up`, `below-cut`, `source`) rather than reporting a bare count, because the two causes need opposite fixes.

Two duplicate sources were closed alongside this. The route server claims the `bgp-peer-up-replay` role in its registration so `bgp-adj-rib-in` does not also self-replay, and `bgp-rib` no longer replays a peer's Adj-RIB-Out on a *first* session: a first session has an empty Adj-RIB-Out by definition (RFC 4271 Section 3.2), so anything recorded there is this session's own send. A re-established session cannot yet make that distinction, because neither the state nor the sent event carries session identity.

## Forward source resolution

A forward whose source peer cannot be resolved is refused rather than sent with a zero-valued source. The zero suppressed reflection suppression and ORIGINATOR_ID / CLUSTER_LIST injection, both RFC 4456 Section 8 obligations, so a route reflector was forwarding without the loop prevention that RFC exists to provide. It also yielded `ORIGINATOR_ID 0.0.0.0`, never a valid BGP Identifier, and skipped RFC 7947 policy. Presence in the peer table is not sufficient: a torn-down-but-present peer has had its router ID cleared.

## Commands

| Command | Output |
|---|---|
| `show bgp rs` | Route server state, lifecycle diagnostics and each tracked peer. One word after it is the peer to show. |
| `show bgp rs \| status`, `\| summary` | Lifecycle status, and compact peer counts. |
| `show event delivery` | Which messages each participant is fed from each peer, and which it may send. |

## Interactions

- `bgp-adj-rib-in` stores received routes for the reconnect replay.
- `bgp-rib` elects the route for a client without ADD-PATH.
- The reactor's forwarding pool carries the bytes between peers.
- `bgp-role` filters apply per peer when the RFC 9234 Role plugin is loaded.
- Community filtering applies per peer when configured. See [community filters](community-filters).

## See also

- [Route reflection](route-reflection) for the route server and reflector reference.
- [Route server at an IXP](route-server-at-an-ixp) for a complete deployment.
- [bgp-adj-rib-in](bgp-adj-rib-in) for the store the replay reads.

## Source

`main/internal/component/bgp/plugins/rs/`

> Adapted from [main/docs/guide/route-reflection.md](https://github.com/ze-software/ze/blob/main/docs/guide/route-reflection.md) and [main/docs/guide/bgp-policy.md](https://github.com/ze-software/ze/blob/main/docs/guide/bgp-policy.md).
