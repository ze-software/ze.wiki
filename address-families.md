> **Pre-Alpha.** This page describes behavior that may change.

Address families in Ze fall into two groups. IPv4 and IPv6 unicast and multicast are built into the engine. Everything else (EVPN, FlowSpec, VPN, BGP-LS, labelled unicast, VPLS, MVPN, RTC, MUP) is provided by an `nlri` plugin, and is only available when the plugin is loaded. This page lists what ships and how to enable each one.

## Built into the engine

These four families work without any plugin.

| Family | Config name | AFI / SAFI |
|---|---|---|
| IPv4 Unicast | `ipv4/unicast` | 1 / 1 |
| IPv6 Unicast | `ipv6/unicast` | 2 / 1 |
| IPv4 Multicast | `ipv4/multicast` | 1 / 2 |
| IPv6 Multicast | `ipv6/multicast` | 2 / 2 |

Enable them under `peer { session { family { } } }`:

```text
peer upstream {
    connection { remote { ip 10.0.0.1; } local { ip auto; } }
    session {
        asn { remote 65001; }
        family {
            ipv4/unicast { prefix { maximum 1000000; } }
            ipv6/unicast { prefix { maximum 200000; } }
        }
    }
}
```

Every enabled family requires a `prefix { maximum }`. That is RFC 4486 and Ze refuses to start without it.

## Plugin-provided families

The rest ship as `bgp-nlri-*` plugins. Run `show plugin list` to list the ones compiled into your binary.

| Family | Config name | Plugin | Encode | Decode |
|---|---|---|---|---|
| IPv4 VPN | `ipv4/mpls-vpn` | `bgp-nlri-vpn` | Yes | Yes |
| IPv6 VPN | `ipv6/mpls-vpn` | `bgp-nlri-vpn` | Yes | Yes |
| IPv4 FlowSpec | `ipv4/flow` | `bgp-nlri-flowspec` | Yes | Yes |
| IPv6 FlowSpec | `ipv6/flow` | `bgp-nlri-flowspec` | Yes | Yes |
| IPv4 FlowSpec VPN | `ipv4/flow-vpn` | `bgp-nlri-flowspec` | Yes | Yes |
| IPv6 FlowSpec VPN | `ipv6/flow-vpn` | `bgp-nlri-flowspec` | Yes | Yes |
| IPv4 MPLS Label | `ipv4/mpls-label` | `bgp-nlri-labeled` | Yes | Yes |
| IPv6 MPLS Label | `ipv6/mpls-label` | `bgp-nlri-labeled` | Yes | Yes |
| L2VPN EVPN | `l2vpn/evpn` | `bgp-nlri-evpn` | Yes | Yes |
| L2VPN VPLS | `l2vpn/vpls` | `bgp-nlri-vpls` | Yes | Yes |
| BGP-LS | `bgp-ls/bgp-ls` | `bgp-nlri-ls` | Native only, see note | Yes |
| BGP-LS VPN | `bgp-ls/bgp-ls-vpn` | `bgp-nlri-ls` | No | Yes |
| IPv4 MVPN | `ipv4/mvpn` | `bgp-nlri-mvpn` | Yes, route types 5 to 7 | Yes |
| IPv6 MVPN | `ipv6/mvpn` | `bgp-nlri-mvpn` | Yes, route types 5 to 7 | Yes |
| IPv4 RTC | `ipv4/rtc` | `bgp-nlri-rtc` | `update text` only | Yes |
| IPv4 MUP | `ipv4/mup` | `bgp-nlri-mup` | Yes | Yes |
| IPv6 MUP | `ipv6/mup` | `bgp-nlri-mup` | Yes | Yes |
| IPv4 SR-Policy | `ipv4/sr-policy` | `bgp-nlri-srpolicy` | Yes | Yes |
| IPv6 SR-Policy | `ipv6/sr-policy` | `bgp-nlri-srpolicy` | Yes | Yes |

That is 23 families in all, four built in and nineteen from plugins.

The "Encode" and "Decode" columns are worth reading carefully. BGP-LS is decode-only apart from the note below: Ze parses received NLRIs (emitting RFC 9552 Table 7 `"A"` for BGP-LS Node Flag Bits TLV 1024) but has no generic encoding for the family. MVPN encodes route types 5, 6 and 7 (from config and `update text`) and decodes all seven (formatting Leaf A-D type 4 `leaf-ad` without reading a Route Distinguisher per RFC 6514 Section 4.4). RTC encodes memberships sent with `update text` and has no config route form. RTC, VPLS, MUP, and FlowSpec hex decoders decode every NLRI packed in a section (including per-NLRI ADD-PATH Path Identifiers) and reject empty or malformed trailing octets. See [MVPN](bgp-nlri-mvpn) and [RTC](bgp-nlri-rtc).

BGP-LS has one exception: the [`bgp-ls-export`](bgp-ls-export) plugin originates `bgp-ls/bgp-ls` routes from Ze's own IS-IS, OSPF and [EPE](bgp-epe) state. There is still no generic text or API encoding for the family, and `bgp-ls/bgp-ls-vpn` is not originated. For `MP_REACH_NLRI` next hops, `bgp-ls/bgp-ls` (SAFI 71) carries native 4-octet IPv4, 16-octet IPv6, or 32-octet IPv6 global plus link-local addresses. `bgp-ls/bgp-ls-vpn` (SAFI 72) prefixes each address with an 8-octet zero Route Distinguisher, giving 12-octet, 24-octet, or 48-octet next hops (`[RD8][IPv6][RD8][link-local IPv6]`).

## Enabling a plugin-provided family

All NLRI plugins are internal and loaded automatically. List the family under `peer { session { family { } } }`.

```text
bgp {
    peer upstream {
        connection { remote { ip 10.0.0.1; } local { ip auto; } }
        session {
            asn { remote 65001; }
            family {
                ipv4/unicast { prefix { maximum 1000000; } }
                l2vpn/evpn   { prefix { maximum 10000;   } }
            }
        }
    }
}
```

If the family is listed but the plugin is not loaded, Ze fails to start with an error naming the unknown family. The error is at load time, not at runtime, so you catch it before peering.

## Capability negotiation

Ze advertises every enabled family in the Multiprotocol Extensions capability (RFC 4760) during OPEN. A peer configured without an explicit `family` block falls back to the implicit `ipv4/unicast` of RFC 4271, unless a decode plugin is attached to that peer: Ze then advertises the families it decodes. The session only negotiates the families both peers advertise. If the local side lists `ipv4/unicast` and `ipv6/unicast` and the peer lists only `ipv4/unicast`, only `ipv4/unicast` is active.

The `show bgp peer | limit name <name> | capabilities` command shows the negotiated result after the session is up.

```text
ze# show bgp peer | limit name upstream | capabilities
```

`families` lists the negotiated families. `add-path`, `asn4`, `route-refresh`, `extended-message` and `graceful-restart` report the capabilities.

## Prefix limits per family

Every enabled family on every peer has its own `prefix { maximum }`, and its own optional `warning` threshold.

```text
family {
    ipv4/unicast  { prefix { maximum 1000000; warning 900000; } }
    ipv6/unicast  { prefix { maximum 200000;  warning 180000; } }
    ipv4/mpls-vpn { prefix { maximum 500; } }
    l2vpn/evpn    { prefix { maximum 10000; } }
}
```

The `warning` defaults to 90% of `maximum` when not set. When the received prefix count crosses the warning threshold upward, the BGP reactor pushes a `bgp/prefix-threshold` warning onto the operational report bus, which shows up in `ze show warnings` and on the CLI login banner. When the count crosses the maximum, the session is torn down with NOTIFICATION Cease/MaxPrefixes (subcode 1) unless `teardown false` is set. With `teardown false` the session stays up and Ze drops whole each UPDATE that crosses the maximum.

### What the count holds: `offered` or `installed`

A per-family `count` leaf chooses what the number compared against `maximum` holds. RFC 4271 Section 6.7 does not say whether a prefix limit governs what the peer offered or what the receiver kept, so this is a choice.

```text
family {
    ipv4/unicast {
        prefix {
            maximum 1000000;
            count   installed;
        }
    }
}
```

| Value | The count holds | A peer re-announcing the same prefix |
|---|---|---|
| `offered` (default) | Every announcement the peer sends, the announcements of a dropped UPDATE included. It rises on an announcement and falls on a withdrawal, whatever prefix each one names | Raises the count again. The peer holds the same route, and the count says it holds two |
| `installed` | The set of prefixes this family currently holds, keyed on the identity of the route in its family: the Route Distinguisher and path identifier count, and labels do not. The count is that set's size | Nothing. The prefix is already in the set |

A peer re-announces a prefix whenever it changes an attribute, which is ordinary BGP. `offered` reads that second announcement as a second prefix and `installed` reads it as the prefix it already has, so `offered` can sit above the maximum while the peer holds far fewer routes.

Neither value is the size of the RIB. Both count what the family delivered to plugins, before import policy, so a counted prefix can still be rejected by a filter.

`installed` keeps one entry per prefix for that family and stops growing at `maximum + 1`, so a refused message cannot make Ze build a map it discards. `offered` keeps a number.

See [peers](peers) for the full prefix limit reference.

## Unrecognized NLRI types in a typed family

RFC 7606 Section 5.4 requires a speaker that advertises a typed address family to discard routes carrying an NLRI type it does not implement. Ze answers this per family, registered by the plugin that owns the family, so compiling a plugin out removes both the advertisement and the obligation.

| Family | Ruling |
|---|---|
| `l2vpn/evpn` | Discard an unrecognized route type. |
| `ipv4/mvpn`, `ipv6/mvpn` | Discard an unrecognized route type (RFC 6514 Section 4 framing). |
| `ipv4/mup`, `ipv6/mup` | Discard an unrecognized route type (draft-ietf-bess-mup-safi Section 3.1 framing). Treat a malformed route of an implemented type as withdrawn (Section 3.1.3.1). Treat a Direct Segment Discovery (Section 3.3.6) or Interwork Segment Discovery (Section 3.3.3) route announced with no Prefix-SID attribute, or whose next hop (DSD) or Address (ISD) disagrees with the IS-IS SRv6 locator originator, as withdrawn. |
| `bgp-ls/bgp-ls` | No discard. RFC 9552 Section 5.2 deviates from Section 5.4 and requires an unknown Link-State NLRI type to be preserved and propagated. |
| Every other family | No discard. A family nobody has ruled on discards nothing. |

Every recognizer answers about the route TYPE. A family whose specification answers a malformed body with treat-as-withdraw also judges the body: BGP-MUP runs every check its decoder makes, so a malformed route leaves the announcement and becomes a withdrawal while its siblings are kept and the session stays up. The withdrawal names the last well-formed generation the peer announced for that route key, never the malformed bytes. See [MUP](bgp-nlri-mup#malformed-routes-on-receipt).

When the length fields do not agree with the section, the boundaries between NLRIs are unknowable, so no decision is made rather than one being guessed, and RFC 7606 Section 5.3 resets the session.

SR-Policy has its own receive rules: a wrong NLRI length or a missing Tunnel Encapsulation attribute is treat-as-withdraw (RFC 9830). See [SR-Policy](bgp-nlri-srpolicy#malformed-routes-on-receipt).

## Extended next-hop

RFC 8950 Extended Next Hop lets you advertise IPv4 NLRI with an IPv6 next-hop or vice versa. Ze supports it through the `nexthop` capability leaf.

```text
capability {
    nexthop {
        ipv4/unicast ipv6;
    }
}
```

This is what you want when you need IPv4 forwarding over an IPv6-only peering session.

Whenever a kernel address-table or neighbor-table change flips whether an IPv6 link-local next hop should be included on an established session (RFC 2545 Section 3, RFC 4659 Section 3.2.1.1), Ze re-advertises affected IPv6-capable candidate families (IPv6 unicast/multicast/labeled, RFC 8950 IPv4-with-IPv6, VPN-IPv6, SR-Policy, and BGP-LS/LS-VPN) in place on the surviving session without resetting it. See [BGP: Attribute rules on egress](bgp#attribute-rules-on-egress).

## See also

- [BGP peers](peers) for the surrounding peer configuration.
- [Plugins: address families](plugins#address-families) for the per-plugin reference.
- [In-tree BGP protocol features](https://github.com/ze-software/ze/blob/main/docs/features/bgp-protocol.md) for the full authoritative table.

> Adapted from [main/docs/features/bgp-protocol.md](https://github.com/ze-software/ze/blob/main/docs/features/bgp-protocol.md) and [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
