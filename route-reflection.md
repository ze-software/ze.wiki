> **Pre-Alpha.** This page describes behavior that may change.

Ze operates as both a route server (RFC 7947) and an iBGP route reflector (RFC 4456). Route serving is the `bgp-rs` plugin: it forwards received routes between the peers marked `session/rs-client true`, with zero-copy wire optimization when peers share an encoding context. iBGP route reflection is the `bgp-rr` plugin together with a session-level option (`session/route-reflector-client` plus `session/cluster-id`) that turns an iBGP peer into a reflector client and applies the RFC 4456 rules (ORIGINATOR_ID, CLUSTER_LIST, client vs non-client forwarding).

This page covers both. Pick the mode that matches the deployment: a route server at an IXP or transit exchange, or a route reflector inside an autonomous system.

## iBGP route reflection (RFC 4456)

An iBGP peer is turned into a reflector client by setting `session/route-reflector-client true;` on it. Ze will then apply the RFC 4456 forwarding rules to routes learned from that peer: routes from a client are forwarded to all other peers (clients and non-clients), routes from a non-client are forwarded to clients only, and the ORIGINATOR_ID plus CLUSTER_LIST attributes are handled automatically. The [`bgp-rr`](bgp-rr) plugin does the forwarding. Ze does not load it by itself, so declare it as a bus endpoint.

```text
bus {
    endpoint bgp-rr { internal bgp-rr; }
}

bgp {
    router-id 10.0.0.254;
    session { asn { local 65000; } }

    group clients {
        connection { local { ip 10.0.0.254; } }
        session {
            asn { remote 65000; }        # iBGP: same AS
            route-reflector-client true;
            cluster-id 10.0.0.254;       # optional; defaults to router-id
            family { ipv4/unicast { prefix { maximum 1000000; } } }
        }
        peer client-a { connection { remote { ip 10.0.0.1; } } }
        peer client-b { connection { remote { ip 10.0.0.2; } } }
    }
}
```

`cluster-id` belongs on a group or a peer. Ze refuses it directly under `bgp { session { } }`.

### What Ze does on reflected routes

- **ORIGINATOR_ID.** Set to the source peer's Router ID if the attribute is absent on ingress. If it is already present (the route has been reflected before), the existing value is preserved.
- **CLUSTER_LIST.** Prepended with the local cluster ID (from `session/cluster-id`, falling back to `bgp/router-id`). If CLUSTER_LIST is absent on ingress it is created. Existing values are preserved.
- **Link-local next hops.** A link-local-only IPv6 next hop is reflected only to a client that shares a connected subnet with the advertiser, or whose next-hop mode rewrites it to Ze's own address. Every other client gets a withdrawal and a warning line. See [Link-local next hop](bgp-llnh).
- **Loop detection.** On ingress, if ORIGINATOR_ID matches the local Router ID, or the local cluster ID is in CLUSTER_LIST, the route is treated as a loop and dropped. This is the RFC 4456 Section 8 check and runs as part of the built-in loop-detection filter (see [route filters](redistribution#loop-detection)).
- **CLUSTER_LIST cluster-id.** If you set `session/cluster-id` on the peer, the same value is used for egress prepending AND ingress loop detection. Ze keeps the two in sync automatically, so you only need to configure it once.
- **Unresolvable source refused.** A forward whose source peer cannot be resolved is refused rather than sent. Every reflection rule above is derived from the source: with a zero-valued source, reflection suppression never fires, ORIGINATOR_ID and CLUSTER_LIST are never injected, and the identifier would be `0.0.0.0`, which is never a valid BGP Identifier. Presence in the peer table is not sufficient, because a torn-down-but-present peer has had its router ID cleared. Both forward producers gate on this, including the cached fast path the route server uses.

### Client vs non-client

| Source peer | Destination peer | Forwarded? |
|---|---|---|
| Client | Any iBGP peer (client or non-client) | Yes |
| Non-client | Client | Yes |
| Non-client | Non-client | No (RFC 4456: non-clients rely on the full iBGP mesh to exchange among themselves) |
| eBGP | Any iBGP peer | Yes |

A peer with `route-reflector-client false` (the default) is a non-client. Mixing clients and non-clients on the same reflector is the normal setup for a partial-mesh deployment.

### Multiple reflectors in a cluster

Set the same `cluster-id` on every reflector in the cluster. Ze's CLUSTER_LIST prepend uses that value, and the CLUSTER_LIST loop check on ingress uses the same value, so routes bounce between cluster members only when the cluster ID really is different.

### The shorter CLUSTER_LIST wins the best path

RFC 4456 Section 9 adds one step to the RFC 4271 tie-break rules: "the following rule SHOULD be inserted between Steps f) and g): a BGP Speaker SHOULD prefer a route with the shorter CLUSTER_LIST length. The CLUSTER_LIST length is zero if a route does not carry the CLUSTER_LIST attribute."

Ze prefers the route with the shorter CLUSTER_LIST. It is step 8 of the selection, between the BGP Identifier comparison and the lowest peer address. A route that carries no CLUSTER_LIST attribute counts as length zero. The count saturates at 16383.

The step is `BestStepClusterList` in the code, and the comparison reason an operator reads is spelled `cluster-list-length 1 vs 2`. There is no configuration option. The step is unconditional.

## Route server (RFC 7947)

The route server is the `bgp-rs` plugin. It loads with the `bgp` section and forwards received routes between the peers whose session says `rs-client true`, which is what IXP members expect: the server is a transparent bus and the members run their own policy downstream.

```text
bgp {
    router-id 10.0.0.254;
    session { asn { local 65000; } }
    filter {
        import { final accept; }         # add your own filters before you accept real members
        export { final accept; }
    }

    peer client-a {
        connection {
            remote { ip 10.0.0.1; }
            local  { ip 10.0.0.254; }
        }
        session {
            asn { remote 65001; }
            rs-client true;
            family { ipv4/unicast { prefix { maximum 1000000; } } }
        }
    }

    peer client-b {
        connection {
            remote { ip 10.0.0.2; }
            local  { ip 10.0.0.254; }
        }
        session {
            asn { remote 65002; }
            rs-client true;
            family { ipv4/unicast { prefix { maximum 1000000; } } }
        }
    }
}
```

Two parts of this example are easy to miss:

- **`rs-client true`.** Without it a peer is an ordinary BGP peer. `bgp-rib` advertises to it, and the route server does not.
- **The `filter` block.** Clients are external peers, and RFC 8212 does not exempt a route server. A direction with no explicit policy exchanges no routes.

There is no plugin to declare and nothing to attach. `bgp-rs` does the forwarding, and `bgp-adj-rib-in`, which it brings with it, stores received routes so they can be replayed when a peer reconnects. `attach process` is retired and Ze refuses it: see [Programs and the message bus](peers#programs-and-the-message-bus).

### A route server without per-peer entries

An IXP route server can take its members from a [dynamic peer group](peers#dynamic-peer-groups) instead of a `peer` block for each one. The group opens its own listening socket, so a configuration that names no static peer still accepts members, and a member inherits the group's `bus` overrides, its families, its filter chains and its per-peer plugin configuration.

```text
bgp {
    group ix {
        connection {
            remote { ip dynamic; connect false; range 198.51.100.0/24; max-peers 500; }
            local  { ip 198.51.100.1; accept true; }
        }
        session {
            asn { local 64500; }
            router-id 198.51.100.1;
            rs-client true;
            family { ipv4/unicast { prefix { maximum 200000; } } }
        }
        role { import rs; }
        filter {
            import { final accept; }
            export { final accept; }
        }
    }
}
```

`role { import rs; }` also inserts the [upstream check](configuration-bgp-role#the-upstream-check) on each member's import chain: a route whose AS path carries one of your transit providers' ASNs is rejected.

A static peer whose address falls inside the range keeps its own session and its own settings.

### Forwarding and destination election

Receive validation and each destination's export policy apply before a route can reach a client. ADD-PATH destinations retain distinct paths, so every downstream makes its own best-path decision. At a destination without ADD-PATH only one path per prefix can be held, and with `bgp-rib` loaded that path is the one the `bgp-rib` election picks: the first route of a prefix is written as it arrives, and when another source announces a prefix the destination already holds, the election decides rather than the newest arrival.

The destination session's final writer remembers, for each route and outgoing ADD-PATH identifier, the source peer and received path that last advertised it. A received withdrawal removes only that owner's route; a withdrawal from another source cannot erase a replacement or a locally originated route. When the owner withdraws, a destination without ADD-PATH receives the best remaining route from another source, or the withdrawal when none remains: when B announces a prefix, then A announces it, then A withdraws it, the client keeps B's route. Without `bgp-rib` the withdrawal is sent as before and a warning names the missing plugin. A policy-generated withdrawal is sent only to a client that was advertised the route (RFC 4271 Section 3.1).

A source that leaves is reconciled through the same election, for the route server and the reflector alike: a client holding the departed source's route gets the best remaining one, or the withdrawal; a client holding another source's route is sent nothing. Toward an ADD-PATH destination the departure withdraws only the departed source's identifiers, under the identifier Ze sent (RFC 7911 Section 2). A labeled or VPN route that carried several labels is withdrawn with the single Compatibility field 0x800000 (RFC 8277 Section 2.4). If the RIB cannot establish truthful sent ownership, the affected destination session is reset rather than left with routes that should have been withdrawn.

When `bgp-gr` retains a departed source's family, both the route server and the reflector leave that family's routes in place through the restart (RFC 4724 Section 4.2), until `bgp-rib` purges them at Restart Time expiry, End-of-RIB or `release-routes`. See [Graceful restart](graceful-restart#retention-verdict-for-the-reflector-and-route-server).

The combination of the route server model and ADD-PATH is what lets every downstream make its own best-path decision. Without ADD-PATH you can only forward one path per prefix to each client; with ADD-PATH every path is available. See [ADD-PATH](add-path).

### Zero-copy forwarding

When two peers negotiate identical capabilities (same ADD-PATH mode, same ASN format, same extended-message support), they share the same encoding context, identified by a `ContextID`. Routes between peers with matching contexts are forwarded as raw wire bytes: no parse, no rebuild, no allocation. The reactor looks up the cached message, confirms the contexts match, and ships the bytes straight back out.

This is the fast path and the reason a route server with many identically-configured clients runs well on Ze. When contexts differ (for example, one peer without ADD-PATH forwarding to one with ADD-PATH), a progressive build walks the cached attributes and re-encodes for the destination.

For a session configured as a route-server client, received optional attributes are retained for transparent redistribution, unknown transitive and unknown non-transitive ones included, and the route server adds no Partial bit on client redistribution. Ordinary sessions still mark unknown transitive attributes Partial and discard unknown non-transitive ones; forwarding from a client to an ordinary peer applies those rules to a separate outgoing copy, never to the bytes shared with other clients.

### Forwarding workers and congestion

Each destination peer has its own long-lived forwarding worker goroutine with a buffered channel. When a destination peer is slower than the update rate, the channel absorbs short bursts (its depth is `environment { reactor { forward-queue-size } }`). If the channel fills, items go into a per-worker overflow buffer, and the worker fires a congestion event visible in logs and Prometheus.

The overflow uses a two-tier pool. Per-peer pools (64 slots) absorb steady-state traffic. A shared MixedBufMux pool, auto-sized from peer prefix maximums or overridable via `ze.fwd.pool.size`, bounds overflow memory across every peer. Routes are never dropped: missing a route update is worse than using extra memory. When a peer catches up and the channel drains below 25 %, congestion clears.

The Prometheus metrics that show this behaviour:

| Metric | Meaning |
|---|---|
| `ze_bgp_pool_used_ratio` | Global overflow pool utilisation. |
| `ze_bgp_overflow_items{peer}` | Items in a per-destination overflow buffer. |
| `ze_bgp_overflow_ratio{source}` | Per-source overflow ratio. |

If `ze_bgp_pool_used_ratio` is above 0.8 in steady state, you are close to congestion teardown and should investigate which peer is lagging.

### Convergent replay

When a peer reconnects, the route server replays the eligible stored routes of the other peers:

1. **Full snapshot replay** of every family except FlowSpec, from the Adj-RIB-In.
2. **Delta loop** that catches routes received during the replay.
3. **FlowSpec replay** of the currently authorized rules, from `bgp-rib`.
4. **End-of-RIB** sent when the replay has caught up.

A route the import policy denied is never replayed, although `bgp-adj-rib-in` keeps it for inspection on a route-server client (RFC 7947 Section 2.1). While the replay runs, Ze holds the live forwards for that peer in its queue, so an older stored route cannot overwrite a newer one.

### Plugin bindings

`bgp-rs` and `bgp-adj-rib-in` register the messages they need when they load, so a peer needs no `bus` block. If you write one, keep these:

| Plugin | Receives from the peer | Sends to the peer |
|---|---|---|
| `bgp-rs` | `bgp:update` and `bgp:open`, received direction only, and `bgp:state` | `bgp:update` |
| `bgp-adj-rib-in` | `bgp:update` and `bgp:update-filtered`, received direction only, and `bgp:state` | nothing here: the route server or reflector sends the replay |

The received direction is not a preference. A route server that also receives the UPDATEs Ze sends deadlocks: forwarding one raises the sent event that the forward is waiting on.

A peer's `send > to` list that names `bgp-rs` or `bgp-rr` must also name `bgp-adj-rib-in`, or the commit is refused.

Without `bgp-adj-rib-in` a client that connects gets no existing unicast routes, only FlowSpec rules, and `ze doctor` warns about it.

### rs-fast-path grants

`behavior { rs-fast-path true; }` forwards in place of `bgp-rs`, so it obeys the same bus permissions, which every peer grants by default. Only a `bus` block that narrows a peer can take them away:

- A source peer that does not deliver received `bgp:update` messages to the route server is not relayed at all.
- A destination peer that does not accept `bgp:update` from the route server is handed back to `bgp-rs`, whose forward is refused and logged as `send refused`.

Ze logs one warning as the session of such a peer comes up, under `doctor-bgp-route-server-not-attached`, naming the missing direction and the command that fixes it. `ze doctor` reports the same finding from the configuration before the daemon starts. The usual fix is to remove the `bus` override.

### Removing a client's last import policy

When a commit removes the last accepting import policy of an established EBGP peer, RFC 8212 Section 3 makes that peer's routes ineligible. Ze keeps the session up and invalidates the routes in place under a prepare, apply, abort and finalize transaction: the copies the reflector sent to its clients are withdrawn by `bgp-rib` on apply and re-announced on abort. A phase whose work does not finish before the transaction's deadline fails, naming the peer, and the transaction rolls back.

### Cache commands

Routes in transit are exposed through the cache surface.

| Command | Description |
|---|---|
| `show cache` | List cached messages. |
| `request cache retain <id>` | Prevent cache eviction. |
| `request cache release <id>` | Release a cached message. |
| `request cache expire <id>` | Remove a cached message immediately. |
| `send bgp <selector> cached <id>` | Forward a cached message to the peers the selector matches. |

Use these when you want to inspect or reroute a specific cached message. They are more of a debugging surface than a day-2 operator tool, but they are the mechanism that lets a plugin take control of forwarding decisions for a specific UPDATE.

A plugin that runs `send bgp <selector> cached` reaches only the peers whose bus filter accepts `bgp:update` from it. An operator command is not gated: AAA checks the operator before dispatch.

`show bgp rs` reports the route server itself, with `| status`, `| summary` and `| limit peer <selector>`.

### Without `bgp-rs`

Ordinary BGP transit needs neither `bgp-rs` nor `bgp-rr`. `bgp-rib` advertises the selected learned routes, and its default bus permissions admit it on every peer. A `bus` block that narrows a peer must keep them for `bgp-rib`: received updates and state from a source; state, refresh and sent updates from a destination, which must also accept updates. Each destination peer also needs an explicit export policy that accepts learned routes. An absent export policy rejects learned routes (raising `doctor-bgp-learned-export-no-policy` on internal peers or `doctor-bgp-rfc8212-no-policy` on external peers), while locally originated announcements keep their separate policy rules.

Use `bgp-rs` for an explicit route-server role or `bgp-rr` for a route-reflector role. Those roles keep their own route population and replay behavior.

## Route reflection vs route server

| Aspect | Route reflector (RFC 4456) | Route server (RFC 7947) |
|---|---|---|
| Intended topology | iBGP inside an AS | eBGP between members at an IXP |
| Paths a client receives | The elected path per prefix, or all paths with ADD-PATH | The elected path per prefix, or all paths with ADD-PATH |
| Modifies NEXT_HOP | By default yes on eBGP → iBGP borders (routable inside AS) | No, forward unchanged (RFC 7947) |
| Adds ORIGINATOR_ID / CLUSTER_LIST | Yes | No |
| Config knob | `session/route-reflector-client`, `session/cluster-id` | `session/rs-client` |
| Plugin | `bgp-rr`, declared under `bus { endpoint }` | `bgp-rs`, loaded with `bgp` |

Pick based on intent: if you want to distribute routes inside an AS without a full iBGP mesh, it is a route reflector. If you want a transparent route exchange where members build their own RIBs from every available path, it is a route server.

## See also

- [ADD-PATH](add-path) for the capability that makes route servers useful.
- [Peers: Session policy](peers#session-policy) for the `route-reflector-client`, `cluster-id`, and `next-hop` knobs.
- [BGP peers](peers) for the surrounding peer configuration.
- [Route server blueprint](route-server-at-an-ixp) for an end-to-end worked example.
- [Route filters](redistribution) for the loop-detection filter that enforces RFC 4456 Section 8 checks.

> Adapted from [main/docs/guide/route-reflection.md](https://github.com/ze-software/ze/blob/main/docs/guide/route-reflection.md).
