> **Pre-Alpha.** This page describes behavior that may change.

The full inventory of what Ze does. Not the narrative ("why this exists") or the comparison ("how it stacks up"), just the list. Use this page when you need to check whether a specific feature is present and whether it is built into the engine or provided by a plugin.

**First-release scope:** The first release supports **BGP** and **BMP** on the **Linux kernel** data plane. Every other capability ships **Experimental**. **VPP** (`ze_vpp`) and **Fleet management** are post-release; the fleet web UI (`ze_fleet_ui`) is opt-in and built by default only in `zem` and `zem-demo` (not linked in default `ze` builds). **Containers** (`ze_container`) ship in the default builds, and no maturity level is declared for them yet. **BGP route-flap dampening (RFC 2439)** is excluded by design.

The in-tree [`features/`](https://github.com/ze-software/ze/tree/main/features) directory is the canonical source. When this page and its declarations disagree, the declarations win.

## BGP protocol

See [BGP peers](peers) for the configuration surface and the [comparison page](comparison) for the per-feature breakdown against other daemons.

| Area | Detail |
|---|---|
| Address families | 23, covering IPv4/IPv6 unicast, multicast, labelled unicast, VPN, FlowSpec, EVPN, VPLS, BGP-LS, MVPN, RTC, MUP, and SR-Policy. IPv4/IPv6 unicast and multicast are built into the engine; everything else ships as an `nlri` plugin. |
| Capabilities | Multiprotocol, 4-byte ASN, Route Refresh, Enhanced Route Refresh, ADD-PATH, PATHS-LIMIT, Extended Messages, Extended Next Hop, Graceful Restart, Long-Lived GR, BGP Role, Hostname, Software Version, Link-Local Next Hop. |
| Path attributes | ORIGIN, AS_PATH, NEXT_HOP, MED, LOCAL_PREF, ATOMIC_AGGREGATE, AGGREGATOR, COMMUNITY, ORIGINATOR_ID, CLUSTER_LIST, MP_REACH_NLRI, MP_UNREACH_NLRI, EXTENDED_COMMUNITY, LARGE_COMMUNITY, PREFIX_SID, AIGP (RFC 7311). |
| Route loop detection | AS loop (RFC 4271 section 9), ORIGINATOR_ID (RFC 4456), CLUSTER_LIST (RFC 4456). All three run before prefix-limit counting and silently treat the route as withdrawn. |
| UPDATE coalescing | Consecutive IPv4 unicast UPDATEs with identical attributes are merged into a single UPDATE message. |
| CLUSTER_LIST tie-break | RFC 4456 Section 9. Ze prefers the route with the shorter CLUSTER_LIST, as step 8 of best-path selection, between Router ID and lowest peer address. A missing CLUSTER_LIST counts as zero. There is no configuration option. |
| Egress attribute rules | RFC 4271 Section 5 enforced at one site per rule, on every announce, forward and route-server rail: LOCAL_PREF off an external session (5.1.5), a received MULTI_EXIT_DISC not relayed to another neighboring AS (5.1.4, route-server client exempt per RFC 7947 2.2.3), RFC 4271 iBGP MED readvertisement preserved (9.1.2.2), `ATOMIC_AGGREGATE` export rewrite guard preventing de-aggregation of marked routes (5.1.6), no peer sent its own address as NEXT_HOP (5.1.3), the Partial bit on an unrecognized transitive optional attribute (Sections 5 and 9), withdrawals applied before announces (4.3), no attribute created on a relayed withdrawal (4.3 and 6.3), and attributes inserted by ascending type code with MP_UNREACH first. |
| Ordinary BGP transit | Attach the same `bgp-rib` endpoint to source and destination peers so Ze advertises selected learned routes whenever export policy accepts. On iBGP, learned routes without an export policy are rejected (`doctor-bgp-learned-export-no-policy`), while local announcements keep their default. |
| Unified next-hop export policy | Built-in `next-hop:auto` (export tail), `next-hop:self`, `next-hop:unchanged`, and `policy { statement <name> { rule <name> { set { next-hop ...; } } } }` govern egress next-hop handling. The legacy `session { next-hop }` leaf is removed. |
| Pre-policy Adj-RIB-In and RFC 7947 retention | Opt-in `bgp { pre-policy-rib }` stores pre-policy routes for inspection with `show rib bgp \| pre-policy`. Route-server clients (`rs-client true`) retain ingress-denied UPDATEs in `bgp-adj-rib-in` (RFC 7947 Section 2.1, `filtered-routes`, `ze_adjribin_routes_filtered`) without forwarding them. |
| RFC 8097 eBGP origin-validation-state boundary | `accept-origin-validation-state` and `send-origin-validation-state` control acceptance and advertisement of the BGP Prefix Origin Validation State extended community across eBGP boundaries. |
| Composable policy statements | Unified in-process `policy { statement <name> { rule <name> { ... } } }` blocks across BGP, Loc-RIB, IGP export, and `redistribute`, replacing `policy { match }` and `policy { modify }`. Each rule combines optional `when` conditions (inline `prefix`, pure-data `prefix-list` with named entries and exact-match default, `as-path-list`, `community-match`, `reject-asn`, `as-path-length`, RPKI state), optional `set`/`del`/`increment`/`decrement` edits (including import-only `del { med; }` per RFC 4271 Section 5.1.4 and import `as-path-prepend` guards on route-server clients), and one of four actions (`accept`, `deny`, `next`, `continue`, with `default continue` and `final accept`/`deny`). Multi-prefix UPDATEs split automatically when prefixes match rules with distinct edits. See [Route policy](route-policy). |
| Export policy reload re-advertisement | Committing or reloading a BGP export policy or egress filter change reconciles previously advertised routes on affected established peers without restarting their sessions: modified attributes re-advertise, newly permitted routes announce, and newly rejected routes withdraw. |
| Multicast origin admission | BGP redistribution admission accepts `ipv4/multicast` and `ipv6/multicast` alongside `ipv4/unicast` and `ipv6/unicast`, delivering multicast prefixes in `MP_REACH_NLRI` with per-session next hops and keeping unicast and multicast records separate per prefix. |
| Stop-time graceful shutdown drain | Opt-in `bgp drain-on-shutdown <seconds>` (default `0`, 60 s daemon ceiling) re-advertises covered routes with RFC 8326 `GRACEFUL_SHUTDOWN` (`65535:0`, plus `LOCAL_PREF 0` toward iBGP peers) before Cease on stop, while returning immediately on `restart`/`reboot` so RFC 4724 Graceful Restart proceeds undisturbed. |
| Path Identifier regeneration | Ze generates its own RFC 7911 Path Identifier for every route it re-advertises, keyed on the ingress path (source peer plus received identifier), so two route-server clients that pick the same identifier no longer collide at a third. |
| Typed-family NLRI discard and BGP-MUP checks | RFC 7606 Section 5.4 answered per family by the plugin that owns it: EVPN, MCAST-VPN and MUP discard an unrecognized route type; BGP-LS preserves and propagates it, as RFC 9552 Section 5.2 requires. BGP-MUP Direct Segment Discovery (DSD) and Interwork Segment Discovery (ISD) routes run originator checks against IS-IS SRv6 locators (`doctor-bgp-mup-locator-mismatch`, `doctor-bgp-mup-locator-unresolved`). |
| RFC 7999 BLACKHOLE | Per-session honoring, off by default. The peer names the community (`blackhole communities`, well-known or its own) and the prefixes it may blackhole within (`blackhole prefixes`); both Section 3.3 conditions must hold. Honored routes become a Linux FIB discard route (or a VPP drop post-release). The same list gates the send side: `send bgp <selector> blackhole` and `send bgp <selector> unicast` with `community 65535:666` reach only sessions that agreed. |
| Dynamic peer groups | A group whose `connection/remote/ip` is `dynamic` accepts a session from any address in its `range` list and opens its own listening socket, so a configuration naming no static peer still accepts members. A member inherits the group's whole resolved settings, `bus` bindings and per-peer plugin config included. Longest-prefix-match across overlapping ranges. `max-peers` defaults to 1000. |
| Bus delivery | Unified `bus { endpoint; participant; hub }` and participant `bus { send; receive }` rules govern what each participant sends and receives, replacing legacy `plugin { }` and `attach process` blocks. Participants and endpoints carry `rib { to enable \| disable; from enable \| disable; }` (default `enable`), and external endpoints carry `on-exit keep \| withdraw;` (`withdraw` by default, or `keep` when `respawn false` omits `on-exit`). `show event delivery` shows every edge and `show \| implied` displays registered defaults beside written configuration. |
| Protocol event capture and replay | A peer writes every inbound message to a bounded JSONL file with the config operations applied alongside. `./le test replay <file>` (development tooling; the `ze-test` program is gone) drives the same read path with an injected clock. Off by default. |
| AIGP (RFC 7311) | AIGP takes part in best-path selection and is readvertised. `session aigp { enabled; originate; link-metric; domain-as; }` sets the session boundary, origination, the metric to a peer with no IGP distance, and the external ASes inside the AIGP domain. See [bgp-aigp](bgp-aigp). |
| BGP-LS origination (RFC 9552) | The `bgp-ls-export` plugin originates BGP-LS from Ze's own IS-IS, OSPF and EPE state under `bgp { ls-export }`, with an optional per-domain `instance-id` mapping. See [BGP-LS export](bgp-ls-export). |
| Egress Peer Engineering (RFC 9086) | The `bgp-epe` plugin allocates PeerNode SIDs and installs their MPLS labels under `bgp { epe }`. PeerAdj, PeerSet and SRv6 SIDs are not implemented. See [BGP EPE](bgp-epe). |
| RTR over TLS | `rpki cache-server ... tls { }` runs RTR over mutual TLS (RFC 8210 Section 9.2). A cache over plain TCP is refused unless `trusted-network true` is set. See [RPKI](rpki). |
| RPKI peer AS check | An UPDATE whose peer AS is unknown or malformed is refused before validation and counted in `ze_rpki_updates_refused_total`. See [RPKI](rpki). |
| FlowSpec validation | RFC 8955 Section 6 and RFC 9117: a FlowSpec route is validated against the unicast RIB automatically. See [bgp-nlri-flowspec](bgp-nlri-flowspec). |
| AS migration (RFC 7705) | `session asn migration` names a second local AS for one session, with `no-prepend` (inbound) and `replace-as` (outbound) modifiers. See [Peers](peers). |
| Update delay | `bgp update-delay { max-delay; establish-wait; }` holds every UPDATE and End-of-RIB at startup until the hold ends (RFC 4724 Section 4.1). `show bgp update-delay` reports its state. |
| DelayOpen timer (RFC 4271) | `timer { delay-open <1..240> }` holds the local OPEN until the remote OPEN arrives or the timer expires (0 disables). Interoperates with strict BFD. |
| AS notation | `bgp as-notation asplain \| asdot \| asdot+` selects the RFC 5396 notation Ze prints ASNs in. |
| reject-asn path filter | `bgp-filter-path-asn`: a named `reject-asn` list rejects a route whose AS_PATH carries a listed ASN at a listed position. `show bgp reject-asn [\| limit name <name>]` and `show bgp reject-asn known transit-free`. See [Policies](policies). |
| Software Version encoding | `software-version { encoding draft \| legacy; }`. `legacy` adds the length octet FRR and ExaBGP send. See [bgp-softver](bgp-softver). |
| Session write budget | Every write to a session socket carries a budget, 30 seconds by default (`ze.fwd.write.deadline`). A peer that accepts no data for a whole budget while it keeps the TCP connection open is dropped and reported as `doctor-bgp-peer-not-reading`; a close while another writer held the write path is `doctor-bgp-write-path-held`. See [Peers](peers). |
| Reconnect backoff | The redial wait starts at 5 seconds and doubles to 60 seconds (a `timer` wait to one hour), and starts again from 5 seconds after a session that stayed established for at least 60 seconds. A passive peer added at runtime gets its listener. See [Peers](peers). |
| Announces need a next hop | An `update text` announce that names no next hop is refused before any peer is tried, with the fix (`next-hop <address>` or `next-hop self`). A requested End-of-RIB is always written, `manual-eor true` included. See [Route injection](route-injection). |
| RFC 2545 link-local next hop | The IPv6 link-local next hop is appended only when the shared-subnet condition of RFC 2545 Section 3 holds, and it is the link-local of the router the global next hop names. See [BGP](bgp). |
| Graceful Restart and per-family LLGR | Symmetric `capability graceful-restart { short-lived { restart-time; family; } long-lived { family { stale-time; } } }` governs code 64 and code 71 independently with per-family LLGR stale times and Forwarding State bit tracking. See [Graceful Restart](graceful-restart). |
| BGP operational views and bulk resets | `show bgp peer` with its `\| limit name\|ip\|asn\|family <value>` keys and its `\| history`, `\| session-facts`, `\| capabilities` and `\| statistics` views, `request bgp reset all`, `request bgp reset external <afi> <safi>`, `request bgp reset peer-group hard <group> <afi> <safi>`, `request bgp reset peer-group soft in\|out\|both <group> <afi> <safi>`, and `show rib bgp` narrowed with `\| limit peer <selector>`, `\| limit family <family>`, `\| limit exact <prefix>`. |
| Route-flap dampening (RFC 2439) | Excluded by design, including opt-in support. |

## Configuration

| Feature | Detail |
|---|---|
| YANG-modeled | Built-in YANG modules are compiled at build time, and external plugins can declare `-conf`, `-cmd`, and `-api` YANG modules joined and published once at daemon startup (fixed until restart). Every CLI prompt, web UI form, and API parameter comes from the same YANG schemas. |
| Unified `bus { }` and `show \| implied` | `bus { endpoint; participant; hub }` replaces legacy `plugin { }` and `attach process`, with explicit `rib { to/from }` and external `on-exit` controls. `show \| implied` displays registered defaults and auto-inserted filter-chain members beside written configuration. |
| Atomic commit | Edit, diff, commit, rollback, commit confirmed with auto-rollback. Named `system archive <name>` blocks with triggers (commit, manual, daily, hourly), dedicated `username` and `ze:sensitive` `password` leaves (stored `$9$`-encoded and masked; URL userinfo and remote plain `http://` refused), start-time isolation (`doctor-service-not-started`), on-change retry-on-failure, scheduler, RPC-triggered archival, and commit-revisions pruning. |
| Per-user drafts | Each user gets an independent editor session; drafts survive disconnection. |
| Address groups | `policy { address-group <name> { ... } }` names a list of addresses once, and every option that takes a set of addresses can use it as `@<name>`. Members are written out (`cidr`) or fetched from a `url`, `dns` names or a `country`. `policy` also holds port, interface and mark groups. `show`, `update` and `clear policy address-group`. See [Address groups](address-groups). |
| Hot reload | No daemon restart required for config changes. Session resets only when the underlying change demands it. Graceful listener migration on config reload for web, LG, REST, gRPC, MCP endpoints. Auto-reload config on web UI commit. |
| Prefix limits (RFC 4486) | Mandatory per-family per-peer maximum. Refuses to start without one. |
| Prefix-limit counting mode | Per-family `prefix { count offered \| installed; }`. `offered` counts wire events, `installed` counts the set of prefixes the family currently holds. Prefix-limit Prometheus metrics (`ze_bgp_prefix_count`, `ze_bgp_prefix_ratio`, `ze_bgp_prefix_warning_exceeded`, `ze_bgp_prefix_maximum_exceeded_total`) carry the `mode` label. |
| Update groups | Automatic cross-peer UPDATE building deduplication, based on encoding context. |
| Keepalive timer | Configurable keepalive interval (RFC 4271 Section 10 MAY). Default 0 = hold-time/3 derivation. Non-zero overrides. Clamped to negotiated-hold/3 if peer negotiates a lower hold time. |
| Session resilience | TCP_NODELAY, DSCP CS6, graceful close, Send Hold Timer (RFC 9687), bounded overflow pool with GR-aware teardown. A hold expiry runs the full RFC 4271 Section 8.2.2 Event 10 action list, with no grace period. |
| Deactivate/activate | Mark any node (container or leaf) inactive. Kept in the config file, skipped at apply time. |
| Config nop keyword | `nop` keyword in set format replaces `set` + `inactive:` for easier scripting. |
| Env var promotion | Aliases and deprecation support for env vars. Reactor tuning, L2TP auth/NCP, route server worker-queue-size, web UI mode, and log color promoted from env vars to YANG config leaves. |
| Granular debug | Persistent per-subsystem debug with toggle semantics, per-module flag/direction/scope filtering, named profiles (`set debug profile name <name>`, `show debug profile`, `delete debug profile name <name>`). Stored in `debug.zefs`. `show debug` queries live daemon state. |
| Validation at startup | The registered `ze:validate` value validators run at daemon start and on SIGHUP, on the same walk `ze config validate` uses, so the offline check and the daemon cannot disagree on the same bytes. A refusal stops the daemon, fails the reload without touching the running config, and declines rollback recovery. |
| Root command in the editor | `top <command>` runs one editor command from the root and leaves you where you were, in the SSH editor, `ze config edit` and the web terminal. See [Editor workflow](editor-workflow#running-one-command-from-the-root). |
| Value refusals | A value or argument outside its enumeration, range, length or format is refused with the accepted values, a closest match, and a `fix:` line restating the whole command. See [Editor workflow](editor-workflow#refused-values). |
| Config claim audit | `ze doctor` reports `doctor-config-root-unclaimed` for a configured subtree delivered to no plugin and no hub handler. A build-time gate refuses a schema that adds one. |

## Interface management

`interface` plugin. `kernel` backend (netlink on Linux, first release; stdlib fallback elsewhere). VPP backend (`interface { backend vpp; }`) is post-release and not supported in the first release. A shared data-plane compatibility guard rejects mismatched features at commit and in `ze doctor` under `doctor-dataplane-mismatch`. See [Data-Plane Features](dataplane-features).

| Interface type | MAC required | Notes |
|---|---|---|
| `ethernet` | Yes | Physical ethernet interface. |
| `veth` | Yes | Virtual ethernet pair. |
| `bridge` | Yes | Bridge interface. |
| `bond` | No | Link aggregation (`802.3ad` LACP and static modes) on `kernel` (proven in QEMU on `7.3.0-ze`) and post-release `vpp` (proven on VPP v26.06). Exports `ze_interface_bond_members_active` and `ze_interface_bond_members_configured` with doctor checks `doctor-bond-unavailable`, `doctor-bond-unknown`, `doctor-iface-bond-degraded`, and `doctor-vpp-lacp`. |
| `dummy` | No | Virtual dummy interface. |
| `loopback` | No | Container, no key. |
| `pppoe` | No | PPPoE client interface. |

Static addressing (per-family `ipv4 { address ... }` / `ipv6 { address ... }` containers), DHCP client (with route/DNS/NTP discovery), interface monitoring, route-priority for configurable DHCP route metric, and IPv6 default route management from Router Advertisements. Interface management is declarative-only (all `request interface` mutation commands -- `migrate`, `up`, `down`, `mtu`, `mac` -- are removed; admin state, MTU, MAC address, and address changes happen through configuration editing and `commit`). Named unit keys (string labels, not numeric IDs). Per-interface offload control (gso, gro, tso) and steering config. RPF check enum (strict, loose, disabled) replaces rp-filter integer. Per-interface rate tracking (1-second sampler with `show interface rate`, `monitor interface rate`, 12 `ze_interface_*` Prometheus gauges, web rate columns). Narrow single-interface views with `show interface | limit name <name>`.

A late consumer emits `interface/address-replay-request` and gets the current addresses as `addr-added` events; an address the kernel announces before its link is looked up by index, and a failed lookup is reported as `doctor-iface-address-unattributed`. See [Interface](interface).

Additional interface types:

| Interface type | Notes |
|---|---|
| `tunnel` (gre, gretap, ip6gre, ip6gretap, ipip, ipip6, sit, ip6tnl, vxlan) | Nine encapsulation kinds via netlink, all creatable on the appliance kernel. An unspecified `remote` (`0.0.0.0`, `::`) is refused at config verify. |
| `wireguard` | WireGuard encrypted tunnels with peer reconciliation on reload. |
| `xfrm` | XFRM interface for route-based IPsec. Traffic routed through the interface is encrypted; traffic arriving on it is decrypted. |

VPP interface backend (`interface { backend vpp; }`, behind `ze_vpp`) provides GoVPP-backed lifecycle, addressing, bridge, and monitoring. VPP is post-release and not supported in the first release.

IPv6 Router Advertisement sender (RFC 4861), through the `iface-ra` plugin: a `router-advertisement` container per unit with the M and O flags, four timers, a prefix list carrying the L and A flags, and up to 8 RDNSS resolvers (RFC 8106). Linux and netlink only; a `backend vpp` tree is rejected at config verify. There is no `show` command for it. Observe it with the `ze_iface_ra_sent_total{interface}` and `ze_iface_ra_solicited_total{interface}` counters. Interface-installed routes carry `rtm_protocol` 253 (`ze-iface`) and a delete matches on it, so a lease expiry cannot remove an operator static route; learned default routes default to metric 254.

Address changes are make-before-break: the new address is added before the old one is removed. A renumber *inside one subnet* therefore briefly makes the new address a Linux IPv4 secondary of the old, and Linux flushes every secondary of a subnet along with its primary, so the netlink backend enables `net.ipv4.conf.<device>.promote_secondaries` before such a removal. If the knob cannot be set, the removal fails naming the addresses that would have been destroyed rather than silently emptying the interface. IPv6 has no primary/secondary distinction and is untouched, as is the VPP backend. See [Configuring interfaces](configuration-interfaces).

First-hop redundancy: VRRP (`vrrp` plugin, compile-out `ze_vrrp`) implements RFC 9568 (VRRPv3, IPv4 and IPv6) by default and RFC 3768 (VRRPv2, IPv4 only) as a per-group opt-in. Groups live under an interface unit's address family. Each group gets its own virtual-MAC macvlan (`00:00:5e:00:01:{vrid}` / `00:00:5e:00:02:{vrid}`) so failover is transparent at L2, with gratuitous ARP / unsolicited NA on promotion, Priority 0 at teardown (RFC 9568 Section 6.4.3), address-owner priority 255, preempt-delay, and `show vrrp` / `show vrrp | limit name <name>` / `clear vrrp statistics all`. Interface tracking (`track { interface <name> { priority-decrement <1-254>; } }`) lowers the priority while a tracked interface is down, and `show vrrp` reports `effective-priority` and `tracked-down`. `accept-mode` is enforced. Netlink backend only; interoperates with keepalived under QEMU. Experimental. See [VRRP](vrrp).

## Operator surfaces

| Surface | Transport | Auth |
|---|---|---|
| CLI | SSH, port 2222 by default. SSH is compiled out when the `ze_ssh` build tag is absent. Interactive editor enforces RBAC. `ze cli --remote <host>:<port>` reaches another box and verifies its host key against OpenSSH `known_hosts` (`ZE_SSH_KNOWN_HOSTS`). Prefers `mlkem768x25519-sha256` and P-384/P-521 KEX (SHA-1 KEX and `ssh-rsa` dropped). See [CLI](cli). | User database with bcrypt passwords, SSH public keys (ECDSA, ed25519, `ssh-mldsa-44/65/87`), ECDSA P-384 default host key (existing ed25519 keys stay loadable), `system authorization login-service`. |
| Web UI | HTTPS, port 3443 by default (P-384/ML-KEM TLS curve preferences). Graphical YANG editor (`finder`) is default (Workbench is experimental). Fleet web UI (`ze_fleet_ui`) is opt-in and built by default only in `zem` and `zem-demo`. Includes `/backups/` offline `.zefs` workspace, `/cli` streaming with persistent masked history, and `/config/recover`. Rendered through templ; htmx `4.0.0`. | Same user database and AAA chain (`system authorization login-service`). Session cookies for browsers, Basic Auth for API clients, HTTP 401 `WWW-Authenticate` and HTTP 429 `Cache-Control: no-store`. Sessions end when the config stops declaring the user. |
| Looking Glass | HTTP or HTTPS on its own configurable port (separate from the web UI) with per-server `tls`, P-384/ML-KEM TLS preferences, and PKI `certificate` support. Named `next-hop-range`, session history, route `Age`, exact/covering prefix and `$`-anchored AS-path search, Trace graph, and RFC 8522 `/.well-known/looking-glass/v1/`. Rendered through templ with typed views; htmx `4.0.0`. | Explicit `auth-mode` required (`open`, `secret`, or `user` AAA/RBAC; no default). Non-loopback `secret`/`user` listeners require TLS. Closes `/lg/events` SSE streams on user removal; per-client refused-login rate limiting (`ze_lg_login_refused_total`). Read-only by design. |
| MCP | HTTP on `127.0.0.1`, port must be specified, mandatory TLS off loopback (P-384/ML-KEM preferences). Protocol revision 2026-07-28, stateless. Includes read-only `ze://diagnostics` live snapshot resource. A tool whose definition cannot be built fails `tools/list` with `-32603`; the `tools-size` directive measures the answer. See [MCP](mcp). | Shared `secret` / `secret-list` (`ze.mcp.secret`), checked on every request (`system authorization login-service`). Tasks and MCP Apps extensions. |
| REST API | Dedicated loopback-only HTTP server on port 8081 by default, `/api/v1/execute`, `/api/v1/commands`, typed config sessions, Swagger UI. Expose remotely only behind a TLS terminator. | Bearer per-user or single token (`system authorization login-service`), HTTP 401 `WWW-Authenticate` and HTTP 429 `Cache-Control: no-store`. |
| gRPC API | Dedicated server on port 50051 by default, `ze.api.v1.ZeService` + `ze.api.v1.ZeConfigService`, server reflection, built-in TLS (required off loopback, P-384/ML-KEM preferences). | Bearer metadata (same tokens as REST, `system authorization login-service`). |
| gNMI | gRPC Network Management Interface on port 9339 by default (env-gated `ze.gnmi.enabled`). Capabilities, Get, Set, Subscribe ONCE and STREAM. Mandatory TLS off loopback (P-384/ML-KEM preferences). See [gNMI](gnmi). | Explicit `auth-mode`: `user` (AAA/RBAC default, live STREAM termination on user removal, per-user commit audit), `secret` (`ze.gnmi.secret`, constant-time compare), or loopback-only read-only `none`. Per-client refused-login rate limiting (`ze_gnmi_login_refused_total`). |

Every web and Looking Glass page is a `.templ` source compiled to Go, so a renamed view-model field is a compile error rather than a blank panel. A test with an empty exemption table holds the rule.

Every command answers with structured data rather than formatted text, and a pipe chain renders or filters it.

| Area | Detail |
|---|---|
| Record answers | The pipe chain runs a record at a time, so the operator sees the answer as it arrives. |
| Pipe operators and keyed narrowing | 29 generic operators. Rendering: `json`, `ndjson`, `table`, `text`, `yaml`, `raw`, `transpose`, `vertical`, `wide`, `no-more`. Output: `log`, `save <path>`. Data: `status`, `summary`, `get`, `depth <n>`, `recursive`, `where`, `match <text>`, `exclude <text>`, `sort`, `count`, `first <n>`, `last <n>`, `select <field>...`, `hide <field>...`, `fill [name]`, `resolve`, `origin`. Beside them, display commands narrow server-side with `\| limit <key> <val>` (with Tab key completion across CLI, SSH, and web) and declare views of their own, such as `\| history` on `show bgp peer`. Action commands (`request`, `create`, `delete`, `update`, `clear`, `send`) keep their path selectors. `ze help command '\|' json` and `show command help` publish supported operators and limit keys. |
| Declared command failures | Built-in commands and external plugins (Stage 1) can declare operational failure modes (`message`, optional `why`, `fix`), rendered uniformly in `--help`, `show command help`, `ze help command '\|' json` and `--verbose`, the Command Catalog, CLI Reference, and `llms.txt`. |
| Rendering flags removed | `--json` is gone from `config dump/show/validate/diff/fix/completion/history`, `schema list/handlers/methods/events`, `yang tree/completion`, `tacacs show`, and `interface scan` (which also lost `--yaml`). The pipe layer replaces them: `ze show config dump \| json`. |
| Pipe aliases | An alias is a name typed after `\|` standing for a fixed operator chain, resolved at registration. `show host \| cpu`, for example, stands for `show host \| get cpu`. A plugin can declare an alias for its own command. |
| `show bgp` and `show bgp peer` | `show bgp` answers the whole BGP picture, the router's figures and a row for every peer. `show bgp \| summary` is the compact summary and `show bgp \| status` the health check. `show bgp peer` answers one full row per configured peer (`show bgp peer list` is retired). Narrow it with `\| limit name\|ip\|asn\|family <value>` or by typing the peer's name after it, and choose fields with `\| select <field>...`. `show rib bgp` streams flat route rows, narrowed with `\| limit peer <selector>`. |
| `show plugin list` | Replaces `show plugins` and the removed `ze --plugins` flag. Columns `name, description, outcome, families, rfcs, capabilities, reason`. `outcome` is `succeeded`, `soft-failure`, `hard-failure` or `unknown`. `show plugin declarations` lists what each plugin declares. |
| `send bgp` and `withdraw` | Every announce and withdraw form answers at one path, `send bgp <selector>`, and a form with no selector is refused (`send bgp *` reaches every peer). The token after the selector names what goes on the wire: `unicast <prefix>`, `blackhole <prefix>`, `flowspec <components...>`. `send bgp <selector> withdraw` takes `tag <key> [value <value>]`, `id <id>` or `all`. `flowspec` takes seventeen match components, declared by the flowspec plugin itself, and exactly one action: `community`, `rate-limit` or `discard`. |

MCP and gNMI serve TLS or nothing once a TLS file is named: a half-named pair, an unreadable file or a mismatched certificate and key keeps that listener from starting, with no fall back to plain text. See [System](system).

Universal pipe chains work across every surface (CLI, SSH, web, REST, gRPC, MCP, and plugin `dispatch-command`), alongside structured `pipe` parameters on programmatic surfaces.

SSH, the web UI, gRPC, MCP, gNMI, the Looking Glass and Prometheus refuse a client for the rest of the minute after 10 refused logins. An IPv4 client is one address and an IPv6 client is one `/64`. REST has no limit of its own.

Every client-facing service takes `allow-from` and `deny-from` lists of the client addresses that may reach it. See [Source access lists](source-access-lists).

`request ai prompt` and `request ai chat` in an interactive `ze cli` session ask an AI model that the operator's laptop connects to, so the router holds no API key. See [SSH AI assistant](ssh-ai-assistant).

One boot-time, fail-closed management listener exposure guard refuses to bind web (insecure), MCP, gNMI, REST, gRPC, or credential-mode (`secret`/`user`) looking-glass listeners on a non-loopback address without authentication, and refuses non-loopback gRPC, MCP, gNMI, or credential-mode looking-glass listeners without TLS (enabling looking glass without an explicit `auth-mode` is also refused). Exposed addresses stay down under `doctor-service-not-started` with their fix while safe addresses and Ze keep running. Wildcards, empty addresses, DNS names, and `localhost` all count as non-loopback.

## Plugins

The list of built-in plugins, grouped by category. Full reference in [plugins](plugins).

| Category | Plugins |
|---|---|
| Storage | `bgp-rib` (mandatory RIB, N-way multipath best-path, multi-source protocol IDs, eligible process-memory sent-history replay on reconnect), `bgp-adj-rib-in`. No durable BGP sent-history store across daemon or RIB plugin restarts. |
| Link state | `bgp-ls-export` (`bgp { ls-export }`, RFC 9552 origination of native IS-IS, OSPF and EPE state), `bgp-epe` (`bgp { epe }`, RFC 9086 PeerNode SIDs, MPLS label install). |
| Policy | `bgp-rs` (with dynamic peers, RS-client, control-community forwarding policy with full multi-community strip and withdrawal delivery to excluded clients), `bgp-rr` (RFC 4456), `bgp-watchdog`, `bgp-healthcheck`, `bgp-filter-community` (tag/strip plus RFC 7454 own-GA scrub, RFC 8195 relation tag, RFC 7999 propagation guard), `bgp-filter-community-match` (pure-data `community-match` sets), `bgp-filter-prefix` (pure-data `prefix-list` sets), `bgp-filter-aspath` (pure-data `as-path-list` regex sets), `bgp-filter-aspath-length`, `bgp-filter-remove-private-as`, `bgp-filter-path-asn` (named `reject-asn` lists), `bgp-filter-irr` (IRR-based prefix filtering with AS-SET expansion and periodic refresh), `redistribute-orchestrator`, `policy` (route policy library: unified in-process `policy { statement <name> { rule <name> } }` blocks across BGP, Loc-RIB, IGP export, and `redistribute`, see [Route policy](route-policy)), `loop`, `bgp-role`, `policy-routes`. |
| Resilience | `bgp-gr`, `bgp-route-refresh`. |
| Validation | `bgp-rpki` (RFC 6811 ROA origin validation with a configurable per-state action reject/log-only/accept plus per-peer/group override, automatic re-validation of installed routes on VRP change, ASPA path verification, RTR v2 RFC 9582, per-session RFC 7999 blackhole-exempt, and RFC 8210 Section 6 refresh/retry poll separation), `bgp-rpki-decorator`. |
| Capabilities | `bgp-aigp` (RFC 7311), `bgp-hostname`, `bgp-llnh`, `bgp-softver`. |
| Protocol | `bfd` (RFC 5880, auth, echo mode), `bgp-bmp` (RFC 7854 receiver and sender, Route Mirroring RFC 7854 Section 4.7, pre-policy and post-policy Adj-RIB-Out RFC 8671, Loc-RIB RFC 9069, looking glass integration). |
| Address families | `bgp-nlri-vpn`, `bgp-nlri-evpn`, `bgp-nlri-flowspec`, `bgp-nlri-ls`, `bgp-nlri-labeled`, `bgp-nlri-vpls`, `bgp-nlri-mvpn`, `bgp-nlri-rtc`, `bgp-nlri-mup`, `bgp-nlri-srpolicy`. |
| Subsystems | `l2tp` (RFC 2661, PPP, BNG, RADIUS, shaping, CQM, web UI), `pppoe` (RFC 2516, AC + client), `firewall` (nftables + VPP, global-options, FlowSpec bridge), `firewall-wireguard` (source access lists for WireGuard), `address-group` (address groups fetched from a URL, DNS names or a country), `traffic` (tc/VPP), `ntp`, `sysctl`, `tacacs` (RFC 8907), `static`, `vrrp` (RFC 9568/3768, virtual-MAC macvlan, compile-out `ze_vrrp`), `dhcpserver` (multiple named ranges), `kernel`, `flowspec-firewall` (FlowSpec-to-nftables bridge), `cos` (class-of-service profiles, dynamic per-subscriber CoS via RADIUS; inline 802.1p VLAN QoS maps work without it). |
| Security | `ike` (native IKEv2 in Go, XFRM dataplane), `pki` (X.509 certificate store, health monitoring, Prometheus metrics). |
| Provisioning | `tftpserver` (RFC 1350), `imageserver` (HTTP image server with Range support). |
| Infrastructure | `interface`, `fib-kernel`, `fib-dummy` (in-memory non-forwarding backend), `fib-vpp` (post-release GoVPP, MPLS), `fib-p4`, `iface-dhcp`, `iface-ra` (IPv6 Router Advertisement sender, RFC 4861 and RFC 8106), `iface-vpp` (post-release), `rib` (system RIB, unified Loc-RIB; runs inside the daemon or in a separate process, not to be confused with `bgp-rib`), `host` (inventory, SMART, tuning, resource trend monitor), `thanks` (third-party credits), `coldplug` (appliance startup kernel module loader), `network-instance`, `container` (OCI runtime behind `ze_container`, in the default builds), `memlock`, `crashes` (crash capture and `show crashes`), `vpp` (post-release). |

## IPsec VPN

Native IKEv2 implementation in Go. No external IKE daemon.

| Feature | Detail |
|---|---|
| IKEv2 (RFC 7296) | Full IKE_SA_INIT, IKE_AUTH, CREATE_CHILD_SA, INFORMATIONAL exchange support. |
| Connection roles | Initiator (dial out) and responder (accept an unsolicited IKE_SA_INIT, answer IKE_AUTH, act as the EAP authenticator, install the first Child SA). |
| Proposals | AES-CBC, AES-GCM (128/256), ChaCha20-Poly1305, and AES-CCM (RFC 5282) for the IKE SA only, refused in an `esp-group`. DH: MODP 2048/3072/4096/8192, ECP 256/384/521. PRF: SHA-256/384/512. |
| Authentication | PSK, X.509 certificates, EAP-MSCHAPv2, EAP-TLS (as EAP server). |
| Multiple authentication (RFC 4739) | A site-to-site peer can authenticate twice in each direction, for example a device certificate then a pre-shared key: `authentication second-round` adds the second round. |
| Remote-access virtual IP | A responder peer bound to a remote-access pool leases each client a virtual IP through the Configuration Payload in IKE_AUTH. |
| NAT-T (RFC 3948) | Automatic NAT detection, UDP encapsulation on port 4500, keepalive. |
| DPD | Dead Peer Detection via INFORMATIONAL exchange. |
| Rekeying | Real on-the-wire CREATE_CHILD_SA rekeying for both Child SA and IKE SA, make-before-break, collision handling. |
| Child SA lifetime | Time-based (`lifetime`, 0 to 86400 seconds) and volume-based (`life-bytes`, `life-packets`) Child SA lifetimes triggering make-before-break rekeying. |
| MOBIKE (RFC 4555) | IPv4 tunnel mode. An endpoint address change moves the SAs rather than re-establishing them. Needs Linux 7.2 (`XFRM_MSG_MIGRATE_STATE`). strongSwan interop. |
| Identity binding | `remote-id` is checked against the asserted IDi/IDr and against the peer certificate. `remote-id-type` pins one identity type. `remote-id` also accepts four set forms for PAD sub-tree matching (RFC 4301 Section 4.4.3.1): DNS suffix `.example.com`, email suffix `@example.com`, distinguished-name suffix `,ST=MA,C=US`, and address range `10.0.0.0/24`. |
| Peer certificate checks | A peer certificate must allow IKE use (RFC 4945): an extendedKeyUsage must name id-kp-ipsecIKE or anyExtendedKeyUsage, and a keyUsage must set digitalSignature or nonRepudiation. Certificate peers are checked against the CRLs in the PKI store. See [IPsec](ipsec#what-a-peer-certificate-must-allow) and [revocation](ipsec#revoking-a-peer-certificate). |
| Certificates | `certificate-count` bounds the chain sent and accepted (default 4, RFC 7296 Section 3.6). Ordered intermediates. Bounded Hash-and-URL fetch through `hash-and-url` and `certificate-url`, off by default. |
| Traffic selectors | Per-peer `traffic-selector` list. RFC 7296 Section 2.9 narrowing on both roles, `TS_UNACCEPTABLE` when nothing is acceptable. |
| Transport mode | `mode transport` negotiates USE_TRANSPORT_MODE. `transport-required` deletes the SA instead of accepting a tunnel-mode downgrade. |
| Denial of service | COOKIE challenge before a half-open slot is committed (`cookie-threshold`, default 0), and the INVALID_KE_PAYLOAD group retry. |
| ESP wire forms | One Child SA receives UDP-encapsulated and bare ESP (RFC 7296 Section 2.23), served for IPv4: an eBPF fast path at tc ingress, gated by the firewall, and a complete path through the `ze-espform` TUN interface. See [IPsec](ipsec#both-esp-wire-forms). |
| ESN and mandatory transforms | Every ESP offer carries an ESN transform. A peer proposal lacking a mandatory transform type is skipped, and an answer selecting no ESN transform is refused before any Child SA is installed (RFC 7296 Section 3.3.3). |
| Tunnel header | Per-peer `df-bit` and `dscp-map` (RFC 4301 Sections 8.1 and 5.1.2.1). See [IPsec](ipsec#df-bit-and-dscp-of-the-tunnel-header). |
| ICMP errors and selectors | `icmp-error-check` delivers an ICMP error arriving on a Child SA only when its embedded header falls inside the SA's selectors, and sends Ze's own errors through the return SA (RFC 4301 Section 6.2). SPD `icmp-type` and `icmp-code` selectors (Section 4.4.1.1). See [IPsec](ipsec#icmp-error-messages). |
| EAP-TLS 1.3 and identity authorization | RFC 9190 Section 2.5 protected success indication, certificate revocation (CRL, OCSP stapling, post-authentication OCSP), session resumption, and EAP-TLS identity authorization (`allowed-identities` and `server-identity`). |
| EAP MD5-Challenge | `eap-md5` (RFC 3748 Section 5.4). Supported, and discouraged. |
| SPD bypass, discard, and forwarded SPD | Bypass and discard SPD entries, forwarded SPD rules, per-socket IKE bypass (`doctor-ipsec-ike-socket-bypass`), and an `unmatched` catch-all for traffic no entry selects (RFC 4301 Section 5). |
| Path MTU | `show mtu` measures the path MTU to every IPsec peer, 10 non-IPsec tunnel kinds (`gre`, `gretap`, `ip6gre`, `ip6gretap`, `vxlan`, `wireguard`, `ipip`, `sit`, `ip6tnl`, `ipip6`), and a reference address, and sizes each tunnel from it. strongSwan interop. See [Path MTU](path-mtu). |
| Pre-shared secrets | `pre-shared-secret-encoding` reads the value as `ascii` (default) or `hex`, per RFC 7296 Section 2.15. |
| Virtual IP pool | Not wired. The `remote-access` container parses and validates, and no session reads it. |
| SPD entry order | `policy-priority`, a uint32 in the range 101 to 2147483647, default 2000. The lower value is searched first, for operator-ordered SPD entries (RFC 4301 Section 4.4.1). |
| XFRM dataplane | Route-based IPsec via XFRM interfaces. |
| Dataplane read-back | `show vpn ipsec dataplane sa / policy / drift` read the kernel SAD and SPD. SA rows carry `df-bit`, `dscp-map`, `icmp-error-check` and `options-known`, read from the kernel; policy rows carry `icmp-error-return`. Drift also degrades the health status. |
| Interop testing | Docker-based interop tests against strongSwan. |
| CLI | `show vpn ipsec` with `\| status`, `\| summary` and `\| limit peer <name>`, `show vpn ipsec dataplane sa\|policy\|drift`, `clear vpn ipsec sa all\|peer <name>`, `monitor vpn ipsec`. |
| Health | IPsec component in health registry. Prometheus metrics. |

## PKI certificate store

| Feature | Detail |
|---|---|
| Certificate management | X.509 certificates, private keys, CA certificates loaded from PEM files. Supports ECDSA (P-384 default for newly generated local CA roots, issued leaves, and self-signed HTTPS certs; existing P-256 material stays loadable) and post-quantum ML-DSA-44/65/87 certificates. |
| TLS integration | Serves TLS certificates for web UI, Looking Glass, gRPC, gNMI, and MCP with P-384/ML-KEM curve preferences. |
| Named TLS listeners | `environment.web.certificate` and the as112/geodns `tls { certificate }` name a `pki {}` store entry. The listener serves the leaf plus every stored intermediate. A name that does not resolve stops the listener; ze never falls back to self-signed. Reload rotates the material through a per-handshake lookup with no rebind. |
| Health monitoring | Certificate expiry warnings (30 days) and errors (expired). |
| Prometheus metrics | `ze_pki_certificate_expiry_seconds`, `ze_pki_certificate_valid`. |
| Local certificate authority | Signs the TLS certificates a hub, its external plugins, and unnamed managed listeners use. `pki local-ca` selects a private directory or inline PEM pair (defaulting to the owned store, or a process-lifetime root for storeless stdin); automatic downgrade recovery checks trust-anchor continuity, and `ze doctor` names missing key/cert halves. `show pki local-ca pem` prints the active CA certificate. See [Fleet](fleet). |
| CLI | `show pki certificates`, `show pki certificate [pem \| bundle pem confirm \| fingerprint] \| limit name <name>`, `show pki local-ca pem`. Private-key export (`bundle pem confirm`) requires an explicit authorization grant plus `confirm` and writes a redacted `pki-private-key-export` audit record. |

## BFD

Bidirectional Forwarding Detection (RFC 5880/5881/5882/5883). Sub-second failure detection.

| Feature | Detail |
|---|---|
| Single-hop (RFC 5881) | GTSM TTL=255, SO_BINDTODEVICE, per-session timers. |
| Multi-hop (RFC 5883) | UDP 4784, min-TTL gate, loopback peering. |
| Authentication (RFC 5880 S6.7) | Keyed MD5, meticulous keyed MD5, keyed SHA1, meticulous keyed SHA1. |
| Echo mode (RFC 5880 S6.4) | Single-hop only, async slow-down. |
| BGP peer opt-in | `bfd { }` inside `bgp peer connection`. RFC 9384 Cease subcode 10 on BFD Down. |
| Strict mode | `connection bfd { strict; hold-down; hold-time; }` advertises capability 74 and holds BGP in OpenSent until BFD is Up. Takes effect only when both speakers advertise it. `show bgp peer` reports `bfd-sub-state`. |
| Named profiles | Bundles of timer and feature parameters, shared across sessions. |
| Standalone sessions | Pinned sessions for gateway or tunnel monitoring. |
| Prometheus metrics | `ze_bfd_sessions`, `ze_bfd_transitions_total`, `ze_bfd_detection_expired_total`, `ze_bfd_tx_packets_total`, `ze_bfd_rx_packets_total`. |

## BMP

BGP Monitoring Protocol (RFC 7854) in both directions.

| Feature | Detail |
|---|---|
| Receiver | Accepts BMP feeds from routers. Parses all 7 message types. Configurable listener endpoints. `route-action` accepts only `monitor`: received routes never reach best-path selection or the FIB. |
| Sender | Streams to collectors. Peer Up/Down, Route Monitoring (pre-policy Adj-RIB-In, post-policy Adj-RIB-Out, and pre-policy Adj-RIB-Out), Route Mirroring, Statistics, Initiation, Termination. |
| Route Mirroring (RFC 7854 Section 4.7) | `route-mirroring true` streams verbatim copies of every BGP message (both directions) as Route Mirroring. |
| Statistics Report (RFC 7854 Section 4.8) | The sender sends Statistics Reports every `statistics-timeout` seconds. |
| Adj-RIB-Out (RFC 8671) | Sender wraps sent UPDATEs as post-policy Route Monitoring (O=1, L=1), and with `adj-rib-out-pre-policy true` streams pre-policy Adj-RIB-Out candidate UPDATEs (RFC 8671 Section 5.2, O=1, L=0). |
| Loc-RIB (RFC 9069) | `loc-rib true` on the sender streams local RIB best-path changes as Route Monitoring with a Loc-RIB peer header (Peer Type 3): one Peer Up per RIB instance, a full-table replay on enable, Peer Down on shutdown. Each Route Monitoring carries the best path's full stored attributes. Needs the internal BMP plugin: an external BMP process is refused at startup and reload. |
| Delivery | Per-collector transmit queue, byte-bounded at 256 MiB, drained off the producer goroutine, so a slow collector never blocks BGP. Overflow resets the session and never drops a message. A Loc-RIB dump closes every family it owes, an empty one included. |
| Looking glass integration | BMP-monitored routes visible in dedicated LG endpoints under "bmp" protocol namespace. |
| CLI | `show bmp`, `show bmp \| status`, `show bmp \| peers`, `show bmp \| rib` (the same answer as `show rib bmp`). |

## L2TP/PPP

Native L2TPv2 (RFC 2661) BNG subsystem.

| Feature | Detail |
|---|---|
| Tunnel FSM | SCCRQ/SCCRP/SCCCN handshake, CHAP-MD5 tunnel auth, tie-breaker resolution. |
| Session FSM | ICRQ/ICRP/ICCN, OCRQ/OCRP, CDN/WEN/SLI. |
| Roles | LNS (answering) and LAC (initiator): dials tunnels, drives the SCCRQ/SCCRP handshake with mutual CHAP-MD5, adopts the peer Assigned Tunnel ID, and places incoming and outgoing calls. |
| PPPoE relay | Relays a PPPoE subscriber into an L2TP incoming call (LAC role) via a kernel channel bridge instead of terminating PPP locally. xl2tpd interop. |
| PPP | LCP, PAP, CHAP-MD5, MS-CHAPv2, IPCP and IPv6CP with independent lifetimes. Periodic re-auth. Birth-based session identity keeps overlapping tunnel/session IDs and their accounting tasks distinct. |
| Address assignment and pools | Live pool reload, `Framed-IP-Address = 255.255.255.255` handling (client-selected address), and RADIUS `Framed-Route` / `Framed-IPv6-Route` injection. |
| PPP negotiation policy | L2TP `mru` 64..1500 (default 1500) requests/caps receive MRU without reducing 1500-octet receive capacity. `authentication allow` restricts fallback and proxy admission; CHAP defaults are CHAP-only, PAP defaults to CHAP-MD5 then PAP. Changes affect new sessions only. |
| Kernel data plane | `l2tp_ppp` via netlink. |
| RADIUS | Authentication and accounting. Every Accounting-Request carries Framed-IP-Address (the IPCP-assigned address, RFC 2866 Section 4.1) and NAS-Port-Id from a `{nas-id}`/`{tunnel-id}`/`{session-id}` template resolved once per session. CoA/DM listener: a request matches exactly one session on the combination of Acct-Session-Id, User-Name and NAS-Port, and a CoA is ACKed only once the shaper and class-of-service owners confirm the change, rolling back on failure (`doctor-radius-coa-apply`). Configurable source address. Event-Timestamp, Calling-Station-Id and Acct-Terminate-Cause are sent, and an attribute `exclude` list drops attributes a server rejects. |
| Proxy LCP (RFC 2661 Section 4.4.5) | As LNS, the `proxy-lcp` leaf decides what a LAC's proxy LCP does: `accept`, the default, opens LCP on valid proxy LCP; `renegotiate` negotiates LCP with the subscriber afresh. `show l2tp session \| limit id <id>` names the outcome. |
| Wholesale realm relay | As LAC, `l2tp relay-realm <realm> { remote <name>; }` chooses the LNS from the realm of the subscriber's PPP username (the text after the last `@`, case ignored). |
| Upload policer | `upload-rate` polices subscriber ingress. |
| Malformed SCCRQ | An Assigned Tunnel ID of 0 (RFC 2661 Section 4.4.3) draws a StopCCN with Result Code 2 and Error Code 3, rate-bounded to one per source slot per second and allocating no tunnel. |
| Traffic shaping | TBF/HTB qdisc on pppN interfaces, per-session rates via RADIUS or config. |
| CQM | Firebrick-style per-session event ring and 24h sample buckets. |
| Session observer | Event namespace, CQM sampler. |
| Prometheus metrics | L2TP session, CQM, and RADIUS counters. |
| Negotiated session output | Session list/detail JSON reports actual `mru` and `auth-method`, `null` while unknown, and `"none"` for negotiated no-auth. Policy refusals increment `ze_ppp_auth_failures_total{reason="auth-method-refused"}`. |
| Web management UI | Sessions, CQM chart, event timeline, disconnect. |
| Redistribute | Subscriber /32 and /128 routes into BGP through `redistribute-orchestrator`. |
| Control message priority | Priority queue in the reliable engine send queue for time-sensitive control messages. |
| CLI | `show l2tp`, `show l2tp tunnel`, `show l2tp session`, `clear l2tp tunnel id <tunnel-id>`, `clear l2tp session id <session-id>`, `request l2tp outgoing-call remote <name> called <number>`. |

## PPPoE

RFC 2516 PPPoE access concentrator (alternative to L2TP for direct-attach subscribers).

| Feature | Detail |
|---|---|
| Discovery | PADI/PADO/PADR/PADS/PADT with AC-Cookie, service-name filtering. |
| Subscriber authentication | `auth-method` (`none`, `pap`, `chap-md5` default, `ms-chap-v2`) advertised in the AC's own LCP Configure-Request; `allow-no-auth` is the explicit opt-in for `none`. Credential verified by the shared `l2tp-auth-local` or `l2tp-auth-radius` handler. Historical interop passed in both roles: Ze client against accel-ppp, Ze AC against pppd with rp-pppoe. Current AC runs against pppd 2.5.5 passed CHAP success, wrong-password refusal, PAP success and replay handling. |
| Authentication allow-list | Flat `authentication-allow [ ... ]` restricts the shared PPP negotiation policy. CHAP defaults no longer fall back to PAP; explicitly allow PAP if required. Required rejection/exhaustion terminates LCP; optional no-auth can continue. New sessions take reload changes; PPPoE MRU remains fixed at 1492. |
| PPP driver and RADIUS | Shared with L2TP: LCP, auth, independent IPCP/IPv6CP lifetimes, live pool reload, shaper, RADIUS Disconnect-Request, and RADIUS `Framed-Route` / `Framed-IPv6-Route`. |
| Security | HMAC-SHA256 AC-Cookie, PADI rate limiting, MAC binding, `max-sessions-per-mac`. |
| Concurrent | Runs alongside L2TP on the same daemon. |

## RIB and FIB

| Feature | Detail |
|---|---|
| Forwarding action | A route carries `unicast`, `blackhole`, `unreachable` or `prohibit` from the protocol RIB through sysrib to the FIB backend. Excluded from best-path arbitration, included in the change test. `show rib` reports it as `route-type`, omitted for an ordinary route. Linux discard routes name no next-hop, device, multipath or encap. Static routes program `blackhole` and `reject` through their own backend instead. |
| FIB withhold | `rib { fib-withhold [ <protocol> ]; }` keeps a protocol's selected routes out of the FIB. |
| Writer auto-load | With no `fib { }` block, Ze loads the writer for the selected data plane (`fib-kernel` for `kernel`, or post-release `fib-vpp` for `vpp`). `fib { dummy { } }` loads `fib-dummy`, holding selected routes in memory without forwarding (`show fib dummy`, `show fib dummy \| counters`). A plugin whose routes need a writer, with nothing to program the data plane, is refused at start and reload and reported as `doctor-plugin-no-dataplane-writer`. See [Static routes](static-routes) and [fib-dummy](fib-dummy). |
| Kernel sweep and flush | `fib-kernel` sweeps routes a previous run left, and with `flush-on-stop true` removes its routes on stop, in every table; `doctor-fib-sweep-incomplete` and `doctor-fib-flush-incomplete` report a route the kernel refused to delete or still lists. See [fib-kernel](fib-kernel). |
| Connected prefixes | Connected interface prefixes enter the system RIB, at `rib { distance { connected <n>; } }`. |

## Static routes

| Feature | Detail |
|---|---|
| ECMP | Multiple next-hops as multipath routes. |
| Weighted | Per-next-hop weight for traffic distribution. |
| BFD failover | BFD-tracked next-hops with automatic reprogramming. |
| Blackhole/reject | Discard or ICMP unreachable. |
| Routing table selection | Per-route `table` parameter for multi-table configurations. |
| Interface-only next-hops | Next-hop with interface name only (no IP address), for point-to-point links. |
| Redistribute | Importable as protocol "static" in BGP redistribute. Kernel routes also redistributable via `import kernel`. |

## Policy routing

| Feature | Detail |
|---|---|
| Match criteria | Source/dest address, port, protocol, TCP flags, set references. |
| Actions | Accept, drop, table (user-populated), next-hop (auto-managed), tcp-mss. |
| Interface binding | Per-interface or wildcard (`l2tp*`) policy application. |
| Implementation | nftables fwmark + kernel ip rules. |

## OSPF

Native OSPFv2 (IPv4) and OSPFv3 (IPv6) on one engine. `ospf` config root; `address-family ipv6` for OSPFv3.

| Feature | Detail |
|---|---|
| Unified engine | One engine drives OSPFv2 (IPv4) and OSPFv3 (IPv6). Interface/neighbor state, LSDB flooding, SPF, ABR/NSSA policy, redistribution, and route install are shared; wire codec, raw transport, and prefix strategy are address-family specific. |
| Areas and ABR | Per-interface area binding. ABR originates Type 3 Summary-Network and Type 4 Summary-ASBR LSAs, applies area ranges (cost / not-advertise), computes inter-area cost as cost-to-ABR plus summary metric. |
| Stub / totally-stubby | E-bit cleared, Type 4/5 blocked, single Type 3 default at `default-cost` (OSPFv3: a `::/0` Inter-Area-Prefix-LSA). `no-summary true` suppresses all inter-area summaries except the default. |
| NSSA (RFC 3101) | Local external redistribution via Type 7 / NSSA-LSAs. Highest-Router-ID translator election (`translate-role candidate/always/never`, `stability-interval`), Type 7 to Type 5 translation. In OSPFv2 every NSSA border router originates the required default with no operator gate: a P-clear Type 7 into a regular NSSA, a Type 3 at `default-cost` into a no-summary one. `default-originate` now means an internal router's P-set default. A received Type 7 default is refused when its P-bit is clear or the router suppresses summary import. |
| AS-external / ASBR | Type 5 (IPv4), AS-External-LSA `0x4005` (normal IPv6), NSSA-LSA `0x2007` (NSSA IPv6). E1/E2 metric types. `default-information originate` (with `always`). Bidirectional BGP redistribution (`import ospf` / `destination ospf`). |
| OSPFv3 Link-LSAs | Per-link link-scoped LSDB carrying link-local address and routable IPv6 prefixes. |
| Authentication | Per-interface named key chains. AuType 0/1/2/3 (RFC 2328/5709/7474): simple, keyed-MD5, HMAC-SHA-1/256/384/512, extended sequence. Constant-time compare, replay protection. |
| Route install | Selected routes via shared Loc-RIB to sysrib to fibkernel, admin distance 110. |
| Web UI | `/ospf` (process/neighbor), `/ospf/database` (LSDB, SSE live). |
| CLI | `show ospf` tree (instance, neighbor, interface, database, route, spf, border-routers, graceful-restart, segment-routing, te-database, ldp-sync, virtual-links; `show ospf ipv6` for OSPFv3); `clear ospf process all`, `clear ospf neighbor all`, `clear ospf counters` (the bare process and neighbor forms are refused). |
| Segment Routing | SR-MPLS prefix-SID and adjacency-SID origination and reception, SRGB, inter-area, OSPFv3 SR, and TI-LFA backup computation. |
| Traffic engineering | TE opaque LSAs and a traffic-engineering database (TED) of link attributes and bandwidth. |
| Fast reroute | LFA and TI-LFA loop-free-alternate backup next-hops, computed and shown by `show rib ospf \| fast-reroute`. The backup is not programmed into the kernel, so it does not carry traffic when the primary fails; `doctor-fib-backup-not-programmed` counts such routes. See [OSPF](ospf). |
| Graceful restart and stop drain | Restart signaling and helper mode for OSPFv2 and OSPFv3 (RFC 3623 / RFC 5187), including planned Grace-LSA ack wait on `restart`/`reboot`. Opt-in `ospf drain-on-shutdown <seconds>` (default `0`, 60 s daemon ceiling) advertises RFC 6987 `MaxLinkMetric` (`0xffff`) plus raised stub and external metrics before teardown. |
| LDP-IGP sync | Holds a link's metric high until LDP is ready, avoiding black holes during convergence. |
| Virtual links | Transit-area virtual links to a discontiguous backbone (OSPFv2 and OSPFv3). |
| Network types | NBMA and point-to-multipoint in addition to broadcast and point-to-point. |
| Multi-instance | Multiple independent OSPF instances on one daemon. |
| BFD | Per-interface BFD-triggered fast neighbor teardown. |
| OSPFv3 IPsec | AH/ESP authentication of OSPFv3 adjacencies via XFRM (RFC 4552). Earlier builds installed a wildcard SA no packet could reach. |
| Auto-cost | `reference-bandwidth` in Mbps, default 100000, derives interface cost from link speed. |
| BGP-LS export | The OSPF LSDB can be originated as BGP-LS through `bgp-ls-export`. See [BGP-LS export](bgp-ls-export). |

## IS-IS

Native IS-IS link-state IGP (ISO/IEC 10589, RFC 1195). `isis` plugin.

| Feature | Detail |
|---|---|
| Link-state IGP | L1/L2 levels, NET addressing, broadcast (DIS + pseudo-node, advertising elected DIS LAN ID per level in LAN Hellos) and point-to-point circuits, LSDB flooding with SNP sync, Dijkstra SPF, ECMP, wide metrics only (RFC 5305). Opt-in `isis drain-on-shutdown <seconds>` (default `0`, 60 s daemon ceiling) sets the RFC 3787 overload bit in LSP 0 and raises IP reachability metrics on stop and restart. |
| Dual-stack | IPv6 over the same instance (RFC 5308, single-topology): one adjacency carries IPv4 + IPv6 on a shared SPF tree. No RFC 5120 Multi-Topology. |
| Authentication | Cleartext, HMAC-MD5 (RFC 5304), HMAC-SHA (RFC 5310) via Authentication TLV 10. Named key-chains, `$9$`-encoded secrets, hitless rotation, authenticated purges. |
| Redistribution | Single `isis` source/consumer, both directions, IPv4 (TLV 135) and IPv6 (TLV 236). Loop-prevention auto-rejects IS-IS self-import. |
| LSDB operations | `own` field on every `show isis database` row. A received claim on one of this node's LSP IDs, a purge included, is refused and answered by re-originating above the claimed sequence (ISO/IEC 10589 clause 7.3.16.4 c). Dynamic hostname refused at config time outside 7-bit ASCII (RFC 5301 Section 3, RFC 2181 Section 11). |
| ISH on point-to-point | ISO 9542 ISH on point-to-point circuits. |
| BGP-LS export | The IS-IS LSDB can be originated as BGP-LS through `bgp-ls-export`. See [BGP-LS export](bgp-ls-export). |

## MPLS and traffic engineering

| Feature | Detail |
|---|---|
| Kernel MPLS FIB | BGP labeled-unicast routes programmed into the Linux MPLS FIB (label push via netlink lwtunnel). 20-bit label / 16-deep stack validation. `net.mpls.platform_labels` and per-interface `mpls { enable }` (`net.mpls.conf.<iface>.input`) sysctls. `ze doctor` kernel-module check, `ze_fibkernel_mpls_*` metrics, `show mpls forwarding` (which reads VPP under `backend vpp`). `net.mpls.ip_ttl_propagate 0` is refused (RFC 3032 Section 2.4.3), and `doctor-mpls-ttl-propagate-off` reports it set outside Ze. See [MPLS / LDP / RSVP-TE](mpls). |
| LDP (RFC 5036) | UDP multicast discovery, TCP session FSM, label information base. `hop-count-max` (default 254) answers a looping request with Loop Detected, and `keepalive-time` is negotiated. `ldp` component. |
| RSVP-TE (RFC 3209/2205) | Control plane over raw IP (protocol 46): PATH/RESV for ingress/transit/egress, ERO explicit routing, per-interface bandwidth admission with PathErr, soft-state refresh, PathTear, make-before-break (SE). `rsvp-te` plugin. See [RSVP-TE](rsvp-te). |
| Fast Reroute (RFC 4090) | Facility backup: a tunnel's `fast-reroute { backup facility }` pre-signals protection; a PLR redirects the protected LSP onto a configured `bypass { }` (2-label stack push) on link or node failure, keeps the LSP up, sends a PathErr Notify, and the head-end re-optimizes make-before-break. `show rsvp-te fast-reroute`. See [RSVP-TE](rsvp-te). |
| Dataplane ownership | All table-0 MPLS ingress pushes flow through the unified Loc-RIB and system RIB under single-writer administrative-distance arbitration: BGP labeled-unicast (SAFI 4) arbitrates in the same unicast Loc-RIB as SAFI 1, OSPF-SR attaches outgoing Prefix-SID labels to OSPF routes, RSVP-TE ingress LSPs compete under `rib { distance { rsvp-te } }` (default `100`), and LDP publishes remote FEC-to-label bindings that decorate winning unlabeled OSPF, IS-IS, and static routes. The direct `mpls-fib` bus carries only `AF_MPLS` transit swap/pop entries and RSVP-TE private-table facility-backup bypasses (table-0 pushes on that channel are refused). `fib-kernel` persists `AF_MPLS` in-label ownership in Ze's state store so attributed labels reclaim cleanly across `flush-on-stop false` restarts, sweep after `sweep-delay`, and flush on `flush-on-stop true`. Under `backend vpp`, `fib-vpp` installs LDP, RSVP-TE, and OSPF-SR swap and pop entries in VPP MPLS table 0; an RSVP-TE facility-backup push is refused there. |
| SRv6 Prefix-SID (RFC 9252, RFC 8669) | PREFIX_SID attribute parse/transposition for VPN and EVPN families, pre-selection SID resolvability in `bgp-rib`, EBGP opt-in filtering, Linux SEG6 with DF-clear fragmentation (`CONFIG_IPV6_SEG6_FORWARD_FRAG=y`) and post-release VPP SR-steering FIB programming (ingress PE). See [SRv6](srv6). |

## Firewall and traffic control

| Feature | Detail |
|---|---|
| Firewall (`kernel` backend) | Stateful packet filtering with nftables (`firewall { backend kernel }`). Expression lowering, conntrack, `flags-interval` CIDR sets, `destination-local`, `tcp-flags`, transparent proxy (`tproxy`), sets another program owns, `show firewall group`, boot hold on invalid config or dataplane mismatch. Named sets with timeout. Global-options sysctl convenience mappings. Masquerade port mapping and flags. FlowSpec-to-firewall bridge (`flowspec-firewall` plugin). |
| Firewall (VPP, post-release) | Post-release (not supported in the first release). VPP ACL classify pipeline, NAT44-ED (SNAT, DNAT, masquerade), SetMark, Limit actions. |
| Traffic control | Per-interface queueing disciplines via `traffic { control { backend kernel } }` (HTB, TBF, FQ, netem, original-qdisc snapshot/restore) and post-release VPP policers. Stateless Linux `QdiscReader` reads live qdisc and class statistics (`show traffic control`, works without `traffic { control }` config) and exports 14 Prometheus gauges (`ze_traffic_qdisc_*`, `ze_traffic_class_*`). |
| Traffic usage | Pure-Go eBPF TCX IPv4 and IPv6 per-(port, protocol) and opt-in per-IP byte accounting on operator-selected interfaces (`show traffic usage`, Prometheus metrics, `traffic-usage-attach` doctor check). See [Traffic Usage](traffic-usage). |
| Address groups in rules | A `source-address` or `destination-address` names a `policy address-group` as `@<name>`, its members written out or fetched from a URL, DNS names or a country. This replaces the retired firewall domain groups. `show policy address-group`, `update policy address-group <name>`, `clear policy address-group <name>`. See [Address groups](address-groups). |
| Reserved table names | A table whose kernel name a feature installs (`vrrp`, `copp`, `iface_rpf` and others) is refused at verify. An `arp` table refuses a match that reads the IP or transport header. See [Firewall](firewall). |
| Data-plane compatibility guard | Shared commit-time and `ze doctor` rejection of mismatched features via `ze:backend` annotations (`doctor-dataplane-mismatch`). See [Data-Plane Features](dataplane-features). |
| CLI | `show firewall ruleset`, `show firewall group`, `show firewall trace <table>`, `show traffic control`, `show traffic usage`, `clear` verb. |

## VPP data plane (post-release)

VPP works behind the `ze_vpp` build tag, but is **post-release and not supported in the first release**. The first release supports the Linux kernel data plane only.

| Feature | Detail |
|---|---|
| Process lifecycle | Startup, crash recovery (exponential backoff), DPDK NIC binding, GoVPP connection. |
| FIB programming | `fib-vpp` installs best routes via GoVPP binary API. Replays RIB on reconnect. MPLS label programming from labeled unicast, and transit swap and pop from LDP, RSVP-TE and OSPF-SR. Routes are installed under the VPP FIB source `ze-fib-vpp`, and routes a previous run left are swept (`doctor-fib-vpp-stale-route`). See [VPP](vpp). |
| Interface backend | GoVPP-backed lifecycle, addressing, bridge, monitor via `interface { backend vpp; }`. |
| Tunnels | GRE, GRETAP, IPIP, and VXLAN tunnels programmed on the VPP backend. |
| Port mirroring | SPAN mirror (ingress, egress, or both) via VPP. |
| WireGuard | WireGuard interfaces on the VPP backend. |
| Linux Control Plane | LCP pairs shadow a VPP interface into a Linux TAP so kernel networking (the BGP listener) can still bind. |
| Traffic policing | Policing by DSCP and multi-class classification steering. |
| Static routes | Static routes programmed into VPP when the VPP data plane is active. |
| Host tuning | Poll-sleep control and appliance hugepage reservation, with doctor checks. |
| Telemetry | Per-interface rx/tx counters, per-node clocks, system vector rates via stats segment. |
| External mode | `vpp.external true` for systemd-managed or container VPP. |

## Authentication

| Feature | Detail |
|---|---|
| Local users | Multi-user YANG login, bcrypt passwords, ECDSA P-384 default SSH host key (existing ED25519 keys stay loadable). `ze passwd` command. |
| SSH public keys | Per-user multi-key support: `ssh-ed25519`, `ecdsa-sha2-nistp{256,384,521}`, and post-quantum `ssh-mldsa-{44,65,87}`. Prefers `mlkem768x25519-sha256` and P-384/P-521 KEX; SHA-1 KEX and `ssh-rsa` dropped. |
| TACACS+ (RFC 8907) | PAP authentication on SSH and the web interface, and on gNMI and the Looking Glass in `auth-mode user`. Priv-lvl mapping to local authz profiles, accounting. Local bcrypt fallback. |
| RADIUS (RFC 2865) | PAP, CHAP, EAP-MD5 and EAP-MSCHAPv2 (RFC 3579) operator authentication in the AAA chain for SSH and web login, and for gNMI and the Looking Glass in `auth-mode user`. MCP does not use it. Filter-Id maps to an authz profile. A reject stops the chain, unreachable falls through to local. Separate from the L2TP subscriber RADIUS path. |
| BlastRADIUS protection | Every Access-Request carries a Message-Authenticator, and an answer without one is discarded before its Response Authenticator is checked (CVE-2024-3596), unless that server row sets `require-message-authenticator false`. `ze doctor` reports a server that answers unsigned. |
| RADIUS shared secret | The `key` leaf has a minimum length of 1, so an empty shared secret is refused at commit. |
| AAA chain | Pluggable backend registry (VFS-shaped). RADIUS priority 50, TACACS+ priority 100, local bcrypt priority 200. A remote backend that cannot be built falls back to local. See [Authorization](authorization). |
| Login-service authorization | Named `system authorization login-service` sets restrict local, TACACS+, and RADIUS accounts by registered login door (`ssh`, `web`, `rest`, `grpc`, `mcp`, `gnmi`, `looking-glass`), with audit failures, `ze_aaa_login_service_refused_total{service}`, and `doctor-aaa-all-accounts-excluded`. |
| SSH interactive editor RBAC | Interactive SSH config editor enforces account authorization profiles. |
| PKI private-key export gate | `show pki certificate bundle pem confirm \| limit name <name>` requires an explicit authorization grant plus `confirm` and writes a redacted `pki-private-key-export` audit entry. |
| Web RBAC | Read-only web sessions gated (403) from the admin console and config editor; web login runs through the AAA chain. Config download and upload with commit-equivalent validation. |
| Live credential revocation | Every credential surface reads the running config's user list. A removed user stops authenticating on the web password, the web session cookie, the SSH password, the SSH public key, and REST/gRPC Bearer, at the next reload. Sessions a RADIUS or TACACS+ backend granted are not revoked by the local list. |
| Junos format | `$9$` encrypted passwords supported in config. |

## System

| Feature | Detail |
|---|---|
| NTP client | System clock synchronization with clock readiness gate for interfaces. `show system ntp`, `show system ntp peers` and `show system date` answer from the running NTP process, inside the daemon or external. Adjtimex slew mode. See [NTP](ntp). |
| Sysctl profiles | Named profiles (dsr, router, hardened, multihomed, proxy) for interface units. Three-layer precedence. |
| Host inventory and resource trends | Hardware inventory library, `show host` CLI surface, SMART health monitoring, hardware tuning engine, and daemon host resource trend monitor (`show host trend`, `kernel-memory` rule). |
| Third-party credits | `ze thanks`, `ze thanks licence`, `show thanks list`, and `show thanks licence` list compiled-in dependencies and license texts. |
| Static DNS | System nameserver config, resolver unification. |
| System reboot | `system reboot` for gokrazy/Linux appliances. |
| Executable memory lock | The `memlock` plugin locks the running executable into RAM, so memory pressure cannot swap it out. Linux only, `mlock2` with `MLOCK_ONFAULT`. It takes no configuration. It adds two `ze doctor` codes, `doctor-memlock-rlimit-low` and `doctor-memlock-rlimit-unknown`. |
| Conntrack | Conntrack helper management. Per-helper enable/disable under `system { conntrack { ... } }`. Helpers: ftp, h323, sip, pptp, tftp, sane, irc, amanda, netbios-ns, snmp, nfs, sqlnet. |
| Serial console | Serial console configuration under `system { serial-console { ... } }`. Baud rate, data bits, stop bits, parity. |
| Early privilege drop with capabilities | When started as root with `ze.user` (`ZE_USER` or `environment { daemon { user ...; } }`), `ze start` drops privileges early -- before crashlog initialization, store open/creation, external plugin forks, engine startup, and PID file creation -- while retaining `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_NET_BIND_SERVICE`, and `CAP_BPF` across all OS threads and forked plugins (`CapEff`/`CapPrm`/`CapInh`/`CapAmb`) and shedding all other root privileges. |
| Daemon-wide routing drain | Opt-in pre-stop routing drain bounded by a 60 s daemon ceiling with second-signal abort, active SSH PTY survival, external plugin process-group isolation, and systemd `TimeoutStopSec=90` / `KillMode=mixed` (`doctor-service-stop`). Covers BGP (`bgp drain-on-shutdown`, RFC 8326), OSPF/OSPFv3 (`ospf drain-on-shutdown`, RFC 6987 + RFC 3623/5187 restart GR), and IS-IS (`isis drain-on-shutdown`, RFC 3787); LDP follows the IGP drain, VRRP sends Priority 0 at teardown (RFC 9568 Section 6.4.3), and RSVP-TE RFC 5817 graceful shutdown is a recorded post-release gap. |
| Vendor-kernel module loading | On Linux distribution kernels (any release not ending in `-ze`), Ze automatically loads missing kernel modules declared by configured features via `modprobe` before the capability start gate; `.deb`/`.rpm` units run `ExecStartPre=+/usr/bin/ze kernel module load` so the daemon stays unprivileged without `CAP_SYS_MODULE`, while standalone `/usr/local` installs omit the root pre-step and report exact `sudo modprobe` commands. Toggle with `ze.daemon.load-kernel-modules` (`environment { daemon { load-kernel-modules false; } }`), inspect readiness (`loaded`, `built-in`, `loadable`, `not-shipped`) in `ze doctor`, or run `sudo ze kernel module load`. On Ze's `-ze` kernel, all features are built in and zero external binaries run. |
| Self-update | Periodic version check with SSHSIG manifest verification (`ecdsa-sha2-nistp384` and `ssh-mldsa-87` signed statements, no unsigned fallback, up to 16 `system update-check trusted-key` entries, `doctor-update-no-trusted-key` and `doctor-update-signature-invalid`), versioned release unpacking into `<prefix>/lib/ze/<release>/` (rollback via `ze uninstall version <bad>`), and a fail-closed `package-managed` backend when `<prefix>/share/ze/install-method` names `deb`, `rpm`, or `homebrew`. Fleet-scale: deterministic spread scheduling, maintenance windows, server-side pause. On appliances, `ze appliance build` signs images and emits an SPDX 2.3 SBOM, and built images verify payloads against `/etc/ze/image-signing.pub` and a monotonic signing-time floor with `/divert` and `/uploadtemp/` disabled. CLI: `update system firmware {check,download,apply,restart}`. Server: `ze update serve --listen <addr>` (requires `.statement` and `.statement.sig` sidecars). |
| System readiness | `ze doctor` offline and runtime checks: runtime platform detection (gokrazy, systemd, container, plain-linux, darwin) with capability probing, vendor-kernel module readiness, systemd effective unit and drop-ins (`doctor-service-query`, `doctor-service-stop`), install method (`doctor-install-method`, `doctor-update-package-managed`, `doctor-launcher-outdated`), config syntax, TLS certs, `pki local-ca` completeness, VPP socket, BGP MD5, IPsec path, interfaces, SSH host key, listener conflicts, plugins (`doctor-plugin-crashed`, `doctor-plugin-stopped`), storage integrity, disk space, DNS resolver, clock skew, NTP/RPKI/BMP/writable checks, random-seed persistence, machine-id. `--json` output with stable diagnostic codes. `ze show diagnostic <code>` for remediation. The local `ze doctor` asks the running daemon first and warns `doctor-runtime-not-checked` when none answers; each finding with a known fix prints a `fix:` line. See [Health checks](health-checks). |
| Tech-support bundle | `ze request support archive` offline archive generator with 20 pure-Go modules (no shell-outs, gokrazy-safe): version, doctor, host, platform, config (sanitized), crashes, disk, interfaces, routes, neighbors, env, sysctl, runtime, dmesg, sockets, kernel modules, conntrack, file descriptors, DNS, firewall. `--module`/`--exclude`/`--since`/`--sensitive`/`--reason`/`--json`. Archive: `ze-support-<hostname>-<timestamp>.tar.gz`. |
| Debug flags | Granular debug with toggle semantics, per-module flag/direction/scope filtering, named profiles (`set debug profile name <name>`, `show debug profile`, `delete debug profile name <name>`). Stored in `debug.zefs`. `show debug` queries live daemon state. Hierarchical prefixes (`set debug module bgp` covers `bgp.*`). `ze pipe` applies the pipe operators to stdin without a running daemon. |
| Audit trail | Structured local audit log for config commit/discard, daemon reload, and failed authentication across SSH, web, REST, gRPC, MCP, CLI, system. `show audit` filters by action, actor, surface, time, count. Disk-backed JSON-lines (file configs) or memory-only (stdin configs). Each daemon command declares its audit action at registration, including `data-key-change` and `data-config-import`, and credential values are redacted. See [Audit](audit). |
| Health registry | `show health` and `/health` HTTP endpoint. Per-component status (bgp, fib, firewall, iface, plugins, vpp, ipsec, pki, l2tp). HTTP 503 when any component is down. |
| Crash capture | Automatic stderr redirect captures panic stack traces. Forwarded to syslog and persisted to crash files with ring buffer context. On the appliance a kernel panic is captured through pstore/ramoops. CLI: `show crashes`, `show crashes \| latest`. |
| Config schema stamp | Schema version stamp in config files with downgrade recovery. |
| Build-time feature gates | Thirty-seven subsystems compile out via `ze_<feature>` build tags: the BGP engine (`ze_bgp`) and BMP/MRT, every routing protocol (OSPF, IS-IS, LDP, RSVP-TE, BFD, VRRP, MPLS), the BNG (`ze_l2tp`), IPsec (`ze_ike`), RADIUS, TACACS+, VPP, every management and API surface (SSH, web, looking glass, gNMI, MCP, REST, gRPC, telemetry), and the service plugins (DHCP, NTP, AS112, GeoDNS, PXE, flow export, traffic usage, anomaly, DDoS, CoS, CoPP, policy routing, containers, the SSH AI assistant, ExaBGP bridge). Declared once in `feature-gates.txt`; a config selecting a compiled-out subsystem is rejected as unknown. See [Building](building#feature-gates). |
| Startup resilience | Unreachable external services (NTP, RADIUS CoA, managed hub) never block boot or a config commit; a missing physical interface is skipped, not fatal. |
| Config graph | `ze config graph` for config dependency analysis. |
| Gokrazy appliance | TLS cert caching, management proxy, zefs bootstrap, kmsg logging, DHCP-auto discovery. Appliance builder with init, build, push, config-push, export/import. ISO installation and image update proven on amd64 under KVM and arm64 under HVF. See [Appliance](appliance). |
| Docker | Two images: `ze:latest`, a static binary on a scratch base (119 MB), built by `docker build -f deploy/docker/Dockerfile`, and `netlab/ze:latest`, an Alpine image with `tini` and `iproute2` (137 MB) for netlab and containerlab, built by `docker build -f deploy/docker/Dockerfile.lab`. Compose support. See [netlab](netlab). |
| Packaging and local install | Versioned install layout (`<prefix>/bin/ze` POSIX launcher + `<prefix>/lib/ze/<release>/ze`, `ZE_VERSION` selector, `ze show version list`, `ze install release <tarball>`, `ze uninstall version <release>`, `ze uninstall all`, `ze install systemd` with `TimeoutStopSec=90` and `KillMode=mixed`). Distribution `.deb` and signed `.rpm` packages bootstrap `/etc/ze` via `ze init --automatic` (locked `ze:ze` account, loopback `127.0.0.1:2222`, hashed CSPRNG `admin` password), ship `sysusers.d`, `tmpfiles.d`, RPM presets, bash/zsh/fish completions, and crash-safe `/var/lib/ze-package/transaction.json` upgrades/downgrades. `./le build release` builds deterministic tarballs, `.deb`, signed `.rpm`, Homebrew formula, SPDX 2.3 binary SBOMs, `release-manifest.json`, and `SHA256SUMS`. See [Install](install). |
| Zero-touch provisioning | `ze install remote`: PXE-based bare-metal provisioning. Forks `ze -` to run DHCP+PXE (options 43/60/66/67/93, BIOS/UEFI bootfile), TFTP (RFC 1350), and HTTP image server (Range). A pure-Go PID-1 installer initrd (a single static binary, no busybox shell) PXE-boots, downloads the gokrazy image over HTTP, writes the first non-removable disk, injects zefs onto partition 4, reboots. Boot-NIC pinning, DHCP recovery, MAC-pinned recovery, and an admin-password-gated rescue shell. Bootstrap mode: zefs-but-no-config boots DHCP client on every ethernet NIC plus SSH. |
| Config management interfaces | gNMI server (`environment { gnmi {} }`, default port 9339, env-gated) for YANG-modeled config via Capabilities/Get/Set/Subscribe. See [gNMI](gnmi). |
| ZeFS integrity | Per-record CRC32c checksums, in-place writes, `ze data check`/`ze data repair` CLI, `show data check` and `request data repair <path>` through the daemon. A key removed while the check runs is reported as `removed-during-check`. Config history is content-addressed and verified on read. See [Backup and restore](backup-and-restore#through-the-daemon). |
| Backup and restore | `ze data backup <file>` and `ze data restore <file> config \| full` offline; live `request data backup <path>` and `request data restore <path>` (`config` or `full`) on a running daemon; a hub restores a managed client's config. `ze init --from <path\|URL> [--sha256 <hex>]` seeds a store. `ze config edit/show/diff/set/list --backup <artifact>` and Web UI `/backups/` edit a backup offline. `ze data rm/write/import` and `ze config import` work beside a running daemon through `delete data key`, `update data key` and `update data config`. See [Backup and restore](backup-and-restore#changing-the-store-on-a-running-router). |
| Fleet management (Experimental / post-release) | Centralized TLS configuration distribution, hash-chain drift detection, device registry, hardware inventory, health, dual-resolution metric history, and fleet alarms (`show fleet alarm [\| first <N>]`, `show fleet device \| limit name <name>`). Post-release and not supported in the first release; the fleet web UI (`ze_fleet_ui`) is opt-in and built by default only in `zem` and `zem-demo` (omitted from default `ze` builds). See [Fleet](fleet). |
| Containers | Ze runs OCI containers itself (`ze_container`, in the default builds; Linux, root and cgroup v2). `container instance <name>` with networks, published ports, volumes, mandatory resource limits and report-only health checks. `create container image reference <reference>` fetches an image, `show container list` reports the state, `request container restart name <name>` restarts one, and `request container shell name <name>` opens a shell inside it. No maturity level is declared yet. See [Containers](containers) and [Container shell](container-shell). |
| Remote credentials | Per-service SSH credential storage in ZeFS. `ze remote` CLI for remote operations. |

## Observability

| Feature | Where |
|---|---|
| Prometheus metrics | `telemetry { prometheus { ... } }`. Peer state, message counters, prefix counters, forward-pool utilisation, connection timing histograms, plugin health. Basic auth support. |
| Runtime metrics | Go runtime and process collectors (`go_*`, `process_*`) on the Prometheus endpoint, plus AS_PATH-loop-reject and ASPA-validation-outcome counters. |
| DDoS and anomaly | `show ddos \| status`, `show ddos \| incidents`, `show ddos local`, `show anomaly detect`, `show anomaly shape`, `show traffic feature`, `show traffic usage`. Incident confidence scoring and the neutral traffic-feature facts layer both families read. |
| Host metrics | `ze_host_*` namespace: memory, CPU, ECC, NIC speed/carrier, thermal, storage. |
| OS metrics | Netdata-compatible collectors: CPU, memory, network, disk, conntrack, IPv6, softirqs, sockstat6. |
| Flow export | sFlow v5, NetFlow v9 (RFC 3954), IPFIX (RFC 7011) over UDP. tc/psample packet sampling with modular `sample_pool`, `CLOCK_BOOTTIME` timestamps, conntrack per-flow records, bounded `recent-flow-ring` queried by `show flow recent`, optional BGP next-hop enrichment. Per-collector `source-address` and `max-datagram-size` (default 464). `show flow export \| limit name <collector>`, `ze_flowexport_*` metrics. See [Flow Export](flow-export). |
| Traffic usage | eBPF TCX IPv4 and IPv6 per-(port, protocol) and opt-in per-IP byte accounting (`show traffic usage`, Prometheus metrics). See [Traffic Usage](traffic-usage). |
| Structured logging | JSON output, hierarchical per-subsystem levels, runtime-configurable. Slog ring buffer query. |
| Live event stream | `ze cli monitor event`, pipeable to `\| json`. |
| Live peer dashboard | `ze cli monitor bgp`. Auto-refreshing once a second, sortable. |
| Operational report bus | `ze show warnings`, `ze show errors`. Cross-subsystem state and event surface, login banner reads the same source. An event may carry a `fix`, and `show doctor` lists recent errors and active warnings as `doctor-recent-events` rows. See [Operational reports](operational-reports). |
| Core diagnostics | 11 built-in diagnostic commands replacing ss, dmesg, lsof, dig, nc, traceroute, mtr, ping, tcpdump, pprof on gokrazy appliances. Internal ICMP engine for ping and traceroute (no OS shell-out). `show system sockets`, `show system kernel-log`, `show system goroutines`, `show tcp-check`, `show traceroute`, `show system file-descriptors`, `show system profile` (`cpu`, `heap`, `mutex`, `block`, `\| summary`), `show system memory`, `show capture interface` (AF_PACKET live capture with BPF filters). |
| AI Diagnostics (phases 1 to 5) | Single-call `show system diagnostics` and MCP `ze://diagnostics`, Go flight recorder (`show system trace`, `request system trace snapshot`), cross-process `\| limit plugin <name>` on 5 diagnostic commands (`show system goroutines`, `show system profile`, `show runtime memory`, `show system memory`, `show log recent`), `show system watchdog`, `show system reload \| history`, `\| limit operation <id>` correlation, `show system drift` (`doctor-dataplane-drift`), `show firewall trace`, `show system bad-packets`, and 10 live `supportreg` archive modules alongside 20 static modules. |
| Host resource trends | Daemon-resident trend monitor (`show host trend`, `kernel-memory` rule) warning on sustained unreclaimable kernel memory growth before exhaustion. |
| Live monitoring | `monitor ping` (continuous ICMP with live stats), `monitor traceroute` (mtr-style continuous trace with `\| log \| origin` and `\| log \| resolve` enrichment), `monitor system netlink` (kernel route/link/address change stream), `monitor interface rate` (per-interface rate tracking). |
| DNS diagnostics | `show dns lookup` (resolution), `show dns cache list` (with `\| statistics`), `show dns cache record \| limit name <name>` (cache inspection), `clear dns cache all`, `clear dns cache stats`, `clear dns cache record <hostname> [type <type>]` (selective delete and flush; the bare form is refused). |
| Runtime diagnostics | FSM history rings, capture rings (BGP, L2TP, BFD), VPP trace, pcap export. RPF lookup (LPM on Loc-RIB for multicast PIM-SM upstream next-hop resolution). |
| Component health | `/health` endpoint, per-component status registry (bgp, fib, firewall, iface, plugins, vpp, ipsec, pki, l2tp). |
| MRT recording | Daemon-side MRT recording (RFC 6396) with three independent streams (updates, all messages, periodic TABLE_DUMP_V2 RIB snapshots). YANG config, per-peer and direction filtering, extended timestamps (BGP4MP_ET), add-path aware, on-demand CLI dump via `request mrt dump-rib`, strftime file rotation, async non-blocking writes. See [MRT Analysis](mrt-analysis). |
| MRT analysis | Development tool `./le mrt` (the standalone `ze-analyze` program is gone). Downloads from RIPE RIS and RouteViews, runs density, attribute, community, and AS_PATH suffix sharing analyses. Additional commands: show, routes, inject, replay, convert (pcap/json), export (BMP), record (BMP-to-MRT), serve (MRT-to-BGP), statistics, filter (peer/ASN/prefix/AS-path regex/community regex). HTTP URLs accepted as input. |
| Chaos MRT recording | `--mrt-file` flag on `./le chaos run` produces standard BGP4MP MRT records from chaos peer events. |
| Benchmarking | `./le perf` cross-implementation latency benchmark (the `ze-perf` program is gone). OpenBGPd added as 8th DUT. |

## Chaos testing

| Feature | Detail |
|---|---|
| In-daemon chaos | `--chaos-seed` and `--chaos-rate` flags inject faults at runtime. Deterministic with a fixed seed. |
| Orchestrator and VOPR swarm fuzzing | `./le chaos run` runs mock peers, validates protocol properties, and records runs to NDJSON. `./le chaos fuzz` runs multi-seed parallel VOPR swarm sweeps with shrinking and determinism checking. |
| Dashboard | Live HTMX web dashboard with peer table, property badges, and interactive controls. |
| Event logs | Record, replay, and shrink failing runs. |
| Properties | Convergence deadline, route consistency, no duplicate routes, hold timer enforcement, message ordering. Per-family convergence. |
| Action types | 6 parameterized chaos action types (v2): configurable fault injection with per-action parameters. |
| MCP server | MCP integration for AI-driven chaos testing. Watchdog consumer. |

## Developer surfaces

| Feature | Detail |
|---|---|
| Self-describing | `ze help ai`, `ze help command` (self-documenting command catalog, also with `'\|' json`), `ze schema list`, `ze env list`, `show plugin list`. Unified verb-first grammar for all commands. Backend-aware completion filtering. `ze help ai '\|' json` for structured output. `ze pipe` applies the pipe operators to stdin without a running daemon. `ze validate` post-verify config check. |
| Build and check tooling | `make` and the `scripts/` tree are deleted. `./le` replaces them, as a build personality of `cmd/ze` behind the `ze_le` build tag. Terminal demos record as asciicasts; VHS is dropped. |
| Plugin SDK | Go SDK for in-tree plugins, line-protocol SDK for external plugins in any language. Compiled-in plugin runners stay strictly inert until Stage 1 succeeds (with ownership-guarded defers). On plugin exit without a successor, Ze cleanly retires its slot, commands, address families, pipe aliases, and answer shapes (`doctor-plugin-stopped`) while retaining fail-closed per-peer OPEN policy (e.g. `bgp-role`) until restart or removal; config reloads restart down plugins in dependency order. External plugins can declare command failures at Stage 1. A plugin raises and clears report-bus issues with their fix (`RaiseIssue`, `ClearIssue`), reads its `InstanceName()`, reports a `StartupError`, and declares `runtime`-phase doctor checks. `request plugin restart <name>` restarts one plugin without restarting ze. See [Plugin development](plugin-development#restarting-a-plugin). |
| ExaBGP migration | `ze exabgp migrate` tracks every consumed node in a runtime refusal ledger (refusing untranslated settings with path, reason, and fix), merges inherited `capability`/`family`/`nexthop` blocks, emits explicit `--family` flags, and writes `rib { to disable; from enable; }` and `on-exit` controls so migrated scripts bypass `bgp-rib` and keep routes on exit cleanly. `ze exabgp plugin` translates API 4 `show neighbor` and API 6 `peer [<selector>] show` with per-peer bus authorization and supports RFC 9774 Section 3 operator-transition `AS_SET` origination for verified endpoints. |
| `ze bgp decode` / `ze bgp encode` | Offline BGP message codec. |
| Fuzz testing | Every external-input parser has a fuzz harness. |
| Interop testing | 30+ Docker-based scenarios against FRR, BIRD, GoBGP, OpenBGPD, FreeRtr, and Rust implementations. |
| Periodic checks | The checks that are in neither `./le verify current` nor a nightly workflow each run as their own command: `./le repository check`, `./le ste check`, `./le consistency`, `./le spec status`, `./le journal report`, `./le setup check`. Each is a gate (a non-zero exit) or a note (a report only). |
| Preview bundles | `./le build preview run` and `./le build preview check` prepare and verify a private preview of one source tree. See [Building](building#preview-bundles). |
| Tracked-build gate | `./le repository tracked-build check` compiles the tree git holds over six build-tag flavors, catching a commit that lands a consumer while its producer stays uncommitted. |

## Testing surface

| Kind | Count or scope |
|---|---|
| Unit tests | 18,000+ test functions. |
| Functional tests | 700+ .ci files. Config parsing, wire encoding, plugin behaviour. Per-step trace output, unified parallel scheduling. |
| Fuzz harnesses | 121 fuzz targets. Every external-input parser. |
| Chaos scenarios | Configurable, deterministic, with event-log replay and shrinking. MRT recording output. |
| Interop suite | Docker scenarios against FRR, BIRD, GoBGP, OpenBGPD, FreeRtr, and Rust implementations. |
| Mutation testing | gomu integration for multi-package mutation testing. |
| RFC requirement gate | `./le rfc check` (part of `./le verify current`). Every summary under `standards/rfc/short/` is enrolled, and the generated [RFC status](https://ze-software.net/release/master/quality/rfc-compliance/) page publishes each one's proof as `N of M MUST proven`: a requirement counts as proven only when a recorded break of the producing code (`standards/rfc/discrimination/<stem>.json`, written by `./le rfc record`) still turns its tagged test red. Seven ratchets stop coverage, evidence, extraction sign-off, or public disclosure moving backwards. `ai/RFC-REQUIREMENTS.md` is the generated requirement-to-test ledger and backlog; `/ze-rfc-audit` checks the tests enforce the letter and spirit. See [RFC Implementation](rfc-implementation). |
| QEMU integration | Full test suite in a single QEMU Linux VM with host-compiled binaries. |

## DDoS mitigation

Automatic volumetric DDoS detection and surgical mitigation. See [DDoS Mitigation](ddos).

| Feature | Detail |
|---|---|
| Detection triggers | Per-source packet-rate (PPS) and bandwidth (BPS) p99 baselines. The BPS trigger catches low-packet, high-volume amplification (NTP, memcached, CLDAP). |
| Baseline persistence | Baselines are saved and restored across restarts, so a reconfigure does not re-warm from scratch. |
| Incident confidence | Each incident carries a 0-100 confidence score, shown in `show ddos \| incidents`. |
| Characterization | Attack-family classification from live traffic stats, with an on-demand conntrack dump on detect (appliance nf_conntrack init). |
| Direction-aware mitigation | Box-local victims dropped at INPUT, transit victims dropped at FORWARD or blackholed upstream via FlowSpec. |
| Traffic policy | One allow/deny policy (default-action plus prefix-keyed rules, longest-prefix match, per-rule source/destination match and detection/mitigation scope) replaces per-responder allowlists. |
| FlowSpec origination | Wired end to end with `send bgp <selector> flowspec`. |
| Mitigation lifetime | The leak probe runs off the detector's attack-ongoing bandwidth, and `max-mitigation-duration` force-withdraws a FlowSpec announce (checked once a second, `0` = no cap). `ddos-local` has its own `max-mitigation-duration` for local drops. A characterized exemption, or a victim that reclassifies from remote to local, withdraws the upstream rule. |
| Withdraw on exit | `ddos-flowspec` records each rule it announces and withdraws it when the daemon removes the plugin. A recorded rule no running responder holds is reported as `doctor-ddos-flowspec-orphan-announcement`, with the fix. |
| Blind detector | A detector that sees no traffic on its rate feed is reported as `doctor-ddos-detect-blind`; an external `ddos-detect` never receives the feed and fails startup. Detection reads the trafficstat rate feed; the interface counter-poll feed is gone. Severity is graded once, at trigger. |
| Flowtriq reporting | Incident export to a Flowtriq collector. |
| Control-plane protection | GTSM / TTL-security (RFC 5082), including the related-ICMP TTL rule (Sections 3 and 6.1), CoPP policing on TCP/179, egress CS6 scheduling. |
| Plugins | `ddos-detect-flow-source`, `ddos-observe`, `ddos-local`, `ddos-flowspec`, `ddos-flowtriq`, `copp-input-chain`. |

## Anomaly detection

Behavioral anomaly detection, a separate domain from volumetric DDoS. See [Anomaly Detection](anomaly).

| Feature | Detail |
|---|---|
| Detector | Report-only per-source pattern-of-life: fan-out, out/in ratio, destination-port entropy, new-peer and rare-port activity, coarse beaconing. `show anomaly detect`. |
| Scoring | Self-deviation plus cohort rarity, correlated into a single incident with a confirm/clear lifecycle. |
| Poisoning guards | Freeze-learn (a sustained attack cannot train the baseline) and no first-sight false positive for a never-seen source. |
| Responder | Shadow-first per-source firewall rate-limits with per-entity arming, timed auto-revert, a blast-radius cap, a kill switch, and an allowlist. `show anomaly shape`. |
| Facts layer | The neutral traffic-feature facts layer that both DDoS and anomaly read, surfaced via `show traffic feature`. |
| Incident store | The incident lifecycle store behind `show anomaly observe`, kept by the `anomaly-observe` plugin. Configured under `anomaly { observe { incident-ring-size 1000; stale-incident-timeout 3600; } }`. |
| Plugins | `anomaly-detect`, `anomaly-observe`, `anomaly-shape`. |
| Doctor checks | `anomaly-detect-feature-source` and `anomaly-shape-firewall`, registered by the detector and the responder. |

## DNS

Authoritative DNS services and resolver validation. See [DNS](dns) and [AS112 DNS](as112).

| Feature | Detail |
|---|---|
| AS112 anycast | RFC 7534/7535 sink for misdirected reverse-DNS (RFC 1918, link-local) and the EMPTY.AS112.ARPA DNAME zone. Watchdog-gated BGP origination of the covering prefixes with an operator-chosen origin AS (default 112). FRR and BIRD interop tested. |
| GeoDNS | Authoritative per-source-IP DNS server on the shared DNS harness. |
| Encrypted transports | DoT (RFC 7858) and DoH (RFC 8484) listeners for AS112 and GeoDNS, sharing the same authoritative answer policy as cleartext. |
| Authoritative answer policy | One harness for `as112` and `geodns`: REFUSED with AA clear outside every served zone, NXDOMAIN inside a zone that does not own the name, NOERROR with the zone SOA for a type it holds no record of (RFC 2308 Section 3), NOTIMP for a non-query opcode, and a UDP reply bounded to 512 octets or the OPT-advertised buffer (RFC 6891 Section 6.2.3) with TC set. See [DNS](dns). |
| DNSSEC validation | Stub-resolver DNSSEC modes (off, permissive, strict): strict fails closed on a broken chain, permissive fails open. `ze resolve dns --dnssec permissive\|strict`. |
| LAN DNS resolver | `service { dns-resolver }`: a caching forwarder for the LAN clients its `allow-from` and `deny-from` lists admit, with answer and negative caches, failover across upstreams chosen by `forward dns-source` (configured servers, then learned resolvers), and work limits. `show dns resolver`, `clear dns resolver cache all`. No recursion from the root and no DNSSEC validation. |
| Learned resolvers | `show system dns` answers the resolver records Ze learned and each `dns-source` consumer's selection (DHCP server, L2TP pool, LAN resolver). |
| Plugins | `as112`, `geodns`, `dnsresolver`. |

## Declared features

Every feature declared under [`features/`](https://github.com/ze-software/ze/tree/main/features) in the source tree, grouped by kind. The declarations render the [feature list](https://ze-software.net/features/), which holds the full description of each one. Status values come from each feature's declaration: **Supported** means every completion criterion its kind requires holds, including a current recorded green run of each real-path test and each counted interop scenario; **Experimental** means implemented and reachable through its real entry point, without the evidence Supported requires; **Stub-backed** means implemented, with the evidence for its external dependency coming only from a stub harness; **(partial)** means the named scope gaps are not implemented or not proven.

### Protocols

| Feature | Status | What it is |
|---|---|---|
| AIGP (RFC 7311) | Experimental (partial) | Accumulated IGP Metric path attribute. |
| [AS112 Anycast DNS](https://github.com/ze-software/ze/blob/main/docs/guide/as112.md) | Experimental (partial) | Authoritative sink for misdirected RFC 1918 / link-local reverse-DNS queries (RFC 7534) and the EMPTY.AS112.ARPA DNAME-redirection zone (RFC 7535). |
| Authoritative DNS Answer Policy | Experimental | One harness serves `as112` and `geodns`, so both answer a malformed or out-of-scope query the same way. |
| BFD Liveness Detection | Experimental (partial) | RFC 5880 Bidirectional Forwarding Detection plugin. |
| [BGP Protocol](https://github.com/ze-software/ze/blob/main/docs/features/bgp-protocol.md) | Experimental (partial) | 23 address families, 14 capabilities, 15 path attributes. |
| BMP Delivery (RFC 7854) | Experimental (partial) | Each collector session owns a bounded FIFO transmit queue, drained by its own goroutine off the producer's, so a slow collector never blocks the BGP path. |
| DHCP Server Named Ranges | Experimental (partial) | Multiple named address ranges per subnet for segmented allocation. |
| DHCP Server Shared Segment | Experimental (partial) | Several IPv4 subnets served on one LAN segment. |
| [DNS Resolver](https://github.com/ze-software/ze/blob/main/docs/features/dns-resolver.md) | Experimental | Built-in cached DNS resolver for all components. |
| Egress attribute conformance (RFC 4271 Section 5) | Experimental | Each rule is enforced at one site and applies on every rail that writes an UPDATE (announce, forward, route server). |
| [Flow Export](https://github.com/ze-software/ze/blob/main/docs/guide/flow-export.md) | Experimental (partial) | Interface counter and per-flow record export over UDP via sFlow v5, NetFlow v9 (RFC 3954), and IPFIX (RFC 7011). |
| [GeoDNS](https://github.com/ze-software/ze/blob/main/docs/guide/as112.md) | Experimental (partial) | Authoritative DNS server that selects the answer from the client's source IP, taken from the EDNS0 client-subnet option (RFC 7871) or the connecting address. |
| gNMI | Experimental | Industry-standard gRPC Network Management Interface for YANG-modeled config. |
| IKEv2 Engine | Experimental (partial) | Full IKE FSM for both **initiator and responder** roles (`connection-type initiate`/`respond`): IKE_SA_INIT, IKE_AUTH, CREATE_CHILD_SA, INFORMATIONAL exchanges. |
| IPsec EAP Authentication | Experimental (partial) | EAP-MSCHAPv2 (type 26), EAP-TLS (type 13) and EAP MD5-Challenge (type 4) authentication for road warrior VPN clients inside IKEv2 IKE_AUTH exchange. |
| [IPsec MOBIKE](https://github.com/ze-software/ze/blob/main/docs/guide/ipsec.md#mobike-endpoint-movement) | Experimental (partial) | RFC 4555 MOBIKE for IPv4 tunnel-mode peers, as initiator or responder: address updates, UDP 4500 source selection, COOKIE2 return-routability checks, NO_NATS_ALLOWED under the per-peer `nat-traversal` policy, and live XFRM state migration that keeps the sequence number and replay window. |
| IPsec NAT Traversal | Experimental (partial) | NAT detection via SHA-1 hash notify payloads in IKE_SA_INIT (RFC 7296 Section 2.23). |
| [IPv6 Router Advertisements](https://github.com/ze-software/ze/blob/main/docs/features/interfaces.md#ipv6-router-advertisements) | Experimental | Ze sends IPv6 Router Advertisements on a LAN interface unit (RFC 4861). |
| IS-IS | Experimental (partial) | Native IS-IS link-state IGP (ISO/IEC 10589, RFC 1195/5305/5301/5303/5308) running directly over Layer 2. |
| IXP Route Server Dynamic Peers | Experimental (partial) | Route server (`bgp-rs`) supports dynamic peers for IXP deployments. |
| [L2TPv2 BNG](https://github.com/ze-software/ze/blob/main/docs/guide/l2tp.md) | Experimental (partial) | New-session PPP policy includes `mru` (68..1500, default 1500) and the ordered `authentication/allow` set. |
| [LAN DNS Resolver](https://github.com/ze-software/ze/blob/main/docs/guide/dns-resolver.md) | Experimental (partial) | Caching LAN DNS resolver (`service dns-resolver`) for the hosts behind Ze. |
| [MCP Integration](https://github.com/ze-software/ze/blob/main/docs/features/mcp-integration.md) | Experimental (partial) | AI-assisted BGP operations through Model Context Protocol. |
| MPLS / LDP / RSVP-TE | Experimental (partial) | Kernel MPLS forwarding. |
| [OSPF](https://github.com/ze-software/ze/blob/main/docs/guide/ospf.md) | Experimental (partial) | Native OSPF engine with one `ospf` config root for OSPFv2 IPv4 and OSPFv3 IPv6 (`address-family ipv6`). |
| Path Identifier regeneration (RFC 7911) | Experimental | Ze generates its own Path Identifier for every route it re-advertises rather than relaying the one the source chose. |
| PATHS-LIMIT (draft-abraitis-idr-addpath-paths-limit-04) | Experimental | Receiver-requested ADD-PATH limit per family and prefix. |
| [PPPoE Access](https://github.com/ze-software/ze/blob/main/docs/guide/pppoe.md) | Experimental (partial) | RFC 2516 PPPoE access concentrator. |
| [RADIUS admin AAA](https://github.com/ze-software/ze/blob/main/docs/guide/radius.md) | Experimental (partial) | RFC 2865 RADIUS authentication for operator/admin login (SSH, web, and gNMI and the Looking Glass in `auth-mode user`; MCP does not use it), distinct from the L2TP subscriber RADIUS path. |
| RFC 1997 well-known community suppression | Experimental | NO_EXPORT, NO_ADVERTISE and NO_EXPORT_SUBCONFED are honored on egress automatically, on both forward rails, with no configuration and no switch. |
| RFC 7999 BLACKHOLE | Experimental (partial) | Per-session honoring of the BLACKHOLE community, off by default. |
| RFC 9774 AS_SET and AS_CONFED_SET deprecation | Experimental | Ze neither accepts nor advertises an AS_SET or AS_CONFED_SET, with no configuration and no switch. |
| RPKI ASPA Policy Enforcement | Stub-backed | ASPA path verification (draft-ietf-sidrops-aspa-verification-28) with configurable policy enforcement: `rpki/aspa/action/invalid` supports `reject`, `log-only`, `accept`. |
| RPKI Per-Peer Action | Experimental (partial) | Origin (`invalid`/`not-found`) and ASPA (`invalid`/`unknown`) validation actions are settable globally and per-peer/per-group (`peer > group > global`, resolved per leaf), while cache servers and ASPA enable stay global. |
| [TACACS+ AAA](https://github.com/ze-software/ze/blob/main/docs/guide/tacacs.md) | Experimental (partial) | RFC 8907 TACACS+ client for SSH and web login, and for gNMI and the Looking Glass in `auth-mode user`. |
| Typed-family NLRI discard (RFC 7606 Section 5.4) | Experimental (partial) | Answered per family by the plugin that owns it, because Section 5.4 leaves the ruling to the family's own document. |
| [VRRP](https://github.com/ze-software/ze/blob/main/docs/guide/vrrp.md) | Experimental (partial) | First-hop redundancy on interface units: RFC 9568 VRRPv3 for IPv4 and IPv6 (the default) with RFC 3768 VRRPv2 available per group via `version 2` (IPv4 only). |

### Daemon services

| Feature | Status | What it is |
|---|---|---|
| [AI-First Design](https://github.com/ze-software/ze/blob/main/docs/features/ai-first.md) | Experimental | The installed binary describes itself to an AI assistant: `ze help ai` prints the reference, and `ze create agent skill` sets an assistant up to use it. MCP is the transport to a running daemon. |
| [API Commands](https://github.com/ze-software/ze/blob/main/docs/features/api-commands.md) | Experimental | Peer management, route updates, RIB operations, event subscription. |
| [Appliance Host Name](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md) | Experimental | On the appliance build, Ze sets the kernel host name (what `uname -n`, syslog and the shell prompt show) from `system host` at start and on every reload that changes it, so each appliance carries its own name rather than the image's build-time `ze`. |
| Archive Pruning | Experimental | `commit-revisions` (0 to 1000, default 0) caps the config archive files kept at each `file://` archive location, pruning the oldest after each archive write; 0 keeps every file, and an HTTP archive is never pruned. |
| ASN to Regional Internet Registry | Experimental | `ze resolve rir <asn>` and `show resolve rir <asn>` answer which registry holds an AS number, and that registry's whois host. |
| Autonomous Anomaly Response | Experimental | Shadow-first responder (`anomaly/shape`) that subscribes to `anomaly-detect` incidents and installs a surgical per-SOURCE firewall action (rate-limit via `firewall.MatchSourceAddress`+`Limit`, drop fallback). |
| Backend-Aware CLI Completion | Experimental | CLI auto-completion filters options based on the active backend. |
| [Backup and restore](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md#ze-data) | Experimental | `ze data backup <file> [spare <n>]` copies every key of the live store to one new 0600 blob artifact under the write lock, so a commit is in the backup whole or not at all. |
| Behavioral Anomaly Detection | Experimental | Darktrace-style SECURITY anomaly detector (report-only), a domain separate from volumetric DDoS. Consumes the neutral `trafficfeature` signals and learns each entity's own pattern-of-life via a per-(entity,feature) EWMA baseline (`internal/core/stats`), ... |
| [CLI Commands](https://github.com/ze-software/ze/blob/main/docs/features/cli-commands.md) | Experimental (partial) | Protocol tools, config management, schema discovery, daemon control, AS topology graph, policy dry-run testing (`show policy test`), uniform keyed display narrowing (`\| limit <key> <val>`), and declared command failures. |
| CLI Default Output Format | Experimental | Configurable default output format via `environment { cli { format { default text; } } }`. |
| CLI Session Transcript | Experimental | Transcript recording of `ze cli` and `ze config edit` sessions to `$XDG_DATA_HOME/ze/transcripts/`, written by the process that runs the session's model: the daemon for a session on a stored configuration, the client for `ze cli -c`. |
| Commit-Time Backend Capability Check | Experimental | YANG nodes that correspond to backend-specific features carry a `ze:backend "<names>"` annotation. |
| Config Dependency Graph | Experimental | `ze config graph` visualizes config dependency relationships. |
| Config Schema Stamp | Experimental | Config files carry a schema version stamp. |
| [Configuration Reload](https://github.com/ze-software/ze/blob/main/docs/features/config-reload.md) | Experimental (partial) | Live reload via SIGHUP with automatic reconciliation. |
| [Configuration](https://github.com/ze-software/ze/blob/main/docs/features/configuration.md) | Experimental (partial) | YANG-modeled config with prefix limits, update groups, session resilience, duplicate list-key rejection, side-effect-free in-process plugin verifiers for static/API/CLI validation, and transactional commits using active/candidate/rollback pointers. |
| Connected Routes | Experimental | Redistribute directly connected interface prefixes into BGP via `redistribute { destination bgp { import connected; } }`. |
| Connection Tracking Management | Experimental | Declarative conntrack configuration under `system { conntrack {} }`. |
| [Containers](containers) | Future | Confined, supervised OCI container runtime behind `ze_container`. The declaration gives it no maturity level yet, and the runtime ships in the default builds, for Linux only. |
| Control-Plane Policing (CoPP) | Experimental | Rate-limit new TCP connections to the BGP listen port (TCP/179) to protect against connection-flood DDoS. Generates an nft input-hook chain via the firewall registry: established/related sessions pass at full rate, operator-supplied trusted-source prefixes bypass the limit, new connections are rate-limited. |
| Core Diagnostics | Experimental | Built-in diagnostic commands replacing ss, dmesg, lsof, dig, nc, traceroute, mtr, ping, tcpdump, and pprof on gokrazy appliances. |
| Crash Capture | Experimental | Automatic stderr redirect captures panic stack traces from any goroutine. |
| Custom Value Validators at Startup and Reload | Experimental | A YANG leaf can name a custom validator with `ze:validate`, and the named function runs on the same walk the offline `ze config validate` uses, so the offline check and the daemon cannot disagree about the same bytes. |
| Daemon Drain Before Stop | Experimental (partial) | Opt-in daemon-wide pre-stop routing drain across BGP (RFC 8326), OSPF/OSPFv3 (RFC 6987, RFC 3623/5187 restart GR), and IS-IS (RFC 3787), bounded by a 60 s ceiling with second-signal abort and systemd `TimeoutStopSec=90` / `KillMode=mixed`. |
| [Deactivate / Activate](https://github.com/ze-software/ze/blob/main/docs/guide/config-deactivate.md) | Experimental | Junos-style `inactive:` prefix on any node (leaf, container, list entry, leaf-list value); kept in file, skipped at apply. |
| Don't Fragment probes | Experimental | `show ping`, `resolve ping`, `show traceroute` and `resolve traceroute` take `do-not-fragment honor-cache` or `do-not-fragment bypass-cache`. |
| Dynamic peer groups | Experimental | A group whose `connection/remote/ip` is `dynamic` accepts a session from any address inside its `range` list and opens its own listening socket, so a configuration naming no static peer still accepts members. |
| [Environment Variables](https://github.com/ze-software/ze/blob/main/docs/guide/environment-variables.md) | Experimental | Ze-native env surface: `ze.user`, `ze.pid.file`, `ze.pprof`, `ze.bgp.openwait`, `ze.bgp.announce.delay`, `ze.cli.format`; ExaBGP-compat env keys retired 2026-04. |
| [ExaBGP Compatibility](https://github.com/ze-software/ze/blob/main/docs/features/exabgp-compatibility.md) | Experimental | Automatic config migration (`ze exabgp migrate` with runtime refusal ledger) and external wrapper (`ze exabgp plugin` with `show neighbor`/`peer show`, `rib { to/from }`, and `on-exit`). |
| [FIB Dummy Backend](fib-dummy) | Experimental | In-memory non-forwarding FIB backend (`fib { dummy { } }`) that counts installs/replaces/removals and refuses MPLS label batches. |
| [Firewall](https://github.com/ze-software/ze/blob/main/docs/guide/firewall.md) | Experimental | Packet filter and NAT via the `kernel` (nftables) backend on Linux. |
| [Fleet Management](https://github.com/ze-software/ze/blob/main/docs/features/fleet-management.md) | Experimental | Post-release centralized config distribution over TLS, device registry, metric history, and fleet alarms. |
| FlowSpec-to-Firewall Bridge | Experimental (partial) | `flowspec-firewall` plugin converts BGP FlowSpec rules into nftables entries in a dedicated `ze_flowspec` table. |
| Graceful Listener Migration | Experimental | Hot reload of listener endpoints (web, LG, REST, gRPC, MCP, SSH). |
| Granular Debug | Experimental | Verb-first debug (set/delete/show/clear, matching VyOS syslog-level config) with per-module flag/direction/scope filtering and named profiles. |
| Health Registry | Experimental (partial) | Aggregated component health via `show health` and `/health` HTTP endpoint (503 when any component is down). |
| Host Inventory | Experimental | Structured hardware inventory for ISP fleet monitoring. |
| Host Resource Trends | Experimental (partial) | Daemon-resident trend monitor (`show host trend`, `kernel-memory` rule) warning before resource exhaustion. |
| Interactive Launcher | Experimental | Running `ze` with no arguments in a terminal shows a BubbleTea menu of all commands grouped by section, with type-ahead filtering, scrolling, and drill-down into YANG verb sub-commands. |
| [Interfaces](https://github.com/ze-software/ze/blob/main/docs/features/interfaces.md) | Experimental | The PPPoE client answers access-network LCP renegotiation on the existing session. |
| IPsec CLI and Diagnostics | Experimental (partial) | `show vpn ipsec` (`\| status`, `\| summary`, `\| limit peer <name>`), `clear vpn ipsec sa all`, `clear vpn ipsec sa peer <name>` (the bare form is refused), `monitor vpn ipsec` (live SA event stream). |
| IPsec Data Model | Experimental (partial) | YANG `vpn { ipsec {} }` config for site-to-site VPN. |
| [IRR BGP Import Filtering](https://github.com/ze-software/ze/blob/main/docs/guide/irr-filtering.md) | Stub-backed | `bgp-filter-irr` gives each session the import prefix list of its own explicit or PeeringDB-discovered IRR AS-SET and rejects received prefixes outside it. A peer starts only once its list is stored; until then `show bgp peer` reports `filter-data-wait`. The `irr` owner plugin fetches, schedules and stores the lists for BGP and the firewall under `system irr`; the stored lists survive a restart, which sends no IRR query for a stored set. `show irr`, `update irr` and `clear irr` manage them, and AS-SET names complete in config and in those commands. |
| Kernel Routes | Experimental | Redistribute externally-installed kernel routes into BGP via `redistribute { destination bgp { import kernel; } }`. |
| Kernel Tunable Management | Experimental | Sysctl plugin centralizes kernel parameter management with three-layer precedence (config > transient > default). |
| Live Credential Revocation | Experimental | Every credential surface reads the running config's user list, so a user the config stops declaring stops authenticating at the next reload: the web password, the web session cookie, the SSH password, the SSH public key, and REST/gRPC Bearer. |
| [Local Audit Trail](https://github.com/ze-software/ze/blob/main/docs/guide/audit.md) | Experimental | Structured local audit log for config commit/discard, daemon reload, and failed authentication across SSH, web, REST, gRPC, MCP, CLI, and system surfaces. |
| Login-Service Authorization | Experimental | Named `system authorization login-service` sets restricting accounts by login door (`ssh`, `web`, `rest`, `grpc`, `mcp`, `gnmi`, `looking-glass`). |
| [Looking Glass](https://github.com/ze-software/ze/blob/main/docs/features/looking-glass.md) | Experimental | Public or authenticated BGP looking glass (`auth-mode open \| secret \| user`) with birdwatcher API, RFC 8522 API, Trace graph, named next-hop ranges, and BMP-monitored route display. |
| Management Listener Exposure Guard | Experimental | One boot-time, fail-closed check refuses to start a management service on a non-loopback address without authentication. |
| Memory Lock | Experimental | The `memlock` plugin locks the running ze executable's file-backed pages with `mlock2(2)` and `MLOCK_ONFAULT`, so the kernel cannot evict the daemon's own text under memory pressure and fault it back from disk. |
| Modular Deployment | Experimental (partial) | Config-driven plugin loading: BGP, interfaces, and FIB load only when their config section is present. |
| [MRT Dump](https://github.com/ze-software/ze/blob/main/docs/guide/mrt-analysis.md) | Experimental | RFC 6396 daemon-side MRT recording with three independent streams (updates, all messages, periodic TABLE_DUMP_V2 RIB snapshots). |
| Named Service Listeners | Experimental (partial) | Every service that accepts inbound connections (web, ssh, mcp, looking-glass, telemetry, REST, gRPC, plugin hub) models its listen endpoints as a named YANG list. |
| [Netdata-compatible OS Telemetry](https://github.com/ze-software/ze/blob/main/docs/guide/monitoring.md#os-metrics-netdata-compatible) | Experimental | Prometheus metrics from /proc and /sys (CPU, memory, network, disk, IPv4/IPv6 protocols, conntrack, PSI, cpuidle, cpufreq, ZFS, btrfs, mdstat, SCTP, IPVS, wireless, etc) named and labeled after Netdata's Prometheus exporter. No test compares them with Netdata's output, so a Netdata dashboard is not guaranteed to read them unchanged. |
| Network instances | Future | Ze runs one network instance, `default`, in the kernel's main table. The `network { instance <name> { ... } }` grammar exists, and Ze refuses every configuration that declares a named instance. `show network instance`. |
| Operational Report Bus | Experimental (partial) | Cross-subsystem `ze show warnings` and `ze show errors` commands with `source <name>` filtering. |
| Outbound source-address | Experimental | Optional `source-address` local-IP binding for outbound service connections: BMP collector, RPKI/RTR cache, flow-export (UDP), IRR whois, and the managed hub TLS client; LDP binds its `transport-address` as the session source (RFC 5036). |
| Packet Capture and Decode | Experimental | `show capture raw start protocol bgp` records whole BGP messages in memory, and `show capture raw dump protocol bgp format pcap` writes them as a pcap under `LINKTYPE_RAW` (101) with a synthetic IP and TCP header around each message, ... |
| Password Weakness Warning | Experimental | Every password-set path judges the plaintext before it hashes it and warns when the password is shorter than 8 characters or matches one of eight common passwords (`password`, `123456`, `12345678`, `qwerty`, `admin`, `letmein`, `root`, `changeme`, compared whole and case-insensitively). |
| Path MTU diagnostic for IPsec tunnels | Supported | `show mtu` measures the path MTU to every IPsec peer's installed endpoint and to a reference address with Don't Fragment ICMP probes (a reported MTU confirmed on the wire, then a candidate ladder and a bisection when ICMP is filtered), ... |
| Per-protocol FIB withholding | Experimental | `rib { fib-withhold [ bgp isis ]; }` names the protocols whose selected routes ze does not write to the forwarding table. |
| [Persistent storage](https://github.com/ze-software/ze/blob/main/docs/architecture/storage-backends.md) | Experimental | One live `database/` tree holds checksummed keys, credentials, runtime state, and per-config version pointers. |
| Pipe Output Limiting | Experimental | `\\| first N` and `\\| last N` pipe operators bound output to the first or last N ROWS. They act on rows, so a command whose answer has none refuses them by name rather than truncating a document (client-side truncation otherwise). |
| PKI Certificate Store | Experimental | YANG `pki {}` config for CA certificates and device certificates (ECDSA P-384 default, ML-DSA-44/65/87 supported) plus `pki local-ca` selection. |
| Plugin-Declared Pipe Aliases | Experimental | A pipe alias names an operator chain, so `show host \| cpu` says what `show host \| get cpu` says. |
| Plugin Setup Results | Experimental | Every registered plugin records, from its own `init()`, what its setup achieved: `succeeded`, `soft-failure`, or `hard-failure`, with the reason an operator acts on. |
| [Plugins](https://github.com/ze-software/ze/blob/main/docs/features/plugins.md) | Experimental (partial) | Unified `bus { endpoint; participant; hub }` delivery with registered defaults, `show \| implied`, and external plugin YANG modules joined at startup. |
| [Policy Address Groups](address-groups) | Experimental (partial) | Named lists of addresses, ports, interfaces and marks, defined once under `policy` and written `@<name>` where they are used. An address group can also be fetched from a URL, DNS names or a country. |
| [Policy Routing](https://github.com/ze-software/ze/blob/main/docs/guide/policy-routing.md) | Experimental | Policy-based routing via nftables packet marking and kernel ip rules. |
| Prefix-limit counting mode | Experimental | Per-family `prefix { count offered \\| installed; }`, default `offered`. |
| Protocol Event Capture and Replay | Experimental | Per-peer, opt-in JSONL capture of a BGP session's inbound protocol events, and a replay harness that feeds a capture back through the same read path. |
| Resolution CLI and Pipes | Experimental | Offline `ze resolve` tool for DNS, Team Cymru ASN names, PeeringDB prefix counts, and IRR AS-SET expansion. |
| REST/gRPC API | Experimental (partial) | Programmatic API with OpenAPI 3.1 spec, config sessions. |
| Route Installation | Experimental (partial) | FIB pipeline: protocol RIB best-path tracking, system RIB selection by admin distance, recursive next-hop resolution (max depth 8, IGP metric accumulation, cascade on NH change), ECMP grouping (equal-cost paths collected into nexthop groups, max 128 members), kernel backend in first release and VPP post-release. |
| [Route Policy](route-policy) | Experimental | Composable in-process `policy { statement <name> { rule <name> } }` blocks across BGP, Loc-RIB, IGP export, and `redistribute`. |
| RPF Lookup | Experimental | Reverse Path Forwarding query: longest-prefix-match against Loc-RIB for any CIDR family (IPv4/IPv6 unicast/multicast). |
| Runtime Diagnostics | Experimental | Production debugging via CLI and MCP. |
| [Self-Documenting System](https://github.com/ze-software/ze/blob/main/docs/features/introspection.md) | Experimental | Runtime introspection of plugins, env vars, RPCs, schemas, commands. |
| Self-Update | Experimental | Platform-aware update backend with SSHSIG (`ecdsa-sha2-nistp384` / `ssh-mldsa-87`) manifest verification, `package-managed` guard, and signed appliance images. |
| [Service Source Access Lists](source-access-lists) | Experimental | `allow-from` and `deny-from` on every client-facing service. The longest matching prefix wins and a deny wins a tie. A reload applies a changed list without dropping sessions, and a remote commit that would lock its own operator out is refused unless it is confirmed. |
| [SSH AI Assistant](ssh-ai-assistant) | Experimental | `request ai prompt` and `request ai chat` in an interactive `ze cli` session. The laptop holds the API key and connects to the model. The assistant can stage config edits, and the operator commits them. |
| [Static Routes](https://github.com/ze-software/ze/blob/main/docs/guide/static-routes.md) | Experimental | Config-driven static route plugin with named routing tables (policy-based routing), interface-only next-hops (PPPoE/GRE tunnels), mixed ECMP (gateway + interface-only in same group), next-hops through an interface Ze creates on demand (a `pppoe-client`), ... |
| Storage SMART Management | Experimental | YANG-modeled SMART disk health. |
| Subscriber Session Model | Experimental | Unified subscriber session model for L2TP/PPPoE subscribers with shared session lifecycle, auth, pool, and shaper infrastructure. |
| System Readiness (`ze doctor`) | Experimental | Offline and live pre-start readiness checks covering vendor-kernel modules, systemd effective units, install methods, storage, TLS/PKI, and plugins. |
| Tech-Support Bundle (`ze request support archive`) | Experimental | Offline and live archive generator with 20 static and 10 live `supportreg` pure-Go modules (no shell-outs, gokrazy-safe). |
| Third-Party Credits | Experimental | `ze thanks` / `ze thanks licence` and `show thanks list` / `show thanks licence` reporting compiled-in dependencies and license texts. |
| Traffic Control Lifecycle | Experimental | The `traffic/control` section of the config is now programmed at boot and on SIGHUP reload. |
| Traffic Feature Signals | Experimental | Neutral per-source detection SIGNALS (facts, never verdicts) derived from the observation feed by a second consumer alongside the traffic monitor. |
| Traffic Monitor | Experimental | Lazy consumer-refcounted aggregation service (`internal/component/trafficstat`) that subscribes to the observation feed and maintains a time-windowed ranked usage view (per-interface rates, top-N source/dest IPs, top ports with service names, protocol mix, 60s history). |
| [Traffic Usage](https://github.com/ze-software/ze/blob/main/docs/guide/traffic-usage.md) | Experimental | eBPF TCX per-(port, protocol) and opt-in per-IP byte accounting on operator-selected interfaces, exported as Prometheus metrics and viewed via `show traffic usage \| limit name <interface>`. |
| [Volumetric DDoS Detection and Mitigation](https://github.com/ze-software/ze/blob/main/docs/guide/ddos-mitigation.md) | Experimental | The volumetric domain, kept separate from the behavioral anomaly detector above. |
| VPP Firewall Backend | Stub-backed | Registered as `firewall { backend vpp }`. |
| VPP Traffic Control Backend | Stub-backed | Registered as `traffic { control { backend vpp } }`. |
| [Web Interface](https://github.com/ze-software/ze/blob/main/docs/features/web-interface.md) | Experimental | HTTPS config editor with YANG-driven UI, CLI bar, and L2TP session management (CQM graph, event timeline, disconnect). |
| XFRM Interfaces | Experimental | Route-based IPsec via XFRM interfaces (`interface { xfrm <name> { if-id <N> } }`). |

### Libraries

| Feature | Status | What it is |
|---|---|---|
| IKEv2 Cryptographic Primitives | Experimental | DH groups 14 (MODP 2048), 19 (ECP 256) and 20 (ECP 384), PRF (SHA-256/384/512), integrity (HMAC-SHA-256/384/512), encryption (AES-CBC, AES-GCM-16 128/256, and AES-CCM 8/12/16 for the IKE SA only; for ESP only, NULL encryption with an integrity algorithm, ... |
| IKEv2 Wire Format | Experimental | RFC 7296 wire codec: all payload types (SA, KE, Nonce, ID, AUTH, CERT, CERTREQ, Notify, Delete, Vendor, TSi/TSr, EAP, Configuration). |

### Development tools

| Feature | Status | What it is |
|---|---|---|
| [Chaos MCP](https://github.com/ze-software/ze/blob/main/docs/guide/mcp/chaos.md) | Supported | AI-queryable chaos test state via MCP: 6 tools (status, problems, peers, scenario, control, execute), Watchdog anomaly detector with structured PROBLEM lines, per-family convergence tracking. |
| Chaos MRT Recording | Experimental | `--mrt-file` flag produces standard BGP4MP_MESSAGE_AS4 and BGP4MP_STATE_CHANGE_AS4 MRT records from chaos peer events, readable by bgpdump, bgpkit-parser and `./le mrt`. |
| Development Activity | Experimental | The website's activity page shows a year of Ze's commits and added lines, and the composition of its Go code. |
| [Performance Benchmarking](https://github.com/ze-software/ze/blob/main/docs/features/benchmarking.md) | Experimental | Cross-implementation latency benchmarking with `le perf`. |
| [Published RFC conformance ledger](https://ze-software.net/release/master/quality/rfc-compliance/) | Experimental | Every requirement this repository extracted from an RFC is published, one page per summary under `/quality/rfc-compliance/<stem>/`. |

### Packaging

| Feature | Status | What it is |
|---|---|---|
| [Docker Support](https://github.com/ze-software/ze/blob/main/docs/guide/docker.md) | Experimental | Two images, one binary. |
| [Installation](https://github.com/ze-software/ze/blob/main/docs/guide/ze-install.md) | Experimental | Versioned install layout (`<prefix>/bin/ze` POSIX launcher + `<prefix>/lib/ze/<release>/ze`), `.deb`/`.rpm` package lifecycle (`ze init --automatic`, SPDX 2.3 SBOMs), and `./le build release`. |
| [netlab device](https://github.com/ze-software/ze/blob/main/docs/guide/netlab.md) | Experimental | Ze runs as a netlab daemon device under containerlab. |

### Test infrastructure

| Feature | Status | What it is |
|---|---|---|
| [Interoperability Testing](https://github.com/ze-software/ze/blob/main/docs/features/interoperability-testing.md) | Experimental | 100+ Docker-based interop scenarios against FRR, BIRD, and GoBGP; OpenBGPD, FreeRtr, and Rust implementations are exercised as performance-benchmark DUTs, not interop scenarios. |
| IPsec Interop Testing | Experimental | Docker-based interop test infrastructure against strongSwan as the remote IKE peer, covering Ze as initiator (PSK, EAP-MSCHAPv2, EAP-TLS, EAP method negotiation by Nak, BGP redistribute, child rekey, RFC 4739 multiple authentication, ... |

## See also

- [Comparison](comparison) for how these features line up against other BGP daemons.
- [What is Ze](what-is-ze) for the narrative view.
- [Status](status) for what actually works today.
- [In-tree features](https://github.com/ze-software/ze/tree/main/features) for the authoritative list.

> Adapted from [main/features/](https://github.com/ze-software/ze/tree/main/features).
