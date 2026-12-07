> **Pre-Alpha.** This page describes behavior that may change.

The mandatory BGP RIB store and best-path selection engine. Retains eligible sent history in process memory for peer reconnects, not across daemon or RIB plugin restarts.

## Category

Storage.

## Configuration

BGP loads `bgp-rib` automatically. Bind it to peers to grant event delivery and UPDATE sends:

```text
bgp {
    peer upstream {
        connection { remote { ip 10.0.0.1; } }
        session    { asn { remote 65001; } }
        attach process bgp-rib { receive [ update state refresh ]; send [ update ]; }
    }
}
```

`receive [ update state refresh ]` delivers both received and sent UPDATEs, peer state and refresh events. `send [ update ]` authorizes UPDATE sends, including reconnect replay. Automatic loading grants neither subscription nor export authority. A selection-only received/state binding does not retain sent history or authorize replay. Source peers must feed received UPDATEs and state to the same RIB so it can validate forwarded history. If the configuration explicitly names a RIB instance, bind that name instead of creating a second instance.

## Behaviour

`bgp-rib` stores routes per prefix per family and runs RFC 4271 section 9.1.2 best-path selection when multiple paths exist for a prefix. N-way multipath is supported: when `bgp/multipath` is configured with `maximum-paths` and `relax-as-path`, multiple equal-cost paths are selected and installed. The output is fed to `sysrib` (unified Loc-RIB) for cross-protocol admin-distance selection and then to `fib-kernel` and/or `fib-vpp` for forwarding table installation. BGP labeled-unicast (SAFI 4) routes arbitrate in the same unicast Loc-RIB table as SAFI 1 routes, so a better-ranked BGP labeled-unicast route wins cleanly against OSPF, IS-IS, static, RSVP-TE, and LDP bindings. The best-path order is LOCAL_PREF, AIGP (RFC 7311 Section 4.1, see [AIGP](bgp-aigp)), AS_PATH length, ORIGIN, MED (same neighbour AS only), eBGP over iBGP, lowest resolved interior distance to the next hop, lowest BGP Identifier of the advertising peer, shortest CLUSTER_LIST (RFC 4456 Section 9, see [route reflection](route-reflection#the-shorter-cluster_list-wins-the-best-path)), lowest peer address.

When candidates tie under multipath selection, the winner and its equal-cost sibling next hops both go into the shared Loc-RIB, and the system RIB emits one ECMP group to the active FIB backend. A membership-only change, such as one equal-cost peer going away, updates the installed group without the winning peer having to change. `show rib` reports the primary `next-hop` plus an `ecmp-paths` array; the two together are the complete installed next-hop set.

### Ordinary BGP transit

Without `bgp-rs` or `bgp-rr`, `bgp-rib` still advertises selected learned routes between ordinary peers when the same `bgp-rib` instance receives routes from the source and holds send permission for the destination. Each destination must have an explicit export policy that accepts the route.

An internal peer with no export policy rejects learned routes and triggers the `doctor-bgp-learned-export-no-policy` warning in `ze show doctor`. Local announcements to that internal peer remain permitted under their separate policy rules. External peers without an export policy reject all outbound routes under RFC 8212 (`doctor-bgp-rfc8212-no-policy`).

### SRv6 Service SID resolvability

Before best-path selection, `bgp-rib` enforces RFC 9252 Sections 5 and 6 SRv6 Service SID resolvability by default. SRv6 Service SID extraction scopes VPN and L3 families to the RFC 9252 SRv6 L3 Service TLV and EVPN to the SRv6 L2 Service TLV with no cross-type fall-through. Every received path carrying a valid SRv6 Service SID must resolve its reconstructed 128-bit Service SID in the Loc-RIB before competing for best path. Unresolvable paths stay in Adj-RIB-In, appear in `show bgp rib | match srv6-sid-unresolvable` with `"srv6-sid-resolvable": false` and `"ineligible-reason": "srv6-sid-unresolvable"`, and raise `doctor-bgp-srv6-sid-unresolvable` in `ze show doctor`. When a covering IPv6 locator route appears, the retained path re-enters selection automatically.

You can bypass this pre-selection reachability check at `bgp`, `group`, `peer`, or `group/peer` scope, globally or per address family, using `srv6-sid-resolvability`:

```text
bgp {
    group rr-clients {
        srv6-sid-resolvability {
            ignore true;
            family ipv4/mpls-vpn {
                ignore false;
            }
        }
    }
}
```

The most specific scope wins: peer family overrides peer, then group family, group, global `bgp` family, global `bgp`, and the strict default (`false`). Reloading or rolling back this setting re-evaluates retained routes immediately without waiting for another UPDATE. Setting `ignore true` never bypasses RFC 9252 Section 7 SID validity or RFC 4271 `NEXT_HOP` resolvability, and `sysrib` still guards single-SID FIB installation.

### A route naming this speaker is not a candidate

RFC 4271 Section 5.1.3 states that a BGP speaker shall not install a route with itself as the next hop, because the route tells it to forward through itself. Ze removes such a route from best-path candidacy rather than refusing it at install, so a sound alternative still wins instead of the prefix being blackholed. That is what Section 9.1.2 already does with a next hop it cannot resolve.

Before ranking, the RIB excludes a next hop that cannot resolve, and for CIDR routes it also resolves against the routing table that would result from installing that candidate, previewed through the Loc-RIB's import policy, administrative distance and selection rules without storing anything. A candidate whose next hop would resolve through the route itself is excluded, while a more-specific interior route and a preferred connected or static route for the same prefix still resolve it. Unresolved paths stay in Adj-RIB-In: when next-hop reachability changes, selection runs again, so a reachable alternative replaces the winner, and restored reachability can select the retained path without another UPDATE.

"Itself" is the set of local addresses of the sessions this speaker holds, derived from the peer metadata the RIB already receives on every peer event and rebuilt when a session is added or removed. There is no second source of truth and no host-interface read.

Only Adj-RIB-In entries are tested, so every candidate is a route another speaker sent. Static, connected and redistributed routes never enter that map and are untouched. Each exclusion logs the peer, the next hop, the family and the section, so a missing route is visible rather than silent.

### The next hop `show` renders

`show bgp rib best` and `show bgp rib received` read the legacy IPv4 NEXT_HOP attribute (type 3) first, then fall back to the next hop stored in MP_REACH_NLRI. Every IPv6 unicast route and every RFC 5549 extended next hop carries its address in MP_REACH only, so without the fallback those routes printed no next hop at all. For IPv4 and IPv6 MPLS-VPN routes, `show bgp rib best` decodes MPLS label stacks and 8-octet Route Distinguishers to display each prefix as `<RD> <prefix>` (such as `65001:100 10.0.0.0/24` and `65001:100 2001:db8::/48`).

The RIB uses a two-level `ribInPool` keyed by ProtocolID, enabling multi-source support. BGP peers and BMP-monitored peers store routes under separate ProtocolIDs, so best-path selection only iterates real BGP routes while BMP routes are visible through the looking glass without additional filtering.

Internally, the RIB uses BART (Binary Adaptive Radix Tree) storage with per-family NLRI split registry. Non-CIDR families (EVPN, FlowSpec, etc.) get an opaque-map backend. `bestPathRecord` is packed into uint64 with a shared cross-family interner for memory efficiency. The Loc-RIB shards by prefix hash and the peer-keyed map lock is split from the main RIB mutex to keep it off the hot path.

`bgp-rib` runs in process or forked. A forked RIB publishes best changes and answers replay through the SDK, and its FlowSpec gate answers through its command. A late reader learns each gate's state on query.

With ADD-PATH `limit { receive N; }` (PATHS-LIMIT), a destination with fewer slots than candidate paths gets the paths the RIB ranks highest; see [ADD-PATH](add-path). When ADD-PATH source-DOWN recovery targets a destination peer with no sent-route inventory tracked in `bgp-rib`, Ze logs a warning and raises `doctor-bgp-recovery-destination-untracked` so operators know stale routes may remain until the peer attaches to `bgp-rib` or resets.

When a reload removes the last import policy of an EBGP peer whose session is up (RFC 8212 Section 3), the RIB takes the source's stored paths out of candidacy in place, withdraws the forwarded copies they own, and re-elects each prefix. If the transaction aborts, the paths come back and are announced again; when it finalizes, they are removed.

The plugin also handles the RIB half of Graceful Restart: holding stale routes during a peer restart, clearing them on EOR, and purging any that did not come back.

### Compact ribOut storage

The per-peer Adj-RIB-Out (ribOut) retains the sent revision, an attribute pool handle, stale state and source identity for each native route/path. Wire attributes are deduplicated in the shared `pool.RibOut`; the full `*Route` is reconstructed only on cold paths such as replay, show and refresh. Forwarded history records the source-Peer incarnation and received path independently of the destination's ADD-PATH encoding, so replay can validate the original received revision rather than restore a route by prefix alone.

The bytes packed into that entry are guarded on what actually parsed, not on the length of the event slice that arrived. COMMUNITIES, EXT_COMMUNITIES, and LARGE_COMMUNITIES each drop a string they cannot read; a slice whose members all fail to parse used to still get a well-formed attribute header with a zero-length value packed into the interned ribOut bytes, which RFC 4271 Section 4.3 makes malformed and RFC 7606 has a conforming peer treat as a withdrawal, or reject with a NOTIFICATION, when that route replays on reconnect. Each attribute is now packed only when at least one member of it parsed.

### Route replay on reconnect

The plugin keeps sent history when a peer disconnects and attempts to restore eligible routes on peer-UP. This is process-memory reconnect recovery, not a disk snapshot. A daemon or RIB plugin restart loses that history.

A peer's **first** session is not replayed. Its Adj-RIB-Out is empty by definition (RFC 4271 Section 3.2), so anything recorded there when the peer-up event is processed is this session's own send, arriving early because the forward's sent event is processed before the state event. Replaying it produced a duplicate that also lacked `ORIGINATOR_ID`, `CLUSTER_LIST`, and the LLGR depreference. Re-established sessions, the case the replay exists to serve, are unaffected.

Forwarded history must still match the source-Peer incarnation, received path and message revision in the authoritative RIB. Native NLRI identity and ADD-PATH identity are preserved. Missing source provenance does not make a route local: locally originated history is identified explicitly. Config-static routes come from the reactor's current configuration, not old sent history.

The replay and its completion report carry the `initial-replay` session token captured from the peer-UP event. A stale or closed Initial replay session cannot authorize a write on a replacement session. Restoration cannot overwrite a route already accepted on the new session. A readiness report means the replay attempts finished, not that every historical route reached the wire. `clear bgp rib out` is same-session refresh, not Initial replay authority.

### Migrating from bgp-persist

The `bgp-persist` plugin has been removed. Delete its `plugin { internal <name> { use bgp-persist } }` declaration, or its external invocation. Replace each peer attachment to that instance with the `bgp-rib` binding shown above. No replacement `internal`/`use` block is required because BGP loads the mandatory RIB automatically. If a named RIB binding already exists, merge the required grants into it.

There is no configuration alias, replacement cache command or separate persistence store. This migration restores eligible sent history on peer reconnect only; it does not add durable recovery across daemon or plugin restarts.

### `show bgp rib` answers flat rows

`show bgp rib` answers one envelope holding a flat `routes` array: one row per route, and each row carries `peer` and `direction` (`received` or `sent`) as fields. It used to answer an object keyed first by direction and then by peer, which meant a caller had to know the shape to find a route rather than reading a row.

Row order is deterministic and the same whether or not a terminal such as `| json` is on the command: the peer list is sorted once when the pipeline is built, and each peer's own routes come out in the RIB's own sorted order. Earlier, the plain command streamed rows in source order while `| json` re-sorted them by peer, direction, family, and prefix, so the two forms of the same command could answer the same routes in a different order.

For a table too large to hold as one JSON document, the daemon never builds the whole answer in memory first: it walks the RIB and hands rows to the encoder one at a time, which decides from the row count whether to collapse a short answer into one document or keep it a stream. Building the whole document under one lock, the previous approach, both held that lock for as long as the drain took and reached the size ceiling of a single wire message on a full table.

### `show bgp rib` pipeline operators

In addition to `| received`, `| advertised` (`| sent`), `| limit peer <selector>`, `| family`, `| prefix`, `| path`, `| community`, `| covering`, `| exact`, `| count`, `| first`, `| last`, `| histogram`, and `| graph`, `show bgp rib` (and `show bgp peer rib | limit peer <selector>`) supports these pipeline operators:

| Operator | Purpose |
|---|---|
| `\| candidates` | Select accepted learned paths and locally originated route candidates. |
| `\| regexp <regex>` | Match an RE2 regular expression against space-separated decimal AS numbers (also supported on `show bgp rib best`). Quote expressions with spaces or pipes. |
| `\| cidr-only` | Select IPv4 unicast routes whose prefix length differs from their natural classful `/8`, `/16`, or `/24` mask (also supported on `show bgp rib best`). |
| `\| community-list <name>` | Select routes permitted by a configured `policy { community-match <name> }` list. |
| `\| as-path-list <name>` | Select routes permitted by a configured `policy { as-path-list <name> }`. |
| `\| detail <prefix-or-ip>` | Show available paths for one exact prefix, or the longest match per selected family for an IP address, including selection details and advertised peers. |
| `\| totals` | Count distinct destinations and individual matching paths after preceding RIB filters. |

### The best-path walk streams under no lock

`show bgp rib best` walks the RIB the same way: the peer-keyed maps are read once to build the row list, and the lock covering them (`peerMu`) is given back before any row is encoded or written. Each row's attributes are covered by a reference taken from the storage lock, not by holding a lock across the walk, so a route being received on another peer never waits behind an operator draining a full table.

`last N` (`show bgp rib best | last N`) buffers its final N rows before emitting any of them, which puts it outside the guarantee above: it now takes its own reference to each row it holds until it emits it. Without that, every buffered row but the last could be encoded from a pool slot the RIB had already freed and possibly reused for a different route's attributes.

## Metrics

Registered via `ConfigureMetrics`. Includes both route counts and attribute-pool statistics.

| Metric | Type | Meaning |
|---|---|---|
| `ze_rib_routes_in_total` | gauge | Total Adj-RIB-In route count across all peers. |
| `ze_rib_routes_out_total` | gauge | Total Adj-RIB-Out route count across all peers. |
| `ze_rib_routes_in{peer}` | gauge | Adj-RIB-In route count per peer. |
| `ze_rib_routes_out{peer}` | gauge | Adj-RIB-Out route count per peer. |
| `ze_rib_route_inserts_total{peer,family}` | counter | Routes inserted into Adj-RIB-In. |
| `ze_rib_route_withdrawals_total{peer,family}` | counter | Routes withdrawn from Adj-RIB-In. |
| `ze_rib_srv6_sid_unresolvable_exclusions_total{family}` | counter | Forwarding candidates excluded from best-path selection due to an unresolvable SRv6 Service SID. |
| `ze_attr_pool_intern_total{pool}` | gauge | Total `Intern()` calls per attribute pool. |
| `ze_attr_pool_dedup_hits_total{pool}` | gauge | `Intern()` dedup hits per pool. |
| `ze_attr_pool_slots_used{pool}` | gauge | Active slots per pool. |

See [plugin metrics](go-plugins#prometheus-metrics).

## RPF lookup

The RIB supports Reverse Path Forwarding queries via longest-prefix-match on the sharded Loc-RIB. This is exposed as a CLI command for external multicast daemons (PIM-SM) to resolve upstream next-hops.

```
ze> show bgp rib rpf ipv4/multicast 10.0.1.5
```

The command is `show bgp rib rpf <family> <source-addr>`. It returns the best-path entry for the longest matching prefix, including next-hop, AS path, and origin peer.

BGP redistribution origin admission accepts `ipv4/multicast` and `ipv6/multicast` alongside `ipv4/unicast` and `ipv6/unicast`, delivering multicast prefixes in `MP_REACH_NLRI` with per-session next hops and keeping unicast and multicast records for the same prefix separate across announcements and withdrawals.

## Interactions

- `bgp-gr` depends on `bgp-rib` for the stale route handling.
- `bgp-adj-rib-in` feeds raw received updates into the RIB.
- `sysrib` consumes best-path change events from the RIB.

## Source

`main/internal/component/bgp/plugins/rib/`
