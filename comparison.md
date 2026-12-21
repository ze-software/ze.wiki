> **Pre-Alpha.** This page describes behavior that may change.

This page summarises how Ze lines up against the other open-source BGP daemons. The full feature matrix (over 100 rows across address families, protocol features, policy, security, monitoring, API, operations, and best-path selection) is in the in-tree [comparison.md](https://github.com/ze-software/ze/blob/main/docs/comparison.md). The maintainer keeps it up to date and the rendered HTML version is built from the same markdown source. What follows is the wiki view: short, opinionated, and pointed at the questions an operator asks before picking a daemon.

The in-tree page carries this disclaimer and so does this one: every project listed below is under active development. Verify against the project's own documentation before making decisions. The numbers and "Yes / No / Partial" cells are accurate as of the date the in-tree page was last updated, not as of the day you are reading this.

## The cast

| Project | Language | License | Primary interface | First release |
|---|---|---|---|---|
| **Ze** | Go | AGPL-3.0 | CLI (`ze`) over SSH | 2026 |
| BIRD 3 | C | GPL-2.0+ | CLI (`birdc`) | 2024 (multithreaded) |
| BIRD 2 | C | GPL-2.0+ | CLI (`birdc`) | 1998 |
| FRR | C | GPL-2.0 | CLI (`vtysh`) | 2017 |
| GoBGP | Go | Apache-2.0 | gRPC | 2014 |
| OpenBGPd | C | ISC | CLI (`bgpctl`) | 2004 |
| ExaBGP | Python | BSD-3-Clause | CLI + API | 2010 |
| bio-rd | Go | Apache-2.0 | gRPC | 2018 |
| rustbgpd | Rust | MIT | gRPC | 2026 |
| RustyBGP | Rust | Apache-2.0 | gRPC | 2019 |
| freeRtr | Java | Free | CLI (telnet/SSH) | 2012 |

Maturity, in plain English: BIRD 2/3, FRR, GoBGP, ExaBGP, OpenBGPd, and freeRtr are production. bio-rd and rustbgpd target IXPs and SDN controllers and are niche or pre-release. RustyBGP is experimental. Ze is pre-release.

## Where Ze fits

Ze targets the same niche as ExaBGP: programmable BGP. It exists to be the daemon you reach for when you need external processes to react to BGP events, when you need to inject routes from a script, when you need a plugin SDK, or when you want BGP to be one event source on a bus that other things can subscribe to.

The architectural lever Ze pulls that no other daemon in the table pulls is the plugin model. Ze is a generic event bus and supervisor with BGP implemented as plugins on top. The plugin SDK is exposed both for in-tree Go plugins and for external processes in any language. The address-family list, the storage backends, the policy filters, RPKI, and the FIB integration are all plugins, which means they can be added, swapped, or replaced without modifying the engine.

The other lever is the YANG-modeled config. Every CLI prompt, every web UI form, every validation message, and every MCP tool is generated from the same YANG schemas. The atomic commit workflow (edit, diff, commit, rollback, commit confirmed with auto-rollback) is the kind of operator surface a JunOS user expects. No other open-source daemon ships that workflow.

## What Ze has that the others do not

A short list, all from the in-tree comparison.

- **Plugin SDK.** No other open-source BGP daemon in the table has one.
- **YANG-modeled config end to end.** Plugins extend the YANG tree with their own schemas. FRR has partial YANG. The rest have none.
- **Atomic commit workflow.** Edit, diff, commit, rollback, commit confirmed.
- **Five operator surfaces over one config tree.** SSH CLI, web UI (graphical YANG editor default, offline `.zefs` backup workspace; fleet web UI `ze_fleet_ui` is opt-in in `zem` and `zem-demo`), Looking Glass (explicit `auth-mode open | secret | user`, RFC 8522 API, Trace graph, named next-hop ranges), MCP, and REST + gRPC (both share one API engine).
- **Refuses to publish an unauthenticated management plane.** One boot-time, fail-closed check runs after every address and credential is resolved, and before anything binds. Web in insecure mode, MCP, gNMI, REST, gRPC, or credential-mode (`secret`/`user`) Looking Glass on a non-loopback address with no authentication is refused, and enabling Looking Glass without an explicit `auth-mode` is refused: exposed addresses stay down under `doctor-service-not-started` with their fix, while loopback or protected addresses and Ze keep running. Wildcards, empty addresses, DNS names, and `localhost` all count as non-loopback. Non-loopback MCP, gNMI, and credential-mode Looking Glass listeners also require TLS even when authenticated. FRR, BIRD, and GoBGP have no equivalent boot-time guard.
- **Operator TLS certificate from the PKI store and P-384/post-quantum defaults.** `environment.web.certificate` names a `pki {}` store entry, and the listener serves the leaf plus every stored intermediate. A name the store does not hold stops the listener; Ze never falls back to self-signed for a configured name. A reload rotates the material through a per-handshake lookup, with no rebind. Newly generated local CA roots (`pki local-ca`), issued leaves, self-signed HTTPS certificates, and SSH host keys default to ECDSA P-384 (existing P-256 and Ed25519 keys stay loadable), PKI supports ML-DSA-44/65/87 certificates, and TLS listeners prefer P-384/ML-KEM curve groups.
- **One validator set offline and at boot.** The registered `ze:validate` value validators run on the same walk for `ze config validate`, for daemon start, and for SIGHUP, so the offline check and the daemon cannot disagree about the same bytes.
- **Interactive TUI launcher.** Running `ze` with no arguments opens a hierarchical, filterable command menu; a single 7-role semantic color system (structure, identity, value, caution, danger, muted, context) spans the CLI, help, editor, dashboard, and monitors.
- **Every command answers with structured data, and a pipe chain narrows, shapes, or renders it.** Seventeen generic operators cover rendering (`json`, `yaml`, `table`, `text`, `ndjson`), row selection (`match`, `first`, `last`, `count`, `display`), and IP annotation (`resolve`, `origin`), paired with uniform server-side display narrowing (`| limit <key> <val>`, with Tab key completion across CLI, SSH, and web) and detail shapers (`| extensive`, `| capabilities`, `| statistics`, `| session-facts`). The chain runs a record at a time over a streaming command, so a long answer is not buffered whole. There are no rendering flags: the spelling is `show bgp peer | json` or `show bgp peer | limit peer <sel> | extensive`. Built-in commands and Stage-1 external plugins can also declare operational failure modes (`message`, optional `why`, `fix`), published alongside supported operators and limit keys in `--help`, `show command help`, `ze help command --json`, and `llms.txt`.
- **Schema discovery from the CLI.** `ze help ai` makes all features of the CLI available via command line for AI.
- **Built-in SSH server with post-quantum KEX and ML-DSA user keys.** Generates ECDSA P-384 host keys on fresh installs (existing Ed25519 host keys stay loadable), accepts `ssh-mldsa-44/65/87` user keys alongside Ed25519 and ECDSA, prioritizes `mlkem768x25519-sha256` and P-384/P-521 KEX (dropping SHA-1 KEX and `ssh-rsa`), and stores credentials in blob storage rather than plain config files.
- **Built-in PeeringDB integration** for prefix limits.
- **Built-in Team Cymru ASN-name decoration** in the CLI, web UI, and Looking Glass.
- **Chaos testing framework as a first-class citizen** with deterministic replay.
- **MCP server** for AI assistants. Protocol revision 2026-07-28, stateless, authenticated via `secret`/`secret-list` on every request. Two handcrafted tools (`ze_execute`, `ze_reference`) plus one typed tool auto-generated for every command in the registry.
- **`ze exabgp migrate` from ExaBGP** with a runtime refusal ledger (refusing untranslated settings with path, reason, and fix), `rib { to disable; from enable; }` and `on-exit` bus controls, and `ze exabgp plugin` running unconverted scripts as external `bus { endpoint }` wrappers over `base64` wire event transport with API 4 `show neighbor` and API 6 `peer [<selector>] show` inspection under per-peer bus authorization.
- **Update groups, automatic.** Cross-peer UPDATE building and deduplication without explicit peer-group assignment.
- **BFD with authentication and echo mode (RFC 5880/5881/5882/5883).** Sub-second failure detection with BGP peer opt-in, keyed SHA1/MD5 auth, Prometheus metrics. BFD strict mode (capability 74) holds a BGP session in OpenSent until BFD is Up.
- **AIGP in best-path selection (RFC 7311).** The metric is used in selection and readvertised, with a configured AIGP domain boundary.
- **BGP-LS origination from native IGPs (RFC 9552).** Ze originates BGP-LS from its own IS-IS and OSPF databases and from EPE state, with no external collector.
- **BGP Egress Peer Engineering (RFC 9086).** PeerNode SIDs with MPLS label install.
- **RTR over mutual TLS (RFC 8210 Section 9.2)** to the RPKI cache, with plain TCP refused unless the network is declared trusted.
- **BMP receiver and sender (RFC 7854, RFC 8671, RFC 9069).** Accepts feeds from routers and streams to collectors, with sender Route Mirroring (RFC 7854 Section 4.7), pre-policy and post-policy Adj-RIB-Out (RFC 8671), and Loc-RIB (Peer Type 3) monitoring. A byte-bounded per-collector transmit queue keeps a slow or stalled collector off the BGP path.
- **Native IKEv2 in Go.** No external IKE daemon. Initiator and responder roles, full IKE_SA_INIT/AUTH/CREATE_CHILD_SA with real make-before-break rekeying (time and volume `life-bytes` / `life-packets`), EAP-MSCHAPv2, EAP-TLS over TLS 1.2 and 1.3 with identity authorization (`allowed-identities` / `server-identity`), NAT-T, DPD, COOKIE anti-DoS, RFC 7296 Section 2.9 traffic-selector narrowing, transport mode, and an XFRM dataplane with kernel read-back. MOBIKE (RFC 4555) in IPv4 tunnel mode, and AES-CCM (RFC 5282) for the IKE SA. Every gated MUST of RFC 7296 is proven in both polarities. A Peer Authorization Database entry matches a sub-tree of peers (RFC 4301 Section 4.4.3.1), and a `policy-priority` leaf gives the operator a total order over the Security Policy Database entries (RFC 4301 Section 4.4.1). A peer certificate must allow IKE use (RFC 4945) and is checked against the CRLs in the PKI store. Per-peer DF bit, DSCP map and ICMP error checks follow RFC 4301. strongSwan interop over eighty-five scenarios.
- **Built-in path MTU tool.** `show mtu` measures the path to every IPsec peer and every supported non-IPsec tunnel endpoint, and sizes each tunnel from the answer.
- **Signed self-update, distribution packaging, and vendor-kernel module loading.** Self-update verifies OpenSSH SSHSIG (`ecdsa-sha2-nistp384` and `ssh-mldsa-87`) signed statements with no unsigned fallback (plus signed appliance images with SPDX 2.3 SBOMs and `/divert` + `/uploadtemp/` disabled), unpacks direct installs into a versioned `<prefix>/lib/ze/<release>/ze` layout behind `<prefix>/bin/ze`, and selects a fail-closed `package-managed` backend on `.deb`/`.rpm`/Homebrew hosts. `.deb` and signed `.rpm` packages bootstrap `/etc/ze` via `ze init --automatic` and emit SPDX 2.3 binary SBOMs via `./le build release`. On non-`-ze` Linux distribution kernels, Ze automatically loads missing declared kernel modules (`ze kernel module load`, `ExecStartPre=+` on `.deb`/`.rpm`, `ze doctor` per-module readiness) while running zero external binaries on its own `-ze` kernel.
- **System readiness checks.** `ze doctor` offline and live checks with stable diagnostic codes and `ze show diagnostic` remediation. The local `ze doctor` asks the running daemon first, so it also reports plugin retirement (`doctor-plugin-stopped`), vendor-kernel module readiness, systemd effective units (`doctor-service-query`, `doctor-service-stop`), and runtime problems, and each finding names the command that fixes it. Runtime health registry.
- **Daemon-wide routing drain on SIGTERM/stop.** Opt-in pre-stop routing drain bounded by a 60 s ceiling across BGP (`bgp drain-on-shutdown`, RFC 8326 `GRACEFUL_SHUTDOWN` + iBGP `LOCAL_PREF 0`), OSPF/OSPFv3 (`ospf drain-on-shutdown`, RFC 6987 `MaxLinkMetric` + planned RFC 3623/5187 restart GR), and IS-IS (`isis drain-on-shutdown`, RFC 3787 overload bit + raised metrics), with LDP following the IGP drain, VRRP Priority 0 at teardown (RFC 9568 Section 6.4.3), second-signal abort, active SSH PTY survival, external plugin process groups, and systemd `TimeoutStopSec=90` / `KillMode=mixed`. FRR, BIRD 2/3, OpenBGPd, and GoBGP tear sessions down immediately on `SIGTERM`.
- **Early privilege drop with retained Linux capabilities.** When started as root with `ze.user`, `ze start` drops privileges before crashlog, store open/create, external plugin forks, or PID file creation while keeping `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_NET_BIND_SERVICE`, and `CAP_BPF` across threads and forked plugins and shedding all other root privileges.
- **11 built-in diagnostic commands** replacing ss, dmesg, lsof, dig, nc, traceroute, mtr, ping, tcpdump, pprof on gokrazy appliances. No external Linux tools needed.
- **Zero-touch provisioning.** `ze install remote` PXE-boots target machines with DHCP, TFTP, and HTTP image server, plus a pure-Go installer initrd (a single PID-1 binary, no busybox shell) and a first-boot bootstrap mode.
- **gNMI server.** Industry-standard gRPC Network Management Interface (Capabilities, Get, Set, Subscribe ONCE and STREAM) over the same YANG config tree, with explicit `auth-mode` (`user` AAA/RBAC default with live STREAM termination on user removal, `secret`, or loopback-only `none`).
- **Flow export.** sFlow v5, NetFlow v9 (RFC 3954), and IPFIX (RFC 7011) with tc/psample sampling, conntrack per-flow records, a bounded `recent-flow-ring` queried by `show flow recent`, and BGP next-hop enrichment.
- **MPLS with unified ingress label ownership, LDP, and RSVP-TE.** All table-0 MPLS ingress pushes (BGP labeled unicast SAFI 4 in the unicast Loc-RIB alongside SAFI 1, OSPF-SR Prefix-SIDs, RSVP-TE under `rib { distance { rsvp-te } }`, and LDP remote FEC-to-label decoration) arbitrate through Loc-RIB and system RIB; direct `mpls-fib` carries only `AF_MPLS` transit swap/pop and RSVP-TE private-table facility-backup bypasses, with persisted `AF_MPLS` in-label reclaim/sweep/flush in `fib-kernel`. SRv6 Prefix-SID (RFC 9252, RFC 8669) for VPN and EVPN.
- **Native OSPFv2 / OSPFv3 and IS-IS IGPs.** One OSPF engine for IPv4 (RFC 2328) and IPv6 (RFC 5340) with areas, ABR, stub and NSSA (RFC 3101), auto-cost from a reference bandwidth, bidirectional BGP redistribution, BGP-LS export, and a full extension family (Segment Routing, TE, TI-LFA and LFA backup computation, graceful restart, BFD, LDP-IGP sync, virtual links, NBMA and point-to-multipoint, multi-instance, OSPFv3 multi-AF, and OSPFv3 IPsec); native IS-IS (ISO/IEC 10589, RFC 1195) with L1/L2 levels, wide metrics, dual-stack IPv6 (RFC 5308), and HMAC-SHA authentication. No external IGP daemon.
- **VRRP first-hop redundancy (RFC 9568 / 3768).** A shared gateway address that survives router loss, IPv4 and IPv6, with a per-group virtual-MAC macvlan so failover is transparent at L2, Priority 0 at teardown (RFC 9568 Section 6.4.3), and VRRPv2 opt-in for legacy peers. Interface tracking lowers the priority while a tracked interface is down. keepalived interop. No other daemon in the table ships a first-hop redundancy protocol.
- **IPv6 Router Advertisement sender (the radvd role).** Ze advertises prefixes for SLAAC, a default router, and RDNSS resolvers (RFC 4861, RFC 8106) on an interface unit, so no separate radvd is needed. FRR does the same work in zebra. The other BGP daemons in the table manage no interfaces at all.
- **FlowSpec-to-firewall bridge.** BGP FlowSpec rules converted to nftables entries.
- **RPKI ASPA path verification with policy enforcement.** reject/log-only/accept actions.
- **L2TP/PPP BNG subsystem.** Native L2TPv2 (RFC 2661) in both LNS (answering) and LAC (initiator) roles, with PPP negotiation (LCP, CHAP/PAP/MS-CHAPv2, IPCP/IPv6CP), kernel data plane, PPPoE-to-L2TP relay, and subscriber route redistribution. xl2tpd interop.
- **VPP data plane integration (post-release, not supported in the first release).** Behind `ze_vpp`, Ze supports process lifecycle, DPDK NIC binding, FIB programming via GoVPP, interface management, stats telemetry, GRE/GRETAP/IPIP/VXLAN tunnels, SPAN mirroring, WireGuard, bonds/LACP (`BondEthernet` + `lacp_plugin.so`), Linux Control Plane pairs, DSCP policing, and MPLS transit swap and pop for LDP, RSVP-TE and OSPF Segment Routing. The first release supports the Linux kernel data plane only.
- **Firewall and traffic control.** Kernel (`nftables` and `tc`) first-release backends, plus post-release VPP backends behind `ze_vpp`, with commit-time capability checks. Global-options sysctl, masquerade port mapping.
- **TACACS+ AAA (RFC 8907).** SSH authentication with priv-lvl mapping, accounting, local bcrypt fallback.
- **Composable in-process policy statements and live export reload.** Unified `policy { statement <name> { rule <name> } }` blocks across BGP, Loc-RIB, IGP export, and `redistribute` combine optional `when` conditions (inline `prefix`, pure-data `prefix-list`, `as-path-list`, `community-match`, `reject-asn`, `as-path-length`, RPKI), optional `set`/`del`/`increment`/`decrement` edits, and four actions (`accept`, `deny`, `next`, `continue`, with `default continue` and `final accept;` or `final deny;`), splitting multi-prefix BGP UPDATEs when prefixes hit rules with distinct edits. Reloading a BGP export policy reconciles previously advertised routes on affected established peers without restarting their sessions, and redistribution admission covers `ipv4/multicast` and `ipv6/multicast` alongside unicast. External filter plugins in any language speak the batched `filter-update` contract and receive only the fields they declare.
- **Declarative-only interfaces and encrypted archive credentials.** Interface admin state, MTU, MAC address, and addresses are declarative through config edit and `commit` (no `request interface` mutation commands). `system archive <name>` stores HTTP Basic credentials in dedicated `username` and `ze:sensitive` `password` leaves while refusing URL userinfo and remote plain `http://`.
- **RFC 8212 default policy and iBGP learned-route export rule.** An EBGP session with no import policy contributes no route, and one with no export policy is sent none. On IBGP, an ordinary selected route learned from another peer also requires an export policy (`doctor-bgp-learned-export-no-policy`), while explicit local announcements keep their existing default. Ze applies the EBGP default at run time as FRR does, logs one warning per closed direction with the exact `set` command that opens it, and offers no switch to turn it off. `ze exabgp migrate` writes an explicit `final accept` on every migrated peer.
- **RFC 1997 honored as an RFC, not as policy.** FRR and BIRD apply the route-map first, so stripping NO_EXPORT there restores advertisement. Ze scans the route as it was received, so no operator policy can grant what the RFC refuses. There is no switch.
- **RFC 7999 blackhole agreement in both directions.** One per-session community list decides what Ze honors and what Ze may advertise, so `send bgp <selector> blackhole` never reaches a peer that did not agree.
- **MRT recording and analysis (RFC 6396).** Daemon-side recording with three streams (updates, all, periodic RIB), plus a standalone analysis tool with inject, replay, serve, filter, convert, and export commands. RFC 8050 add-path dumps decode, and malformed records are reported rather than printed as fact.
- **Protocol event capture and replay.** A peer writes every inbound message to a bounded JSONL file, with the config operations applied alongside, and `le test replay <file>` drives the same read path with an injected clock. This is not MRT: MRT records decoded routes for analysis, a capture records the bytes the peer sent, the malformed UPDATE included.
- **Mutation testing.** gomu integration for multi-package mutation testing as a verification gate.
- **Docker support.** Two images: a static binary on a scratch base (119 MB) for deployments, and an Alpine lab image (137 MB) for netlab and containerlab. Compose included.
- **IRR-based prefix filtering.** Built-in IRR AS-SET expansion with periodic refresh, PeeringDB AS-SET discovery, and per-prefix modify actions. One stored copy per AS-SET serves the BGP import filter and the firewall, and survives a restart without a new query. CLI commands for inspection and manual refresh.
- **PATHS-LIMIT capability.** Per-family path count limit for ADD-PATH (draft-abraitis-idr-addpath-paths-limit). Sender enforcement, RS fast-path suppression.
- **Class of Service.** 802.1p VLAN QoS maps with named profiles, dynamic per-subscriber CoS via RADIUS (Filter-Id, Cisco/Juniper/Nokia/Huawei VSAs), VPP qos-record/mark integration.
- **SR-Policy NLRI.** SAFI 73 with Tunnel Encapsulation attribute.
- **Automatic DDoS detection and mitigation.** Volumetric detection from live traffic stats (packet-rate and bandwidth baselines), attack characterization, and direction-aware mitigation via local firewall drops or upstream FlowSpec, governed by an allow/deny policy.
- **Behavioral anomaly detection.** A report-only per-source pattern-of-life detector plus a shadow-first responder with surgical, auto-reverting firewall rate-limits.
- **Control-plane protection.** GTSM / TTL-security (RFC 5082) enforced on the socket and CoPP policing of control-plane traffic including TCP/179.
- **AS112 anycast DNS and GeoDNS.** An RFC 7534/7535 reverse-DNS sink with watchdog-gated BGP origination, plus an authoritative per-source-IP GeoDNS server, both with optional DoT (RFC 7858) and DoH (RFC 8484). DNSSEC stub validation in the resolver.
- **RADIUS operator authentication.** RFC 2865 PAP admin auth in the AAA chain (SSH, web, MCP), alongside TACACS+.
- **Web RBAC.** Read-only operator sessions gated from config edits, with web login through the AAA chain.
- **Build-time feature gates.** Thirty-five subsystems compile out via build tags, including the BGP engine itself, the BNG, IPsec, VPP, every other routing protocol, and every management and API surface. Smaller images and less attack surface, and a config that selects a compiled-out subsystem is rejected rather than silently ignored.

## What Ze does not have

A short list, equally honest.

- **First-release scope is BGP and BMP on the kernel data plane.** Every other capability ships Experimental. VPP (`ze_vpp`) and Fleet management are post-release (the fleet web UI `ze_fleet_ui` is opt-in and built by default only in `zem` and `zem-demo`, not linked in default `ze` builds). Containers (`ze_container`) is Future and in progress.
- **No BGP Route-Flap Dampening (RFC 2439).** Explicitly excluded by design, including opt-in support.
- **No FIB integration in the engine.** `fib-kernel` (kernel data plane) and `fib-dummy` (in-memory non-forwarding backend for testing and benchmarks) are plugins, and the FIB story is not on par with FRR or BIRD. If you need to program the kernel FIB at scale, FRR is the answer.
- **No full confederation (RFC 5065).** AS path segment parsing exists, but full confederation deployment behavior is not supported. The IETF draft [draft-ietf-idr-deprecate-as-set-confed-set](https://datatracker.ietf.org/doc/draft-ietf-idr-deprecate-as-set-confed-set/) deprecates the `AS_CONFED_SET` segment type (not confederation itself).
- **MOBIKE is IPv4 tunnel mode only.** It needs Linux 7.2 for `XFRM_MSG_MIGRATE_STATE`.
- **OSPF fast reroute is computed, not forwarded.** LFA and TI-LFA backups are shown by `show ospf route fast-reroute`, but the Linux kernel route holds the primary path only, so traffic moves only when OSPF reconverges.
- **EPE is PeerNode only.** PeerAdj, PeerSet and SRv6 SIDs are not implemented.
- **IPv6 CPE (RFC 7084) is partial.** A PPPoE client negotiates IPv6CP, takes a delegated prefix over DHCPv6 and advertises a LAN /64, but there is no LAN DHCPv6 server, no DNS Search List option, no ULA handling, no DHCPv6 started by a received advertisement's M or O flag, and no ICMPv6 code 5 for an invalidated prefix.
- **No production deployments.** Pre-alpha, no releases.
- **VRRP tracks interfaces only.** There is no route or object tracking.
- **Memory and CPU overhead** are estimated at 10 to 15 percent above C and Rust, based on code-path analysis rather than benchmarks at scale.

## Quick "if you want X, use Y"

- **A full routing stack with mature kernel-FIB programming at scale and a long production history**: FRR. (Ze now ships native OSPF, IS-IS, and BFD, so the IGP gap has narrowed; FRR's remaining edge is production maturity and FIB scale.)
- **An IXP route server at the largest scale, with a powerful filter language**: BIRD 3.
- **An API-first BGP daemon with the broadest AFI/SAFI coverage**: GoBGP.
- **A security-focused, lean, OpenBSD-heritage daemon**: OpenBGPd.
- **A pure route injector and event bus to build automation around, in production today**: ExaBGP.
- **A full router OS with its own dataplane, BGP, OSPF, IS-IS, RIP, EIGRP, LDP, RSVP-TE**: freeRtr.

## See also

- [In-tree comparison](https://github.com/ze-software/ze/blob/main/docs/comparison.md) for the full feature matrix.
- [What is Ze](what-is-ze) for the five-minute introduction.
- [Why Ze](why-ze) for the long-form "when to use it, when not to".

> Adapted from [main/docs/comparison.md](https://github.com/ze-software/ze/blob/main/docs/comparison.md).
