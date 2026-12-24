> **Pre-Alpha.** This page describes behavior that may change.

The core BGP plugin implementing RFC 4271. It provides the BGP finite state machine (Idle, Connect, Active, OpenSent, OpenConfirm, Established), OPEN/UPDATE/KEEPALIVE/NOTIFICATION message handling, the peer reactor, and the plugin event bus bridge.

## Category

Core.

## Configuration

The plugin is loaded automatically when a `bgp` configuration block is present.

```text
bgp {
    router-id 10.0.0.1;
    session { asn { local 65000; } }

    peer upstream {
        connection {
            remote { ip 10.0.0.2; }
            local  { ip 10.0.0.1; }
        }
        session {
            asn { remote 65001; }
            family { ipv4/unicast { prefix { maximum 1000000; } } }
        }
        filter {
            import { final accept; }
            export { final accept; }
        }
    }
}
```

The `filter` block is what lets routes pass: an EBGP session exchanges none in a direction that has no explicit policy (RFC 8212).

The `bgp` config root triggers loading. `FatalOnConfigError` is set, so the daemon exits if the BGP configuration is invalid. For the full peer surface (session policy, capabilities, filters, address families, authentication) see [Peers](peers).

## Multipath

`bgp/multipath/` configures equal-cost multipath (ECMP) across BGP paths.

```text
bgp {
    multipath {
        maximum-paths  4;
        relax-as-path  false;
    }
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `maximum-paths` | uint16 (1–256) | `1` | Maximum number of equal-cost paths installed in the FIB for the same prefix. `1` disables multipath. |
| `relax-as-path` | boolean | `false` | When `true`, AS-path length must match but the content does not have to. Equivalent to `bgp bestpath as-path multipath-relax` on other vendors. When `false`, multipath requires identical AS-path length and content. |

Multipath operates on the post-best-path selection output: after best-path picks one winner, any additional paths that tie on the usual comparison attributes (up to `maximum-paths`) are also installed for forwarding. `show rib | ecmp` lists the prefixes that have more than one.

## Aggregation

`bgp { aggregate <prefix> { } }` makes `bgp-rib` build one IPv4 or IPv6 aggregate while selected routes more specific than the prefix exist (RFC 4271 Section 9.2.2.2). Ze installs it in the Loc-RIB and announces it.

| Leaf | Default | Meaning |
|---|---|---|
| `next-hop` | a local address of the family | The local address to use when the next hops of the contributors differ. An address that is not local suppresses the aggregate. |
| `aggregator` | `true` | Attach an AGGREGATOR attribute with the local AS and router ID. |
| `brief-origin-as` | none | End the AS_PATH after the right-most instance of this AS (RFC 9774 Section 5.2). |

The AS_PATH is the leading sequence that all contributors share and never holds an AS_SET. ORIGIN is the worst of the contributors. Routes whose MULTI_EXIT_DISC differs are not aggregated: Ze suppresses the aggregate and logs a warning that names the prefix. Unit tests cover the feature, and no functional or interoperability test does yet.

## Global settings

| Leaf | Default | Meaning |
|---|---|---|
| `as-notation` | `asplain` | How Ze prints AS numbers: `asplain`, `asdot`, or `asdot+` (RFC 5396). Input is accepted in any of the three. |
| `session/allow-shared-router-id` | absent | What Ze does when a second peer of one AS presents a router-id already in use: accept with a warning (absent), accept (`true`), or refuse (`false`). See [Peers](peers#bgp-identifier-uniqueness-rfc-6286). |
| `update-delay/max-delay` | 0 (off) | Seconds to hold the first advertisement at startup. See [Peers](peers#holding-the-first-advertisement-at-startup). |
| `update-delay/establish-wait` | none | Optional early end to that hold. |
| `behavior/op-queue-size` | max(10000, largest family prefix maximum), up to 2000000 | Per-peer or per-group limit (`1..2000000`) on queued outbound operations (announces, withdrawals, refresh markers, teardowns). Live-reloadable on running peers. Lowering the limit keeps queued items and refuses new ones until the backlog drops below it. Full queues raise `doctor-bgp-op-queue-full`. |

Administrative distance is not a BGP setting. It is declared once under `rib { distance { ... } }`.

## Behaviour

The reactor is the central orchestrator. On startup it parses the config tree, opens TCP listeners, and creates a peer session for each configured neighbor. Peer sessions run the RFC 4271 FSM: the connection advances through `idle`, `connect`, `active`, `opensent`, `openconfirm`, and `established`. Native BGP peer commands report that lowercase FSM state under `state`, Ze's outer lifecycle under `peer-state` (with passive peers labeled `passive`), and structured reason fields (`state-reason`, `reason-detail`, `next-retry`), while Prometheus exports `ze_peer_fsm_state{peer}` (RFC 4273 values 1 through 6). OPEN messages negotiate capabilities; an OPEN exceeding RFC 8654's 4096-octet cap is refused at `ze config validate`, commit, and reload, and at `ze start` isolates only the oversized peer under `doctor-bgp-open-too-large` while healthy peers establish normally. Once Established, UPDATE messages carry NLRI and path attributes, KEEPALIVE messages maintain the session, and NOTIFICATION messages signal errors. `request peer teardown`, `request peer notify`, and `request peer disable` share one RFC 9003 Shutdown Communication validation contract (valid UTF-8 up to 128 octets; invalid or over-length text is refused without closing the session).

Peer startup is deferred until all higher-tier plugins have completed their handshake. A post-startup callback on the coordinator starts peer sessions only after the plugin infrastructure is ready, preventing validate-open callbacks from arriving before dependent plugins are initialised.

Configuration changes use a three-phase transaction protocol (verify, apply, rollback). The apply phase reconciles the running peer set against the new config tree through a journaled operation that can be rolled back on failure. The global `router-id` and local AS are applied first, with an undo, so a reload that changes them takes effect in `show bgp` and the metrics as well as in the re-OPENed sessions. A session a change stops is sent a Cease first (RFC 4486 Section 4, subcode 6 for a restart, 3 for a removal). See [Peers](peers#configuration-changes-and-reload).

A message that is not allowed in the session's current state is answered with the RFC 6608 Finite State Machine Error subcode for that state (1 in OpenSent, 2 in OpenConfirm, 3 in Established), carrying the received message type as one data octet, and the connection is closed. A second OPEN on the same connection is diagnosed this way whatever TCP collision handling is pending, and a ROUTE-REFRESH that arrives before Established is refused before capability filtering. A received NOTIFICATION reaches plugins only after the UPDATEs accepted before it, so a plugin sees the peer's routes before the session ends; if that wait fails, only the NOTIFICATION event is skipped, recorded as `doctor-bgp-received-notification-skipped`. An API announcement made while a session is being torn down is queued for the next session rather than written to the one that is closing.

When the reactor runs embedded in the daemon it borrows the plugin process server the hub already owns, instead of starting its own. Shutdown and reload stop that server only when the reactor started it: stopping a borrowed server made the reactor's own host process wait on itself, which could deadlock a reload and, on daemon shutdown, tear down the hub's shared server while the rest of the daemon kept running.

## Four-octet AS numbers (RFC 6793)

A route learned from a peer that speaks only 2-octet AS numbers is reconciled once, on receive: Ze reconstructs the AS path from AS_PATH and AS4_PATH as RFC 6793 asks, so the real 4-octet AS numbers are kept rather than relayed as 23456. When Ze, with a 4-octet AS, originates toward a 2-octet peer, it sends AS_TRANS in AS_PATH and carries its real AS in AS4_PATH (RFC 6793 Section 4.2.2). A policy prepend encodes at the session's AS width. The behaviour is checked against FRR.

## Peer AS check and AS migration (RFC 7705)

Ze refuses an OPEN whose AS is not the one the peer is configured for, and an OPEN carrying AS 0, with NOTIFICATION 2/2 Bad Peer AS. The AS judged is the Four-octet AS capability's value when the peer sends one. A dynamic peer, whose AS is learned from its OPEN, is exempt. Each refusal is counted in `ze_bgp_open_rejected_bad_peer_as_total`.

`session { asn { migration <asn>; } }`, on a peer or a group, runs one iBGP session under either of two local AS numbers (RFC 7705 Section 4.2). Ze accepts an OPEN carrying the local or the migration AS, treats the session as internal whichever AS won, and opens with the local AS first, switching to the other one on the next attempt only after the peer answers Bad Peer AS. The external-session options of RFC 7705 Section 3.3 are `local` and `local-options`. See [Peers](peers#internal-as-migration-rfc-7705).

## AS_SET (RFC 9774)

A received UPDATE whose AS_PATH or AS4_PATH holds an AS_SET or AS_CONFED_SET is treat-as-withdraw (RFC 7606), whatever the AS width, so the route is never installed and a route the peer announced earlier is withdrawn. The log line carries `RFC 9774 Section 3: AS_SET in AS_PATH`. The one exception is a peer whose `session { as-set accept; }` the operator set, which keeps such routes; `ze exabgp migrate` writes it for an ExaBGP neighbour configured `as-set accept`. The default is `withdraw`. Every other path check still runs, and Ze never advertises a set to any peer (see the egress table below).

## Attribute rules on egress

Several rails write an UPDATE: the announce rails that encode a route Ze produced, the forward rail that relays another speaker's UPDATE, and the route-server rail. Each rule below is answered at one site that every rail asks, rather than re-derived per rail.

| Rule | RFC | What Ze does |
|---|---|---|
| LOCAL_PREF stays off an external session | 4271 Section 5.1.5 | The attribute is removed from every UPDATE toward an external peer, a relayed one included. A session is internal when the local AS equals the peer AS. An export filter that sets LOCAL_PREF does not override the removal: the prohibition is not a policy a filter can grant. Ze names no confederation member-AS, so the RFC 3065 exception is never active. |
| LOCAL_PREF on an internal session | 4271 Section 5.1.5 | Present in every UPDATE toward an internal peer. A relayed route that arrives without LOCAL_PREF, such as one learned from an external peer, gets LOCAL_PREF 100. A received value, or one an export filter sets, is kept. |
| A received MULTI_EXIT_DISC is not relayed across ASes | 4271 Section 5.1.4 | A metric that arrived from one neighboring AS is removed before the route reaches another. A metric Ze sets, from an export filter or from an announce rail, is sent unchanged. A route-server client keeps the received metric, which RFC 7947 Section 2.2.3 requires. |
| Selected MED is preserved on iBGP readvertisement | 4271 Section 9.1.2.2 | Configured `del { med; }` runs only on import chains before route selection. When Ze readvertises a selected route to an iBGP peer, Ze restores the selected route's MED (attribute 4) if a raw export policy omits it. |
| ATOMIC_AGGREGATE export and import rewrite guard | 4271 Section 5.1.6 | Policy modifications of an UPDATE marked with `ATOMIC_AGGREGATE` must retain `ATOMIC_AGGREGATE` whenever the output still announces routes, and may announce only an exact native-key subset of the original input. A refusal withdraws the original source routes and records `doctor-bgp-atomic-aggregate-policy` in `ze show doctor` and `ze show errors`. |
| Origin Validation State (`0x43/0x00`) eBGP boundary | 8097 Section 2 | Received `0x43/0x00` extended communities from eBGP peers are dropped by default unless `session { accept-origin-validation-state true; }` is set. On egress, Ze strips `0x43/0x00` from `EXTENDED_COMMUNITIES` toward eBGP peers by default unless `session { send-origin-validation-state true; }` is set. iBGP sessions always accept and send `0x43/0x00`, with reserved octets zeroed on egress. |
| A peer never receives its own address as next hop | 4271 Section 5.1.3 | The question is asked of the built body, after the export filter chain, for a route Ze originates and for a route Ze relays. The route is withheld from that peer, never rewritten, so RFC 7947 Section 2.2.2 transparency holds. Withdrawals in the same UPDATE still reach the peer. Each refusal logs the peer, the next hop and the section. |
| An unrecognized transitive optional attribute carries the Partial bit | 4271 Sections 5 and 9; 7947 Section 2.2 | Stamped at ordinary-session ingest and preserved (`0xE0`) across eBGP re-encoding, text events, and FlowSpec next-hop evaluation. A configured route-server client's optional attributes instead keep their received flags and values, unknown non-transitive ones included, for transparent client redistribution; a relayed UPDATE going to an ordinary peer is normalized on its outgoing copy only. Recognition comes from Ze's own attribute registry, so removing a plugin makes that plugin's attribute unrecognized again. |
| Withdrawals are applied before announces | 4271 Section 4.3 | One UPDATE that names the same prefix in WITHDRAWN ROUTES and in NLRI leaves that prefix reachable, and relays as announce-only with zero withdrawal frame across both same-context and cross-context forwarding paths. All withdrawals run before all announces, in the legacy sections and in the multiprotocol ones. |
| A relayed withdrawal carries no path attributes | 4271 Sections 4.3 and 6.3 | An UPDATE that advertises no reachable NLRI leaves Ze with no attribute created on it. A next-hop rewrite, an RFC 4456 reflection stamp, a community tag, a policy delta and an AS_PATH prepend are all held back. An attribute the source already carries is still rewritten, so the RFC 6793 Section 4.2.2 width transcode holds. |
| One attribute order for every builder | 4271 Section 5 | Path attributes are inserted by type code in ascending order, on every rail. MP_UNREACH_NLRI stays first, out of type-code order, so a withdrawal precedes an announcement in the same message. |
| The next-hop wire form matches its length octet | 4760, 2545 Section 3 | The MP_REACH Next Hop length and the bytes written come from one value. The IPv6 link-local address is appended after the global one only when this speaker shares a locally connected subnet with the peer and with the entity the global next hop names (and on relay, only when the destination shares the receiving interface's common subnet per RFC 2545 Section 3), and it is always that entity's own link-local. After this speaker's own global it is the configured `link-local`. A next hop Ze writes that names another router on the shared link (from an export `statement` `set { next-hop }`, a static route, or an API route) carries that router's link-local, read from the kernel neighbor table: the global's entry gives a link-layer address on a device, and the one resolved `fe80::/10` entry with the same pair is that router's link-local. When the table names none, or more than one, or cannot be read, the global goes alone and Ze logs a warning naming the next hop and the reason. Whenever a kernel interface address or neighbor-table change later flips a peer's effective IPv6 link-local next-hop answer, Ze re-advertises affected IPv6-capable candidate families (IPv6 unicast/multicast/labeled, RFC 8950 IPv4-with-IPv6, VPN-IPv6, SR Policy, and BGP-LS/LS-VPN) in place on the surviving session via a per-peer coalescing worker (immediate first pass, 1 s cooldown for bursts, using BoRR/EoRR when negotiated on ordinary peers and a bounded 2 s hold/replay on RS/RR peers). Degraded passes surface under `ze show doctor` as `bgp-next-hop-readvertise` (`doctor-bgp-next-hop-readvertise`) and clear automatically on recovery or session reset. The `link-local` leaf supplies the address; it does not decide that the address is sent. |
| An egress rebuild keeps the ADD-PATH source | 7911 Section 5 | A filter that modifies a route makes the forward rail rebuild its wire bytes. The rebuild carries the RFC 7911 Path Identifier of the peer that sent the route forward, so two ADD-PATH sources that both chose identifier 1 for different prefixes stay on separate keys at one ADD-PATH destination. |
| A fixed-width IP address field never overruns | 4271 Section 5.1.7, 6793 Section 6, 4456 Section 8 | AGGREGATOR, AS4_AGGREGATOR, and ORIGINATOR_ID each carry an address the RFC fixes at four octets. The write is bounded to that width: an address with no 4-octet form fills the field with zeros instead of writing past it into the next attribute, and the octet count a size query reports always matches what the write returns. |
| IPv4 NLRI behind an IPv6 next hop needs Extended Next Hop | 8950 Section 4 | A relayed route with IPv4 or VPN-IPv4 NLRI and an IPv6 next hop is withheld from a peer that did not negotiate the Extended Next Hop pair for that AFI/SAFI, and logged. An announce with an explicit IPv6 next hop is refused for such a peer. Withdrawals in the same UPDATE still reach the peer. |
| A 16-octet link-local next hop needs capability 77 | draft-ietf-idr-linklocal-capability Sections 2, 3 and 5 | The Link-Local-only form is sent only where the session negotiated the capability, and for IPv4 NLRI only where Extended Next Hop was negotiated too. Otherwise the route is left out of the announcement and logged, for originated and forwarded routes alike, `next-hop self` over a link-local session included. A received 32-octet Next Hop on a capability-77 session that is not a Global (or `::`) plus a Link-Local, or two Link-Locals, makes the UPDATE treat-as-withdraw. |
| Redundant Large Community values are removed | 8092 Section 3 | Removed at ingest, keeping the first occurrence of each value in received order, and again by the final session writer whichever producer added the repeat. Silent: no RFC 7606 action. An attribute with no repeat is published unchanged. |
| No AS_SET or AS_CONFED_SET is advertised | 9774 Section 3 | Asked of the built body on every rail except raw injection and verified `ze exabgp plugin` endpoints carrying the RFC 9774 Section 3 operator transition grant, after the export chain: an UPDATE whose AS_PATH or AS4_PATH holds a set segment is written as the withdrawal of its prefixes instead, logged as a rate-limited warning naming the peer and the route count, and counted on `ze_bgp_as_set_withdrawn_total`. Ze's own CLI, API, config, relayed routes, and arbitrary external plugins remain refused naming RFC 9774 Section 3. Proven against FRR by the interop scenario `bgp-rfc9774-as-set-frr`. |
| No AS zero is advertised | 7607 Section 2 | Asked of the final post-policy UPDATE bytes on ordinary origination, explicit raw injection and both forwarding rails: an announcement carrying AS 0 in AS_PATH, AS4_PATH, AGGREGATOR or AS4_AGGREGATOR leaves as the withdrawal of its prefixes, and the UPDATE's own withdrawals still go. The session is not reset. The refusal appears in `ze show doctor` and `ze show errors` under `doctor-bgp-as-zero-outbound`, rate limited per session; remove AS zero from the route source, plugin or export policy, then send the corrected route. |
| A VPN MP_REACH split never exceeds its cap | 4760 Section 3, 4364 Section 4.3.2, 4659 Section 3.2.1.1 | When an UPDATE splits across several MP_REACH_NLRI attributes, the per-chunk overhead is read from the attribute's own encoded length rather than re-derived from the next hop's address family. The 8-octet Route Distinguisher of a VPN-IPv4 or VPN-IPv6 next hop is therefore counted. |

A route whose egress modification cannot be applied is suppressed for that destination rather than forwarded unmodified, and the failure is counted by reason on `ze_bgp_update_modify_failed_total`. See [monitoring](monitoring).

## Protocol event capture

A peer can write every message it receives to a bounded JSONL file, together with the config operations applied while the capture runs. `./le test replay <file>` feeds the file back through the same read path with an injected clock, so a session bug on an operator box reproduces on a developer desk.

```text
bgp {
    peer upstream {
        capture {
            enabled      true;
            directory    /var/lib/ze/capture;
            maximum-size 100;
            on-limit     rotate;
        }
    }
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `enabled` | boolean | `false` | Capture this peer's inbound protocol events to a file. |
| `directory` | string | `/var/lib/ze/capture` | Directory holding the files, created if absent. One file per peer, named `bgp-<peer-address>.jsonl`. `ze doctor` reports whether it is writable. |
| `maximum-size` | uint32 megabytes (1-1024) | `100` | Hard cap on one file. A record that would cross the cap is refused rather than written in part. |
| `on-limit` | `rotate`, `stop` | `rotate` | `rotate` renames the file to `<file>.1`, replacing any earlier rotation, and starts a fresh file. `stop` closes the file and captures nothing further. |

Replay reads the file and reports the FSM states, the steps and the messages sent:

```bash
./le test replay /var/lib/ze/capture/bgp-10.0.0.2.jsonl
./le test replay --json --local-as 65000 --peer-as 65001 capture.jsonl
```

The capture holds the peer's routing data. It holds no local secret: TCP-MD5 keys never appear on the wire, and captured config payloads are redacted. Handle the file like a routing-table dump. Capture is a diagnostic aid, so leave it off in steady state; the tee costs one nil comparison and no allocation per received message.

## Interactions

- Every other BGP plugin depends on this one. It is always the first BGP component loaded.
- Publishes peer lifecycle events and UPDATE messages to the event bus for consumption by `bgp-rib`, `bgp-gr`, `bgp-watchdog`, and other subscribers.
- Registers the reactor with the coordinator, which manages plugin startup ordering and the post-startup peer launch.
- The `interface` plugin provides link-state events that the reactor uses to react to interface changes.

## Source

`main/internal/component/bgp/plugin/`
`main/internal/component/bgp/reactor/`

## See also

- [Plugin index](plugins)
- [bgp-healthcheck](bgp-healthcheck)
- [bgp-rib](bgp-rib)
- [bgp-gr](bgp-gr)

> Adapted from [main/docs/features/bgp-protocol.md](https://github.com/ze-software/ze/blob/main/docs/features/bgp-protocol.md).
