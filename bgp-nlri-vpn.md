> **Pre-Alpha.** This page describes behavior that may change.

MPLS-VPN address families: IPv4 VPN (AFI 1 / SAFI 128) and IPv6 VPN (AFI 2 / SAFI 128), per RFC 4364.

## Category

Address families.

## Configuration

Ze loads the plugin when a peer configures one of its families, so you do not declare it. This excerpt shows the family block of a peer:

```text
bgp {
    peer upstream {
        session {
            family {
                ipv4/mpls-vpn { prefix { maximum 500000; } }
                ipv6/mpls-vpn { prefix { maximum 100000; } }
            }
        }
    }
}
```

## Behaviour

Encode and decode both VPN address families. Routes carry a Route Distinguisher (RD) and MPLS labels in addition to the prefix. The plugin handles the wire encoding for RD, labels, and the rest of the VPN NLRI shape. Label handling is built into the VPN plugin itself.

Under ADD-PATH, a VPN NLRI carries its Path Identifier even when it is 0. A received withdrawal removes only the route with the matching RD, prefix and Path Identifier; the Compatibility field does not affect the match, and a withdrawal Ze sends for a route that carried a label stack writes the single Compatibility field 0x800000 (RFC 8277 Section 2.4). `update text` writes a VPN route with `rd`, `label [ ... ]` and `mp ipv4/mpls-vpn add <prefix>`:

```text
send bgp * update text rd 63333:100 label [ 110 200 ] next-hop 10.0.99.12 \
  mp ipv4/mpls-vpn add 128.0.64.0/18
```

## Interactions

- Supports both encode and decode: you can send and receive VPN routes.
- `bgp-nlri-rtc` (Route Target Constrain) carries memberships, but Ze does not yet use them to constrain the VPN routes it advertises.

## Source

`main/internal/component/bgp/plugins/nlri/vpn/`

> Adapted from [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md) and [main/docs/architecture/api/update-syntax.md](https://github.com/ze-software/ze/blob/main/docs/architecture/api/update-syntax.md).
