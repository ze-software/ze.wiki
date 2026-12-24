> **Pre-Alpha.** This page describes behavior that may change.

Community filter plugin for tagging and stripping communities (standard, large, extended) on ingress and egress.

## Category

Policy.

## Configuration

```text
bgp {
    router-id 10.0.0.2;
    session { asn { local 65000; } }
    community {
        standard customer { value [ 65000:100 ]; }
        standard internal { value [ 65000:999 ]; }
    }
    peer customer {
        connection { local { ip 10.0.0.2; } remote { ip 10.0.0.1; } }
        session    { asn { remote 65001; } }
        filter {
            import { filters [ bgp-filter-community:ingress ]; final accept; }
            export { filters [ bgp-filter-community:egress ]; final accept; }
            ingress { community { tag   [ customer ]; } }
            egress  { community { strip [ internal ]; } }
        }
    }
}
```

Ze loads the plugin from the `bgp` section, so you do not declare it. Define the community sets under `bgp { community { } }`, say what to tag and strip under `filter { ingress { community { } } }` and `filter { egress { community { } } }`, and name in the chain the member that runs those settings. The plugin has four members, and their names are fixed:

| Member | Chain | Runs |
|---|---|---|
| `bgp-filter-community:ingress` | `import` | `strip`, `tag`, `scrub-own-ga` and `blackhole-propagation` |
| `bgp-filter-community:relation` | `import` | `relation-tag` |
| `bgp-filter-community:egress` | `export` | `strip` and `tag` |
| `bgp-filter-community:blackhole-agreement` | `export` | The RFC 7999 Section 3.1 check. Ze inserts it on every eBGP session that is not a route-server client. Do not name it yourself: a chain that does is refused. |

The part before the colon is always the plugin's own name, never an endpoint alias. Ze refuses a peer whose community settings no member of its chain runs, and the refusal gives the line to add.

## Behaviour

Each member runs where the peer's `filter { import | export }` chain names it:

- **Tag.** Add the communities of a named set to routes received or sent.
- **Strip.** Remove the communities of a named set from routes received or sent.

To match a community and drop or change the route, use a `policy { statement }` rule with a `community` or `community-match` condition instead. See [Policies](policies).

The plugin writes modifications into the egress `ModAccumulator`, which is lazy: a route with no community change incurs no copy of the wire bytes.

## RFC-derived ingress rules

Three rules come from the RFCs rather than from a named set, and each is a leaf under `filter { ingress { community { } } }`:

| Rule | RFC | Leaf |
|---|---|---|
| Own-Global-Administrator scrub | RFC 7454 Section 11 | `scrub-own-ga`, `scrub-keep-function` |
| Relation-to-origin tag | RFC 8195 Section 3.2 | `relation-tag`, `relation-function` |
| Blackhole propagation guard | RFC 7999 Section 3.2 | `blackhole-propagation` |

The order on each received route is fixed: named `strip`, scrub, blackhole guard, named `tag`. See [community filters](community-filters#ingress-rules-from-the-rfcs) for the operator reference.

The relation tag is a member of its own, `bgp-filter-community:relation`, so the chain must name it beside `bgp-filter-community:ingress`. It reads the peer role that the `bgp-role` plugin resolved. With no resolved role it writes no tag.

## Attribute handlers

The plugin claims the `AttrModHandler` for the three community attribute codes at `init()`: 8 (standard), 16 (extended), and 32 (large). Those handlers run on the progressive build path whether or not the plugin has any `community { }` configuration.

Each handler treats a Remove operation's buffer as a SET of whole wire values, so one operation can name several values. A buffer whose length is not a whole multiple of the value width is refused, counted on `ze_bgp_attr_mod_remove_buffer_refused_total{attribute}`, and the attribute's other operations still apply.

When the route's value count AND the removal value count both exceed 32, membership is answered from an index instead of a scan. The scan costs the product of the two, and a route server derives its removal buffer from the forwarded route's own COMMUNITY attribute, so one peer sets both operands at once. The index caps a cost a peer would otherwise control, and it stores distinct values only, so a peer repeating one community thousands of times stores one entry.

A Suppress operation drops the attribute. That is what `session { community { send ... } }` uses to leave a community type off a session.

## Interactions

- Members are referenced under `filter { import | export }` using the `<plugin>:<filter>` syntax. See [Route filters](redistribution).
- `bgp-role` resolves the peer role the relation tag reads.
- The members run in the same chain as `policy { statement }` rules and any other filter plugin.

## Source

`main/internal/component/bgp/plugins/filter_community/`

## See also

- [Community filters](community-filters) for the operator reference.
- [Policies](policies) for the chains the members run in.

> Adapted from [main/docs/guide/bgp-policy.md](https://github.com/ze-software/ze/blob/main/docs/guide/bgp-policy.md) and [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md).
