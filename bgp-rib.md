> **Pre-Alpha.** This page describes behavior that may change.

The mandatory BGP RIB store and best-path selection engine. Retains eligible sent history in process memory for peer reconnects, not across daemon or RIB plugin restarts.

## Category

Storage.

## Configuration

BGP loads `bgp-rib` automatically, and it serves every peer with nothing to write:

```text
bgp {
    router-id 10.0.0.100;
    peer upstream {
        connection {
            remote { ip 10.0.0.1; }
            local  { ip 10.0.0.100; }
        }
        session {
            asn    { local 65000; remote 65001; }
            family { ipv4/unicast { prefix { maximum 1000000; } } }
        }
        filter {
            import { final accept; }
            export { final accept; }
        }
    }
}
```

By default the RIB receives the UPDATEs sent to and by each peer, peer state, negotiated capabilities, End-of-RIB and ROUTE-REFRESH, and it may send UPDATEs and ROUTE-REFRESH. Write a `bus` block on a peer only to narrow that. If you narrow it, keep sent and received UPDATEs, peer state and incoming ROUTE-REFRESH visible to the RIB: without sent UPDATEs it cannot retain sent history, and without permission to send `bgp:update` it cannot replay.

To keep one peer out of the RIB, write its opt-out centrally. A `rib` block inside a `bgp` peer or group is refused, and the error names this form:

```text
bus {
    participant /bgp/peer/upstream {
        rib { to disable; from enable; }
    }
}
```

`to disable` keeps the peer's received routes out of `bgp-rib` and `bgp-adj-rib-in`. `from disable` stops both from sending or replaying learned routes to the peer. Changing either on reload re-establishes that peer.

## Behaviour

`bgp-rib` stores routes per prefix per family and runs RFC 4271 section 9.1.2 best-path selection when multiple paths exist for a prefix. N-way multipath is supported: when `bgp/multipath` is configured with `maximum-paths` and `relax-as-path`, multiple equal-cost paths are selected and installed. The output is fed to `sysrib` (unified Loc-RIB) for cross-protocol admin-distance selection and then to `fib-kernel` and/or `fib-vpp` for forwarding table installation (VPP works but is not supported in the first release). BGP labeled-unicast (SAFI 4) routes arbitrate in the same unicast Loc-RIB table as SAFI 1 routes, so a better-ranked BGP labeled-unicast route wins cleanly against OSPF, IS-IS, static, RSVP-TE, and LDP bindings. The best-path order is LOCAL_PREF, AIGP (RFC 7311 Section 4.1, see [AIGP](bgp-aigp)), AS_PATH length, ORIGIN, MED (same neighbour AS only), eBGP over iBGP, lowest resolved interior distance to the next hop, lowest BGP Identifier of the advertising peer, shortest CLUSTER_LIST (RFC 4456 Section 9, see [route reflection](route-reflection#the-shorter-cluster_list-wins-the-best-path)), lowest peer address.

When candidates tie under multipath selection, the winner and its equal-cost sibling next hops both go into the shared Loc-RIB, and the system RIB emits one ECMP group to the active FIB backend. A membership-only change, such as one equal-cost peer going away, updates the installed group without the winning peer having to change. `show rib` prints one row per equal-cost next hop, each with the size of its group in `ecmp-paths`; `show rib | ecmp` keeps those rows alone.

### Ordinary BGP transit

Without `bgp-rs` or `bgp-rr`, `bgp-rib` still advertises selected learned routes between ordinary peers when the same `bgp-rib` instance receives routes from the source and holds send permission for the destination. Each destination must have an explicit export policy that accepts the route.

An internal peer with no export policy rejects learned routes and triggers the `doctor-bgp-learned-export-no-policy` warning in `ze show doctor`. Local announcements to that internal peer remain permitted under their separate policy rules. External peers without an export policy reject all outbound routes under RFC 8212 (`doctor-bgp-rfc8212-no-policy`).

### SRv6 Service SID resolvability

Before best-path selection, `bgp-rib` enforces RFC 9252 Sections 5 and 6 SRv6 Service SID resolvability by default. SRv6 Service SID extraction scopes VPN and L3 families to the RFC 9252 SRv6 L3 Service TLV and EVPN to the SRv6 L2 Service TLV with no cross-type fall-through. Every received path carrying a valid SRv6 Service SID must resolve its reconstructed 128-bit Service SID in the Loc-RIB before competing for best path. Unresolvable paths stay in Adj-RIB-In, appear in `show rib bgp | hidden` with `"hidden": true` and `"hidden-reason": "srv6-sid-unresolvable"`, and raise `doctor-bgp-srv6-sid-unresolvable` in `ze show doctor`. When a covering IPv6 locator route appears, the retained path re-enters selection automatically.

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

Before ranking, the RIB excludes a next hop that cannot resolve, and for CIDR routes it also resolves against the routing table that would result from installing that candidate, previewed through the Loc-RIB's import policy, administrative distance and selection rules without storing anything. BGP looks next hops up in the main table alone. A candidate whose next hop would resolve through the route itself is excluded, while a more-specific interior route and a preferred connected or static route for the same prefix still resolve it. Unresolved paths stay in Adj-RIB-In: when next-hop reachability changes, selection runs again, so a reachable alternative replaces the winner, and restored reachability can select the retained path without another UPDATE.

"Itself" is the set of local addresses of the sessions this speaker holds, derived from the peer metadata the RIB already receives on every peer event and rebuilt when a session is added or removed. There is no second source of truth and no host-interface read.

Only Adj-RIB-In entries are tested, so every candidate is a route another speaker sent. Static, connected and redistributed routes never enter that map and are untouched. Each exclusion logs the peer, the next hop, the family and the section, so a missing route is visible rather than silent.

### Why a route is not used

A received route Ze holds but does not use is a hidden row. `show rib bgp | hidden` lists them, each with a `hidden-reason`:

| `hidden-reason` | Meaning |
|---|---|
| `validation-ineligible` | Origin or path validation made the route ineligible. |
| `import-policy-denied` | The import policy does not admit it. |
| `next-hop-self` | The next hop is one of this speaker's own addresses. |
| `next-hop-unresolvable` | No route reaches the next hop. |
| `srv6-sid-invalid` | The SRv6 Service SID is not valid. |
| `srv6-sid-unresolvable` | No route reaches the SRv6 Service SID. |

### The next hop `show` renders

`show rib bgp | best` and `show rib bgp | received` read the legacy IPv4 NEXT_HOP attribute (type 3) first, then fall back to the next hop stored in MP_REACH_NLRI. Every IPv6 unicast route and every RFC 5549 extended next hop carries its address in MP_REACH only, so without the fallback those routes printed no next hop at all. For IPv4 and IPv6 MPLS-VPN routes, `show rib bgp | best` decodes MPLS label stacks and 8-octet Route Distinguishers to display each prefix as `<RD> <prefix>` (such as `65001:100 10.0.0.0/24` and `65001:100 2001:db8::/48`).

The RIB uses a two-level `ribInPool` keyed by ProtocolID, enabling multi-source support. BGP peers and BMP-monitored peers store routes under separate ProtocolIDs, so best-path selection only iterates real BGP routes while BMP routes are visible through the looking glass without additional filtering.

Internally, the RIB uses BART (Binary Adaptive Radix Tree) storage with per-family NLRI split registry. Non-CIDR families (EVPN, FlowSpec, etc.) get an opaque-map backend. `bestPathRecord` is packed into uint64 with a shared cross-family interner for memory efficiency. The Loc-RIB shards by prefix hash and the peer-keyed map lock is split from the main RIB mutex to keep it off the hot path.

`bgp-rib` runs in process or forked. A forked RIB publishes best changes and answers replay through the SDK, and its FlowSpec gate answers through its command. A late reader learns each gate's state on query.

With ADD-PATH `limit { receive N; }` (PATHS-LIMIT), a destination with fewer slots than candidate paths gets the paths the RIB ranks highest; see [ADD-PATH](add-path). When ADD-PATH source-DOWN recovery targets a destination peer with no sent-route inventory tracked in `bgp-rib`, Ze logs a warning and raises `doctor-bgp-recovery-destination-untracked` so operators know stale routes may remain until the RIB receives that peer's sent UPDATEs or the peer resets.

When a reload removes the last import policy of an EBGP peer whose session is up (RFC 8212 Section 3), the RIB takes the source's stored paths out of candidacy in place, withdraws the forwarded copies they own, and re-elects each prefix. If the transaction aborts, the paths come back and are announced again; when it finalizes, they are removed.

The plugin also handles the RIB half of Graceful Restart: holding stale routes during a peer restart, clearing them on EOR, and purging any that did not come back.

### Compact ribOut storage

The per-peer Adj-RIB-Out (ribOut) retains the sent revision, an attribute pool handle, stale state and source identity for each native route/path. Wire attributes are deduplicated in the shared `pool.RibOut`; the full `*Route` is reconstructed only on cold paths such as replay, show and refresh. Forwarded history records the source-Peer incarnation and received path independently of the destination's ADD-PATH encoding, so replay can validate the original received revision rather than restore a route by prefix alone.

The bytes packed into that entry are guarded on what actually parsed, not on the length of the event slice that arrived. COMMUNITIES, EXT_COMMUNITIES, and LARGE_COMMUNITIES each drop a string they cannot read; a slice whose members all fail to parse used to still get a well-formed attribute header with a zero-length value packed into the interned ribOut bytes, which RFC 4271 Section 4.3 makes malformed and RFC 7606 has a conforming peer treat as a withdrawal, or reject with a NOTIFICATION, when that route replays on reconnect. Each attribute is now packed only when at least one member of it parsed.

### Route replay on reconnect

The plugin keeps sent history when a peer disconnects and attempts to restore eligible routes on peer-UP. This is process-memory reconnect recovery, not a disk snapshot. A daemon or RIB plugin restart loses that history.

A peer's **first** session is not replayed. Its Adj-RIB-Out is empty by definition (RFC 4271 Section 3.2), so anything recorded there when the peer-up event is processed is this session's own send, arriving early because the forward's sent event is processed before the state event. Replaying it produced a duplicate that also lacked `ORIGINATOR_ID`, `CLUSTER_LIST`, and the LLGR depreference. Re-established sessions, the case the replay exists to serve, are unaffected.

Forwarded history must still match the source-Peer incarnation, received path and message revision in the authoritative RIB. Native NLRI identity and ADD-PATH identity are preserved. Missing source provenance does not make a route local: locally originated history is identified explicitly. Config-static routes come from the reactor's current configuration, not old sent history.

The replay and its completion report carry the `initial-replay` session token captured from the peer-UP event. A stale or closed Initial replay session cannot authorize a write on a replacement session. Restoration cannot overwrite a route already accepted on the new session. A readiness report means the replay attempts finished, not that every historical route reached the wire. `clear bgp rib out <selector>` is same-session refresh, not Initial replay authority.

### Migrating from bgp-persist

The `bgp-persist` plugin has been removed. Delete its endpoint declaration. No replacement declaration is required, because BGP loads the mandatory RIB automatically with the bus settings it uses for replay.

There is no configuration alias, replacement cache command or separate persistence store. This migration restores eligible sent history on peer reconnect only; it does not add durable recovery across daemon or plugin restarts.

## Reading the RIB

`show rib bgp` is the BGP view of the one `show rib` command (`show bgp rib` is gone). It answers one envelope holding a flat `routes` array, one row per path, with the same core columns as every other protocol: `prefix`, `family`, `protocol`, `selected`, `next-hop`, `interface`, `distance`, `metric`, `age`, `table`, `route-type`, `hidden`, `hidden-reason`, `ecmp-paths`. A column that does not apply is null, and BGP's own fields sit under `attributes`. See [sysrib](sysrib#commands) for the columns.

Filters are `| limit <key> <value>` and come before the view:

```text
ze> show rib bgp | limit peer upstream | limit family ipv4/unicast | advertised
ze> show rib bgp | limit exact 192.0.2.0/24 | recursive
ze> show rib bgp | limit community 65000:100 | best
```

| View | Purpose |
|---|---|
| `\| received` | Routes received from peers. This is the default. |
| `\| advertised` | Routes sent to peers. |
| `\| sent-received` | Both. |
| `\| candidates` | Accepted learned paths and locally originated route candidates. |
| `\| best`, `\| best \| reason` | The elected BGP paths, and why each one won. |
| `\| hidden`, `\| ecmp` | Paths held but not used, and equal-cost groups. |
| `\| adj-rib-in`, `\| pre-policy` | The raw store and the pre-policy copy held by [bgp-adj-rib-in](bgp-adj-rib-in). |
| `\| status`, `\| summary`, `\| totals`, `\| count` | State and counters, without the rows. |
| `\| histogram`, `\| graph` | Prefix-length counts, and an AS-path graph. |
| `\| cidr-only` | IPv4 unicast routes whose prefix length differs from their natural classful mask. |
| `\| recursive`, `\| depth <n>` | Expand each row's nested attributes and provenance. |

| `\| limit` key | Purpose |
|---|---|
| `peer`, `asn`, `family`, `table`, `next-hop` | Narrow by the peer selector, the peer's AS number, address family, table or next hop. |
| `exact`, `longest-match`, `covering`, `longer`, `prefix` | Narrow by prefix or address. `exact`, `longest-match` and `covering` are refused on `\| advertised` and on `\| best`. |
| `path` | Match an AS path pattern: comma-separated AS numbers, with `^` and `$` anchors. |
| `regexp` | Match an RE2 regular expression against space-separated decimal AS numbers. Quote expressions with spaces or pipes. |
| `community`, `community-list`, `as-path-list` | Match one community, or a list configured under `policy`. |
| `origin`, `rpki`, `stale` | Match the ORIGIN, the validation state (`valid`, `invalid`, `not-found`), or a `gr` or `llgr` stale route. |

In a shell, quote the pipe (`ze show rib bgp '|' best`) or pass the whole command to `ze cli -c "..."`.

### Row order and large tables

Row order is deterministic and the same whether or not a terminal such as `| json` is on the command: the peer list is sorted once when the pipeline is built, and each peer's own routes come out in the RIB's own sorted order.

For a table too large to hold as one JSON document, the daemon never builds the whole answer in memory first: it walks the RIB and hands rows to the encoder one at a time, which decides from the row count whether to collapse a short answer into one document or keep it a stream. Building the whole document under one lock, the previous approach, both held that lock for as long as the drain took and reached the size ceiling of a single wire message on a full table.

### The best-path walk streams under no lock

`show rib bgp | best` walks the RIB the same way: the peer-keyed maps are read once to build the row list, and the lock covering them (`peerMu`) is given back before any row is encoded or written. Each row's attributes are covered by a reference taken from the storage lock, not by holding a lock across the walk, so a route being received on another peer never waits behind an operator draining a full table.

`last N` (`show rib bgp | best | last N`) buffers its final N rows before emitting any of them, which puts it outside the guarantee above: it takes its own reference to each row it holds until it emits it. Without that, every buffered row but the last could be encoded from a pool slot the RIB had already freed and possibly reused for a different route's attributes.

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

An external multicast daemon (PIM-SM) asks for the upstream next hop of a source with a Reverse Path Forwarding lookup. The system RIB answers it from the Loc-RIB:

```text
ze> show rib rpf family ipv4/multicast address 10.0.1.5
```

The family is an IPv4 or IPv6 unicast or multicast family. The answer holds `source`, `family`, `found`, `matched-prefix`, `next-hop`, `distance` and `metric` for the most specific prefix with a selectable path, or `found` false when no route covers the address.

BGP redistribution origin admission accepts `ipv4/multicast` and `ipv6/multicast` alongside `ipv4/unicast` and `ipv6/unicast`, delivering multicast prefixes in `MP_REACH_NLRI` with per-session next hops and keeping unicast and multicast records for the same prefix separate across announcements and withdrawals.

## Interactions

- `bgp-gr` depends on `bgp-rib` for the stale route handling.
- `bgp-adj-rib-in` feeds raw received updates into the RIB.
- `sysrib` consumes best-path change events from the RIB.

## See also

- [sysrib](sysrib) for cross-protocol selection and the `show rib` columns.
- [bgp-adj-rib-in](bgp-adj-rib-in) for the raw received-route store.
- [FIB](fib) for the pipeline from best path to forwarding table.

## Source

`main/internal/component/bgp/plugins/rib/`

> Adapted from [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md) and [main/docs/guide/command-reference.md](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md).
