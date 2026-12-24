> **Pre-Alpha.** This page describes behavior that may change.

Named prefix list with optional length bounds. It is pure data: it holds prefixes and no action, and a `policy { statement }` rule reads it.

## Category

Policy.

## Configuration

Define the list under the top-level `policy { }` root and name it in the `when` block of a `statement` rule. The chain then names the statement:

```text
policy {
    prefix-list customers {
        entry block-a {
            prefix 10.0.0.0/8;
            le 24;
        }
        entry block-b {
            prefix 172.16.0.0/12;
            ge 16;
            le 28;
        }
    }
    statement customers-only {
        rule allow-customers {
            when { prefix-list customers; }
            action accept;
        }
    }
}

bgp {
    router-id 192.0.2.1;
    session { asn { local 65000; } }
    filter {
        import { filters [ customers-only ]; final deny; }
    }
}
```

Each entry is keyed by a name you choose, so one list can hold several length ranges of the same prefix. The condition holds when any entry matches. An entry has no `action`: an `action` leaf there is refused, and so is a chain that names the list itself. The rule's `action` decides.

| Bounds written | Prefix lengths matched |
|---|---|
| neither | The exact length of `prefix` only |
| `ge` alone | From `ge` to 32 (IPv4) or 128 (IPv6) |
| `le` alone | From the length of `prefix` to `le` |
| both | From `ge` to `le` |

Because no bound means an exact match, `prefix 10.0.0.0/8;` alone does not match `10.1.0.0/16`.

## What `prefix` accepts

- A prefix with no host bits. `198.51.100.7/24` is refused: write `198.51.100.0/24`.
- A bare host address, stored as `/32` or `/128`.
- `@<name>`, an address group from `policy { address-group <name> { cidr [ ... ]; } }`. Ze expands every member, IPv4 and IPv6, with the entry's own `ge` and `le`.
- `none`, which matches nothing.

```text
policy {
    address-group customers {
        cidr [ 203.0.113.0/24 198.51.100.0/24 ];
    }
    prefix-list CUSTOMERS {
        entry group { prefix @customers; le 26; }
    }
}
```

Ze refuses the whole configuration when one member of the group cannot satisfy the bounds, for example `le 26` with a `/48` member, even when nothing uses the list. A group filled from a `url`, `dns` or `country` source is refused here: a prefix list reads only groups written with `cidr`.

Editing the group on an export list re-judges the routes already advertised. On an import list, the change applies to the routes received after the commit.

The condition works on BGP chains, on the Loc-RIB import chains, on IGP export chains and on `redistribute` rules. For one prefix or range, write `when { prefix <cidr> { ge; le; } }` in the rule with no list at all.

## Source

`internal/component/bgp/plugins/filter_prefix/`

## See also

- [Policies](policies) for `statement` rules and chains.
- [Route policy](route-policy) for every `when` condition.
- [bgp-filter-irr](bgp-filter-irr) for lists built from IRR data.

> Adapted from [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md) and [main/docs/guide/bgp-policy.md](https://github.com/ze-software/ze/blob/main/docs/guide/bgp-policy.md).
