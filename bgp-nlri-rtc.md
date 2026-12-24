> **Pre-Alpha.** This page describes behavior that may change.

Route Target Constrain (RFC 4684). IPv4 only (AFI 1 / SAFI 132). Ze decodes received RTC NLRI and encodes Route Target memberships sent with `update text`. There is no config route form for the family.

## Category

Address families.

## Configuration

Ze loads the plugin when a peer configures one of its families, so you do not declare it. This excerpt shows the family block of a peer:

```text
bgp {
    peer upstream {
        session {
            family {
                ipv4/rtc { prefix { maximum 10000; } }
            }
        }
    }
}
```

## Behaviour

RTC is the mechanism route reflectors use to advertise which Route Targets each client is interested in, so the reflector can filter VPN routes efficiently. The plugin decodes received RTC NLRIs and encodes memberships an operator or a script sends.

## Sending a membership

A membership (RFC 4684 Section 4) is either `default`, the zero-length membership in every route target, or an origin AS with a route target, written as the full 96-bit prefix:

```text
send bgp edge1 update text next-hop 192.0.2.1 mp ipv4/rtc add origin-as 65000 route-target 65000:1
send bgp edge1 update text next-hop 192.0.2.1 mp ipv4/rtc add default
send bgp edge1 update text mp ipv4/rtc del origin-as 65000 route-target 65000:1
```

The route target takes the spellings `extended-community` takes for one: `<asn>:<n>`, `<ip>:<n>` or `target:...`. A membership missing its origin AS or its route target is refused rather than written with a zero, and `default` takes neither. One `add` or `del` per section. The ExaBGP bridge carries `announce ipv4 rtc` through the same encoder.

## Interactions

- Ze does not yet use received memberships to constrain the VPN routes it advertises: the family is carried and stored, not acted on.
- Designed to compose with `bgp-nlri-vpn` in a route reflector deployment.

## Source

`main/internal/component/bgp/plugins/nlri/rtc/`

> Adapted from [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md) and [main/docs/architecture/api/update-syntax.md](https://github.com/ze-software/ze/blob/main/docs/architecture/api/update-syntax.md).
