> **Pre-Alpha.** This page describes behavior that may change.

MPLS labelled unicast for IPv4 (AFI 1 / SAFI 4) and IPv6 (AFI 2 / SAFI 4).

## Category

Address families.

## Configuration

```text
plugin {
    external nlri-labeled { run "ze plugin bgp-nlri-labeled"; encoder json; }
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

Encode and decode labelled unicast NLRIs. Each route carries one or more MPLS labels in the NLRI prefix, plus the IPv4 or IPv6 prefix itself. The plugin handles the label-stack encoding and decoding for both single and multi-label routes.

This is the family the `bgp-nlri-vpn` plugin depends on for its label encoding. If you load `bgp-nlri-vpn`, you also need `bgp-nlri-labeled`.

## Interactions

- `bgp-nlri-vpn` depends on this plugin for the label encoding logic.
- Supports both encode and decode.

## Source

`main/internal/component/bgp/plugins/nlri/labeled/`
