> **Pre-Alpha.** This page describes behavior that may change.

Ze supports policy-based routing (PBR) to steer traffic through alternate routing tables or next-hops based on L3/L4 match criteria. This is used for content filtering, split tunneling, and traffic engineering scenarios where destination-based routing is insufficient.

Under the hood, ze uses nftables packet marking with kernel ip rules. Each matching packet gets an fwmark; a kernel ip rule maps that mark to the target routing table.

Policy routing is **Linux `kernel` data plane only**. Configuring `policy route` under `interface backend vpp` is refused at `ze config validate`, commit, reload, and daemon startup, and reported by `ze doctor` under `doctor-dataplane-mismatch` (fix: `set interface backend kernel`). See [Features by Data Plane](dataplane-features).

The match block of a rule is `when`. It was `from` in earlier builds, and Ze refuses the old keyword, so rename it in saved configurations and in `set` commands before you upgrade. Keep the conditions: a rule without them matches everything.

## Configuration

```text
policy {
    address-group bypass {
        cidr [ 192.0.2.10 192.0.2.20 ];
    }
    port-group web {
        port [ 80 443 ];
    }
    route surfprotect {
        interface "ppp*";

        rule bypass-dst {
            when {
                destination-address @bypass;
                destination-port @web;
                protocol tcp;
            }
            then {
                accept;
            }
        }
        rule block-quic {
            order 20;
            when {
                destination-address 0.0.0.0/0;
                destination-port 80,443;
                protocol udp;
            }
            then {
                drop;
            }
        }
        rule surfprotect-syn {
            order 30;
            when {
                destination-address 0.0.0.0/0;
                destination-port 80,443;
                protocol tcp;
                tcp-flags syn;
            }
            then {
                table 100;
                tcp-mss 1436;
            }
        }
        rule surfprotect-tcp {
            order 40;
            when {
                destination-address 0.0.0.0/0;
                destination-port 80,443;
                protocol tcp;
            }
            then {
                table 100;
            }
        }
    }
}
```

Table 100 must be populated separately. Define a named routing table with that kernel ID, and write the static route inside it:

```text
routing {
    table pbr {
        id 100
        static {
            route 0.0.0.0/0 {
                next { interface tun100 { } }
            }
        }
    }
}
```

## Interface binding

Each policy route binds to one or more ingress interfaces. The list is an OR: the policy matches a packet arriving on any one of them. A trailing `*` enables wildcard matching: `ppp*` matches every PPP session interface, which is how the kernel names Ze's L2TP LNS sessions. Each entry keeps its own wildcard state, so one list can mix `eth1` and `ppp*`. A policy that names no interface matches every ingress interface. Do not write a bare `*` for that: it prevents the shared firewall ruleset from being applied.

Ze installs one nftables rule per named interface for each rule of the policy, with the interface match first, so two interfaces and two rules install four nftables rules. (Earlier builds put every interface into one rule, which nftables ANDs, so a multi-interface policy matched nothing.) The `order` leaf still decides which rule runs first, and the nftables rules of one policy rule stay together in interface-list order.

`show firewall ruleset` reports each of those as its own counter row: `<policy>-<rule>` when the policy names one interface, `<policy>-<rule>-<N>` when it names several, N being the interface's 1-based position in the list. Counts are per interface, so an idle interface reads zero while its siblings climb.

```text
policy {
    route example {
        interface "ppp*";
        interface eth1;
        rule steer-web {
            when {
                protocol tcp;
                destination-port 80,443;
            }
            then { table 100; }
        }
    }
}
```

## Match criteria

The `when` block specifies what traffic to match.

| Keyword | Description | Example |
|---|---|---|
| `source-address` | List of IP prefixes, bare hosts and `@address-group` references, or `none` alone | `10.0.0.0/8`, `[ @allowed-src 192.0.2.1 ]` |
| `destination-address` | List of IP prefixes, bare hosts and `@address-group` references, or `none` alone | `0.0.0.0/0`, `@bypass` |
| `source-port` | Port, range, comma-list, or `@port-group` | `1024-65535`, `@ephemeral` |
| `destination-port` | Port, range, comma-list, or `@port-group` | `80,443`, `@web` |
| `protocol` | L4 protocol: `tcp`, `udp`, `icmp`, `icmpv6`, `gre`, `esp`, `ah`, `ospf`, `vrrp` or `sctp` | `tcp` |
| `tcp-flags` | TCP flags with an optional mask | `syn`, `syn,ack`, `syn/syn,rst`, `none/syn,rst` |

Group references (`@name`) resolve against the [groups under `policy`](address-groups), not against sets inside a firewall table. Policy routes read members only from the committed configuration, so a group with static `cidr` members works, and a `url`, `dns`, `country`, `dynamic` or `external` group is refused at commit. Editing a referenced group updates the policy routes in the same commit.

TCP flag names: `fin`, `syn`, `rst`, `psh`, `ack`, `urg`. `syn` requires SYN and ignores the other flags. `syn/syn,rst` also requires RST to be clear. `none/syn,rst` requires both to be clear.

Ze builds the referenced groups as sets inside its own table `ze_pr`, which `show firewall ruleset | limit name pr` lists. A rule whose addresses resolve to both families becomes two nftables rules, `<policy>-<rule>` for IPv4 and `<policy>-<rule>_v6` for IPv6.

## Actions

The `then` block specifies what to do with matched traffic. Only one terminal action (`accept`, `drop`, `table`, or `next-hop`) is allowed per rule. `tcp-mss` is a modifier that can be combined with a terminal action.

`tcp-mss N` is an upper bound, never a value written over the one a host offered: a SYN offering a larger MSS leaves with N, one offering N or less leaves unchanged, and a SYN with no MSS option gains none. Only a SYN carries the option, so match `tcp-flags syn`. RFC 6691 Section 2 sets N as the path MTU less the fixed headers (40 bytes for IPv4, 60 for IPv6), so a 1492-byte PPPoE link takes 1452 for IPv4 and 1432 for IPv6, and 1436 fits a 1476-byte GRE tunnel.

The policy-routes plugin loads only when the config holds at least one `policy route` entry: its config root is the list path `policy/route`, not the whole `policy` block. The `policy` block is shared with the route filters (`prefix-list`, `modify` and the other filter types, see [Policies](policies)); a filter chain cannot name a `policy route` entry, and a `policy {}` block holding only filters loads neither policy routing nor the firewall.

| Keyword | Description |
|---|---|
| `accept` | Skip this policy, packet routes normally |
| `drop` | Drop the packet |
| `table N` | Route via kernel table N (user must populate the table) |
| `next-hop IP` | Route via the specified next-hop (table auto-managed) |
| `tcp-mss N` | Clamp TCP MSS to at most N bytes |

The `table` action internally allocates an fwmark from the reserved range 0x50000-0x5FFFF, adds a SetMark action to the nftables rule, and creates a kernel ip rule mapping that fwmark to the table. The user must populate the target table (e.g., via [static routes](static-routes)).

The `next-hop` action works like `table` but also auto-manages the kernel routing table. Ze allocates a table from range 2000-2999, adds a default route via the specified next-hop, and creates the fwmark and ip rule. Multiple rules targeting the same next-hop share a single auto-allocated table. The table and routes are removed on reload or shutdown. With `firewall flush-on-shutdown false`, a shutdown leaves them, the nftables table and the ip rules in place, and the next start reconciles them.

### The base chain

The marking rules go in a `filter` chain, not an nftables `route` chain. nftables only accepts a `route` chain on `output`, where its job is re-routing locally generated packets after a mark change. Forwarded traffic is routed after prerouting, so a filter chain is the standard way to drive `ip rule fwmark`.

This is worth knowing because earlier builds asked the kernel for a `route` chain on `prerouting`, which the kernel rejects with `EOPNOTSUPP`, and that took the policy-routes plugin down at startup. Policy routing did not work at all on those builds.

## Rule ordering

Rules are evaluated in `order` value order (lower first). Rules with equal order are sorted alphabetically by name. If `order` is omitted, it defaults to 0.

## Reserved ranges

| Range | Owner | Purpose |
|---|---|---|
| Tables 1-252 and 256-999 | user | Explicit table IDs in config |
| Tables 253-255 | kernel | default (253), main (254), local (255) |
| Tables 1000-1999 | ze VRF | Reserved for VRFs |
| Tables 2000-2999 | ze policy-routing | Auto-allocated next-hop tables |
| Tables 3000-3999 | ze IPsec | IPv6 tunnel-source guard tables |
| Tables 4000 and above | user | Explicit table IDs in config |
| Rule priority 30000 | ze IPsec | IPsec source-guard `ip rule` |
| fwmarks 0x50000-0x5FFFF | ze policy-routing | Packet marks for table steering |

User-specified table IDs in the 1000-3999 range are rejected at config validation time, as are 0 and the kernel tables 253-255.

The upper bound is the kernel's own: table IDs run to 4294967295. A 32-bit build cannot program an ID above 2147483647, because the netlink bindings carry a table ID in a machine int, and it rejects a larger one at config validation rather than installing a rule that would silently select no table. Ze's released targets are 64-bit, where the whole range is available.

### Routing rule priorities

Linux reads its routing rules from the lowest priority to the highest, and uses the first matching rule whose table has a route for the packet:

| Priority | Owner | What the rule does |
|---|---|---|
| 0 | kernel | Delivers packets for the router's own addresses |
| 1 and 2 | ze MPLS | Sends marked packets into a label-switched path, once Ze needs one |
| From 100 upward | ze policy-routing | One number for each rule with a `table` or `next-hop` action |
| 30000 | ze IPsec | Keeps traffic from an IPv6 tunnel address inside its tunnel |
| 32766 and 32767 | kernel | The main table, then the default table |

## Standalone routing rules

When a firewall rule already marks the packets, as with [`tproxy`](firewall#transparent-proxy), you need only the kernel `ip rule` that sends the mark to a table. Write it as a `rule` in the top-level `routing` block. It needs neither `policy route` nor `firewall`:

```text
routing {
    table tproxy {
        id 100
        static {
            route 0.0.0.0/0 {
                local { interface lo }
            }
            route ::/0 {
                local { interface lo }
            }
        }
    }
    rule tproxy-v4 {
        priority 20000
        family ipv4
        mark 0x1
        mark-mask 0x1
        table tproxy
    }
    rule tproxy-v6 {
        priority 20000
        family ipv6
        mark 0x1
        mark-mask 0x1
        table tproxy
    }
}
```

| Leaf | Meaning |
|---|---|
| `priority` | 1 to 32765, unique within a family. Ze refuses 30000 alone, so avoid the other numbers in the table above yourself: 20000 to 29999 runs after the policies |
| `family` | `ipv4` or `ipv6` |
| `mark` | Non-zero mark, hexadecimal or decimal, outside 0x50000-0x5FFFF |
| `mark-mask` | Optional, all bits by default. It must share at least one set bit with `mark` |
| `input-interface` | Optional ingress interface name |
| `table` | A configured `routing table`. Ze refuses to delete a table a rule still names |

These rules are `kernel` only: `interface backend vpp` refuses them.

## CLI

```
ze> show policy routes
ze> show routing rule
ze> show routing rule | limit family ipv6
ze> show routing rule | limit table tproxy
ze> show routing rule | limit name tproxy-v4
```

`show policy routes` returns JSON with all configured policy routes, their interface bindings, rules, and actions. `show routing rule` lists the standalone rules, and refuses a rule or table name Ze does not hold, listing the ones it does.

## Dependencies

The policy-routes plugin depends on the firewall plugin. Both must be available for policy routing to function. It runs inside the daemon only, so a commit refuses `process separate;` for it. Auto-managed routes use protocol `ze-policy-route` (RTPROT 252).

## See also

- [Address Groups](address-groups) for the groups referenced by `@name` in match criteria.
- [Features by Data Plane](dataplane-features) for kernel-only data-plane rules.
- [Firewall](firewall) for the packet filter that shares the same backend.
- [Static Routes](static-routes) for populating target routing tables.
- [Traffic Control](traffic-control) for QoS on the same interfaces.

> Adapted from [main/docs/guide/policy-routing.md](https://github.com/ze-software/ze/blob/main/docs/guide/policy-routing.md).
