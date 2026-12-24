> **Pre-Alpha.** This page describes behavior that may change.

Change the attributes of a route on import or export. The edits live in the rules of a `policy { statement }`, which runs inside the daemon and needs no plugin.

> **The `modify` filter type is gone.** The `bgp-filter-modify` plugin and its `policy { modify <name> { ... } }` block were removed, and Ze refuses a configuration that holds one. Write each `modify` instance as a `statement` with one rule, as shown under [Convert a `modify` block](#convert-a-modify-block).

## Category

Policy.

## Configuration

Define the statement under the top-level `policy { }` root and name it in a peer's filter chain:

```text
policy {
    statement set-localpref {
        rule all {
            set { local-preference 200; }
            action continue;
        }
    }
    statement prepend-twice {
        rule all {
            set { as-path-prepend 2; }
            action continue;
        }
    }
    statement bump-pref {
        rule all {
            increment { local-preference 50; }
            action continue;
        }
    }
    statement tag-and-scrub {
        rule all {
            set {
                community-add    [ 65000:100 ];
                community-remove [ 65000:999 ];
            }
            action continue;
        }
    }
}

bgp {
    router-id 192.0.2.1;
    session { asn { local 65000; } }
    peer upstream {
        connection { local { ip 192.0.2.1; } remote { ip 192.0.2.2; } }
        session { asn { remote 65001; } }
        filter {
            import { filters [ set-localpref ]; final accept; }
            export { filters [ prepend-twice ]; final accept; }
        }
    }
}
```

Every rule states an `action`. `continue` applies the edits and passes the route to the next filter in the chain, so the statement changes routes without deciding for them. `accept` applies the edits and accepts the route at once, past every later filter. See [Policies](policies#policy-statements-and-filters-under-the-top-level-policy---root) for the four actions.

### `when` (condition)

A rule with no `when` block applies to every route that reaches it. A rule with one applies only to a route that meets every condition named there. Values inside one condition are alternatives. A route that does not match moves on to the statement's `default`, which is `continue` when you leave it out, so it passes through unchanged.

| Condition | Met when the route carries |
|---|---|
| `community` | One of the listed COMMUNITIES values (RFC 1997): `ASN:VAL`, or a well-known name such as `blackhole` or `no-export`. |
| `large-community` | One of the listed LARGE COMMUNITIES values (RFC 8092): `GA:LD1:LD2`. |
| `extended-community` | One of the listed EXTENDED COMMUNITIES values (RFC 4360): `target:ASN:NN`, `origin:ASN:NN`, or a hex string. |

[Route policy](route-policy#composable-statement-rules-and-when-conditions) lists the other conditions, such as `prefix` and `as-path`.

The two spellings of a well-known community are equivalent. `65535:666` and `blackhole` select the same community.

This is what lets a community select an action. A next-hop rewrite toward a discard address on a route that carries the blackhole community, while every other route from that peer forwards normally:

```text
policy {
    statement blackhole-to-discard {
        rule rewrite {
            when { community [ blackhole ]; }
            set  { next-hop 192.0.2.1; }
            action continue;
        }
    }
}
```

### `set` block (static)

`set` writes a fixed value.

| Leaf | Type | Description |
|---|---|---|
| `local-preference` | uint32 | Set LOCAL_PREF. |
| `med` | uint32 | Set MULTI_EXIT_DISC. |
| `origin` | igp, egp, incomplete | Set ORIGIN. |
| `next-hop` | `self`, `unchanged`, `auto`, or IPv4 / global IPv6 address | Set NEXT_HOP or MP_REACH_NLRI next hop. `self`, `unchanged`, and `auto` are export-only and refused on import chains at config load. Literal IPv4 and global IPv6 addresses work on both import and export chains. |
| `as-path-prepend` | uint8 (1-32) | Prepend the local AS N times. On an import chain, it is refused at config load for a route-server client (`session { rs-client true; }`, RFC 7947 Section 2.2.2.1) or a peer declaring `session { asn { local-options [ no-prepend ]; } }`. On an export chain toward an internal peer it changes nothing, because RFC 4271 Section 5.1.2 forbids it; the rest of the rule still applies. |
| `community-add`, `community-remove` | leaf-list | Add or remove standard communities (`ASN:value` or well-known name). |
| `large-community-add`, `large-community-remove` | leaf-list | Add or remove large communities (`GA:LD1:LD2`). |
| `extended-community-add`, `extended-community-remove` | leaf-list | Add or remove extended communities (`target:ASN:NN`, `origin:ASN:NN`, or 16 hex digits). |

### `del { med; }`, the RFC 4271 Section 5.1.4 mechanism

RFC 4271 Section 5.1.4 requires a speaker to implement a mechanism, based on local configuration, that removes MULTI_EXIT_DISC from a route. `del { med; }` is that mechanism. `med` is written bare, with no value, and it is the only leaf `del` holds.

```text
policy {
    statement drop-metric {
        rule all {
            del { med; }
            action continue;
        }
    }
}
```

It works on an **import** chain only, so the route enters the decision process with no metric, which is what the same section requires. Ze refuses, at config load, an export chain that names a statement carrying `del { med; }`. `ze doctor` reports the same fault under `doctor-bgp-modify-med-ignored`.

`del med` cannot stand in one rule with `set med`, `increment med`, or `decrement med`.

A metric received from one neighboring AS is already kept off another one with no configuration at all (the same RFC 4271 Section 5.1.4, described in [bgp](bgp#attribute-rules-on-egress)). `del { med; }` is for the operator who wants the metric gone from the route itself.

### `increment` and `decrement` blocks (dynamic)

`increment` and `decrement` read the value the route carries and compute a new one. Three attributes are supported:

| Leaf | Type | Description |
|---|---|---|
| `local-preference` | uint32 | Add to / subtract from LOCAL_PREF. |
| `med` | uint32 | Add to / subtract from MED. |
| `aigp` | uint32 | Add to / subtract from AIGP. |

Each value must be a positive integer. Increment saturates at the uint32 maximum; decrement floors at 0. Targeting the same attribute with both `set` and `increment`/`decrement` in one rule is refused.

When the route carries no value, the arithmetic starts from `bgp { defaults { attribute { med 0; local-preference 100; } } }`. The values shown are the defaults. There is no such leaf for `aigp`.

## Convert a `modify` block

| `modify` | `statement` |
|---|---|
| `modify NAME { ... }` | `statement NAME { rule all { ... action continue; } }` |
| `match { community [ ... ]; }` | `when { community [ ... ]; }` in the rule |
| `set`, `del`, `increment`, `decrement` | The same blocks, in the rule |

One meaning changed. `modify` applied when any one of `community`, `large-community` and `extended-community` matched. A `when` block needs every condition it names. To keep "any of them", write one rule for each condition.

## Source

`internal/component/policy/` and `internal/component/bgp/policychain/`

## See also

- [Policies](policies) for statements, actions and chains.
- [Route policy](route-policy) for every `when` condition.

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md) and [main/docs/guide/bgp-policy.md](https://github.com/ze-software/ze/blob/main/docs/guide/bgp-policy.md).
