> **Pre-Alpha.** This page describes behavior that may change.

Ze holds one Loc-RIB for every route source. An import chain judges each route
as it enters that Loc-RIB. This page shows where you attach a chain, how the
chain decides, and what happens to a route it rejects. BGP sessions keep their
own import and export chains: [BGP Policy](policies) covers them.

## The shared `policy` root

Every filter instance is defined once, under the top-level `policy {}` root.
Each filter type is a list there, and an entry of that list is a named
instance. A chain names instances. One name belongs to one filter type only.

The same root holds address groups (`address-group <name> { cidr [ ... ]; }`).
An address group supplies data to an address match, and its name cannot stand
in a chain.

Two filter types can run at a Loc-RIB, IGP export, or redistribution attachment today:

| Filter type | What it does to a route |
|-------------|-------------------------|
| `statement` | Ordered `rule <name>` entries with optional `when` conditions, optional `set` edits (`distance`, `tag`, `metric`, `metric-type` depending on attachment), mandatory `action` (`accept`, `deny`, `next`, `continue`), and optional `default` (`continue` by default, or `accept`/`deny`). `accept` and `deny` end the chain immediately; `next` steps to the next rule (or `default` after the last rule); `continue` exits the statement past `default` to the next filter in the chain |
| `family-filter` | `action remove` rejects a route of the instance's family and passes every other route on. `action tear-down` closes a BGP session, so it is refused at a Loc-RIB attachment |

`statement` belongs to the policy component and is in every build, so a build without the `ze_bgp` tag still supports full Loc-RIB, IGP export, and redistribution statements (including inline `when { prefix <cidr> { ge; le; } }`, `family`, `protocol`, `next-hop`, `interface`, `metric`, `tag`, `level`, `route-type`, and `set` for `distance`, `tag`, `metric`, and `metric-type`). Pure-data match lists (`prefix-list`, `as-path-list`, `community-match`) carry no `action` and are referenced inside a statement's `when` block rather than placed directly in `filters [ ... ]`. Their evaluators and conditions link into the daemon and run inside the policy plugin, so a Loc-RIB chain needs no BGP plugin process and no `bgp { }` block: a config with only `policy` and an IS-IS, OSPF, static or connected import chain starts without BGP. The BGP filter plugins themselves load only when the config holds a `bgp { }` block.

### Composable `statement` rules and `when` conditions

A `statement` holds ordered `rule <name>` entries evaluated top to bottom, and an optional `default` (`continue` when omitted, or `accept` / `deny`). Within one rule:

- `when` names one or more conditions. Every named condition must hold; within one condition, multiple values or entries are alternatives. An omitted `when` block matches every route.
- `set` applies route edits (`distance` 0..255 on Loc-RIB import, `tag` uint32, `metric` 0..16777215 on IGP export and redistribution, `metric-type` `type-1`/`type-2` on OSPF export). Later rules in the same statement (after `action next`) and later statements in the chain (after `action continue`) see any `tag` or `metric` already written.
- `action` is mandatory on every rule:
  - `accept`: applies edits and accepts the route immediately across the whole chain, bypassing remaining statements and `final`.
  - `deny`: drops the route immediately across the whole chain.
  - `next`: applies edits and advances to the next rule in the same statement (or into `default` on the last rule).
  - `continue`: applies edits, exits the statement past `default`, and moves to the next filter in `filters [ ... ]`.

An unmatched rule advances to the next rule, or to `default` after the last rule. If a statement has `default deny` and its final rule uses `action next`, both `ze doctor` and `ze config validate` warn under `doctor-policy-next-into-default-deny` with the command to switch that rule to `action continue` or `action accept`.

Each condition is registered by the package that owns what it reads, and `statement` itself names none: the policy component registers inline `prefix` and the conditions over the fields every route carries, `filter_prefix` registers `prefix-list`, `filter_community_match` registers `community-match`, `filter_path_asn` registers `reject-asn`, the AS-path filters register `as-path` and `as-path-length`, and BGP registers inline `community`, `large-community`, and `extended-community`. A condition is a pure function of the route and the instance's config: it runs inside the chain with zero per-route allocation, never in a plugin process.

| Condition | Met when |
|-----------|----------|
| `prefix <member> { ge; le; }` | Inline prefix match (available in every build without a `prefix-list` wrapper). `<member>` is a prefix, a bare host address (read as `/32` or `/128`), or `@<address-group>`. Matches when the route's prefix lies inside it and its length falls in `[ge, le]`. When neither `ge` nor `le` is set, matches the exact prefix length only; `ge` alone matches `ge..32` (IPv4) or `ge..128` (IPv6); `le` alone matches `len..le` |
| `prefix-list <name>` | The route's prefix matches any named entry in the pure-data `prefix-list` instance (exact-match default when neither `ge` nor `le` is set). The editor completes the configured prefix-lists, and a commit naming any other is refused |
| `reject-asn <name>` | The named `reject-asn` instance rejects the route on neither arm: no listed ASN at a listed position of its AS path, and no pattern matching the whole path. The sender is known on import only. A BGP chain only. The editor completes the configured lists, and a commit naming any other is refused |
| `community-match <name>` | The route carries any standard, large, or extended community listed in the pure-data `community-match` instance. Only a BGP chain judges it. The editor completes the configured lists, and a commit naming any other is refused |
| `as-path <name>` | The UPDATE's AS path, read as its space-separated decimal ASNs, matches any regex entry in the pure-data `as-path-list` instance. Only a BGP chain judges it. The editor completes the configured lists, and a commit naming any other is refused |
| `as-path-length <name>` | The UPDATE's AS path hop count, every ASN of the path, lies within the named `as-path-length` instance's `min` and `max`. Only a BGP chain judges it. The editor completes the configured instances, and a commit naming any other is refused |
| `family [ ... ]` | The route's address family is listed, such as `ipv4/unicast` |
| `protocol [ ... ]` | The route's source is listed: a registered source such as `static`, or `ebgp` or `ibgp` for a BGP path |
| `next-hop [ ... ]` | The next hop lies in a listed prefix, bare host address, or `@<address-group>`. A connected route has no next hop |
| `interface [ ... ]` | The outgoing interface is listed |
| `metric { minimum; maximum; }` | The metric lies in the range. Either bound may be left out |
| `tag [ ... ]` | The route carries one of the tags |
| `level [ ... ]` | The IS-IS level is listed, 1 or 2 |
| `route-type [ ... ]` | The OSPF path type is listed: `intra-area`, `inter-area`, `external-1`, `external-2`, `nssa-1`, `nssa-2` |

#### Address groups in `when prefix` and `when next-hop`

```text
policy {
    address-group customers {
        cidr [ 203.0.113.0/24 198.51.100.0/24 ];
    }
    address-group transit {
        cidr [ 192.0.2.0/28 ];
    }
    statement FILTER-CUSTOMERS {
        rule allow-customers {
            when {
                prefix @customers { le 26; }
                next-hop [ @transit ];
            }
            action accept;
        }
        default deny;
    }
}
```

Ze expands every member of the group, in both address families, and checks each
one against the `ge` and `le` of that key. One member that cannot satisfy them,
such as a `/48` with `le 26`, refuses the whole configuration, even when no
chain uses the statement.

- These conditions, and `prefix-list` entries, read only groups written with
  `cidr`. A group filled from `url`, `dns` or `country` is refused at commit
  and by `ze config validate`. Firewall terms can use those groups
  ([Firewall](firewall)).
- A prefix with host bits set, such as `198.51.100.7/24`, is refused. The error
  gives the prefix to write.
- A group that holds `cidr [ none ]` keeps the condition false, so the rule never
  widens. A list that names only empty groups is refused.

The role plugin inserts `bgp-role:upstream-asn` where the declared role needs
the upstream check. You do not need a `reject-asn` match for this check.
The check compares provider ASNs from the config and any `role transit-asns`
set. Unlike the required OTC members, this member can be disabled.
See [BGP Role](configuration-bgp-role).

This hides every route tagged 4242, sets administrative distance 90 on routes tagged 100, and keeps the others:

```text
policy {
    statement RIB-IMPORT {
        rule drop-4242 {
            when { tag [ 4242 ]; }
            action deny;
        }
        rule prefer-100 {
            when { tag [ 100 ]; }
            set { distance 90; }
            action accept;
        }
        default continue;
    }
}
rib {
    filter {
        import {
            filters [ RIB-IMPORT ];
            final accept;
        }
    }
}
```

### The fields each attachment carries

Ze checks each instance against the fields it reads and sets. A route carries
only what its source knows, so a filter reading a field the source never sets
is refused rather than matching nothing.

| Attachment | Routes carry | A filter may set |
|------------|--------------|------------------|
| `connected filter import` | prefix, family, protocol, interface | distance, tag |
| `static filter import` | prefix, family, protocol, next-hop, interface, metric, tag | distance, tag |
| `ospf filter import` | prefix, family, protocol, next-hop, interface, metric, tag, route-type | distance, tag |
| `isis filter import` | prefix, family, protocol, next-hop, interface, metric, level | distance, tag |
| `rib filter import` | prefix, family, protocol, next-hop, interface, metric, tag, level, route-type | distance, tag |
| `isis filter export` | prefix, family, protocol, next-hop, metric, tag | metric |
| `ospf filter export` | prefix, family, protocol, next-hop, metric, tag | tag, metric, metric-type |
| `redistribute destination D import S` | prefix, family, protocol, next-hop, metric, tag | tag, metric |
| `bgp filter import`, `bgp filter export` (bgp, group and peer) | prefix, withdrawn, family, protocol, next-hop, origin-as, community, large-community, extended-community, as-path, local-preference, origin, aigp, med, atomic-aggregate, aggregator, originator-id, cluster-list | as-path, local-preference, community, large-community, extended-community, med, origin, next-hop, aigp |

BGP names a route's metric `med` and carries no `metric` field, so each fact
has one name. A `statement` rule with a `metric` condition is refused on a BGP
chain, and the refusal names `med` as the BGP field; the same statement still
loads at every other attachment that carries `metric`.

IS-IS routes carry no tag, because Ze does not implement the IS-IS
administrative tag (RFC 5130). A static route carries a tag only when its `tag`
leaf is set, and `tag 0` is a real tag. An OSPF external route carries the tag
of its LSA. A redistributed route always carries a tag, 0 when its source set
none, so `tag [ 0 ]` on a redistribute import selects the untagged routes.

## Where you attach a chain

Five config roots carry `filter { import { ... } }`:

| Root | Chain | Routes it judges |
|------|-------|------------------|
| `isis` | source | Routes IS-IS installs |
| `ospf` | source | Routes OSPF installs |
| `static` | source | Static routes |
| `connected` | source | Connected routes |
| `rib` | central | Routes from every source, BGP included |

A route meets its source's chain first, then the `rib` chain. A route is
selected only when both accept it.

Three more chains judge the routes one protocol hands another, never the
routes the Loc-RIB selects:

| Config | Chain | Routes it judges |
|--------|-------|------------------|
| `redistribute { destination <protocol> { import <source> { ... } } }` | redistribute import | Each route a source offers that destination |
| `isis filter export` | IS-IS export | Each redistributed route before it enters the LSP |
| `ospf filter export` | OSPF export | Each redistributed route before its AS-external LSA is originated |

A redistributed route meets the redistribute import chain first, then the
destination's export chain, and a `set metric` or `set tag` in the export chain
replaces the one the import chain set. [Route Filters and
Redistribution](bgp-redistribute) covers both.

Every one of these chains, and the five above, judges the same typed route, so
each attachment registers with `MustRegisterRouteAttachment`, naming the fields
its routes carry and the fields a filter there may set ("The fields each
attachment carries", above).

### Members a plugin inserts for you

A BGP peer's `import` and `export` lists can hold members you did not write.
A plugin declares an insertion: a filter it serves, a direction, a priority and
one condition on the peer's config. When the peer's resolved config (`bgp`,
then its group, then the peer) meets the condition, config load places the
member ahead of your own members, in ascending priority. A peer whose config
does not meet it carries no member, and the plugin is never called for its
routes. An inserted member leaves the list's end disposition yours: a list
holding only inserted members is still unconfigured for RFC 8212, so an eBGP
peer with no `final` of your own still rejects at the end.

A plugin compiled into Ze conditions an insertion only on config its own YANG
module adds, so the member appears exactly where you configured that plugin.
Naming an inserted member yourself places it where you wrote it, or switches it
off with `inactive:`, unless the plugin marked it required: a required member
named in a chain is refused at load with the reason the plugin declared.
`bgp-role:otc-ingress` and `bgp-role:otc-egress`, which `bgp-role` inserts
where `role import` is set, are required, because RFC 9234 Section 5 forbids
the operator to modify those procedures (`docs/guide/bgp-role.md`).
`bgp-filter-community:blackhole-agreement`, which `bgp-filter-community`
inserts on export to every eBGP session that is not a route-server client, is
required too: RFC 7999 Section 3.1 says the BLACKHOLE community "MUST be agreed
upon by the two networks before advertising it" (`docs/guide/bgp-policy.md`).
The community settings themselves (`filter ingress community`, `filter egress
community`, `relation-tag`) run only where you name their member, as any
other member: `bgp-filter-community:ingress` and `bgp-filter-community:relation`
in `import`, `bgp-filter-community:egress` in `export`. A peer whose settings
no member of its chain (bgp, group or peer level) runs is refused at load with
the line to add; a deactivated member counts as absent. Because inserted
members come first, a procedure such as `bgp-gr:llgr-ingress` judges the
route as the peer sent it, before your community strip or tag changes it.

| Member | Direction and position | Condition | Can deactivate? |
|--------|------------------------|-----------|-----------------|
| `bgp-role:otc-ingress` | import head | `role { import }` configured on peer | No (required, RFC 9234 Section 5) |
| `bgp-role:otc-egress` | export head | `role { import }` configured on peer | No (required, RFC 9234 Section 5) |
| `bgp-role:upstream-asn` | import / export head | declared role needs upstream check | Yes (`inactive:`) |
| `bgp-gr:llgr-ingress` | import head | `graceful-restart { long-lived { ... } }` configured on peer | No (required, RFC 9494 Section 4.3) |
| `bgp-gr:llgr-egress` | export head | any peer configures `graceful-restart { long-lived { ... } }` | No (required, RFC 9494 Section 4.3) |
| `bgp-filter-community:blackhole-agreement` | export head | eBGP peer that is not a route-server client | No (required, RFC 7999 Section 3.1) |
| `next-hop:auto` | export tail | export chain lacks an unconditional `next-hop:self`, `next-hop:unchanged`, or `next-hop:auto` | No (`inactive:next-hop:auto` is refused; write `next-hop:unchanged` instead) |

## How a chain decides

A chain is an ordered `filters` list and a mandatory `final`. Each filter in a chain returns one of three verdicts:

- `Accept` (a statement rule's `action accept` or `default accept`): applies accumulated edits and accepts the route immediately across the chain, bypassing remaining filters and `final`.
- `Deny` (a statement rule's `action deny`, `default deny`, or a rejecting filter): stops the chain immediately and rejects the route.
- `Continue` (a statement rule's `action continue`, `default continue`, or a passing non-terminal filter): applies accumulated edits to the route view the next filter reads and advances to the next member in `filters [ ... ]`.

After the last filter continues, `final` decides (`final accept` accepts with the accumulated edits; `final deny` rejects).

This example installs `10.0.0.0/24` from IS-IS and hides `10.1.0.0/24` using a pure-data `prefix-list` and a `statement` with `final deny`:

```text
policy {
    prefix-list ISIS-IN {
        entry allowed { prefix 10.0.0.0/24; }
    }
    statement ISIS-IN-PREFIXES {
        rule allow-listed {
            when { prefix-list ISIS-IN; }
            action accept;
        }
        default continue;
    }
}
isis {
    filter {
        import {
            filters [ ISIS-IN-PREFIXES ];
            final deny;
        }
    }
}
```

`10.0.0.0/24` matches `ISIS-IN`, so `allow-listed` takes `action accept` and installs the route immediately (bypassing `final deny`). `10.1.0.0/24` misses `allow-listed`, walks into `default continue`, and hits `final deny`. For a single prefix or range, write `when { prefix 10.0.0.0/24; }` directly inside the rule with no `prefix-list` wrapper.

## What a rejected route becomes

**The protocol's own database is never filtered.** The chain judges the route
as it enters the Loc-RIB. IS-IS keeps the prefix in its LSDB and floods it to
its neighbors, and OSPF keeps its LSDB the same way.

**A rejected route stays in the Loc-RIB as a hidden path.** A hidden path is
never selected, so it is not the best path and it does not reach the FIB. When
every path for a prefix is hidden, the prefix has no best path and Ze removes
its FIB entry.

**A reload re-judges every stored path.** When you commit a changed chain, Ze
judges each path again from the values its protocol offered, hidden paths
included. Relax the filter and the hidden path is installed, with no IS-IS or
OSPF event and no SPF run. Tighten it and the path is withdrawn.

## Seeing the hidden paths

`show rib` lists every path each protocol offered in the main route table,
hidden ones included, one row for each path. `show rib | best` keeps only the
selected rows, and `show rib | hidden` keeps only the hidden ones. Type a prefix
after `show rib` to see that prefix alone:

```
show rib 192.0.2.0/24 | hidden
```

`show rib | limit table-id <number>` lists another route table, and
`other-tables-total` in the answer counts the other tables that hold a route.

Each row carries its `protocol`, `next-hop`, `interface`, `distance`, `metric`
and the OSPF `route-type`, and under `attributes` the instance, tag and IS-IS
level its protocol states. `selected` marks the rows the Loc-RIB chose. A hidden
row has `hidden` true and `hidden-reason` naming the attachment whose chain hid
it, such as `isis import` or `rib import`. Under `attributes`, `hidden-by` is
`source` (its own protocol's chain) or `central` (the `rib` chain). The chain
shown is the one whose verdict the Loc-RIB acted on, not a fresh evaluation, so
a reload in flight cannot make the answer disagree with what was installed. The
answer is structured, so `| json`, `| table` and `| where` apply.

## When an IGP filter blackholes transit traffic

Filtering an IS-IS or OSPF prefix locally does not stop the IGP from flooding
it, so the routers around you keep sending its traffic here. When the hidden
prefix is the route a selected next hop resolves through, this router resolves
that next hop through a shorter prefix, or not at all, and the traffic is
blackholed or loops. `show doctor` warns with
`doctor-policy-igp-import-hides-nexthop` when a hidden IS-IS or OSPF path is
longer than the cover a selected route's next hop resolves through now. The
warning names the chain, the hidden prefix, the next hop and the route, and
points at `show rib <prefix>`. Let the chain accept that
prefix, or stop originating it in the IGP. The check reads the running
daemon's Loc-RIB, so `ze doctor` before a start does not report it.

## Metrics

| Metric | Labels | Counts |
|--------|--------|--------|
| `ze_rib_policy_hidden_paths` | `source` | Paths of that source the Loc-RIB holds hidden now |
| `ze_rib_policy_rejected_total` | `source`, `chain` (`source` or `central`) | Rejections. Every route a protocol offers that a chain rejects counts once. A reload counts a stored path again only when its verdict changes, so recommitting the same chain adds nothing |

## Decision lines on a BGP chain

A `statement` on a BGP peer chain writes, for each UPDATE it judges, the line its
condition's filter writes, on the same logger and at the same level. Turn a
logger on with its `ze.log.<subsystem>` variable, for example
`ze.log.bgp.filter.prefix=info`. `show policy test` writes none of them,
because it refuses no route.

| Condition | Logger | Line |
|-----------|--------|------|
| `prefix-list` | `bgp.filter.prefix` | Info `prefix-list accept`, `reject` or `modify`, with `filter=<list>`, `peer`, `nlri` (the judged prefixes), and `accepted` and `rejected` counts for a modify |
| `as-path` | `bgp.filter.aspath` | Info `as-path-list accept`, `reject` or `modify`, with `filter=<list>`, `peer`, `as-path` |
| `as-path-length` | `bgp.filter.aspath-length` | Info `as-path-length reject` only, with `filter=<instance>`, `peer`, `length`, `max`, `min` (-1 for a bound not set) |
| `community-match` | `bgp.filter.community.match` | Info `community-match accept`, `reject` or `modify`, with `filter=<list>`, `peer` |
| `reject-asn` | `bgp.filter.path.asn` | Info `reject-asn reject` with `filter=<list>`, `direction`, `peer`, then `asn` and `position` (and `index` for nth), or `pattern`, then `as-path`; Debug `reject-asn accept` with `as-path` |

A statement writes one line per UPDATE however the chain judges it (and withdrawals pass through unjudged: no line counts or lists them, and no statement drops them). An inline `when { prefix <cidr> { ... } }` condition writes no line: only a named list writes its list's line.

## What Ze refuses

Ze checks every chain when it verifies the config. These are refused, and the
message names the chain and the fix:

| Refused | Why |
|---------|-----|
| An `import` with no `final` | Every import chain needs `final accept` or `final deny`, even with no filters |
| A `<plugin>:<filter>` reference | The Loc-RIB gate runs in the engine and never calls a plugin process. Name an instance from the `policy` root instead |
| A name that is not a filter instance | The name must be an entry of a filter type list under `policy` (`statement` or `family-filter` on Loc-RIB/IGP/redistribute chains; pure-data `prefix-list`, `as-path-list`, and `community-match` are referenced inside `statement` `when` blocks rather than placed directly in `filters [ ... ]`) |
| A filter that reads a field the routes do not carry | For example, a community match on IS-IS routes |
| A filter type with no Loc-RIB route evaluator | The message lists the filter types that have one |
| A `family-filter` with `action tear-down` | A Loc-RIB route has no session to close |
| A `statement` rule on a BGP peer chain that reads or sets a non-BGP field | A `statement` runs at a BGP chain over BGP-carried conditions (`prefix`, `prefix-list`, `community`, `large-community`, `extended-community`, `community-match`, `as-path`, `as-path-list`, `as-path-length`, `reject-asn`, `rpki-validation-state`, `next-hop`, `family`, `protocol`) and BGP-settable fields; one that reads `tag`, `metric`, or `level` or sets `distance`, `tag`, `metric`, or `metric-type` is refused naming the field |

Tab on `filters` offers the filter references this chain accepts, and only
those: every entry of a filter type list under `policy` whose fields fit the
attachment (so `isis filter import filters [ ` offers a `statement` reading
prefixes and not one reading `community-match`), plus built-in export references (`next-hop:self`,
`next-hop:unchanged`, and `next-hop:auto` on BGP export only; BGP import refuses
them at commit) and the compiled-in plugins a BGP chain can name alone. A `policy route` entry or pure-data match list is
never offered. Commit asks the same question of every name, member by member,
with the refusals in the table above, so a name the editor did not offer still
commits when the attachment accepts it: a qualified `statement:NAME`, or an
external plugin's `<plugin>:<filter>` on a BGP chain. A redistribute import chain is
checked the same way, through the path its plugin registers
(`policy.MustRegisterRouteChainPath`).

## See also

- [Policies](policies) for BGP import and export chains and the filter plugins.
- [Route filters](redistribution) for the BGP filter chain mechanics.
- [bgp-redistribute](bgp-redistribute) for moving routes between protocols.
- [BGP role](configuration-bgp-role) for the members a role inserts.
- [Policy routing](policy-routing) for the `policy route` list that shares the root.

> Adapted from [main/docs/guide/route-policy.md](https://github.com/ze-software/ze/blob/main/docs/guide/route-policy.md).
