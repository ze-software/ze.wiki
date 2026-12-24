> **Pre-Alpha.** This page describes behavior that may change.

Ze includes an experimental native OSPF engine under the `ospf` config root. One engine drives OSPFv2 for IPv4 and OSPFv3 for IPv6. The root container configures IPv4; `ospf { address-family ipv6 { ... } }` enables the OSPFv3 instance on the same engine.

Interface and neighbor state, LSDB flooding, SPF, ABR and NSSA policy, redistribution, and route installation are shared between the two families. Only the wire codec, the raw transport, and the prefix strategy are address-family specific. The IPv4 codec and IPv4 raw transport (protocol 89, `224.0.0.5` / `224.0.0.6`) live in `internal/plugins/ospf`; the OSPFv3 IPv6 codec and IPv6 transport (protocol 89, `ff02::5` / `ff02::6`, link-local source) live in `internal/plugins/ospfv3`.

SPF builds one graph per area from Router-LSAs and Network-LSAs, enforces the RFC 2328 two-way check, derives next-hops from the Router-LSA link data, merges equal-cost next-hops, and installs one route per next-hop. Selected routes go through the shared Loc-RIB to sysrib to fibkernel path ranked at the OSPF distance `rib { distance { ospf } }` declares (default 110). OSPF does not use redistribution events to reach the kernel FIB.

### Filtering what OSPF installs

`ospf filter import` judges each route SPF installs before the Loc-RIB selects it; the LSDB is never filtered. Each installed path carries its OSPF path type (`intra-area`, `inter-area`, `external-1`, `external-2`, and `nssa-1` or `nssa-2` for a route from a Type-7 LSA) and, for an external route, its tag. An OSPFv2 external route always carries the External Route Tag of its LSA; an OSPFv3 one carries a tag only when its LSA sets the T bit (RFC 5340 Appendix A.4.7). A policy statement rule can test `route-type` or `tag` in its `when` block and set the distance in its `set` block. See [Policies](policies).

## Areas and ABR

Areas are declared under `areas`, and each interface binds to a declared area through `interfaces/interface/area`. A router is treated as an Area Border Router (ABR) only when it is active in the backbone (`0.0.0.0`) and at least one other area.

An ABR originates Type 3 Summary-Network LSAs and Type 4 Summary-ASBR LSAs, applies configured area ranges (with optional cost or `not-advertise`), withdraws stale self-originated summaries, accepts backbone summaries when calculating on an ABR, and computes the inter-area cost as the cost to the advertising ABR plus the summary metric.

```
ospf {
    router-id 10.0.0.1
    reference-bandwidth 100000
    maximum-paths 8

    areas {
        area 0.0.0.0 {
            area-type normal
        }
    }

    interfaces {
        interface eth0 {
            area 0.0.0.0
            network-type point-to-point
            hello-interval 10
            dead-interval 40
            priority 1
        }
        interface lo0 {
            area 0.0.0.0
            network-type loopback
        }
    }
}
```

`network-type` accepts `broadcast`, `point-to-point`, `nbma`, `point-to-multipoint`, or `loopback` (see Interface network types below; the OSPFv3 `address-family ipv6` interface omits `loopback`). A loopback record sends no Hellos and opens no raw socket. `router-id` must be a dotted quad when set; if it is omitted, Ze derives one from the highest loopback IPv4 address, then the highest interface IPv4 address. YANG range-checks the numeric leaves: `maximum-paths 1..32`, interface cost `1..65535`, priority `0..255`, and OSPF metrics `0..16777215`.

### Interface cost

An interface advertises its `cost` leaf when it sets one. An interface that sets none is priced by auto-cost: `reference-bandwidth` (Mbit/s, default 100000, range 1..4294967) divided by the link speed. Under the default a 10 Gbit/s link costs 10 and a 1 Gbit/s link costs 100. The result is clamped to 1..65535, because RFC 2328 Appendix C.3 says the cost "must always be greater than 0" and the wire field is two octets.

The speed comes from the kernel and is re-read on every origination pass, so a link that renegotiates re-prices itself. A loopback, a dummy, a tunnel, a bridge and a link with no carrier report no speed and cost 1; a veth reports 10 Gbit/s. The VPP backend, a non-Linux host, and a build with no interface backend report no speed for any interface, so set `cost` explicitly there.

`reference-bandwidth` is router-wide: every OSPFv3 address family prices a link the same way, so one link never advertises two costs. Changing it, or adding, changing or removing an interface `cost`, keeps established adjacencies: Ze re-prices in place and re-originates its Router-LSA at the commit. The same cost is what `show ospf interface` reports and what the TE metric falls back to.

## Interface network types

OSPFv2 stub advertisements include secondary IPv4 prefixes. Each topology pass reads the primary address, its mask and secondary prefixes together; the primary still supplies adjacency and DR identity. A passive broadcast interface advertises subnets at its interface cost. An explicit `network-type loopback` advertises each usable address as a zero-cost /32, independent of its kernel prefix length. Host127 addresses such as Linux's `127.0.0.1` are excluded.

If a running interface's address inventory cannot be read, OSPF retains that area's last complete Router and Network LSAs and retries. Other areas can still publish. The runtime warning and doctor finding identify the interface and its detail command.

Both families select an RFC 2328 / RFC 5340 network type per interface. `broadcast` (the default) elects a DR/BDR and floods to the all-routers multicast group; `point-to-point` forms a single adjacency with no DR; `loopback` (IPv4 only) sends no Hellos and opens no socket. Two non-broadcast types are also available:

- `nbma` (non-broadcast multi-access): a multi-access link with no all-routers multicast. Ze discovers peers only through a per-interface `nbma-neighbor` list (IPv4 keyed by `address`; IPv6 keyed by `router-id` with an optional `link-local`), unicasts Hellos to each configured neighbor at `hello-interval`, and polls silent neighbors at the slower `poll-interval` (default 120 s). A DR/BDR is elected over the eligible (priority > 0) configured neighbors, and the DR originates the Network-LSA. A priority-0 neighbor is polled but never elected. Flooding fans out unicast to each flood-eligible neighbor.
- `point-to-multipoint`: treats a multi-access link as a collection of point-to-point links. No DR and no Network-LSA; a full adjacency forms with every reachable neighbor, and a host route is advertised for the interface's own address (IPv4 as a /32 Router-LSA stub link, IPv6 as a /128 prefix with the LA-bit). Hellos go to the all-routers group, or unicast to an `nbma-neighbor` list when one is configured (the non-broadcast variant).

Configured NBMA neighbor and poll state appears in `show ospf interface`. The `ze_ospf_nbma_neighbors`, `ze_ospf_nbma_polls_total`, and `ze_ospf_ptmp_host_routes` metrics track NBMA and point-to-multipoint operation.

### Unnumbered point-to-point interfaces

An interface can run OSPFv2 without a subnet of its own by borrowing the address of another interface, usually the loopback (`ipv4 unnumbered`). Ze installs the borrowed address as a /32, and OSPF treats a point-to-point interface whose IPv4 address is a /32 as unnumbered (RFC 2328 Section 8.1):

| Behavior | Unnumbered | Numbered point-to-point |
|----------|------------|-------------------------|
| IP source of OSPF packets | the borrowed donor address | the interface address |
| Hello Network Mask | 0.0.0.0 | the interface mask |
| Router-LSA Type 1 Link Data | the interface's ifIndex | the interface address |
| Router-LSA stub link | none: the donor interface advertises the address | the interface subnet |
| SPF next hop | the Full neighbor's Hello source on that interface, or the one recorded while Ze helps it restart | the neighbor's Link Data address |
| Kernel route | `via <neighbor donor address> dev <interface> onlink` | `via <neighbor address> dev <interface>` |

The commit is refused when OSPF runs on an unnumbered unit with any network type other than `point-to-point`, since a /32 gives a DR election no subnet to share. The on-link gateway route is the form FRR installs; it works on Ethernet without proxy-ARP on the neighbor. LFA and TI-LFA alternates across an unnumbered link carry the device and the same flag.

A donor that goes down, or loses the borrowed address, takes the link out of OSPF until the donor recovers and the /32 is restored. The address event names the OS device, so the interface name in the OSPF config must be the OS device name for this to fire at once; the periodic 30-second rescan re-opens the interface either way.

The donor must run OSPF too, usually as a passive interface, because the unnumbered link advertises no route to the borrowed address. `ze doctor` warns with `doctor-ospf-unnumbered-donor-absent` when it does not, and prints the two `set ospf interfaces interface <donor> ...` commands that add it.

Reverse-path filtering decides whether the first Hellos arrive: a neighbor's Hellos come from its donor address, which the kernel has no route to until OSPF learns one. Keep `rp_filter` at 0 on both `all` and the unnumbered device (Linux applies the larger of the two), or keep a route that covers the neighbor's donor, such as a default route out of the link. The FRR interop scenario `ospf-p2p-unnumbered-frr` keeps such a default route on the FRR side.

## OSPFv3 (IPv6)

The IPv6 address family mirrors the area and interface model under `address-family ipv6`. The presence of the `ipv6` container enables the OSPFv3 instance; `instance-id` defaults to 0 and is used for the RFC 5340 per-link demultiplex.

```
ospf {
    router-id 172.30.0.2
    address-family ipv6 {
        instance-id 0
        areas {
            area 0.0.0.0 {
                area-type normal
            }
            area 0.0.0.9 {
                area-type nssa
            }
        }
        interfaces {
            interface eth0 {
                area 0.0.0.0
                network-type point-to-point
            }
            interface eth1 {
                area 0.0.0.9
                network-type point-to-point
            }
        }
    }
}
```

The OSPFv3 transport uses the interface IPv6 link-local (`fe80::/10`) address as the source. If that address is not ready yet (IPv6 Duplicate Address Detection), the interface open is marked pending and retried by the periodic rescan and on `interface/addr-added`. The OSPFv3 packet checksum is the IPv6 upper-layer checksum over a pseudo-header that includes the IPv6 source and destination (RFC 5340), so the transport finalizes it from the egress link-local source on transmit. OSPFv3 sends with IPv6 Hop Limit 1, matching FRR `ospf6d`.

When an interface has *only* a tentative link-local, the open falls back to it so an adjacency can still form in an environment where DAD never completes. The kernel refuses a tentative address as a packet source, so every send fails with `sendmsg: invalid argument` until DAD finishes. The source is therefore re-resolved while it is still tentative and latched as soon as a DAD-complete address appears, so an interface opened mid-DAD self-heals within the second instead of holding an unusable source for the life of the handle. An interface whose DAD never completes behaves as before. Once latched, the steady state is a field read.

### One interface failing to open does not stop the engine

An interface that cannot be opened is logged and skipped, leaving it enabled but not open for the periodic rescan to retry. It no longer propagates a startup failure. Previously the first per-interface error took down every OSPF instance and address family, the plugin exited, and every `show ospf ...` answered `plugin process not running`.

Ordinary operator config triggers this. A virtual link is only accepted on an ABR, so declaring `lo` in a second area is the usual way to make a router one, and `lo` carries `::1` and never an `fe80::/10` address, so it can never satisfy the OSPFv3 link-local requirement.

## Stub and NSSA areas

`area-type` selects `normal`, `stub`, or `nssa`. A stub or NSSA area can set `default-cost` (the injected default metric) and `no-summary true` for a totally-stubby or totally-NSSA area.

A stub area carries no AS-External information. The E-bit is clear in every Hello and Router-LSA originated within it (a Hello whose E-bit does not match is dropped and no adjacency forms), Type 4 ASBR-Summary and Type 5 AS-External LSAs are neither accepted from nor flooded into the area, and each attached ABR injects a single Type 3 default (`0.0.0.0/0`; OSPFv3 injects the equivalent `::/0` as an Inter-Area-Prefix-LSA) at the configured `default-cost`. A totally-stubby area (`no-summary true`) additionally suppresses every inter-area Type 3 summary except that default, so a spoke holds only intra-area routes plus one default.

An NSSA (`area-type nssa`, RFC 3101) is stub-like but permits local external redistribution. The N-bit must match between neighbours (the E-bit stays clear as in a stub). An NSSA ASBR originates Type 7 / NSSA LSAs for the routes it redistributes. In OSPFv3 the P-bit lives in the prefix options and a non-zero IPv6 forwarding address is carried in the external body. A router that cannot inject a Type 5 directly sets the P-bit so its Type 7 is translatable; one that can clears it.

### The NSSA default

RFC 3101 section 2.4 requires an NSSA border router to originate a default into every attached NSSA, with no operator gate. Ze does that in both address families:

| The area | The default it gets |
|---|---|
| A regular NSSA | A Type 7 default with the P-bit CLEAR, from every attached border router. In OSPFv3 this is the NSSA-LSA (`0x2007`) with the P-bit in its prefix options. |
| A no-summary (totally-NSSA) area | A Type 3 default at `default-cost` (OSPFv3: the `::/0` Inter-Area-Prefix-LSA), and no Type 7 default at all (RFC 3101 section 2.7). |

`nssa { default-originate true }` no longer describes the border router. It now means an INTERNAL NSSA router (one that is not an ABR) originates a P-set Type 7 default, and it does so only when it has a usable non-zero forwarding address. It changes nothing on a border router, and it is inert in a no-summary NSSA, where RFC 3101 section 1.3 makes the two mutually exclusive.

On receive, an NSSA border router refuses two shapes of Type 7 default. One is a default whose P-bit is clear (RFC 3101 section 2.4). The other is any Type 7 default at all when the router suppresses Type 3 summary import, which is a no-summary area (RFC 3101 section 2.5). Both gates are address-family neutral.

An ABR attached to an NSSA sets the E-bit in its router-LSA (RFC 3101 section 3.1).

Per-source redistribution into an NSSA sets the Type 7 P-bit only with `nssa-propagate true`; without it the P-bit is clear (RFC 3101 Appendix D). A router that also originates a Type 5 copy clears the P-bit. A P-set advertisement needs a usable forwarding address, and losing that address withdraws it.

```
ospf {
    router-id 10.0.0.1
    areas {
        area 0.0.0.0 {
            area-type normal
        }
        area 0.0.0.9 {
            area-type nssa
            no-summary true
            default-cost 20
            nssa {
                translate-role candidate
                stability-interval 40
            }
        }
    }
    interfaces {
        interface eth0 { area 0.0.0.0 }
        interface eth1 { area 0.0.0.9 }
    }
}
```

### Type 7 to Type 5 translation

Among the ABRs attached to an NSSA, a `candidate` translates unless another ABR of the NSSA, reachable over the NSSA and as an ASBR over the backbone or a regular area, has a higher Router ID or is an `always` translator (RFC 3101 section 3.1). A `never` ABR does not translate, but its Router ID still counts: when it has the highest Router ID, no candidate translates, so set `always` on the router that must translate. The role is configurable per area (`nssa { translate-role candidate|always|never }`) and is sticky across a `stability-interval` (default 40 seconds).

A translator yields a translation only to a functionally equivalent Type 5 (same destination and mask, same metric, same non-zero forwarding address) already originated by a higher-Router-ID translator, meaning a B-bit router in the NSSA (RFC 3101 section 3.2). OSPFv3 compares the prefix rather than the Link State ID. A translated OSPFv3 NSSA-LSA carries only a global forwarding address (RFC 5340 Appendix A.4.7). The section 3.2 clause about reachability over area 0 is not implemented.

The elected translator re-originates each P=1, non-zero forwarding-address Type 7 as a Type 5 onto the backbone (P cleared, Advertising Router set to the translator, forwarding address / metric / tag preserved), counted by `ze_ospf_nssa_translations_total{area}`. A non-elected ABR does not translate, so no duplicate Type 5 reaches the backbone. When the same external prefix is known via a Type 7 (P=1), a Type 5, and a Type 7 (P=0), the route computation prefers them in that order (RFC 3101 section 2.5). E1/E2 type and cost are compared first; the tie-break applies only to equivalent advertisements sharing a non-zero forwarding address, and ends on the higher advertising Router ID.

A Type 7 route requires its advertising ASBR to be reachable inside the originating NSSA, even when a forwarding address is present, and a non-zero forwarding address must resolve through an intra-area route in that NSSA. Type 5 ASBR and forwarding-address resolution never use paths through an NSSA.

## AS-external routes and redistribution

A router becomes an AS Boundary Router (ASBR) when it originates external LSAs, either by redistributing routes from another protocol or through `default-information originate`. An OSPFv2 router that originates an AS-scope Type 11 opaque LSA (Router Information or Traffic Engineering flooded AS-wide) is also an ASBR (RFC 5250 Section 5), because routers in other areas track that LSA's originator through its ASBR routing table entry. The ASBR and ABR roles are independent. OSPFv2 uses Type 5 AS-External-LSAs; OSPFv3 uses AS-External-LSAs (`0x4005`) in normal areas and NSSA-LSAs (`0x2007`) in attached NSSA areas. AS-scoped Type 5 / `0x4005` LSAs live in an AS-wide store, separate from the per-area LSDBs.

Redistribution uses the shared `redistribute` orchestrator. The top-level `redistribute` block enrols the route flow, and the `ospf filter export` chain sets what each external LSA carries:

- `redistribute { destination ospf { import connected; import static; import bgp; } }`, one `import` per source, injects each accepted route as an external LSA in the configured address family (Type 5 for IPv4, AS-External-LSA for normal IPv6 areas, NSSA-LSA for attached IPv6 NSSA areas).
- `redistribute { destination bgp { import ospf } }` exports OSPF-selected routes back into BGP.

`import ospf` into OSPF itself is a runtime no-op (loop prevention: the import source equals the importing protocol). No `plugin` or `attach process` block is needed.

The `ospf filter export` chain judges every redistributed route before Ze originates its LSA. A route the chain rejects is not originated, and one originated before is withdrawn. A policy statement rule on the chain sets the metric (`set metric`, 0 to 16777215), the metric type (`set metric-type type-1` for E1, `type-2` for E2) and the External Route Tag (`set tag`) of the Type 5 (or Type 7) LSA. A route the export chain sets nothing for keeps what the redistribute import chain gave it: that chain's `set metric`, else metric 20, type-2, and the import chain's `set tag`, else its own tag, zero when it carries none. A metric above 16777215 originates as LSInfinity, the way FRR clamps it.

The `ospf redistribute <source>` list holds only `nssa-propagate` (sources `connected`, `static`, `kernel`, `bgp`, `isis`). It has no `metric`, `metric-type` or `tag` leaf: set them with a statement rule matching `protocol [ <source> ]` on the export chain. A tag meant only for a route that carries none goes in a later rule matching `tag [ 0 ]`, with `action next` on the earlier rule so that both run.

A reload that changes the export chain judges the routes OSPF already holds again: a route the new chain rejects has its AS-external LSA flushed, a route it now accepts is originated, and a changed metric, type or tag re-originates the LSA. A reload that fails, in OSPF or in another plugin, restores the previous OSPF interfaces, costs, instances, address families and export chain, and OSPF judges its retained routes against that restored chain again. A failure to restore the engines is reported to the daemon for recovery.

The transaction retains the typed configuration and export chain together. If a later participant rejects the reload, OSPF also restores the previous runtime interface costs and configured instance set. The daemon rollback proof checks live candidate state before refusal and live restored state after the failed reload completes.

```
ospf {
    router-id 10.0.0.1

    default-information {
        originate true
        always false
        metric 10
        metric-type type-2
    }

    filter {
        export {
            filters [ ospf-export-policy ]
            final accept
        }
    }

    areas { area 0.0.0.0 { } }
    interfaces { interface eth0 { area 0.0.0.0 } }
}

policy {
    statement ospf-export-policy {
        rule connected-e1 {
            when {
                protocol [ connected ]
            }
            set {
                metric 30
                metric-type type-1
            }
            action next        # go on to the next rule, edits kept
        }
        rule default-tag {
            when {
                tag [ 0 ]
            }
            set {
                tag 7
            }
            action continue    # leave the statement, on to `final`
        }
    }
}

redistribute {
    destination ospf {
        import connected
        import static
        import bgp
    }
    destination bgp {
        import ospf
    }
}
```

### External SPF and metric types

Received external LSAs are resolved by the external SPF stage, which runs after the intra-area and inter-area route tables are built. Each external is resolved against its ASBR (or a non-zero forwarding address, re-resolved through the route table; unreachable externals are skipped).

| Metric type | Cost formula | Tie-break |
|---|---|---|
| Type 1 (E1) | distance to the forwarding target plus the advertised metric | shortest path wins |
| Type 2 (E2) | the advertised metric only | the forwarding distance |

A Type 1 external always wins over a Type 2 regardless of cost, and any external ranks below an intra-area or inter-area route for the same prefix. Unlike IS-IS, OSPF externals carry an explicit metric type, so E1 routes accumulate the IGP distance while E2 routes do not. The winning path installs as one Loc-RIB path, ranked at the declared OSPF distance (default 110).

### Default-information originate

`default-information originate` advertises a default: `0.0.0.0/0` as an OSPFv2 Type 5, and `::/0` as an OSPFv3 AS-External-LSA with LS Type `0x4005` (RFC 5340 Section 4.4.3.6). A default numbered `0x0005` would be read as link-local scope and flood no further than the neighbours, which is why the two are kept apart. With `always true` it originates unconditionally; with `always false` it originates only while a non-OSPF default route exists in the Loc-RIB (OSPF's own default does not satisfy the condition). The engine re-evaluates the condition at config-apply and live on Loc-RIB default-route changes, withdrawing the Type 5 when the condition lapses.

## OSPFv3 Link-LSAs

OSPFv3 Link-LSAs (`0x0008`) are stored in a link-scoped LSDB keyed by the receiving interface, not in the area or AS-wide stores. Ze originates one self Link-LSA per active OSPFv3 interface, carrying the interface link-local address and the routable IPv6 prefixes, floods it only on that link, and releases the link store when the interface is removed. During database exchange, link-scoped LSAs participate in DD summaries and LS Request lookup using the interface context.

## Multiple address families (OSPFv3, RFC 5838)

The OSPFv3 family can carry several address families over one link, each as a separate OSPFv3 instance distinguished by its Instance ID range: IPv6-unicast 0-31, IPv6-multicast 32-63, IPv4-unicast 64-95, IPv4-multicast 96-127. Configure each under `ospf { address-family { <af> { instance-id N; areas {...} interfaces {...} } } }`, where `<af>` is `ipv6-unicast` (or the bare `ipv6`), `ipv6-multicast`, `ipv4-unicast`, or `ipv4-multicast`. The Instance ID must fall inside the chosen AF's range. Each configured AF runs its own engine instance with a private LSDB, neighbor table, SPF, and Loc-RIB install family.

A router running more than one address family sets the AF-bit in its Hello and DD Options; a non-default AF requires the AF-bit to form an adjacency, while the default IPv6-unicast AF ignores a missing AF-bit for backward interoperability (so a lone IPv6-unicast instance keeps the same on-wire bytes and peers with a legacy `ospf6d`). IPv4-over-OSPFv3 (Instance ID 64-95) carries a 0-32-bit IPv4 prefix and takes its next hop from the IPv4 address in the leading 32 bits of the neighbor's Link-LSA (RFC 5838 Section 2.5). `show ospf ipv6` lists each running AF instance with its address family and Instance ID.

Every other `show ospf ipv6` view answers for each running address family: `neighbor`, `interface`, `spf`, `graceful-restart`, `segment-routing` and the `database` views. Each row, or each database record, carries the `address-family` and `instance-id` of the instance it came from, and each view declares the two as its leading columns, so `| table` and `| text` show them first. Add `| limit address-family <af>` to read one instance only, and `| recursive` for the full detail:

```text
show ospf ipv6 neighbor
show ospf ipv6 neighbor | limit address-family ipv4-unicast
show ospf ipv6 neighbor | limit interface eth0 | limit address-family ipv6-unicast
```

The routes of every OSPFv2 instance and every OSPFv3 address family are in one place, `show rib ospf`. Its `version` and `instance-id` attributes say which instance computed a route, and `| limit family ipv6/unicast` narrows it.

`address-family` takes exactly the four names `ipv6-unicast`, `ipv6-multicast`, `ipv4-unicast` and `ipv4-multicast`, on every view and on `debug ipv6 ospf inject lsa` (which otherwise injects into the IPv6-unicast instance); the bare `ipv6` the config accepts is refused there, with the four names. A family that is not running is refused with the running ones named and the command that lists them, `show ospf ipv6 instance`. With no OSPFv3 address family configured, the list views answer an empty list and the database views the empty `ipv6-unicast` record, and the two segment-routing views answer one record, the IPv6 Segment Routing state of the OSPFv2 Router ID, which belongs to no OSPFv3 instance and carries neither key. `show ospf database router-information | limit address-family <af>` narrows its OSPFv3 part, leaves the OSPFv2 entries whole, and leads its table with `af`, `address-family` and `instance-id`; `show ospf ipv6 database router-information` shows the OSPFv3 entries alone.

## Multi-instance (OSPFv2, RFC 6549)

Several independent OSPFv2 instances can coexist on one physical interface or subnet. RFC 6549 carves an 8-bit Instance ID out of the OSPFv2 common header. Ze runs one full OSPFv2 engine per configured Instance ID (its own LSDB, SPF, and neighbor table), demultiplexed by the Instance ID: a packet whose Instance ID does not match the receiving engine is discarded before any handler runs, so neighbours only form within a matching instance.

An interface joins one or more instances with the per-interface `instance-id` leaf-list; absent, it belongs to base instance 0, which is bit-for-bit identical to base OSPFv2 (so a router with no multi-instance config interoperates unchanged with a legacy peer). The Instance ID has local subnet significance only: it lives in the packet header, is never carried in an LSA, and is never compared across links.

```
ospf {
    router-id 10.0.0.1
    areas { area 0.0.0.0 { area-type normal; } }
    interfaces {
        interface eth0 {
            area 0.0.0.0
            instance-id 0
            instance-id 5
        }
    }
}
```

`show ospf instance` lists each configured instance with its Instance ID and the size of its isolated area/interface/neighbour/database state. The demux exposes `ze_ospf_instances` and `ze_ospf_instance_mismatch_drops_total{interface}`.

## Virtual links

A virtual link (RFC 2328 for IPv4, RFC 5340 for IPv6) is a logical unnumbered point-to-point link that belongs to the backbone but runs through a non-backbone transit area between two area-border routers. It repairs a partitioned backbone or attaches a remote area to Area 0. Configure it under the transit area on both endpoints, keyed by the far endpoint's Router ID:

```
ospf {
    router-id 10.0.0.1
    interfaces {
        interface eth0 { area 0.0.0.0; }
        interface eth1 { area 0.0.0.1; }
    }
    areas {
        area 0.0.0.0 { area-type normal; }
        area 0.0.0.1 {
            virtual-link 10.0.0.2 {
                hello-interval 10
                dead-interval 40
                retransmit-interval 5
                transmit-delay 1
            }
        }
    }
}
```

The transit area must be declared and must not be the backbone, a stub, or (for IPv6) an NSSA; the router must be an ABR; and the remote Router ID must not be this router's own. These are rejected at config validation. The cost is never configured: it is the transit area's intra-area SPF path cost to the neighbour, recomputed every SPF run. When the neighbour reaches Full, the endpoint originates the virtual link into its backbone Router-LSA and sets the V-bit in the transit area's Router-LSA. Virtual-link packets are routed across the transit area, not link-local. Inspect them with `show ospf virtual-links`. The IPv6 family carries its own list under `address-family ipv6`.

An OSPFv3 virtual link needs global endpoint addresses: each endpoint advertises one local `/128` with the LA bit in the transit area's Intra-Area-Prefix-LSA. Ze waits until both are present, and withdraws the virtual interface if either disappears; a subnet-only advertisement cannot supply a host address. Addresses are reconsidered after every SPF run, and unchanged addresses and transit costs keep the adjacency.

Removing a virtual link stops its interface and removes its neighbour state. Changing its Hello or dead timer recreates the interface; a transit cost change updates it in place.

### CE operation (RFC 4577)

Ze runs ordinary OSPF, which is all a CE router needs. It does not implement the PE side: no VRF or OSPF-domain association, no Domain Identifier, no VPN-IPv4 import or export, no DN bit or VPN Route Tag loop prevention, and no sham links. These are not built yet; they have not been declined. With a third-party PE, configure the backbone attachment RFC 4577 Section 4.1.4 requires, directly or by virtual link.

## Segment Routing (RFC 8665, RFC 8666)

Ze implements OSPF Segment Routing over the MPLS data plane as one feature across both families. The IPv4 family (OSPFv2, RFC 8665) rides SR TLVs in the Router Information and Extended Prefix/Link opaque LSAs; the IPv6 family (OSPFv3, RFC 8666) rides them in the OSPFv3 RI Opaque LSA and the RFC 8362 Extended LSAs. Both share the SRGB/SRLB label ranges, the index-to-label arithmetic, and the install through the shared `mpls-fib` bus. SR is off by default and requires `opaque true`.

```
ospf {
    router-id 10.0.0.1
    opaque true
    segment-routing {
        enabled true
        srgb { lower-bound 16000; upper-bound 23999; }
        srlb { lower-bound 40000; upper-bound 40999; }
        prefix-sid 10.0.0.1/32 { index 1; node-sid true; }
    }
    address-family {
        ipv6 {
            segment-routing { enabled true; srgb { lower-bound 16000; upper-bound 23999; } }
        }
    }
}
```

When enabled, the RI LSA advertises SR-Algorithm 0 plus the SRGB/SRLB, the Extended Prefix LSA carries a Prefix-SID for each configured node prefix, and the Extended Link LSA carries an Adjacency-SID (and a LAN-Adjacency-SID on broadcast/NBMA) for each Full adjacency. On reception Ze computes the outgoing MPLS label for a reachable Prefix-SID and applies the next-hop's NP/E/M push/swap/PHP flags. Forwarding is programmed through the `mpls-fib` bus (source tags OSPF-SR for IPv4, OSPFv3-SR for IPv6), by the writer of the selected data plane: `fib-kernel` on the kernel, `fib-vpp` on VPP. As LDP and RSVP-TE do, OSPF-SR waits for the writer's acknowledgement, logs a refused entry with its cause, keeps every entry it wants installed and answers a writer's replay request with them, so on VPP a label emitted before fib-vpp opened, or lost when VPP restarted, is installed when the writer asks. Each entry no writer carried out is reported by the runtime `ze show doctor` check `ospf-sr-label-entries` as a `doctor-fib-mpls-no-writer` error naming the entry and the cause, until a later apply of the same label succeeds. Segment Routing labels are programmed only when OSPF runs inside the daemon: an external OSPF plugin has no event bus. `show ospf segment-routing` and `show ospf ipv6 segment-routing` render the configured ranges, advertised algorithm, this node's Prefix-SIDs, and the allocated Adjacency-SIDs. The kernel takes a labelled packet only on an interface with `mpls { enabled true; }`, so set it on every interface that receives Segment Routing traffic. When both families run Segment Routing, the IPv4 block supplies the advertised SRGB and SRLB, and Ze refuses an IPv6 Prefix-SID whose index does not fit that SRGB or repeats an IPv4 index. The `doctor-ospf-segment-routing-overlap` check reports an SRGB/SRLB overlap before install. Metrics are the `ze_ospf_sr_*` series, each carrying an `af` label.

An SR TLV or sub-TLV of invalid length makes Ze ignore the whole LSA that carries it (RFC 8665 Section 9, RFC 8666 Section 10); a length-invalid Extended Prefix LSA also withdraws the prefixes of its previous instance. When one router advertises more than one Prefix-SID for the same prefix, MT-ID and algorithm, all of them are ignored (RFC 8665 Section 5, RFC 8666 Section 6). Across routers, Ze accepts the same SID and ignores differing ones; that cross-router policy is Ze's, not the RFC's.

## BGP Link-State export

The OSPFv2 and OSPFv3 engines publish their LSDB to the BGP-LS exporter: router and network-pseudonode identities, links and prefixes, with decoded TE and Segment Routing attributes where the LSAs carry them. The two families keep their protocol, instance and area identities separate. A new snapshot follows every LSDB change or SPF run; removing an area or stopping an engine withdraws its snapshot. See [BGP-LS](bgp-nlri-ls) for the export configuration.

## Router Information LSA (RFC 7770)

The `router-information` container carries an `enabled` flag, off by default, and a `scope` leaf-list holding `link`, `area`, or `as`. The scope decides where the RI LSA floods.

```
ospf {
    router-id 10.0.0.1
    opaque true
    router-information {
        enabled true
        scope area
    }
}
```

When `enabled` is true and no scope is written, the scope defaults to area plus AS, which is what a Segment Routing deployment needs (RFC 7770 Section 2.7).

The capability bits describe the router in the scope the LSA floods to (RFC 7770 Section 2.4). Graceful restart and stub router are router-wide; the TE bit follows the scope. An AS-scope RI LSA sets it when any interface runs TE. An area-scope RI LSA sets it only when an interface of that area runs TE, and in the backbone also when TE runs only on inter-AS links. A link-scope RI LSA sets it when that interface runs TE. The `ze_ospf_ri_capability_bits` gauge reports the router-wide (AS-scope) word.

A configuration naming exactly ONE scope advertised at both scopes until 2026-08-23. One scope is now honored as written. Read the flooding scope of a one-scope router before you upgrade: an RI LSA it used to flood AS-wide will stop at the area boundary.

## Traffic Engineering (RFC 3630, RFC 5392)

Ze implements the OSPFv2 Traffic Engineering LSA as a consumer of the opaque-LSA carrier (Opaque type 1 for intra-area TE, Opaque type 6 for inter-AS TE). TE is not a routing change: the LSAs flood by scope and feed a passive Traffic Engineering Database (TED) that never triggers SPF. It requires `opaque true` and a stable TE `router-address`.

```
ospf {
    router-id 10.0.0.1
    opaque true
    router-address 10.0.0.1
    areas { area 0.0.0.0 { area-type normal; } }
    interfaces {
        interface eth0 {
            area 0.0.0.0
            traffic-engineering {
                enabled true
                te-metric 100
                max-bandwidth 1250000000            # bytes/second
                max-reservable-bandwidth 1000000000 # bytes/second
                admin-group 5                        # 32-bit mask, LSB = group 0
            }
        }
    }
}
```

The TE metric is independent of the OSPF cost and defaults to it when unset. An inter-AS TE link (RFC 5392) is a proxied advertisement with no adjacency on the link; configure it with an `inter-as` sub-block carrying the remote AS (required) and at least one remote ASBR ID, and a flooding `scope` of `area` (Type 10) or `as` (Type 11, AS-wide). `show ospf te-database` renders the TED; `show ospf database | limit type opaque-area` and `| limit type opaque-as` decode any TE LSA body inline. Metrics are the `ze_ospf_te_*` series. An interface carrying an `inter-as` block is passive whatever its `passive` leaf says: Ze sends no Hello and forms no adjacency over it (RFC 5392 Section 4), while still originating its TE advertisement.

## Fast reroute: LFA and TI-LFA (RFC 5286)

Ze computes a loop-free backup next-hop for each primary next-hop and shows it, but does not use it for forwarding: after a link or node failure, traffic recovers only when OSPF converges again. Use this feature to see which prefixes a backup could protect, not to shorten an outage. It changes no OSPF packet on the wire and is off by default.

```
ospf {
    router-id 10.0.0.1
    opaque true
    segment-routing { enabled true; }   # TI-LFA repair labels need it
    fast-reroute {
        enabled true
        mode ti-lfa          # lfa (default) or ti-lfa
        node-protection true # prefer node-protecting alternates
    }
}
```

Base LFA (RFC 5286) selects, per primary next-hop, a directly-connected neighbour that satisfies the loop-free inequality, preferring node-protecting over link-protecting alternates. TI-LFA (`mode ti-lfa`) adds a fallback where no directly-connected LFA exists: it computes the post-convergence SPF and builds a Segment Routing repair label stack. TI-LFA repair labels require Segment Routing and are IPv4-only; OSPFv3 gets base-LFA next-hop selection through the same seam. A link costed out at MaxLinkMetric (`0xffff`, RFC 6987 Section 3) is never chosen as a loop-free alternate. In multi-area topologies where the local-area SPF cannot see the real path (an inter-area prefix via more than one ABR, an external via more than one ASBR, or the backbone with virtual links), the LFA is suppressed rather than computed wrong. `show rib ospf | fast-reroute` gives each primary next-hop a row that says whether it is `protected` and, when it is, its `backup` next-hop, its `backup-class` (node/link/downstream) and its TI-LFA `repair-labels`. Metrics are the `ze_ospf_fast_reroute_*` series.

**Gap: the backup is computed and shown, but not used for forwarding.** The Linux kernel route holds the primary path only. The kernel has no standby next hop in a multipath route and refuses the link-down flag from userspace, so Ze does not program the backup. When the primary link fails, traffic is not moved to the backup: it recovers only when OSPF converges again. While any installed route holds a backup that is not programmed, `show warnings` carries one `doctor-fib-backup-not-programmed` warning with the number of such routes.

## Graceful Restart (RFC 3623, RFC 5187)

Graceful Restart lets Ze restart or reload its OSPF control software while staying on the forwarding path (non-stop forwarding). It is one feature across both families; only the Grace-LSA wire object differs (OSPFv2 carries it as a link-local Type-9 Opaque LSA, OSPFv3 as a native link-scope LSA). Configure it under a single family-neutral `graceful-restart` container (a top-level container drives both families unless the OSPFv3 family sets its own):

```
ospf {
    router-id 10.0.0.1
    graceful-restart {
        restarter {
            support planned          # disabled (default), planned, or planned-and-unplanned
            restart-interval 120     # grace period, 1..1800 s
        }
        helper {
            support true             # default
            strict-lsa-checking true # default
        }
    }
}
```

A daemon restart prepares itself. To prepare the base OSPFv2 instance by hand, run `request ospf graceful-restart` right before the restart: from then on that instance keeps its routes and labels as they are. If no restart follows within `restart-interval`, Ze ends the preparation and reports `doctor-ospf-graceful-restart-lapsed`.

As the restarting router Ze ensures the FIB is current, originates one Grace-LSA per interface, persists the restart fact to non-volatile storage, and stops without withdrawing routes. A Grace-LSA originated during a restart is flooded to AllSPFRouters even when no neighbour is up yet (RFC 3623 Section 5), so helpers see an unplanned restart. On resume it suppresses self-LSA origination and route install, retains the pre-restart kernel routes, and exits when all pre-restart adjacencies are Full again or when the grace period expires, whichever is first. Ze does not implement the third RFC 3623 trigger, an inconsistent LSA. As a helper it keeps advertising the adjacency to a restarting neighbour until the Grace-LSA is flushed, the grace period expires, or (with strict LSA checking) a topology change would have flooded to the restarter. On an OSPFv2 broadcast, NBMA or point-to-multipoint segment the restarting router is the neighbour at the IP interface address the Grace-LSA body carries; elsewhere, and always for OSPFv3, it is the Grace-LSA's Advertising Router. A flush is matched the same way, and a flush on such a segment that carries no address, or names one no neighbour holds, is ignored: Ze then keeps helping until the grace period expires, as FRR does. With GR disabled (the default) Ze originates no Grace-LSA and restarts as a router without the feature. `show ospf graceful-restart` and `show ospf ipv6 graceful-restart` report per-family restarter and helper state; `doctor-ospf-graceful-restart-nvs` warns when the non-volatile store cannot be opened. Metrics are the `ze_ospf_gr_*` series.

**OSPF uses the daemon's own store.** It reads and writes restart state and the RFC 7474 boot count through state requests to the daemon, so it opens no second store and needs no `ze.config.dir` pin. Initialization durably increments the boot count and reads restart state before any packet is processed. A state store that is unavailable or corrupt stops initialization: there is no clock-derived fallback. Saving the new boot count does not hold up the start: until it is saved, only the interfaces with a cryptographic key chain stay silent, and Ze reports `doctor-ospf-boot-count-pending` when that takes more than 5 seconds. A reload whose new engines cannot read that state, and whose running engines cannot read it again either, says so: the error says to run `ze doctor` and fix the store problem it reports (or `ze init` when Ze has no persistent store), and names a daemon restart as the last repair. Restart writes wait for the daemon's durable acknowledgement.

## BFD (RFC 5880, RFC 5881)

Single-hop BFD can be enabled per interface in both families. When a neighbour reaches Full, Ze opens a single-hop BFD session (an IPv6 link-local pair for OSPFv3); a BFD-detected failure declares the neighbour down far faster than the router-dead interval, and OSPF otherwise runs on the Hello/Dead timers.

```
bfd { enabled true; }
ospf {
    router-id 10.0.0.1
    areas { area 0.0.0.0 { area-type normal; } }
    interfaces {
        interface eth0 {
            area 0.0.0.0
            bfd {
                enabled true
                min-tx 50       # ms
                min-rx 50       # ms
                multiplier 3
            }
        }
    }
}
```

The top-level `bfd` block is required: an OSPF interface that enables BFD without it is refused. BFD is driven through the shared `bfd` plugin over the event bus. If that plugin is not loaded, OSPF still forms adjacencies on the Hello/Dead timers and `ze doctor` reports `doctor-ospf-bfd-plugin-absent`. The session state is annotated onto each neighbour in `show ospf neighbor`. Metrics: `ze_ospf_bfd_sessions`, `ze_ospf_bfd_session_down_total`, `ze_ospf_bfd_register_failures_total`.

## LDP-IGP synchronization (RFC 5443, RFC 6138)

LDP-IGP synchronization holds a link at maximum cost (point-to-point) or withholds its transit link (broadcast, non-cut-edge) until LDP is synchronized, so transit traffic is not black-holed before the label bindings exist. It is a local metric-origination mechanism that adds no wire format, and it works in both families through the shared interface model.

```
ospf {
    router-id 10.0.0.1
    areas { area 0.0.0.0 { area-type normal; } }
    interfaces {
        interface eth0 {
            area 0.0.0.0
            ldp-sync {
                enabled true
                holddown 10   # seconds to wait after the LDP session is up
            }
        }
    }
}
```

The per-interface state machine holds the link not-synchronized until LDP signals the session is up, waits out the `holddown` estimate that all bindings are exchanged, then restores the configured cost. The coupling to LDP is only over the event bus, so removing the LDP plugin leaves OSPF compiling and an ldp-sync interface simply stays not-synchronized. `show ospf ldp-sync` lists each interface with its state (not-synchronized / hold-down / synchronized), remaining hold-down, and effective metric. Metrics: `ze_ospf_ldp_sync_state`, `ze_ospf_ldp_sync_transitions_total`, `ze_ospf_ldp_sync_holddown_expired_total`, `ze_ospf_ldp_sync_costout_seconds`.

## Authentication

OSPFv2 packets can be authenticated per interface with a named key chain (RFC 2328 Appendix D, RFC 5709, RFC 7474). The scheme is selected by the key algorithm and the chain's `extended-sequence` flag.

| AuType | Scheme | Selected by |
|---|---|---|
| 0 | None | no chain bound |
| 1 | Simple 8-byte cleartext password | `algorithm simple` |
| 2 | Keyed-MD5 or HMAC-SHA-1/256/384/512 | `algorithm md5` / `hmac-sha-*`, `extended-sequence false` |
| 3 | Same HMAC-SHA algorithms with a 64-bit extended cryptographic sequence number | `algorithm hmac-sha-*`, `extended-sequence true` |

Every outgoing packet is signed and every incoming packet is verified before it reaches the ISM/NSM/LSDB. A packet that fails is dropped before any protocol processing and increments `ze_ospf_auth_failures_total{interface,reason}`. All digest and password comparisons are constant-time. The received sequence number is checked per neighbour for AuType 2 (RFC 2328 Appendix D keeps one sequence number per neighbour, whatever the packet type or key), and per neighbour and packet type for AuType 3 (RFC 7474 Section 2). AuType 2 discards only a sequence number lower than the stored one (RFC 2328 Appendix D.4.3); the strictly-greater rule belongs to AuType 3. For AuType 3 the IP source address is bound into the digest (RFC 7474 Section 5), and the high word of the sequence is a boot count durably reserved in the daemon's store before packets are sent. A low-word wrap reserves another boot count first; if that reservation fails, packets are suppressed until it succeeds.

After replacing the router or losing the stored boot count, replace the OSPF keys before resuming adjacencies (RFC 7474 Section 8): an empty store cannot tell a new installation from lost state.

Keys are organised as named chains for hitless rotation: the key whose `send-lifetime` covers the current time signs, and every key whose `accept-lifetime` covers the current time is accepted. A packet made with a key outside its accept window is dropped and counted as `accept-lifetime` in `ze_ospf_auth_failures_total` (RFC 7474 Section 4). Overlap the two windows to roll a key without dropping the adjacency; close an `accept-lifetime` while a successor key is live and the key retires without editing the chain. When every key of a chain has expired, Ze keeps the chain's last key for signing and verification as if its lifetime were infinite (RFC 5709 Section 3.2), logs a warning and emits the `ospf` `last-key-expiration` event, so authentication never lapses and the adjacency stays up until you configure a new key. A key with no `accept-lifetime` is accepted at every time. A `key-chain` reference that names no `key-chains` entry is refused at validation, and the error names the chain, so a typo can no longer leave the protocol running unauthenticated. To use the chain bound to the area, leave the interface at `authentication { mode inherit }`, the default. To bind a chain to one interface, name it in the interface's `key-chain` and set `mode` to the algorithm of its keys: with `mode inherit` Ze does not read the interface's own chain. `authentication { mode none }` runs one interface without authentication in an area that has a chain. Secrets are stored `$9$`-encoded and never appear in plaintext in `show configuration` or backups.

```
ospf {
    router-id 10.0.0.1
    key-chains core {
        extended-sequence true
        key 1 {
            algorithm hmac-sha-256
            secret $9$encoded
        }
    }
    areas {
        area 0.0.0.0 {
            authentication { key-chain core }
        }
    }
    interfaces {
        interface eth0 {
            area 0.0.0.0
            authentication { mode inherit }
        }
    }
}
```

**A key or chain that cannot work is refused** at commit, at reload, by `ze config validate` and at start, so Ze does not start with one in a saved configuration:

- a lifetime that ends at or before its start, or a key with no `secret`, in a chain an interface uses;
- a `simple` password over 8 octets, in any chain;
- an interface that asks for authentication and gets no key, because its chain is empty, because no chain is named, or because it names its own chain under `mode inherit` while the area names none;
- an `md5` or `hmac-sha` mode with a chain in which a `simple` password signs at some time;
- a time between two `send-lifetime` windows at which no key signs;
- `mode none` on an interface that names a `key-chain`.

An `md5` secret over 16 octets works, but Ze uses its first 16 octets only and `ze doctor` warns.

**A key signs nothing before its `send-lifetime` starts.** When every key of the chain starts later, OSPF waits on the interface until the first one does, and `ze doctor` reports `doctor-ospf-auth-key-not-started`. A router that learns the time through OSPF can then wait for ever, so keep one key without a `start`, or an NTP server it reaches without OSPF.

**Moving from a password to a digest.** A chain can hold a `simple` key and a cryptographic one. Once the digest signs, Ze accepts the password only when its `accept-lifetime` has an `end`, and only until then. The password crosses the link in clear and anybody who captures it can form an adjacency until that time, so keep it short. `ze doctor` reports `doctor-ospf-auth-password-accepted` meanwhile.

OSPFv3 packets can carry an RFC 7166 Authentication Trailer; when its signer is installed the OSPFv3 packet checksum is left zero and the trailer provides integrity.

### OSPFv3 IPsec (RFC 4552)

An OSPFv3 interface can instead be protected with manual-keyed IPsec (RFC 4552), a path distinct from the RFC 7166 authentication trailer and mutually exclusive with a per-interface key chain. On interface up Ze installs transport-mode kernel Security Associations plus protocol-89 policies scoped to that interface; the kernel then applies AH or ESP below the socket and discards unprotected or failed-integrity OSPF packets. OSPFv3 never runs unprotected on such an interface: when Ze cannot install the protection, OSPFv3 stays down there, `ze doctor` reports `doctor-ospfv3-ipsec-interface-down`, and Ze tries again every 30 seconds. RFC 4552 uses manual keying only (IKE cannot key the multicast group), so one shared key and SPI protect both directions.

```
ospf {
    router-id 10.0.0.1
    address-family {
        ipv6 {
            areas { area 0.0.0.0 { area-type normal; } }
            interfaces {
                interface eth0 {
                    area 0.0.0.0
                    ipsec {
                        spi 256
                        protocol esp        # esp (default) or ah
                        algorithm sha256    # sha1 / sha256 / sha384 / sha512
                        key <hex>
                        # optional ESP confidentiality:
                        encryption-algorithm aes256   # null / aes128 / aes256
                        encryption-key <hex>
                        replay-window 0     # 0 (default) or 32..255 packets
                    }
                }
            }
        }
    }
}
```

Give each interface its own `spi` (256 or higher; 0-255 are reserved) to give it its own SA. Two interfaces with the same `spi` and `protocol` share one SA: the rest of their `ipsec` blocks must then be the same, with `replay-window 0`, and Ze refuses the config when it is not. The `key` length must match `algorithm` (sha1 40, sha256 64, sha384 96, sha512 128 hex characters). An interface installs one SA per destination, all with the same SPI and key: `ff02::5`, `ff02::6`, the interface's own link-local address, and each neighbour's. Write the block under `address-family ipv6`: every other OSPFv3 address family on the interface uses it, and Ze refuses a block under one of them. It does not work on an XFRM interface. Changing a value restarts OSPFv3 on the interface, so its adjacencies stay down until the neighbours match.

`replay-window` is the kernel's anti-replay window, for AH and ESP alike: 0 disables it, otherwise 32..255. The default 0 follows RFC 4302 Section 5, which says manually keyed SAs SHOULD NOT use anti-replay: nothing rekeys these SAs, so after a peer restart its sequence starts again at 1 and a receiver holding an old window drops its packets until the receiving interface bounces. Per-interface IPsec status (configured, protocol) appears in `show ospf ipv6 interface`. Metrics: `ze_ospfv3_ipsec_sas`, `ze_ospfv3_ipsec_policies`, `ze_ospfv3_ipsec_install_failures_total`, `ze_ospfv3_ipsec_kernel_drops_total`. When a neighbour does not come up, read the `reason` label of that last counter: `unprotected` (the neighbour sends without IPsec), `no-sa` (another `spi` or `protocol`), `auth-failed` (another key or algorithm), `replayed`, `sa-mismatch` or `no-policy`. The counter is for the whole node, so its `interface` label is empty.

## Web UI

The neighbor and database views are available in the web UI, with live updates over SSE.

| URL | Purpose |
|---|---|
| `/ospf` | OSPF process and neighbor view. |
| `/ospf/database` | LSDB browser, live SSE updates. |

## CLI commands

Operational state is available through the `show ospf` command tree.

| Command | Output |
|---|---|
| `show ospf` | Process summary: router-id, ABR/ASBR status, areas, and the active stub-router / max-metric state. |
| `show ospf instance` | Each configured multi-instance (RFC 6549) engine with its Instance ID and isolated state size. |
| `show ospf neighbor` | Neighbour adjacencies and their states, including BFD session state. `show ospf neighbor 192.0.2.1` selects by router ID, `\| limit interface eth0` by link. |
| `show ospf interface` | Per-interface OSPF state, including NBMA neighbor and poll state. `show ospf interface eth0` selects one. |
| `show ospf database` | Every LSA. `\| limit type <type>` keeps one LS Type: `router`, `network`, `summary`, `asbr-summary`, `external` or `nssa-external`. |
| `show ospf database \| limit type opaque-area` (or `opaque-link`, `opaque-as`) | Opaque LSAs by scope (Type 9/10/11), with TE / RI / Extended / SR bodies decoded inline. |
| `show ospf database router-information` | RFC 7770 Router Information LSAs for both address families, leading with columns `af`, `address-family`, and `instance-id`. `\| limit address-family <af>` filters the OSPFv3 part while leaving OSPFv2 entries intact. |
| `show rib ospf` | The routes OSPF computed, OSPFv2 and OSPFv3, one row per primary next-hop. There is no `show ospf route`. Narrow with `\| limit family ipv6/unicast` or `\| limit exact 10.0.0.0/24`. |
| `show rib ospf \| fast-reroute` | Each primary next-hop with its computed backup, protection class, and TI-LFA repair labels. |
| `show ospf spf` | Per-area SPF run state: last run time, duration, node count, pending state, current throttle delay. |
| `show ospf border-routers` | Reachable ABRs and ASBRs with area, metric, and next-hop set. |
| `show ospf virtual-links` | Configured virtual links with transit area, remote router-id, adjacency state, and computed cost. |
| `show ospf te-database` | RFC 3630 / RFC 5392 Traffic Engineering Database. |
| `show ospf segment-routing` | Configured SRGB/SRLB, advertised algorithm, Prefix-SIDs, and Adjacency-SIDs. |
| `show ospf graceful-restart` | Restarter and helper state. |
| `show ospf ldp-sync` | Per-interface LDP-IGP synchronization state. |
| `show ospf ipv6 ...` | The OSPFv3 (IPv6-family) equivalents: `interface`, `neighbor`, `database`, `spf`, `instance`, `graceful-restart`, `segment-routing`. Each answers for every running address family, and takes `\| limit address-family <af>` to read one. Per-interface RFC 4552 IPsec status appears in `show ospf ipv6 interface`. |

The runtime can be reset without reconfiguring:

| Command | Effect |
|---|---|
| `clear ospf process all` | Tear down every adjacency and re-run SPF. `clear ospf process` alone is refused. |
| `clear ospf neighbor all` | Re-form every adjacency. `clear ospf neighbor` alone is refused. |
| `clear ospf counters` | Reset the SPF-run log. |
| `request ospf graceful-restart` | Prepare the base OSPFv2 instance for a planned restart. |

## See also

- [Redistribution](redistribution) for the cross-protocol import/export model OSPF shares with BGP and IS-IS.
- [FIB](fib) for the Loc-RIB to sysrib to fibkernel installation path.
- [BFD](bfd) for sub-second forwarding-failure detection.
- [Web UI](web-ui) for the browser surfaces, including `/ospf`.
- [Plugins](plugins) for the plugin list.

> Adapted from [main/docs/guide/ospf.md](https://github.com/ze-software/ze/blob/main/docs/guide/ospf.md).
