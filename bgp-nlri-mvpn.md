> **Pre-Alpha.** This page describes behavior that may change.

Multicast VPN (RFC 6513, RFC 6514) for IPv4 (AFI 1 / SAFI 5) and IPv6 (AFI 2 / SAFI 5). Ze decodes all seven route types and encodes route types 5, 6 and 7 (Source Active A-D, Shared Tree Join, Source Tree Join) from config and from `update text`. Decoding runs through the plugin NLRI pipeline, not the legacy core path.

## Category

Address families.

## Configuration

Ze loads the plugin when a peer configures one of its families, so you do not declare it. This excerpt shows the family block of a peer:

```text
bgp {
    peer upstream {
        session {
            family {
                ipv4/mvpn { prefix { maximum 10000; } }
                ipv6/mvpn { prefix { maximum 10000; } }
            }
        }
    }
}
```

## Behaviour

Decodes MVPN NLRIs for both address families, parsing the seven standard MVPN route types into structured JSON for the event stream.

## Originating routes

Route types 5, 6 and 7 can be originated, in config or through `update text`. Both entry points take the same words and go through one parser:

```text
nlri {
    ipv4/mvpn add shared-join rp 10.99.199.1 group 239.251.255.228 rd 65000:99999 source-as 65000
    ipv4/mvpn add source-join source 10.99.12.2 group 239.251.255.228 rd 65000:99999 source-as 65000
    ipv4/mvpn add source-ad source 10.99.12.4 group 239.251.255.228 rd 65000:99999
}
```

```text
send bgp edge1 update text next-hop 10.10.6.3 extended-community [ target:192.168.94.12:5 ] \
  mp ipv4/mvpn add shared-join rp 10.99.199.1 group 239.251.255.228 rd 65000:99999 source-as 65000
```

| Field | Route types | Meaning |
|---|---|---|
| `shared-join`, `source-join`, `source-ad` | 6, 7, 5 | RFC 6514 Section 4 route type |
| `rp` or `source` | all | the C-RP address for a shared join, the C-S address otherwise |
| `group` | all | the C-G address |
| `rd` | all | Route Distinguisher, required |
| `source-as` | 6 and 7 only | the Source AS field of a C-multicast route (RFC 6514 Section 4.6) |

The AFI decides the address family: an IPv6 source or group under `ipv4/mvpn` is refused. A join route without `source-as` is refused, because AS 0 on the wire cannot be told from an AS the operator chose. An MVPN route carries no NEXT_HOP attribute: the next hop rides in MP_REACH_NLRI alone (RFC 4760 Section 3). Routes with the same attributes are packed into one UPDATE.

Route types 1 to 4 (Intra-AS and Inter-AS I-PMSI A-D, S-PMSI A-D, Leaf A-D) are decoded but cannot be originated.

## Plugin pipeline

The `bgp-nlri-mvpn` plugin registers an NLRI decoder, an NLRI encoder (used by `update text`) and a config route parser, so MVPN NLRIs flow through the same plugin pipeline as the other families. The plugin also registers the PMSI Tunnel path attribute (type 22, RFC 6514) so received MVPN updates render correctly. JSON output is produced through the attribute JSON registry with ExaBGP-compatible key ordering.

## Interactions

- Originates route types 5, 6 and 7 only.
- `bgp-rib` stores MVPN routes keyed on their full wire bytes, so best-path changes are recorded and published for the family like any other non-CIDR family.

## Source

`main/internal/component/bgp/plugins/nlri/mvpn/`

## See also

- [Address Families](address-families) for the full family list.
- [VPN NLRI](bgp-nlri-vpn) for unicast L3VPN.
- [Plugins](plugins) for the plugin catalogue.

> Adapted from the mvpn plugin source code (RFC 6513 / RFC 6514).
