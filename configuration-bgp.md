> **Pre-Alpha.** This section describes behavior that may change.

The BGP subtree of the config. Most of what you do day to day will be peers, capabilities, and address families.

## Pages

- [Peers](peers). Configure a BGP peer end to end. Required fields, capabilities, address families, per-family prefix limits, authentication, dynamic peer groups, and the message bus that carries a peer's messages to plugins.
- [Policies](policies). What the current policy surface covers and what it does not.
- [Address Families](address-families). Every family, the plugin that provides it, and what is encode-only vs decode-only.
- [ADD-PATH](add-path). Multi-path advertisement (RFC 7911).
- [Graceful Restart](graceful-restart). GR (RFC 4724) and Long-Lived GR (RFC 9494).
- [BGP Role](configuration-bgp-role). RFC 9234 role enforcement and OTC filtering.
- [Route Server](route-reflection). Ze as an RFC 7947 route server or an RFC 4456 route reflector.
- [Route Injection](route-injection). Text, hex, and base64 UPDATE commands from CLI, scripts, or plugins.
- [Redistribution](redistribution). The filter chain model and how to attach policy plugins.
- [Community Filters](community-filters). Named community sets and ingress/egress tag and strip rules.

## Points to know before you write a config

- An EBGP session with no explicit import or export policy exchanges no routes in that direction (RFC 8212 Section 3), and Ze logs one warning per closed direction with the `set` command that opens it. For ordinary BGP transit via `bgp-rib`, internal peers without an export policy reject learned routes with `doctor-bgp-learned-export-no-policy`, while local announcements remain permitted.
- Filter definitions live under the top-level `policy { }` root, shared by every protocol; `bgp { policy { } }` is gone. A peer's chain is `filter { import { filters [ ... ]; final accept; } }`. `final` is `accept` or `deny`, and each configured direction states its own.
- Every peer needs `connection { local { ip } }`, its own or its group's. Write an address, or `auto`.
- The BGP plugins need no per-peer wiring. `attach process` is retired and refused: every configured plugin receives and sends what it registered for, and a `bus { }` block narrows that. See [Programs and the message bus](peers#programs-and-the-message-bus).
- A route server client is a peer with `session { rs-client true; }`. A route reflector client is one with `session { route-reflector-client true; }`, and the reflector declares the `bgp-rr` endpoint. See [Route Server](route-reflection).
- A peer whose import filter still waits for data, such as an IRR prefix list, brings up no session and shows `filter-data-wait`. See [Waiting for filter data](peers#waiting-for-filter-data).
- Two peers of one AS that present the same router-id are accepted with a warning. `bgp { session { allow-shared-router-id } }` silences the warning (`true`) or refuses the second peer (`false`).
- An EBGP route whose AS_PATH does not start with the peer's AS is handled as withdrawn. Set `session { enforce-first-as false; }` on a session to a route server that does not prepend its AS.
- TCP MD5 is not enforced on a [dynamic peer group](peers#md5-and-ttl-on-a-dynamic-group) yet.
- `session { next-hop }` is removed. Outbound next-hop rewriting is unified in export filter chains through built-in `next-hop:auto`, `next-hop:self`, and `next-hop:unchanged` references and the `set { next-hop ...; }` action of a `policy { statement }`.
- `graceful-restart` is split into `short-lived` (code 64, RFC 4724) and `long-lived` (code 71, RFC 9494) containers with per-family LLGR stale times.
- `bgp { epe }` and `bgp { ls-export }` are nested under `bgp` instead of top-level blocks.
- Opt-in `bgp { pre-policy-rib }` retains received routes before inbound import policy for listed peers and families. Inspect them with `show rib bgp | pre-policy`.
- `behavior { op-queue-size }` is live-reloadable on a running peer.
- RFC 8097 Origin Validation State extended community (`0x43/0x00`) eBGP boundaries are controlled by `session { accept-origin-validation-state }` and `session { send-origin-validation-state }` (both default `false`, iBGP unaffected).
- `show bgp peer | limit family <afi/safi>` lists the peers configured for one address family, and `request bgp reset all|external|peer-group` provides scoped bulk session resets and route refreshes.
- An AS_SET or AS_CONFED_SET in a received AS_PATH is treat-as-withdraw (RFC 9774) unless the peer sets `session as-set accept;` (default `withdraw`). On export, every rail except raw injection writes an UPDATE whose AS_PATH holds a set as the withdrawal of its prefixes, logged and counted on `ze_bgp_as_set_withdrawn_total` (RFC 9774 Section 3).
- `session { asn { migration <asn>; } }` runs one iBGP session under either of two local AS numbers (RFC 7705 Section 4.2). An OPEN carrying the wrong peer AS, or AS 0, is refused with Bad Peer AS.
- `route-refresh` and `extended-message` are capability-mode leaves (`enable`, `disable`, `require`, `refuse`), and `link-local-nexthop` is `enable` or `disable`; the bare-word spellings are refused.
- Route injection is `send bgp <selector> update|unicast|blackhole|flowspec|withdraw|raw ...`, and `request commit start|end` brackets a commit window.

## See also

- [Configuration overview](overview) for the YANG model and the commit workflow.
- [Quick start](quick-start) for the shortest path to a session up.

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
