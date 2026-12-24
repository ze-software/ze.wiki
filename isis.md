> **Pre-Alpha.** This page describes behavior that may change.

Ze implements IS-IS (Intermediate System to Intermediate System, ISO/IEC 10589 as updated by RFC 1195 / RFC 5305 / RFC 5308 / RFC 5301) as a native link-state interior gateway protocol that runs directly over Layer 2. It builds adjacencies, floods a link-state database, runs SPF, and installs the resulting routes into the kernel FIB through the same Loc-RIB path as every other protocol (declared IS-IS distance, default 115, tagged `RTPROT_ze`).

IS-IS runs as the `isis` plugin. It needs a raw `AF_PACKET` socket (`CAP_NET_RAW`); without it the engine forms no adjacencies.

## Levels and areas (NET addressing)

IS-IS routers belong to an area and operate at Level 1 (intra-area), Level 2 (inter-area / backbone), or both. The router's identity comes from its Network Entity Title (`net`): at least one NET is required, and the System ID is derived from the 6 octets before the NSEL of the first NET unless an explicit `system-id` is given.

| Leaf | Meaning |
|------|---------|
| `net` | Network Entity Title, e.g. `49.0001.0000.0000.0001.00`. Area address + System ID + NSEL. |
| `level` | `l1`, `l2`, or `l1-l2` (operate at both levels). |
| `system-id` | Optional explicit 6-octet System ID; must match the System ID embedded in the first NET. |
| `hostname` | Dynamic hostname advertised in TLV 137 (RFC 5301). |
| `lsp-lifetime` | Maximum LSP age in seconds (default 1200). |

### The dynamic hostname

`hostname` is flooded in the Dynamic Hostname TLV 137, and a peer renders it wherever it would otherwise print a 6-octet system ID. RFC 5301 section 3 encodes the value in 7-bit ASCII and calls its content a domain name, so Ze enforces both at the config boundary.

| Rule | Limit |
|---|---|
| Character set | Printable ASCII only, space (0x20) to tilde (0x7e). |
| One label | 1 to 63 octets (RFC 2181 section 11). |
| The whole name | 1 to 255 octets, separators included. |
| Trailing dot | One is permitted, and it marks the root. |

The character rule bounds octets, not vocabulary: RFC 2181 section 11 forbids restricting WHICH characters a label carries, so `core_1` and a name with spaces are both accepted.

A name outside that shape is REFUSED, not repaired. `ze config validate` and a commit both fail, and the error names the offending octet or label. Ze applies no IDNA ToASCII conversion: `café.example` would reach the wire as `xn--caf-dma.example` while the config file still read `café.example`, and the name a peer sees must be the name the operator wrote. Use the ASCII form directly.

A hostname a PEER advertises is untrusted, so it is accepted whatever its octets and filtered only for display (RFC 5301 section 4). Rejecting a peer's LSP over its hostname would hand any neighbor a way to break this router.

## Interface configuration

The instance `level` limits every interface, including passive ones. In an L2 instance, an omitted interface level or `l1-l2` uses only L2. An `l1-l2` instance can restrict an interface to L1 or L2. An enabled interface with no level in common is refused at startup or commit; set its level to `l1-l2` to use the instance's levels. `show isis interface` reports the effective level. `ze doctor` reports the mismatch as `doctor-isis-interface-level-mismatch`, naming the interface and the command that sets its `level` to `l1-l2`, even when a partial configuration has no NET yet.

Interfaces are configured under a single `interfaces { }` container holding a keyed `interface <name>` list. The name is the Ze *logical* interface name, which equals the kernel device by default but can be bound to a different kernel device through an `os-name` selector; IS-IS resolves the logical name to its kernel device through the shared iface resolver.

```text
isis {
    net 49.0001.0000.0000.0001.00
    level l1-l2
    lsp-lifetime 1200
    hostname r1
    interfaces {
        interface eth0 {
            circuit-type point-to-point
            metric 10
            hello-interval 10
            hold-multiplier 3
            priority 64
            address-family ipv4-unicast { }
        }
        interface eth1 {
            passive true
        }
    }
}
```

| Leaf | Meaning |
|------|---------|
| `circuit-type` | `broadcast` (LAN) or `point-to-point`. |
| `metric` | Link cost advertised in the wide-metric IS Reachability TLV. |
| `hello-interval` | Seconds between Hellos. |
| `hold-multiplier` | Hold time = `hello-interval * hold-multiplier`. |
| `priority` | DIS election priority on broadcast circuits (0..127, default 64). |
| `passive` | Form no adjacency, but still advertise the interface prefix. |
| `address-family` | Enable `ipv4-unicast` and/or `ipv6-unicast` on the circuit. |

Per-interface `level-1 { }` / `level-2 { }` containers override metric, timers, and DIS priority per level, and carry the per-circuit `key-chain` used for Hellos. Each level runs its own Hello timer, so a per-level `hello-interval` or `hold-multiplier` takes effect on that level alone.

### Changing an interface parameter on a running router

A commit reaches the circuit that is already up; Ze does not wait for a link flap, a `disable`, or a restart. Adding the first NET to an idle daemon also starts receive processing, aging, flooding and link monitoring.

`metric`, `priority`, `hello-interval`, `hold-multiplier` (and the same four under `level-1` / `level-2`) and the per-level `key-chain` are written into the running circuit without touching any adjacency. A new hello interval is announced with one IIH sent at the commit, carrying the new holding time, so raising `hello-interval` from 3 to 30 seconds keeps the adjacency up.

Three parameters decide what the circuit is, and changing one closes and reopens it, which flaps every adjacency on the link:

| Parameter | Why it cannot change in place |
|-----------|-------------------------------|
| `circuit-type` | Broadcast and point-to-point use different Hello PDUs, and only broadcast holds DIS state. |
| `level` | The level set fixes which adjacencies form and how many Hello timers run. |
| `address-family` | The family set fixes the IPv6 link-local address the Hello carries. |

Changing the NETs, System ID or level set rebuilds every active circuit; the old Hello sender is drained first so the link never transmits the old identity. Removing an interface, or setting `enabled false` or `passive true`, closes its circuit.

Configuration transactions retain the running typed configuration and export chain for rollback. If a later participant rejects a reload, IS-IS restores its previous runtime levels, metrics and circuit set. A circuit-open failure is returned to the transaction; a failed attempt to restore running state is reported rather than accepted as a successful rollback. Retired circuit callbacks and delayed Hello sends cannot act on a replacement circuit that reuses the same interface name.

Rollback also restores the export chain and the circuits closed by removing the last NET. A raw-circuit failure refuses the change and restores the running config before answering; an added interface whose raw open failed stays disabled for later link events. If that repair fails too, the error reports lost running state and the engine attempts rollback, restarting the plugin when rollback fails. Run `ze doctor` to diagnose the raw-socket or interface problem the error names.

## LAN versus point-to-point

A **point-to-point** circuit forms a single adjacency with the neighbour directly: no DIS, no pseudo-node. It uses the P2P IIH PDU and three-way handshake (RFC 5303, TLV 240). Point-to-point links also send and receive ISO 9542 ISHs; an ISH starts discovery but cannot establish or sustain an Up adjacency. Ze does not require an ISH either: a neighbour that sends only IS-IS Hellos still forms its adjacency.

A **broadcast** (Ethernet, multi-access) circuit does not form a full mesh. Routers exchange LAN IIH PDUs, elect a Designated IS (DIS) per level, and represent the segment as a single pseudo-node.

**DIS election.** Every router advertises a DIS priority (0..127, default 64) in its LAN Hello. The highest priority wins; an equal priority breaks to the higher interface MAC. Priority 0 is allowed (it lowers preference but does not stop a MAC-tiebreak win). Election runs independently for Level 1 and Level 2, so one router can be the L1 DIS and another the L2 DIS on the same segment.

**Pseudo-node.** The elected DIS originates a pseudo-node LSP that lists every router on the segment as a neighbour at metric 0. Every router then advertises the LAN as a single link to the pseudo-node, so a LAN with N routers appears as one node with N spokes instead of an N*(N-1) mesh. This is automatic; nothing to configure beyond the priority. If the DIS leaves, the survivors elect a new DIS and a router that loses the role purges its pseudo-node before yielding, so the topology never shows a stale LAN node. Election is damped against flaps.

## Adjacencies

Routers discover each other by exchanging Hellos (IIH). When the holding time on a circuit elapses without a Hello, the adjacency times out and is torn down. Inspect adjacencies with `show isis neighbor` (system-id, interface, level, state, hold time).

`clear isis adjacency all` tears down every adjacency without closing the circuit (`clear isis adjacency` alone is refused); each neighbour re-learns from the next Hello, driving a full LSP re-origination and SPF re-run.

## Link-state database and SPF

Each router floods Link State PDUs (LSPs) describing its own links and reachable prefixes; the union of every router's LSPs forms the link-state database (LSDB). LSPs are stored verbatim (a single owned copy of the PDU bytes) with parsed freshness metadata, and re-flood byte-for-byte even when they carry TLVs Ze does not understand. Sequence numbers, Fletcher checksums, aging, purges, and 256-fragment fragmentation follow ISO/IEC 10589.

From the synchronised LSDB, Ze runs a Dijkstra SPF over the topology and extracts routes. Inspect the database with `show isis database` (one row per LSP) or `show isis database | recursive` (each LSP's TLVs decoded), and recent SPF runs with `show isis spf-log` (time, level, trigger, duration, node count).

### Which LSPs are this node's own

Every row of `show isis database` and `show isis database | recursive` carries an `own` field, `true` on the LSPs this node originated and `false` on the LSPs it learned. The field is present on every row, in the text column and in the JSON key, so a filter can separate "not ours" from "this build does not report ownership". The marker is a field and never a character glued to `lsp-id`: `*` is an input token in Ze, and a sigil on an identifier does not survive `| json` or a match on the ID.

| What you see | What it means |
|---|---|
| An `own` LSP whose `lifetime` falls toward 0 | The refresh timer is not re-stamping it. At 0 the node disappears from every neighbour's database. |
| An `own` LSP with `purged` set | This node withdrew the LSP itself (a fragment its state shrank past, a pseudo-node it yielded with the DIS role, an LSP ID suspended after a sequence wrap), or the refresh failed and it aged out. The daemon logs `isis: own LSP purged` at warn for the same event. |

### When another router claims one of this node's LSPs

A system is the only authority for its own LSP IDs. When an LSP arrives carrying one of this node's LSP IDs at a sequence above the one this node issued, a zero-lifetime purge included, Ze does not store it and does not flood it onward. It raises its own origination sequence above the claimed value, regenerates the LSP, and floods the fresh copy on every circuit of the level, so the copy every neighbour keeps is this node's own. ISO/IEC 10589 clause 7.3.16.4 c) and clause 7.3.16.1 require that answer, and the same text is published as RFC 1142 sections 7.3.16.4 and 7.3.16.1. The answer is logged once at warn: `isis: own LSP claimed by another system, re-originating above it`, with the level, the LSP ID and the claimed sequence.

Three shapes get no re-origination. A claim BELOW a sequence this node already issued needs none, because this node's own flood corrects the sender. A claim on an LSP ID this node does not originate is acknowledged in the next PSNP and not retained (clause 7.3.16.4 a). A REPEAT of a claim already answered is damped, so a retransmission does not re-flood the level again. A pseudo-node LSP is regenerated by the DIS re-election pass instead, so its answer lands within a second.

## ECMP

When SPF finds several equal-cost paths to a prefix, all of them are installed as next-hops, so traffic load-shares across equal-cost links. The installed routes appear in `show rib isis`, one row for each next-hop.

## Narrow and wide metrics

`metric-style` picks the TLVs every LSP this router originates, its pseudo-node LSPs included, uses for its links and IPv4 prefixes:

| Style | Links | IPv4 prefixes | Circuit metric range |
|-------|-------|---------------|----------------------|
| `wide` (default) | TLV 22 | TLV 135 | 1 to 16777215 |
| `narrow` | TLV 2 | TLV 128 | 1 to 63 |
| `transition` | TLV 2 and TLV 22 | TLV 128 and TLV 135 | 1 to 63 |

A narrow-only router cannot read TLV 22 or TLV 135, so it never computes a path through a wide-only Ze. RFC 3787 section 5: "If not all devices in the IS-IS domain support wide metrics, narrow metrics MUST continue to be used." Set `narrow` while any router in the domain is narrow-only:

```text
isis {
  net 49.0001.0000.0000.0001.00
  metric-style narrow
  interfaces {
    interface eth0 {
      metric 20
    }
  }
}
```

To migrate, RFC 3787 section 5.1 moves every router to `transition` one by one, then to `wide` once every router advertises wide metrics. Ze's SPF reads both families from every LSP and keeps the lower cost of a link described twice.

Under `narrow` and `transition`, a circuit `metric` or a `level-1` / `level-2` `metric` above 63 is refused at commit, and the error names the `set` command that fixes it. A prefix metric Ze did not take from a circuit (the redistribution default of 100, an inter-level leak's sum) is advertised as 63 in TLV 128. IPv6 prefixes stay in TLV 236 in every style. A commit that changes only `metric-style` re-originates every own LSP at once.

### Wide TLV details

The wide TLVs follow RFC 5305 / RFC 5308. The Extended IS Reachability TLV (22) carries a 24-bit metric; the Extended IP Reachability (TLV 135, IPv4) and IPv6 Reachability (TLV 236) TLVs carry a full 32-bit metric. An IPv6 prefix advertised with a metric above `MAX_V6_PATH_METRIC` (`0xFE000000`) is decoded but excluded from SPF (RFC 5308 sec 2). A link advertised at the maximum link metric (2^24 - 1) is not used in normal SPF (RFC 5305 Section 3): such a link is advertised for traffic engineering only.

Narrow IPv4 reachability in TLV 128 (internal) and TLV 130 (external) is accepted, and its internal or external metric type is preserved through SPF and inter-level leaking. Local connected and redistributed IPv4 prefixes are originated in the TLVs `metric-style` selects.

## Routing capabilities and next hops

Protocols Supported (TLV 129) carries IPv4 (`0xCC`) on every circuit. Enabling IPv6 on any enabled interface, passive included, adds `0x8E` to every Hello and to LSP fragment zero, and a commit updates both even when no active circuit changes. Connected and passive-interface prefixes are refreshed on activation and at each commit.

An adjacent router's next-hop address may sit on another logical subnet: forwarding keeps the outgoing interface and marks the gateway on-link. Equal-cost originators all contribute their capable next hops to one route. If none of the selected next hops can forward an address family, the route is installed as unreachable rather than falling through to a default route, and it is withdrawn from redistribution until an adjacency can forward that family again.

Ze keeps one standard 256-fragment LSP set per source (no RFC 3786 extended sets), leaks specific prefixes without manual summaries (no RFC 1195 summary discard routes), and neither sends nor reads IDRPI. RSVP-TE follows configured explicit routes: Ze does not compute a path from the TE information (no CSPF).

## BGP Link-State export

The IS-IS engine publishes its LSDB to the BGP-LS exporter, which turns it into BGP Link-State NLRIs. See [BGP-LS](bgp-nlri-ls).

## Dual-stack IPv6

Ze runs IPv6 over the same IS-IS instance as IPv4 (RFC 5308, single-topology). Enable `address-family ipv6-unicast` on a circuit and both families ride a single shared shortest-path tree, so one adjacency carries IPv4 and IPv6 reachability.

```text
isis {
    net 49.0001.0000.0000.0001.00
    level l1-l2
    interfaces {
        interface eth0 {
            address-family ipv4-unicast { }
            address-family ipv6-unicast { }
        }
    }
}
```

With IPv6 enabled, the node advertises the IPv6 NLPID `0x8E` in the Protocols Supported TLV (129), carries its link-local address in the Hello TLV 232 and its non-link-local addresses in the LSP TLV 232, advertises IPv6 prefixes as TLV 236 (link-local prefixes are never advertised), and extracts IPv6 routes from the same Dijkstra tree (no second SPF). Inspect them with `show rib isis | limit family ipv6/unicast`.

Single-topology assumes the IPv4 and IPv6 topologies are congruent. On a non-congruent topology (an IPv4-only or IPv6-only link, or per-family metric differences) an IPv6 route may resolve to a next-hop with no IPv6 reachability. RFC 5120 Multi-Topology is not implemented; for the common congruent dual-stack deployment, single-topology is correct and simpler.

## Authentication

IS-IS PDUs can be authenticated so a router accepts adjacencies and link-state information only from peers that share a key. Three types are carried in the Authentication TLV (type 10):

| Type | Wire code | Standard | Use |
|------|-----------|----------|-----|
| `cleartext` | 1 | ISO/IEC 10589 | Sanity check only; the password rides the wire in clear. |
| `hmac-md5` | 54 | RFC 5304 | HMAC-MD5 integrity protection. |
| `hmac-sha-256` (and `-1`/`224`/`384`/`512`) | 3 | RFC 5310 | Generic cryptographic authentication; SHA-256 recommended. |

Keys are configured as named `key-chains`, each holding one or more keys with a `key-id`, `algorithm`, `$9$`-encoded `secret`, and optional `send-lifetime` / `accept-lifetime` windows for hitless rotation. The secret is stored with the reversible `$9$` encoding (like PPPoE and WireGuard keys) so it never appears as plaintext in `show configuration`, logs, or backups.

```text
isis {
    net 49.0001.0000.0000.0001.00
    key-chains area-key {
        key 1 {
            algorithm hmac-sha-256
            secret $9$....               # entered plaintext, $9$-encoded on commit
        }
    }
    key-chains iih-key {
        key 1 {
            algorithm hmac-sha-256
            secret $9$....
        }
    }
    level-1 { key-chain area-key }            # L1 LSP/CSNP/PSNP
    interfaces {
        interface eth0 {
            level-1 { key-chain iih-key }     # L1 Hellos on this circuit
        }
    }
}
```

Hellos (IIH) authenticate with the per-interface chain; LSPs and the CSNP/PSNP sequence-number PDUs authenticate with the per-level chain (the area key for Level 1, the domain key for Level 2). The two are independent. A PDU that arrives with no Authentication TLV, with the TLV not first, or with a digest no current key matches is rejected before it can form an adjacency or enter the database, and `ze_isis_auth_failures_total{level,interface}` is incremented. Authenticated purges are enforced per RFC 5304.

**A name that does not resolve is refused.** A `key-chain` leaf naming no `key-chains` entry is rejected by commit, a SIGHUP reload and `ze config validate`, and the error names the chain and the chains that exist. The leaf references `isis key-chains`, so the editor also completes chain names. Name no chain at all to run a circuit unauthenticated.

**A key Ze could never use is refused.** A commit, a reload, `ze config validate` and a start of Ze each refuse a lifetime `start` or `end` that is not an RFC 3339 time, an `end` that is not after its `start`, and a `cleartext` password over 254 octets. In a chain that a circuit or level uses, they also refuse a chain with no key, a key with no `secret`, and a `$9$` secret that does not decode. A time between two `send-lifetime` windows at which no key signs is refused by commit, reload and `ze config validate`; Ze still starts with it, and `ze doctor` reports it.

**When no key is valid, IS-IS goes silent.** Ze sends and accepts nothing that needs the chain, and never falls back to unsigned PDUs. `ze doctor` reports `doctor-isis-key-chain-no-usable-key`. To avoid it, leave out the `end` of the newest key. A key change re-signs this node's own LSPs within about a second.

## Redistribution

IS-IS plugs into Ze's protocol-agnostic redistribution framework in both directions, using the same `redistribute { }` block as every other protocol.

**Export IS-IS into BGP.** IS-IS registers a single redistribution source named `isis`. Both levels (L1 and L2) export under it; the single name is what lets loop prevention auto-reject IS-IS self-import.

```text
redistribute {
    destination bgp {
        import isis
    }
}
```

**Import other protocols into IS-IS.** An `isis` consumer turns connected, static, and BGP routes into Extended IP Reachability (TLV 135, IPv4) or IPv6 Reachability (TLV 236) entries in the node's own LSPs, which flood like any other prefix.

```text
redistribute {
    destination isis {
        import connected
        import static
        import bgp
    }
}
```

Each redistributed prefix is advertised with the default metric 100, unless the export chain sets one. `isis filter export` judges every redistributed route before it enters the LSP: a route the chain rejects is not advertised, and a statement rule's `set { metric ...; }` replaces the default. A reload that changes the chain judges the routes already redistributed again, so the LSP follows the new chain without a restart. The chain cannot match on `level`, because the level is where IS-IS injects the route, not a property it arrives with. This chain advertises only /32 loopbacks, at metric 10:

```text
policy {
  statement loopback-export {
    rule allow-loopbacks {
      when { prefix 0.0.0.0/0 { ge 32; le 32; } }
      set { metric 10; }
      action accept;
    }
  }
}
isis {
  filter {
    export { filters [ loopback-export ]; final deny; }
  }
}
```

`action accept` ends the whole chain, so a loopback never reaches `final deny`. Every other prefix matches no rule and is dropped there.

A router running IS-IS without BGP needs no `bgp` block: only a rule that names BGP does, and such a rule with no `bgp` block is refused at load and at commit. TLV 135 carries no external bit (a redistributed IPv4 route is an ordinary reachability entry); TLV 236 sets the external (X) bit for IPv6. `destination isis { import isis }` is accepted by the schema but is a no-op (loop prevention rejects redistributing IS-IS into itself). IS-IS also advertises its own enabled and passive interface prefixes as internal reachability, so loopbacks and edge networks are reachable without running the protocol on them. Loopback (127.0.0.0/8, `::1`), zero-network (0.0.0.0/8) and multicast addresses are never advertised, so a passive `lo` contributes only the addresses you add to it.

**Import policy.** IS-IS SPF routes reach the Loc-RIB at the declared IS-IS distance (default 115). Each installed path carries the level it was computed at, so an `isis filter import` chain can match `level [ 1 ]` or `level [ 2 ]`, and a rule in the same statement can set the distance with `set { distance 110; }`. IS-IS paths carry no tag (Ze does not implement RFC 5130), so a filter that reads a tag is refused on IS-IS. See [Policies](policies).

## Observability

```text
show isis neighbor            # adjacencies: system-id, interface, level, state, hold time
show isis database            # LSDB summary (one row per LSP)
show isis database | recursive   # LSDB with each LSP's TLVs decoded
show rib isis | limit family ipv4/unicast   # IS-IS-computed IPv4 routes
show rib isis | limit family ipv6/unicast   # IS-IS-computed IPv6 routes (RFC 5308)
show isis interface           # circuits: type, metric, hello/hold, passive, DIS, adjacency count
show isis hostname            # system-id -> dynamic hostname (TLV 137, RFC 5301)
show isis spf-log             # recent SPF runs: time, level, trigger, duration, node count

clear isis adjacency all      # tear down every adjacency; they re-form from the next Hello
                              # (clear isis adjacency alone is refused)
clear isis counters           # reset the SPF-run log
```

Narrow a view to one entry with `| limit`, or type the value after the command. Each pair gives the same answer:

```text
show isis neighbor 0001.0002.000a
show isis neighbor | limit system-id 0001.0002.000a
show isis interface eth0
show isis interface | limit name eth0
show isis database 0001.0002.000a.00-01
show isis database | limit lsp-id 0001.0002.000a.00-01
```

Every `show isis ...` command takes `| json`, `| text`, `| status` and `| summary`; answers with rows also take `| table`, `| count` and `| match <pat>`. Of the `show isis` commands, only `show isis neighbor` takes `| resolve` and `| origin`. `clear isis counters` clears only the observational SPF-run history; the monotonic Prometheus series are process counters and are intentionally not reset.

The neighbour and database views are also available in the web UI at `/isis` and `/isis/database`, refreshing live over Server-Sent Events. Metrics are exported under the `ze_isis_*` prefix (adjacencies, LSDB, flooding/SNP, DIS, SPF, authentication, redistribution, and the raw L2 transport). `ze doctor` reports readiness problems (`doctor-isis-raw-socket`, `doctor-isis-net-missing`, `doctor-isis-system-id-mismatch`, `doctor-isis-interface-level-mismatch`, `doctor-isis-key-chain-no-usable-key`) before the engine starts; each is explainable with `ze show diagnostic <code>`. The raw-socket check needs Linux; on any other host it warns and names the OS. At runtime, a circuit that fails to transmit a Hello (link down, kernel send refusal, Hello larger than interface MTU, or no key that can sign it) logs once per failure run under `doctor-isis-hello-send-failed` and stays listed in `show warnings` until a Hello succeeds on that interface and level or the interface is removed.

## Offline decode

`ze isis-decode` reads one IS-IS PDU from stdin (ASCII hex or raw bytes) and prints a JSON view, without a daemon. Add `--pretty` for indented output.

```text
echo 831b0100... | ze isis-decode --pretty
```

## See also

- [OSPF](ospf) for the other native link-state IGP.
- [Redistribution](redistribution) for the protocol-agnostic redistribute framework.
- [FIB](fib) for how IS-IS routes reach the kernel.
- [MPLS / LDP / RSVP-TE](mpls) for label distribution over the IGP.
- [BFD](bfd) for sub-second failure detection.
- [Plugins](plugins) for the plugin list.

> Adapted from [main/docs/guide/isis.md](https://github.com/ze-software/ze/blob/main/docs/guide/isis.md).
