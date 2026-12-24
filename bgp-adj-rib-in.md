> **Pre-Alpha.** This page describes behavior that may change.

Per-peer Adj-RIB-In store with raw hex replay for forensic analysis and route server convergence.

## Category

Storage.

## Configuration

Nothing to declare in the usual case. The `bgp` section loads RPKI validation, which needs this store and loads it too. To name the instance yourself, or to run it where RPKI is not loaded, declare an endpoint:

```text
bus {
    endpoint adj-rib-in {
        internal bgp-adj-rib-in;
    }
}
```

By default the store receives every UPDATE each peer sends as raw bytes, the UPDATEs an import filter denied on route-server client sessions, and the peer state transitions needed to know when a session is usable. A peer needs no `bus` block for this. If you narrow a route-server client's `bus` `send > to` list to one that names `bgp-rs`, name `bgp-adj-rib-in` too, or Ze refuses the commit.

## Behaviour

The plugin stores received UPDATEs as raw hex keyed by peer and prefix. Nothing is parsed or re-encoded on the way in: the cache is the wire bytes exactly as they arrived.

Two use cases:

- **Forensic replay.** After an incident, dump the raw stored updates with `show rib bgp | adj-rib-in` (`show rib bgp | adj-rib-in | status` for the counts). The bytes match what the peer sent, which provides ground truth for what the peer advertised. On route-server client peers (`rs-client true`), `bgp-adj-rib-in` also receives `bgp:update-filtered` and retains ingress-denied UPDATEs pre-policy (RFC 7947 Section 2.1). Those entries carry `"filtered": true` and `"filter-step"` (naming the denying ingress step), appear in `filtered-routes` in the status answer, and increment the per-peer `ze_adjribin_routes_filtered{peer}` gauge. Denied routes are never replayed or selected, and explicit withdrawals or peer down clear them.
- **Route server convergence.** When a peer reconnects to a route server, the server replays the stored updates from every other peer. `bgp-adj-rib-in` is what makes that replay possible.

The plugin also provides the validation gate for RPKI: when `bgp-rpki` is loaded, the adj-rib-in holds pending routes until validation returns. The gate fails closed: where its lookup is absent, a route is not admitted. When the plugin runs forked, the gate answers through its command (`request bgp adj-rib-in accept-routes`, `reject-routes`), and validation changes arrive through the SDK subscription rather than the in-process bus. A late reader learns each gate's state on query.

## Opt-in pre-policy received route storage

For ordinary peers (not only `rs-client true` sessions), you can retain an independent copy of original routes before any import filter changes or rejects them by enabling `bgp { pre-policy-rib }`. This view is strictly read-only and never installs or advertises routes. It requires `bgp-adj-rib-in` to run in the daemon process.

```text
bgp {
    pre-policy-rib {
        maximum-paths 32768;
        maximum-wire-bytes 33554432;
        peer upstream {
            family [ ipv4/unicast ];
        }
    }
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `maximum-paths` | uint32 (1 to 262144) | `32768` | Maximum total retained paths shared across all watched peers and families. Each ADD-PATH path counts once. |
| `maximum-wire-bytes` | uint32 (1024 to 268435456) | `33554432` | Maximum retained octets for NLRI, attributes, next hop, and route identity bytes combined. |
| `peer <name>` | list (1 to 4096) | required | Exact peer name or transport IP address to observe. |
| `peer/family` | leaf-list (min 1) | required | Registered address families whose incoming routes are copied before import policy. |

If the shared pool cannot record a path, the view marks that family's coverage as `incomplete` until a complete new exchange finishes.

Inspect retained pre-policy routes with `show rib bgp | pre-policy`:

```text
ze> show rib bgp | limit peer upstream | limit family ipv4/unicast | pre-policy
ze> show rib bgp | limit exact 192.0.2.0/24 | pre-policy
```

The filters are `| limit peer <selector>`, `| limit asn <asn>`, `| limit family <afi/safi>`, and `| limit exact <prefix>`. The command returns a document with three top-level keys:

- `coverage`: overall `complete` boolean and per-family entries (`peer`, `peer-name`, `family`, `status`, `retained-paths`), where `status` is `complete`, `incomplete`, `refreshing`, `awaiting-initial-routes`, `awaiting-full-refresh`, or `no-observed-session`.
- `selection-totals`: `prefix-count` and `path-count` for the matching selection.
- `routes`: sorted list of retained pre-policy paths with decoded attributes and next hops.

## Re-validation of an installed route

A validation decision that names a route the store already holds is applied to that route, not filed as an early decision. An accept rewrites the validation state in place and KEEPS the route's sequence number, because the wire bytes did not change and a new number would re-send the route to every peer replaying from a cursor. A reject keeps the route with its received attributes and validation state, but marks it ineligible: it cannot be selected, exported, or forwarded, and any advertisement of it is withdrawn. A later decision that admits the same path makes it eligible again, with no new UPDATE and no route refresh.

The early-decision slot stays for what it is named after: a decision that arrives BEFORE its route. Reading only the pending map sent every re-validation there, so a route validated against an empty VRP set kept its arrival state for the life of the session, and a route that later became Invalid stayed installed under `invalid reject`.

## Losing an import policy (RFC 8212)

An EBGP session with no explicit import policy uses none of the routes it receives (RFC 8212 Section 3). When a reload removes the last import policy of a peer whose session is up, `bgp-adj-rib-in`, `bgp-rib` and `bgp-rs` each run a four-phase transaction for that source: prepare pins the stored routes, apply marks every route stored at or below the captured point ineligible in place (not replayed, not selected), abort puts them back, and finalize removes them. No route is copied, and a route the source withdrew or replaced in the meantime is never restored.

## Replay cursors

The replay is driven by a resume cursor, not a bookmark. The caller passes the first sequence it still wants, and the plugin returns the last sequence it delivered, so the caller must resume from one past that. A delta replay whose cursor is fed straight back re-relays its boundary route on every iteration, which is what happened until the parameter and the return value were given distinct meanings.

Replay is bounded by the route server's [peer-up cut](bgp-rs#the-peer-up-cut), carried as presence plus value: supplying a maximum message id of zero bounds the replay at zero, and omitting it means unbounded. Zero is the ordinary value of that cut (the route server has seen no UPDATE yet), so treating it as "no cut" made the bound fail open and delivered every UPDATE on both rails.

When the route server or the route reflector claims the `bgp-peer-up-replay` role, `bgp-adj-rib-in` stands its own peer-up replay down, and that plugin relays the replay and revalidation itself. It learns that from the Stage-2 configure callback, which completes before any peer starts. Deriving it later raced session establishment, and both plugins replaying produced byte-identical duplicate UPDATEs.

Replay carries announcements only: a withdrawal deletes the entry, so nothing is left to replay. That is why a replayed announce arriving after a live withdrawal, before the cut existed, could resurrect a withdrawn route.

A peer-up replay is chunked by an upper bound on the serialized bytes of one chunk, not by a route count. A route count does not bound bytes: the stored next hop and attribute block are carried as hex, which is twice their binary size, and a peer sending large communities or long AS_PATHs can make one route's share of a chunk much larger than another's. Chunking by count let one chunk cross the plugin IPC frame ceiling, which refuses an oversized frame whole and lost every route in that chunk at once.

## What a stored route keeps

A stored route keeps the ADD-PATH Path Identifier and the whole next hop field exactly as the source framed it, not a value re-derived from either.

The stored next hop is the field's own bytes: a legacy NEXT_HOP attribute stores one 4- or 16-octet address, but a family carried in MP_REACH_NLRI stores whatever that attribute's Network Address of Next Hop held, which for RFC 2545 Section 3 form 2 is 32 octets, a global address followed by a link-local one. Reading only the first 16 octets of that field reached the store as the global address alone, so a route relayed from storage carried a shorter next hop than the same route relayed live, and a peer that took the replayed copy lost the link-local next hop it resolves on its own link.

A route from an ADD-PATH source keeps its Path Identifier rather than being refused. The identifier is stored once, on the route, separately from the NLRI bytes, because zero is a legal identifier and cannot double as "no identifier stored." Earlier, a stored route from any ADD-PATH source was refused for replay entirely, so a peer-up replay from an ADD-PATH source delivered nothing to any destination, ADD-PATH or not.

## Interactions

- `bgp-rpki` uses the plugin's validation gate to hold pending routes.
- `bgp-rs` and `bgp-rr` read from the plugin during the convergent replay on peer reconnect.
- `bgp-rib` receives the validated updates for best-path selection.

## See also

- [bgp-rib](bgp-rib) for the store that elects the best path.
- [bgp-rs](bgp-rs) for the route server that replays from this store.
- [RPKI](rpki) for the validation gate.

## Source

`main/internal/component/bgp/plugins/adj_rib_in/`

> Adapted from [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md) and [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
