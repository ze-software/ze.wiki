> **Pre-Alpha.** This page describes behavior that may change.

BGP FlowSpec (RFC 8955, RFC 8956) for IPv4 and IPv6, plus the VPN variants. Carries traffic filtering rules instead of routing information. All four families are decoded, encoded, and originated through the plugin NLRI pipeline, not the legacy core path.

## Category

Address families.

## Configuration

Ze loads the plugin when a peer configures one of its families, so you do not declare it. This excerpt shows the family block of a peer:

```text
bgp {
    peer upstream-flowspec {
        session {
            family {
                ipv4/flow     { prefix { maximum 1000; } }
                ipv6/flow     { prefix { maximum 1000; } }
                ipv4/flow-vpn { prefix { maximum 1000; } }
                ipv6/flow-vpn { prefix { maximum 1000; } }
            }
        }
    }
}
```

## Behaviour

The plugin encodes and decodes all four FlowSpec families: IPv4 (AFI 1 / SAFI 133), IPv6 (AFI 2 / SAFI 133), and the two VPN variants (SAFI 134). Rules carry a set of match conditions (source prefix, destination prefix, protocol, port ranges, TCP flags, ICMP types) and traffic actions (drop, rate-limit, redirect to VRF). The `rate-limit:N:bytes` action (RFC 8955) specifies a byte-per-second cap.

The traffic action rides in the EXTENDED_COMMUNITIES attribute. Three actions have no colon in their name: `discard`, `copy-to-nexthop`, and `redirect-to-nexthop-draft`. One keyword table serves both the config parser and the `update text` parser, so a rule an operator can write in config can also be expressed through the API. See [FlowSpec injection](flowspec-injection#what-could-go-wrong).

The colon-carrying actions (`rate-limit`, `rate-limit-packets`, `mark`, `redirect`) went through three separate encoders, one per entry point (config, `update text`, and this plugin), and they disagreed: a DSCP over 63 silently overflowed into the RFC 8955 Section 7.5 reserved bits instead of being refused, `mark 0` and `rate-limit 0` were read as "no action" and dropped even though RFC 8955 Section 7.1 gives a traffic-rate of 0 the meaning "discard all traffic for this flow" and DSCP 0 is a real value (CS0), and a redirect naming a 4-octet AS was accepted by one entry point and refused by another. One encoder now serves all three entry points, refuses a DSCP outside 0-63 and a NaN or infinite rate instead of miscoding them, and every entry point supports the RT-redirect (type 0x81) form RFC 8955 Section 7.4 defines.

Match criteria (`protocol`, `next-header`, `tcp-flags`, `fragment`) also went through separate vocabularies that had drifted: the config-side protocol name table did not know `icmpv6`, `ospf`, or `sctp`, and a name it did not recognize was silently dropped rather than refused, so `protocol =sctp` produced a rule with no protocol component that matched every protocol instead of only SCTP. One protocol, TCP-flag, and fragment-flag table now serves the config parser, the `update text` encoder, and the decoder.

## Validation against unicast routes (RFC 8955 Section 6)

A received FlowSpec rule is authorized against the best unicast route covering its destination before it is selected, published, or forwarded. The procedure is RFC 8955 Section 6 as revised by RFC 9117 Section 4:

- The rule's originator must match the originator of the best covering unicast route in the same AFI, using ORIGINATOR_ID when present and the peer transport address otherwise.
- An external rule's leftmost AS_SEQUENCE ASN must match the covering unicast route's leftmost ASN. An empty or confederation-only AS_PATH marks a locally originated controller rule.
- A more-specific unicast route from another neighbouring AS makes the rule infeasible.
- VPN FlowSpec is checked against VPN unicast with the same Route Distinguisher.

An infeasible rule stays in its peer's RIB and is re-checked whenever unicast best paths, validation states, or sessions change. The next hop is ignored, per Section 4. Authorization needs `bgp-rib`, in process or forked (a forked RIB answers the FlowSpec gate through its command, and a missing provider fails closed): enabling a FlowSpec family derives a `bgp-rib` receive binding (`bgp:update-received` and `bgp:state`) for every peer, and a configuration that narrows it is refused. A peer that sends FlowSpec therefore also needs the unicast family that carries the covering route. The firewall bridge installs only the rule BGP selected, and removes it when authorization is lost.

### Rules no packet can match

A rule whose components admit no packet (an AND group such as `>100&<50`, a DSCP above 63, a port component with a protocol other than TCP or UDP, an IPv6 next header that is an extension header, a fragment combination no packet carries) is refused from config and from `update text`, with an error naming the components and the change that makes the rule match. The ExaBGP migration drops such a rule with a warning so the rest of the config still loads. A received rule no packet can match stays in the peer's RIB but never becomes feasible, so Ze neither installs nor forwards it.

### Selected rules in the kernel

When the [FlowSpec firewall bridge](flowspec-injection) installs a selected rule:

- A traffic-rate-packets action (`0x800c`) with value zero discards every matching packet, the same as a zero byte rate (`0x8006`); it is not read as "no limiter". Other destinations are unaffected, and withdrawing the rule or replacing it with a positive rate restores delivery. A Linux test drives this from the selected-route callback through the real nftables backend and checks the drops and the rule counters. It does not cover the RIB authorization step before it.
- Actions from more than one rule can apply to one packet. A more-specific rule can mark a packet's DSCP and continue to a covering rule that samples it, so both take effect. Clearing Terminal Action on the first rule keeps its mark but stops the later sampling action.

DSCP marking uses nftables payload writes, which Linux allows only in a network namespace that belongs to the initial user namespace.

To inject a rule by hand, write the family with `mp`:

```text
send bgp 192.0.2.10 update text extended-community discard mp ipv4/flow add destination-ipv4 10.0.0.0/8 protocol tcp destination-port =80
send bgp 192.0.2.10 update text mp ipv4/flow del destination-ipv4 10.0.0.0/8 protocol tcp destination-port =80
```

### Redirect-to-IP from an EBGP peer

`flowspec-redirect-check` applies the draft-simpson-idr-flowspec-redirect-02 Section 3 check to a rule from an EBGP peer that carries a redirect-to-IP action (0x0800) to next hop X. Ze finds the longest unicast match for X in the rule's own domain (a flow-vpn rule's Route Distinguisher); when its origin AS is not the peer's AS, Ze keeps the rule but drops the action, installing and forwarding it without 0x0800 and with a zero next-hop length. The check runs by default; `flowspec-redirect-check { enabled false; }` turns it off, at the bgp, group or peer level (the most specific wins).

Prefix components name their family: `destination-ipv4`, `destination-ipv6`, `source-ipv4`, `source-ipv6`. The bare `destination` and `source` keywords are gone. Port components are refused unless the protocol is TCP or UDP (RFC 8955 Sections 4.2.2.4 to 4.2.2.6).

FlowSpec rules are what you advertise to upstream providers for remote-triggered blackholing and traffic scrubbing. The [FlowSpec injection blueprint](flowspec-injection) has a worked example.

## Plugin pipeline

The `bgp-nlri-flowspec` plugin registers four in-process callbacks: `InProcessNLRIDecoder`, `InProcessNLRIEncoder`, `InProcessRouteEncoder`, and `InProcessConfigRouteParser`. Decode, encode, route origination, and config parsing all live in the plugin, so the RIB, filter chain, and central config code need no FlowSpec-specific knowledge. JSON output is rendered through the attribute JSON registry with ExaBGP-compatible key ordering. The plugin ships its own YANG schema for the FlowSpec match-and-action grammar.

## Interactions

- Supports both encode and decode for all four families.
- Interacts with the BGP Role plugin for per-peer FlowSpec trust boundaries.

## Source

`main/internal/component/bgp/plugins/nlri/flowspec/`

## See also

- [Address Families](address-families) for the full family list.
- [FlowSpec injection](flowspec-injection) for a worked example.
- [Plugins](plugins) for the plugin catalogue.

> Adapted from the flowspec plugin source code (RFC 8955 / RFC 8956).
