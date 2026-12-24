> **Pre-Alpha.** This page describes behavior that may change.

SR-Policy NLRI (SAFI 73, RFC 9830) carries Segment Routing policy information over BGP. Ze ships the `bgp-nlri-srpolicy` plugin for both IPv4 and IPv6 SR-Policy families. The family is decoded, encoded, and originated entirely through the plugin NLRI pipeline, not the legacy core path.

## Category

Address families.

## Families

| Family | Config name | AFI / SAFI | Encode | Decode |
|---|---|---|---|---|
| IPv4 SR-Policy | `ipv4/sr-policy` | 1 / 73 | Yes | Yes |
| IPv6 SR-Policy | `ipv6/sr-policy` | 2 / 73 | Yes | Yes |

## Configuration

Enable SR-Policy as an address family on a peer:

```text
bgp {
    peer controller {
        connection { local { ip 10.0.0.2; } remote { ip 10.0.0.1; } }
        session {
            router-id 10.0.0.2;
            asn { local 65000; remote 65100; }
            family {
                ipv4/sr-policy { prefix { maximum 10000; } }
                ipv6/sr-policy { prefix { maximum 10000; } }
            }
        }
    }
}
```

## Plugin pipeline

The plugin registers as `bgp-nlri-srpolicy` and wires four in-process callbacks into the registry:

| Callback | Role |
|---|---|
| `InProcessNLRIDecoder` | Decodes received SR-Policy NLRI hex into structured fields. |
| `InProcessNLRIEncoder` | Encodes the NLRI key fields (distinguisher, color, endpoint) to wire hex. |
| `InProcessRouteEncoder` | Builds a full UPDATE from a route command, including the Tunnel Encapsulation attribute. |
| `InProcessConfigRouteParser` | Parses config and ExaBGP-migrated route text into a pre-built NLRI plus attribute bytes. |

The two SR-Policy families also register with the NLRI splitter so the RIB and filter chain see them like any other family. Decoding, JSON rendering, and re-encoding all happen in the plugin, so the central config and reactor code carry no SR-Policy-specific knowledge.

## NLRI format

Each SR-Policy NLRI encodes a Distinguisher (4 bytes), Color (4 bytes), and Endpoint address (4 bytes for IPv4, 16 bytes for IPv6). The NLRI is carried in MP_REACH_NLRI / MP_UNREACH_NLRI attributes.

## JSON output

SR-Policy NLRIs render through the attribute JSON registry. The plugin's `AppendJSON` writes the fields directly into the output buffer with keys in alphabetical order (`color`, `distinguisher`, `endpoint`) so the result matches `json.Marshal(map[string]any)` and stays ExaBGP-compatible.

```json
{"color":100,"distinguisher":0,"endpoint":"10.0.0.1"}
```

## Tunnel Encapsulation attribute

SR-Policy routes carry the Tunnel Encapsulation attribute (type 23, RFC 9012) holding the candidate path: preference, binding SID, SRv6 binding SID, one or more segment lists, and optional policy or candidate-path names. Ze parses Tunnel Encapsulation TLVs on received updates and preserves them on forwarded updates.

Sub-TLVs are parsed on demand: the attribute keeps each Tunnel Type TLV as raw bytes and only walks the sub-TLVs when a caller asks for a field (for example the Preference value). Sub-TLV types 0-127 use a 1-byte length and 128-255 use a 2-byte length per RFC 9012 Section 3. Unknown tunnel types and sub-TLVs are preserved unchanged for forwarding.

The config route parser builds the Tunnel Encapsulation attribute from the route's words, in a peer's `nlri { }` block:

```text
nlri {
    ipv4/sr-policy add distinguisher 0 color 100 endpoint 10.0.0.1 preference 100 binding-sid mpls 24000 segment-list weight 1 segment type-a mpls 16001
}
```

The same words work in `update text`, where the section goes to the same parser, so both build the same bytes:

```text
send bgp * update text next-hop 192.0.2.1 mp ipv4/sr-policy add distinguisher 0 \
  color 300 endpoint 10.0.0.3 preference 300 segment-list weight 1 segment type-a mpls 16001
```

A `del` section names only the three NLRI fields. The route words are `preference`, `priority`, `binding-sid`, `srv6-binding-sid`, `segment-list` (with `weight` and `segment type-a mpls <label>` or `segment type-b srv6 <sid>`), `policy-name` and `candidate-path-name`.

The TunnelEncap sub-TLV building lives entirely in the plugin, following the registration pattern. Segment type-A (MPLS) and type-B (SRv6) sub-sub-TLVs use the draft numbering (type 1 and type 13) that ExaBGP emits, which is intentional for migration wire-format compatibility.

### Binding SID forms

An SR-Policy route carries an SRv6 Binding SID in one of two sub-TLVs, and the operator chooses which:

| Route keyword | Sub-TLV written | Value |
|---|---|---|
| `srv6-binding-sid <ipv6-address>` | SRv6 Binding SID, type 20 (RFC 9830 Section 2.4.3) | Length 18: Flags, RESERVED, the 16-octet SID |
| `binding-sid srv6 <ipv6-address>` | Binding SID, type 13 (RFC 9830 Section 2.4.2) | Length 18: Flags, RESERVED, the 16-octet SID |
| `binding-sid mpls <label>` | Binding SID, type 13 | Length 6: Flags, RESERVED, the label entry |
| `binding-sid null` | Binding SID, type 13 | Length 2: Flags, RESERVED, no BSID |

RFC 9830 recommends type 20 for an SRv6 BSID and keeps the type-13 form for speakers that followed early drafts, so use `binding-sid srv6` only toward such a peer. `binding-sid srv6` takes an IPv6 address; an IPv4, IPv4-mapped or zoned address is refused at load. One Binding SID sub-TLV is written per route: when a route names several `binding-sid` forms, `mpls` wins over `srv6`, which wins over `null`. The unassigned flag bits are left clear; Ze does not request S-Flag or I-Flag behavior.

Labels are range-checked before any UPDATE is built: `binding-sid mpls` accepts 16 to 1048575 (0 to 15 are the reserved MPLS values RFC 9830 Section 2.4.2 forbids), and `type-a mpls` accepts 0 to 1048575. A value outside the range is refused with the token, the value and the range.

### Decoding

`ze show bgp decode ... | json` shows a received Tunnel Encapsulation attribute under `tunnel-encapsulation`, one entry per tunnel TLV. A Binding SID sub-TLV is shown with its `flags` and its `mpls-label` (Length 6), its `srv6-sid` (Length 18), or neither (Length 2); any other length is shown `malformed` with its value octets in hex. The SRv6 Binding SID sub-TLV (type 20) is shown the same way. Every other sub-TLV is shown as its `type` and its `value` in hex. `ze plugin bgp-nlri-srpolicy --nlri <hex> [--family <family>] [--text]` decodes one NLRI body alone, without Path Identifiers.

### Malformed routes on receipt

An SR-Policy NLRI whose length is not 12 octets (AFI 1) or 24 octets (AFI 2) makes its UPDATE treat-as-withdraw, and NLRI framing that cannot be walked resets the session (RFC 9830 Section 5). An SR-Policy announcement with no Tunnel Encapsulation attribute is treat-as-withdraw (RFC 9830 Section 4.2.1).

## ExaBGP bridge

SR-Policy NLRIs are supported through the ExaBGP bridge (`ze exabgp plugin`), allowing existing scripts to announce and withdraw SR-Policy routes. The ExaBGP config migration pipeline also routes `ipv4/sr-policy` and `ipv6/sr-policy` blocks to the plugin's config route parser, so migrated SR-Policy routes build correctly instead of falling through to the standard prefix parser.

## Behaviour

The plugin registers the two SR-Policy families with the NLRI splitter. It decodes incoming SR-Policy NLRIs, makes them available to the RIB and filter chain, and re-encodes them on the egress path. A top-level `path-information` in `update text` applies to an SR-Policy section too, so the NLRI goes out with that Path Identifier ahead of it (RFC 7911 Section 3).

## Interactions

| Plugin | Interaction |
|---|---|
| `bgp-rib` | Stores SR-Policy routes alongside other families. |
| `bgp-rs` | Route server forwards SR-Policy NLRIs to clients. |
| `bgp-filter-community` | Community filters apply to SR-Policy routes. |

## Source

`main/internal/component/bgp/plugins/nlri/srpolicy/`

## See also

- [Address Families](address-families) for the full family list.
- [SRv6](srv6) for Segment Routing over IPv6 with Prefix-SID.
- [Plugins](plugins) for the plugin catalogue.

> Adapted from the srpolicy plugin source code and RFC 9830 / RFC 9012.
