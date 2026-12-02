> **Pre-Alpha.** This page describes behavior that may change.

Named route attribute modifier. Modifies route attributes on import or export without filtering. Plugin `bgp-filter-modify`, filter type `modify`.

A definition with no `match` container applies its operations to every route that reaches it. A definition that states a `match` condition applies them only to a route that meets the condition; every other route passes through unchanged.

## Category

Policy.

## Configuration

Defined under the top-level `policy { }` root and referenced by name in peer filter chains:

```text
policy {
    modify set-localpref {
        set {
            local-preference 200;
        }
    }
    modify prepend-twice {
        set {
            as-path-prepend 2;
        }
    }
    modify bump-pref {
        increment {
            local-preference 50;
        }
    }
    modify tag-and-scrub {
        set {
            community-add    [ 65000:100 ];
            community-remove [ 65000:999 ];
        }
    }
}

bgp {
    peer upstream {
        filter {
            import { filters [ set-localpref ]; final accept; }
            export { filters [ prepend-twice ]; final accept; }
        }
    }
}
```

A `modify` definition has five blocks: `match`, `set`, `del`, `increment`, and `decrement`. At least one operation must be present or the config is rejected.

### `match` block (condition)

`match` states the condition a route meets before the operations apply. A route that meets none of the stated values returns accept and passes through unchanged. It is never rejected: the chain drops a rejected route, and a conditional modifier exists so the routes it does not touch keep flowing.

| Leaf | Type | Description |
|---|---|---|
| `community` | leaf-list | Apply only to a route whose COMMUNITIES attribute (RFC 1997, type 8) carries this value. `ASN:VAL`, or a well-known name (`blackhole`, `no-export`, `no-advertise`, `no-export-subconfed`, `nopeer`). |
| `large-community` | leaf-list | Apply only to a route whose LARGE COMMUNITIES attribute (RFC 8092, type 32) carries this value. `GA:LD1:LD2`. |
| `extended-community` | leaf-list | Apply only to a route whose EXTENDED COMMUNITIES attribute (RFC 4360, type 16) carries this value. `target:ASN:NN`, `origin:ASN:NN`, or a hex string. |

Values across the three leaf-lists are alternatives: any one present in the route satisfies the condition. An absent `match` container applies the operations to every route.

The two spellings of a well-known community are equivalent. `65535:666` and `blackhole` select the same community, which RFC 7999 Section 4 names with that keyword. The value is normalized through the attribute's own text form, so both spellings fire.

This is what lets a community select an action. A next-hop rewrite toward a discard address on a route that carries the operator's blackhole community, while every other route from that peer forwards normally:

```text
policy {
    modify blackhole-to-discard {
        match { community [ blackhole ]; }
        set   { next-hop 192.0.2.1; }
    }
}

bgp {
    peer customer {
        filter { import { filters [ blackhole-to-discard ]; final accept; } }
    }
}
```

### `set` block (static)

`set` produces a fixed value at config time.

| Leaf | Type | Description |
|---|---|---|
| `local-preference` | uint32 | Set LOCAL_PREF. |
| `med` | uint32 | Set MULTI_EXIT_DISC. |
| `origin` | igp, egp, incomplete | Set ORIGIN. |
| `next-hop` | `self`, `unchanged`, `auto`, or IPv4 / global IPv6 address | Set NEXT_HOP or MP_REACH_NLRI next hop. `self`, `unchanged`, and `auto` are export-only and refused on import chains at config load. Literal IPv4 and global IPv6 addresses work on both import and export chains. Link-local, unspecified, multicast, IPv4-mapped, and zoned addresses are refused at config load. |
| `as-path-prepend` | uint8 (1-32) | Prepend own AS N times. On an import chain, an active modifier carrying `as-path-prepend` is refused at config load for a route-server client (`session { rs-client true; }`, RFC 7947 Section 2.2.2.1) or a peer declaring `session { asn { local-options [ no-prepend ]; } }`. |
| `community-add` | leaf-list | Add standard communities (`ASN:value` or well-known name). |
| `community-remove` | leaf-list | Remove standard communities. |
| `large-community-add` | leaf-list | Add large communities (`GA:LD1:LD2`). |
| `large-community-remove` | leaf-list | Remove large communities. |
| `extended-community-add` | leaf-list | Add extended communities (for example `rt:65000:100`). |
| `extended-community-remove` | leaf-list | Remove extended communities. |

Community values are validated at config time. Add and remove are emitted as text directives that the engine maps to wire-level add/remove operations.

### `del` block (removal)

`del` removes an attribute from the route. It holds one leaf, `med`, which removes MULTI_EXIT_DISC (RFC 4271 type 4, Section 5.1.4).

| Leaf | Type | Description |
|---|---|---|
| `med` | empty | Remove MULTI_EXIT_DISC from the route. Import chain only; ignored with a warning on export, see below. |

`med` is a YANG `empty` leaf, so it is written bare with no value.

### `del { med; }`, the RFC 4271 Section 5.1.4 mechanism

RFC 4271 Section 5.1.4 requires a speaker to implement a mechanism, based on local configuration, that removes MULTI_EXIT_DISC from a route. `del { med; }` is that mechanism.

```text
policy {
    modify drop-metric {
        del {
            med;
        }
    }
}

bgp {
    peer upstream {
        filter { import { filters [ drop-metric ]; final accept; } }
    }
}
```

It applies on an **import** chain only, so the route enters the decision process with no metric, which is what the same section requires (removal before Decision Process phases 1 and 2). On an export chain the removal is ignored with a logged warning that says why, and the definition's other operations still apply: Section 9.1.2.2 states that comparing on MULTI_EXIT_DISC and then advertising the route without it has been proven to cause route loops. `show policy test` takes the direction, so it reports the removal on import and promises none on export.

`del med` is mutually exclusive with `set med`, `increment med`, and `decrement med`. The parser refuses the combination with `del med conflicts with set med (mutually exclusive)` or `del med conflicts with increment/decrement med (mutually exclusive)`. Within one chain the order decides: a later filter that sets the metric cancels an earlier removal.

A metric received from one neighboring AS is already kept off another one with no configuration at all (the same RFC 4271 Section 5.1.4, described in [bgp](bgp#attribute-rules-on-egress)). `del { med; }` is for the operator who wants the metric gone from the route itself.

### `increment` and `decrement` blocks (dynamic)

`increment` and `decrement` read the current attribute value from the UPDATE at runtime and compute a new absolute value. Only three attributes are supported:

| Leaf | Type | Description |
|---|---|---|
| `local-preference` | uint32 | Add to / subtract from LOCAL_PREF. |
| `med` | uint32 | Add to / subtract from MED. |
| `aigp` | uint32 | Add to / subtract from AIGP. |

Each value must be a positive integer. Increment saturates at the uint32 maximum; decrement floors at 0. Targeting the same attribute with both `set` and `increment`/`decrement` is rejected as a conflict.

## Source

`internal/component/bgp/plugins/filter_modify/`
