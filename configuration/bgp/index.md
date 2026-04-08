> **Pre-Alpha.** This section describes behavior that may change.

The BGP subtree of the config. Most of what you do day to day will be peers, capabilities, and address families.

## Pages

- [Peers](configuration/bgp/peers). Configure a BGP peer end to end. Required fields, capabilities, address families, prefix limits, and authentication.
- [Policies](configuration/bgp/policies). What the current policy surface covers and what it does not.
- [Address Families](configuration/bgp/address-families). Every family, the plugin that provides it, and what is encode-only vs decode-only.
- [ADD-PATH](configuration/bgp/add-path). Multi-path advertisement (RFC 7911).
- [Graceful Restart](configuration/bgp/graceful-restart). GR (RFC 4724) and Long-Lived GR (RFC 9494).
- [BGP Role](configuration/bgp/bgp-role). RFC 9234 role enforcement and OTC filtering.
- [Route Server](configuration/bgp/route-reflection). Ze as an RFC 7947 route server.
- [Route Injection](configuration/bgp/route-injection). Text, hex, and base64 UPDATE commands from CLI, scripts, or plugins.
- [Redistribution](configuration/bgp/redistribution). The filter chain model and how to attach policy plugins.
- [Community Filters](configuration/bgp/community-filters). Named community sets and ingress/egress tag and strip rules.

## See also

- [Configuration overview](configuration/overview) for the YANG model and the commit workflow.
- [Quick start](first-steps/quick-start) for the shortest path to a session up.
