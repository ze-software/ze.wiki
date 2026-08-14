> **Pre-Alpha.** This page describes behavior that may change.

The full inventory of what Ze does. Not the narrative ("why this exists") or the comparison ("how it stacks up"), just the list. Use this page when you need to check whether a specific feature is present and whether it is built into the engine or provided by a plugin.

The in-tree [`docs/features.md`](https://github.com/ze-software/ze/blob/main/docs/features.md) is the canonical source. When this page and that one disagree, the in-tree page wins.

## BGP protocol

See [BGP peers](peers) for the configuration surface and the [comparison page](comparison) for the per-feature breakdown against other daemons.

| Area | Detail |
|---|---|
| Address families | 22, covering IPv4/IPv6 unicast, multicast, labelled unicast, VPN, FlowSpec, EVPN, VPLS, BGP-LS, MVPN, RTC, MUP, and SR-Policy. IPv4/IPv6 unicast and multicast are built into the engine; everything else ships as an `nlri` plugin. |
| Capabilities | Multiprotocol, 4-byte ASN, Route Refresh, Enhanced Route Refresh, ADD-PATH, PATHS-LIMIT, Extended Messages, Extended Next Hop, Graceful Restart, Long-Lived GR, BGP Role, Hostname, Software Version, Link-Local Next Hop. |
| Path attributes | ORIGIN, AS_PATH, NEXT_HOP, MED, LOCAL_PREF, ATOMIC_AGGREGATE, AGGREGATOR, COMMUNITY, ORIGINATOR_ID, CLUSTER_LIST, MP_REACH_NLRI, MP_UNREACH_NLRI, EXTENDED_COMMUNITY, LARGE_COMMUNITY, PREFIX_SID, AIGP (RFC 7311). |
| Route loop detection | AS loop (RFC 4271 section 9), ORIGINATOR_ID (RFC 4456), CLUSTER_LIST (RFC 4456). All three run before prefix-limit counting and silently treat the route as withdrawn. |
| UPDATE coalescing | Consecutive IPv4 unicast UPDATEs with identical attributes are merged into a single UPDATE message. |

## Configuration

| Feature | Detail |
|---|---|
| YANG-modelled | Every field, every CLI prompt, every web UI form comes from the same YANG schemas. |
| Atomic commit | Edit, diff, commit, rollback, commit confirmed with auto-rollback. Named archive blocks with triggers (commit, manual, daily, hourly), on-change detection, scheduler, RPC-triggered archival, and commit-revisions pruning. |
| Per-user drafts | Each user gets an independent editor session; drafts survive disconnection. |
| Hot reload | No daemon restart required for config changes. Session resets only when the underlying change demands it. Graceful listener migration on config reload for web, LG, REST, gRPC, MCP endpoints. Auto-reload config on web UI commit. |
| Prefix limits (RFC 4486) | Mandatory per-family per-peer maximum. Refuses to start without one. |
| Update groups | Automatic cross-peer UPDATE building deduplication, based on encoding context. |
| Keepalive timer | Configurable keepalive interval (RFC 4271 Section 10 MAY). Default 0 = hold-time/3 derivation. Non-zero overrides. Clamped to negotiated-hold/3 if peer negotiates a lower hold time. |
| Session resilience | TCP_NODELAY, DSCP CS6, graceful close, Send Hold Timer (RFC 9687), congestion extension for hold timer, bounded overflow pool with GR-aware teardown. |
| Deactivate/activate | Mark any node (container or leaf) inactive. Kept in the config file, skipped at apply time. |
| Config nop keyword | `nop` keyword in set format replaces `set` + `inactive:` for easier scripting. |
| Env var promotion | Aliases and deprecation support for env vars. Reactor tuning, L2TP auth/NCP, route server worker-queue-size, web UI mode, and log color promoted from env vars to YANG config leaves. |
| Granular debug | Persistent per-subsystem debug with toggle semantics, per-module flag/direction/scope filtering, named profiles (`ze debug profile save/list/delete`). Stored in `debug.zefs`. `show debug` queries live daemon state. |

## Interface management

`interface` plugin. Netlink on Linux, stdlib fallback elsewhere.

| Interface type | MAC required | Notes |
|---|---|---|
| `ethernet` | Yes | Physical ethernet interface. |
| `veth` | Yes | Virtual ethernet pair. |
| `bridge` | Yes | Bridge interface. |
| `dummy` | No | Virtual dummy interface. |
| `loopback` | No | Container, no key. |
| `pppoe` | No | PPPoE client interface. |

Static addressing (per-family `ipv4 { address ... }` / `ipv6 { address ... }` containers), DHCP client (with route/DNS/NTP discovery), interface monitoring, make-before-break migration with `ze interface migrate`, route-priority for configurable DHCP route metric, and IPv6 default route management from Router Advertisements. Named unit keys (string labels, not numeric IDs). Per-interface offload control (gso, gro, tso) and steering config. RPF check enum (strict, loose, disabled) replaces rp-filter integer. Per-interface rate tracking (1-second sampler with `show interface rate`, `monitor interface rate`, 12 `ze_interface_*` Prometheus gauges, web rate columns).

Additional interface types:

| Interface type | Notes |
|---|---|
| `tunnel` (gre, gretap, ipip, sit, ip6gre, ip6gretap, ip6tnl) | Full tunnel family support via netlink. |
| `wireguard` | WireGuard encrypted tunnels with peer reconciliation on reload. |
| `xfrm` | XFRM interface for route-based IPsec. Traffic routed through the interface is encrypted; traffic arriving on it is decrypted. |

VPP interface backend is also available (`interface { backend vpp; }`) for GoVPP-backed lifecycle, addressing, bridge, and monitoring.

Address changes are make-before-break: the new address is added before the old one is removed. A renumber *inside one subnet* therefore briefly makes the new address a Linux IPv4 secondary of the old, and Linux flushes every secondary of a subnet along with its primary, so the netlink backend enables `net.ipv4.conf.<device>.promote_secondaries` before such a removal. If the knob cannot be set, the removal fails naming the addresses that would have been destroyed rather than silently emptying the interface. IPv6 has no primary/secondary distinction and is untouched, as is the VPP backend. See [Configuring interfaces](configuration-interfaces).

First-hop redundancy: VRRP (`vrrp` plugin, compile-out `ze_vrrp`) implements RFC 9568 (VRRPv3, IPv4 and IPv6) by default and RFC 3768 (VRRPv2, IPv4 only) as a per-group opt-in. Groups live under an interface unit's address family. Each group gets its own virtual-MAC macvlan (`00:00:5e:00:01:{vrid}` / `00:00:5e:00:02:{vrid}`) so failover is transparent at L2, with gratuitous ARP / unsolicited NA on promotion, address-owner priority 255, preempt-delay, and `show vrrp` / `clear vrrp statistics`. Netlink backend only; interoperates with keepalived under QEMU. Experimental. See [VRRP](vrrp).

## Operator surfaces

| Surface | Transport | Auth |
|---|---|---|
| CLI | SSH, port 2222 by default. | User database with bcrypt passwords, SSH public keys (ed25519, RSA, ECDSA), ED25519 host key. |
| Web UI | HTTPS, port 3443 by default. Workbench V2 (default). | Same user database. Session cookies for browsers, Basic Auth for API clients. |
| Looking Glass | HTTP or HTTPS on its own configurable port (separate from the web UI). | None. Read-only by design. |
| MCP | HTTP on `127.0.0.1`, port must be specified. | Optional bearer token. Task-augmented tools/call, Apps resources. |
| REST API | Dedicated HTTP(S) server on port 8081 by default, `/api/v1/execute`, `/api/v1/commands`, typed config sessions, Swagger UI. | Bearer per-user or single token. |
| gRPC API | Dedicated server on port 50051 by default, `ze.api.v1.ZeService` + `ze.api.v1.ZeConfigService`, server reflection, built-in TLS. | Bearer metadata (same tokens as REST). |
| gNMI | gRPC Network Management Interface on port 9339 by default (env-gated `ze.gnmi.enabled`). Capabilities, Get, Set, Subscribe ONCE and STREAM. See [gNMI](gnmi). | Bearer token (constant-time compare), optional TLS. |

## Plugins

The list of built-in plugins, grouped by category. Full reference in [plugins](plugins).

| Category | Plugins |
|---|---|
| Storage | `bgp-rib` (N-way multipath best-path, multi-source protocol IDs), `bgp-adj-rib-in`, `bgp-persist`. |
| Policy | `bgp-rs` (with dynamic peers, RS-client, community filtering), `bgp-rr` (RFC 4456), `bgp-watchdog`, `bgp-healthcheck`, `bgp-filter-community`, `bgp-filter-community-match`, `bgp-filter-prefix`, `bgp-filter-aspath`, `bgp-filter-aspath-length`, `bgp-filter-modify` (set/inc/dec local-pref/MED/AIGP, community add/remove), `bgp-filter-remove-private-as`, `bgp-filter-irr` (IRR-based prefix filtering with AS-SET expansion and periodic refresh), `bgp-redistribute`, `loop`, `bgp-role`, `policy-routes`. |
| Resilience | `bgp-gr`, `bgp-route-refresh`. |
| Validation | `bgp-rpki` (RFC 6811 ROA origin validation with a configurable per-state action reject/log-only/accept plus per-peer/group override, automatic re-validation of installed routes on VRP change, ASPA path verification, RTR v2 RFC 9582), `bgp-rpki-decorator`. |
| Capabilities | `bgp-aigp` (RFC 7311), `bgp-hostname`, `bgp-llnh`, `bgp-softver`. |
| Protocol | `bfd` (RFC 5880, auth, echo mode), `bgp-bmp` (RFC 7854, Adj-RIB-Out RFC 8671, Loc-RIB RFC 9069, looking glass integration). |
| Address families | `bgp-nlri-vpn`, `bgp-nlri-evpn`, `bgp-nlri-flowspec`, `bgp-nlri-ls`, `bgp-nlri-labeled`, `bgp-nlri-vpls`, `bgp-nlri-mvpn`, `bgp-nlri-rtc`, `bgp-nlri-mup`, `bgp-nlri-srpolicy`. |
| Subsystems | `l2tp` (RFC 2661, PPP, BNG, RADIUS, shaping, CQM, web UI), `pppoe` (RFC 2516, AC + client), `firewall` (nftables + VPP, global-options, FlowSpec bridge), `traffic` (tc/VPP), `ntp`, `sysctl`, `tacacs` (RFC 8907), `static`, `vrrp` (RFC 9568/3768, virtual-MAC macvlan, compile-out `ze_vrrp`), `dhcpserver` (multiple named ranges), `kernel`, `flowspec-firewall` (FlowSpec-to-nftables bridge), `cos` (802.1p QoS maps and class-of-service profiles, dynamic per-subscriber CoS via RADIUS). |
| Security | `ipsec` (native IKEv2 in Go, XFRM dataplane), `pki` (X.509 certificate store, health monitoring, Prometheus metrics). |
| Provisioning | `tftpserver` (RFC 1350), `imageserver` (HTTP image server with Range support). |
| Infrastructure | `interface`, `fib-kernel`, `fib-vpp` (GoVPP, MPLS), `fib-p4`, `iface-dhcp`, `iface-vpp`, `rib` (system RIB, unified Loc-RIB), `host` (inventory, SMART, tuning), `vpp`. |

## IPsec VPN

Native IKEv2 implementation in Go. No external IKE daemon.

| Feature | Detail |
|---|---|
| IKEv2 (RFC 7296) | Full IKE_SA_INIT, IKE_AUTH, CREATE_CHILD_SA, INFORMATIONAL exchange support. |
| Connection roles | Initiator (dial out) and responder (accept an unsolicited IKE_SA_INIT, answer IKE_AUTH, act as the EAP authenticator, install the first Child SA). |
| Proposals | AES-CBC, AES-GCM (128/256), ChaCha20-Poly1305. DH: MODP 2048/3072/4096/8192, ECP 256/384/521. PRF: SHA-256/384/512. |
| Authentication | PSK, X.509 certificates, EAP-MSCHAPv2, EAP-TLS (as EAP server). |
| NAT-T (RFC 3948) | Automatic NAT detection, UDP encapsulation on port 4500, keepalive. |
| DPD | Dead Peer Detection via INFORMATIONAL exchange. |
| Rekeying | Real on-the-wire CREATE_CHILD_SA rekeying for both Child SA and IKE SA, make-before-break, collision handling. |
| MOBIKE (RFC 4555) | Address update on interface change. |
| Virtual IP pool | Remote-access server assigns addresses from a configured pool. |
| XFRM dataplane | Route-based IPsec via XFRM interfaces. |
| Interop testing | Docker-based interop tests against strongSwan 5.9.14. |
| CLI | `show vpn ipsec sa`, `show vpn ipsec status`, `show vpn ipsec peer`, `clear vpn ipsec sa`, `monitor vpn ipsec`. |
| Health | IPsec component in health registry. Prometheus metrics. |

## PKI certificate store

| Feature | Detail |
|---|---|
| Certificate management | X.509 certificates, private keys, CA certificates loaded from PEM files. |
| TLS integration | Serves TLS certificates for web UI and gRPC API. |
| Health monitoring | Certificate expiry warnings (30 days) and errors (expired). |
| Prometheus metrics | `ze_pki_certificate_expiry_seconds`, `ze_pki_certificate_valid`. |
| CLI | `show pki certificates`. |

## BFD

Bidirectional Forwarding Detection (RFC 5880/5881/5882/5883). Sub-second failure detection.

| Feature | Detail |
|---|---|
| Single-hop (RFC 5881) | GTSM TTL=255, SO_BINDTODEVICE, per-session timers. |
| Multi-hop (RFC 5883) | UDP 4784, min-TTL gate, loopback peering. |
| Authentication (RFC 5880 S6.7) | Keyed MD5, meticulous keyed MD5, keyed SHA1, meticulous keyed SHA1. |
| Echo mode (RFC 5880 S6.4) | Single-hop only, async slow-down. |
| BGP peer opt-in | `bfd { }` inside `bgp peer connection`. RFC 9384 Cease subcode 10 on BFD Down. |
| Named profiles | Bundles of timer and feature parameters, shared across sessions. |
| Standalone sessions | Pinned sessions for gateway or tunnel monitoring. |
| Prometheus metrics | `ze_bfd_sessions`, `ze_bfd_transitions_total`, `ze_bfd_detection_expired_total`, `ze_bfd_tx_packets_total`, `ze_bfd_rx_packets_total`. |

## BMP

BGP Monitoring Protocol (RFC 7854) in both directions.

| Feature | Detail |
|---|---|
| Receiver | Accepts BMP feeds from routers. Parses all 7 message types. Configurable listener endpoints. |
| Sender | Streams to collectors. Peer Up/Down, Route Monitoring (pre-policy and post-policy), Statistics, Initiation, Termination. |
| Adj-RIB-Out (RFC 8671) | Sender wraps sent UPDATEs as post-policy Route Monitoring with O+L flags. |
| Loc-RIB (RFC 9069) | `loc-rib true` on the sender streams local RIB best-path changes as Route Monitoring with a Loc-RIB peer header (Peer Type 3): one Peer Up per RIB instance, a full-table replay on enable, Peer Down on shutdown. Communities and LOCAL_PREF are absent (best-change feed limit). |
| Looking glass integration | BMP-monitored routes visible in dedicated LG endpoints under "bmp" protocol namespace. |
| CLI | `ze show bmp sessions`, `ze show bmp peers`, `ze show bmp collectors`, `ze show bmp rib`. |

## L2TP/PPP

Native L2TPv2 (RFC 2661) BNG subsystem.

| Feature | Detail |
|---|---|
| Tunnel FSM | SCCRQ/SCCRP/SCCCN handshake, CHAP-MD5 tunnel auth, tie-breaker resolution. |
| Session FSM | ICRQ/ICRP/ICCN, OCRQ/OCRP, CDN/WEN/SLI. |
| Roles | LNS (answering) and LAC (initiator): dials tunnels, drives the SCCRQ/SCCRP handshake with mutual CHAP-MD5, adopts the peer Assigned Tunnel ID, and places incoming and outgoing calls. |
| PPPoE relay | Relays a PPPoE subscriber into an L2TP incoming call (LAC role) via a kernel channel bridge instead of terminating PPP locally. xl2tpd interop. |
| PPP | LCP, PAP, CHAP-MD5, MS-CHAPv2, IPCP, IPv6CP. Periodic re-auth. |
| Kernel data plane | `l2tp_ppp` via netlink. |
| RADIUS | Authentication and accounting. CoA/DM listener. Configurable source address. |
| Traffic shaping | TBF/HTB qdisc on pppN interfaces, per-session rates via RADIUS or config. |
| CQM | Firebrick-style per-session event ring and 24h sample buckets. |
| Session observer | Event namespace, CQM sampler. |
| Prometheus metrics | L2TP session, CQM, and RADIUS counters. |
| Web management UI | Sessions, CQM chart, event timeline, disconnect. |
| Redistribute | Subscriber /32 and /128 routes into BGP via `bgp-redistribute`. |
| Control message priority | Priority queue in the reliable engine send queue for time-sensitive control messages. |
| CLI | `show l2tp tunnels/sessions/statistics`, `l2tp tunnel/session teardown`, `request l2tp outgoing-call remote <name> called <number>`. |

## PPPoE

RFC 2516 PPPoE access concentrator (alternative to L2TP for direct-attach subscribers).

| Feature | Detail |
|---|---|
| Discovery | PADI/PADO/PADR/PADS/PADT with AC-Cookie, service-name filtering. |
| PPP driver | Shared with L2TP: LCP, auth, IPCP/IPv6CP, pool, shaper. |
| Security | HMAC-SHA256 AC-Cookie, PADI rate limiting, MAC binding. |
| Concurrent | Runs alongside L2TP on the same daemon. |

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
| NSSA (RFC 3101) | Local external redistribution via Type 7 / NSSA-LSAs. Highest-Router-ID translator election (`translate-role candidate/always/never`, `stability-interval`), Type 7 to Type 5 translation, optional Type 7 default. |
| AS-external / ASBR | Type 5 (IPv4), AS-External-LSA `0x4005` (normal IPv6), NSSA-LSA `0x2007` (NSSA IPv6). E1/E2 metric types. `default-information originate` (with `always`). Bidirectional BGP redistribution (`import ospf` / `destination ospf`). |
| OSPFv3 Link-LSAs | Per-link link-scoped LSDB carrying link-local address and routable IPv6 prefixes. |
| Authentication | Per-interface named key chains. AuType 0/1/2/3 (RFC 2328/5709/7474): simple, keyed-MD5, HMAC-SHA-1/256/384/512, extended sequence. Constant-time compare, replay protection. |
| Route install | Selected routes via shared Loc-RIB to sysrib to fibkernel, admin distance 110. |
| Web UI | `/ospf` (process/neighbor), `/ospf/database` (LSDB, SSE live). |
| CLI | `show ospf` tree (instance, neighbor, interface, database, route, spf, border-routers, graceful-restart, segment-routing, te-database, ldp-sync, virtual-links; `show ospf ipv6` for OSPFv3); `clear ospf process/neighbor/counters`. |
| Segment Routing | SR-MPLS prefix-SID and adjacency-SID origination and reception, SRGB, inter-area, OSPFv3 SR, and TI-LFA backup computation. |
| Traffic engineering | TE opaque LSAs and a traffic-engineering database (TED) of link attributes and bandwidth. |
| Fast reroute | LFA and TI-LFA loop-free-alternate backup next-hops. |
| Graceful restart | Restart signaling and helper mode for OSPFv2 and OSPFv3. |
| LDP-IGP sync | Holds a link's metric high until LDP is ready, avoiding black holes during convergence. |
| Virtual links | Transit-area virtual links to a discontiguous backbone (OSPFv2 and OSPFv3). |
| Network types | NBMA and point-to-multipoint in addition to broadcast and point-to-point. |
| Multi-instance | Multiple independent OSPF instances on one daemon. |
| BFD | Per-interface BFD-triggered fast neighbor teardown. |
| OSPFv3 IPsec | AH/ESP authentication of OSPFv3 adjacencies via XFRM. |

## IS-IS

Native IS-IS link-state IGP (ISO/IEC 10589, RFC 1195). `isis` plugin.

| Feature | Detail |
|---|---|
| Link-state IGP | L1/L2 levels, NET addressing, broadcast (DIS + pseudo-node) and point-to-point circuits, LSDB flooding with SNP sync, Dijkstra SPF, ECMP, wide metrics only (RFC 5305). |
| Dual-stack | IPv6 over the same instance (RFC 5308, single-topology): one adjacency carries IPv4 + IPv6 on a shared SPF tree. No RFC 5120 Multi-Topology. |
| Authentication | Cleartext, HMAC-MD5 (RFC 5304), HMAC-SHA (RFC 5310) via Authentication TLV 10. Named key-chains, `$9$`-encoded secrets, hitless rotation, authenticated purges. |
| Redistribution | Single `isis` source/consumer, both directions, IPv4 (TLV 135) and IPv6 (TLV 236). Loop-prevention auto-rejects IS-IS self-import. |

## MPLS and traffic engineering

| Feature | Detail |
|---|---|
| Kernel MPLS FIB | BGP labeled-unicast routes programmed into the Linux MPLS FIB (label push via netlink lwtunnel). 20-bit label / 16-deep stack validation. `net.mpls.platform_labels` and per-interface `mpls { enable }` (`net.mpls.conf.<iface>.input`) sysctls. `ze doctor` kernel-module check, `ze_fibkernel_mpls_*` metrics, `show mpls forwarding`. See [MPLS / LDP / RSVP-TE](mpls). |
| LDP (RFC 5036) | UDP multicast discovery, TCP session FSM, label information base. `ldp` component. |
| RSVP-TE (RFC 3209/2205) | Control plane over raw IP (protocol 46): PATH/RESV for ingress/transit/egress, ERO explicit routing, per-interface bandwidth admission with PathErr, soft-state refresh, PathTear, make-before-break (SE). `rsvp-te` plugin. See [RSVP-TE](rsvp-te). |
| Fast Reroute (RFC 4090) | Facility backup: a tunnel's `fast-reroute { backup facility }` pre-signals protection; a PLR redirects the protected LSP onto a configured `bypass { }` (2-label stack push) on link or node failure, keeps the LSP up, sends a PathErr Notify, and the head-end re-optimizes make-before-break. `show rsvp-te fast-reroute`. See [RSVP-TE](rsvp-te). |
| Dataplane ownership | LDP and RSVP-TE emit push/swap/pop entries on the `mpls-fib` event bus; `fib-kernel` programs them and remains the single kernel-FIB owner. |
| SRv6 Prefix-SID (RFC 9252, RFC 8669) | PREFIX_SID attribute parse/transposition for VPN and EVPN families, EBGP opt-in filtering, Linux SEG6 and VPP SR-steering FIB programming (ingress PE). See [SRv6](srv6). |

## Firewall and traffic control

| Feature | Detail |
|---|---|
| Firewall (nft) | Stateful packet filtering with nftables backend. Expression lowering, conntrack. Named sets with timeout. Global-options sysctl convenience mappings. Masquerade port mapping and flags. FlowSpec-to-firewall bridge (`flowspec-firewall` plugin). |
| Firewall (VPP) | VPP ACL classify pipeline. NAT44-ED (SNAT, DNAT, masquerade). SetMark, Limit actions. |
| Traffic control | Per-interface queueing disciplines. HTB, TBF, FQ, netem (tc backend). Policers (VPP backend). Original-qdisc snapshot/restore. |
| Backend gate | Commit-time rejection of unsupported features via `ze:backend` YANG extension. |
| CLI | `show firewall`, `show traffic-control`, `clear` verb. |

## VPP data plane

| Feature | Detail |
|---|---|
| Process lifecycle | Startup, crash recovery (exponential backoff), DPDK NIC binding, GoVPP connection. |
| FIB programming | `fib-vpp` installs best routes via GoVPP binary API. Replays RIB on reconnect. MPLS label programming from labeled unicast. |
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
| Local users | Multi-user YANG login, bcrypt passwords, ED25519 host key. `ze passwd` command. |
| SSH public keys | Per-user multi-key support. ssh-ed25519, ssh-rsa, ecdsa-sha2-nistp{256,384,521}. |
| TACACS+ (RFC 8907) | PAP authentication, priv-lvl mapping to local authz profiles, accounting. Local bcrypt fallback. |
| RADIUS (RFC 2865) | PAP operator authentication (SSH, web, MCP) in the AAA chain: reply-attribute to authz-profile mapping (default Filter-Id). A reject stops the chain, unreachable falls through to local. Separate from the L2TP subscriber RADIUS path. |
| AAA chain | Pluggable backend registry (VFS-shaped). RADIUS priority 50, TACACS+ priority 100, local bcrypt priority 200. |
| Web RBAC | Read-only web sessions gated (403) from the admin console and config editor; web login runs through the AAA chain. Config download and upload with commit-equivalent validation. |
| Junos format | `$9$` encrypted passwords supported in config. |

## System

| Feature | Detail |
|---|---|
| NTP client | System clock synchronization with clock readiness gate for interfaces. NTP diagnostics with `show ntp` and Adjtimex slew mode. |
| Sysctl profiles | Named profiles (dsr, router, hardened, multihomed, proxy) for interface units. Three-layer precedence. |
| Host inventory | Hardware inventory library, `show host` CLI surface. SMART health monitoring. Hardware tuning engine. |
| Static DNS | System nameserver config, resolver unification. |
| System reboot | `system reboot` for gokrazy/Linux appliances. |
| Conntrack | Conntrack helper management. Per-helper enable/disable under `system { conntrack { ... } }`. Helpers: ftp, h323, sip, pptp, tftp, sane, irc, amanda, netbios-ns, snmp, nfs, sqlnet. |
| Serial console | Serial console configuration under `system { serial-console { ... } }`. Baud rate, data bits, stop bits, parity. |
| Self-update | Periodic version check with optional automated download, SHA-256 verification, atomic binary replacement via rename with `.prev` rollback. Fleet-scale: deterministic spread scheduling, maintenance windows, server-side pause. CLI: `update system firmware {check,download,apply,restart,rollback}`. Server: `ze update-serve`. |
| System readiness | `ze doctor` offline pre-start checks: runtime platform detection (gokrazy, systemd, container, plain-linux, darwin) with capability probing, config syntax, TLS certs, VPP socket/configured-socket, BGP MD5, IPsec path, kernel modules, interfaces, SSH host key, listener conflicts, plugins, storage integrity, disk space, DNS resolver, clock skew, NTP/RPKI/BMP/writable checks, random-seed persistence, machine-id. `--json` output with stable diagnostic codes. `ze explain <code>` for remediation. |
| Tech-support bundle | `ze support` offline archive generator with 20 pure-Go modules (no shell-outs, gokrazy-safe): version, doctor, host, platform, config (sanitized), crashes, disk, interfaces, routes, neighbors, env, sysctl, runtime, dmesg, sockets, kernel modules, conntrack, file descriptors, DNS, firewall. `--module`/`--exclude`/`--since`/`--sensitive`/`--reason`/`--json`. Archive: `ze-support-<hostname>-<timestamp>.tar.gz`. |
| Debug flags | Granular debug with toggle semantics, per-module flag/direction/scope filtering, named profiles (`ze debug profile save/list/delete`). Stored in `debug.zefs`. `show debug` queries live daemon state. Hierarchical prefixes (`ze debug bgp` covers `bgp.*`). `ze format` provides offline pipe formatting (json, table, match, count, resolve) for any command output. |
| Audit trail | Structured local audit log for config commit/discard, daemon reload, and failed authentication across SSH, web, REST, gRPC, MCP, CLI, system. `show audit` filters by action, actor, surface, time, count. Disk-backed JSON-lines (file configs) or memory-only (stdin configs). See [Audit](audit). |
| Health registry | `show health` and `/health` HTTP endpoint. Per-component status (bgp, fib, firewall, iface, plugins, vpp, ipsec, pki, l2tp). HTTP 503 when any component is down. |
| Crash capture | Automatic stderr redirect captures panic stack traces. Forwarded to syslog and persisted to crash files with ring buffer context. CLI: `show crashes`, `show crashes latest`. |
| Config schema stamp | Schema version stamp in config files with downgrade recovery. |
| Build-time feature gates | Thirty-six subsystems compile out via `ze_<feature>` build tags: the BGP engine (`ze_bgp`) and BMP/MRT, every routing protocol (OSPF, IS-IS, LDP, RSVP-TE, BFD, VRRP, MPLS), the BNG (`ze_l2tp`), IPsec (`ze_ike`), RADIUS, TACACS+, VPP, every management and API surface (SSH, web, looking glass, gNMI, MCP, REST, gRPC, telemetry), and the service plugins (DHCP, NTP, AS112, GeoDNS, PXE, flow export, traffic usage, anomaly, DDoS, CoS, CoPP, policy routing, ExaBGP bridge). Declared once in `feature-gates.txt`; a config selecting a compiled-out subsystem is rejected as unknown. See [Building](building#feature-gates). |
| Startup resilience | Unreachable external services (NTP, RADIUS CoA, managed hub) never block boot or a config commit; a missing physical interface is skipped, not fatal. |
| Config graph | `ze config graph` for config dependency analysis. |
| Gokrazy appliance | TLS cert caching, management proxy, zefs bootstrap, kmsg logging, DHCP-auto discovery. Appliance builder with init, build, push, config-push, export/import. |
| Docker | Two images: `ze:latest`, a static binary on a scratch base (119 MB), built by `make ze-docker`, and `netlab/ze:latest`, an Alpine image with `tini` and `iproute2` (137 MB) for netlab and containerlab, built by `make ze-docker-lab`. Compose support. See [netlab](netlab). |
| Local install | `ze install local`: copies the binary to an FHS prefix, sets up a systemd unit (auto-detected), scaffolds the config directory. `ze service install/uninstall` manages the unit separately. `ze uninstall` reverses it (`--purge` removes config). |
| Zero-touch provisioning | `ze install remote`: PXE-based bare-metal provisioning. Forks `ze -` to run DHCP+PXE (options 43/60/66/67/93, BIOS/UEFI bootfile), TFTP (RFC 1350), and HTTP image server (Range). A pure-Go PID-1 installer initrd (a single static binary, no busybox shell) PXE-boots, downloads the gokrazy image over HTTP, writes the first non-removable disk, injects zefs onto partition 4, reboots. Boot-NIC pinning, DHCP recovery, MAC-pinned recovery, and an admin-password-gated rescue shell. Bootstrap mode: zefs-but-no-config boots DHCP client on every ethernet NIC plus SSH. |
| Config management interfaces | gNMI server (`environment { gnmi {} }`, default port 9339, env-gated) for YANG-modeled config via Capabilities/Get/Set/Subscribe. See [gNMI](gnmi). |
| ZeFS integrity | Per-record CRC32c checksums, in-place writes, `ze data check`/`ze data repair` CLI. |
| Remote credentials | Per-service SSH credential storage in ZeFS. `ze remote` CLI for remote operations. |

## Observability

| Feature | Where |
|---|---|
| Prometheus metrics | `telemetry { prometheus { ... } }`. Peer state, message counters, prefix counters, forward-pool utilisation, connection timing histograms, plugin health. Basic auth support. |
| Runtime metrics | Go runtime and process collectors (`go_*`, `process_*`) on the Prometheus endpoint, plus AS_PATH-loop-reject and ASPA-validation-outcome counters. |
| DDoS and anomaly | `show ddos status/incidents`, `show anomaly detect`, `show anomaly shape`, `show traffic-feature`, `show traffic usage`. Incident confidence scoring and the neutral traffic-feature facts layer both families read. |
| Host metrics | `ze_host_*` namespace: memory, CPU, ECC, NIC speed/carrier, thermal, storage. |
| OS metrics | Netdata-compatible collectors: CPU, memory, network, disk, conntrack, IPv6, softirqs, sockstat6. |
| Flow export | sFlow v5, NetFlow v9 (RFC 3954), IPFIX (RFC 7011) over UDP. tc/psample packet sampling, conntrack per-flow records, optional BGP next-hop enrichment. `show flow-export [<collector>]`, `ze_flowexport_*` metrics. See [Flow Export](flow-export). |
| Structured logging | JSON output, hierarchical per-subsystem levels, runtime-configurable. Slog ring buffer query. |
| Live event stream | `ze cli monitor event`, pipeable to `| json`. |
| Live peer dashboard | `ze cli monitor bgp`. Auto-refreshing two seconds, sortable. |
| Operational report bus | `ze show warnings`, `ze show errors`. Cross-subsystem state and event surface, login banner reads the same source. |
| Core diagnostics | 11 built-in diagnostic commands replacing ss, dmesg, lsof, dig, nc, traceroute, mtr, ping, tcpdump, pprof on gokrazy appliances. Internal ICMP engine for ping and traceroute (no OS shell-out). `show system sockets`, `show system kernel-log`, `show system goroutines`, `show tcp-check`, `show traceroute`, `show system file-descriptors`, `show system profile` (cpu/heap pprof), `show system memory-map`, `show capture interface` (AF_PACKET live capture with BPF filters). |
| Live monitoring | `monitor ping` (continuous ICMP with live stats), `monitor traceroute` (mtr-style continuous trace with `\| log \| origin` and `\| log \| resolve` enrichment), `monitor system netlink` (kernel route/link/address change stream), `monitor interface rate` (per-interface rate tracking). |
| DNS diagnostics | `show dns lookup` (resolution), `show dns cache list/stats/record` (cache inspection), `clear dns cache` (selective delete and flush). |
| Runtime diagnostics | FSM history rings, capture rings (BGP, L2TP, BFD), VPP trace, pcap export. RPF lookup (LPM on Loc-RIB for multicast PIM-SM upstream next-hop resolution). |
| Component health | `/health` endpoint, per-component status registry (bgp, fib, firewall, iface, plugins, vpp, ipsec, pki, l2tp). |
| MRT recording | Daemon-side MRT recording (RFC 6396) with three independent streams (updates, all messages, periodic TABLE_DUMP_V2 RIB snapshots). YANG config, per-peer and direction filtering, extended timestamps (BGP4MP_ET), add-path aware, on-demand CLI dump via `request mrt dump-rib`, strftime file rotation, async non-blocking writes. See [MRT Analysis](mrt-analysis). |
| MRT analysis | Standalone `ze-analyze` tool. Downloads from RIPE RIS and RouteViews, runs density, attribute, community, and AS_PATH suffix sharing analyses. Additional commands: show, routes, inject, replay, convert (pcap/json), export (BMP), record (BMP-to-MRT), serve (MRT-to-BGP), statistics, filter (peer/ASN/prefix/AS-path regex/community regex). HTTP URLs accepted as input. |
| Chaos MRT recording | `--mrt-file` flag on `ze-chaos` produces standard BGP4MP MRT records from chaos peer events. |
| Benchmarking | `ze-perf` cross-implementation latency benchmark. OpenBGPd added as 8th DUT. |

## Chaos testing

| Feature | Detail |
|---|---|
| In-daemon chaos | `--chaos-seed` and `--chaos-rate` flags inject faults at runtime. Deterministic with a fixed seed. |
| Orchestrator | `ze-chaos` runs mock peers, validates protocol properties, and records runs to NDJSON. |
| Dashboard | Live HTMX web dashboard with peer table, property badges, and interactive controls. |
| Event logs | Record, replay, and shrink failing runs. |
| Properties | Convergence deadline, route consistency, no duplicate routes, hold timer enforcement, message ordering. Per-family convergence. |
| Action types | 6 parameterized chaos action types (v2): configurable fault injection with per-action parameters. |
| MCP server | MCP integration for AI-driven chaos testing. Watchdog consumer. |

## Developer surfaces

| Feature | Detail |
|---|---|
| Self-describing | `ze help --ai` (grouped by sections), `ze help command` (self-documenting command catalog, also `--json`), `ze schema list`, `ze env list`, `ze --plugins`. Unified verb-first grammar for all commands. Backend-aware completion filtering. `ze help --json` for structured output. `ze format` for offline pipe formatting (json, table, match, count, resolve). `ze validate` post-verify config check. |
| Plugin SDK | Go SDK for in-tree plugins, line-protocol SDK for external plugins in any language. Plugin `internal` keyword for declaring in-process built-in plugins in config. |
| ExaBGP migration | `ze config migrate` converts configs, `ze exabgp plugin` runs existing scripts unchanged. |
| `ze bgp decode` / `ze bgp encode` | Offline BGP message codec. |
| Fuzz testing | Every external-input parser has a fuzz harness. |
| Interop testing | 30+ Docker-based scenarios against FRR, BIRD, GoBGP, OpenBGPD, FreeRtr, and Rust implementations. |

## Testing surface

| Kind | Count or scope |
|---|---|
| Unit tests | 18,000+ test functions. |
| Functional tests | 700+ .ci files. Config parsing, wire encoding, plugin behaviour. Per-step trace output, unified parallel scheduling. |
| Fuzz harnesses | 121 fuzz targets. Every external-input parser. |
| Chaos scenarios | Configurable, deterministic, with event-log replay and shrinking. MRT recording output. |
| Interop suite | Docker scenarios against FRR, BIRD, GoBGP, OpenBGPD, FreeRtr, and Rust implementations. |
| Mutation testing | gomu integration for multi-package mutation testing. |
| RFC requirement gate | `make ze-rfc-check` (part of `make ze-verify`). 138 RFCs enrolled; every MUST-level requirement of an enrolled RFC is bound to a positive and negative tagged test or a reasoned annotation. `ai/RFC-REQUIREMENTS.md` is the generated requirement-to-test ledger and backlog; `/ze-rfc-audit` checks the tests enforce the letter and spirit. See [RFC Implementation](rfc-implementation). |
| QEMU integration | Full test suite in a single QEMU Linux VM with host-compiled binaries. |

## DDoS mitigation

Automatic volumetric DDoS detection and surgical mitigation. See [DDoS Mitigation](ddos).

| Feature | Detail |
|---|---|
| Detection triggers | Per-source packet-rate (PPS) and bandwidth (BPS) p99 baselines. The BPS trigger catches low-packet, high-volume amplification (NTP, memcached, CLDAP). |
| Baseline persistence | Baselines are saved and restored across restarts, so a reconfigure does not re-warm from scratch. |
| Incident confidence | Each incident carries a 0-100 confidence score, shown in `show ddos incidents`. |
| Characterization | Attack-family classification from live traffic stats, with an on-demand conntrack dump on detect (appliance nf_conntrack init). |
| Direction-aware mitigation | Box-local victims dropped at INPUT, transit victims dropped at FORWARD or blackholed upstream via FlowSpec. |
| Traffic policy | One allow/deny policy (default-action plus prefix-keyed rules, longest-prefix match, per-rule source/destination match and detection/mitigation scope) replaces per-responder allowlists. |
| FlowSpec origination | Wired end to end with the `announce flowspec` verb. |
| Flowtriq reporting | Incident export to a Flowtriq collector. |
| Control-plane protection | GTSM / TTL-security (RFC 5082), CoPP policing on TCP/179, egress CS6 scheduling. |
| Plugins | `ddos-detect-flow-source`, `ddos-observe`, `ddos-local`, `ddos-flowspec`, `ddos-flowtriq`, `copp-input-chain`. |

## Anomaly detection

Behavioral anomaly detection, a separate domain from volumetric DDoS. See [Anomaly Detection](anomaly).

| Feature | Detail |
|---|---|
| Detector | Report-only per-source pattern-of-life: fan-out, out/in ratio, destination-port entropy, new-peer and rare-port activity, coarse beaconing. `show anomaly detect`. |
| Scoring | Self-deviation plus cohort rarity, correlated into a single incident with a confirm/clear lifecycle. |
| Poisoning guards | Freeze-learn (a sustained attack cannot train the baseline) and no first-sight false positive for a never-seen source. |
| Responder | Shadow-first per-source firewall rate-limits with per-entity arming, timed auto-revert, a blast-radius cap, a kill switch, and an allowlist. `show anomaly shape`. |
| Facts layer | The neutral traffic-feature facts layer that both DDoS and anomaly read, surfaced via `show traffic-feature`. |
| Plugins | `anomaly-detect-feature-source`, `anomaly-shape-firewall`. |

## DNS

Authoritative DNS services and resolver validation. See [AS112 DNS](as112).

| Feature | Detail |
|---|---|
| AS112 anycast | RFC 7534/7535 sink for misdirected reverse-DNS (RFC 1918, link-local) and the EMPTY.AS112.ARPA DNAME zone. Watchdog-gated BGP origination of the covering prefixes with an operator-chosen origin AS (default 112). FRR and BIRD interop tested. |
| GeoDNS | Authoritative per-source-IP DNS server on the shared DNS harness. |
| Encrypted transports | DoT (RFC 7858) and DoH (RFC 8484) listeners for AS112 and GeoDNS, sharing the same authoritative answer policy as cleartext. |
| DNSSEC validation | Stub-resolver DNSSEC modes (off, permissive, strict): strict fails closed on a broken chain, permissive fails open. `ze resolve dns --dnssec`. |
| Plugins | `as112`, `geodns`. |

## See also

- [Comparison](comparison) for how these features line up against other BGP daemons.
- [What is Ze](what-is-ze) for the narrative view.
- [Status](status) for what actually works today.
- [In-tree features](https://github.com/ze-software/ze/blob/main/docs/features.md) for the authoritative list.

> Adapted from [main/docs/features.md](https://github.com/ze-software/ze/blob/main/docs/features.md).
