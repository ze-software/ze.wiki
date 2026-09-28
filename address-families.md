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

Enable them under `peer { family { } }`:

```text
peer upstream {
    connection { remote { ip 10.0.0.1; } }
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
| IPv4 MVPN | `ipv4/mvpn` | `bgp-nlri-mvpn` | No | Yes |
| IPv6 MVPN | `ipv6/mvpn` | `bgp-nlri-mvpn` | No | Yes |
| IPv4 RTC | `ipv4/rtc` | `bgp-nlri-rtc` | No | Yes |
| IPv4 MUP | `ipv4/mup` | `bgp-nlri-mup` | Yes | Yes |
| IPv6 MUP | `ipv6/mup` | `bgp-nlri-mup` | Yes | Yes |
| IPv4 SR-Policy | `ipv4/sr-policy` | `bgp-nlri-srpolicy` | Yes | Yes |
| IPv6 SR-Policy | `ipv6/sr-policy` | `bgp-nlri-srpolicy` | Yes | Yes |

The "Encode" and "Decode" columns are worth reading carefully. BGP-LS, MVPN, and RTC are decode-only: Ze parses received NLRIs for these families but does not encode them. If you need to send routes in those families, Ze is not the answer.

BGP-LS has one exception: the [`bgp-ls-export`](bgp-ls-export) plugin originates `bgp-ls/bgp-ls` routes from Ze's own IS-IS, OSPF and [EPE](bgp-epe) state. There is still no generic text or API encoding for the family, and `bgp-ls/bgp-ls-vpn` is not originated.

## Enabling a plugin-provided family

All NLRI plugins are internal and loaded automatically. List the family under `peer { family { } }`.

```text
bgp {
    peer upstream {
        connection { remote { ip 10.0.0.1; } }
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

Ze advertises every enabled family in the Multiprotocol Extensions capability (RFC 4760) during OPEN. The session only negotiates the families both peers advertise. If the local side lists `ipv4/unicast` and `ipv6/unicast` and the peer lists only `ipv4/unicast`, only `ipv4/unicast` is active.

The `peer <name> capabilities` command shows the negotiated result after the session is up.

```text
ze# peer upstream capabilities
capabilities {
    four-octet-asn       yes
    route-refresh        yes
    add-path             yes
    graceful-restart     yes
    extended-message     yes
    families [ ipv4/unicast ipv6/unicast ]
}
```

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

The `warning` defaults to 90% of `maximum` when not set. When the received prefix count crosses the warning threshold upward, the BGP reactor pushes a `bgp/prefix-threshold` warning onto the operational report bus, which shows up in `ze show warnings` and on the CLI login banner. When the count crosses the maximum, the session is torn down with NOTIFICATION Cease/MaxPrefixes (subcode 1) unless `teardown false` is set.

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
| `installed` | The set of prefixes this family currently holds, keyed on each NLRI's whole wire encoding, path identifier included. The count is that set's size | Nothing. The prefix is already in the set |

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
| `ipv4/mup`, `ipv6/mup` | Discard an unrecognized route type (draft-ietf-bess-mup-safi Section 3.1 framing). |
| `bgp-ls/bgp-ls` | No discard. RFC 9552 Section 5.2 deviates from Section 5.4 and requires an unknown Link-State NLRI type to be preserved and propagated. |
| Every other family | No discard. A family nobody has ruled on discards nothing. |

The recognizer answers about the route TYPE only. A well-typed but malformed NLRI is a Section 5.3 concern and is handled before this. When the length fields do not agree with the section, the boundaries between NLRIs are unknowable, so no discard decision is made rather than one being guessed.

## Extended next-hop

RFC 8950 Extended Next Hop lets you advertise IPv4 NLRI with an IPv6 next-hop or vice versa. Ze supports it through the `nexthop` capability leaf.

```text
capability {
    nexthop {
        ipv4/unicast ipv6;
        ipv4/unicast ipv4;
    }
}
```

This is what you want when you need IPv4 forwarding over an IPv6-only peering session.

## See also

- [BGP peers](peers) for the surrounding peer configuration.
- [Plugins: address families](plugins#address-families) for the per-plugin reference.
- [In-tree BGP protocol features](https://github.com/ze-software/ze/blob/main/docs/features/bgp-protocol.md) for the full authoritative table.

> Adapted from [main/docs/features/bgp-protocol.md](https://github.com/ze-software/ze/blob/main/docs/features/bgp-protocol.md) and [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
