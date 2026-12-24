> **Pre-Alpha.** This page describes behavior that may change.

Named AS-path regex list. It is pure data: it holds patterns and no action, and a `policy { statement }` rule reads it. The patterns use Go RE2 semantics (ReDoS-safe).

## Category

Policy.

## Configuration

Define the list under the top-level `policy { }` root and name it in the `when` block of a `statement` rule. The peer's filter chain then names the statement:

```text
policy {
    as-path-list via-transit {
        entry "(^| )(174|3356)( |$)";
    }
    statement no-transit {
        rule drop-transit {
            when { as-path via-transit; }
            action deny;
        }
    }
}

bgp {
    router-id 192.0.2.1;
    session { asn { local 65000; } }
    filter {
        import { filters [ no-transit ]; final accept; }
    }
}
```

Each entry is keyed by its regex. The condition holds when any entry matches. An entry has no `action`: an `action` leaf there is refused, and so is a chain that names the list itself. The rule's `action` decides.

The regex is matched against the AS path as space-separated decimal ASNs with no brackets, for example `65001 65002 65003`:

- Every segment type is flattened into that one list, so a pattern cannot ask whether an ASN came from an AS_SET.
- When the peer has no four-octet AS support, the pattern reads the path rebuilt from AS4_PATH, never AS_TRANS.
- An empty AS path is the empty string, which `^$` matches.
- Write `[0-9]` rather than `\d`: the configuration parser reads a backslash as an escape.

Only a BGP chain can use the condition, because a Loc-RIB route carries no AS path. `show rib bgp | limit as-path-list <name>` applies the same list to the routes Ze holds.

To reject a route by the position of an ASN in its path, use a [`reject-asn` list](policies#rejecting-a-path-by-the-asns-it-carries-reject-asn) instead of a regex.

## Source

`internal/component/bgp/plugins/filter_aspath/`

## See also

- [Policies](policies) for `statement` rules and chains.
- [Route policy](route-policy) for every `when` condition.

> Adapted from [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md).
