> **Pre-Alpha.** This section describes behavior that may change.

The BGP subtree of the config. Most of what you do day to day will be peers, capabilities, and address families.

## Pages

- [Peers](peers). Configure a BGP peer end to end. Required fields, capabilities, address families, per-family prefix limits, authentication, dynamic peer groups, and the `attach process` block.
- [Policies](policies). What the current policy surface covers and what it does not.

## Things that changed recently

- Filter definitions live under the top-level `policy { }` root, shared by every protocol; `bgp { policy { } }` is gone. A peer's chain is `filter { import { filters [ ... ]; final accept|reject; } }`, and each configured direction states its own `final`.
- An EBGP session with no explicit import or export policy exchanges no routes in that direction (RFC 8212 Section 3), and Ze logs one warning per closed direction with the `set` command that opens it. IBGP keeps its accepting default.
- An AS_SET or AS_CONFED_SET in a received AS_PATH is treat-as-withdraw (RFC 9774) unless the peer sets `session as-set accept;` (default `withdraw`). On export, every rail except raw injection writes an UPDATE whose AS_PATH holds a set as the withdrawal of its prefixes, logged and counted on `ze_bgp_as_set_withdrawn_total` (RFC 9774 Section 3).
- `session { asn { migration <asn>; } }` runs one iBGP session under either of two local AS numbers (RFC 7705 Section 4.2). An OPEN carrying the wrong peer AS, or AS 0, is refused with Bad Peer AS.
- `route-refresh` and `extended-message` are capability-mode leaves (`enable`, `disable`, `require`, `refuse`), and `link-local-nexthop` is `enable` or `disable`; the bare-word spellings are refused.
- Route injection is `send bgp <selector> update|unicast|blackhole|flowspec|withdraw|raw ...`, and `request commit start|end` brackets a commit window.
- [Address Families](address-families). Every family, the plugin that provides it, and what is encode-only vs decode-only.
- [ADD-PATH](add-path). Multi-path advertisement (RFC 7911).
- [Graceful Restart](graceful-restart). GR (RFC 4724) and Long-Lived GR (RFC 9494).
- [BGP Role](configuration-bgp-role). RFC 9234 role enforcement and OTC filtering.
- [Route Server](route-reflection). Ze as an RFC 7947 route server.
- [Route Injection](route-injection). Text, hex, and base64 UPDATE commands from CLI, scripts, or plugins.
- [Redistribution](redistribution). The filter chain model and how to attach policy plugins.
- [Community Filters](community-filters). Named community sets and ingress/egress tag and strip rules.

## See also

- [Configuration overview](overview) for the YANG model and the commit workflow.
- [Quick start](quick-start) for the shortest path to a session up.
