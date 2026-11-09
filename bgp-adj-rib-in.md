> **Pre-Alpha.** This page describes behavior that may change.

Per-peer Adj-RIB-In store with raw hex replay for forensic analysis and route server convergence.

## Category

Storage.

## Configuration

```text
plugin {
    internal adj-rib-in { use bgp-adj-rib-in }
}

bgp {
    peer upstream {
        attach process adj-rib-in { receive [ update-received state ]; }
    }
}
```

`receive [ update-received state ]` captures every UPDATE the peer sends as raw bytes, plus the peer state transitions needed to know when a session is usable. A plain `update` also feeds the UPDATEs Ze sends, which the store does not need.

## Behaviour

The plugin stores received UPDATEs as raw hex keyed by peer and prefix. Nothing is parsed or re-encoded on the way in: the cache is the wire bytes exactly as they arrived.

Two use cases:

- **Forensic replay.** After an incident, dump the raw stored updates with `show bgp adj-rib-in` (`show bgp adj-rib-in status` for the counts). The bytes are identical to what the peer sent, which is the ground truth for "did this peer actually send this route". One gap: an UPDATE an ingress filter denies never reaches the store, so it holds the post-policy routes, not every route the peer sent (RFC 7947 Section 2.1 is not met yet).
- **Route server convergence.** When a peer reconnects to a route server, the server replays the stored updates from every other peer. `bgp-adj-rib-in` is what makes that replay possible.

The plugin also provides the validation gate for RPKI: when `bgp-rpki` is loaded, the adj-rib-in holds pending routes until validation returns. The gate fails closed: where its lookup is absent, a route is not admitted. When the plugin runs forked, the gate answers through its command (`request bgp adj-rib-in accept-routes`, `reject-routes`), and validation changes arrive through the SDK subscription rather than the in-process bus. A late reader learns each gate's state on query.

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

## Source

`main/internal/component/bgp/plugins/adj_rib_in/`
