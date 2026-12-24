> **Pre-Alpha.** This page describes behavior that may change.

Ze is in early active development. It is not released and should not be used in production. APIs, configuration syntax, and plugin interfaces may change without notice. That said, anyone coming from ExaBGP who understands the risks may already find Ze useful for specific use cases, particularly route injection, BGP monitoring, and wire-level protocol tooling.

**First-release support scope:** The first release supports **BGP** and **BMP** on the **Linux kernel** data plane. Every other capability ships **Experimental**. **VPP** (`ze_vpp`) works in tree, but is post-release and not supported in the first release. **Fleet management** is post-release and Experimental; the fleet web UI (`ze_fleet_ui`) is opt-in and built by default only in `zem` and `zem-demo` (not linked in default `ze` builds). **Containers** (`ze_container`) ship in the default builds, and no maturity level is declared for them yet. **BGP route-flap dampening (RFC 2439)** is excluded by design.

This page is the honest ledger. If a feature is listed here as working, it has tests behind it. If a feature is missing, it is missing.

## What works

### BGP protocol

Ze establishes BGP sessions, exchanges routes, and handles the full RFC 4271 FSM lifecycle. The wire layer encodes and decodes across every listed address family.

| Area | Status |
|------|--------|
| Session establishment (FSM) | Working. Tested against real peers and built-in test peers. |
| OPEN capability negotiation | Working. ASN4, ADD-PATH, PATHS-LIMIT, Extended Messages, Extended Next-Hop, Graceful Restart, Route Refresh, Role, Hostname, Software Version. |
| UPDATE encode/decode | Working. Every address family decodes. Most encode. |
| NOTIFICATION handling | Working. All standard codes including the RFC 9003 shutdown communication. |
| Keepalive and hold timer | Working. A hold expiry sends NOTIFICATION Hold Timer Expired, ends the session and increments ConnectRetryCounter (RFC 4271 Section 8.2.2 Event 10). No grace period. |
| Dynamic peer groups | Working. A group opens and shares a listener, its members inherit its settings, families, `bus` bindings and plugin config, and a reload keeps a member's session up unless its group, its range membership, or its template changed. |
| Peer-to-program delivery | Working. Unified `bus { endpoint; participant; hub }` and participant `bus { send; receive }` rules govern delivery in both directions across every rail that reaches a peer socket, with `rib { to enable \| disable; from enable \| disable; }` and external endpoint `on-exit keep \| withdraw;` controls. |
| TCP MD5 authentication | Working on Linux and FreeBSD. Not available on macOS (kernel limitation). TCP-AO is not implemented. |
| GTSM / TTL security (RFC 5082) | Working. Minimum-TTL enforced on the BGP socket (IP_MINTTL) on Linux. |
| Control-plane policing (CoPP) | Working. Rate-limits control-plane traffic, including TCP/179, on the INPUT chain. |
| UPDATE coalescing | Working. Consecutive IPv4 unicast UPDATEs with identical attributes are merged. |
| Egress attribute conformance (RFC 4271 Section 5) | Working. LOCAL_PREF, MULTI_EXIT_DISC, NEXT_HOP and the Partial bit enforced on every rail, proven by interop scenarios against GoBGP and FRR. |
| RFC 1997 well-known community egress suppression (NO_EXPORT, NO_ADVERTISE, NO_EXPORT_SUBCONFED) | Working. Automatic, no configuration, both forward rails. |
| RFC 7999 BLACKHOLE honoring and send-side agreement | Working. Per session, off by default. FRR interop asserts the kernel discard route. |
| RFC 7911 Path Identifier regeneration | Working. Both forward rails generate Ze's own identifier; proven against a foreign RIB. |
| RFC 7606 Section 5.4 typed-NLRI discard | Working for EVPN, MCAST-VPN and MUP. BGP-LS is exempt by RFC 9552 Section 5.2. |
| CLUSTER_LIST tie-break (RFC 4456 Section 9) | Working. The shorter CLUSTER_LIST wins at step 8 of best-path selection, between Router ID and lowest peer address. A missing CLUSTER_LIST counts as zero. There is no configuration option. |
| RFC 9552 Section 8.2.2 BGP-LS Attribute syntactic validation | Working on the session path. A malformed TLV length inside the BGP-LS Attribute draws RFC 7606 Attribute Discard, so the attribute is dropped and the route continues without it. The validator had no entry for attribute code 29 until 2026-08-25, so a live session validated nothing. |
| RFC 5668 four-byte-AS route target | Working. `target:ASN:NN` with an ASN above 65535 encodes type 0x02, whose local administrator is two octets (RFC 4360 Section 3.1, RFC 5668 Section 2), so an NN above 65535 is refused rather than truncated. |
| Prefix-limit `count installed` mode | Working. |
| Protocol event capture and replay | Working. `ze doctor` reports directory readiness (`doctor-bgp-capture-directory`). |
| AIGP selection and readvertisement (RFC 7311) | Working. |
| BGP-LS origination (RFC 9552) | Working. `bgp-ls-export` originates native IS-IS, OSPF and EPE state. |
| Egress Peer Engineering (RFC 9086) | Working for PeerNode SIDs. PeerAdj, PeerSet and SRv6 SIDs are not implemented. |
| RTR over TLS (RFC 8210 Section 9.2) | Working. An RPKI cache over plain TCP is now refused unless `trusted-network true` is set. |
| FlowSpec validation against unicast (RFC 8955 Section 6, RFC 9117) | Working. Automatic. |
| Cease on config change | Working. |
| Reload of router-id and local AS | Working. A reload applies a changed router-id and local AS. |
| ADD-PATH paths-limit | Working. Enforced. |
| Graceful Restart capability | Working. Symmetric `graceful-restart { short-lived; long-lived }` with per-family LLGR stale times and Forwarding State bit tracking. |
| DelayOpen timer (RFC 4271) | Working. `timer { delay-open <1..240> }` holds local OPEN until remote OPEN arrives or the timer expires, including under strict BFD. |
| Ordinary BGP transit | Working. `bgp-rib` advertises selected learned routes to attached destinations whose export policy accepts them. iBGP without an export policy rejects learned routes (`doctor-bgp-learned-export-no-policy`). |
| Unified next-hop export policy | Working. `next-hop:auto`, `next-hop:self`, `next-hop:unchanged`, and `policy { statement <name> { rule <name> { set { next-hop ...; } } } }` replace the removed `session { next-hop }` leaf. |
| Composable policy statements (`policy { statement }`) | Working. Unified in-process `policy { statement <name> { rule <name> } }` blocks across BGP, Loc-RIB, IGP export, and `redistribute`, replacing `policy { match }` and `policy { modify }`, with pure-data match sets, inline `prefix`, `accept`/`deny`/`next`/`continue` actions, `final accept`/`deny`, and multi-prefix UPDATE splitting. |
| Export policy reload re-advertisement | Working. Committing or reloading a BGP export policy or egress filter change reconciles previously advertised routes on affected established peers without restarting their sessions. |
| Multicast origin admission | Working. BGP redistribution admission accepts `ipv4/multicast` and `ipv6/multicast` alongside unicast, keeping unicast and multicast records separate per prefix. |
| Stop-time graceful shutdown drain | Working. Opt-in `bgp drain-on-shutdown <seconds>` (default `0`, 60 s daemon ceiling) applies RFC 8326 `GRACEFUL_SHUTDOWN` (`65535:0`, plus iBGP `LOCAL_PREF 0`) before Cease on stop, while returning immediately on `restart`/`reboot` so RFC 4724 GR proceeds undisturbed. |
| Pre-policy Adj-RIB-In and RFC 7947 filtered storage | Working. Opt-in `bgp { pre-policy-rib }` (`show rib bgp \| pre-policy`) plus RFC 7947 `rs-client true` import-filtered retention (`filtered-routes`, `ze_adjribin_routes_filtered`). |
| RFC 8097 eBGP origin-validation-state boundary | Working. `accept-origin-validation-state` and `send-origin-validation-state` gate the origin validation state extended community across eBGP boundaries. |
| BGP operational views and bulk resets | Working. `show bgp peer` with its `\| limit name\|ip\|asn\|family <value>` keys and its `\| history`, `\| session-facts`, `\| capabilities` and `\| statistics` views, `request bgp reset all\|external\|peer-group`, and `show rib bgp` narrowed with `\| limit peer <selector>`, `\| limit family <family>` and `\| limit exact <prefix>`. |
| SRv6 SID resolvability and DF-clear fragmentation | Working. Pre-selection SRv6 SID resolvability in `bgp-rib` and Linux DF-clear fragmentation (`CONFIG_IPV6_SEG6_FORWARD_FRAG=y`) on the runtime kernel. |
| ExaBGP `base64` wire event transport | Working. `ze exabgp plugin` runs unconverted scripts as external `bus { endpoint }` wrappers over `base64` wire event transport. |
| RPKI `validation-enabled` | Working. Reflects the real state. |
| BFD strict mode (capability 74) | Working. Needs both speakers to advertise capability 74. |
| Session write budget | Working. A peer that accepts no data for a whole write budget (30 s, `ze.fwd.write.deadline`) while it keeps TCP open is dropped, reported as `doctor-bgp-peer-not-reading`; a close while another writer held the write path is `doctor-bgp-write-path-held`. |
| Reconnect backoff reset | Working. The redial wait starts from 5 seconds again after a session that stayed established for at least 60 seconds. A passive peer added at runtime gets its listener. |
| Announce with no next hop | Working. Refused before any peer is tried, with the fix. A requested End-of-RIB is always written, `manual-eor true` included. |
| RFC 2545 link-local next hop | Working. Appended only under the RFC 2545 Section 3 shared-subnet condition, and it is the link-local of the router the global next hop names. |

### Address families

All families decode. Most encode. Run `show plugin list` to see the current state on your build.

| Family | Decode | Encode | Config routes |
|--------|--------|--------|---------------|
| IPv4 / IPv6 unicast | Yes | Yes | Yes |
| IPv4 / IPv6 multicast | Yes | Yes | Yes |
| VPNv4 / VPNv6 | Yes | Yes | Yes |
| EVPN | Yes | Yes | Yes |
| FlowSpec (IPv4, IPv6, VPN) | Yes | Yes | Yes |
| Labeled unicast | Yes | Yes | Yes |
| BGP-LS, BGP-LS VPN | Yes | No | No |
| VPLS | Yes | Yes | Yes |
| MVPN | Yes | Yes | Partial |
| Route Target Constraint | Yes | Yes | No |
| Mobile User Plane | Yes | Yes | Yes |
| SR-Policy (IPv4, IPv6) | Yes | Yes | Yes |

### Plugins

`show plugin list` reports the registered plugins in your build. The plugin lifecycle (five-stage handshake, typed IPC, event dispatch) is usable for new plugins, with the caveat that the RPC names and payloads are not stable. Run `ze show plugin list` for the current list.

| Plugin | Status |
|--------|--------|
| bgp-rib (mandatory route storage, best-path, N-way multipath, multi-source protocol IDs, eligible process-memory sent-history replay on reconnect) | Working; no durable sent-history storage across daemon or RIB plugin restarts |
| bgp-rs (route server, reactor-native forwarding with direct TCP write, replay/live partition at a peer-up cut) | Working. Forwards each received UPDATE; a client without ADD-PATH whose prefix several sources contest is sent the route `bgp-rib` elects. |
| bgp-rr (route reflector, RFC 4456) | Working |
| bgp-gr (RFC 4724 graceful restart) | Working |
| bgp-rpki (RTR v2 client, origin validation RFC 6811, ASPA path verification with reject/log-only/accept) | Working |
| bgp-rpki cache sync reporting (`synced`, `sessions-synced`) | Working |
| RPKI re-validation applied to installed routes on VRP change | Working |
| bgp-rpki peer AS check | Working. An UPDATE with an unknown or malformed peer AS is refused before validation, counted in `ze_rpki_updates_refused_total`. |
| bgp-adj-rib-in (raw hex replay, RFC 7947 `rs-client` filtered storage, opt-in `bgp { pre-policy-rib }`) | Working |
| bgp-route-refresh (RFC 2918 and 7313) | Working |
| bgp-role (RFC 9234, OTC filtering) | Working |
| bgp-hostname, bgp-softver | Working |
| bgp-llnh (link-local next hop) | Working |
| bgp-watchdog (deferred announcement) | Working |
| bgp-healthcheck (service healthcheck) | Working |
| bgp-aigp (RFC 7311, AIGP attribute, best-path selection and readvertisement) | Working |
| bgp-ls-export (`bgp { ls-export }`, RFC 9552 origination), bgp-epe (`bgp { epe }`, RFC 9086 PeerNode SIDs) | Working |
| bgp-filter-path-asn (`reject-asn` lists) | Working |
| bgp-bmp (RFC 7854, receiver, sender, Route Mirroring RFC 7854 Section 4.7, pre-policy and post-policy Adj-RIB-Out RFC 8671, Loc-RIB RFC 9069, looking glass integration) | Working (green run recorded). Receiver `route-action` accepts only `monitor`. Loc-RIB carries the best path's full stored attributes and needs the internal BMP plugin (`loc-rib true` is refused for an external BMP process). |
| bgp-filter-community (tag/strip), bgp-filter-community-match (pure-data `community-match` sets) | Working |
| RFC 7454 Section 11 own-GA community scrub, RFC 8195 relation tag | Working. Per-peer ingress leaves, eBGP only. |
| bgp-filter-prefix (pure-data `prefix-list` sets, named entries, exact-match default) | Working |
| bgp-filter-aspath (pure-data `as-path-list` regex sets), bgp-filter-aspath-length | Working |
| policy (composable in-process `policy { statement <name> { rule <name> } }` across BGP, Loc-RIB, IGP export, and `redistribute`) | Working. Replaces `policy { match }`, `policy { modify }`, and the retired `bgp-filter-modify` plugin. Includes import-only `del { med; }` (RFC 4271 Section 5.1.4), attribute set/inc/dec, community edits, and multi-prefix UPDATE splitting. |
| bgp-filter-remove-private-as (private ASN stripping) | Working |
| Stage-1 inert compiled-in plugin runners | Working. Host operations, goroutines, bus subscriptions, Loc-RIB bindings, and process globals run only after Stage 1 succeeds, with ownership-guarded teardown defers. |
| Clean plugin retirement and fail-closed OPEN policy | Working. Exiting without a successor retires slot, commands, families, pipe aliases, and answer shapes (`doctor-plugin-stopped`); per-peer OPEN-policy plugins (such as `bgp-role`) stay fail-closed until restart or removal; config reloads restart down plugins in dependency order. |
| redistribute-orchestrator (cross-protocol route advertising, BGP included) | Working |
| dnsresolver (LAN DNS resolver) | Partial. Caching forwarder for LAN clients with `allow-from` and `deny-from`, failover, answer and negative caches and work limits; upstreams from its `forward dns-source` list (configured servers, then learned resolvers). No recursion from the root, no DNSSEC validation, no interop scenario yet. |
| system-dns-cmd (`show system dns`) | Working. Answers the learned resolver records and every `dns-source` consumer's selection from the daemon. |
| bfd (RFC 5880/5881/5882/5883, echo, auth) | Working |
| bgp-filter-irr (IRR-based prefix filtering, AS-SET expansion, periodic refresh) | Working |
| irr (IRR data owner: one stored copy per AS-SET for BGP and the firewall, kept across a restart; `show irr`, `update irr`, `clear irr`) | Working |
| bgp-nlri-srpolicy (SR-Policy NLRI SAFI 73, Tunnel Encap) | Working |
| All ten NLRI plugins | Working, decode and encode |

### Beyond BGP

| Subsystem | Status |
|-----------|--------|
| L2TP/PPP (RFC 2661, BNG) | Working. Both LNS (answering) and LAC (initiator) roles: originates tunnels and calls with the SCCRQ/SCCRP handshake and mutual CHAP-MD5, plus PPPoE-to-L2TP relay via a kernel channel bridge. Tunnel FSM, session FSM, LCP, CHAP/PAP/MS-CHAPv2 auth, IPCP/IPv6CP, kernel data plane via l2tp_ppp. RADIUS auth/acct, traffic shaping, CQM, session observer, Prometheus metrics, web UI. xl2tpd interop tested. RADIUS accounting reports Framed-IP-Address and a templated NAS-Port-Id. RADIUS CoA and Disconnect match one session on the combination of Acct-Session-Id, User-Name and NAS-Port, and a CoA is ACKed only after the shaper and class-of-service owners confirm the change, with rollback on failure (`doctor-radius-coa-apply`). A zero Assigned Tunnel ID in SCCRQ draws a rate-bounded StopCCN. |
| PPPoE (RFC 2516) | Working. Access concentrator with subscriber authentication (`auth-method` chap-md5 by default, `allow-no-auth` opt-in), AC-Cookie, PADI rate limiting, shared PPP driver, auth handlers and IP pool with L2TP. Historical interop passed in both roles against accel-ppp and pppd with rp-pppoe. Current AC interop against pppd 2.5.5 passed CHAP success, wrong-password refusal, PAP success and replay handling. |
| L2TP MRU and L2TP/PPPoE authentication policy | Implemented with scoped race and functional proof. L2TP `mru` 68..1500 requests/caps receive MRU while retaining 1500-octet receive capacity; PPPoE MRU stays 1492. L2TP `authentication allow` and PPPoE `authentication-allow` restrict fallback; CHAP defaults are CHAP-only. Proxy policy checks, new-session-only reload, negotiated session output and refusal metrics are implemented. The `l2tp-lns-mru-xl2tpd`, `l2tp-lns-chap-only-xl2tpd` and `pppoe-chap-only-pap-client` scenarios passed against pppd 2.5.5, failed under their rebuilt wrong-MRU or broad-authentication-policy producers, and passed after restoration. |
| Firewall (kernel nftables + post-release VPP backends) | Working (kernel in first release; VPP post-release). Stateful firewall rules, conntrack, expression lowering, `flags-interval` CIDR sets, `destination-local`, `tcp-flags`, transparent proxy (`tproxy`), sets another program owns, and boot hold on invalid config or dataplane mismatch. VPP NAT44-ED (SNAT/DNAT/masquerade), ACL classify pipeline, SetMark, Limit. |
| Firewall reconcile deadline | Working. `kernel` and VPP backends both bound at 10s (1s to 60s), with `ze_firewall_apply_duration_seconds` and `ze_firewall_apply_timeout_total`. |
| Traffic control (`kernel` and post-release VPP backends) | Working (`kernel` backend in first release; VPP post-release). Per-interface queueing disciplines, HTB, TBF, FQ, netem. Stateless Linux `QdiscReader` reads live qdisc and class statistics (`show traffic control`, even without `traffic { control }` config) and exports 14 Prometheus gauges (`ze_traffic_qdisc_*`, `ze_traffic_class_*`). The kernel backend snapshots and restores the original root qdisc, including `noqueue`. |
| Data-plane guard and `kernel` selector rename | Working. `interface`, `firewall`, and `traffic control` select `kernel` (first release) or `vpp` (post-release). One shared commit-time and `ze doctor` walk rejects mismatched features under `doctor-dataplane-mismatch`. See [Data-Plane Features](dataplane-features). |
| FIB dummy backend (`fib-dummy`) | Working. `fib { dummy { } }` holds selected routes in memory without forwarding (`show fib dummy`, `show fib dummy \| counters`), counts installs/replaces/removals, and refuses MPLS label batches (`doctor-fib-mpls-no-writer`). |
| VPP data plane (`ze_vpp`) | Working in tree, **post-release and not supported in the first release** (first release uses the Linux kernel data plane). Process lifecycle, DPDK NIC binding, FIB programming via GoVPP, stats telemetry, reload on crash or reconnect, MPLS label programming, GRE/GRETAP/IPIP/VXLAN tunnels, SPAN port mirroring, WireGuard, Linux Control Plane pairs, DSCP policing, static routes, and host tuning. Routes go under the VPP FIB source `ze-fib-vpp`, and routes a previous run left are swept (`doctor-fib-vpp-stale-route`). |
| Kernel MPLS FIB | Working. Unified table-0 MPLS ingress label ownership flows through Loc-RIB and system RIB: BGP labeled-unicast (SAFI 4) arbitrates in the same unicast Loc-RIB as SAFI 1, OSPF-SR attaches Prefix-SID labels to OSPF routes, RSVP-TE ingress LSPs compete under `rib { distance { rsvp-te } }` (default `100`), and LDP remote FEC-to-label bindings decorate winning unlabeled OSPF/IS-IS/static routes. The direct `mpls-fib` bus carries only `AF_MPLS` transit swap/pop and RSVP-TE private-table bypasses, and `fib-kernel` persists `AF_MPLS` in-label ownership in the state store for reclaim/sweep/flush. `net.mpls.ip_ttl_propagate 0` is refused, and `doctor-mpls-ttl-propagate-off` / `-unknown` report the kernel value. End-to-end and FRR interop on a live kernel still pending. |
| LDP (RFC 5036) | Working. Discovery, session FSM, label information base. Publishes remote FEC-to-label bindings to the system RIB for table-0 ingress decoration and emits transit swap/pop entries on `mpls-fib`. Follows the IGP drain on stop. Live-kernel interop pending. |
| RSVP-TE (RFC 3209/2205) | Experimental. PATH/RESV signaling, ERO, bandwidth admission, soft-state refresh, make-before-break. Ingress LSPs compete in Loc-RIB under `rib { distance { rsvp-te } }`; transit swap/pop and private-table facility-backup bypasses go over `mpls-fib`. RFC 5817 graceful shutdown is a recorded post-release gap. A native three-daemon test carries it with freeRouter as ingress and Ze as egress. No interop with Ze as ingress. |
| SRv6 Prefix-SID (RFC 9252, RFC 8669) | Working. PREFIX_SID parse/transposition for VPN/EVPN, Linux SEG6 and VPP SR-steering programming (ingress PE). |
| OSPFv2 / OSPFv3 (RFC 2328 / 5340) | Working. Unified engine: areas/ABR, stub and NSSA (RFC 3101 Type 7 translation), SPF, E1/E2 AS-external redistribution with BGP, default-information originate, OSPFv3 Link-LSAs, per-interface key-chain auth (AuType 0/1/2/3). Loc-RIB to sysrib to fibkernel install at distance 110. Web `/ospf`, `show ospf` tree. Extension family across OSPFv2 and OSPFv3: Segment Routing, traffic engineering, TI-LFA and LFA backup computation (shown, not programmed into the kernel, so no fast reroute in the forwarding plane), graceful restart (including planned Grace-LSA ack wait on `restart`/`reboot`), stop-time drain (`ospf drain-on-shutdown`, RFC 6987 `MaxLinkMetric` + raised stub/external metrics), BFD, LDP-IGP sync, virtual links, NBMA and point-to-multipoint, multi-instance, OSPFv3 multi-address-family, and OSPFv3 IPsec. FRR ospfd/ospf6d interop tested. RFC 3101 NSSA border-router defaults for OSPFv2 (P-clear Type 7, Type 3 in a no-summary area) and OSPFv3. OSPFv3 IPsec (RFC 4552) is fixed: earlier builds installed a wildcard SA no packet could reach. `reference-bandwidth` auto-cost, and BGP-LS export of the LSDB. Graceful Restart persists its restart fact only when `ze.config.dir` is pinned. |
| IS-IS (ISO/IEC 10589, RFC 1195) | Working. Native link-state IGP: L1/L2 levels, DIS/pseudo-node LANs (advertising elected DIS LAN ID per level in LAN Hellos), LSDB + SPF, ECMP, wide metrics, dual-stack IPv6 (RFC 5308), HMAC-MD5/SHA auth, bidirectional redistribution (TLV 135/236), and opt-in `isis drain-on-shutdown` (RFC 3787 overload bit + raised IP reachability metrics). FRR isisd interop tested. Own-LSP marking in `show isis database`, RFC 5301 hostname validation at the config boundary, and clause 7.3.16.4 c) re-origination above another system's claim on our LSP IDs. ISO 9542 ISH on point-to-point circuits, and BGP-LS export of the LSDB. |
| Flow export | Working. sFlow v5, NetFlow v9 (RFC 3954), IPFIX (RFC 7011), tc/psample sampling with modular `sample_pool`, `CLOCK_BOOTTIME` timestamps, conntrack per-flow records, bounded `recent-flow-ring` queried by `show flow recent`, BGP next-hop enrichment, per-collector `source-address` and `max-datagram-size`. |
| Static routes | Working. ECMP, weighted load balancing, BFD failover, blackhole, reject. With no `fib { }` block Ze loads the writer for the selected data plane; with none available, start and reload refuse and doctor reports `doctor-plugin-no-dataplane-writer`. |
| Policy routing | Working. nftables-based PBR with fwmark, kernel ip rules, auto-managed tables. |
| MRT recording (RFC 6396) | Working. Daemon-side recording with three independent streams (updates, all messages, periodic TABLE_DUMP_V2 RIB snapshots). YANG config, per-peer and direction filtering, extended timestamps, add-path aware, on-demand CLI dump, async non-blocking writes. |
| MRT analysis | Working. `./le mrt`, a development command of `le` (the standalone `ze-analyze` program is gone), with show, routes, inject, replay, convert, export, record, serve, statistics, filter commands. HTTP URL support. AS-path and community regex filtering. Per-record AS width from the record type, RFC 8050 add-path RIB and BGP4MP subtypes, and malformed-record reporting on every analysis subcommand. |
| Class of Service (802.1p QoS, named profiles, RADIUS dynamic CoS) | Working. Inline VLAN QoS maps (they work without the cos plugin), named profiles via cos plugin (refused at verify without it), dynamic per-subscriber CoS via RADIUS Filter-Id/VSA, VPP qos-record/mark. |
| Connected route redistribution | Working. /32 and /128 from L2TP subscribers. |
| NTP client | Working. System clock synchronization, clock readiness gate. `show system ntp`, `show system ntp peers` and `show system date` answer from the running NTP process, inside the daemon or external, and refuse rather than answer empty values. |
| Sysctl profiles | Working. Named profiles (dsr, router, hardened, multihomed, proxy) for interface units. |
| TACACS+ AAA (RFC 8907) | Working. Login on SSH and the web interface, and on gNMI and the Looking Glass in `auth-mode user`. PAP, priv-lvl mapping, accounting, local bcrypt fallback. |
| Host inventory and resource trends | Working. Hardware inventory, SMART monitoring, tuning engine, observability stack, and daemon host resource trend monitor (`show host trend`, `kernel-memory` rule). |
| IPsec/IKEv2 | Working. Native IKE engine in Go, initiator and responder roles, XFRM dataplane, PSK / X.509 / EAP-MSCHAPv2 / EAP-TLS (TLS 1.2 and 1.3) with identity authorization (`allowed-identities`, `server-identity`), NAT-T, DPD, real CREATE_CHILD_SA rekeying (time `lifetime` plus volume `life-bytes` and `life-packets`, child and IKE SA, make-before-break), COOKIE anti-DoS, INVALID_KE retry, traffic-selector narrowing, transport mode, forwarded SPD with per-socket IKE bypass (`doctor-ipsec-ike-socket-bypass`), both ESP wire forms on one Child SA, and kernel dataplane read-back. Every gated MUST of RFC 7296 is proven in both polarities. MOBIKE (RFC 4555) works in IPv4 tunnel mode on Linux 7.2. AES-CCM (RFC 5282) for the IKE SA. SPD bypass and discard entries with an `unmatched` catch-all. EAP-TLS 1.3 revocation (CRL, OCSP stapling, post-authentication OCSP) and session resumption. `remote-id` accepts four set forms for PAD sub-tree matching (RFC 4301 Section 4.4.3.1), and `policy-priority` orders SPD entries (RFC 4301 Section 4.4.1). Peer certificates must allow IKE use (RFC 4945) and are checked against the PKI store CRLs. Per-peer `df-bit`, `dscp-map` and `icmp-error-check` (RFC 4301), SPD `icmp-type` / `icmp-code` selectors, ESN transform on every ESP offer, and bare ESP served beside the kernel through an eBPF fast path and `ze-espform`. strongSwan interop tested over eighty-five scenarios. |
| PKI certificate store | Working. X.509 certs (ECDSA P-384 default for newly generated local CA roots, issued leaves, and self-signed HTTPS certs; existing P-256 loadable; ML-DSA-44/65/87 supported), CA chains, health monitoring, Prometheus metrics, explicit-grant + `confirm` gate for private-key export (`show pki certificate bundle pem confirm \| limit name <name>`, `pki-private-key-export` audit), and `pki local-ca` (private directory or inline PEM pair, downgrade-recovery trust-anchor check, missing-half doctor diagnostics, `show pki local-ca pem`). |
| Path MTU diagnostic | Working. `show mtu` measures the path to every IPsec peer, 10 non-IPsec tunnel kinds (`gre`, `gretap`, `ip6gre`, `ip6gretap`, `vxlan`, `wireguard`, `ipip`, `sit`, `ip6tnl`, `ipip6`), and a reference address, and sizes each tunnel. strongSwan interop. See [Path MTU](path-mtu). |
| Address groups (`policy { address-group }`) | Working. Named address lists, written `@<name>` where they are used, with members written out or fetched from a URL, DNS names or a country's address space. They replace the retired firewall domain groups: `show policy address-group`, `update policy address-group <name>`, `clear policy address-group <name>`. See [Address groups](address-groups). |
| Containers (`ze_container`) | Working on Linux. OCI runtime, image store, networks, published ports, volumes and writable layers, resource limits, report-only health checks, and container shells. Needs root and cgroup v2. See [Containers](containers) and [Container shell](container-shell). |
| Firewall reserved table names | Working. A table whose kernel name a feature installs is refused at verify; an `arp` table refuses IP and transport header matches. |
| PPPoE `max-sessions-per-mac`, L2TP/PPPoE `upload-rate` policer | Working. |
| RADIUS subscriber attributes | Working. Event-Timestamp, Calling-Station-Id, Acct-Terminate-Cause, and an attribute `exclude` list. |
| DHCP server | Working. Multiple named ranges, PXE extensions, static mappings. |
| FlowSpec-to-firewall bridge | Working. BGP FlowSpec to nftables conversion. |
| Subscriber session model | Working. Unified session model for L2TP/PPPoE subscribers. |

### Security and DNS

| Subsystem | Status |
|-----------|--------|
| DDoS auto-mitigation | Working. Volumetric detection from live traffic stats with packet-rate and bandwidth (BPS) p99 baselines, attack characterization, incident confidence scoring, and direction-aware mitigation (local INPUT drop, transit FORWARD drop, or FlowSpec upstream) governed by an allow/deny traffic policy. `show ddos \| incidents`, `show ddos local` and `show ddos flowspec`. A FlowSpec announce is withdrawn by the leak probe, by `max-mitigation-duration`, by a characterized exemption, or by a victim reclassifying as local. `ddos-flowspec` records each rule and withdraws it when the daemon removes the plugin; a recorded rule no running responder holds is reported as `doctor-ddos-flowspec-orphan-announcement`. A detector that sees no traffic is reported as `doctor-ddos-detect-blind`. Severity is graded once, at trigger. |
| Behavioral anomaly detection | Working. Report-only per-source pattern-of-life detector (deviation and cohort-rarity scoring, incident correlation, freeze-learn) plus a shadow-first responder with surgical per-source firewall rate-limits, arming, timed auto-revert, blast-radius cap, and kill switch. `show anomaly detect`, `show anomaly shape`. |
| Anomaly incident observability | Working. The `anomaly-observe` plugin holds the incident lifecycle store and answers `show anomaly observe`. Configured under `anomaly { observe { incident-ring-size 1000; stale-incident-timeout 3600; } }`. |
| AS112 anycast DNS | Working. RFC 7534/7535 sink for misdirected reverse-DNS with watchdog-gated BGP origination of the covering prefixes. FRR and BIRD interop tested. Answer policy is REFUSED / NXDOMAIN / NODATA per RFC 1035 Section 4.1.1, with the zone SOA for negative caching. |
| GeoDNS | Working. Authoritative per-source-IP DNS server on the shared DNS harness. Answer policy is REFUSED / NXDOMAIN / NODATA per RFC 1035 Section 4.1.1, with the zone SOA for negative caching. |
| Encrypted and validated DNS | Working. DoT (RFC 7858) and DoH (RFC 8484) listeners for AS112 and GeoDNS; DNSSEC stub validation (off/permissive/strict) in the resolver. |
| RADIUS operator authentication | Working. RFC 2865 admin backend in the AAA chain (SSH, web, and gNMI and the Looking Glass in `auth-mode user`; MCP does not use it) with PAP, CHAP, EAP-MD5 and EAP-MSCHAPv2: reject stops the chain, unreachable falls through to local. Separate from the L2TP subscriber RADIUS path. |
| AAA fallback | Working. A remote backend that cannot be built falls back to local. |
| GTSM related-ICMP TTL rule (RFC 5082 Sections 3 and 6.1) | Working. |
| DDoS local `max-mitigation-duration` | Working. |
| Traffic usage accounting | Working. Pure-Go eBPF TCX IPv4 and IPv6 per-(port, protocol) and opt-in per-IP byte accounting on operator-selected interfaces (`show traffic usage`, Prometheus metrics, `traffic-usage-attach` doctor check). See [Traffic Usage](traffic-usage). |

### Infrastructure

| Area | Status |
|------|--------|
| YANG configuration and validation | Working. Unknown keys rejected with suggestions. Backend capability gate rejects unsupported features at commit. |
| Build-time feature gates | Working. Thirty-seven subsystems compile out via `ze_<feature>` build tags, including the BGP engine (`ze_bgp`), the BNG (`ze_l2tp`), IPsec (`ze_ike`), VPP (`ze_vpp`), every routing protocol, and every management and API surface. Smaller images, less attack surface; a config selecting a compiled-out subsystem is rejected as unknown. See [Building](building#feature-gates). |
| Web RBAC, operator auth, and login-service authorization | Working. `system authorization login-service` restricts accounts by login door (`ssh`, `web`, `rest`, `grpc`, `mcp`, `gnmi`, `looking-glass`), SSH interactive editor enforces RBAC, PKI private-key export requires explicit grant plus `confirm`, read-only web sessions are gated (403) from admin and config edits, web login runs through the AAA chain, and HTTP 401/429 responses emit `WWW-Authenticate` and `Cache-Control: no-store`. |
| Management listener exposure guard | Working. Covers web (insecure), MCP, gNMI, REST (loopback-only HTTP), gRPC, and credential-mode (`secret`/`user`) Looking Glass. Exposed addresses stay down under `doctor-service-not-started` while safe addresses and Ze keep running. Non-loopback MCP, gNMI, and credential-mode Looking Glass require TLS, and Looking Glass requires an explicit `auth-mode`. Reload re-runs the check and refuses an unsafe migration. |
| Unified `bus { }` and external YANG at startup | Working. `bus { endpoint; participant; hub }` (with `rib { to/from }` and external `on-exit`), `show \| implied`, build-time compiled built-in YANG, and external plugin YANG (`-conf`, `-cmd`, `-api`) joined and published at startup (fixed until restart). |
| Early privilege drop with capabilities | Working. When started as root with `ze.user`, `ze start` drops privileges early (before crashlog, store open/create, external plugin forks, engine start, and PID file) while retaining `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_NET_BIND_SERVICE`, and `CAP_BPF` across all OS threads and forked plugins and shedding all other root privileges. |
| Daemon-wide routing drain on shutdown | Working. Opt-in 60 s bounded pre-stop drain across BGP (`bgp drain-on-shutdown`, RFC 8326), OSPF (`ospf drain-on-shutdown`, RFC 6987 + RFC 3623/5187 restart GR), and IS-IS (`isis drain-on-shutdown`, RFC 3787); LDP follows the IGP drain, VRRP sends Priority 0 at teardown, and RSVP-TE RFC 5817 is a recorded post-release gap. Second-signal abort, active SSH PTY survival, external plugin process groups, and systemd `TimeoutStopSec=90` / `KillMode=mixed` (`doctor-service-stop`). |
| Vendor-kernel module loading | Working. On non-`-ze` Linux distribution kernels, Ze automatically loads missing declared kernel modules via `modprobe` before the capability start gate (`ExecStartPre=+/usr/bin/ze kernel module load` on `.deb`/`.rpm`, `sudo ze kernel module load`, `ze.daemon.load-kernel-modules` toggle, `ze doctor` per-module readiness); zero external binaries run on Ze's `-ze` kernel. |
| Config archive credentials (`system archive`) | Working. Dedicated `username` and `ze:sensitive` `password` (`$9$`-encoded, masked in display) leaves under `system archive <name>`; URL userinfo and remote plain `http://` are refused, invalid entries isolate at start (`doctor-service-not-started`), and failed `on-change` archives retry on the next tick. |
| Custom value validators at startup and reload | Working. A leaf's own validator runs at startup and at reload, as it does at commit. |
| PKI-backed TLS on web, DoT, and DoH | Working. Fail-closed on an unresolvable name; rotates on reload without dropping the listener. |
| Live user revocation | Working across SSH, web, REST, gRPC, gNMI, and Looking Glass: new connections stop authenticating on reload, and active gNMI `Subscribe` STREAMs and Looking Glass `/lg/events` SSE streams close promptly on local user removal. |
| Service source access lists | Working. Every client-facing service takes `allow-from` and `deny-from` lists of the client addresses that may reach it. A reload applies a changed list without dropping sessions, and a remote commit that would lock its own operator out is refused unless it is confirmed. See [Source access lists](source-access-lists). |
| SSH AI assistant | Working. `request ai prompt` and `request ai chat` in an interactive `ze cli` session. The operator's laptop holds the API key and talks to the model, so the router needs neither. See [SSH AI assistant](ssh-ai-assistant). |
| Refused-login limits | Working. SSH, web, gRPC, MCP, gNMI, the Looking Glass and Prometheus each refuse a client for the rest of the minute after 10 refused logins. An IPv6 client is one `/64`. REST has no limit of its own: it listens on loopback only. |
| Interactive config editor | Working. Tab completion, rollback, live validation. Dynamic YANG module discovery. Deactivate/activate on containers and leaves. |
| Structural ops in the editor diff | Working on both filesystem and blob backends. Previously invisible on blob. |
| Config reload (SIGHUP) | Working. Add, remove, or update peers without a restart. |
| SSH-based CLI | Working. Interactive and single-command modes with interactive editor RBAC. ECDSA P-384 default host key (existing ed25519 keys stay loadable), per-user SSH public keys including `ssh-mldsa-44/65/87`, `mlkem768x25519-sha256` and P-384/P-521 KEX (SHA-1 KEX and `ssh-rsa` dropped), and active PTY survival during stop drain. `ze cli --remote` verifies the server against OpenSSH `known_hosts` (`ZE_SSH_KNOWN_HOSTS`) and needs no local store. |
| Plugin restart | Working. `request plugin restart <name>` starts a stopped plugin or stops and starts a running one, with bounded waits; a plugin's own restart request is refused. |
| Universal pipe chains, keyed narrowing, and declared command failures | Working. Pipe chains work across CLI, SSH, web, REST, gRPC, MCP, and plugin `dispatch-command`. Operational display commands narrow server-side through uniform `\| limit <key> <val>` (with Tab key completion), and some declare named views (`\| history` and `\| session-facts` on `show bgp peer`). Commands and Stage-1 external plugins can declare operational failures (`message`, `why`, `fix`), rendered uniformly on `--help`, `show command help`, `ze help command '\|' json` and `--verbose`, catalog, CLI reference, and `llms.txt`. |
| `top <command>` in the editor | Working. SSH editor, `ze config edit` and the web terminal. |
| REST API | Working. Dedicated loopback-only HTTP server, `/api/v1/execute`, `/api/v1/commands`, Swagger UI. |
| gRPC API | Working. `ze.api.v1.ZeService`, server reflection, built-in TLS. |
| gNMI | Working. Capabilities, Get, Set, Subscribe ONCE and STREAM. Explicit `auth-mode` (`user` AAA/RBAC default with per-user commit audit and live STREAM termination on user removal, `secret` via `ze.gnmi.secret`, or loopback-only read-only `none`), per-client refused-login rate limiting (`ze_gnmi_login_refused_total`), P-384/ML-KEM TLS preferences. Env-gated, default port 9339. Once a TLS file is named, gNMI serves TLS or nothing, and `doctor-gnmi-tls-material` reports material that does not load. |
| Structured answers and the pipe layer | Working. Every command answers with structured data rather than formatted text, and a pipe chain renders or filters it a record at a time. The catalog holds 29 generic operators, plus uniform `\| limit <key> <val>` narrowing and the views a command declares. A row operator refuses an answer that holds no rows. `ze help command '\|' json` publishes supported operators, limit keys, and declared failures. |
| Pipe aliases | Working. An alias is a name typed after `\|` standing for a fixed operator chain, resolved at registration. `show host \| cpu`, for example, stands for `show host \| get cpu`. A plugin can declare an alias for its own command. |
| `show bgp`, `show bgp peer`, and `show rib bgp` | Working. `show bgp` answers the whole BGP picture, the router's figures and a row for every peer. `show bgp \| summary` is the compact summary and `show bgp \| status` the health check. `show bgp peer` answers one row per configured peer, narrowed with `\| limit name\|ip\|asn\|family <value>` or by typing the peer's name after it. `show rib bgp` streams flat route rows, narrowed with `\| limit peer <selector>`. |
| `show plugin list` | Working. Replaces `show plugins` and the removed `ze --plugins` flag, with columns `name, description, outcome, families, rfcs, capabilities, reason`. `outcome` is `succeeded`, `soft-failure`, `hard-failure` or `unknown`. |
| `send bgp` and `withdraw` | Working. Every form answers at `send bgp <selector>`: `unicast`, `blackhole`, `flowspec`, `withdraw tag`, `withdraw id` and `withdraw all`. A form with no selector is refused; `send bgp *` reaches every peer. `flowspec` takes seventeen match components, declared by the flowspec plugin itself. |
| Configuration store backup and restore | Working. `ze data backup` and `ze data restore <file> config \| full` offline, live `request data backup <path>` and `request data restore <path>` (`config` or `full`) on a running daemon, and a hub restores a managed client's config. Content-addressed history checked by `ze data check`, `ze data repair` and `ze doctor`, and through the daemon by `show data check` and `request data repair <path>`. `ze data rm/write/import` and `ze config import` work beside a running daemon through `delete data key`, `update data key` and `update data config`. See [Backup and restore](backup-and-restore). |
| `ze init --from` | Working. A path, `http` or `https` source, with a `--sha256` pin. |
| Offline editing of a backup | Working. `ze config edit`, `show`, `diff`, `set` and `list` take `--backup <artifact>`, and Web UI `/backups/` edits uploaded `.zefs` artifacts offline. |
| Appliance kernel panic capture | Working. pstore/ramoops. |
| Executable memory lock | Working. The `memlock` plugin locks the running executable into RAM, so memory pressure cannot swap it out. Linux only, `mlock2` with `MLOCK_ONFAULT`. No configuration. Two `ze doctor` codes: `doctor-memlock-rlimit-low` and `doctor-memlock-rlimit-unknown`. |
| CLI default output format | Working. Configurable default (text/table/json/yaml/ndjson) via config or `set cli format`; explicit pipe wins. |
| CLI session transcript | Working. Records `ze cli` and `ze config edit` sessions to `$XDG_DATA_HOME/ze/transcripts/`. |
| Hierarchical logging | Working. Per-subsystem levels, runtime changes. Structured log query via slog ring buffer. |
| Named service listeners | Working. Web, SSH, MCP, LG, REST, gRPC, telemetry all support multiple named endpoints with port conflict detection. |
| Typed EventBus | Working. Component-owned typed payloads with registry-bound generic handles. |
| Component health registry | Working. `/health` endpoint, per-component status. |
| ExaBGP config migration | Working. `ze exabgp migrate` tracks consumed nodes in a runtime refusal ledger (refusing untranslated settings with path, reason, and fix), merges inherited blocks, emits explicit `--family` flags, and writes `rib { to disable; from enable; }` and `on-exit` controls (`--env` converts an env file). |
| ExaBGP external plugin wrapper | Partial. `ze exabgp plugin` runs unconverted scripts as external `bus { endpoint }` wrappers over `base64` wire event transport, translates API 4 `show neighbor` and API 6 `peer [<selector>] show` with per-peer bus authorization, and supports RFC 9774 Section 3 operator-transition `AS_SET` origination for verified endpoints, though not all ExaBGP behavior is equivalent. |
| Chaos testing (`./le chaos run`, `./le chaos fuzz`) | Working. Deterministic replay, property validation, VOPR swarm fuzzing (`./le chaos fuzz`), MCP server, per-family convergence, 6 parameterized action types (v2). |
| MCP integration | Working. Task-augmented tools/call, Apps resources capability, read-only `ze://diagnostics` live state resource, unified `secret`/`secret-list` (`ze.mcp.secret`), P-384/ML-KEM TLS preferences. TLS or nothing once a TLS file is named. A tool whose definition cannot be built fails `tools/list` with `-32603`; `tools-size` measures the answer. |
| MCP protocol 2026-07-28 | Working. Stateless; revisions 2024-11-05 through 2025-11-25 are dropped, not maintained alongside. |
| Web UI rendering (templ) | Working. Graphical YANG editor (`finder`) is default (Workbench experimental; fleet web UI `ze_fleet_ui` is opt-in and built by default only in `zem` and `zem-demo`), `/backups/` offline workspace, `/cli` streaming + persistent masked history, `/config/recover`, P-384/ML-KEM TLS preferences. 58 templ sources in the web package, 9 in the Looking Glass. |
| htmx 4.0.0 | Working. Serves the web UI, the Looking Glass and the chaos dashboard. |
| Looking Glass | Working. Explicit `auth-mode` required (`open`, `secret`, or `user` AAA/RBAC with `/lg/login` + Basic Auth + SSE stream termination on user removal; no default; non-loopback `secret`/`user` require TLS), per-server `tls`, P-384/ML-KEM TLS preferences, PKI `certificate`, `next-hop-range`, session history, route `Age`, exact/covering prefix and `$`-anchored AS-path search, Trace graph, and RFC 8522 `/.well-known/looking-glass/v1/` API. |
| Third-party credits (`ze thanks`) | Working. `ze thanks`, `ze thanks licence`, `show thanks list`, and `show thanks licence` list compiled-in dependencies and license texts. |
| Secret masking | Working. One predicate gates every display path and every write guard, so a masked value can never overwrite a stored one. |
| System reboot | Working. `system reboot` for gokrazy/Linux appliances. |
| Appliance management | Working. `ze install appliance init/build/run/push/config-push`, vendored `go run` builder and OTA updater, encrypted secrets, batch operations, disaster recovery export/import. ISO installation and image update checks passed on amd64 under KVM and arm64 under HVF. |
| Packaging and local install | Working. Versioned install layout (`<prefix>/bin/ze` POSIX launcher + `<prefix>/lib/ze/<release>/ze`, `ZE_VERSION`, `ze show version list`, `ze install release <tarball>`, `ze uninstall version <release>`, `ze uninstall all`, `ze install systemd` with `TimeoutStopSec=90` and `KillMode=mixed`). Distribution `.deb` and signed `.rpm` packages bootstrap `/etc/ze` via `ze init --automatic`, install `sysusers.d`, `tmpfiles.d`, shell completions, and crash-safe `/var/lib/ze-package/transaction.json` upgrades, and `./le build release` emits deterministic tarballs, `.deb`, signed `.rpm`, Homebrew formula, SPDX 2.3 binary SBOMs, `release-manifest.json`, and `SHA256SUMS`. |
| Self-update | Working. Platform-aware backend: direct Linux installs verify OpenSSH SSHSIG (`ecdsa-sha2-nistp384` and `ssh-mldsa-87`) signed statements against `system update-check trusted-key` (no unsigned fallback, `doctor-update-no-trusted-key`, `doctor-update-signature-invalid`), unpack releases into `<prefix>/lib/ze/<release>/`, support fleet spread, maintenance windows, and rollback via `ze uninstall version <bad>`; `.deb`/`.rpm`/Homebrew installs select the fail-closed `package-managed` backend; gokrazy appliances verify signed images and SPDX 2.3 SBOMs on device against `/etc/ze/image-signing.pub` and a monotonic signing-time floor with `/divert` and `/uploadtemp/` disabled. |
| System readiness (ze doctor) | Working. Platform-aware offline and runtime checks with stable diagnostic codes and `ze show diagnostic` remediation. The local `ze doctor` asks the running daemon first and warns `doctor-runtime-not-checked` when none answers; each finding names its fix. Covers vendor-kernel module readiness (`loaded`/`built-in`/`loadable`/`not-shipped`), systemd effective unit and drop-ins (`doctor-service-query`, `doctor-service-stop`), install method (`doctor-install-method`, `doctor-update-package-managed`, `doctor-launcher-outdated`), `pki local-ca` completeness, plugin infrastructure (`doctor-plugin-crashed`, `doctor-plugin-stopped`), environment values refused by type or range, MPLS TTL propagation, and gNMI TLS material. |
| Doctor config-delivery check | Working. `doctor-config-root-unclaimed` names a config subtree that commits and reaches no plugin. |
| RFC requirement ledger | Working. One file per RFC under `standards/rfc/requirements/`, an index at `ai/RFC-REQUIREMENTS.md`, regenerated by `./le rfc update` and gated for freshness. |
| Appliance runtime kernel | Working. 59 kernel symbols pinned across two manifests and checked `=y` after every build. Covers L2TP/PPP, nftables `inet`, nine tunnel kinds, policy routing, and traffic control. |
| QEMU functional evidence | Working. Every QEMU target boots Ze's own 7.3.0 runtime kernel, never stock Alpine, and `qemu-nightly.yml` runs three jobs on a schedule. |
| Tech-support bundle (`ze request support archive`) | Working. 20 pure-Go modules, sanitized config, module/time scoping, JSON manifest. |
| Debug flags | Working. Granular debug with toggle semantics, per-module flag/direction/scope filtering, named profiles, `show debug` live state query. Stored in `debug.zefs`. |
| Config nop keyword | Working. `nop` replaces `set` + `inactive:` in set format. |
| ze pipe | Working. Applies the pipe operators to stdin without a running daemon. |
| Show enricher registry | Working. Plugins contribute data to show commands via `show.MustRegister()`. External plugins use callback protocol. |
| Env-key autocomplete | Working. Tab completion for env var keys in operational CLI and shell. |
| Audit trail | Working. Local JSON-lines log for config commit/discard, reload, failed auth across all surfaces. `show audit`. Actions are declared at command registration, including `data-key-change` and `data-config-import`, and credential values are redacted. |
| Crash capture | Working. Automatic panic capture to syslog and crash files with build/runtime metadata and ring buffer context. |
| Config schema stamp | Working. Schema version stamp with downgrade recovery. |
| Graceful listener migration | Working. Hot reload of web, LG, REST, gRPC, MCP listeners. |
| Docker | Working. Two images: `ze:latest`, a static binary on a scratch base (119 MB), and `netlab/ze:latest`, an Alpine lab image (137 MB). Compose support. |
| Zero-touch provisioning | Working. `ze install remote` with PXE/DHCP/TFTP/HTTP, installer initrd, and first-boot bootstrap mode. |
| ZeFS integrity | Working. Per-record CRC32c, check/repair CLI. A key removed while the check runs is a `removed-during-check` warning, not an error. |
| Remote credentials | Working. Per-service SSH credential storage in ZeFS. |

### Interface management

| Feature | Status |
|---------|--------|
| Ethernet, veth, bridge, dummy, loopback | Working. Netlink backend on Linux. Declarative-only interface management (all `request interface` mutation commands -- `migrate`, `up`, `down`, `mtu`, `mac` -- are removed; changes go through config editing and `commit`); narrow views with `show interface \| limit name <name>`. |
| Bond / LACP interfaces | Working. `interface bond <name>` with `802.3ad` LACP (active/passive, fast/slow) and static modes (`active-backup`, `balance-xor`, `broadcast`, `balance-rr`). Linux `kernel` backend uses netlink + raw rtnetlink (`CONFIG_BONDING=y` in runtime kernel, proven in QEMU on `7.3.0-ze`); post-release `vpp` backend uses `BondEthernet` + `lacp_plugin.so` (proven on VPP v26.06). |
| WireGuard interfaces | Working. Config parsing, wgctrl backend, reconciliation, reload. |
| Tunnel interfaces (GRE, GRETAP, IP6GRE, IP6GRETAP, IPIP, IPIP6, SIT, IP6TNL, VXLAN) | Working. All nine kinds via netlink; the image build fails if any of the seven kernel symbols answers `=m`. An unspecified `remote` is refused at config verify. |
| Interface address replay | Working. A late consumer's `interface/address-replay-request` replays current addresses; an unattributable early address is reported as `doctor-iface-address-unattributed`. |
| XFRM interfaces | Working. Route-based IPsec via netlink. |
| Per-interface rate tracking | Working. 1-second sampler, CLI, Prometheus, web. |
| DHCP client | Working. Config-driven, route/DNS/NTP discovery, route-priority metric. |
| IPv6 default routes (RA) | Working. Router Advertisement default route management. |
| IPv6 Router Advertisement sender | Working. Per-unit `router-advertisement` container (RFC 4861), prefixes, M/O flags, RDNSS (RFC 8106). Linux and netlink only. Proven under QEMU with a wire capture. |
| Interface route ownership | Working. Routes stamped `proto 253` (`ze-iface`); a delete matches on protocol, so a lease expiry no longer removes an operator static route. |
| VPP interface backend | Working (post-release). GoVPP-backed lifecycle, addressing, bridge, bonds/LACP, monitor. |
| Link-state route failover | Working. Metric-based failover on link down. |
| VRRP (RFC 9568 / 3768) | Experimental. First-hop redundancy with a per-group virtual-MAC macvlan, IPv4 and IPv6, VRRPv2 opt-in, Priority 0 at teardown (RFC 9568 Section 6.4.3). keepalived interop under QEMU. Netlink backend only, compile-out `ze_vrrp`. Interface tracking works (interface only), with `effective-priority` in `show vrrp` and `show vrrp \| limit name <name>`. `accept-mode` is enforced. |
| `ze interface scan` | Working. Netlink-based interface discovery from CLI. |

### Diagnostics

| Feature | Status |
|---------|--------|
| Core diagnostic commands | Working. 11 commands replacing ss, dmesg, lsof, dig, nc, traceroute, mtr, ping, tcpdump, pprof. |
| monitor ping | Working. Continuous ICMP with live stats. |
| monitor traceroute | Working. mtr-style continuous trace with `\| log \| origin` and `\| log \| resolve`. |
| monitor system netlink | Working. Kernel route/link/address event stream. |
| show capture interface | Working. AF_PACKET live capture with BPF filters. |
| DNS cache management | Working. List, delete, flush, stats (`show dns cache record \| limit name <name>`, `clear dns cache record <hostname>`). |
| BGP/L2TP/BFD FSM history | Working. Global event ring and per-peer history. |
| Active probes | Working. Internal ICMP engine for ping and traceroute (no OS shell-out), route lookup, TCP check. |
| Netdata-compatible OS metrics | Working. CPU, memory, network, disk, conntrack, IPv6, softirqs, sockstat6, under Netdata's metric names. A scrape test asserts the names; no test compares the output with a running Netdata, so it is not a proven drop-in replacement. |
| Health summaries and metrics query | Working. |
| AI Diagnostics (phases 1 to 5) | Working. Single-call `show system diagnostics` and MCP `ze://diagnostics`, `show system profile` (`mutex`, `block`, `\| summary`), flight recorder (`show system trace`, `request system trace snapshot`), `\| limit plugin <name>` on 5 diagnostic commands, `show system watchdog`, `show system reload \| history`, `\| limit operation <id>`, `show system drift`, `show firewall trace`, `show system bad-packets`, and 10 live `supportreg` archive modules alongside 20 static modules. |

### RFC compliance snapshot

As of `2026-11-30`, Ze tracks 193 published RFCs with 2,674 of 4,624 applicable MUST requirements verified (57.8% across all tracked RFCs, and 80.3% of the 3,329 MUST requirements belonging to shipped features). Seven non-RFC contracts and seven `draft-*` Internet-Drafts are counted separately. See [RFC Implementation](rfc-implementation) for the per-RFC proof ledger.

### Test suite

Unit, functional, fuzz, browser and interoperability tests cover the tree. The [test health page](https://ze-software.net/) of the project website carries the current counts.

Unit tests run with the race detector enabled. Functional, browser and compatibility suites do not. Functional test runners support per-step trace output and unified parallel scheduling.

## Declared feature status

The tables above describe behaviour by area. This one is the status each feature declares for itself under [`features/`](https://github.com/ze-software/ze/tree/main/features), with the scope gaps the declaration names. Where a row above says "Working" and the declaration says Experimental, the declaration is the claim the evidence supports: tests pass, but the recorded runs Supported needs are not there yet. Status values come from each feature's declaration: **Supported** means every completion criterion its kind requires holds, including a current recorded green run of each real-path test and each counted interop scenario; **Experimental** means implemented and reachable through its real entry point, without the evidence Supported requires; **Stub-backed** means implemented, with the evidence for its external dependency coming only from a stub harness; **(partial)** means the named scope gaps are not implemented or not proven.

### Protocols

| Feature | Status | Scope gaps |
|---|---|---|
| AIGP (RFC 7311) | Experimental (partial) | next-hop-self source-cost propagation end to end, automatic origination |
| AS112 Anycast DNS | Experimental (partial) | RFC 7858 and RFC 8484 MUST gaps for DoT and DoH, RFC 7535 is not proven, no DNS interop |
| Authoritative DNS Answer Policy | Experimental | none declared |
| BFD Liveness Detection | Experimental (partial) | RFC 5880 and RFC 5881 obligations the ledger marks Partial |
| BGP Protocol | Experimental (partial) | RFC 4271 MinRouteAdvertisementIntervalTimer (gap rows RFC4271-9.2.1.1-2 and RFC4271-9.2.1.1-3), RFC 4271 rows RFC4271-5.1.6-1 RFC4271-6.2-3 RFC4271-9.2-2 and RFC4271-9.2-3 the ledger marks partial, RFC 8654 row RFC8654-5-4 the ledger marks partial |
| BMP Delivery (RFC 7854) | Experimental (partial) | RFC 7854 obligations the ledger marks Partial |
| DHCP Server Named Ranges | Experimental (partial) | several ranges per subnet are proven by unit tests only, no interop against a real DHCP client |
| DHCP Server Shared Segment | Experimental (partial) | option 82 relay agent information, its link-selection sub-option (RFC 3527) and the server identifier override (RFC 5107) are not read, so a relayed request selects its segment by giaddr alone |
| DNS Resolver | Experimental | none declared |
| Egress attribute conformance (RFC 4271 Section 5) | Experimental | none declared |
| Flow Export | Experimental (partial) | RFC 7011 gaps (UDP transport only: no SCTP/TCP, no DTLS/TLS, no Options Template or variable-length IEs), RFC 3954 remaining exporter MUST gaps, BGP enrichment fills next-hop only |
| GeoDNS | Experimental (partial) | RFC 7871 resolver-side ECS and DNSSEC-tailoring gaps, RFC 7858 and RFC 8484 MUST gaps for DoT and DoH |
| gNMI | Experimental | none declared |
| IKEv2 Engine | Experimental (partial) | RFC 4301 SPD/SAD gaps and partial rows, RFC 4303 ESP gaps, RFC 7296 remaining gaps (2 rows in standards/rfc/short/rfc7296.md) |
| IPsec EAP Authentication | Experimental (partial) | the RFC 5216 3DES cipher-suite MUST is not met, the RFC 5216 Section 5.3 SHOULD to retrieve missing intermediate certificates is not met (no Authority Information Access fetch; the `intermediate-certificate` list pre-configures them instead), RFC 3748 is Partial in the ledger with open defects in spec-ike-eap-rfc-defects |
| IPsec MOBIKE | Experimental (partial) | IPv6 and transport-mode peers do not advertise MOBIKE, kernels without XFRM_MSG_MIGRATE_STATE and CONFIG_XFRM_MIGRATE do not advertise it, the RFC 4555 ledger entry is Partial |
| IPsec NAT Traversal | Experimental (partial) | RFC 3948 Section 5.1 ESP port behind NAT is an open defect, NAT transport mode is not proven on the appliance kernel |
| IPv6 Router Advertisements | Experimental | none declared |
| IS-IS | Experimental (partial) | non-congruent IPv4 and IPv6 topologies (RFC 5120 Multi-Topology), SPF and LSP timers (plan/post-release/features/spec-isis-spf-lsp-timers.md) |
| IXP Route Server Dynamic Peers | Experimental (partial) | Dynamic-peer journal rows of 2026-08-12 and 2026-08-13 remain open |
| L2TPv2 BNG | Experimental (partial) | RFC 2661 MUST gaps open in the ledger, BGP announce and withdraw for subscriber routes are proven only with a synthetic producer, subscriber IPv6 remains a post-release extension |
| LAN DNS Resolver | Experimental (partial) | forwarding only: no recursion from the root (spec-dns-resolver-recursion), no DNSSEC validation (spec-dns-resolver-dnssec-validation), no DoT or DoH listener, no EDNS0 Client Subnet option (RFC 7871) sent or relayed upstream |
| MCP Integration | Experimental (partial) | RFC 9728 gaps (no jwks_uri, no resource response signing keys, no signed protected-resource metadata) |
| MPLS / LDP / RSVP-TE | Experimental (partial) | RSVP message validation (plan/post-release/features/spec-rsvp-message-validation.md), RFC 4090 one-to-one backup (plan/post-release/features/spec-mpls-9-rsvp-te-one-to-one-backup.md), RFC 2205 gap rows in standards/rfc/short/rfc2205.md, interop with RSVP-TE implementations other than freeRouter |
| OSPF | Experimental (partial) | RFC 3101 NSSA single ABR default producer and its interop scenarios (plan/post-release/features/spec-ospf-nssa-single-abr-producer.md), RFC 2328 and RFC 5340 obligations the ledger marks Partial |
| Path Identifier regeneration (RFC 7911) | Experimental | none declared |
| PATHS-LIMIT (draft-abraitis-idr-addpath-paths-limit-04) | Experimental | none declared |
| PPPoE Access | Experimental (partial) | PADI rate limiting and Service-Name filtering have unit coverage only, subscribers on the VPP provider are not rate limited: traffic-vpp refuses the shaper's upload policer and a CoA rate change is answered with a CoA-NAK |
| RADIUS admin AAA | Experimental (partial) | admin-session accounting is not implemented, EAP-TLS is not offered, RFC 3579 MUSTs are not all proven |
| RFC 1997 well-known community suppression | Experimental | none declared |
| RFC 7999 BLACKHOLE | Experimental (partial) | VPP backend proof, owed after the first release, which does not support VPP: a honored route becoming a VPP drop through the VPP backend (plan/post-release/features/spec-fib-nexthop-objects-vpp-metric.md, AC-11) |
| RFC 9774 AS_SET and AS_CONFED_SET deprecation | Experimental | none declared |
| RPKI ASPA Policy Enforcement | Stub-backed | none declared |
| RPKI Per-Peer Action | Experimental (partial) | RFC 8210 gap row in standards/rfc/short/rfc8210.md, invalid routes accepted under state policy (plan/release/fixes/spec-rpki-invalid-accepted-and-state-policy.md) |
| TACACS+ AAA | Experimental (partial) | PAP is the only authentication type |
| Typed-family NLRI discard (RFC 7606 Section 5.4) | Experimental (partial) | draft-ietf-bess-mup-safi remaining MUST gaps (25 rows in standards/rfc/short/draft-ietf-bess-mup-safi.md, including Section 3.1.3.1/3.1.4.1/3.1.5 TLV validation rules) |
| VRRP | Experimental (partial) | owner ARP RFC defects (plan/post-release/features/spec-vrrp-owner-arp-rfc-defects.md), VPP backend (plan/post-release/features/spec-vrrp-7-vpp.md), RFC 9568 obligations the ledger marks Partial |

### Daemon services

| Feature | Status | Scope gaps |
|---|---|---|
| AI-First Design | Experimental | none declared |
| API Commands | Experimental | none declared |
| Appliance Host Name | Experimental | none declared |
| Archive Pruning | Experimental | none declared |
| ASN to Regional Internet Registry | Experimental | none declared |
| Autonomous Anomaly Response | Experimental | none declared |
| Backend-Aware CLI Completion | Experimental | none declared |
| Backup and restore | Experimental | none declared |
| Behavioral Anomaly Detection | Experimental | none declared |
| CLI Commands | Experimental (partial) | declared commands without leaves (plan/release/fixes/spec-declared-commands-without-leaves.md) |
| CLI Default Output Format | Experimental | none declared |
| CLI Session Transcript | Experimental | none declared |
| Commit-Time Backend Capability Check | Experimental | none declared |
| Config Dependency Graph | Experimental | none declared |
| Config Schema Stamp | Experimental | none declared |
| Configuration Reload | Experimental (partial) | reload safety that depends on component-specific journals, privileged dataplane rollback evidence |
| Configuration | Experimental (partial) | live external plugin OnConfigVerify runs only inside daemon reload and commit transactions, full YANG conformance for bits, identityref, instance-identifier, leafref, deviation, if-feature and submodules remains tracked in plan/post-release/features/spec-config-yang-*.md |
| Connected Routes | Experimental | none declared |
| Connection Tracking Management | Experimental | none declared |
| Containers | Future | no maturity level declared yet: the runtime ships in the default builds, for Linux only |
| Control-Plane Policing (CoPP) | Experimental | none declared |
| Core Diagnostics | Experimental | none declared |
| Crash Capture | Experimental | none declared |
| Custom Value Validators at Startup and Reload | Experimental | none declared |
| Daemon Drain Before Stop | Experimental (partial) | RFC 8326 Section 4.1 receiver inbound LOCAL_PREF on received GRACEFUL_SHUTDOWN, RFC 8326 Section 4.3 per-neighbour maintenance drain and runtime undrain (plan/post-release/features/spec-runtime-drain-and-undrain.md), RFC 8326 Section 4 owner-approved deviation leaving Ze's own Loc-RIB LOCAL_PREF unchanged on stop drain, RSVP-TE RFC 5817 graceful shutdown (plan/post-release/features/spec-rsvp-te-graceful-shutdown-rfc5817.md) |
| Deactivate / Activate | Experimental | none declared |
| Don't Fragment probes | Experimental | none declared |
| Dynamic peer groups | Experimental | none declared |
| Environment Variables | Experimental | none declared |
| ExaBGP Compatibility | Experimental | none declared |
| FIB Dummy Backend | Experimental | none declared |
| Firewall | Experimental | none declared |
| Fleet Management | Experimental | post-release (not supported in the first release) |
| FlowSpec-to-Firewall Bridge | Experimental (partial) | RFC 8955 and RFC 8956 predicates the ledger marks Partial |
| Graceful Listener Migration | Experimental | none declared |
| Granular Debug | Experimental | none declared |
| Health Registry | Experimental (partial) | l2tp health check does not probe the kernel data plane |
| Host Inventory | Experimental | none declared |
| Host Resource Trends | Experimental (partial) | file descriptor, conntrack and disk rules, the kernel slab cache names, the fill pattern, history kept across a daemon restart, the host-trend health row, ze_host_trend metrics |
| Interactive Launcher | Experimental | none declared |
| Interfaces | Experimental | none declared |
| IPsec CLI and Diagnostics | Experimental (partial) | monitor vpn ipsec, the web page and the Prometheus gauges have no real-path test |
| IPsec Data Model | Experimental (partial) | close-action and dead-peer-detection action values all produce the same behavior, key-exchange ikev1 still negotiates IKEv2 |
| IRR BGP Import Filtering | Stub-backed | none declared |
| Kernel Routes | Experimental | none declared |
| Kernel Tunable Management | Experimental | none declared |
| Live Credential Revocation | Experimental | none declared |
| Local Audit Trail | Experimental | none declared |
| Login-Service Authorization | Experimental | none declared |
| Looking Glass | Experimental | none declared |
| Management Listener Exposure Guard | Experimental | none declared |
| Memory Lock | Experimental | none declared |
| Modular Deployment | Experimental (partial) | BGP-off plugin functional coverage (plan/post-release/engineering/spec-fixit-bgp-off-plugin-functional.md), idempotent deferred reapply at startup (plan/release/fixes/spec-startup-deferred-reapply-idempotency.md) |
| MRT Dump | Experimental | none declared |
| Named Service Listeners | Experimental (partial) | parse-time conflict check over a service whose server list is empty, which listens on its default endpoint |
| Netdata-compatible OS Telemetry | Experimental | none declared |
| Network instances | Future | one instance only: a named instance is refused at commit |
| Operational Report Bus | Experimental (partial) | functional coverage of most named sources, empty-bus shutdown observation (plan/release/validation/spec-finish-report-bus.md) |
| Outbound source-address | Experimental | none declared |
| Packet Capture and Decode | Experimental | none declared |
| Password Weakness Warning | Experimental | none declared |
| Path MTU diagnostic for IPsec tunnels | Supported | none declared |
| Per-protocol FIB withholding | Experimental | none declared |
| Persistent storage | Experimental | none declared |
| Pipe Output Limiting | Experimental | none declared |
| PKI Certificate Store | Experimental | none declared |
| Plugin-Declared Pipe Aliases | Experimental | none declared |
| Plugin Setup Results | Experimental | none declared |
| Plugins | Experimental (partial) | BMP Loc-RIB, redistribution claims scoped by readiness review |
| Policy Address Groups | Experimental (partial) | Live sourced-group consumption outside firewall terms is tracked in sibling post-release specs |
| Policy Routing | Experimental | none declared |
| Prefix-limit counting mode | Experimental | none declared |
| Protocol Event Capture and Replay | Experimental | none declared |
| Resolution CLI and Pipes | Experimental | none declared |
| REST/gRPC API | Experimental (partial) | API completion |
| Route Installation | Experimental (partial) | VPP backend proof, owed after the first release, which does not support VPP: kernel and VPP backends programming the same route set for the same RIB (plan/post-release/features/spec-fib-nexthop-objects-vpp-metric.md, AC-10) |
| Route Policy | Experimental | none declared |
| RPF Lookup | Experimental | none declared |
| Runtime Diagnostics | Experimental | none declared |
| Self-Documenting System | Experimental | none declared |
| Self-Update | Experimental | none declared |
| Service Source Access Lists | Experimental | none declared |
| SSH AI Assistant | Experimental | none declared |
| Static Routes | Experimental | none declared |
| Storage SMART Management | Experimental | none declared |
| Subscriber Session Model | Experimental | none declared |
| System Readiness (`ze doctor`) | Experimental | none declared |
| Tech-Support Bundle (`ze request support archive`) | Experimental | none declared |
| Third-Party Credits | Experimental | none declared |
| Traffic Control Lifecycle | Experimental | none declared |
| Traffic Feature Signals | Experimental | none declared |
| Traffic Monitor | Experimental | none declared |
| Traffic Usage | Experimental | none declared |
| Volumetric DDoS Detection and Mitigation | Experimental | none declared |
| VPP Firewall Backend | Stub-backed | none declared |
| VPP Traffic Control Backend | Stub-backed | none declared |
| Web Interface | Experimental | none declared |
| XFRM Interfaces | Experimental | none declared |

### Libraries

| Feature | Status | Scope gaps |
|---|---|---|
| IKEv2 Cryptographic Primitives | Experimental | none declared |
| IKEv2 Wire Format | Experimental | none declared |

### Development tools

| Feature | Status | Scope gaps |
|---|---|---|
| Chaos MCP | Supported | none declared |
| Chaos MRT Recording | Experimental | none declared |
| Development Activity | Experimental | none declared |
| Performance Benchmarking | Experimental | none declared |
| Published RFC conformance ledger | Experimental | none declared |

### Packaging

| Feature | Status | Scope gaps |
|---|---|---|
| Docker Support | Experimental | none declared |
| Installation | Experimental | none declared |
| netlab device | Experimental | none declared |

### Test infrastructure

| Feature | Status | Scope gaps |
|---|---|---|
| Interoperability Testing | Experimental | none declared |
| IPsec Interop Testing | Experimental | none declared |

## What does not work

### Not implemented

| Feature | Notes |
|---------|-------|
| BGP confederations (RFC 5065) | Ze reads the confederation segments of an AS path. It cannot be a member of a confederation. IETF [draft-ietf-idr-deprecate-as-set-confed-set](https://datatracker.ietf.org/doc/draft-ietf-idr-deprecate-as-set-confed-set/) deprecates the `AS_CONFED_SET` segment type. |
| BGP Route-Flap Dampening (RFC 2439) | Excluded by design, including opt-in support. |
| TCP-AO (RFC 5925) | Not implemented. Ze authenticates a session with TCP MD5. |
| Network instances (VRFs) | Ze runs one instance, `default`, in the kernel's main table. The `network { instance <name> { ... } }` grammar exists, and Ze refuses every configuration that declares a named instance. |
| EPE PeerAdj, PeerSet and SRv6 SIDs (RFC 9086) | Not implemented. `bgp-epe` allocates PeerNode SIDs only. |
| Demand mode BFD | Not implemented. Rarely deployed. |
| Seamless BFD (RFC 7880) | Not implemented. |
| External plugin filesystem discovery | External plugins must be configured. Built-in plugins auto-load by config roots, families, event types, and send types. |
| Multi-instance | One daemon per config file. |
| OSPF fast reroute in the forwarding plane | Not implemented. LFA and TI-LFA backups are computed and shown (`show rib ospf \| fast-reroute`) but not programmed into the kernel, so a primary failure recovers only at OSPF reconvergence. `doctor-fib-backup-not-programmed` counts such routes. See [OSPF](ospf). |

### Known rough edges

| Area | Issue |
|------|-------|
| ExaBGP compatibility | The bridge does not reproduce every ExaBGP behaviour. `./le test functional exabgp` runs every compatibility case and names the ones that fail. |
| macOS TCP MD5 | Returns "not supported" because the Darwin kernel lacks it. |
| Error messages | Some parse errors could point more precisely at the offending input. |
| Packaging | Versioned install layout (`<prefix>/bin/ze` launcher + `<prefix>/lib/ze/<release>/ze`), `package-managed` update backend, and `./le build release` (tarballs, `.deb`, signed `.rpm`, Homebrew formula, SPDX 2.3 binary SBOMs, signed update statements, and changelog) are implemented so operators can build packages from source; no prebuilt packages are published yet until the first release, and APT/DNF repository hosting remains post-first-release. |
| External ddos-detect | An external `ddos-detect` process never receives the rate feed and fails startup. Run it inside the daemon. |

## API stability

Nothing is stable. The configuration syntax, the JSON event format, the plugin IPC protocol, the CLI command names and output format, and the Go package APIs can all change without notice. Do not import Ze as a library.

## Should you use Ze today

If you are coming from ExaBGP and want to try the migration story, file issues: the feedback is genuinely useful. If you need a production BGP daemon, use BIRD, FRR, or OpenBGPd. The [Why Ze](why-ze) page has a fuller discussion of the trade-offs.

If you do use Ze, pin to a commit (there are no releases), run `./le verify current` before deploying any build, start with monitoring rather than route injection, keep ExaBGP as a fallback, and [file issues](https://github.com/ze-software/ze/issues) for anything that bites you.

## See also

- [What is Ze](what-is-ze).
- [Architecture](architecture).
- [Comparison](comparison) against other BGP daemons.

> Adapted from [main/docs/guide/status.md](https://github.com/ze-software/ze/blob/main/docs/guide/status.md) and [main/features/](https://github.com/ze-software/ze/tree/main/features).
