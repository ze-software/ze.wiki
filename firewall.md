> **Pre-Alpha.** This page describes behavior that may change.

Ze manages nftables packet filter and NAT rules from a single `firewall { }` YANG section. The abstract data model describes matches (`when`) and actions (`then`); the backend lowers them to kernel expressions.

## Backend

| Backend | Platform | Default | Mechanism |
|---------|----------|---------|-----------|
| `kernel` | Linux | yes | google/nftables netlink library |
| `vpp` | Linux + VPP (works behind `ze_vpp`, not supported in the first release) | no | GoVPP ACL classify pipeline and NAT44-ED |

```text
firewall {
    backend kernel;
}
```

The Linux backend selector was renamed from `nft` to `kernel` with no alias. `firewall backend` must match `interface backend` whenever a `firewall` or `system conntrack` block is configured, `firewall backend` is set explicitly, or a firewall table producer (`control-plane-protection`, `ddos-local`, `anomaly-shape`, `flowspec-firewall`, or `firewall-wireguard` when a WireGuard interface has `allow-from` or `deny-from`) is active. Mismatches are refused across `ze config validate`, commit, reload, and startup, and reported by `ze doctor` under `doctor-dataplane-mismatch`.

`backend vpp` needs the VPP component, which only a build with the `ze_vpp` tag carries. Selecting it starts that component with the firewall and orders the firewall after it. In a build without `ze_vpp`, `ze config validate`, a commit, and daemon boot all refuse `firewall backend vpp` before anything is applied, naming the leaf and the tag.

The firewall is an essential service (`HoldsBoot`): if a startup configuration file holds an invalid firewall rule, an unknown policy group, or a data-plane mismatch, `ze start` refuses to start and exits 1 so a router never boots unfiltered. A reload with an invalid firewall configuration is refused as a whole so active rules stay in force.

The `ze:backend` YANG extension provides commit-time rejection of unsupported features. If a feature is not supported by the configured backend, the commit fails with a descriptive error. See [Features by Data Plane](dataplane-features) for the full compatibility matrix.

A clean stop of the daemon removes the Ze-owned tables. Set `firewall flush-on-shutdown false` (default `true`) to use Ze as a one-shot provisioner: it programs the rules, exits, and leaves the firewall and CoPP tables and the policy-routing table with its ip rules in the kernel. A `ddos-local` drop is cleared at the next start whatever the option says. A crash always leaves the tables in place.

## Tables and chains

Ze owns all tables whose kernel name starts with `ze_`. A table contains one or more chains; a base chain has a type, hook, priority, and default policy. Within a chain, terms are evaluated first-match-wins, in the order the operator wrote them; a chain with two or more terms is rejected at load if that order cannot be delivered to the backend, rather than silently applied in a different order.

`show firewall` reports every applied table under that ownership, not only the tables this `firewall { }` block defines. Tables registered by other plugins (`copp`, `ddos-local`, `policy-routes`, and the `firewall-irr` per-interface tables) are included in the same readback.

Four table owners (`copp`, `ddos-local`, the FlowSpec bridge, and `anomaly-shape`) once wrote their tables under a bare name, before every owner carried the `ze_` prefix. A box upgraded from a build that predates the prefix could keep the old, unprefixed table in the kernel, still filtering, because a newer build reconciles only the tables it owns. On the first reconcile after startup, the nft backend sweeps those legacy names: it checks the table's name, family, and that its chains match exactly what the old producer wrote, so a foreign table sharing the same name is left alone.

**An input chain with `policy drop` can lock you out.** It drops everything no term accepts, your own management session included. Before you commit one, check that its terms accept established and related traffic, the loopback interface, ICMP, ICMPv6 (IPv6 neighbour discovery stops without it) and SSH from your management network. Add a term for each protocol the router itself serves or speaks, such as BGP, OSPF, DHCP or DNS. Then commit with a confirmation window, for example `commit confirmed 120`: if you lose access and cannot type `commit accept`, Ze restores the previous configuration by itself. The example accepts SSH from `192.0.2.0/24`: replace it with your own management network.

```text
firewall {
    backend kernel;
    table wan {
        family inet;
        chain input {
            type filter;
            hook input;
            priority 0;
            policy drop;
            term established {
                when {
                    connection-state established,related;
                }
                then {
                    accept;
                }
            }
            term loopback {
                when {
                    input-interface lo;
                }
                then {
                    accept;
                }
            }
            term icmpv4 {
                when {
                    protocol icmp;
                }
                then {
                    accept;
                }
            }
            term icmpv6 {
                when {
                    protocol icmpv6;
                }
                then {
                    accept;
                }
            }
            term management-ssh {
                when {
                    protocol tcp;
                    source-address 192.0.2.0/24;
                    destination-port 22;
                }
                then {
                    accept;
                }
            }
        }
    }
}
```

To check a rule without sending traffic, give `show firewall trace` one packet the rule should match and one it should leave alone (see [CLI](#cli)).

### Table families

`inet` (dual-stack), `ip`, `ip6`, `arp`, `bridge`, `netdev`.

An `inet` table sees both IPv4 and IPv6 traffic in the same chain, and a few lowerings write directly into the packet at a fixed header offset. Each of those is now guarded to the family it was written for:

- An address match (`source-address`, `destination-address`) on an `inet` table carries a family guard, so an IPv4 prefix no longer also matches an IPv6 packet whose header happens to hold the same bytes at that offset.
- `dscp-set` writes the IPv4 TOS byte and its checksum fixup, and is scoped to IPv4 traffic inside an `inet` table. Without the guard it could write those bytes into an IPv6 packet's traffic class and flow label instead, and the packet's ECN bits would read as congested even though nothing was.
- `icmp-type` and `icmpv6-type` now check the transport protocol before comparing the type number, since the same number means a different ICMP type in each protocol.

`ip` and `ip6` tables need no guard: a config referencing one of those families is already split by family before it reaches the backend.

A table of family `arp` sees the ARP header where the other families see the IP header, so a match that reads the IP header or the transport header behind it is refused there at verify: `source-address`, `destination-address`, `source-port`, `destination-port`, `protocol`, `connection-state`, `connection-mark`, `tcp-flags`, a policy-group set match, and the IRR leaves. The error names the leaf and says "family arp carries no IP header"; move the term to a table of family `ip`, `ip6` or `inet`. `icmp-type`, `icmpv6-type` and `dscp` keep their own family refusals.

### Reserved table names

A table name a feature installs is reserved for that feature, in every family, whether or not the feature is configured. A table of yours whose kernel name (`ze_` plus its name) is one of them, such as `vrrp`, `vrrp_owner_arp`, `vrrp_owner_nd`, `copp`, `iface_rpf` or `wireguard_source_access`, is refused at verify, naming the owner that holds it: two owners in one kernel table would overwrite each other's chains. Rename the table. The reserved set depends on the features the build includes, because a feature compiled out reserves nothing.

```text
firewall table "iface_rpf": its kernel name "ze_iface_rpf" is reserved by owner "iface-rpf", and two owners in one kernel table would overwrite each other's chains; rename the table
```

### Chain types

`filter`, `nat`, `route`.

### Hooks

`input`, `output`, `forward`, `prerouting`, `postrouting`, `ingress`, `egress`.

## Match types

| Config key | Match | Example |
|---|---|---|
| `source-address` | IP prefixes, hosts, `@address-group`, or `none` (leaf-list) | `source-address 10.0.0.0/8;` or `source-address [ @noc 192.0.2.1 ];` |
| `destination-address` | IP prefixes, hosts, `@address-group`, or `none` (leaf-list) | `destination-address 192.168.1.0/24;` or `destination-address @servers;` |
| `source-port` | Port, range, comma-list, or `@port-group` | `source-port 1024-65535;` or `source-port @ephemeral;` |
| `destination-port` | Port, range, comma-list, or `@port-group` | `destination-port 80,443;` or `destination-port @web;` |
| `protocol` | L4 protocol | `protocol tcp;` |
| `input-interface` | Interface name, prefix wildcard, or `@interface-group` | `input-interface eth0;` or `input-interface @lan-ifs;` |
| `output-interface` | Interface name, prefix wildcard, or `@interface-group` | `output-interface "ppp*";` or `output-interface @wan-ifs;` |
| `icmp-type` | ICMP type (name or number) | `icmp-type echo-request;` |
| `icmpv6-type` | ICMPv6 type | `icmpv6-type nd-neighbor-solicit;` |
| `connection-state` | Conntrack states | `connection-state established,related;` |
| `connection-mark` | Mark value/mask | `connection-mark 0x10/0xff;` |
| `mark` | Packet mark value/mask | `mark 0x10/0xff;` |
| `dscp` | DSCP value | `dscp ef;` |
| `hop-limit` | Exact IPv6 hop limit, 0 to 255 (`ip6` and `inet`, `kernel` only) | `hop-limit 255;` |
| `tcp-flags` | TCP header flags (`<flags>`, `<flags>/<mask>`, `none/<mask>`) | `tcp-flags syn/syn,rst;` or `tcp-flags none/syn,rst;` |
| `destination-local` | Destination is an address held by this router (no value, `kernel` only) | `destination-local;` |
| `fib` | Route-type lookup (`lookup source-address\|destination-address; type [ ... ]; invert ...;`, `kernel` only) | `fib { lookup source-address; type [ local ]; }` |
| `socket-transparent` | Existing local `IP_TRANSPARENT` socket (no value, `kernel` only) | `socket-transparent;` |

`tcp-flags` accepts `<flags>`, `<flags>/<mask>`, or `none/<mask>` using `fin`, `syn`, `rst`, `psh`, `ack`, and `urg`. On the `kernel` backend, Ze prepends a `meta l4proto tcp` guard before checking the flags so terms without `protocol tcp;` still match TCP only. On the `vpp` backend, Ze lowers `tcp-flags` to TCP ACL flag masks. Valid in `ip`, `ip6`, and `inet` tables, and refused in `arp` tables.

`destination-local` matches packets addressed to any address currently held on one of the router's interfaces (including dynamically learned DHCP addresses) without matching forwarded transit traffic. The `kernel` backend lowers it to `fib daddr type local`. Valid in `ip`, `ip6`, and `inet` tables (`CONFIG_NFT_FIB_INET` in `inet`; refused in `arp`, `bridge`, `netdev`, and on the `vpp` backend).

`fib` matches kernel route address types via `fib { lookup source-address|destination-address; type [ ... ]; invert true|false; }` in `ip`, `ip6`, and `inet` tables (`kernel` backend only). `local`, `unicast`, `broadcast`, `multicast`, and `anycast` work across `ip`, `ip6`, and `inet`; `blackhole`, `unreachable`, and `prohibit` are IPv6-only, so verify refuses them in a term that can match IPv4. Use an `ip6` table, or an `inet` term that an IPv6 address, `icmpv6-type` or `hop-limit` match limits to IPv6.

`socket-transparent` matches packets belonging to an existing local `IP_TRANSPARENT` socket on `prerouting`, `input`, and `output` chains (including regular chains reached via `jump` or `goto`; `kernel` backend only, `CONFIG_NFT_SOCKET`).

A trailing `*` on an interface name produces a prefix match: `"ppp*"` matches ppp0, ppp1 and so on, which is how the kernel names the subscriber sessions of an L2TP LNS. A firewall rule cannot match an interface of a named network instance.

Literal source and destination prefixes must use the network address. `source-address 10.10.10.1/30` is refused because it matches the network `10.10.10.0/30`; the error identifies the term and gives the repair, `delete source-address 10.10.10.1/30, then set source-address 10.10.10.0/30`. The same rule applies to IPv6. To match one host, write the bare address, which Ze stores as `/32` for IPv4 or `/128` for IPv6. The literal members of one list must not overlap, and must be all IPv4 or all IPv6: to match both families in one term, reference an [address group](address-groups) that holds both. Offline validation, startup and configuration verify apply these checks before the firewall changes, so a refused reload keeps the active configuration and rules.

On a host that runs IPsec, a rule on `protocol esp` keeps deciding on the peer's bare ESP. Ze's ESP form fast path adds a UDP header to bare ESP at tc ingress, before every firewall hook, so it rewrites only while no nftables rule or chain policy on an `ingress`, `prerouting` or `input` base chain could drop the peer's ESP. A term that drops or rejects `protocol esp` there, or a chain with `policy drop` that ESP reaches without an accept, keeps the fast path off: bare ESP reaches the rule as ESP, and what the rule lets through goes to the complete path, which is bounded to 5000 datagrams per second and arrives on input interface `ze-espform`. `show doctor` reports it as `doctor-ipsec-esp-form-firewall`, naming the table, chain and term. To keep the fast path, accept `protocol esp` in a term ahead of the one that could drop it. Rules loaded with iptables-legacy or ebtables-legacy and other non-nftables filters are not read; see [IPsec: Both ESP wire forms](ipsec#both-esp-wire-forms).

A PPPoE client is matched by its configured name: the session device of `pppoe-client pppoe0` is the kernel device `pppoe0` on every session and reconnect, so `output-interface "pppoe0"` matches the WAN, as in a masquerade rule. Do not write `ppp*` for the client: the kernel names `pppN` only the subscriber sessions of an L2TP LNS or a PPPoE access concentrator, so on such a box `ppp*` matches the subscribers and never the client.

## Action types

| Config key | Action | Example |
|---|---|---|
| `accept` | Accept packet | `accept;` |
| `drop` | Drop packet | `drop;` |
| `reject` | Reject with ICMP | `reject { with icmp; code 3; }` |
| `jump` | Jump to a chain of the same table; the editor completes the table's chains and a commit naming another is refused | `jump helper;` |
| `goto` | Goto a chain of the same table, checked like `jump` | `goto cleanup;` |
| `return` | Return from chain | `return;` |
| `snat` | Source NAT | `snat { to "10.0.0.1"; }` |
| `dnat` | Destination NAT | `dnat { to "10.1.1.1:8080"; }` |
| `masquerade` | Masquerade | `masquerade;` or `masquerade { port-range "1024-65535"; }` or `masquerade { random; }` |
| `redirect` | Redirect to port | `redirect { to 8080; }` |
| `tproxy` | Transparent proxy interception (`prerouting` filter chains, TCP/UDP, `kernel` only) | `tproxy { to-port 12345; }` |
| `add-to-group` | Insert packet source or destination IP into a `dynamic` policy address-group (`kernel` only) | `add-to-group { group @scanners; field source; }` |
| `notrack` | Disable conntrack | `notrack;` |
| `flow-offload` | Send established flows through the kernel's software fast path; Ze does not request offload to the network card | `flow-offload { flowtable ft0; }` |
| `mark-set` | Set packet mark, outside [the marks Ze keeps](#marks-ze-keeps-for-itself) | `mark-set { value 0x10; }` |
| `connection-mark-set` | Set connmark | `connection-mark-set { value 0x20/0xff; }` |
| `dscp-set` | Set DSCP | `dscp-set 46;` |
| `tcp-mss` | Clamp TCP MSS to at most the value | `tcp-mss 1400;` |
| `tcp-mss-clamp-to-pmtu` | Clamp TCP MSS to the route MTU less the IP and TCP headers | `tcp-mss-clamp-to-pmtu;` |
| `counter` | Count packets/bytes | `counter;` |
| `log` | Log packet | `log { prefix "DROPPED"; }` |
| `limit-rate` | Rate limit | `limit-rate { rate 10/second; burst 5; }` |
| `exclude` | Skip NAT (Return) | `exclude;` |

### Marks Ze keeps for itself

Ze uses the packet marks `0x50000` to `0x5ffff` for policy routing and `0x5a000000` to `0x5a00ffff` for the MPLS bypass. With `backend kernel`, a commit refuses a `mark-set` that can give a packet one of them, in every chain, also when no policy route is configured. A mask can lead there too, because the packet keeps the bits outside the mask: `0x10/0xff` and `0x0/0xff` are both refused. Write the mark with no mask, or a masked value that also sets a bit no Ze mark has, such as `0x20010/0x200ff`. `connection-mark-set` takes any value, because it writes the mark of the connection and not that of the packet.

### TCP MSS clamping

`tcp-mss` writes a fixed upper bound. The action was called `tcp-mss-set` before, and that name is no longer accepted. `tcp-mss-clamp-to-pmtu` takes the bound from the route: the kernel computes it per packet as the smaller of the MTU of the route the packet takes and of the route back to its source, less the fixed headers (40 bytes for IPv4, 60 for IPv6, RFC 6691). It is nftables `tcp option maxseg size set rt mtu`, and what VyOS writes for `adjust-mss clamp-mss-to-pmtu`.

Both are clamps: an MSS already at or below the bound is left alone, and a SYN without the option is not changed. A term carries one of the two, never both. The kernel computes the route MSS only at the forward, output and postrouting hooks, so verify refuses `tcp-mss-clamp-to-pmtu` in a chain of another hook, or in a regular chain such a chain reaches by `jump` or `goto`. The table family must be `ip`, `ip6` or `inet`. The `vpp` backend refuses both actions.

A home CPE behind PPPoE clamps every SYN it forwards onto the session. With the session MTU at 1492, a SYN offering 1460 leaves with 1452 over IPv4 and 1432 over IPv6:

```text
firewall {
    backend kernel;
    table cpe {
        family inet;
        chain forward {
            type filter;
            hook forward;
            priority 0;
            policy accept;
            term clamp {
                when {
                    output-interface "pppoe*";
                    protocol tcp;
                }
                then { tcp-mss-clamp-to-pmtu; }
            }
        }
    }
}
```

### Transparent proxy

`tproxy` hands a matched TCP or UDP packet to a local `IP_TRANSPARENT` socket and leaves its headers unchanged, where `redirect` rewrites the destination. Verify checks the placement the kernel needs:

- `tproxy` goes only in a `type filter` chain at `hook prerouting`, or in a regular chain reached only from one. The same term needs `protocol tcp` or `protocol udp`, and cannot also hold `snat`, `dnat`, `masquerade` or `redirect`.
- `to-port` is mandatory (1 to 65535). `to-address` is optional, and in an `inet` table it narrows the term to its own family.
- `tproxy` runs before `mark-set` whatever order you write them in, so a packet that finds no listening socket is never marked.

The marked packets also need a route to the local host. Pair the table with a `routing table` that holds a `local { interface lo }` route and a `routing rule` on the same mark: [Policy Routing](policy-routing#standalone-routing-rules) has the example.

### NAT

SNAT, DNAT, masquerade, and redirect are available in `nat` chains. `exclude` emits a Return verdict so matched traffic skips NAT translation. SNAT and DNAT accept address ranges for pool-based NAT: `snat { to "10.0.0.1-10.0.0.10"; }`. A target port must be 1 to 65535: `10.0.0.1:0` and `10.0.0.1:` are refused. To translate the address only, write `10.0.0.1`.

`masquerade` accepts an optional `port-range "lo-hi"` to constrain the source port pool, or the flags `random` (`random { full; }` for fully-random port allocation) and `persistent`. A port range and the flags are mutually exclusive: configuring both is rejected at commit.

`ze config validate`, commit, and reload validate nftables NAT placement before apply. NAT base chains require family `ip`, `ip6`, or `inet`, a priority greater than `-200` (after connection tracking), and an allowed hook for the action:

| Action | Allowed hooks |
|--------|---------------|
| `snat` | `input`, `postrouting` |
| `masquerade` | `postrouting` |
| `dnat`, `redirect` | `prerouting`, `output` |

When a NAT term sits in a regular chain, every base chain that reaches it via `jump` or `goto` must have `type nat` and an allowed hook. In `ip` and `ip6` tables, target addresses must match the table family.

## VPP backend

VPP works behind the `ze_vpp` build tag, but is post-release and not supported in the first release. When `firewall backend vpp` is paired with `interface backend vpp`, the firewall translates filter chains to VPP ACL rules and NAT chains to VPP NAT44-ED:

- **Filter and rate-limit rules:** Supports `source-address`, `destination-address`, `protocol`, `icmp-type`, `icmpv6-type`, `tcp-flags`, `accept`, `drop`, one port range per term, `connection-state established,related` (`new` and `invalid` refused), and `mark-set` / `limit-rate` within classify limits (IPv4 addresses, exact ports, not combined in one term).
- **NAT44-ED:** IPv4 only. `snat` and `masquerade` refuse `source-address` matches (VPP NAT44 applies to the whole inside interface). `dnat` requires both `protocol` and `destination-port` matches.
- **Refused on VPP:** `connection-mark`, `connection-mark-set`, `notrack`, `tcp-mss-clamp-to-pmtu`, `flowtable`, `tproxy`, `socket-transparent`, `destination-local`, `fib`, `dynamic` address groups, `external` address groups, `add-to-group`, `reject`, `redirect`, `counter`, `log`, `jump`, `goto`, `return`, non-base chains, named sets, `input-interface`, `output-interface`, `dscp`, `dscp-set`, `hop-limit`, `tcp-mss`, `control-plane-protection`, and `firewall irr interface` bindings.

See [Features by Data Plane](dataplane-features) for the full compatibility matrix.

## The reconcile deadline

Ze serializes the whole firewall reconcile: a snapshot of every owner's tables
followed by one `Apply` call, under one process-wide lock. The owners are the
firewall component, `control-plane-protection`, `policy-routes`, and
`ddos-local`. A dataplane call that never returns therefore does not stall one
owner, it stalls all of them.

Both backends bound their dataplane round-trip. Neither bound can be turned off:
a value below the floor or above the ceiling is clamped, and an unparseable value
falls back to the default.

| Backend | Bounds | Environment variable | Default | Range |
|---|---|---|---|---|
| `kernel` | One nftables netlink round-trip | `ze.firewall.nft.netlink-timeout` | 10s | 1s to 60s |
| `vpp` | One VPP binary-API round-trip | `ze.firewall.vpp.reply-timeout` | 10s | 1s to 60s |

The VPP backend previously ran with no bound at all: govpp's own default disables
the reply timeout, so a wedged VPP held the reconcile lock indefinitely.

When the deadline expires, the apply fails, and Ze logs an error saying the
dataplane did not answer and its ruleset is now behind the registry. A dataplane
that is *absent* (VPP not running, no netlink permission) is a different condition
and is not reported as a timeout.

A commit the firewall refuses leaves the running rules and their counters as they
were. When the answer to the commit is lost, the kernel can hold the new rules: Ze
then applies the previous rules again, which sets their counters to zero, and the
commit error says so.

| Metric | Type | Labels | Meaning |
|---|---|---|---|
| `ze_firewall_apply_duration_seconds` | histogram | `result` | Time spent in the reconcile. `result` is `ok`, `timeout`, `error`, or `panic`. |
| `ze_firewall_apply_timeout_total` | counter | | Reconciles that failed because the dataplane did not answer within the deadline. |
| `ze_flowspec_rules_refused_total` | counter | `reason` | FlowSpec routes from a peer that did not become a firewall rule. |

The `result` label is what separates a healthy-but-slow apply from one that gave
up: a 10 second success and a 10 second timeout land in the same latency bucket.

## Policy groups, dynamic sets, and external sets

Named groups are defined under `policy { }` and referenced as `@<name>` from firewall `when` blocks. [Address Groups](address-groups) describes every kind of group, its sources, and the other places that accept `@<name>`. A `set` inside `firewall table { }` is refused as an unknown node: [the conversion table](address-groups#converting-a-firewall-table-set) shows what to write instead. `firewall` lowers each referenced group into a table-local kernel set automatically:

| Policy group | Kernel set name | nftables type and flags |
|---|---|---|
| `policy address-group <name>` (IPv4) | `pg4_<name>` | `ipv4_addr`, `flags interval` (unless `external` sets `interval false`) |
| `policy address-group <name>` (IPv6) | `pg6_<name>` | `ipv6_addr`, `flags interval` (unless `external` sets `interval false`) |
| `policy port-group <name>` | `pgp_<name>` | `inet_service`, `flags interval` when any entry is a range |
| `policy interface-group <name>` | `pgi_<name>` | `ifname` (exact names, no `*` wildcard) |

When a generated set name would exceed 255 bytes, Ze falls back to a SHA-256 `pgh_` name. Each `policy address-group` carries at most one membership source (`cidr`, `dns`, `url`, `country`, `dynamic`, or `external`). Bare hosts normalize to `/32` or `/128`, CIDR prefixes with host bits set are refused with the canonical network as the fix, explicit `none` matches nobody, and empty groups serve as placeholders beside other members. A list whose only member is an empty group is refused.

Inside a `when` block, `source-address` and `destination-address` are ANDed, and dual-stack groups split automatically into IPv4 and IPv6 rules in `family inet`. When distinct `(source, destination)` combinations must not cross-match, write separate `term` blocks for each combination.

```ze
policy {
    address-group intercept-clients {
        cidr [ 192.0.2.0/24 2001:db8:1::/48 ];
    }
    address-group intercept-targets {
        cidr [ 198.51.100.0/24 2001:db8:2::/48 ];
    }
    address-group bypass-targets {
        external {
            family ipv4;
            interval true;
            size 65536;
        }
    }
}
firewall {
    backend kernel;
    table intercept {
        family inet;
        chain prerouting {
            type filter;
            hook prerouting;
            priority -150;
            policy accept;
            term bypass-ext {
                when {
                    destination-address @bypass-targets;
                }
                then {
                    accept;
                }
            }
            term intercept-tcp {
                when {
                    protocol tcp;
                    destination-port 80;
                    source-address @intercept-clients;
                    destination-address @intercept-targets;
                }
                then {
                    tproxy { to-port 12345; }
                    mark-set { value 1; }
                    accept;
                }
            }
        }
    }
}
```

### Sourced address groups (`url`, `dns`, `country`)

The `address-group` plugin owns live `url`, `dns`, and `country` sources (replacing the retired `firewall domain-group`), persists stored datasets across restarts, and notifies the firewall without requiring a commit. `show`, `update`, and `clear policy address-group` manage those datasets.

Fetch a group before you commit the first term that names it: the commit is refused while the group has nothing stored. On a cold start, or after a `clear`, the firewall holds back **the whole table** that names a group with no data, its `policy drop` included, so that table filters nothing until the data arrives (`doctor-firewall-sourced-group-pending`). Keep the baseline drop and the management rules in a separate table.

### Packet-learned sets (`dynamic`)

On the Linux `kernel` firewall backend, `dynamic` address groups are populated from packet headers by `then { add-to-group { group @<name>; field source|destination; } }`. Each `dynamic` group belongs to at most one firewall table, refuses `invert yes` (because `NFT_LOOKUP_F_INV` matches every packet on an empty set), survives unrelated reloads in place, and reports live occupancy and remaining `expires` through `show firewall group` and `show firewall ruleset`.

### Externally populated sets (`external`)

An external daemon or control-plane feed can populate a Ze-owned nftables set directly over netlink by declaring `external` on a `policy address-group` (`pg4_<name>` / `pg6_<name>`, `kernel` backend only):

| Leaf | Type | Description |
|---|---|---|
| `external family` | `ipv4` or `ipv6` (mandatory) | Single address family for the kernel set |
| `external interval` | boolean (default `true`) | Enables `flags interval` (CIDR prefix elements) when `true`, or exact host matching when `false` |
| `external size` | uint32 (optional) | Optional maximum element count enforced by the kernel |
| `external timeout` | uint32, seconds (optional) | Optional default element expiry timeout in seconds |

- **Single-table scoping:** Each `external` group may be referenced by at most one firewall table.
- **`invert yes` and consumer limits:** Ze refuses `invert yes` on `external` groups at commit. Service ACLs (`allow-from`/`deny-from`), BGP prefix lists, policy routes, `add-to-group`, and `firewall backend vpp` refuse `external` groups.
- **In-place reload and rollback preservation:** Unrelated firewall reloads and restore rollbacks update the table in place (`FlushChain`), preserving surviving `external` sets and their live elements. Incompatible pre-existing out-of-band kernel sets are refused instead of wiped.
- **Live inspection and drift:** `show firewall group`, `show firewall group | limit name <name>`, and `show firewall ruleset` query the live kernel set (`readLiveSetFromKernel`), reporting `external`, `kernel-set`, `interval`, `count`, and live address elements without triggering firewall drift.

## Tables other features install

`system conntrack module <helper>` publishes `ze_conntrack_helpers` (family `inet`) or `ze_conntrack_helpers_ip` (family `ip`, for helpers the kernel registers for IPv4 only), with one `ct helper` object per kernel helper and transport, and `prerouting` and `output` chains at priority -5 that assign it by destination port. The assignment runs before your own chains at priority 0; a chain of yours below -5 sees the connection before the helper is attached.

GTSM (BGP `ttl` security) owns a `ze_gtsm` table with two kinds of term per peer: `dangerous-<peer>-listen` drops TCP from the peer to the listen port below the peer's TTL or hop-limit floor, so a spoofed SYN never costs a SYN-ACK, and `dangerous-<peer>-type<N>-quoted-<side>` (IPv4 only) drops an ICMP error that quotes the peer's BGP session and arrives below the floor (RFC 5082 Section 6.1). A GTSM dynamic group gets one listen term per range. A session source inside a wider GTSM range on the same port gets a `claimed-<source>-listen` accept term, so the range never judges it by the range's floor. The terms of a link-local peer also match its interface, and their names end with it. Every term carries a counter, so `show firewall ruleset | limit name gtsm` shows how many below-floor SYNs each term dropped. The table goes with the last GTSM peer.

`allow-from` and `deny-from` on a WireGuard interface publish `ze_wireguard_source_access`; see [Source Access Lists](source-access-lists#wireguard).

## Control-plane protection (CoPP)

`control-plane-protection bgp` builds its own table, `inet ze_copp`, an access list on TCP to the protected ports (179 unless `protected-port` says otherwise), as RFC 7454 Section 4 recommends:

- an established or related connection is accepted;
- a connection from a `trusted-source` prefix, host or static `@address-group` is accepted;
- a connection from a configured BGP neighbor is accepted: each static peer's `remote ip` and each dynamic group's `range`, so adding or removing a peer updates the list on reload;
- TCP to a protected port from any other source is counted and dropped.

```text
set control-plane-protection bgp rate 100/second
set control-plane-protection bgp trusted-source 203.0.113.10/32
```

`rate` is optional and limits new connections from the neighbors only. `over-limit-policy` defaults to `drop`; set `accept` to observe a new rate before enforcing it. Neither admits an unknown source. Without the container no access list is built. The chain policy stays `accept`, so SSH, ICMP and every port the table does not name stay reachable. `ze doctor` names any part of `ze_copp` the kernel does not hold.

Changed from earlier builds: `rate` was mandatory; `over-limit-policy` defaulted to `accept`; a trusted term's name carried the prefix as written (`trusted-192.0.2.0/24`) and is now `trusted-192.0.2.0-24`; and any source could open a connection to a protected port.

## Global options

The `global-options` container provides sysctl convenience mappings for common firewall-related kernel tunables, so you do not need to duplicate them in the `sysctl { }` block.

```text
firewall {
    backend kernel;
    global-options {
        all-ping enable;
        broadcast-ping disable;
        ipv6-receive-redirects disable;
        ipv6-src-route disable;
        log-martians enable;
        receive-redirects disable;
        send-redirects disable;
        source-validation strict;
        syn-cookies enable;
    }
}
```

The example shows every option there is. `source-validation` takes `disable`, `strict` or `loose`, and the others take `enable` or `disable`.

These map to their corresponding `net.ipv4.*` / `net.ipv6.*` sysctls and are applied through the sysctl plugin for three-layer precedence, so an explicit `sysctl` entry always wins. When you remove an option, the kernel gets back the value it had before Ze.

## IRR prefix-list filtering

The `firewall-irr` plugin matches traffic by ASN or AS-SET using prefix lists resolved from Internet Routing Registry (IRR) data, and populates nftables interval sets that firewall terms match against.

The `firewall-irr` plugin fetches nothing. The `irr` plugin fetches, schedules and stores every list a consumer enforces, under the settings of `system irr` (see [bgp-filter-irr](bgp-filter-irr#configuration)); `firewall-irr` tells it which lists the firewall rules name, reads what it stored, and programs the sets. BGP and the firewall naming the same AS-SET share one stored copy, and the stored copy survives a restart: the firewall programs it at start without asking the IRR server again.

Expansion is dual-stack: each ASN or AS-SET resolves to both an IPv4 and an IPv6 prefix list, lowered into separate `irr_v4_<name>` and `irr_v6_<name>` interval sets.

### Operator workflow

1. Fetch prefix data: `update irr asn 13335`
2. Inspect what is stored: `show irr`, and what the firewall enforces: `show firewall irr`
3. Commit config referencing the ASN or AS-SET in a term's `when` block.
4. Fetch every referenced list again now: `update irr all`

### Match leaves

These leaves are used inside a term `when` block:

| Leaf | Type | Match |
|---|---|---|
| `source-asn` | uint32 | Source address against the ASN's IRR prefixes |
| `source-as-set` | string | Source address against the AS-SET's IRR prefixes |
| `destination-asn` | uint32 | Destination address against the ASN's IRR prefixes |
| `destination-as-set` | string | Destination address against the AS-SET's IRR prefixes |

```text
system {
    irr {
        server whois.radb.net;
        refresh-interval 3600;   # 0 = manual only; 60 to 86400 = seconds
    }
}
firewall {
    backend kernel;
    table wan {
        family inet;
        chain forward {
            type filter;
            hook forward;
            priority 0;
            policy drop;
            term from-cloudflare {
                when {
                    source-asn 13335;
                }
                then {
                    accept;
                }
            }
        }
    }
}
```

`firewall irr` holds only the interface bindings (below); it has no server, URL or interval of its own. A commit is refused when a referenced ASN or AS-SET has nothing stored, or a stored list holding no prefixes, with an error naming the reference and the command to run:

```text
firewall irr: nothing is stored for as-set AS-CUSTOMER-A
fix: update irr as-set AS-CUSTOMER-A
```

A commit sends no IRR query itself. A daemon start reads its configuration without that check, because a commit is what runs it: the firewall programs what is stored, and a reference with nothing stored is held back until the `irr` plugin stores its list. On a fresh install the `irr` plugin fetches every referenced list at its first start.

A refresh that fails, or that succeeds without returning prefixes, keeps the stored list in force: an empty answer never replaces a stored prefix list, because a filter built from an empty list drops everything the operator wrote it to accept.

A prefix list larger than one set holds (500,000 prefixes in one family) is refused, never cut short: the commit fails, the apply fails, and the sets already programmed stay in force. A set that holds part of the list drops traffic an `accept` rule was written to pass. Narrow the reference, or clear it. `show firewall irr` reports such a reference with status `oversized`.

Changing `system irr server` fetches every referenced AS-SET from the new server, and the old server's list stays enforced until the new one is stored.

`show firewall irr` reports each reference as `ok`, `stale`, `oversized`, `unreadable` or `missing`, with the stored copy's `as-set`, `server`, `generation`, counts, `data-age-seconds`, and `stale-since` for a stale one. `ze doctor` reports the same conditions: `doctor-firewall-irr-stale-data`, `doctor-firewall-irr-no-data`, `doctor-firewall-irr-oversized-data`, and `doctor-firewall-irr-stored-copy-unreadable`, `-stored-copy-behind`, `-interest-unsaved` and `-not-programmed` for what the running plugin could not read, apply or save. Prefixes are removed only on purpose: `clear irr asn <N>` and `clear irr as-set <name>` remove the stored copy, and the firewall drops the list on the notice.

A term needs both its IPv4 and IPv6 set, or neither. An ASN or AS-SET announcing prefixes in only one family used to leave the other set undeclared, and the whole table was silently dropped rather than just that term; a term now gets an empty set for the family with no data, which matches nothing, instead of losing the table.

A table naming a set no owner has registered yet is held back on its own; every other table, from every owner, still applies. The held-back table is absent as a whole, its `policy drop` included, so keep the baseline drop and the management rules in a table that names no IRR list. Earlier builds held back the entire firewall ruleset behind one unresolved set.

### Per-interface source validation

Bind an AS-SET to a customer-facing interface to enforce ingress source validation (BCP 38). Packets arriving on that interface whose source address is not in the AS-SET's IRR-resolved prefixes are dropped.

```text
firewall {
    irr {
        interface eth1 {
            source-as-set AS-CUSTOMER-A;
        }
        interface eth2 {
            source-as-set AS-CUSTOMER-B;
        }
    }
}
```

The plugin generates a `ze_irr_iface` table with a prerouting base chain. For each bound interface it emits accept terms matching `input-interface` plus source address in the set (IPv4 and IPv6), followed by a drop term for that interface. Unconfigured interfaces pass through unfiltered (chain policy accept). The same fail-closed commit check applies: a bound AS-SET with nothing stored rejects the commit. A binding whose AS-SET has no prefixes produces no terms at all rather than a lone drop term that would take the port down. Removing an interface binding removes its filter on the next apply.

## FlowSpec-to-firewall bridge

The `flowspec-firewall` plugin converts BGP FlowSpec rules into nftables firewall entries. When a peer announces FlowSpec routes, the plugin translates the FlowSpec match/action into an nftables rule in a dedicated `ze_flowspec` table.

The plugin reads the FlowSpec rules the RIB has selected and validated, so it is not attached to a peer. Declare it once under `bus` and enable a FlowSpec family on the peer. The same peer must also send the unicast routes that authorise each rule. The plugin runs inside the daemon only.

```text
bus {
    endpoint flowspec-firewall { internal flowspec-firewall; }
}

bgp {
    router-id 192.0.2.10;
    session {
        asn { local 65010; }
    }
    peer upstream {
        connection {
            remote { ip 203.0.113.1; }
        }
        session {
            asn { remote 65020; }
            family ipv4/flow { mode enable; prefix { maximum 1000; } }
            family ipv4/unicast { mode enable; prefix { maximum 1000; } }
        }
    }
}
```

The top-level `plugin { }` block this example used before is retired, and Ze refuses it.

## CLI

| Command | Description |
|---------|-------------|
| `show firewall ruleset \| limit name <name>` | Display the live ruleset and per-term packet and byte counters for a table (`kernel` backend). |
| `show firewall group \| limit name <name>` | List applied named sets, or with the pipe show the elements of one set (`kernel` backend). |
| `show firewall trace <table> [chain <chain>] [protocol tcp\|udp\|icmp\|icmpv6] [source-address <ip>] [destination-address <ip>] ...` | Trace a synthetic packet read-only against applied rules (`kernel` and `vpp` backends). It reads the rules and not the router, so it reports a match it cannot judge as `unevaluated` and the result as `incomplete`. |
| `show system conntrack` | Show the kernel connection tracking table (`kernel` backend). |
| `show firewall irr` | The IRR list the firewall enforces for each reference, including `oversized` for a list too large to program. |
| `show policy address-group [<name>]` | Inspect the stored `url`/`dns`/`country` membership of policy address groups. |
| `update policy address-group <name>` | Refresh a sourced policy address group immediately. |
| `clear policy address-group <name>` | Clear stored members of a sourced policy address group and pause its polling. |
| `show firewall irr prefix \| limit name <asn-or-as-set>` | List the prefixes enforced for an ASN or AS-SET. |
| `update irr asn <asn>` | Fetch and store the IRR prefix list of an ASN (the `irr` plugin). |
| `update irr as-set <as-set>` | Fetch and store the IRR prefix list of an AS-SET. |
| `update irr all` | Fetch every referenced list again now. |
| `clear irr asn <asn>` | Remove an ASN's binding and stored list. |
| `clear irr as-set <as-set>` | Remove an AS-SET's stored list. |

## See also

- [Address Groups](address-groups) for the named groups that firewall terms, policy routes and services share.
- [Source Access Lists](source-access-lists) for limiting which clients a service answers without writing a firewall rule.
- [Features by Data Plane](dataplane-features) for kernel versus VPP backend rules and limits.
- [bgp-filter-irr](bgp-filter-irr) for the BGP import filter sharing the same stored IRR lists, and the `system irr` settings.
- [Traffic Control](traffic-control) for per-interface queueing disciplines.
- [Policy Routing](policy-routing) for nftables-based PBR.
- [VPP Data Plane](vpp) for the VPP integration.
- [Plugins](plugins) for the plugin list.

> Adapted from [main/docs/guide/firewall.md](https://github.com/ze-software/ze/blob/main/docs/guide/firewall.md).
