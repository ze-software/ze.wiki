> **Pre-Alpha.** This page describes behavior that may change.

Community filter plugin for tagging, stripping, and matching communities (standard, large, extended) on ingress and egress.

## Category

Policy.

## Configuration

```text
plugin {
    internal community { use bgp-filter-community }
}

bgp {
    peer customer {
        connection { remote { ip 10.0.0.1; } }
        session    { asn { remote 65001; } }
        filter {
            import { filters [ community:scrub ]; final accept; }
            export { filters [ community:mark-customer ]; final accept; }
        }
    }
}
```

The `external community` block is the operator-chosen alias for the `bgp-filter-community` plugin, and the alias is what appears in filter references as `community:<filter-name>`. The specific filter names (`community:scrub`, `community:mark-customer`, and so on) come from the plugin's own configuration: each named filter is a rule the plugin registers at stage 1 of startup.

## Behaviour

The plugin runs as a filter in the peer's `filter { import | export }` chain. On every UPDATE, it inspects the configured community types and either accepts, rejects, or modifies the route based on the rule.

Three common patterns the plugin supports out of the box:

- **Tag.** Add a community to outgoing routes.
- **Strip.** Remove specific communities from incoming routes.
- **Match-and-act.** Match a community pattern and drop or modify the route.

The plugin writes modifications into the egress `ModAccumulator`, which is lazy: a route with no community change incurs no copy of the wire bytes.

## RFC-derived ingress rules

Three rules come from the RFCs rather than from a named filter, and each is a leaf under `filter { ingress { community { } } }`:

| Rule | RFC | Leaf |
|---|---|---|
| Own-Global-Administrator scrub | RFC 7454 Section 11 | `scrub-own-ga`, `scrub-keep-function` |
| Relation-to-origin tag | RFC 8195 Section 3.2 | `relation-tag`, `relation-function` |
| Blackhole propagation guard | RFC 7999 Section 3.2 | `blackhole-propagation` |

The order on each received route is fixed: named `strip`, scrub, blackhole guard, named `tag`. See [community filters](community-filters#ingress-rules-from-the-rfcs) for the operator reference.

The relation tag is a SECOND registered filter, `bgp-filter-community-relation`, at `FilterStageAnnotation` priority 1. It must run after `bgp-role` (priority 0 in the same stage) has published the source peer's resolved role, and the main filter runs earlier at `FilterStagePolicy`. The stage and priority declaration is what orders them; code position orders nothing. The two plugins are coupled only by an agreed meta key, `src-peer-role`, so deleting the role plugin leaves this one building and simply writes no tag.

## Attribute handlers

The plugin claims the `AttrModHandler` for the three community attribute codes at `init()`: 8 (standard), 16 (extended), and 32 (large). Those handlers run on the progressive build path whether or not the plugin has any `community { }` configuration.

Each handler treats a Remove operation's buffer as a SET of whole wire values, so one operation can name several values. A buffer whose length is not a whole multiple of the value width is refused, counted on `ze_bgp_attr_mod_remove_buffer_refused_total{attribute}`, and the attribute's other operations still apply.

When the route's value count AND the removal value count both exceed 32, membership is answered from an index instead of a scan. The scan costs the product of the two, and a route server derives its removal buffer from the forwarded route's own COMMUNITY attribute, so one peer sets both operands at once. The index caps a cost a peer would otherwise control, and it stores distinct values only, so a peer repeating one community thousands of times stores one entry.

A Suppress operation drops the attribute. That is what `session { community { send ... } }` uses to leave a community type off a session.

## Interactions

- Filters are referenced under `filter { import | export }` using the `<plugin>:<filter>` syntax. See [Route filters](redistribution).
- `bgp-role` publishes the `src-peer-role` meta key the relation tag reads.
- The plugin runs alongside any other filter plugins in the chain.

## Source

`main/internal/component/bgp/plugins/filter_community/`
