> **Pre-Alpha.** This page describes behavior that may change.

Route filters let plugins act on BGP UPDATEs as they move through the daemon. Filters attach on import (ingress) and export (egress), per peer, per group, or globally. You reference them by name in a `filter { import/export }` block, and you define the tunable instances themselves under the top-level `policy { }` root. The engine runs the chain on every received or forwarded UPDATE.

> **Renamed from "redistribution".** This page used to describe a `redistribution { import/export }` block. Both the block name and the default-filter naming changed. See [Migrating from redistribution](#migrating-from-redistribution) at the bottom.

The plugin-author side is documented on the [plugin development](plugin-development) pages. This page is for operators picking filters, not authors writing them.

## A minimal example

```text
policy {
    loop-detection no-self-as {
        allow-own-as 0;
    }
    prefix-list CUSTOMERS {
        entry customer-a { prefix 198.51.100.0/24; }
    }
    statement CUSTOMERS-IN {
        rule allow {
            when { prefix-list CUSTOMERS; }
            action accept;
        }
    }
    statement PREPEND-2 {
        rule prepend {
            set { as-path-prepend 2; }
            action continue;
        }
    }
    statement TAG-A {
        rule tag {
            set { community-add [ 65000:100 ]; }
            action continue;
        }
    }
}

bgp {
    router-id 10.0.0.2;
    session { asn { local 65000; } }
    filter {
        import { filters [ no-self-as ]; final accept; }
    }
    group customers {
        filter {
            import { filters [ CUSTOMERS-IN ]; final deny; }
            export { filters [ PREPEND-2 ]; final accept; }
        }
        peer customer-a {
            connection { local { ip 10.0.0.2; } remote { ip 10.0.0.1; } }
            session    { asn { remote 65001; } }
            filter {
                export { filters [ TAG-A ]; final accept; }
            }
        }
    }
}
```

Two things happen in this config:

1. The top-level `policy` root defines **filter instances**. Here, `loop-detection no-self-as` is an instance of the built-in `loop-detection` filter type with a tuning leaf, and `CUSTOMERS-IN`, `PREPEND-2` and `TAG-A` are `statement` instances. A plugin's own filters, such as `bgp-filter-community:ingress`, need no `policy` entry, because the plugin declares them.
2. The `filter { import/export }` blocks **reference** filter instances by name under `filters`, and the chains are cumulative from global to group to peer. Each direction block also states `final accept;` or `final deny;`, the decision that applies after its chain completes.

The effective import chain for `customer-a` is `no-self-as -> CUSTOMERS-IN`, ending in `final deny`, so Ze accepts only the customer's own prefix. The effective export chain is `PREPEND-2 -> TAG-A`, and Ze adds `next-hop:auto` at its end.

## Filter types vs filter instances

This is the biggest conceptual change from the old redistribution model.

- A **filter type** is a YANG list under the top-level `policy` root marked with the `ze:filter` extension. Built-in types ship with Ze. External plugins add new types via YANG `augment`. The type defines the configurable leaves.
- A **filter instance** is a named entry in that list. You pick the name. You tune the leaves. Each instance is then referenceable by that name in any `filter { import/export }` chain.

You can create multiple instances of the same type with different tunings. For example, one `loop-detection strict { allow-own-as 0; }` for transit peers and another `loop-detection relaxed { allow-own-as 3; }` for an AS-confederation member, and reference each from the peers that need it.

Plugin filters use the `<plugin>:<filter>` naming, for example `bgp-filter-community:ingress`, or `acme:scrub` for a plugin of your own named `acme`. Those come from the plugin's own declaration, not from a `policy` block. RPKI origin validation is not a chain member: configure it under [`bgp { rpki { } }`](rpki).

## Built-in filter types

### loop-detection

Configures the BGP loop-detection that runs on every received UPDATE. Loop detection itself is always on, with sensible defaults (reject on the first AS match, cluster ID equal to Router ID). You only need a `loop-detection` entry if you want to tune those defaults or make the check visible in the filter chain.

| Leaf | Type | Default | Purpose |
|---|---|---|---|
| `allow-own-as` | 0 – 10 | 0 | How many times the local ASN may already appear in AS_PATH before the route is rejected. `0` is RFC 4271 Section 9 behaviour. |
| `cluster-id` | IPv4 address | Router ID | Override the cluster ID used for CLUSTER_LIST loop detection (RFC 4456 Section 8). If `session/cluster-id` is set on the peer, the two are kept in sync automatically. |

Checks performed on every received UPDATE:

1. **AS loop** -- local ASN in AS_PATH (all sessions, RFC 4271 Section 9).
2. **Originator-ID loop** -- `ORIGINATOR_ID == local Router ID` (iBGP only, RFC 4456 Section 8).
3. **Cluster-list loop** -- local Router ID (or `cluster-id`) in CLUSTER_LIST (iBGP only, RFC 4456 Section 8).

When any check fires, the UPDATE is rejected. The AS-loop threshold is tunable via `allow-own-as`.

## External plugin filters

External plugin filters are declared by the plugin at stage 1 of startup with a direction (`import`, `export`, or both), a list of attributes they want to receive, and a failure mode. Operators only see the references in config. The declarations live in the plugin.

You reference them as `<plugin>:<filter>`, for example:

```text
filter { import { filters [ bgp-filter-community:ingress acme:scrub ]; final accept; } }
```

`<plugin>` is the name the plugin registers, not the name of its `bus` endpoint. If the named plugin is not running, the chain rejects every route. A plugin compiled into Ze that declares a filter named `default`, such as `bgp-filter-irr`, can be named alone.

## The default chain

Some filters are auto-populated into every peer's import chain without being named. The first source is `loop-detection` entries: if you define `loop-detection no-self-as { ... }` in the top-level `policy` root, that name is prepended to every peer's import chain unless already referenced (explicitly or as `inactive:`). If you do not define any `loop-detection` entry at all, no default name shows up in the chain, but loop detection itself still runs with built-in defaults.

Default names always run before any user filter in the chain. A plugin can also insert its own members, such as `bgp-role:otc-ingress` on a peer with `role { import }`; see [members a plugin inserts for you](route-policy#members-a-plugin-inserts-for-you).

## Deactivating a default filter

Sometimes you need to turn a default filter off on one peer, for example to accept your own ASN on a specific session. There are two equivalent ways.

**In the config**, prefix the filter name with `inactive:` in the import list:

```text
bgp {
    peer special {
        filter {
            import { filters [ inactive:no-self-as ]; final accept; }
        }
    }
}
```

**In the CLI editor**, use `deactivate` / `activate` on the individual list entry:

```text
deactivate bgp peer special filter import filters no-self-as
activate   bgp peer special filter import filters no-self-as
```

Both forms leave every other peer's chain untouched. For `loop-detection` specifically, deactivation also suppresses the in-process loop check for that peer -- not just the filter-chain reference.

## Chain order

Chains are cumulative across config levels:

| Level | Merge rule |
|---|---|
| Default filters | Auto-populated first (e.g. `loop-detection` entries). |
| `bgp { filter }` | Base user chain. |
| `group { filter }` | Appended to the BGP chain. |
| `peer { filter }` | Appended to the group chain. |

If the BGP globals declare `[ SAFETY-IN ]`, the group declares `[ CUSTOMERS-IN ]`, and the peer declares `[ acme:scrub ]`, the effective import chain for that peer is:

```text
no-self-as -> SAFETY-IN -> CUSTOMERS-IN -> acme:scrub
```

Each configured direction requires its own `final`, even with no active filters. The most specific configured direction supplies the effective final decision, and an absent direction inherits its parent's policy without creating a new one. With no configured policy at any level, operator policy stays absent: EBGP rejects in both directions under RFC 8212 Section 3. IBGP accepts received routes, but Ze sends a learned route to an IBGP peer only under an export policy or through a route-server or reflector role. Automatic and inactive references do not supply an operator policy.

To insert a filter at a specific position rather than appending, use `insert` in the CLI editor:

```text
insert filter import filters reject-bogons before CUSTOMERS-IN
insert filter import filters new-filter last
```

`insert` accepts `first`, `last`, `before <name>`, and `after <name>` positions.

## Filter responses

For in-process `policy { statement }` rules:

| Action | Meaning |
|---|---|
| `accept` | Apply edits and accept immediately across the chain (post-policy RFC egress guards and trailing `next-hop:auto` still run). |
| `deny` | Drop the UPDATE immediately and stop the chain. |
| `next` | Apply edits and advance to the next rule in the same statement (or `default` after the last rule). |
| `continue` | Apply edits, exit the statement past `default`, and advance to the next filter in `filters [ ... ]`. |

For external `<plugin>:<filter>` members over `filter-update` RPC:

| Response | Meaning |
|---|---|
| `accept` | Continue to the next filter with the current UPDATE. |
| `reject` | Drop the UPDATE. The chain short-circuits: no subsequent filter runs. |
| `modify` | Apply attribute changes (only the changed fields) and continue to the next filter. |

When every active member continues without an immediate `accept` or `deny`, `final accept;` permits the route and `final deny;` drops it. A raw payload rewrite stops later filters, but the final decision still applies.

On `modify` (or a `statement` rule's edits), only the changed fields are written. The engine uses wire-level dirty tracking to re-encode only the touched attributes into the wire bytes. When no change occurs, nothing is re-encoded.

## Failure handling

Each filter plugin declares its failure mode at stage 1. Failure means an IPC timeout or an explicit error from the plugin.

| Mode | Behaviour on failure |
|---|---|
| `reject` | Fail-closed. The UPDATE is dropped. |
| `accept` | Fail-open. The UPDATE continues to the next filter, then the final decision applies. |

The plugin author picks based on the filter's security semantics. A filter that fails closed rejects every route while its plugin is down. A filter that fails open lets unchecked routes through. Neither is universally right. The decision lives with the plugin.

## Filters cannot override the RFC 4271 egress rules

Four Section 5 rules are applied after the export chain has run, so no filter can grant what the RFC refuses: LOCAL_PREF is removed toward an external peer (5.1.5), a relayed MULTI_EXIT_DISC is removed toward another neighbouring AS (5.1.4), a route whose final next hop is the destination peer's own address is withheld (5.1.3), and an UPDATE advertising no reachable NLRI keeps no attribute a filter would have created on it (4.3 and 6.3). See [BGP](bgp#attribute-rules-on-egress).

A modification that cannot be applied suppresses the route for that destination rather than forwarding it unmodified, and increments `ze_bgp_update_modify_failed_total{reason}`.

## Copy-on-need on egress

This is where the filter framework interacts with Ze's zero-copy architecture. On the egress side, a filter writes attribute modifications into a `ModAccumulator` that is lazy: if nothing writes to it, no copy of the wire bytes is allocated. A destination peer with no egress-modifying filters receives the cached bytes unchanged when the source and destination share an encoding context.

This is why a route server with identical peers stays fast even with filters declared: the filters run, but they do not allocate when they do not modify.

## Migrating from redistribution

If you previously wrote:

```text
bgp {
    redistribution {
        import [ acme:scrub ]
    }
}
```

the new equivalent is:

```text
bgp {
    filter {
        import { filters [ acme:scrub ]; final accept; }
    }
}
```

References to a filter of your own plugin (`<plugin>:<filter>`, here `acme:scrub`) carry over unchanged. What changes is:

- **Block name.** `redistribution { ... }` becomes `filter { ... }`.
- **Direction blocks.** Each direction lists its references under `filters` and states `final accept;` or `final deny;`.
- **Instance root.** Filter instances moved from `bgp { policy { } }` to the top-level `policy { }` root, shared with every other protocol.
- **Loop-detection naming.** The old hardcoded default filter names (`rfc:no-self-as`, `rfc:bogon-check`) are gone. Loop detection is now surfaced as the `loop-detection` filter type under the top-level `policy` root; you get the same behaviour by default without writing any config, and you tune it by adding a `loop-detection <name> { ... }` entry.
- **Mandatory / default / user categories collapsed.** There are now only *default* filters (auto-populated from `loop-detection` entries) and *user* filters (explicit in `filter { import/export }`).

## Route redistribution into BGP

Protocol-to-protocol redistribution lives under the separate top-level `redistribute { destination <protocol> { import <source> { ... } } }` root (see [bgp-redistribute](bgp-redistribute)). Import rules filter or edit routes with `policy { statement }` chains ending in `final accept;` or `final deny;`.

BGP redistribution origin admission accepts `ipv4/multicast` and `ipv6/multicast` alongside `ipv4/unicast` and `ipv6/unicast`. Multicast prefixes are delivered in `MP_REACH_NLRI` with per-session next hops, and unicast and multicast records for the same prefix stay separate across announcements and withdrawals.

## Writing your own filter

Writing a filter plugin is the same as writing any Ze plugin, except that the plugin's stage-1 `declare-registration` includes a `filters` field listing the filters it provides. See [plugin development](plugin-development) for the general plugin surface and the in-tree [architecture reference](https://github.com/ze-software/ze/blob/main/docs/architecture/api/process-protocol.md) for the wire protocol.

## See also

- [Policies](policies) for the operator-facing view of what filters ship today.
- [Route policy](route-policy) for the shared `policy` root, composable `statement` rules, and Loc-RIB import chains.
- [bgp-redistribute](bgp-redistribute) for moving routes between protocols with `redistribute`.
- [BGP Role](configuration-bgp-role) for RFC 9234 role enforcement.
- [RPKI](rpki) for origin validation.
- [Plugin development](plugin-development) for writing your own filters.
- [In-tree filter guide](https://github.com/ze-software/ze/blob/main/docs/guide/redistribution.md) for the authoritative reference.

> Adapted from [main/docs/guide/redistribution.md](https://github.com/ze-software/ze/blob/main/docs/guide/redistribution.md).
