> **Pre-Alpha.** This page describes behavior that may change.

MPLS labelled unicast for IPv4 (AFI 1 / SAFI 4) and IPv6 (AFI 2 / SAFI 4).

## Category

Address families.

## Configuration

```text
plugin {
    internal nlri-labeled { use bgp-nlri-labeled }
}

bgp {
    peer upstream {
        family {
            ipv4/mpls-label { prefix { maximum 100000; } }
            ipv6/mpls-label { prefix { maximum 100000; } }
        }
    }
}
```

## Behaviour

Encode and decode labelled unicast NLRIs. Each route carries one or more MPLS labels in the NLRI prefix, plus the IPv4 or IPv6 prefix itself. The plugin handles the label-stack encoding and decoding for both single and multi-label routes. `label` takes a list, because an MPLS label stack is one (RFC 8277 Section 2): `label [ 110 200 ]` writes two labels with Bottom of Stack on the last, and each value is held to 20 bits.

A withdrawal of a route that carried a label stack carries the single Compatibility field 0x800000 in place of the stack (RFC 8277 Section 2.4), on every writer, so the receiver matches the route it holds. Under ADD-PATH, the Path Identifier is written ahead of the NLRI in UPDATE events and on the wire, a Path Identifier of 0 included.

## Interactions

- Supports both encode and decode.

## Source

`main/internal/component/bgp/plugins/nlri/labeled/`
