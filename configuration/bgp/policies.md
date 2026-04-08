> **Pre-Alpha.** This page describes behavior that may change.

Ze does not have a built-in filter language in the style of BIRD's filter DSL or FRR's route-map. Policy is a composition of plugins, assembled from a list of named filters in the `redistribution { import [...] export [...] }` block. This is a deliberate design choice: plugins can be written in Go or in any external language, and the engine stays out of the policy business.

This page covers what the current policy surface looks like, how the chain is built, and what the shipping plugins provide. The filter API itself is documented under [redistribution](configuration/bgp/redistribution); this page is for operators picking policy, not authors writing it.

## Loop detection is on by default

Ze runs two default filters on every ingress: `rfc:no-self-as` and `rfc:bogon-check`. You do not configure them; they run before any user-declared filter. They check:

- The local ASN in the AS_PATH (AS_SEQUENCE or AS_SET), per RFC 4271 section 9.
- The local Router ID as `ORIGINATOR_ID` on iBGP sessions, per RFC 4456 section 8.
- The local Router ID in `CLUSTER_LIST` on iBGP sessions, per RFC 4456 section 8.

Routes that fail any check are silently treated as withdrawn. No NOTIFICATION, the session stays up, and the route never enters the RIB.

## The Role plugin is also mandatory

When the `role` plugin is loaded and a peer has a `role { import <role> }` declaration, the RFC 9234 Role filter runs on both ingress and egress. On receipt, it marks the route as a leak if the OTC attribute is present and the peer role does not allow it. On send, it stamps OTC with the local ASN for peers that are customer, route-server-client, or peer (as opposed to provider or route-server).

The Role filter is mandatory for peers that have a role declared. See [BGP Role](configuration/bgp/bgp-role) for the full reference.

## Community filtering with `bgp-filter-community`

`bgp-filter-community` is a user filter for tagging, stripping, and matching communities (standard, large, extended). A typical use:

```text
bgp {
    peer customer {
        remote { ip 10.0.0.1; as 65001; }
        redistribution {
            import [ bgp-filter-community:scrub ]
            export [ bgp-filter-community:mark-customer ]
        }
    }
}
```

The exact named filters `bgp-filter-community:scrub`, `bgp-filter-community:mark-customer`, and so on come from the plugin's config (which you author to match your own community policy). The in-tree plugin ships with a small set of examples and the [plugin reference](plugins/index) has the full list.

## Prefix list and AS-path regex matching

Two things people reach for on other daemons are not in Ze: prefix list matching with `ge`/`le` modifiers, and AS-path regular expression matching. Neither is implemented.

If you need prefix list matching, the workaround is a custom plugin. The plugin receives the UPDATE events, keeps its own prefix table, and calls `UpdateRoute` with a rewritten attribute set when the prefix matches. This is more code than a filter expression, but it works with what the engine provides.

If you need AS-path regex matching, the same workaround applies.

## The shape of a policy chain

Every filter chain has the same shape:

1. Mandatory filters (always first, invisible in config).
2. Default filters (on by default, can be overridden by a user filter that declares `overrides`).
3. User filters from the `bgp { redistribution { } }` block.
4. User filters from the `group { redistribution { } }` block.
5. User filters from the `peer { redistribution { } }` block.

The chains are cumulative. A peer inherits the BGP-level chain plus its group's chain plus its own. Each filter in the chain sees the previous filter's output, and each one can accept, reject, or modify. A reject short-circuits the chain.

A filter that modifies an attribute writes into a `ModAccumulator`, which is lazy: if no modification happens, no copy of the wire bytes is allocated. This is the engine's copy-on-need story, described in [Architecture](about/architecture).

## Ingress vs egress, when it matters

Ingress filters run on routes as they come in from a peer. They can mark metadata on the cached entry (which shows up in best-path selection and in later filters) and they can reject routes before they enter the RIB.

Egress filters run per destination peer, per route, as the route is being forwarded. They are the right place to modify per-peer attributes (prepending the AS path for a specific peer, adding a customer community, rewriting the next hop).

Because the destination peer is different on every egress, the same underlying cached UPDATE can produce different wire bytes on the way out to different peers. Ze only materialises those different bytes when a filter actually changes something. A destination peer with no egress-modifying filters gets the cached bytes unchanged when the source and destination share an encoding context.

## What to use today

The honest picture of what the shipping policy surface covers.

**What works well today.** Loop detection (`rfc:no-self-as`), bogon checking (`rfc:bogon-check`), RFC 9234 role enforcement (`role`), RPKI origin validation (`bgp-rpki`), community tagging and stripping (`bgp-filter-community`), custom policy through external plugins.

**What does not.** Prefix list matching with `ge`/`le`, AS-path regex, named policy definitions, a DSL. If any of these are load-bearing for your deployment, Ze is the wrong answer today.

## See also

- [Redistribution](configuration/bgp/redistribution) for the filter chain configuration syntax.
- [BGP Role](configuration/bgp/bgp-role) for RFC 9234.
- [RPKI](configuration/rpki) for origin validation.
- [In-tree plugins guide](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/plugins.md) for the full plugin list.
- [Architecture](about/architecture) for the egress copy-on-need story.

> Adapted from [main/docs/guide/plugins.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/plugins.md), [main/docs/guide/redistribution.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/redistribution.md), and [main/docs/features/plugins.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/features/plugins.md).
