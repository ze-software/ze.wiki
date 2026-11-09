> **Pre-Alpha.** This page describes behavior that may change.

The `bgp-filter-irr` plugin filters incoming BGP routes against prefix lists derived from Internet Routing Registry (IRR) data. For each eBGP peer, it resolves the peer's AS-SET (via RADB whois by default) into a set of allowed prefixes, and rejects routes whose prefix is not in that set.

## How it works

1. On startup and at each refresh interval, the plugin queries the configured IRR server for each peer's AS-SET.
2. The AS-SET is expanded to member ASNs, then each ASN's announced prefixes are resolved.
3. The resulting prefix list becomes the import filter for that peer.
4. Routes not matching any prefix in the list are rejected on the import path.

When a peer's ASN has no registered AS-SET, the plugin falls back to looking up prefixes directly under the peer's ASN. PeeringDB is queried to discover the AS-SET name when it is not configured explicitly.

## Which peers are resolved

A peer is enrolled for IRR resolution only when it has asked for it, in one of two ways:

- a `bgp-filter-irr:<asn>` reference in a filter chain that applies to it, at the global, group, or peer level, or
- an explicit `session { irr { as-set ...; } }`.

Having a remote ASN is not enough. The plugin's config root is `bgp`, so it auto-loads for any config with a `bgp {}` block, and it used to enroll every peer carrying a remote ASN and resolve it at once. That meant a PeeringDB request over HTTPS plus a whois to `whois.radb.net` for every peer in any BGP config, whether or not the operator had asked for IRR filtering at all.

## Configuration

Global IRR settings go under the top-level `policy { irr { ... } }` root. Per-peer settings go under `bgp { peer <name> { session { irr { ... } } } }`. The chain reference below is what enrolls `upstream`; the explicit `as-set` would do so on its own.

```text
policy {
    irr {
        server whois.radb.net;
        peeringdb-url "https://www.peeringdb.com";
        refresh-interval 3600;
    }
}

bgp {
    peer upstream {
        connection { remote { ip 10.0.0.1; } }
        session {
            asn { local 65000; remote 65001; }
            irr {
                as-set AS-EXAMPLE;
            }
            family {
                ipv4/unicast { prefix { maximum 1000000; } }
            }
            capability { route-refresh enable; }
        }
        filter {
            import { filters [ bgp-filter-irr:65001 ]; final accept; }
        }
        attach process bgp-filter-irr { send [ refresh ]; }
    }
}
```

| Setting | Default | Description |
|---|---|---|
| `server` | `whois.radb.net` | IRR whois server for AS-SET and prefix queries |
| `peeringdb-url` | `https://www.peeringdb.com` | PeeringDB API URL for AS-SET discovery |
| `refresh-interval` | `3600` | Seconds between prefix list refreshes (range: 60 to 86400) |
| `as-set` (per-peer) | (auto-discovered) | Explicit AS-SET name for this peer |
| `enable` (per-peer) | `enable` | Set to `disable` to skip IRR filtering for this peer |

## CLI commands

| Command | Mode | Description |
|---|---|---|
| `show bgp irr` | read-only | Per-ASN IRR filter status: AS-SET, prefix count, server, last and next refresh |
| `show bgp irr prefix <peer>` | read-only | List all IRR-resolved prefixes for a peer |
| `show bgp irr check <peer> <prefix>` | read-only | Test whether a prefix would be accepted by the IRR filter |
| `update bgp irr all` | write | Refresh all IRR prefix-lists immediately |
| `update bgp irr asn <asn>` | write | Refresh IRR prefix-list for a specific ASN |
| `update bgp irr as-set <as-set>` | write | Refresh IRR prefix-list for a specific AS-SET |

## Filter behaviour

The plugin operates as an import filter. It runs in the per-prefix modify path, which means it evaluates each prefix in a multi-prefix UPDATE independently. A single UPDATE with ten prefixes might accept seven and reject three.

An UPDATE that announces some authorized and some unauthorized routes keeps the authorized ones and drops the rest, in the IPv4 NLRI field and in multiprotocol IPv4 or IPv6 unicast, multicast or labeled unicast alike. An UPDATE's withdrawals always apply, even when every route it announces is rejected.

When the IRR data changes on refresh, sessions are not reset. A route rejected because its ASN had no list yet, or because the list did not hold it, is kept for another evaluation. When a list arrives or a refresh changes it, the filter checks what it kept, and for each peer with a route the new list authorizes it sends a ROUTE-REFRESH for that family, so the peer sends its routes again. That needs Route Refresh negotiated with the peer (`capability { route-refresh enable; }` on the peer or its group) and the `refresh` permission in the peer's `send` list for the filter (`attach process bgp-filter-irr { send [ refresh ]; }`). A peer `send` list replaces the group's. Without either piece the route stays rejected until the peer sends it again, and the filter logs one warning naming the missing piece.

### After a restart

The BGP filter keeps its prefix-lists in memory only and writes nothing to disk, so a restarted Ze starts with no list and resolves every enrolled ASN again. A configuration reload keeps the lists already resolved, except for an ASN whose AS-SET changed. Until an ASN's first resolution completes, its peer's announced routes are rejected at once and kept for another evaluation; `show bgp irr` reports the ASN `pending`. When the IRR server cannot be reached at startup, the filter retries every minute while it holds a rejected route.

### Changing IRR settings on a running router

A commit that changes a peer's `as-set`, the IRR `server`, or a peer's `filter import filters` reference takes effect on the running filter. A changed as-set does not inherit the old one's list. Deleting the `as-set` counts as a change: Ze asks PeeringDB again, and if PeeringDB does not answer, queries `AS<asn>` itself. PeeringDB answers are cached for an hour, so a registered AS-SET change is followed within about two hours at the default `refresh-interval`; `clear peeringdb cache asn <asn>` empties the cached answer without a reload.

A refresh that returns more than 500000 prefixes across both families is refused whole, keeping the last known good list, and `show bgp irr` records the IPv4 and IPv6 counts. Narrow the AS-SET.

## Metrics

The plugin registers Prometheus metrics for prefix list sizes and refresh timing under the `ze_bgp_filter_irr_*` namespace.

## Shared prefix store

IRR expansion lives in a shared store (the `resolve` IRR client). The firewall's `firewall-irr` plugin reuses the same store and also writes its lists to ZeFS; the BGP filter does not persist its lists. See [Firewall](firewall#irr-prefix-list-filtering) for the firewall side.

### Forced refresh reaches the server

`update bgp irr all`, `update bgp irr asn <asn>`, and `update bgp irr as-set <as-set>` now issue the IRR query. The client also holds a short in-memory cache in front of the two read-only lookup commands, and a forced refresh used to be answered from that cache without touching the server at all, so a refresh reported as done had changed nothing. The refresh path bypasses that cache and writes what it learns back into it, so the read-only commands see the refreshed data immediately.

### An empty answer keeps the last known good data, per family

The IRR store distinguishes a real "this AS-SET announces nothing" answer from a query the server could not complete: an unparsed RPSL status line, a key-not-found marker, or a truncated reply used to all reduce to an empty prefix list with no error, which then overwrote a populated cache entry on the next refresh. A query failure now keeps the entry's last known good data instead of emptying it, and the entry records its own staleness and data age.

The keep-last-known-good decision is per address family, not per whole entry. An AS-SET that announces IPv4 space and no IPv6 space is the ordinary case, and its IPv6 query legitimately answers "nothing here," which is not an error. Keeping last-known-good only when BOTH families came back empty meant a refresh that got fresh IPv4 data and an honest empty IPv6 answer replaced the entry wholesale, discarding whatever IPv6 prefixes were cached before. Each family's data is now kept or replaced independently.

## See also

- [Firewall](firewall) for IRR-based packet filtering and per-interface source validation using the same prefix store.
- [Route Filters](redistribution) for the filter chain overview.
- [bgp-filter-prefix](bgp-filter-prefix) for static prefix filters.
- [bgp-filter-aspath](bgp-filter-aspath) for AS-path regex filters.
- [Plugins](plugins) for the plugin catalogue.
- [Command Reference](command-reference) for the full CLI reference.

> Adapted from the bgp-filter-irr plugin source code and YANG schema.
