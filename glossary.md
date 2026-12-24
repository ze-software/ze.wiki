> **Pre-Alpha.** This page describes behavior that may change.

Terms and acronyms that appear throughout the Ze documentation. Split into BGP terms, Ze-specific terms, and terms inherited from ExaBGP.

## BGP terms

**ADD-PATH.** RFC 7911. Extension that lets a peer advertise multiple paths for the same prefix, instead of only the best one. Matters for route servers and for multi-path BGP.

**Adj-RIB-In.** The routes received from one peer, before policy and best-path. Ze's `bgp-adj-rib-in` plugin retains raw wire bytes, records filtered routes for `rs-client` sessions (RFC 7947), and provides opt-in pre-import retention via `bgp { pre-policy-rib }` (inspected with `show rib bgp | pre-policy`).

**Adj-RIB-Out.** The routes sent to one peer, after policy and best-path. Implementation-specific how it is stored.

**AS path.** The sequence of autonomous systems a route has traversed. AS_SEQUENCE (strictly ordered) and AS_SET (unordered, from aggregation) are both valid. Ze stores the parsed form under `bgp-rib`, but the wire layer never decodes it unless something actually asks.

**Attach block (retired).** The retired `attach process <name>` statement on a peer or group. Replaced by `bus { endpoint; participant }` and per-participant `bus { send; receive }` blocks. Configured participants send and receive registered messages automatically unless overridden.

**Best path.** The route selected from available paths to a prefix. Ze's `bgp-rib` plugin runs best-path selection and advertises selected learned routes to ordinary peers as well as route-server clients. In ExaBGP-style operation without `bgp-rib`, plugins decide what to forward directly.

**BGP-LS.** BGP Link State. RFC 9552, which obsoletes RFC 7752. Carries IGP topology over BGP. Ze decodes it and, through `bgp-ls-export`, originates it from its own IGPs. See [BGP-LS export](bgp-ls-export).

**EPE.** BGP Egress Peer Engineering. RFC 9086. Advertises Peer SIDs through BGP-LS so a controller can steer traffic to a chosen egress peer. Ze's `bgp-epe` allocates PeerNode SIDs. See [BGP EPE](bgp-epe).

**Instance-ID.** The 64-bit BGP-LS identifier of a routing universe. `bgp-ls-export` maps each native domain to one.

**SRGB.** Segment Routing Global Block. The label range a node reserves for global SIDs.

**BFD.** Bidirectional Forwarding Detection. RFC 5880/5881/5882/5883. Sub-second liveness detection. Ze implements BFD as a plugin with authentication, echo mode, and BGP peer opt-in. See [BFD](bfd).

**BFD strict mode.** Capability 74. A BGP session is held in OpenSent until BFD is Up. Takes effect only when both speakers advertise it.

**BLACKHOLE community.** RFC 7999. 65535:666. Asks the receiving network to discard traffic toward the tagged prefix. Ze honors it per session, off by default, and installs a discard route directly. See [Community filters](community-filters#blackhole-honoring-rfc-7999).

**BMP.** BGP Monitoring Protocol. RFC 7854. Ze implements BMP as both a receiver and sender. The sender supports Route Monitoring, Route Mirroring (RFC 7854 Section 4.7), pre-policy and post-policy Adj-RIB-Out (RFC 8671), and Loc-RIB Route Monitoring (RFC 9069). See [BMP](bmp).

**Capability.** A feature advertised during OPEN that both peers must support for it to be used. ADD-PATH, 4-byte ASN, Graceful Restart, Route Refresh, and BGP Role are the common ones.

**CLUSTER_LIST.** RFC 4456 attribute used for route reflector loop detection. Ze's loop filter checks it on iBGP sessions.

**Community.** An opaque tag attached to a route. Standard communities are 32 bits, large communities (RFC 8092) are 96, extended communities are 64. Ze handles all three.

**ConnectRetryCounter.** RFC 4271 Section 8.1.1 mandatory session attribute 2: how many times a peer has tried to establish a session. Reset to zero only by an operator start or stop. Shown as `connect-retry-counter` in `show bgp peer | limit name <name>` and exported as the `ze_bgp_connect_retry_counter` gauge.

**Control community.** A community a route-server client uses to steer its own routes (`0:<asn>`, `<rs-asn>:<asn>`, `<rs-asn>:0`). Ze removes every one before forwarding. See [bgp-rs](bgp-rs#control-communities).

**EVPN.** Ethernet VPN. RFC 7432. L2VPN with a BGP control plane. Ze ships `bgp-nlri-evpn` for it.

**DPD.** Dead Peer Detection. IKEv2 mechanism (RFC 7296 Section 2.4) for detecting unresponsive peers via INFORMATIONAL exchange.

**Dynamic peer group.** A `group` whose `connection/remote/ip` is `dynamic`. It accepts a BGP session from any address inside its `range` list and builds one peer per accepted connection, named `dyn-<address>`. The member inherits the group's whole resolved settings. See [BGP peers](peers#dynamic-peer-groups).

**Flowspec.** RFC 8955. BGP for distributing traffic filtering rules. Ze ships `bgp-nlri-flowspec`. Used for DDoS mitigation. The `flowspec-firewall` plugin converts FlowSpec rules into nftables entries.

**FSM.** Finite State Machine. The BGP FSM has six states: Idle, Connect, Active, OpenSent, OpenConfirm, Established.

**Graceful Restart.** RFC 4724. Lets a peer restart its BGP process while its helper retains stale routes for forwarding within the negotiated restart window. Ze ships `bgp-gr`, which pairs with `bgp-rib` for stale route handling. This does not persist Ze's sent history across a daemon or RIB plugin restart.

**Hold timer.** The interval after which a session is torn down if no message has been received. Default 90 seconds, minimum 3.

**IRR.** Internet Routing Registry. Distributed databases (RIPE, RADB, etc.) containing routing policy objects. Ze's `irr` plugin fetches and stores IRR prefix lists, which `bgp-filter-irr` and `firewall-irr` enforce. See [bgp-filter-irr](bgp-filter-irr).

**iBGP.** Internal BGP. Peers in the same AS. Ze uses the same peer configuration as eBGP, with matching `local { as }` and `remote { as }`.

**LOCAL_PREF.** Local preference. The first tie-breaker in best-path selection, for iBGP peers.

**MED.** Multi-Exit Discriminator. RFC 4271. Hints to a peer which path to prefer when multiple exits exist. Ze passes it through and uses it in the RIB plugin's best-path selection.

**MRT.** Multi-Threaded Routing Toolkit format. RFC 6396. Binary format for BGP route collection. Ze both records MRT from live BGP sessions (daemon `mrt` component with three streams: updates, all, periodic RIB) and reads MRT for analysis with `./le mrt`, a development tool in `le`.

**NLRI.** Network Layer Reachability Information. The prefix or identifier being advertised. Each address family has its own NLRI encoding.

**NOTIFICATION.** RFC 4271 section 4.5. The BGP message that ends a session. Ze logs every notification sent and received through the operational report bus.

**Offered versus installed prefix count.** What a per-family prefix limit counts: `offered` counts announcement events, `installed` counts the set of prefixes the family currently holds.

**Origin AS.** The last ASN in an AS_PATH. The AS that introduced the prefix into BGP.

**OTC.** Only To Customer. RFC 9234 attribute. Stamped by the Role plugin on eligible egress updates to prevent leaks from provider to non-customer peers.

**Upstream check.** The filter-list member `bgp-role:upstream-asn` that a declared BGP role inserts on import. It rejects a route whose AS path carries the ASN of one of your transit providers, at any position (RFC 7454 Section 9). The providers are the remote ASNs of `role import customer` peers plus any `policy asn-set` that `role transit-asns` names. `inactive:bgp-role:upstream-asn` in a chain turns it off for that session. See [BGP role](bgp-role).

**Own-GA scrub.** RFC 7454 Section 11. Removing inbound communities whose Global Administrator is the local AS, except the function numbers a keep-list names.

**Path Identifier.** The 4-byte value RFC 7911 prefixes to each NLRI so one prefix can carry several paths. Ze generates its own when it re-advertises a route, rather than relaying the one the source chose.

**PATHS-LIMIT.** draft-abraitis-idr-addpath-paths-limit. Capability that lets an ADD-PATH receiver advertise the maximum number of paths it wants per prefix per family, preventing uncontrolled path proliferation.

**Peer.** In Ze, a named configuration entry representing a BGP session. The name is an operator label, not the peer's IP.

**Prefix limit.** RFC 4486. Per-family maximum number of prefixes accepted from a peer. Mandatory in Ze: the daemon refuses to start without a `prefix { maximum }` for every configured family.

**RIB.** Routing Information Base. The in-memory table of routes. Ze's `bgp-rib` plugin is the main RIB implementation.

**Route Refresh.** RFC 2918. Capability that lets a peer request the other side to re-send its full table for a family. Ze ships `bgp-route-refresh` for both standard and Enhanced Route Refresh (RFC 7313).

**Route server.** A daemon that reflects routes between IXP members without modifying the next hop. Ze's `bgp-rs` plugin implements RFC 7947 route server behaviour.

**RTBH.** Remotely Triggered Black Hole. Discarding traffic for a prefix on a neighbor's request, signaled by a community. Most operators use their own community rather than the well-known 65535:666, which is why Ze's `blackhole communities` leaf is a list.

**Address group.** A named list of addresses under `policy { address-group <name> { ... } }`, written `@<name>` where it is used. Its members are written out, or fetched from a URL, DNS names or a country's address space. See [Address groups](address-groups).

**AIGP.** Accumulated IGP Metric. RFC 7311. Path attribute carrying the IGP cost from origin. Ze uses the metric in best-path selection and readvertises it.

**ASPA.** Autonomous System Provider Authorization. Verifies AS_PATH hop authorization against provider-customer records distributed via RTR v2 (RFC 9582). Ze implements ASPA with configurable policy enforcement (reject/log-only/accept).

**MOBIKE.** IKEv2 Mobility and Multihoming Protocol. RFC 4555. Allows address updates for mobile/multihomed IPsec endpoints. Ze implements it in IPv4 tunnel mode on Linux 7.2.

**Catch-all SPD entry.** The `unmatched` entry that decides what happens to traffic no other SPD entry selects: bypass or discard (RFC 4301 Section 5). The default is `discard`.

**PXE.** Preboot Execution Environment. Network booting standard. Ze's `ze install remote` uses PXE with DHCP options 43/60/66/67/93 (BIOS/UEFI bootfile selection) for zero-touch provisioning.

**LDP.** Label Distribution Protocol. RFC 5036. Distributes MPLS labels via UDP multicast discovery and TCP sessions. Ze ships an `ldp` component that emits forwarding entries on the `mpls-fib` bus. See [MPLS / LDP / RSVP-TE](mpls).

**RSVP-TE.** Resource Reservation Protocol with Traffic Engineering extensions. RFC 3209 (over RFC 2205). Signals explicit MPLS label-switched paths with bandwidth admission control. Ze ships an `rsvp-te` plugin. See [RSVP-TE](rsvp-te).

**MPLS.** Multiprotocol Label Switching. Ze programs the Linux kernel MPLS FIB for BGP labeled-unicast routes (label push via netlink lwtunnel); `fib-kernel` owns the kernel FIB and consumes push/swap/pop entries from the `mpls-fib` bus.

**SRv6.** Segment Routing over IPv6. Ze implements the SRv6 Prefix-SID attribute (RFC 9252, RFC 8669) for VPN and EVPN families, programming Linux SEG6 and VPP SR steering. See [SRv6](srv6).

**BSID.** Binding SID. A local SID that steers traffic into an SR policy. Ze's VPP FIB installs a received SRv6 service route as a single-SID encapsulation policy under a locally allocated BSID, then steers each prefix onto it. In SR-Policy routes the operator sets it with `binding-sid` or `srv6-binding-sid`. See [SRv6](srv6).

**gNMI.** gRPC Network Management Interface. Industry-standard config/telemetry protocol. Ze ships a `gnmi` component with Capabilities, Get, Set, and Subscribe (ONCE and STREAM) over the YANG config tree. See [gNMI](gnmi).

**Flow export.** Exporting interface counters and per-flow records to collectors over sFlow v5, NetFlow v9 (RFC 3954), and IPFIX (RFC 7011). Ze ships a `flow-export` plugin. See [Flow Export](flow-export).

**RPKI.** Resource Public Key Infrastructure. RFC 6480. Cryptographic validation of route origins. Ze ships `bgp-rpki` for the RTR client.

**RTR.** RPKI to Router protocol. RFC 6810 and RFC 8210. The protocol between a router and an RPKI cache.

**VRP.** Validated ROA Payload. One prefix, maxLength, and origin AS triple that an RTR cache delivers to a router. Ze's `bgp-rpki` validates against the VRP set of the most-preferred synced cache server (RFC 8210 Section 10).

**DelayOpen.** RFC 4271 optional timer (`timer { delay-open N; }`, 0 to 240 seconds) that waits before sending an outbound OPEN message. A received peer OPEN ends the wait early.

**Origin Validation State (RFC 8097).** BGP extended community (type `0x43`, sub-type `0x00`) carrying RPKI origin validation state. Ze always processes and sends it on IBGP. On EBGP, it is dropped and stripped by default unless `session { accept-origin-validation-state; }` or `session { send-origin-validation-state; }` is enabled.

**Pre-policy RIB (`bgp/pre-policy-rib`).** Opt-in bounded copy of received BGP routes stored before import filters run. Configured under `bgp { pre-policy-rib }` and inspected with `show rib bgp | pre-policy`. Cannot install or advertise routes.

**SRv6 SID resolvability.** RFC 9252 reachability check requiring a received SRv6 Service SID to resolve in the Loc-RIB before competing in BGP best-path selection. Enforced by default and locally bypassable per scope or family via `srv6-sid-resolvability { ignore true; }`.

**SR-Policy.** Segment Routing Policy. SAFI 73. Carries SR policy state over BGP for traffic-engineering headend programming. Ze ships `bgp-nlri-srpolicy` for it.

**UPDATE.** The BGP message carrying route announcements and withdrawals. Ze parses UPDATE lazily into a `WireUpdate`.

## Routing, MPLS, and operations terms

**ABR.** Area Border Router. An OSPF router active in the backbone (`0.0.0.0`) and at least one other area; originates Type 3 and Type 4 summary LSAs. See [OSPF](ospf).

**ASBR.** AS Boundary Router. An OSPF router that originates external LSAs, by redistributing another protocol or via `default-information originate`.

**CSNP / PSNP.** Complete / Partial Sequence Number PDU. IS-IS PDUs carrying LSP-entry digests for link-state database synchronisation.

**DIS.** Designated IS. The IS-IS router elected per level on a broadcast LAN; originates the pseudo-node LSP. See [IS-IS](isis).

**Fast Reroute (FRR).** RFC 4090. Local repair at a point of local repair (PLR): a pre-signaled bypass LSP carries protected traffic within tens of milliseconds of a link or node failure while the head-end re-optimizes (make-before-break). Ze implements facility backup, where one bypass protects many LSPs. See [RSVP-TE](rsvp-te).

**gokrazy.** The minimal appliance operating system Ze builds on: read-only SquashFS root, an ext4 `/perm` partition, A/B updates, and no shell or PATH (internal plugins only). See [Appliance](appliance).

**IGP.** Interior Gateway Protocol. Routes within one autonomous system. Ze ships native OSPF and IS-IS.

**IIH.** IS-IS Hello PDU. Discovers neighbours and maintains adjacencies (LAN IIH on broadcast links, point-to-point IIH on serial or p2p links).

**IS-IS.** Intermediate System to Intermediate System. ISO/IEC 10589, RFC 1195. Native link-state IGP running directly over Layer 2. See [IS-IS](isis).

**ISH.** Intermediate System Hello (ISO 9542). Ze sends it on point-to-point circuits.

**fib-withhold.** A `rib` leaf-list naming protocols whose selected routes stay out of the FIB.

**Failure policy.** What a plugin asks Ze to do when it fails: `restart` it, `ignore` the failure, or treat it as `fatal`. The plugin declares it at registration (`failure-policy` in `declare-registration` for an external plugin); it is not a configuration setting. See [Go plugins](go-plugins#when-your-plugin-fails).

**Label.** A 20-bit MPLS shim-header value. Routers push, swap, and pop labels to forward a packet along a label-switched path. See [MPLS / LDP / RSVP-TE](mpls).

**LSA.** Link State Advertisement. The unit of OSPF topology information (Router, Network, Summary, AS-External, NSSA, Link).

**LSDB.** Link State Database. The synchronised store of LSAs (OSPF) or LSPs (IS-IS) that feeds the SPF computation.

**LSP.** Overloaded acronym: in MPLS/RSVP-TE context, a Label-Switched Path (the path a labeled packet follows); in IS-IS context, a Link State PDU (the advertisement a router floods).

**MRU.** Maximum Receive Unit. The largest PPP Information field, in octets, that a receiver asks its peer to send (RFC 1661 Section 6.1). A local receive MRU constrains the peer's transmissions; the peer's receive MRU constrains local transmissions. It excludes PPP framing and the Protocol field. See [L2TP](l2tp) and [PPPoE](pppoe).

**NET.** Network Entity Title. The IS-IS router address: area address, 6-octet System ID, and NSEL. Source of the System ID.

**Metric style.** The IS-IS `metric-style` leaf: `wide` (default, TLV 22 and 135, metrics up to 16777215), `narrow` (TLV 2 and 128, metrics 1 to 63) or `transition` (both). Use `narrow` while any router in the domain is narrow-only. See [IS-IS](isis).

**NSSA.** Not-So-Stubby Area. RFC 3101. A stub-like OSPF area that permits local external redistribution via Type 7 LSAs, with election-based Type 7 to Type 5 translation. See [OSPF](ospf).

**OSPF.** Open Shortest Path First. Link-state IGP. Ze runs OSPFv2 (RFC 2328, IPv4) and OSPFv3 (RFC 5340, IPv6) on one engine. See [OSPF](ospf).

**Own LSP.** An LSP this IS-IS node originated, marked `own` in `show isis database`.

**Pseudo-node.** A virtual IS-IS node representing a broadcast LAN, collapsing the full adjacency mesh into a star centred on the DIS.

**SPF.** Shortest Path First (Dijkstra). The algorithm that builds the OSPF or IS-IS route table from the link-state database.

**TUI launcher.** The interactive hierarchical command menu shown when `ze` runs in a terminal with no arguments. See [CLI](cli).

**ZTP.** Zero-Touch Provisioning. Bare-metal install with no per-device manual setup, driven by `ze install remote` over DHCP, TFTP, and HTTP. See [Zero-Touch Provisioning](ze-install).

**Access concentrator (AC).** The PPPoE server side: it answers PADI with PADO, validates the AC-Cookie in PADR, allocates a session id in PADS, and then terminates PPP. Ze acts as an AC and as a PPPoE client.

**AS112.** Anycast DNS sink for misdirected reverse-DNS queries (RFC 7534 / 7535). Ze runs an AS112 node and originates the covering prefixes into BGP under a watchdog.

**clsact.** The Linux tc qdisc at handle `ffff:` that carries both an ingress and an egress hook. Ze's mirror and flow-export sampling share one, so each owns only its own filters.

**COOKIE (IKEv2).** RFC 7296 Section 2.6. A stateless token an IKE responder returns instead of creating state, so a forged source address cannot exhaust its half-open slots. Ze mints it as an HMAC over the initiator's nonce, source address, and SPI. `cookie-threshold` sets how many half-open SAs are tolerated before challenging.

**CoPP (Control-Plane Policing).** Rate-limiting of traffic destined to the control plane, for example TCP/179, to keep the daemon responsive under load.

**DoH (DNS-over-HTTPS).** RFC 8484. DNS queries carried over HTTPS. Ze offers DoH listeners for AS112 and GeoDNS.

**DoT (DNS-over-TLS).** RFC 7858. DNS queries carried over TLS. Ze offers DoT listeners for AS112 and GeoDNS.

**DNSSEC.** DNS Security Extensions. Ze's stub resolver can validate upstream answers in permissive or strict mode (`ze resolve dns --dnssec permissive|strict`, off by default).

**Forwarding action.** What a FIB entry does with a matching packet: forward to a next-hop, or discard as `blackhole`, `unreachable` or `prohibit`.

**GeoDNS.** An authoritative DNS server that answers based on the querying source IP. See [DNS](dns).

**GTSM (Generalized TTL Security Mechanism).** RFC 5082. Rejects BGP packets whose TTL is below a threshold, enforced on the socket via IP_MINTTL. Also called TTL security.

**Hash-and-URL.** RFC 7296 Section 3.6. A CERT payload that carries a 20-octet SHA-1 hash and a URL resolving to the certificate, instead of the certificate itself. Ze's fetch is off by default, http only, 64 KiB, 5 seconds, no redirects.

**LAC (L2TP Access Concentrator).** The initiator side of an L2TP tunnel: it dials the tunnel and places calls. Ze can act as both LAC and LNS.

**LNS (L2TP Network Server).** The answering side of an L2TP tunnel that terminates PPP sessions.

**Proxy LCP.** RFC 2661 Section 4.4.5. The LAC's record of the LCP it already negotiated with the subscriber, sent in ICCN as AVPs 26 to 28. On the LNS, `proxy-lcp accept` (default) opens LCP on those values when they parse and fit policy; `renegotiate` ignores them. Ze still authenticates the subscriber itself. See [L2TP](l2tp).

**Relay realm.** An L2TP `relay-realm <realm>` binding that makes Ze a wholesale LAC: a PPPoE subscriber whose username realm (the text after the last `@`, compared case-insensitively) matches is relayed to the bound LNS as an incoming call carrying proxy LCP and proxy authentication. See [L2TP](l2tp).

**LDP-IGP sync.** Holds an IGP link's metric high until LDP label bindings are ready, avoiding traffic black holes during convergence.

**NAS-Port-Id.** RFC 2869 Section 5.17 RADIUS attribute naming the port a subscriber came in on. An LNS has no physical port, so Ze composes one from a `{nas-id}`/`{tunnel-id}`/`{session-id}` template, resolved once per session so accounting records join.

**BlastRADIUS.** CVE-2024-3596, a forgery attack on RADIUS responses. Ze puts a Message-Authenticator first in every Access-Request, and by default (`require-message-authenticator true` per server) discards an answer that carries none. See [RADIUS](radius).

**Protected success result indication.** RFC 9190 Section 2.5. An encrypted TLS record carrying application data 0x00, sent by an EAP-TLS 1.3 server after the client Finished. Without it a peer such as strongSwan derives no MSK and the IKE SA never establishes.

**RA.** Router Advertisement. RFC 4861 ICMPv6 message a router multicasts to `ff02::1` so hosts on the link autoconfigure addresses, learn a default router, and learn resolvers. Ze both sends them (the `iface-ra` plugin) and consumes them for its own default routes. See [Interfaces](configuration-interfaces#ipv6-router-advertisements).

**RDNSS.** Recursive DNS Server option. RFC 8106. Carries resolver addresses inside a Router Advertisement, so a link gets DNS without DHCPv6.

**SAD / SPD.** Security Association Database and Security Policy Database. RFC 4301 Section 4.4 keeps them separate: the SAD holds the keyed SAs, the SPD holds the selectors that decide which traffic uses one. `show vpn ipsec dataplane sa` and `... policy` read the kernel's copy of each.

**SLAAC.** Stateless Address Autoconfiguration. RFC 4862. A host builds its own IPv6 address from a prefix advertised with the A flag set.

**StopCCN.** The L2TPv2 control message that tears down a control connection. Ze also sends one, outside any tunnel, to refuse an SCCRQ whose Assigned Tunnel ID is zero.

**TI-LFA (Topology-Independent Loop-Free Alternate).** A fast-reroute technique that computes a guaranteed loop-free backup path using segment routing. Ze's OSPF computes both LFA and TI-LFA backups and shows them with `show rib ospf | fast-reroute`, but does not program them into the kernel, so they carry no traffic when the primary fails. See [OSPF](ospf).

**TCX.** Linux kernel eBPF traffic-control link attachment (introduced in Linux 6.6) that attaches ingress and egress eBPF programs without a legacy `clsact` qdisc. Ze's `traffic-usage` plugin uses TCX for per-interface byte accounting.

**Traffic-selector narrowing.** RFC 7296 Section 2.9. The responder reduces the initiator's proposed TSi and TSr to a subset its own policy allows, rather than accepting or rejecting them whole.

**Virtual link (OSPF).** A logical link across a transit area that connects an area to a discontiguous backbone.

## Ze-specific terms

**asciicast.** The terminal recording format Ze publishes its demos in. It replaced VHS, which is dropped from the tree.

**bgp-\*.** Plugin name prefix for BGP plugins. `bgp-rib`, `bgp-gr`, `bgp-rpki`, `bgp-nlri-evpn`, and so on.

**Bus.** The content-agnostic pub/sub backbone (`internal/component/bus/`). Topics are hierarchical, subscriptions match on prefixes, payloads are opaque. Not the hot path for BGP data: that goes through direct calls.

**Cadence target.** Retired with the Make tooling. `make ze-cadence-daily-run`, `ze-cadence-weekly-run` and `ze-cadence-monthly-run` each collected the checks that neither the pre-commit gate nor a nightly workflow ran. Every member is now a command of its own, and is a *gate* (its non-zero exit fails the run) or a *note* (a census that reports and never fails).

**Column schema.** The list of column names a `tab` answer declares in its head. Rows are read against that list, so `select`, `hide` and `fill` each name a column from it.

**CoS.** Class of Service. Ze's cos plugin provides 802.1p VLAN QoS maps with named profiles and dynamic per-subscriber CoS via RADIUS. See [Class of Service](class-of-service).

**Commit confirmed.** Commit with an auto-rollback timer. If you do not `commit accept` before the timer expires, Ze reverts the change. Use it for remote changes that might lock you out.

**Config archive.** Every committed config is kept. In the editor, `rollback N` restores a stored revision. `ze show config history <file>` lists what is available.

**Config claim.** A plugin's declared config root, or a hub handler path. Config under a root nothing claims is stored and delivered to nobody.

**ContextID.** An identifier for a peer's negotiated encoding context: ASN4, ADD-PATH, Extended Message, Extended Next Hop, iBGP vs eBGP, ASN values. Two peers with the same ContextID can receive the same cached wire bytes unchanged.

**Declared command failures.** Optional structured operational failure modes declared by a built-in command or plugin (including external plugins at Stage 1), each with `message`, optional `why`, and `fix`. Published from that single declaration in `show command help`, `ze <verb> ... --help`, `ze help command '|' json`, `ze help command --verbose`, and the generated command catalog.

**DirectBridge.** The in-process plugin transport. Internal plugins bypass the IPC layer entirely and call through a direct bridge.

**Dormant block.** An `environment { <service> { } }` block with no `enabled true`. It starts no listener, but it still supplies the token, TLS material, certificate, and listen address of a service that an environment variable or a flag started. `insecure` is the one setting a dormant block does not supply.

**Enricher.** A plugin-contributed data source for show commands. Plugins register enrichers via `show.MustRegister()` to add supplemental data to output. External plugins use a callback protocol with a 2-second timeout.

**Enrolled RFC.** A document listed in `standards/rfc/enrolled.txt`. Every MUST-level requirement it declares is either proven by a positive and a negative tagged test, or annotated with a written reason. Enrolment only ever grows.

**EventDispatcher.** The plugin-facing bridge. Delivers events to subscribed plugins, routes commands back.

**Extraction sign-off.** `standards/rfc/extraction/<stem>.json`. A reviewer's classification of every normative site in an RFC's own text, which bounds what the requirement checklist could have missed.

**`fib-kernel`.** The plugin that programs the Linux FIB through netlink.

**`fib-dummy`.** A FIB backend (`fib { dummy { } }`) that subscribes to system RIB best-change events, holds selected routes in memory, counts changes, and programs no forwarding table. Inspected with `show fib dummy` and `show fib dummy | counters`.

**htmx.** The browser library the web UI, the Looking Glass, and the chaos dashboard use for fragment swaps and SSE. Ze ships htmx 4.0.0, which holds its extensions inside the core package and sets `implicitInheritance` false.

**Hub.** The TLS transport for plugin communication and fleet management, configured under `bus { hub { ... } }`. Named `server` blocks declare listeners and `client` blocks declare outbound connections. Fleet management is Experimental and post-release.

**In-process vs external plugin.** In-process plugins are Go code compiled into the binary. External plugins are separate processes started by Ze. Same APIs; different transport.

**le.** Ze's development command, run as `./le`. It replaced `make` and the `scripts/` tree, and it builds as a personality of `cmd/ze` behind the `ze_le` build tag.

**Leak probe.** The FlowSpec responder's own attack-end test. It narrows the announced rule to `probe-rate` and reads the detector's attack-ongoing bandwidth to see whether the flood still arrives. It exists because an upstream drop blinds the box's own sensors.

**Management listener guard.** The boot-time, fail-closed check that refuses to start any management service (web in insecure mode, MCP, gNMI, REST, gRPC) on a non-loopback address without authentication. gRPC off loopback also needs TLS, and REST binds loopback only. It runs once, after every address and credential is resolved, and before anything binds.

**MCP revision 2026-07-28.** The one Model Context Protocol revision Ze speaks. Stateless: no `initialize` handshake, no session id, no GET stream, no server-initiated request. Every POST carries its own version, capabilities and credential.

**memlock.** The plugin that locks the running executable into RAM, so memory pressure cannot swap it out. Linux only, through `mlock2` with `MLOCK_ONFAULT`. It takes no configuration. It adds two `ze doctor` codes, `doctor-memlock-rlimit-low` and `doctor-memlock-rlimit-unknown`.

**ModAccumulator.** The lazy data structure an egress filter writes into when it needs to modify an outgoing UPDATE. If nothing writes to it, no copy happens.

**nop.** A keyword in Ze's set config format that replaces the previous `set` + `inactive:` combination. `nop system ntp` marks the ntp container inactive in a single line.

**Peer-up barrier.** A plugin declaration (`PeerUpBarrier`) saying the plugin does work on the peer-up event that a peer's initial-sync End-of-RIB must not overtake, such as registering the peer as a forward target. The engine holds the End-of-RIB until every barrier plugin has taken delivery of the event, so "End-of-RIB sent" means "every barrier plugin has registered this peer". Bounded; a plugin that never acknowledges only delays the marker to the timeout. See [Go plugins](go-plugins#peer-up-barrier).

**Peer-up cut.** The reactor MessageID captured when a peer becomes a live forward target, used to partition the route server's peer-up replay from its live forwarding. At or below the cut belongs to the replay, above it to the live rail. Carried as presence plus value, because zero is an ordinary cut value rather than a sentinel. See [bgp-rs](bgp-rs#the-peer-up-cut).

**Pipe alias.** A name typed after `|` that stands for a fixed operator chain, resolved at registration. For example, `show host | cpu` stands for `show host | get cpu`. A plugin can declare an alias for its own command, and it can give the generic `summary` and `status` operators a meaning of its own, as `show bgp rpki | summary` does.

**Pipe operator.** One word in the chain after `|` that renders or filters a command's answer. The generic catalog holds 29. Ten choose the rendering: `json`, `ndjson`, `table`, `text`, `yaml`, `raw`, `transpose`, `vertical`, `wide` and `no-more`. `log` and `save <path>` say where the answer goes. The rest work on the data: `status`, `summary`, `get`, `depth <n>`, `recursive`, `where`, `match <text>`, `exclude <text>`, `sort`, `count`, `first <n>`, `last <n>`, `select <field>...`, `hide <field>...`, `fill [name]`, `resolve` and `origin`. `match` keeps the rows it matches and `exclude` drops them. A command can also declare server-side pipes of its own, notably keyed narrowing (`| limit <key> <value>`, with Tab completion of registered YANG keys) and named views (`| history` and `| session-facts` on `show bgp peer`). An operator a command does not accept is refused by name. See the [command catalogue](command-catalog).

**PluginManager.** Owns plugin lifecycle: spawning, handshake, event dispatch, command routing.

**Process (retired).** Former `process` block under a peer or group. Retired in favor of `bus { endpoint <name> { ... } }` and participant `bus { send; receive }` blocks.

**Protocol event capture.** A bounded JSONL file of every message one peer sent, replayable with `le test replay <file>`.

**Rail.** One of the code paths that writes an UPDATE: an announce rail encodes a route Ze produced, the forward rail relays another speaker's UPDATE, the route-server rail forwards between clients.

**Role claim.** A `Claims` entry in a plugin's static registration naming an exclusive runtime role it takes over from another plugin's default behaviour (for example `bgp-peer-up-replay`). The engine unions the claims of the startup set and delivers them on the Stage-2 configure callback, so the standing-down plugin knows before any peer starts. Unclaimed reads false, which is the fail-closed direction. See [Go plugins](go-plugins#exclusive-roles).

**Reactor.** The BGP event loop and message cache. Holds the per-peer FSMs and the cached WireUpdates.

**Record answer.** The structured data a Ze command answers with, in place of formatted text. The pipe chain reads it a record at a time, so the operator sees the answer as it arrives.

**Register.** Every plugin calls `registry.Register()` in its `init()`. This is how the plugin, its families, its commands, and its schema become visible to the rest of the binary.

**Report bus.** The cross-subsystem operator-visible issue bus. Producers push warnings and errors, each optionally with a `fix` (the command that clears it), `ze show warnings` and `ze show errors` read, the CLI login banner reads the BGP subset, and `show doctor` lists them as `doctor-recent-events` rows. A plugin raises and clears its own with `RaiseIssue` and `ClearIssue`.

**Setup outcome.** The value `show plugin list` reports in its `outcome` column for one plugin. It is `succeeded`, `soft-failure`, `hard-failure` or `unknown`.

**Source access list.** The `allow-from` and `deny-from` leaf-lists on a service that decide which client addresses may reach it. The longest matching prefix wins, and a deny wins a tie. See [Source access lists](source-access-lists).

**Structural operation.** An editor change recorded in the per-user change file rather than in the value tree: a list-entry, container, or list delete, a rename, a positioned insert, and deactivate or activate. Included in `diff` and `show | changes`.

**Subsystem.** A logical grouping of code. BGP is a subsystem. Interface management is a subsystem. Subsystems plug into the supervisor, the bus, the config provider, and the plugin manager.

**Supervisor.** The engine. Wires the bus, the config provider, and the plugin manager together and starts subsystems in order.

**Watchdog group.** A named group that controls deferred route announcement. Healthcheck probes drive watchdog groups to announce or withdraw routes.

**WireUpdate.** A lazily-parsed BGP UPDATE. Holds a byte slice into the TCP read buffer plus a `ContextID`. Never decoded into intermediate structs on the receive path.

**Verb-first grammar.** Ze's CLI command grammar where the verb comes before the noun: `show bgp peer`, `request peer <sel> teardown`, `clear dns cache all`. Every command starts with a verb from one registered set (`show`, `monitor` and `resolve` read; `set` and `delete` mutate the config tree; `clear`, `request`, `commit`, `update`, `cache`, `create` and `debug` act on runtime state; `send` puts operator-supplied bytes on the wire, as in `send bgp <selector> unicast ...`), and the words after it are the YANG path. Display commands stop at their subject and narrow server-side through `| limit <key> <value>`, while action commands keep mandatory positional selectors in the path. Bare forms such as `daemon reload` or `bgp summary` are not in the command tree.

**ze pipe.** The offline pipe command. It applies the pipe operators to stdin without a running daemon.

**Ze.** The project. Pronounced like the letter `Z` in French. Thomas is French.

**XFRM.** Linux kernel's IPsec transformation framework. Ze uses XFRM interfaces for route-based IPsec: traffic routed through an XFRM interface is encrypted, traffic arriving on it is decrypted.

**AttrPool.** Per-attribute deduplication pool with per-pool shard counts and per-shard compaction. Reduces memory consumption by sharing identical path attributes across routes.

**templ.** The Go HTML templating compiler Ze renders every web and Looking Glass page with. A `.templ` source compiles to a `_templ.go` file, so a view model is type-checked at build time. Regenerate changed packages with scoped `templ generate` and verify with `./le doc check templ-output`.

**textbuf.** Buffer-based string building library (`internal/core/textbuf/`) used on hot paths to avoid `fmt.Sprintf` allocations. Supports ANSI color with buffer-level toggle, `Repeat`, `PadRight`, and io.Writer interfaces.

**Tracked-build gate.** `./le repo compiles check`. The only check that compiles what git holds rather than the working tree.

**ze-chaos, ze-analyze, ze-perf, ze-test.** Former standalone development programs, now gone. Their replacements are commands of `le`, the development launcher: `./le chaos run` (chaos orchestrator), `./le mrt` (MRT analysis), `./le perf` (BGP propagation benchmarks) and `./le test <suite>` (functional tests).

**ze-iface.** The `rtm_protocol` 253 stamp on every kernel route the interface layer installs (DHCP, RA, PPPoE, PPP). A delete matches on it.

**Audit trail.** The structured local audit log. Records config commit/discard, daemon reload, and failed authentication across every operator surface. Disk-backed JSON-lines when Ze starts from a config file, memory-only for stdin configs. Read with `show audit`. See [Audit](audit).

**ze doctor.** System readiness checker. Runs offline pre-start checks (runtime platform detection plus config, TLS, interfaces, ports, disk space, DNS, clock, NTP, machine-id) with stable diagnostic codes. See [Health Checks](health-checks).

**ze request support archive.** Tech-support bundle generator (formerly `ze support`). Collects 20 static host and config modules plus 10 bounded live runtime modules into one archive, gokrazy-safe with no shell-outs.

**ZeFS.** Ze File System. The blob storage format used for credentials, config, and certificates. Supports per-record CRC32c integrity checks and in-place writes.

**Content-addressed history.** Each committed config version is stored once under `object/<sha256>`, and every read checks the hash. See [Backup and restore](backup-and-restore).

**Anomaly detection.** Ze's behavioral security domain, separate from volumetric DDoS: a per-source pattern-of-life detector plus a shadow-first firewall responder. Surfaced via `show anomaly detect` and `show anomaly shape`.

**Direction-aware mitigation.** DDoS mitigation that classifies a victim as box-local (dropped at INPUT) or transit (dropped at FORWARD, or blackholed upstream via FlowSpec).

**Feature gate.** A `ze_<feature>` build tag that compiles a subsystem out of the binary. Thirty-seven exist, including the BGP engine (`ze_bgp`), the BNG (`ze_l2tp`), IPsec (`ze_ike`), and every management surface. Smaller images, less attack surface; a config selecting a compiled-out subsystem is rejected as unknown. Declared once in `feature-gates.txt`. See [Building](building#feature-gates).

**Flowtriq.** A DDoS incident reporter integration that exports characterized incidents to a Flowtriq collector.

**Freeze-learn.** An anomaly-detector guard that stops a sustained attack from training the baseline to accept it.

**Linux Control Plane (LCP) pair.** A VPP feature that shadows a VPP interface into a Linux TAP so kernel networking, such as the BGP listener, can bind to a VPP-owned NIC. Distinct from PPP's Link Control Protocol.

**Traffic-feature.** A neutral facts layer computed from traffic that both the DDoS and anomaly subsystems consume. Surfaced via `show traffic feature`.

**Candidate path.** A path a protocol offered to the Loc-RIB, whether selected, standing by, or hidden by an import chain. `show rib` lists them, and names on a hidden path the chain that hid it (`hidden-by`, `chain`).

**Loc-RIB import chain.** A filter chain that judges routes entering the Loc-RIB: one per source (`connected`, `static`, `ospf`, `isis` `filter import`) and one central chain, `rib filter import`, that judges every source, BGP included. Each is a `filters [ ... ]` list from the top-level `policy { }` root plus `final accept` or `final reject`. See [System RIB](sysrib).

**Hidden path.** A route an import chain rejected. It stays stored but is never selected and never reaches the FIB; a reload re-judges it, so relaxing the filter installs it without an IGP event. `show rib | hidden` keeps only the hidden ones, each with `hidden-by` and `chain`.

**dns-source.** The ordered list that chooses where a consumer's DNS servers come from. `configured` is the servers written in config, `received` is every learned record, and the L2TP pool also takes `radius` (the Access-Accept's DNS attributes). The default is `source [ configured received ]` with `mode first-usable`; the L2TP pool's default is `source [ radius configured received ]`. The system resolver, the DHCP server, the L2TP pool and the LAN DNS resolver each take one. `show system dns` shows each consumer's selection.

**Feature declaration.** A file under `features/` in the source tree that states one feature's kind, scope, level, scope gaps, real-path tests, interop scenarios and RFCs. The declarations render `docs/features.md` and the [feature inventory](feature-inventory).

**Feature status.** The level a feature declaration states. Supported means every completion criterion holds, including a current recorded green run of each real-path test and interop scenario; Experimental means implemented and reachable through its real entry point without that evidence; Stub-backed means the evidence for an external dependency comes only from a stub harness; (partial) means the named scope gaps are not implemented or not proven.

**Final (policy).** The verdict that ends an import or export policy: `final accept;` or `final deny;`. In a statement, a rule's `accept` or `deny` settles the route at once, and `continue` hands it to the next chain member. The final decides a route that reaches the end of the chain.

**Learned resolver.** A DNS server Ze learned rather than read from config: from a DHCPv4 or DHCPv6 lease, a PPPoE session's IPCP, or a router advertisement's RDNSS option. The `received` source of a `dns-source` list. A configured `name-server` list takes priority.

**Offline fallback.** A command that answers in-process when no daemon is reachable, and only then, so it never shadows the daemon command. `show crashes` and `show host` are the examples: a crash is inspected exactly when the daemon has died.

**RFC 8212 default.** An EBGP session with no import policy contributes no route, and one with no export policy is sent none. Ze applies it at run time, logs one warning per closed direction with the `set` command that opens it, and has no switch to turn it off. IBGP is unchanged.

**System RIB plugin (`rib`).** The plugin that consumes the routes the daemon's Loc-RIB selects, resolves their next hops and builds the FIB output. It registers as `rib`, runs inside the daemon or as an external process, and is a different plugin from `bgp-rib`, which stores BGP routes. See [System RIB](sysrib).

**Runtime doctor check.** A doctor check that reads live daemon state, declared in the `runtime` phase. Only the daemon runs it, as `show doctor`; the local `ze doctor` asks the daemon first and warns `doctor-runtime-not-checked` when none answers. See [Health checks](health-checks).

**Write budget.** The time a BGP session write may take, 30 seconds by default (`ze.fwd.write.deadline`). A peer that accepts no data for a whole budget while keeping TCP open is dropped as `doctor-bgp-peer-not-reading`. See [Peers](peers).

**Orphan announcement.** A FlowSpec rule `ddos-flowspec` recorded as announced that no running responder holds, so it may still be at the peers with nobody to withdraw it. `ze doctor` reports it as `doctor-ddos-flowspec-orphan-announcement`, naming the victim and the fix. See [DDoS](ddos).

**ze-espform.** The TUN interface Ze creates to carry bare ESP for a Child SA whose inbound kernel state is UDP-encapsulated: a raw ESP reader rewrites the datagram with its UDP header into it, so XFRM accepts both ESP wire forms. An eBPF fast path does the same at tc ingress, and stays off while an nftables rule or chain policy on an `ingress`, `prerouting` or `input` base chain could drop the peer's ESP. See [IPsec](ipsec#both-esp-wire-forms).

**removed-during-check.** The `ze data check` finding kind for a key a writer removed after the walk listed it and before it read it. It is a warning, never an error, and the summary counts it apart from what was read. See [Backup and restore](backup-and-restore).

**`$9$` secret.** The reversible form passwords are stored in. Every display path masks it; `ze secret decode` and `ze secret encode` convert by hand.

**Alarm cause hiding (fleet).** Hub alarm correlation (Experimental / post-release) that marks secondary alarms with `hidden-behind` cause IDs when a root-cause alarm such as `Device offline` explains them. Inspected with `show fleet alarm` and `show fleet alarm history | limit name <name>`.

**Config hash chain (fleet).** Per-device SHA-1 configuration hash chain (Experimental / post-release) tracked in `meta/managed/chain-state` to verify agreement between a managed device and its hub and decide between diff delivery and full replay. Reported by `show fleet | status`.

**Config hold / divergence (fleet).** Safety mechanism (Experimental / post-release) where a managed device stops applying hub updates after a local config edit alters its active hash away from its baseline. The device uploads a copy to the hub for resolution via `show fleet divergence`, `update fleet divergence name <name> adopt <version>`, or `request fleet divergence name <name> revert <version> <hub-version>`.

**Data-plane selector (`kernel` vs `vpp`).** The `backend` leaf under `interface`, `firewall`, and `traffic control` that chooses between the Linux kernel data plane (supported in the first release) and VPP (post-release).

**Dataplane drift (`show system drift`).** Read-only comparison between Ze's applied desired state and the live forwarding state across registered subsystems. Narrowed with `| limit subsystem <name>`.

**Flight recorder.** Always-on rolling Go execution trace ring (`internal/core/flightrec`) that freezes into a 4-slot in-memory snapshot ring on stalls or on demand via `request system trace snapshot`, inspected with `show system trace [id <id>]`.

**Host trend monitor.** Daemon background monitor that samples host resources over time and warns on the report bus when sustained growth projects exhaustion (starting with `kernel-memory`). Inspected with `show host trend`.

**Login-service.** A named set of login doors (`system { authorization { login-service <name> { service [ ... ]; } } }`) that restricts which operator surfaces (SSH, web, REST, gRPC, gNMI, MCP, Looking Glass) an account or RADIUS login may access.

## ExaBGP terms

**ExaBGP wrapper (`ze exabgp plugin`).** External `bus { endpoint }` wrapper that runs an existing ExaBGP process script with Ze as the BGP engine, translating between ExaBGP JSON and Ze JSON. On `ze_bgp` builds, it automatically selects `base64` wire transport for UPDATE events. There is no internal `exabgp-bridge` plugin.

**`ze exabgp migrate`.** Converts an ExaBGP configuration file (or, with `--env`, an env file) to Ze syntax. `ze config migrate` is different: it rewrites a current Ze config between the set and hierarchical forms, hashing plaintext passwords; it does not rewrite an older pre-release syntax.

**ExaBGP.** The Python predecessor of Ze. [github.com/Exa-Networks/exabgp](https://github.com/Exa-Networks/exabgp). Same programmable BGP model, single-threaded, more mature, still in production everywhere.

## See also

- [Comparison](comparison) for the per-feature matrix against other BGP daemons.
- [Feature inventory](feature-inventory) for the list of what Ze can do today.
- [Architecture](architecture) for the mental model behind the Ze-specific terms.

> Adapted from [main/docs/glossary.md](https://github.com/ze-software/ze/blob/main/docs/glossary.md).
