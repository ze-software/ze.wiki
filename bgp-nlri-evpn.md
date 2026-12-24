> **Pre-Alpha.** This page describes behavior that may change.

L2VPN EVPN (AFI 25 / SAFI 70), per RFC 7432. Encodes and decodes all five EVPN route types.

## Category

Address families.

## Configuration

Ze loads the plugin when a peer configures one of its families, so you do not declare it. This excerpt shows the family block of a peer:

```text
bgp {
    peer upstream {
        session {
            family {
                l2vpn/evpn { prefix { maximum 10000; } }
            }
        }
    }
}
```

## Behaviour

The plugin handles all five EVPN route types: Ethernet Auto-Discovery, MAC/IP Advertisement, Inclusive Multicast Ethernet Tag, Ethernet Segment, and IP Prefix. Routes are parsed into their structured form for event subscribers and re-encoded for forwarding.

EVPN is what you use for L2VPN services over a BGP control plane. Pair with the VXLAN or MPLS-based dataplane of your choice.

**Ze is a control-plane relay, not a PE.** There is no MAC-VRF or EVI, no bridge or MAC learning, no ARP/ND cache, and no EVPN forwarding plane. Ze parses, stores, and re-advertises EVPN routes; it does not terminate the service.

Most RFC 7432 requirements bind a PE, so Ze does not meet them today. The [RFC 7432 summary](https://github.com/ze-software/ze/blob/main/standards/rfc/short/rfc7432.md) names each one and records it as a gap.

### Origination checks

- An IP Prefix route names its Overlay Index with `overlay-index none|esi|gateway-ip`, in native config, the route command and `update text` (RFC 9136 Section 3.1). The ESI must be non-zero only when `esi` is the index, and the GW IP only when `gateway-ip` is; without the keyword both must be zero. Each refusal names the field, the reason and the fix.
- An Ethernet A-D per ES route takes `redundancy-mode all-active|single-active`. Origination refuses an ESI Label extended community whose Single-Active flag contradicts the mode, and an All-Active ESI Label whose MPLS label is reserved (0 to 15) (RFC 7432 Section 8.2.1). Each refusal names the community to use instead.

On decode, the MAC/IP Advertisement and Ethernet Segment route types reject a malformed IP Address Length rather than accepting it. Only 0, 32, and 128 are valid; anything else is an error, not a value to work around.

## Interactions

- Works alongside `bgp-nlri-vpn` when you mix L2 and L3 VPN services.
- Supports both encode and decode.

## Source

`main/internal/component/bgp/plugins/nlri/evpn/`

> Adapted from [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md) and [main/docs/architecture/api/update-syntax.md](https://github.com/ze-software/ze/blob/main/docs/architecture/api/update-syntax.md).
