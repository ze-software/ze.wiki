> **Pre-Alpha.** This page describes behavior that may change.

A `policy` group gives a name to a list of addresses, ports or interfaces. You define it once and write `@<name>` wherever Ze accepts a group of that kind: in a firewall term, a policy route, a service access list, a BGP policy and more. Editing the group changes every place that names it, in the same commit.

```text
policy {
    address-group noc {
        cidr [ 198.51.100.0/24 2001:db8:100::/48 192.0.2.7 ];
    }
    address-group standby { }
    address-group quarantine { cidr [ none ]; }
    port-group web {
        port [ 80 443 8080-8090 ];
    }
    interface-group lan-ifs {
        interface [ eth1 eth2 ];
    }
}
```

## Kinds of group

| Group | Members | Read by |
|---|---|---|
| `address-group` | IPv4 and IPv6 hosts and prefixes, or one live source | See [where `@name` is accepted](#where-name-is-accepted) |
| `port-group` | Ports and ranges, one per entry (`8080-8090`), no comma-lists | Firewall and policy-route ports |
| `interface-group` | Exact interface names, 1 to 15 bytes, no `*` | Firewall `input-interface` and `output-interface` |
| `mark-group` | Marks, decimal or `0x`, no mask | Nothing yet: definition only |
| `mac-group` | MAC addresses | Nothing yet: definition only |

Each kind has its own names, and a `port-group` named where an address is expected is refused. A group cannot hold another group.

## Members of an address group

- A bare host is stored as `/32` or `/128`. A prefix must be written with its network address: host bits are refused.
- An **empty group** is a placeholder. `[ @noc @standby ]` works, and members you add to `standby` later take effect everywhere. `[ @standby ]` alone is refused while the group is empty.
- **`none`** matches nobody, on purpose. Write it alone in a list, or in a group such as `quarantine` above, which can stand beside real members.
- **`invert yes`** matches everything outside the group, separately in each family the group holds. A group with only IPv4 members, inverted, matches no IPv6 address. Ze refuses it on an empty group, a group holding `none`, and `dynamic` or `external` groups.
- Overlapping members are accepted. In a firewall rule Ze merges them, and `ze doctor` reports `doctor-firewall-set-overlap`.

A group has one source: `cidr`, `url`, `dns`, `country`, `dynamic` or `external`. To combine two sources, define two groups and name both in the list.

## Live sources: `url`, `dns` and `country`

Ze fetches these members itself, keeps the last good copy across restarts, and updates the firewall on each refresh with no commit.

```text
system {
    address-group {
        refresh-interval 3600;
        country-refresh-interval 86400;
        retry-interval 60;
    }
}
policy {
    address-group drop-list {
        url https://lists.example.net/drop.txt;
        refresh-interval 1800;
    }
    address-group partners {
        dns [ api.partner.example ];
        ttl-floor 300;
    }
    address-group home {
        country [ NL BE ];
    }
}
```

| Source | How it refreshes | When the source fails |
|---|---|---|
| `url` | Every `refresh-interval` seconds (60 to 604800, default 3600) | The last good list stays. Retries start at `retry-interval` (default 60) and slow down |
| `dns` | On the TTL of each answer, never sooner than `ttl-floor` (default 60) | A failure or timeout keeps the last good addresses. Only `NXDOMAIN` empties a name |
| `country` | Every `country-refresh-interval` seconds (default 86400) | Each registry keeps its last good file |

**URL lists** are plain text, one address or prefix per line, with blank and `#` lines skipped. Ze checks the TLS certificate, follows no redirect, and refuses a list over 64 MiB or 500,000 prefixes in one family rather than cutting it short. A permit rule on a live group trusts whoever publishes the list.

**`country` is where a block is registered, not where a user is.** Ze reads the statistics files of the five regional registries, which record the country of the organization that holds each block. An anycast or cloud block can appear under another country than the packet's origin. Codes are uppercase ISO 3166-1: `EU`, `AP` and `UK` are refused, and the United Kingdom is `GB`. A country group has data only once all five registries do. To read a registry from a mirror or a local file, set `system rir delegation-source <registry>` with `url` or `file`.

### Fetch before you reference

A commit is refused when a firewall term names a live group that has nothing stored. So commit the group first, fetch it, then commit the term:

```text
update policy address-group drop-list
show policy address-group drop-list
```

Changing the `url`, `dns` or `country` of a group already in use is refused for the same reason. Define a new group with the new source, fetch it, and switch the references.

On a cold start, or after a `clear`, the firewall holds back the **whole table** that names a group with no data, its `policy drop` included. Keep the baseline drop and the management rules in a separate table. `ze doctor` reports it as `doctor-firewall-sourced-group-pending`.

## Learned from packets: `dynamic`

A firewall term can add the source or destination address of a packet to a group, and other terms of the same table match it at once. This blocks for 60 seconds any host that tries Telnet:

```text
policy {
    address-group scanners {
        dynamic {
            family ipv4;
            timeout 60;
            size 4096;
        }
    }
}
firewall {
    backend kernel;
    table wan {
        family inet;
        chain input {
            type filter;
            hook input;
            priority 0;
            policy accept;
            term learn {
                when {
                    protocol tcp;
                    destination-port 23;
                }
                then {
                    add-to-group { group @scanners; field source; }
                    drop;
                }
            }
            term block {
                when { source-address @scanners; }
                then { drop; }
            }
        }
    }
}
```

`family`, `timeout` (1 to 86400 seconds) and `size` (1 to 65536 entries) are all mandatory. Each new packet from an address restarts its timeout. When the group is full, the kernel adds no new address and removes none. A `dynamic` group belongs to one firewall table, works on the `kernel` backend only, and is lost at a reboot or a daemon stop. `add-to-group` cannot share a term with `limit-rate`, `return`, `jump`, `goto`, `notrack` or a NAT action.

## Filled by another program: `external`

An `external` group is an empty kernel set that another program fills over netlink. It also belongs to one firewall table on the `kernel` backend. See [Externally populated sets](firewall#externally-populated-sets-external) for its leaves.

## Where `@name` is accepted

Firewall terms (`source-address`, `destination-address`) accept every source. The other places read the committed configuration only, so they accept a group with static `cidr` members and refuse the live, `dynamic` and `external` ones:

| Area | Where |
|---|---|
| Services | `allow-from` and `deny-from`, see [Source Access Lists](source-access-lists) |
| Policy routing | `source-address` and `destination-address` of a [policy route](policy-routing) |
| Firewall | `control-plane-protection bgp trusted-source` |
| WireGuard | A peer's `allowed-ips` |
| BGP | `connection remote range` of a dynamic group, and `blackhole prefixes` |
| Route policy | `policy prefix-list` entries, and `prefix` and `next-hop` of a `policy statement` rule |
| Detection | `anomaly shape allowlist`, and the key of a `ddos detect policy rule` |
| DNS | The key of a `service geodns source` |
| MPLS | `sender-prefix` and `endpoint-prefix` of an `rsvp-te reservation-policy` rule |
| IPsec | `certificate-url-allow`, and the `local prefix` and `remote prefix` of a policy or a traffic selector |
| Observation | `mrt peer-filter`, and the key of a looking-glass `next-hop-range` |

Ze refuses a reference to a group that does not exist.

## Commands

| Command | Description |
|---|---|
| `show policy address-group` | Status of every `url`, `dns` and `country` group: member counts, last fetch, last outcome, next attempt |
| `show policy address-group <name> \| get members` | The stored members. `get registries` and `get history` show the registry files and the membership changes |
| `update policy address-group <name>` | Fetch now |
| `clear policy address-group <name>` | Remove the stored members, and stop polling until the next `update` |
| `show firewall group` | The groups the firewall applied, with the live entries of `dynamic` and `external` ones |

`ze doctor` reports a group whose data is old (`doctor-address-group-stale`), absent (`doctor-address-group-no-data`) or not fetched (`doctor-address-group-fetch-failed`). The metrics are `ze_address_group_members`, `ze_address_group_data_age_seconds` and `ze_address_group_refresh_outcomes_total`.

## Converting a firewall table set

`set` inside `firewall table { }` is removed, and Ze refuses a configuration that still has one. Move each set under `policy` and keep the `@<name>` in the term:

| Former set type | Write instead |
|---|---|
| `ipv4` or `ipv6` | `address-group <name> { cidr [ ... ]; }`, both families in one group if you like |
| `inet-service` | `port-group <name> { port [ ... ]; }` |
| `ifname` | `interface-group <name> { interface [ ... ]; }` |
| `mark` | `mark-group <name> { mark [ ... ]; }` |
| `ether` | `mac-group <name> { mac [ ... ]; }` |

A set element with a `timeout` has no static replacement, because a temporary entry would become a permanent one. If two tables held different sets under one name, give each group its own name.

## See also

- [Firewall](firewall) for the terms that match these groups.
- [Policy Routing](policy-routing) for steering traffic by group.
- [Source Access Lists](source-access-lists) for limiting which clients a service answers.
- [Policies](policies) for BGP filters.
- [Features by Data Plane](dataplane-features) for what each data plane supports.

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md) and [main/docs/guide/firewall.md](https://github.com/ze-software/ze/blob/main/docs/guide/firewall.md).
