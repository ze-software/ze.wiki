> **Pre-Alpha.** This page describes behavior that may change.

Mobile User Plane SAFI for IPv4 (AFI 1 / SAFI 85) and IPv6 (AFI 2 / SAFI 85). The family is decoded, encoded, and originated through the plugin NLRI pipeline, not the legacy core path.

## Category

Address families.

## Configuration

Ze loads the plugin when a peer configures one of its families, so you do not declare it. This excerpt shows the family block of a peer:

```text
bgp {
    peer upstream {
        session {
            family {
                ipv4/mup { prefix { maximum 10000; } }
                ipv6/mup { prefix { maximum 10000; } }
            }
        }
    }
}
```

## Behaviour

MUP is the control plane for 5G Mobile User Plane integration with BGP. The plugin encodes and decodes MUP NLRIs for both address families. Routes carry user plane information that routers in the path use to direct mobile traffic.

MUP is a specialised family. Most deployments do not need it. Enable it when you are integrating Ze into a 5G mobile user plane setup.

## Malformed routes on receipt

A received MUP route is judged by type and by body (draft-ietf-bess-mup-safi Section 3.1):

| Received | Handling |
|---|---|
| A route type the plugin does not implement | Discarded (Section 3.1 framing) |
| A malformed route of an implemented type: mandatory fields overrunning the Length, a one-octet TLV area, a TLV overrunning the NLRI | Treated as withdrawn (Section 3.1.3.1) |
| A Direct Segment Discovery (DSD, Section 3.3.6) or Interwork Segment Discovery (ISD, Section 3.3.3) route announced with no Prefix-SID attribute | Treated as withdrawn |
| A DSD route whose `MP_REACH_NLRI` next hop, or an ISD route whose NLRI Address, disagrees with the IS-IS SRv6 locator originator | Treated as withdrawn. Raises `doctor-bgp-mup-locator-mismatch` |
| A DSD or ISD route whose Prefix-SID locator originator cannot be resolved in the IS-IS locator index | Kept unverified. Raises `doctor-bgp-mup-locator-unresolved` |
| NLRI length fields that do not agree with the attribute | Session reset (RFC 7606 Section 5.3) |

A treat-as-withdraw route leaves the announcement and becomes a withdrawal, in the same UPDATE as an MP_UNREACH_NLRI or in a withdraw-only UPDATE of its own. Its sibling routes are kept byte for byte and the session stays up. The withdrawal never carries the malformed bytes: each peer keeps the last well-formed generation it announced for each route key, and the withdrawal names that generation. When none is held, the peer never installed the route and nothing is relayed. A route whose key cannot form is discarded instead, because no withdrawal can name it. Both cases are logged at debug with the NLRI bytes and counted in `ze_bgp_update_nlri_malformed_total`.

A Prefix-SID that RFC 7606 attribute-discard removes counts as absent, so a DSD or ISD route from an EBGP peer not configured to accept the Prefix-SID (RFC 8669 Section 4) is treated as withdrawn too. When a DSD or ISD route carries a Prefix-SID with an SRv6 Service SID, Ze resolves the locator originator against the in-daemon IS-IS locator-originator index. A mismatch treats the route as withdrawn and raises `doctor-bgp-mup-locator-mismatch`. If the locator originator cannot be resolved, Ze keeps the route unverified and raises `doctor-bgp-mup-locator-unresolved`.

The held generations live as long as the routes they mirror (RFC 4724 Section 4.2): they survive a reconnect that negotiates Graceful Restart, are emptied by one that does not, and an End-of-RIB drops the generations of its family the new session did not announce again.

## Plugin pipeline

The `bgp-nlri-mup` plugin registers four in-process callbacks: `InProcessNLRIDecoder`, `InProcessNLRIEncoder`, `InProcessRouteEncoder`, and `InProcessConfigRouteParser`. Decode, encode, route origination, and config parsing all live in the plugin, so the RIB, filter chain, and central config code need no MUP-specific knowledge. JSON output is rendered through the attribute JSON registry with ExaBGP-compatible key ordering.

## Interactions

- Supports both encode and decode.
- Independent of the other address family plugins.

## Source

`main/internal/component/bgp/plugins/nlri/mup/`

## See also

- [Address Families](address-families) for the full family list.
- [SR-Policy NLRI](bgp-nlri-srpolicy) for the SAFI 73 policy family.
- [Plugins](plugins) for the plugin catalogue.

> Adapted from the mup plugin source code (draft-mpmz-bess-mup-safi).
