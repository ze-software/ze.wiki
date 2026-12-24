> **Pre-Alpha.** This page describes behavior that may change.

BGP Link-State (RFC 9552, which obsoletes RFC 7752) and its VPN variant. This plugin is the codec: it decodes received BGP-LS NLRI and attributes. Origination of Ze's own IS-IS, OSPF and EPE state is the separate [BGP-LS export](bgp-ls-export) plugin.

## Category

Address families.

## Configuration

Ze loads the plugin when a peer configures one of its families, so you do not declare it. This excerpt shows the family block of a peer:

```text
bgp {
    peer bgpls-collector {
        session {
            family {
                bgp-ls/bgp-ls     { prefix { maximum 100000; } }
                bgp-ls/bgp-ls-vpn { prefix { maximum 100000; } }
            }
        }
    }
}
```

## Behaviour

The plugin decodes BGP-LS NLRI (AFI 16388, SAFI 71 and 72), covering node, link, and prefix types with 40 TLV decoders. Received BGP-LS routes are surfaced through the event stream as structured JSON, which is useful for building topology visualisers, traffic-engineering controllers, and route analytics.

**Unknown NLRI types are skipped, not fatal.** An unrecognized type is preserved and propagated, and the decoder moves on to the next NLRI in the same UPDATE. The 4-octet header carries a Total NLRI Length, so the next NLRI can be located without understanding the type. This matters for densely packed UPDATEs: previously one unknown type early in the message erased the structured view of every NLRI after it, across the looking glass, the API, and the CLI. RFC 9552 section 5.1 requires preserve-and-propagate here, using RFC 7606 section 5.4's own "unless the relevant specification specifies otherwise" clause. For this family, meeting an unrecognized type is the expected case rather than an exceptional one.

**A malformed BGP-LS Attribute is discarded, not the route.** RFC 9552 Section 8.2.2 requires Ze to check the BGP-LS Attribute's TLV lengths against the attribute's own length. When a TLV's declared length runs past the attribute, or the attribute ends inside a TLV header, Ze discards the whole BGP-LS Attribute and keeps processing the rest of the UPDATE: the route stays in the RIB without the BGP-LS Attribute. Ze does not read TLV contents for this check, only the TLV framing, because RFC 9552 Section 8.2.2 bars semantic validation on the session path. This is the general RFC 7606 "Attribute Discard" action, applied at attribute code 29.

**Origination is a separate plugin.** [`bgp-ls-export`](bgp-ls-export) originates standard SAFI 71 Node, Link, Prefix and SRv6 SID NLRIs from Ze's native IS-IS, OSPF and [EPE](bgp-epe) state. There is still no generic text or API encoding of BGP-LS routes, and no SAFI 72 origination.

## Interactions

- `bgp-rib` stores the parsed NLRI but does not run best-path selection on BGP-LS.
- Pairs with external analytics tools that subscribe to the event stream.

## Source

`main/internal/component/bgp/plugins/nlri/ls/` (family registration and the BGP-LS attribute), with the NLRI types, descriptors, TLV codes and JSON rendering in `main/internal/core/bgp/nlri/bgpls/`, so `bgp-ls-export` and other consumers do not import the plugin.

> Adapted from [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md) and the plugin source code.
