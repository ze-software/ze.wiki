> **Pre-Alpha.** This page describes behavior that may change.

The `bgp-filter-irr` plugin filters incoming BGP routes against prefix lists derived from Internet Routing Registry (IRR) data. Each session that runs the filter gets the prefix list of its own AS-SET, and a route whose prefix is not in that list is rejected. The session comes up only once that list is stored, so the list judges the peer's first routes.

The filter fetches nothing itself. The `irr` plugin owns IRR data for every consumer: it resolves each AS-SET through the IRR whois server (RADB by default), stores the IPv4 and IPv6 prefixes in Ze's state store, refreshes them on schedule, and announces each stored list. The BGP filter and the firewall's `firewall-irr` plugin each tell it which AS-SETs they name and read what it stored, so an AS-SET both name is fetched once and stored once.

## How it works

1. The filter records which AS-SETs its sessions need, and the `irr` plugin fetches each one that is not stored yet.
2. The AS-SET is expanded to member ASNs, then each ASN's announced prefixes are resolved and stored.
3. The filter reads the stored list, and Ze then starts the peer.
4. Routes not matching any prefix in the list are rejected on the import path.

Ze takes the AS-SET from the first of these that exists:

| Order | AS-SET | `selected-by` in `show bgp irr` |
|---|---|---|
| 1 | The name written in the filter, such as `bgp-filter-irr:AS-CUSTOMER` | `filter` |
| 2 | The peer's `session irr as-set` | `peer` |
| 3 | Its group's `session irr as-set` | `group` |
| 4 | The one PeeringDB registers for the remote ASN | `peeringdb` |
| 5 | None is registered: the prefixes registered to the AS itself, such as `AS65001` | `as-number` |

When PeeringDB does not answer and Ze found no set before, Ze uses the prefixes registered to the AS itself, reports `selected-by: unconfirmed`, and asks again every minute.

## A peer waits for its list

A peer filtered by IRR does not start before its list is stored. It then starts by itself.

| Peer | While the list is missing |
|---|---|
| Configured by its address | Ze does not dial. If the peer connects first, Ze keeps the connection and sends its OPEN when the list arrives. |
| Member of a listen range | Ze reads the peer's OPEN to learn its AS number, fetches the list of that AS, then sends its own OPEN. |

After the peer's OPEN, Ze waits at most half the hold time that OPEN carries, and never more than 30 seconds. It then closes the connection without a NOTIFICATION and keeps fetching the list for the peer's next attempt.

`show bgp peer` gives a waiting peer the `state-reason` `filter-data-wait`. Its `reason-detail` names the AS-SET, says what the IRR server did, and gives the command that asks again, such as `update irr as-set AS-CUSTOMER`. After one minute `ze show doctor` reports `doctor-bgp-peer-awaits-filter-data`. The gauge `ze_peer_filter_data_wait` is 1 for as long as the peer waits.

If the IRR server is down and nothing is stored, the peer stays down. To start it with no IRR filtering, take it out:

```text
session {
    irr {
        enabled false;
    }
}
```

`bgp-filter-irr` then passes every route of that peer, and the rest of the import chain decides. A filter that names its AS-SET, such as `bgp-filter-irr:AS-CUSTOMER`, still applies.

A session that is already up stays up when a commit adds the filter or changes the AS-SET. See [Changing IRR settings on a running router](#changing-irr-settings-on-a-running-router).

## Which peers are filtered

A session is filtered when `bgp-filter-irr` is in an import chain that applies to it, at the `bgp`, group or peer level. Write it once, and every session below that point runs it with the list of its own AS-SET.

An `as-set` on a peer with no such filter makes Ze fetch the list and refuse nothing: `show bgp irr` says `filter: none`. Use this to test a list before you enforce it.

The name after `bgp-filter-irr:` is an AS-SET (`AS-CUSTOMER`, `AS64500:AS-CUSTOMERS`, `RIPE::AS-CUSTOMER`), an AS (`AS65001`), or `default`, which is the same as no name. A commit refuses any other name, including a bare number such as `65001`.

## Configuration

The IRR server, the source address and the refresh period are the `irr` plugin's, set once under `system irr` for BGP and the firewall. The PeeringDB endpoint is `system peeringdb url`. Per-peer settings go under `bgp { peer <name> { session { irr { ... } } } }`.
```text
system {
    irr {
        server whois.radb.net;
        refresh-interval 3600;
    }
    peeringdb {
        url https://www.peeringdb.com;
    }
}

bgp {
    router-id 10.0.0.2;
    peer upstream {
        connection { local { ip 10.0.0.2; } remote { ip 10.0.0.1; } }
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
            import { filters [ bgp-filter-irr ]; final accept; }
        }
    }
}
```

| Setting | Default | Description |
|---|---|---|
| `system irr server` | `whois.radb.net` | IRR whois server, hostname or `host:port` (port 43 when none is given). A dataset is stored per server, so changing the server fetches every referenced AS-SET from the new one, and the old server's list stays enforced until the new one is stored. |
| `system irr source-address` | (kernel's choice) | Source IP for the outbound whois connection. |
| `system irr refresh-interval` | `3600` | Seconds after the server last answered before a stored list is fetched again: 0 (manual only) or 60 to 86400. With 0, an AS-SET with nothing stored is still fetched once, and `update irr` fetches on demand. A failed fetch keeps the stored list and is retried every minute. |
| `system peeringdb url` | `https://www.peeringdb.com` | PeeringDB API URL for AS-SET discovery. |
| `as-set` (peer or group) | (auto-discovered) | Explicit AS-SET name. The peer's wins over its group's. |
| `enabled` (per-peer) | `true` | Set to `false` to take this peer out of IRR filtering. |

The `policy irr` block of earlier builds is gone, and so are the firewall's own `server`, `peeringdb-url` and `refresh-interval` leaves: `system irr` replaces them for every consumer.

Where you type an AS-SET name (the peer's `session irr as-set`, the firewall's AS-SET leaves, and `update irr as-set` or `clear irr as-set`), Tab offers the AS-SETs the `irr` plugin knows: every name a consumer references and every name it has stored, in upper case, each marked as stored or only referenced so far. The suggestion refuses nothing: an AS-SET nothing references yet stays valid, because writing it is how you ask for it.

## CLI commands

| Command | Mode | Description |
|---|---|---|
| `show bgp irr` | read-only | One row for each AS number, filter and AS-SET: the peers it judges, how the set was chosen, its status, the prefix counts, and the stored copy enforced (server, generation, checked-at, refreshed-at). |
| `show bgp irr \| prefixes \| limit peer <peer>` | read-only | List all IRR-resolved prefixes for a peer. |
| `show bgp irr check <peer> <prefix>` | read-only | Test whether a prefix would be accepted by the IRR filter. |
| `show irr` | read-only | The `irr` plugin's view: server, refresh interval, schedule (`automatic` or `manual`), and one row per stored or referenced AS-SET with its status (`stored`, `stale`, `pending`, `failing` or `cleared`), counts, `refreshed-at`, `checked-at`, `next-refresh`, `generation` and `consumers`. |
| `update irr all` | write | Fetch every referenced AS-SET now. |
| `update irr asn <asn>` | write | Ask PeeringDB for the AS-SET of an ASN, then fetch it now. |
| `update irr as-set <as-set>` | write | Fetch one AS-SET now, referenced or not. |
| `clear irr asn <asn>` | write | Remove the ASN's binding and its stored list. |
| `clear irr as-set <as-set>` | write | Remove one stored list. |

`update bgp irr ...`, `update firewall irr ...` and `clear firewall irr ...` are gone: `update irr` and `clear irr` serve BGP and the firewall alike. AS-SET names are stored in upper case, whatever case a consumer or the operator wrote.

## Filter behaviour

The plugin operates as an import filter. It runs in the per-prefix modify path, which means it evaluates each prefix in a multi-prefix UPDATE independently. A single UPDATE with ten prefixes might accept seven and reject three.

An UPDATE that announces some authorized and some unauthorized routes keeps the authorized ones and drops the rest, in the IPv4 NLRI field and in multiprotocol IPv4 or IPv6 unicast, multicast or labeled unicast alike. An UPDATE's withdrawals always apply, even when every route it announces is rejected.

When the IRR data changes on refresh, sessions are not reset. A route rejected because the list did not hold it, or because a running session had no list yet, is kept for another evaluation. When a list arrives or a refresh changes it, the filter checks what it kept, and for each peer with a route the new list authorizes it sends a ROUTE-REFRESH for that family, so the peer sends its routes again. That needs Route Refresh negotiated with the peer (`capability { route-refresh enable; }` on the peer or its group). `bgp-filter-irr` may send the refresh by default; a `bus` block of your own that narrows it must still admit `bgp:refresh`. Without either piece the route stays rejected until the peer sends it again, and the filter logs one warning naming the missing piece.

### After a restart

The prefix lists survive a restart. The `irr` plugin stores each list in Ze's state store, and the BGP filter reads the stored lists when it starts. A restarted Ze sends no IRR or PeeringDB query at start for a set that is stored: `show bgp irr` reports the same AS-SETs, counts, `generation` and `refreshed-at` as before the restart, and an UPDATE is judged against the stored list at once. A refresh happens only when `system irr refresh-interval` says it is due, counted from the last time the server answered (`show irr` gives the next refresh), or when you run `update irr`. When the IRR server cannot be reached, the stored list stays enforced.

A configuration reload keeps the lists already enforced, except for a session whose AS-SET changed, which starts from no list until the new set's stored list is read. A set that is not stored yet, on the first start or after a commit that names a new one, is fetched by the `irr` plugin at once. Until it arrives, `show bgp irr` reports it `pending`, and a peer that has no session yet [waits for it](#a-peer-waits-for-its-list). A session that is already up stays up: its announced routes are rejected at once and kept for another evaluation, and its withdrawals still apply. A stored list the filter cannot read, for example one that failed its integrity check, is reported by `ze show doctor` under `doctor-bgp-irr-stored-copy-unreadable`, and the filter keeps the list it read before.

Each dataset is stored under its own digest, and the pointer to it moves only after the dataset is written, so a refresh whose write fails part way keeps the previous list enforced, across a reboot too. The firewall's stored lists from earlier builds are converted once into the `irr` plugin's store at its first start; an old list that cannot be converted stays where it is.

### Changing IRR settings on a running router

A commit that changes an AS-SET or a filter reference takes effect on the running sessions, with no session reset, and touches only the sessions you changed. A changed as-set does not inherit the old one's list: when the new set is stored the filter enforces it at once; when it is not, the `irr` plugin fetches it right after the commit. Until it arrives, the filter rejects and keeps the routes the peer sends, then asks the peer for them again. Routes accepted before the commit stay until the peer sends them again; `request peer <peer> refresh ipv4/unicast` asks for them now.

Deleting the `as-set` counts as a change: the filter then enforces the set the `irr` plugin's PeeringDB answer for the remote ASN names, as for a peer that never named one. The `irr` plugin stores that answer, so a restart queries the same set without asking PeeringDB, and asks PeeringDB again when the set is due for a refresh; if PeeringDB does not answer, the stored set is kept.

A refresh that returns more than 500000 prefixes across both families is refused whole by the BGP filter, keeping the last known good list, and `show bgp irr` records the IPv4 and IPv6 counts. Narrow the AS-SET.

### Removing a list

Removing prefixes is always deliberate. When an AS-SET is deregistered upstream for good, run `clear irr as-set <name>` (or `clear irr asn <asn>`). The `irr` plugin removes the stored copy, and BGP and the firewall stop enforcing it on its notice; the answer names every consumer that still references it. A cleared set is not fetched again until `update irr` runs or a commit newly names it, and until then the filter rejects and holds that set's announcements, as for a set not stored yet.

## Metrics

The `irr` plugin counts each fetch under `ze_irr_refresh_outcomes_total{result}`. In every case but the first, the old list stays in force:

| `result` | Meaning |
|---|---|
| `stored` | The server answered with prefixes, and the list was stored. |
| `empty` | The server answered with no prefixes. `ze show doctor` reports `doctor-irr-list-stale`. |
| `error` | The server did not answer. `ze show doctor` reports `doctor-irr-refresh-overdue`. |
| `store-failed` | The answer was too large, or could not be stored. |
| `discovery-failed` | PeeringDB did not say which AS-SET an AS number uses. The AS-SET chosen before stays. |
| `panic` | A defect stopped the fetch. It costs that fetch, not the plugin. |

`ze_irr_data_age_seconds` is the age of the oldest stored data. `ze_peer_filter_data_wait{peer}` is 1 while a peer waits for its list.

## An empty answer keeps the last known good data, per family

The IRR client distinguishes a real "this AS-SET announces nothing" answer from a query the server could not complete: an unparsed RPSL status line, a key-not-found marker, or a truncated reply. A failure, and an answer that names no prefix at all, keep the stored list in force, because an empty allow-list rejects every route the peer sends. After an empty answer `show irr` marks the list `stale`, and `ze show doctor` reports `doctor-irr-list-stale`, whether BGP, the firewall or both use it.

The keep-last-known-good decision is per address family, not per whole entry. An AS-SET that announces IPv4 space and no IPv6 space is the ordinary case, and its IPv6 query legitimately answers "nothing here," which is not an error. Each family's data is kept or replaced independently, so a refresh that got fresh IPv4 data and an empty IPv6 answer keeps the IPv6 prefixes stored before.

## See also

- [Firewall](firewall#irr-prefix-list-filtering) for IRR-based packet filtering and per-interface source validation using the same stored lists.
- [Route Filters](redistribution) for the filter chain overview.
- [bgp-filter-prefix](bgp-filter-prefix) for static prefix filters.
- [bgp-filter-aspath](bgp-filter-aspath) for AS-path regex filters.
- [Plugins](plugins) for the plugin catalogue.
- [Command Reference](command-reference) for the full CLI reference.

> Adapted from the bgp-filter-irr and irr plugin source code, their YANG schemas, and [docs/guide/irr-filtering.md](https://github.com/ze-software/ze/blob/main/docs/guide/irr-filtering.md).
