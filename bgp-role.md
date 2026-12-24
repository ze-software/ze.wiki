> **Pre-Alpha.** This page describes behavior that may change.

RFC 9234 BGP Role enforcement. Stamps the OTC attribute on eligible egress updates and rejects routes that arrive carrying OTC from a non-customer direction.

## Category

Policy.

## Configuration

The plugin activates per peer when a `role { import <role> }` declaration is present.

```text
bgp {
    peer upstream {
        role {
            import customer;
            strict true;
        }
    }
}
```

Full configuration reference on the [BGP Role](configuration-bgp-role) configuration page.

## Behaviour

The RFC 9234 procedures run as two members the plugin inserts into the peers' filter lists, visible like any other member:

| Member | Where it is inserted |
|---|---|
| `bgp-role:otc-ingress` | At the head of the import list of every peer whose config sets `role import` |
| `bgp-role:otc-egress` | On every peer's export list, while any peer or dynamic group declares a role. Destinations with no role get it too, so a source's export set still controls whether they receive its routes |

Both members are required. RFC 9234 Section 5 says "The operator MUST NOT have the ability to modify the procedures defined in this section.", so a chain that names either member, plain or `inactive:`, is refused at load with that sentence, naming the peer, the list and the member. With no roles anywhere, neither member is inserted. The members work the same way whether `bgp-role` runs inside Ze or as its own process.

These procedures require a locally configured `import` role on the session. A destination that advertises a Role but has no local role config gets no OTC stamping, suppression or role-pair validation from that advertisement alone; Ze still observes its advertised role (each new OPEN replaces the prior observation, an OPEN with no Role recorded as `unknown`) for the source's export-set matching.

On ingress, it checks the OTC attribute against the peer's role and marks the route as a leak if OTC is present when the peer is a customer or route-server-client. On egress, it stamps OTC with the local ASN when the destination peer is a customer, route-server-client, or peer AND the UPDATE advertises a route.

The RFC 9234 Section 5 procedures act on what the PEER is to Ze. That value comes from the Role capability in the peer's OPEN when the peer sent one, and from the complement of the local `import` role when it did not. RFC 9234 Section 4.2 prescribes the second: "The locally configured BGP Role is used for the procedures described in Section 5."

OTC processing is bounded to IPv4 and IPv6 unicast, and to an UPDATE that advertises a route. A withdraw-only UPDATE, an MP_UNREACH-only UPDATE and an End-of-RIB marker are forwarded untouched, because adding an attribute to one produces a message RFC 4271 Section 4.3 forbids.

A peer created from a dynamic group resolves its role through its group, so the Section 5 gates, the Section 4.2 OPEN pair check, strict mode and the advertised Role capability all reach a member.

On egress, a route goes to a Provider, Peer or RS destination only when it was learned from a Customer or is locally originated (the Gao-Rexford check of RFC 9234 Section 3.1): when Ze's role toward the source is customer, peer, rs-client or rs, the route is suppressed.

## The upstream check

A declared role also inserts `bgp-role:upstream-asn`, which rejects a route whose AS path carries the ASN of one of your transit providers, at any position, an AS_SET member included (RFC 7454 Section 9).

| Your `role import` | The session is to | The check runs on |
|---|---|---|
| `provider` | a customer | import |
| `peer` | a peer | import and export |
| `rs` | an RS-client | import |
| `rs-client` | a route server | export |
| `customer` | a provider | nowhere: every route a provider sends carries its own ASN |

The providers are derived from the config: the remote ASN of every peer whose `role import` is `customer`. A provider this router does not peer with goes in a `policy asn-set`, named by `role transit-asns` on any peer or group. The check compares the union of the two, never the session's own remote ASN. Changes take effect on the next route with no session reset.

```text
policy {
    asn-set far-transit {
        asn [ 64700 64701 ];
    }
}
bgp {
    group customers {
        role {
            import provider;
            transit-asns far-transit;
        }
    }
}
```

The upstream check is not required, because RFC 7454 is a Best Current Practice: name it as `inactive:bgp-role:upstream-asn` in a chain to run that session without it. This replaces the earlier rule that refused a role config without a hand-written `reject-asn` filter.

A peer with no role has no ingress member and no upstream check, but its export list still runs the egress procedure while any peer declares a role. The role plugin writes one warning naming the peers and dynamic groups that declare no role each time it installs a config, and `ze doctor` reports each under `doctor-bgp-peer-no-role`.

## Strict mode

With `strict true`, the plugin requires the remote peer to advertise the Role capability in its OPEN. A peer that does not advertise Role gets a Role Mismatch NOTIFICATION (code 2, subcode 11) and the session is rejected. With `strict false` (the default), the session proceeds and OTC filtering is applied based on the locally configured role.

## Metrics

Every drop is counted, and the first drop of each reason raises a warning naming the peer. Later drops are counted only, with per-route detail at debug level.

| Metric | Reason labels |
|---|---|
| `ze_role_route_rejects_total` | `leak`, `malformed-otc` |
| `ze_role_route_suppressions_total` | `otc-present`, `source-role`, `export-set`, `role-unrecorded`, `private-otc` |

Seven series in all, bounded. Peer identity is in the log line, never in a label.

## Interactions

- Runs as inserted members of the peers' filter lists. The OTC members are required; the upstream check can be deactivated.
- Reads and writes the OTC attribute (type 35) through the egress `ModAccumulator`.

## Source

`main/internal/component/bgp/plugins/role/`

## See also

- [BGP Role configuration](configuration-bgp-role) for the full reference.

> Adapted from [main/docs/guide/bgp-role.md](https://github.com/ze-software/ze/blob/main/docs/guide/bgp-role.md).
