> **Pre-Alpha.** This page describes behavior that may change.

Ze supports policy-based routing (PBR) to steer traffic through alternate routing tables or next-hops based on L3/L4 match criteria. This is used for content filtering, split tunneling, and traffic engineering scenarios where destination-based routing is insufficient.

Under the hood, ze uses nftables packet marking with kernel ip rules. Each matching packet gets an fwmark; a kernel ip rule maps that mark to the target routing table.

Policy routing is **Linux `kernel` data plane only**. Configuring `policy route` under `interface backend vpp` is refused at `ze config validate`, commit, reload, and daemon startup, and reported by `ze doctor` under `doctor-dataplane-mismatch` (fix: `set interface backend kernel`). See [Features by Data Plane](dataplane-features).

## Configuration

```text
policy {
    route surfprotect {
        interface "l2tp*";

        rule bypass-dst {
            from {
                destination-address @DstBypass;
                destination-port 80,443;
                protocol tcp;
            }
            then {
                accept;
            }
        }
        rule block-quic {
            order 20;
            from {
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
            from {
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
            from {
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

Table 100 must be populated separately via static routes:

```text
static {
    route 0.0.0.0/0 {
        table 100;
        next-hop tun100 { }
    }
}
```

## Interface binding

Each policy route binds to one or more ingress interfaces. The list is an OR: the policy matches a packet arriving on any one of them. A trailing `*` enables wildcard matching (e.g., `l2tp*` matches all L2TP interfaces), and each entry keeps its own wildcard state, so one list can mix `eth1` and `l2tp*`. A policy that names no interface matches every ingress interface.

Ze installs one nftables rule per named interface for each rule of the policy, with the interface match first, so two interfaces and two rules install four nftables rules. (Earlier builds put every interface into one rule, which nftables ANDs, so a multi-interface policy matched nothing.) The `order` leaf still decides which rule runs first, and the nftables rules of one policy rule stay together in interface-list order.

`show firewall ruleset` reports each of those as its own counter row: `<policy>-<rule>` when the policy names one interface, `<policy>-<rule>-<N>` when it names several, N being the interface's 1-based position in the list. Counts are per interface, so an idle interface reads zero while its siblings climb.

```text
policy {
    route example {
        interface "l2tp*";
        interface eth1;
    }
}
```

## Match criteria

The `from` block specifies what traffic to match.

| Keyword | Description | Example |
|---|---|---|
| `source-address` | Source IP prefix or `@set` reference | `10.0.0.0/8`, `@AllowedSrc` |
| `destination-address` | Destination IP prefix or `@set` reference | `0.0.0.0/0`, `@DstBypass` |
| `source-port` | Source port or port range | `1024-65535` |
| `destination-port` | Destination port, range, or list | `80,443` |
| `protocol` | L4 protocol | `tcp`, `udp`, `icmp` |
| `tcp-flags` | Comma-separated TCP flags | `syn`, `syn,ack` |

Set references (`@name`) resolve against firewall sets defined in the [firewall](firewall) config section.

TCP flag names: `fin`, `syn`, `rst`, `psh`, `ack`, `urg`.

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

The `next-hop` action works like `table` but also auto-manages the kernel routing table. Ze allocates a table from range 2000-2999, adds a default route via the specified next-hop, and creates the fwmark and ip rule. Multiple rules targeting the same next-hop share a single auto-allocated table.

### The base chain

The marking rules go in a `filter` chain, not an nftables `route` chain. nftables only accepts a `route` chain on `output`, where its job is re-routing locally generated packets after a mark change. Forwarded traffic is routed after prerouting, so a filter chain is the standard way to drive `ip rule fwmark`.

This is worth knowing because earlier builds asked the kernel for a `route` chain on `prerouting`, which the kernel rejects with `EOPNOTSUPP`, and that took the policy-routes plugin down at startup. Policy routing did not work at all on those builds.

## Rule ordering

Rules are evaluated in `order` value order (lower first). Rules with equal order are sorted alphabetically by name. If `order` is omitted, it defaults to 0.

## Reserved ranges

| Range | Owner | Purpose |
|---|---|---|
| Tables 1-999 | user | Explicit table IDs in config |
| Tables 253-255 | kernel | default (253), main (254), local (255) |
| Tables 1000-1999 | ze VRF | Auto-allocated VRF tables |
| Tables 2000-2999 | ze policy-routing | Auto-allocated next-hop tables |
| Tables 3000 and above | user | Explicit table IDs in config |
| fwmarks 0x50000-0x5FFFF | ze policy-routing | Packet marks for table steering |

User-specified table IDs in the 1000-2999 range are rejected at config validation time, as are 0 and the kernel tables 253-255.

The upper bound is the kernel's own: table IDs run to 4294967295. A 32-bit build cannot program an ID above 2147483647, because the netlink bindings carry a table ID in a machine int, and it rejects a larger one at config validation rather than installing a rule that would silently select no table. Ze's released targets are 64-bit, where the whole range is available.

## CLI

```
ze> show policy routes
```

Returns JSON with all configured policy routes, their interface bindings, rules, and actions.

## Dependencies

The policy-routes plugin depends on the firewall plugin. Both must be available for policy routing to function. Auto-managed routes use protocol `ze-policy-route` (RTPROT 252).

## See also

- [Features by Data Plane](dataplane-features) for kernel-only data-plane rules.
- [Firewall](firewall) for firewall sets referenced by `@name` in match criteria.
- [Static Routes](static-routes) for populating target routing tables.
- [Traffic Control](traffic-control) for QoS on the same interfaces.

> Adapted from [main/docs/guide/policy-routing.md](https://github.com/ze-software/ze/blob/main/docs/guide/policy-routing.md).
