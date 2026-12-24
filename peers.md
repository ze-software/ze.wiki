> **Pre-Alpha.** This page describes behavior that may change.

A BGP peer in Ze is a named entry under `bgp { peer <name> { } }`. The name is a label you choose, not the peer's IP. You can rename it without losing state, you can refer to it from CLI commands by name, and you can group peers that share defaults under a `group { }` block.

This page covers what you need to bring up a session, the capabilities and address families you negotiate, prefix limits, authentication, and the per-session policy knobs (route reflection, next-hop control, community filtering, AS override). The configuration model is hierarchical, and most values can live at the global, group, or peer level.

## A minimal working peer

```text
bgp {
    router-id 192.0.2.1;
    session {
        asn { local 65000; }
    }

    peer upstream {
        connection {
            remote { ip 10.0.0.1; }
            local  { ip auto; }
        }
        session {
            asn { remote 65001; }
            family {
                ipv4/unicast { prefix { maximum 1000000; } }
                ipv6/unicast { prefix { maximum  200000; } }
            }
        }
        filter {
            import { final accept; }
            export { final accept; }
        }
    }
}
```

An EBGP session can establish without policy, but it cannot exchange routes: RFC 8212 requires an explicit import policy for received routes and an explicit export policy for advertised routes. This example deliberately permits both directions with `final accept`. Use that only when unrestricted exchange is intended, or add the filters your routing agreement requires. On iBGP, ordinary learned transit through `bgp-rib` also requires an explicit export policy (`final-source: learned-export-policy`, warning `doctor-bgp-learned-export-no-policy`), while local announcements and explicit route-server or route-reflector roles keep their accepting default. Automatic filters do not supply operator policy.

That is a complete peer. The router ID and local AS live at the BGP level and are inherited. The peer's transport settings go under `connection` (remote IP, local bind address). The peer's protocol settings go under `session` (remote AS, the address families to negotiate, their prefix maximums). Ze will not start without per-family maximums (RFC 4486), and the migration from ExaBGP fills them in with a conservative default that you should adjust before you point it at a full table.

## Required fields

After inheritance has been resolved, every peer must have these set somewhere in its parent chain.

| Field | Where it can live | Notes |
|---|---|---|
| `connection/remote/ip` | Peer | Peer's IP address. |
| `connection/local/ip` | Group or peer | Local bind address. Write `auto` to let the kernel choose the source address. A peer with neither is refused. |
| `session/asn/remote` | Peer | Peer's AS. |
| `session/asn/local` | BGP, group, or peer | Your AS. |
| `router-id` | BGP, or `session/router-id` on a group or peer | The BGP Identifier Ze sends. |

If any required field is missing after inheritance, validators reject the commit with a message naming the field.

`session/asn/local` at the BGP level is also the daemon-wide local AS that `show bgp` and the monitor dashboard print.

## Peer types

The same `peer` block works for eBGP, iBGP, route reflector clients, and route server clients. The difference is in the values, not in the syntax. eBGP is `session/asn/local` and `session/asn/remote` set to different ASNs. iBGP is the same ASN on both sides. A route reflector client adds `session/route-reflector-client true;` plus the `cluster-id` configuration described under [Session policy](#session-policy). A route server client adds `session/rs-client true;`: see [Route server](route-reflection#route-server-rfc-7947).

A peer can be passive (`connection/remote/connect false`: Ze never dials), dial-only (`connection/local/accept false`: Ze never accepts), or both ways. The defaults initiate outbound and accept inbound, which is what you want for a normal eBGP session.

## Capabilities

Capabilities live under `session/capability/` at any inheritance level. The most common ones:

```text
session {
    capability {
        asn4 enable;                         # 4-byte ASN, RFC 6793, on by default
        route-refresh enable;                # RFC 2918
        extended-message enable;             # RFC 8654, 65535-byte messages
        graceful-restart {
            short-lived {
                restart-time 120;
            }
        }
    }
}
role {
    import provider;                         # RFC 9234 BGP Role, at the peer level
}
```

`asn4` is on by default and you should not turn it off. `route-refresh` lets you ask the peer to re-send its full table without bouncing the session. `graceful-restart` lets a helper retain stale routes for forwarding during a peer's restart window; it does not store Ze's sent history on disk. See [RIB reconnect replay](bgp-rib#route-replay-on-reconnect) for the separate process-memory mechanism. The `role` container is a peer-level leaf (not inside `capability`) as `role { import <role>; }`; values are `provider`, `customer`, `peer`, `rs`, and `rs-client`.

OPEN messages are capped at 4096 octets (RFC 8654 Section 4). Configuring capabilities that push a peer's OPEN past 4096 octets is refused at `ze config validate`, commit, and reload. At `ze start`, Ze stays in service so healthy peers establish normally while holding only the oversized peer down under `doctor-bgp-open-too-large`; committing a corrected configuration retries the held peer automatically.

## Session policy

These knobs live under `session { }` and shape how Ze builds outbound UPDATEs and how it treats inbound routes. They are cumulative across BGP, group, and peer levels.

### Route reflection (RFC 4456)

Mark a peer as a route reflector client to have Ze apply RFC 4456 iBGP reflection rules: routes learned from this peer are forwarded to all other peers (clients and non-clients), ORIGINATOR_ID is set if absent, and CLUSTER_LIST is prepended with the local cluster ID.

```text
peer client-a {
    connection {
        remote { ip 10.0.0.1; }
        local  { ip 10.0.0.254; }
    }
    session {
        asn { remote 65000; }          # iBGP: same AS as local
        route-reflector-client true;
        cluster-id 10.0.0.254;         # optional, defaults to router-id
    }
}
```

`session/cluster-id` is kept in sync with the `loop-detection` filter's `cluster-id` automatically, so ingress CLUSTER_LIST checks and egress CLUSTER_LIST prepending use the same value even if you only set one. It belongs on a group or a peer: Ze refuses it directly under `bgp { session { } }`. A reflector also declares the `bgp-rr` plugin: see [Route reflection](route-reflection).

### Next-hop policy

`session { next-hop }` is removed. Outbound next-hop rewriting is configured in the export filter chain using the built-in references `next-hop:auto`, `next-hop:self`, and `next-hop:unchanged`, or conditionally through `policy { statement <name> { rule <name> { set { next-hop ...; } action continue; } } }`. Ze appends `next-hop:auto` at the tail of an export chain unless an unconditional `next-hop:*` reference is already present. See [Policies: Next-hop policy](policies#next-hop-policy).

### AS override

`session/as-override` rewrites the peer's own ASN in the outbound AS_PATH with the local ASN, so the route is accepted at the far end even though its AS_PATH contains the receiver's ASN. This is the standard trick for VPN or multi-site setups where the same customer ASN appears at several sites.

```text
session { as-override true; }
```

AS override respects the peer's ASN4 negotiation, so 2-byte and 4-byte sessions both work.

### First AS check

On an EBGP session, a route whose AS_PATH does not start with the peer's own AS is handled as withdrawn (RFC 4271 Section 6.3, RFC 7606 Section 7.2). A route server that does not prepend its own AS (RFC 7947 Section 2.2.2.2) fails that check on every route, so turn the check off on your session to that server:

```text
session { enforce-first-as false; }
```

`enforce-first-as` defaults to `true` and a peer's value beats its group's. It has no effect on iBGP, and a session configured with `role { import rs-client; }` skips the check whatever the leaf says. Changing the leaf restarts the session.

### Local ASN options

`session/asn/local-options` tunes how a non-default local ASN shows up in AS_PATH. Both options are leaf-list values; use them individually or together.

```text
session {
    asn {
        local 65001;
        local-options [ no-prepend replace-as ];
    }
}
```

| Option | Behavior |
|---|---|
| `no-prepend` | Inbound (RFC 7705 Section 3.3): do not add the local-as to routes received from this peer. Pairing `no-prepend` with an active import `policy { statement }` carrying `as-path-prepend` is refused fail-closed at config load. |
| `replace-as` | Outbound (RFC 7705 Section 3.3): prepend only the local-as toward this peer, without the globally configured ASN. |

With both set, received routes do not carry the local-as and outbound routes toward the peer carry only the local-as without the global ASN.

### Origin Validation State boundary (RFC 8097)

By default, Ze drops the RFC 8097 BGP Prefix Origin Validation State extended community (`0x43/0x00`) received from an eBGP peer and strips it from every UPDATE sent to an eBGP peer. Enable these leaves only for trusted eBGP peers such as an IXP route server or an adjacent AS under common administration. Internal (iBGP) sessions are unaffected and always accept and send the community.

```text
session {
    accept-origin-validation-state true;
    send-origin-validation-state true;
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `accept-origin-validation-state` | boolean | `false` | Accept and process RFC 8097 extended community (`0x43/0x00`) from this eBGP peer. |
| `send-origin-validation-state` | boolean | `false` | Send RFC 8097 extended community (`0x43/0x00`) to this eBGP peer. |

### Community filtering

`session/community/send` controls which community types Ze includes in outbound UPDATEs. Leave it unset to send everything.

```text
session {
    community { send [ standard large ]; }
}
```

| Value | Type |
|---|---|
| `standard` | RFC 1997 communities (type 8). |
| `large` | RFC 8092 large communities (type 32). |
| `extended` | RFC 4360 extended communities (type 16). |
| `all` | Send all types (default). |
| `none` | Suppress all community attributes. |

Use `none` for peers that must never receive your internal tags.

### Default origination

Per-family: inject a synthetic default route towards the peer. Live under `session/family/<name>/`.

```text
session {
    family {
        ipv4/unicast {
            prefix { maximum 1000000; }
            default-originate true;
            # default-originate-filter <filter-name>;   # optional gate
        }
    }
}
```

`default-originate` is a boolean: `true` originates `0.0.0.0/0` for IPv4 families, `::/0` for IPv6 families. `default-originate-filter` is the name of a filter the default must pass before it is emitted. If the filter rejects, the default is not sent. Leave the filter leaf empty to originate unconditionally.

## Address families

Each family is a child of `session/family/` and carries its own prefix limit.

```text
session {
    family {
        ipv4/unicast    { prefix { maximum 1000000; } }
        ipv6/unicast    { prefix { maximum  200000; } }
        ipv4/mpls-vpn   { prefix { maximum     500; } }
        l2vpn/evpn      { prefix { maximum   10000; } }
    }
}
```

IPv4 and IPv6 unicast and multicast are built into the engine. Every other family (FlowSpec, EVPN, VPN, BGP-LS, MPLS labels, MUP, RTC, MVPN, VPLS) is provided by an `nlri` plugin and only available if the plugin is loaded. Run `show plugin list` to see which families are registered.

### A peer that declares no family

The `family { }` block can be omitted entirely. Ze then negotiates `ipv4/unicast`, which RFC 4271 carries natively with no Multiprotocol capability at all, on both sides independently, before computing which families the two sides have in common. A side that negotiates only `ipv6/unicast` against a silent peer still intersects to nothing, because the two truly share no family.

A decode plugin attached to that peer changes what the peer advertises: with no `family` block, Ze advertises the families that plugin decodes. A decode plugin that is merely loaded changes nothing. Declaring the block replaces the implicit set, so a peer that still needs IPv4 unicast alongside another family must name it explicitly:

```text
peer transit-a {
    session {
        family {
            ipv4/unicast { prefix { maximum 1000000; } }
            ipv6/unicast { prefix { maximum  200000; } }
        }
    }
}
```

When both sides omit `family { }`, each is treated as having advertised `ipv4/unicast`, so the pair still negotiates that family and Ze sends its RFC 4724 Section 4 End-of-RIB marker for it once the initial routing update completes.

## Prefix limits

Prefix limits are mandatory. Every leaf in the `prefix` container belongs to the family that holds it, and the family that exceeded its maximum is the one that decides what happens next. Another family's value never applies.

| Setting | Default | Behaviour |
|---|---|---|
| `maximum` | required | Hard cap. Exceeded means the session is torn down with NOTIFICATION Cease / MaxPrefixes (subcode 1). RFC 4486 Section 4 puts a "prefix upper bound" in the optional Data field; that field carries the CONFIGURED `maximum`, not the count of prefixes in the UPDATE that tripped the teardown. |
| `warning` | 90 % of `maximum` | Warning threshold. Logged and exported as a metric. |
| `count` | `offered` | `offered` counts every announcement on the wire, so a re-announcement raises the count again. `installed` counts the prefix set the family currently holds. |
| `teardown` | `true` | Tear down on exceed. Set `false` to keep the session: Ze warns, and drops whole each UPDATE that crosses the maximum. |
| `idle-timeout` | `0` | Seconds to wait before reconnect. The wait doubles on each repeat teardown, up to one hour. |
| `reconnect` | see below | `never`, `backoff`, or `timer`. A value that contradicts `idle-timeout` is refused. |

```text
session {
    family {
        ipv4/unicast {
            prefix {
                maximum      1000000;
                idle-timeout      300;
                reconnect       timer;
            }
        }
        ipv6/unicast {
            prefix {
                maximum       250000;
                teardown        false;
            }
        }
    }
}
```

`reconnect` with no value means `timer` when `idle-timeout` is above zero, and `never` when it is zero. A family that configured neither leaf therefore keeps the peer down after a teardown. The FSM `state` reads `idle`, `peer-state` reads `idle-hold`, `state-reason` reports the prefix-limit hold, the log line names the family and the reason, and `ze show warnings` carries the prefix-hold warning until an operator recreates the peer.

**Both reconnect waits forget their history after a stable session.** Ze waits 5 seconds before it redials a peer whose session failed, and doubles the wait after each new failure, up to 60 seconds. A `timer` wait doubles the same way, up to one hour. When a session stayed established for at least 60 seconds before it ended, the next wait starts again from 5 seconds, and the `timer` wait from `idle-timeout`. A session that ends sooner keeps the longer wait, so a flapping peer is still slowed down. A teardown you request and an inbound connection from the peer still redial at once.

**A peer added at runtime gets its listener.** A passive peer with a local address added while Ze runs, or in the start window before peers start, gets its listener opened then; a connection it accepts waits for the peer to start. A listener that cannot start removes the peer again and the add fails with the `listen on <address>:<port>` error.

The teardown NOTIFICATION and the error carry the family that exceeded its maximum.

`update bgp peer <selector> prefix` queries PeeringDB for the ASN of each matched peer, applies the configured margin, and writes the new maximums to the config draft. They take effect when you review the draft and commit it. `ze resolve peeringdb max-prefix <asn>` only looks the limits up and prints them.

## Authentication and TTL

Transport-level security lives under `connection/`.

```text
peer upstream {
    connection {
        md5 { password "shared-secret"; }
        ttl { max 1; }             # GTSM: the peer is one hop away
    }
}
```

`connection/md5/password` enables TCP MD5 (RFC 2385). TCP-AO is not implemented.

| Leaf | Meaning |
|---|---|
| `connection/ttl/max` | RFC 5082 GTSM, as a number of hops. Ze sends with TTL 255 and refuses a packet that arrives with less than 256 minus the value, so `max 1` accepts a directly connected peer alone. Refused together with `set` or `min`. |
| `connection/ttl/set` | The TTL on every packet Ze sends to the peer. |
| `connection/ttl/min` | The lowest TTL Ze accepts from the peer. |

Neither protection is complete on a [dynamic peer group](#md5-and-ttl-on-a-dynamic-group).

## BGP Identifier uniqueness (RFC 6286)

Ze validates the BGP Identifier on both sides of the OPEN exchange.

Locally, a router-id of zero is rejected, both on the global leaf and on a per-peer override. On receive, an OPEN is answered with OPEN Message Error / Bad BGP Identifier when its identifier is zero, or when it equals Ze's own identifier and the peer is internal. The same identifier from an external peer is accepted, which is what section 2.2 requires. Both receive paths validate: the ordinary one and the connection that won collision resolution.

Both checks run for a dynamic peer too. A dynamic peer has no configured remote AS when its OPEN arrives, so Ze reads the AS the peer advertises in its 4-octet AS capability (RFC 6793), and falls back to the My AS field when the peer advertises none.

One router uses one router-id on every session, so a neighbor that peers with Ze over both IPv4 and IPv6 presents the same router-id twice. Two different routers in one AS must not share a router-id, and an OPEN does not say which case it is. `allow-shared-router-id` gives the answer:

| Value | A second peer of the same AS presents a router-id already in use |
|---|---|
| absent (default) | Ze accepts the session and raises the warning `doctor-bgp-router-id-shared`, which names both peers. |
| `true` | Ze accepts the session with no warning. |
| `false` | Ze refuses the session with OPEN Message Error / Bad BGP Identifier. |

```text
bgp {
    session {
        allow-shared-router-id true;
    }
}
```

RFC 6286 section 2.1 makes AS-wide uniqueness a SHOULD, not a MUST, so all three values are conformant. `ze show warnings` lists the warning, which clears when that peer's session ends. A reload applies a changed value to the next OPEN and leaves running sessions up.

When two peers present identical identifiers in a connection collision, the connection initiated by the larger AS number survives.

## Internal AS migration (RFC 7705)

`session/asn/migration` names the second local ASN an iBGP session accepts while the router moves from one AS to another. The local ASN is one of the pair and this leaf is the other.

```text
session {
    asn {
        local 65000;
        remote 65000;
        migration 64999;
    }
}
```

Ze accepts an OPEN whose My Autonomous System carries either ASN and treats the session as native iBGP whichever one won. It sends the local ASN first and falls back to the migration ASN only after the peer answers Bad Peer AS, so two speakers that both run the mechanism do not deadlock. `remote` must name one of the two ASNs, and a configuration naming a third is refused. Remove the leaf when the migration ends.

## AS number notation

An AS number can be typed in any of the three RFC 5396 notations anywhere in the configuration: `65546`, `1.10`, or `0.100`. `bgp { as-notation asplain | asdot | asdot+; }` picks the one Ze prints, and `asplain` is the default.

## Peer AS check

Ze refuses an OPEN whose AS does not match the configured `remote` AS with NOTIFICATION OPEN Message Error, Bad Peer AS (RFC 4271 Section 6.2). An OPEN of AS 0 is never sent.

## Initial convergence and End-of-RIB

A peer receives exactly one End-of-RIB per address family per session. Two producers can emit it, the initial-sync loop and the route server's own post-replay marker, and the marker is claimed before it is sent rather than gated on a time window, so a replay finishing after initial sync cleared cannot put a second identical marker on the wire. The claim is released if the send fails, so the other producer can still deliver, and the counter only advances when the send succeeded.

The End-of-RIB also waits for every plugin that declares a [peer-up barrier](go-plugins#peer-up-barrier) to have taken delivery of the peer-up event. That makes "End-of-RIB sent" mean "every barrier plugin has registered this peer", which is what a peer needs before treating the marker as a go-ahead to send. The wait is bounded and never blocks establishment.

Attributes are written in type-code order (RFC 4271 Section 5.1, Appendix F.3) whatever builder emits them. `MP_REACH_NLRI` sits between the lower-coded optional attributes (ATOMIC_AGGREGATE, AGGREGATOR, COMMUNITIES, ORIGINATOR_ID, CLUSTER_LIST) and the higher-coded ones (EXT_COMMUNITIES, IPV6_EXT_COMMUNITIES, LARGE_COMMUNITIES).

## Filter chain

Import and export filter chains live under `peer/filter/` and reference filter instances by name. See [Route filters](redistribution) for the filter framework.

```text
peer upstream {
    filter {
        import { filters [ rpki:validate community:scrub ]; final accept; }
        export { filters [ aspath:prepend ]; final accept; }
    }
}
```

Filter chains are cumulative from BGP globals to group to peer. Each configured direction states `final accept;` or `final deny;`; the most specific configured direction supplies the final decision, and an absent child inherits it. A global `bgp filter` policy counts as explicit policy for the peers that inherit it.

### Waiting for filter data

An import filter can need data before it can judge a route. The usual case is an [IRR filter](bgp-filter-irr) that has no prefix list yet. Ze brings up no session with that peer until the data is there, and the peer then starts by itself.

- `show bgp peer` gives `filter-data-wait` as the `state-reason`. `reason-detail` says what is missing and which command fetches it.
- If the neighbor connects meanwhile, Ze keeps the connection and sends its OPEN when the data arrives. After the neighbor's own OPEN it waits at most 30 seconds, then closes the connection without a NOTIFICATION, and the neighbor connects again.
- When the wait lasts more than one minute, `ze show doctor` reports `doctor-bgp-peer-awaits-filter-data`. The gauge `ze_peer_filter_data_wait` is 1 for as long as the peer waits.
- A commit that adds such a filter to an established peer leaves the session up. Ze asks the filter again before each new session. If it has no data then, the session ends with Cease / Other Configuration Change and the peer waits.

## Timers and send hold time

Timers live under `timer/` at any inheritance level.

### Delay sending OPEN

Set `timer { delay-open 5; }` inside a peer to hold its local OPEN for up to five seconds after TCP connects. An incoming OPEN releases the wait immediately; otherwise timer expiry sends OPEN. The range is 0..240 seconds, and the default zero keeps immediate OPEN transmission. The setting is inherited from BGP and group blocks too.

While the wait runs, peer detail reports `connect` or `active`, not `opensent`. A second connection waits for its OPEN before collision arbitration; it cannot displace the held connection merely by connecting. With BFD strict mode negotiated by both peers, an early OPEN sends Ze's OPEN but withholds KEEPALIVE until BFD permits the session; `show bgp peer | limit name <name>` reports a DelayOpen BFD pending sub-state.

### Timer leaves

```text
timer {
    receive-hold-time 90;
    send-hold-time    480;
    keepalive         0;
    connect-retry     120;
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `delay-open` | uint16 | `0` | RFC 4271 DelayOpen timer (`0` to `240` seconds). `0` sends OPEN immediately after TCP connects. |
| `receive-hold-time` | uint16 | `90` | Hold time proposed in OPEN (RFC 4271). `0` or `3`–`65535`. |
| `send-hold-time` | uint16 | `0` | Send-side hold timer (RFC 9687). `0` or `480`–`65535`. `0` means auto: `max(480, 2 * receive-hold-time)`. A non-zero value MUST be greater than `receive-hold-time`, and the parser refuses the peer otherwise (RFC 9687 Section 4.4). |
| `keepalive` | uint16 | `0` | Keepalive interval in seconds (RFC 4271 Section 10). `0` means auto: negotiated hold-time / 3. Non-zero overrides the derivation. Validation rejects values >= hold-time. During negotiation, clamped to negotiated-hold/3 if the peer proposes a lower hold-time. |
| `connect-retry` | uint16 | `120` | Read for a [dynamic peer group](#dynamic-peer-groups) alone: the seconds a member with no session is kept before Ze removes it. It does not pace the dials to a configured peer, which wait 5 to 60 seconds as described under [Prefix limits](#prefix-limits). |

RFC 9687 introduces a send-side hold timer: if Ze cannot write a KEEPALIVE or UPDATE to a peer within `send-hold-time` seconds, it tears the session down. This protects against a peer that accepts TCP data but never reads from the socket. With the default `receive-hold-time` of 90, the effective send hold time is 480 seconds.

The timer is stopped, not armed, when the negotiated hold time is zero. RFC 4271
Section 4.2 lets a speaker propose a hold time of zero, which stops KEEPALIVEs in
both directions, so an idle session writes nothing at all. RFC 9687 Section 4.3
requires the SendHoldTimer to be stopped in that case. A peer configured for a
zero hold time therefore holds its session with Ze.

### When the hold timer expires

Ze runs the full RFC 4271 Section 8.2.2 Event 10 action list. It sends NOTIFICATION Hold Timer Expired (error 4), releases the session resources, moves the FSM to Idle, and increases the ConnectRetryCounter. Recent traffic earns no reprieve, because Event 10 permits none: dead-peer detection takes one hold time, and a daemon whose CPU is saturated can drop sessions.

ConnectRetryCounter is RFC 4271 Section 8.1.1 mandatory session attribute 2. Read it as `connect-retry-counter` in `show bgp peer | limit name <name>`, or as the `ze_bgp_connect_retry_counter` gauge. It is a gauge and not a counter, because the RFC's own clauses reset it to zero on an operator start and on an operator stop.

## Holding the first advertisement at startup

```text
bgp {
    update-delay {
        max-delay 300;        # 0 to 3600 seconds, 0 (default) disables the hold
        establish-wait 60;    # optional, 1 to 3600 seconds, can end the hold early
    }
}
```

While Ze holds, sessions negotiate, reach Established and receive UPDATEs as usual, but Ze sends no UPDATE and no End-of-RIB. With `max-delay` set, `bgp-rib` also defers per-family route selection until every non-restarting Graceful Restart peer sends its End-of-RIB marker for that family or `max-delay` expires (RFC 4724 Section 4.1). The hold ends when every configured peer has sent its End-of-RIB, when `establish-wait` ends it, or when `max-delay` elapses, whichever comes first. Peers that advertised no graceful-restart capability, and peers that are restarting themselves, are not waited for (RFC 4724 Section 4.1). The hold applies at startup only: a reload validates a changed value and it takes effect at the next restart. Keep `max-delay` below the Restart Time you advertise. `show bgp update-delay` reports whether Ze is holding and what for.

## BFD strict mode

```text
connection {
    bfd {
        enabled true;
        strict true;
        hold-down 2000;   # milliseconds BFD must stay Up first, default 0
        hold-time 30;     # used only when the negotiated hold time is zero, default 30
    }
}
```

A peer's `bfd` container needs the top-level `bfd { }` block, which loads the BFD plugin. Ze refuses the peer without it.

With `strict true`, Ze advertises BGP capability 74 and does not let the session go past OpenSent until the BFD session to the peer is Up, so a BGP session never establishes across a link BFD cannot cross. `show bgp peer | limit name <name>` carries `bfd-sub-state`. A neighbour taking BFD administratively down for maintenance does not drop the BGP session: an AdminDown is not a path failure (RFC 5882 Section 3.2). OSPF and BGP to the same neighbour over the same link share one BFD session.

## Holding a peer down

`shutdown { }` holds a peer administratively down until a commit removes it:

```text
peer upstream {
    shutdown { message "maintenance until 06:00"; }
}
```

An established session closes with Cease subcode 2, Administrative Shutdown, carrying the message (RFC 9003). While the hold lasts Ze opens no session and answers an inbound connection with Cease subcode 5. The peer stays in `show bgp peer`, where `administrative-down` reads `true`.

`request peer <selector> disable [message]` and `request peer <selector> enable` do the same at runtime and override the container, until a commit adds or removes it. To take the peer out of the running configuration altogether, deactivate it instead.

## Configuration changes and reload

A configuration change that stops a session sends a Cease NOTIFICATION first (RFC 4486 Section 4): subcode 6, Other Configuration Change, when the peer restarts, and subcode 3, Peer De-configured, when it is removed.

A reload applies a changed global `router-id` and local AS. Peers that inherit them restart and re-OPEN with the new values, and `show bgp` and the metrics report them too. A peer with its own `router-id` keeps its session. A failed reload restores the previous values. Runtime subscription overrides are dropped by a reload.

Adding a peer does not restart other sessions. When a reload only changes which programs receive a peer's messages, the delivery is swapped in place and the session stays up: a peer that sent no route owes nothing, a peer that negotiated Route Refresh is asked to resend (RFC 2918), and only a peer that can do neither restarts.

### Saving runtime peers

`update bgp config` writes the running peer set back to the configuration file, so a peer added at runtime survives a reload.

## Session end conditions

**A second OPEN is refused.** An OPEN that arrives while the connection is already in OpenConfirm or Established is answered with NOTIFICATION Finite State Machine Error (error 5), subcode 2 or 3 for the state (RFC 6608), and the session ends. Ze does not process it, so a peer cannot rewrite the negotiated capability set of a live session. The `ze_bgp_open_in_established_total` counter names the peer that tried.

**Every read-loop exit ends the session.** An import policy teardown, an OPEN that fails to unpack, an OPEN the peer-level validator rejects, and a local capability parse error each close the connection and mark the peer down. A peer left marked up behind a dead socket, with its routes retained and replayed on reconnect, cannot happen through these paths.

**Consistent Shutdown Communications (RFC 9003).** `request peer teardown`, `request peer notify`, and `request peer disable` enforce the same RFC 9003 Shutdown Communication validation contract: valid UTF-8 messages up to 128 octets succeed identically, while over-length or invalid UTF-8 messages are refused with the same error without closing the BGP session.

**A peer that stops reading is dropped.** Every write to a session socket carries a write budget, armed once the writer holds the session's write path:

| Writer | Budget of the write |
|---|---|
| UPDATE, raw message, ROUTE-REFRESH and forward-pool batches | 30 seconds, set by `ze.fwd.write.deadline` |
| An API route batch | the earlier of the request's deadline and that 30 seconds |
| KEEPALIVE, OPEN, NOTIFICATION | a third of the hold time, held between 10 and 30 seconds; one second for the NOTIFICATION of a hold timer or Send Hold Timer expiry |

A write that passes its budget fails and the session is closed, and the peer reconnects. The budget bounds one write, never a run of them, so a long initial sync to a peer that keeps reading is not cut. An expiry is reported once: a WARN line with the peer, the budget and a fix under the code `doctor-bgp-peer-not-reading`, the same problem as an error event, and the peer's last error, which `show bgp peer` shows until a later NOTIFICATION replaces it.

A close never waits for a writer it would unblock. When a writer is stuck in a socket write, the close logs at ERROR, raises `doctor-bgp-write-path-held`, fails the blocked write and closes the socket; the NOTIFICATION it owed is not sent, and the line says so. On Send Hold Timer expiry Ze tries the NOTIFICATION for one second and closes the connection either way (RFC 9687 Section 5). A writer waiting on a slow or stopped plugin rather than on the socket is not woken by the close; the fix on `doctor-bgp-write-path-held` then sends you to `ze show doctor` for that plugin.

## Behaviour

The `behavior { }` container holds operational knobs that affect how Ze builds and sends UPDATEs for a peer. It can live at the group or peer level.

```text
behavior {
    op-queue-size 50000;
    group-updates true;
    manual-eor    false;
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `op-queue-size` | uint32 (`1..2000000`) | auto | Maximum queued operations (announces, withdrawals, refresh markers, teardowns) held for this peer. Auto uses the greater of `10000` and the largest configured family prefix maximum, capped at `2000000`. Live-reloadable on a running peer: lowering the limit keeps queued items and refuses new ones until backlog falls below the limit. |
| `group-updates` | boolean | `true` | Batch NLRI that share the same path attributes into a single UPDATE rather than one UPDATE per prefix. |
| `manual-eor` | boolean | `false` | Manual End-of-RIB. `true` withholds every automatic End-of-RIB marker from this peer: the one its initial sync sends, and the one a plugin's replay (route server, route reflector) sends when it ends. A marker a process or the operator asks for (`update text nlri eor`, `mp <family> eor`, or an ExaBGP script's `announce eor`) is always written, during the initial sync too, after the routes already queued for the peer. RFC 4724 Section 4 still owes the peer the marker once the initial update completes, so the process that originates the routes must ask for it. |

## RIB tuning

`rib { }`, inside a `peer` or `group` block, controls per-peer Adj-RIB storage and outbound batching.

```text
peer upstream {
    rib {
        adj {
            in  true;
            out true;
        }
        out {
            group-updates     true;
            auto-commit-delay 0;
            max-batch-size    0;
        }
    }
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `adj/in` | boolean | -- | Maintain Adj-RIB-In for this peer. Read the received routes with `show rib bgp \| received`. |
| `adj/out` | boolean | -- | Maintain Adj-RIB-Out for this peer. Read the advertised routes with `show rib bgp \| advertised`. |
| `out/group-updates` | boolean | `true` | Group outbound updates (same as `behavior/group-updates` but scoped to the RIB out path). |
| `out/auto-commit-delay` | uint32 (ms) | `0` | Delay before auto-committing a batch of outbound updates. `0` means commit immediately. |
| `out/max-batch-size` | int32 | `0` | Max updates per outbound batch. `0` means unlimited. |

## Programs and the message bus

Ze hands BGP messages to its plugins, and their routes back to the peers, over a message bus. Every configured plugin receives and sends what it registered for, on every peer, so an ordinary peer needs no `bus` block. Write one only to narrow that.

**`attach process` is retired.** Ze refuses a configuration that still carries it, and the error names the `bus` form to write instead.

A program is declared once, at the top level:

```text
bus {
    endpoint watcher {
        external { run ./watcher; }
        encoding json;
        receive {
            allow [ bgp:update bgp:state ];
            from  [ /bgp/peer/upstream ];
            message bgp:update {
                tag direction { value [ received ]; }
            }
        }
        send { allow [ none ]; }
    }
}
```

This watcher sees the state changes of `upstream` and the UPDATEs that peer sends. It can announce nothing. A built-in plugin is written `internal <plugin>` in place of `external { run ...; }`.

The same block on a peer or a group narrows what that peer exchanges with the programs. The direction is the peer's own: `send` is what the peer gives the programs, and `receive` is what the programs may give the peer.

```text
peer upstream {
    bus {
        receive {
            allow [ bgp:update ];
            from  [ /bus/endpoint/rib ];
        }
        send {
            to [ /bus/endpoint/rib /bus/endpoint/watcher ];
        }
    }
}
```

| Statement | Effect |
|---|---|
| `allow [ ... ]` | The message names that pass. |
| `to [ ... ]` in `send`, `from [ ... ]` in `receive` | The participants allowed. The list replaces the default set whole, so name every program the peer still needs, `bgp-rib` first of all. |
| `none` in a list | Nothing passes. |
| `message <name> { ... }` | The same choices for one message. `tag direction { value [ received ]; }` selects one direction of `bgp:update` or `bgp:open`. |

A member of a group inherits the group's `bus` block item by item, and a field it writes itself replaces only that field.

The messages are `bgp:update`, `bgp:update-filtered`, `bgp:open`, `bgp:notification`, `bgp:keepalive`, `bgp:refresh`, `bgp:state`, `bgp:negotiated`, `bgp:eor`, `bgp:raw`, `bgp:rpki`, `bgp:congested`, `bgp:resumed`, `bgp:listener-ready`, `bgp:update-notification`, `bgp:connected` (a peer's TCP connection is up, before OPEN), `bgp:fsm` (each FSM state change), and `bgp:signal` (each operating-system signal the daemon takes, told per peer). Plugins register more, such as `bgp:update-rpki`. `bgp:raw` lets a program write any BGP message to the peer, and `bgp:update` does not imply it.

`bgp-rs` and `bgp-rr` must take UPDATEs in the received direction alone, as their defaults do. Fed the UPDATEs Ze sends, they deadlock: forwarding an UPDATE raises the sent event that the forward is waiting on.

A program that sends toward a peer that does not admit it is refused, with one warning naming the peer, the process and the message, and `ze_bus_send_refused_total` counts it. An operator command is not gated by the bus: AAA already checks the operator before dispatch.

`show event delivery` lists, for each peer, what each program receives and may send. `show config running | implied` prints the registered defaults beside what you wrote. Start there when a program sees nothing from a peer.

## Verification

```text
ze# show bgp peer
ze# show bgp peer upstream
ze# show bgp peer | limit asn 65001
ze# show bgp peer | limit name upstream | capabilities
ze# show bgp peer | limit name upstream | statistics
```

`show bgp peer` returns one row for each configured peer, and `show bgp peer upstream` is the short form of `show bgp peer | limit name upstream`. These limits narrow the rows on the server, and a row must match every limit you give:

| Limit | Selects |
|---|---|
| `limit name <name>` | The configured peer name. |
| `limit ip <address>` | The remote address. Takes a comma-separated list, a pattern such as `192.0.2.*`, and `!` in front to exclude. |
| `limit asn <asn>` | Peers whose remote AS is this number. |
| `limit family <afi/safi>` | Peers configured for the family, including peers that are down or have not negotiated it. |

Add `| capabilities`, `| statistics`, `| history` (FSM transitions) or `| session-facts` for another view of the same peers. `routes-received` counts what the peer sent and `routes-accepted` what import policy kept. `show bgp | summary` displays the table view across all peers, including per-session uptime, and `show bgp | status` the health view. For the routes of one peer, use `show rib bgp | limit peer <selector>`.

All native BGP peer answers report the lowercase RFC 4271 Section 8.2.2 FSM state under `state` (`idle`, `connect`, `active`, `opensent`, `openconfirm`, `established`) and Ze's outer lifecycle under `peer-state` (for example `passive` for a passive peer waiting for inbound connections, or `idle-hold` during a prefix-limit hold). Structured reason fields (`state-reason`, `reason-detail`, `next-retry`) explain operator shutdowns, prefix-limit holds and timers, waits for filter data, BFD waits (including DelayOpen BFD-pending states), sent/received NOTIFICATIONs, classified outbound TCP dial failures (`connect-refused`, `connect-timeout`, `connect-unreachable`, `connect-failed`), and passive waits. `monitor bgp` renders State and Reason columns with live retry countdowns, and Prometheus exports the `ze_peer_fsm_state{peer}` gauge (RFC 4273 values 1 through 6) alongside the lifecycle metrics.

Every command that answers a row per peer (`show bgp`, `show bgp peer`) answers them sorted by address and port, on every call, so `| first`, `| last`, and a script comparing two runs are dependable. `request peer <selector> clear soft` sorts the `families-refreshed` list in its answer for the same reason.

## Dynamic peer groups

A group whose `connection/remote/ip` is `dynamic` accepts a session from any address inside its ranges. Ze builds one peer per accepted connection. Use it for an IXP route server, or for any fabric whose members are not known when you write the configuration.

```text
bgp {
    group ix {
        connection {
            remote {
                ip dynamic;
                connect false;
                range 198.51.100.0/24;
                range 2001:db8:1::/64;
                max-peers 500;
            }
            local {
                ip 198.51.100.1;
                accept true;
            }
        }
        session {
            asn { local 64500; }
            router-id 198.51.100.1;
            rs-client true;              # the members are route-server clients
            family { ipv4/unicast { prefix { maximum 200000; } } }
        }
        role { import rs; }
        filter {
            import { final accept; }     # add your own filters before you accept real members
            export { final accept; }
        }
    }
}
```

The members are external peers, so RFC 8212 applies: without the `filter` block their sessions establish and exchange no routes.

| Leaf | Type | Default | Description |
|---|---|---|---|
| `connection/remote/ip` | `dynamic` | none | Marks the group as a dynamic peer group. Valid at group level only; a peer that states it is rejected. |
| `connection/remote/range` | leaf-list | none | The addresses that may open a session: prefixes, bare hosts, or `@<group>` for a `policy address-group`. Overlapping ranges take the longest match among the groups that accept on the connection's local address and port. |
| `connection/remote/max-peers` | uint32 | 1000 | Maximum members of this group. |

Two statements are required and the configuration is refused without them: at least one `range`, and an explicit `connect false`. Ze only accepts on a dynamic group and never dials one, so an absent `connect` leaf, which YANG defaults to true, is refused rather than corrected.

### What a member inherits

Inheritance is the default and divergence is the exception. A member is built from the group's own resolved settings, so it carries every leaf the group states: address families and their prefix limits, ADD-PATH require and refuse sets, import and export filter chains, static routes, BFD, capture, `bus` block overrides, community send, AS override, route-reflector-client, cluster ID, and the local-AS options.

Seven values diverge, and only these seven.

| Field | Value on a member |
|---|---|
| Name | `dyn-<address>` |
| Group name | The group's name |
| Address | The address the connection arrived from |
| Port | The canonical BGP port, because the source port names no configuration |
| Remote AS | Learned from the peer's OPEN (RFC 4271 Section 4.2) |
| Connection mode | Passive |
| Dynamic flag | Set |

A dynamic group is held to the same rules as a static peer. A family with no `prefix { maximum }` is refused (RFC 4486), and a hold time RFC 4271 Section 4.2 refuses is refused here too.

### MD5 and TTL on a dynamic group

**Do not rely on `md5` on a dynamic group: it is not enforced yet.** A listen socket holds one key for each known address, and a member is not known until its connection was accepted. A neighbor in the range that sends no password is accepted and its session runs unauthenticated. A neighbor configured with the password cannot connect. Configure a neighbor that needs TCP MD5 as a peer with its own address.

The group's `ttl` is not applied to the listen socket either, so the reply to a member's first packet leaves with the default TTL and not 255.

### How long a member lasts

A member with no session is removed one `connect-retry` of its group (120 seconds by default) after its last session ended, and its place under `max-peers` is free again. While [Graceful Restart](graceful-restart) still retains its routes it stays, and keeps that place, until the retention is over.

When a member's session has ended and its address connects again with another AS, Ze accepts it as the same member, `dyn-<address>`. `show bgp peer` then shows the new remote AS, its filters are resolved for that AS, and any route still retained from the previous AS is withdrawn before the new session starts. While the first session is up, a second connection from the address with another AS is refused with Bad Peer AS.

### Per-member filter names

A filter chain on a dynamic group can name a filter per member through a variable: `$remote_as` (the AS the member announces in its OPEN), `$local_as` or `$remote_ip`. With `import { filters [ ALLOW-$remote_as ]; final accept; }`, a member that announces AS 65010 runs the filter `ALLOW-65010`. When the configuration loads, every variable must be one of the three and at least one filter under `policy` must match the pattern; a static peer naming a variable is refused. When a member establishes, and again when a reload changes its group's chain, the resolved name is judged as a static chain is: a member whose resolved name no filter has rejects every route in that direction, with an error log naming the member and the reason, until a reload defines the filter.

A member that connects while Ze is still starting its plugins is held: its session opens only once every plugin is running, the same as a configured peer, so its first UPDATE meets the filters its policy names.

### The listener

The group opens its own listening socket on `connection/local/ip` and the group's listen port. A configuration that names no static peer at all is therefore enough to accept members, which is the shape a route server has.

When a static peer and a dynamic group share one socket, Ze attributes each connection by remote address. A static peer whose address is inside the group's range keeps its own session and its own settings. A reload that adds a group opens a listener for it without restarting the others.

### Plugin configuration reaches the members

A per-peer plugin setting stated on the group is delivered to its members. Ze resolves a member's config by address first and by its group second, so a member that states its own value keeps it. This covers the RFC 9234 role gates and the Role capability, the RPKI action, the RFC 7999 blackhole agreement, and the community policy.

See the [BGP Role](configuration-bgp-role) page for the role side.

### Reload

A configuration reload leaves a member's session up when its settings did not change. Ze removes a member only when its group is gone, when its address left every range, or when the group template would now build different settings for that one address.

A wider `range` or a raised `max-peers` changes nothing a running member holds, so neither bounces a session. A member whose template changed is removed and rebuilt, so the next connection is accepted under the new settings.

See [bgp-rs](bgp-rs) for the route server plugin configuration.

## Common problems

- Validation fails with "required field missing": one of `connection/remote/ip`, `session/asn/remote`, or `session/asn/local` is not set anywhere in the inheritance chain. "local ip is required" asks for `connection/local/ip`, which takes an address or `auto`.
- Ze refuses to start with "prefix maximum required": every negotiated address family must have a `prefix { maximum }`. Add it under `session/family/<afi-safi>/prefix`.
- The session is Established and no route passes: an EBGP peer exchanges none in a direction that has no import or export policy. Add the `filter` block.
- The peer stays down with `state-reason` `filter-data-wait`: run the command `reason-detail` names. See [Waiting for filter data](#waiting-for-filter-data).
- Session bounces immediately after Established: check `show bgp peer | limit name <name> | capabilities` for capability mismatches and the log for the peer's NOTIFICATION code.
- Session never makes it past Active: TCP is not getting through. Check `connection/md5/password`, the source IP that `connection/local/ip` resolves to, and any `connection/ttl` or firewall rules in the path.

## See also

- [Route filters](redistribution) for import/export filter chains.
- [Policies](policies) for what the policy surface covers.
- [Route reflection](route-reflection) for the route server model and iBGP RR context.
- [Configuration overview](overview) for the YANG model and the commit workflow.
- [Quick start](quick-start) for the shortest path to a session.
- [ExaBGP migration](exabgp-migration) if you are converting an existing config.

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md), [main/docs/guide/bgp-peering.md](https://github.com/ze-software/ze/blob/main/docs/guide/bgp-peering.md), the `ze-bgp-conf.yang` schema, and [main/docs/features/bgp-protocol.md](https://github.com/ze-software/ze/blob/main/docs/features/bgp-protocol.md).
