> **Pre-Alpha.** This section describes behavior that may change.

The BGP subtree of the config. Most of what you do day to day will be peers, capabilities, and address families.

## Pages

- [Peers](peers). Configure a BGP peer end to end. Required fields, capabilities, address families, per-family prefix limits, authentication, dynamic peer groups, and the `attach process` block.
- [Policies](policies). What the current policy surface covers and what it does not.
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
