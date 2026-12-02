> **Pre-Alpha.** This page describes behavior that may change.

Ze does not have a built-in filter language in the style of BIRD's filter DSL or FRR's route-map. Policy is a composition of plugins, assembled by referencing named filters in a peer's `filter { import/export }` block and (for filters that need tuning) defining their instances under the top-level `policy { }` root. This is a deliberate design choice: plugins can be written in Go or in any external language, and the engine stays out of the policy business.

This page covers what the current policy surface looks like, how the chain is built, and what the shipping plugins provide. The filter API itself, including `filter` block syntax, default-filter auto-population, and the `inactive:` / `deactivate` mechanism, is documented under [route filters](redistribution); this page is for operators picking policy, not authors writing it.

## Loop detection is on by default

Ze always runs loop detection on ingress. Without any config, you get:

- Local ASN in AS_PATH (AS_SEQUENCE or AS_SET), per RFC 4271 Section 9.
- Local Router ID as `ORIGINATOR_ID` on iBGP sessions, per RFC 4456 Section 8.
- Local Router ID in `CLUSTER_LIST` on iBGP sessions, per RFC 4456 Section 8.

An UPDATE that fails a loop check is dropped before RIB dispatch. No NOTIFICATION is sent and the session stays up; this is not a synthesized withdrawal.

To tune the check (`allow-own-as` count, custom `cluster-id`), define a `loop-detection` filter instance under the top-level `policy` root:

```text
policy {
    loop-detection no-self-as { allow-own-as 0; }
}
```

The instance name is then auto-populated at the front of every peer's import chain. To suppress loop detection on a specific peer, use `inactive:<name>` or `deactivate` in the CLI editor. See [route filters](redistribution#the-default-chain) for the mechanics.

Plain, `loop-detection:<name>`, and canonical `loop:<name>` references bind the
same instance. The canonical reference stays in the policy, but its check runs
once at the in-process protocol stage, never as a second external filter RPC.
An automatically inserted reference leaves the operator policy's final absent.
It therefore does not permit EBGP route exchange: RFC 8212 Section 3 requires an
explicit policy in each direction. An absent IBGP direction still accepts.
Active named internal refs on export are refused, not silently accepted.
The refusal names the layer where the reference was written and prints its exact
editor deactivation command, preserving the written alias and quoting. Run its
`top`, `deactivate`, and `commit now` commands in the configuration editor, or
remove the reference at that original location. Correct an inherited global or
group reference there, not at the affected peer. Deactivation preserves the
member as a no-check decision without changing other filters or the final.

The `show policy test` command covers the external-policy stage only. It marks
an active named in-process check `not-evaluated` in the trace, so an accepting
overall action is not proof that the loop check would accept. A single-filter
override selecting an in-process check is refused; test it on the live peer
session instead.

Raw injection is not an export-policy bypass. Both full-packet and UPDATE-body
forms of `send bgp <peer> raw` suppress announcements without an EBGP export
policy; absent IBGP policy still accepts. A rejecting final preserves raw
explicit withdrawals and EOR and keeps only the withdrawals of a mixed UPDATE.
Complete non-UPDATE control packets remain available. Opaque diagnostics,
including a control packet followed by an UPDATE, require an accepting export
final. With acceptance, raw AS_SET testing and opaque flush-then-retire behavior
remain unchanged.

## The Role plugin enforces RFC 9234

When the `bgp-role` plugin is loaded and a peer has a `role { import <role> }` declaration, RFC 9234 role filtering runs on both ingress and egress. On receipt, routes from an invalid role direction are marked as leaks based on the OTC attribute. On send, OTC is stamped with the local ASN for peers whose role is customer, route-server-client, or peer (but not provider or route-server).

Role enforcement lives in the role plugin, not as an entry in the filter chain. See [BGP Role](configuration-bgp-role) for the reference.

## Community filtering with `bgp-filter-community`

`bgp-filter-community` is a user filter for tagging, stripping, and matching communities (standard, large, extended). A typical use:

```text
bgp {
    peer customer {
        connection { remote { ip 10.0.0.1; } }
        session {
            asn { remote 65001; }
            family { ipv4/unicast { prefix { maximum 1000000; } } }
        }
        filter {
            import { filters [ community:scrub ]; final accept; }
            export { filters [ community:mark-customer ]; final accept; }
        }
    }
}
```

The exact named filters (`community:scrub`, `community:mark-customer`, and so on) come from the plugin's own config, which you author to match your community policy. The in-tree plugin ships with a small set of examples, and the [plugin reference](plugins) has the full list.

If you only need to stop Ze from sending standard, large, or extended communities to a specific peer, use the [`session/community/send`](peers#community-filtering) leaf instead of a filter. That is a session-level knob, not a filter.

## Policy plugins under the top-level `policy { }` root

Every filter instance is defined once under the top-level `policy { }` root, which BGP shares with the Loc-RIB import chains of IS-IS, OSPF, static and connected routes, with `redistribute` rules, and with policy routing's `policy route` list. One name belongs to one filter type only. A list such as `route` that is not marked as a filter type cannot be named in a chain. The protocol-neutral `match` filter type lives there too; see [Route policy](route-policy) for its conditions and the non-BGP attachments.

Beyond loop detection, several filter and modifier plugins define their instances under the top-level `policy { }` root and are then referenced by name in a peer's filter chain. Each plugin registers a filter type; you create named instances of that type.

| Plugin | Filter type | Policy block | Decision |
|---|---|---|---|
| `bgp-filter-modify` | `modify` | `modify <name> { match/set/increment/decrement/del }` | Modify (set/inc/dec attributes, community add/remove, MED removal). A definition with a `match` block modifies only the routes that meet the condition and passes the rest through unchanged. See [route attribute modifier](bgp-route-modify). |
| `bgp-filter-remove-private-as` | `remove-private-as` | `remove-private-as <name> { replace-with peer-as; }` | Modify (omit `replace-with` to strip RFC 6996 private ASNs from AS_PATH; `peer-as` replaces them with the peer AS). |
| `bgp-filter-aspath-length` | `as-path-length` | `as-path-length <name> { max N; min N }` | Accept or reject based on AS_PATH hop count. |
| `bgp-filter-community-match` | `community-match` | `community-match <name> { entry <community> { type standard\|large\|extended; action accept\|reject } }` | Accept or reject on first matching entry; implicit reject if none match. |

A small example combining a match filter with a modifier:

```text
policy {
    as-path-length too-long { max 50; }
    remove-private-as scrub { }
    modify set-pref { set { local-preference 150; } }
}

bgp {
    peer upstream {
        filter {
            import { filters [ too-long set-pref ]; final accept; }
            export { filters [ scrub ]; final accept; }
        }
    }
}
```

For `community-match`, entry order is significant: the first entry whose community is present in the route decides the outcome, and a route matching no entry is rejected (implicit deny). Entries are evaluated in the order written, and a list of two or more entries is refused at commit if that order cannot be delivered to the filter, rather than evaluated in a different order. The `type` leaf selects which attribute is checked (standard, large, or extended) and defaults to `standard`; the `action` leaf defaults to `accept`.

### Conditioning a modifier without dropping the rest

A chain is a pipe in which a reject drops the route, so a `community-match` placed before a modifier expresses one thing: modify these and discard everything else. When the routes the modifier does not touch must keep flowing, put the condition on the modifier itself:

```text
policy {
    modify blackhole-to-discard {
        match { community [ blackhole ]; }
        set   { next-hop 192.0.2.1; }
    }
}

bgp {
    peer customer {
        filter {
            import { filters [ blackhole-to-discard ]; final accept; }
        }
    }
}
```

A route carrying the community gets the rewrite. Every other route from that peer leaves the filter unchanged and keeps going down the chain. `65535:666` and `blackhole` select the same community. See [route attribute modifier](bgp-route-modify#match-block-condition).

### Referencing filters by name

A chain entry can reference a policy instance in three forms:

- **Plain name**: `[ scrub ]`. Plain names (no colon) are validated against the policy registry at commit time, so a typo is rejected up front.
- **Type form**: `[ remove-private-as:scrub ]`.
- **Plugin form**: `[ bgp-filter-remove-private-as:scrub ]`.

### Dry-running a policy with `show policy test`

`show policy test` runs a peer's configured filter chain (or a single named filter) against a hex-encoded BGP UPDATE without forwarding the route, touching the RIB, populating cache, or mutating peer state:

```text
show policy test peer upstream import update <HEX>
show policy test peer upstream export update <HEX>
show policy test peer upstream export route-kind local update <HEX>
show policy test peer upstream export filter scrub update <HEX>
```

`<HEX>` is a full BGP UPDATE message including the 19-byte header (the `0x` prefix is optional). The peer selector comes first, then the direction, then optional `route-kind learned|local` (export only, defaults to `learned`, refused on import), then optional `filter <NAME>`, then `update <HEX>`. Add `source-asn4 false` to test with an ASN2 encoding context (default ASN4), which makes AS4_PATH (RFC 6793) the active path carrier.

Output is structured JSON with `direction`, `peer`, `action` (accept/reject/modify/undetermined), `trace` (per-filter decisions), `text-before`, `text-after`, `changed-attrs`, and `wire-changes` (wire-level ops such as `AS4_PATH suppressed` that the flat filter text cannot express).

For an unresolved remote AS, `reason` tells you to wait for the session to
establish and repeat `show policy test`. No filters execute, even with a
single-filter override. Trace and text are empty, and no wire changes are
returned. Known sessions omit `reason` and use the same final as live policy:
an absent EBGP direction rejects (`final-source: rfc8212`), an absent IBGP
export policy rejects a simulated `learned` route (`final-source:
learned-export-policy`) while accepting a simulated `local` route, and an
absent IBGP import direction accepts.

## Next-hop policy

All BGP egress next-hop rewriting lives in the export filter chain (`session { next-hop }` is removed). Two authoring forms control next-hop selection:

1. **Built-in peer-wide export references** (`next-hop:self`, `next-hop:unchanged`, `next-hop:auto`) written directly in an export `filters` list:

```text
bgp {
    router-id 192.0.2.1;
    session {
        asn {
            local 65000;
        }
    }
    peer ibgp-peer {
        connection {
            remote {
                ip 198.51.100.2;
            }
        }
        session {
            asn {
                remote 65000;
            }
            family {
                ipv4/unicast {
                    prefix {
                        maximum 1000000;
                    }
                }
            }
        }
        filter {
            export {
                filters [ next-hop:self ];
                final accept;
            }
        }
    }
    peer ebgp-third-party {
        connection {
            remote {
                ip 203.0.113.2;
            }
        }
        session {
            asn {
                remote 65002;
            }
            family {
                ipv4/unicast {
                    prefix {
                        maximum 1000000;
                    }
                }
            }
        }
        filter {
            export {
                filters [ next-hop:unchanged ];
                final accept;
            }
        }
    }
}
```

2. **Conditional or explicit `policy { modify }` rules**, where `set { next-hop }` accepts `self`, `unchanged`, `auto`, an IPv4 address, or a global IPv6 address:

```text
policy {
    modify rtbh-v4 {
        match {
            community [ 65000:666 ];
        }
        set {
            next-hop 192.0.2.66;
        }
    }
}
```

Key rules:

- **Auto-appended `next-hop:auto`:** Ze appends `next-hop:auto` at the tail of every export chain unless an unconditional `next-hop:self`, `next-hop:unchanged`, or `next-hop:auto` is already present. On ordinary eBGP it rewrites to the local session address (RFC 4271 Section 5.1.3). On iBGP and route-server clients it preserves the received next hop. Deactivating it with `inactive:next-hop:auto` is refused at config load. Use `next-hop:unchanged` to keep third-party next hops on eBGP.
- **Import vs. export scope:** Explicit IPv4 and global IPv6 addresses work on both import and export chains. The modes `self`, `unchanged`, and `auto` (as built-in `next-hop:*` references or inside `policy { modify }`) are export-only and refused on import chains at config load.
- **BGP-LS and BGP-LS VPN next hops:** BGP-LS (SAFI 71) carries native 4-octet, 16-octet, or 32-octet next hops, and BGP-LS VPN (SAFI 72) carries 12-octet, 24-octet, or 48-octet next hops with per-address zero Route Distinguishers (RFC 9552 Section 5.5).

## Import `as-path-prepend` guards

Attaching an active import `policy { modify }` carrying `set { as-path-prepend }` is refused fail-closed at config load in two cases:

- On any peer or dynamic group with effective `session { rs-client true; }` (RFC 7947 Section 2.2.2.1), because an import prepend alters AS_PATH before transparent route-server forwarding.
- On any peer or group declaring `session { asn { local-options [ no-prepend ]; } }`, because `no-prepend` and import `as-path-prepend` contradict each other.

Export-chain `as-path-prepend` and deactivated (`inactive:`) import references remain allowed.

## `ATOMIC_AGGREGATE` rewrite guard

When an UPDATE entering an import or export chain carries `ATOMIC_AGGREGATE` (RFC 4271 Section 5.1.6), any modified result that still announces routes must retain `ATOMIC_AGGREGATE` and only original native route keys (including received ADD-PATH identifiers). Attribute edits, reordering, and route removal remain allowed. Removing the `ATOMIC_AGGREGATE` marker or synthesizing new marked destinations is refused on both import and export. A refusal withdraws the affected original source routes and raises `doctor-bgp-atomic-aggregate-policy` in `ze show doctor` and `ze show errors`.

## Rejecting a path by the ASNs it carries: `reject-asn`

The `bgp-filter-path-asn` plugin rejects a route when a named ASN appears at a named position of its AS_PATH. A `reject-asn` list is an unordered reject set: any keyword that matches rejects the route.

```text
policy {
    reject-asn NO-TRANSIT {
        indirect [ 174 3356 ];      # transit or origin, never the sending peer
        nth 2 { asn [ 64500 ]; }    # second collapsed position from us
    }
}

bgp {
    peer customer-a {
        filter {
            import { filters [ NO-TRANSIT ]; final accept; }
        }
    }
}
```

| Keyword | Where the ASN must sit to reject |
|---|---|
| `direct` | In the leading run of tokens equal to the sending peer's ASN. |
| `transit` | Neither in the sender's leading run nor at the origin. |
| `origin` | The last ASN of the path, the one that announced the route. |
| `indirect` | `transit` or `origin`. |
| `anywhere` | Any position. |
| `nth <n> { asn [ ... ]; }` | Position `n`, counted from us, with a run of identical ASNs (a prepend) counting once. |
| `regex` | A pattern matched against the flat path, with no position. |

A chain reaches the list as the bare name, as `reject-asn:NAME`, or as `bgp-filter-path-asn:NAME`. A chain naming a list Ze does not hold rejects every route of that peer. ASNs accept any RFC 5396 notation. `show bgp reject-asn` lists each list, its ASNs, and how many peers use it on import and export, and `show bgp reject-asn known transit-free` prints the curated set of well-known transit-free networks (BCP 194) as a config block to paste.

## Prefix list and AS-path regex matching

Prefix list matching with `ge`/`le` modifiers ([`bgp-filter-prefix`](bgp-filter-prefix)) and AS-path regular expression matching ([`bgp-filter-aspath`](bgp-filter-aspath)) are both implemented as named, ordered filter lists under the top-level `policy { }` root, the same shape as `community-match` above. Each `entry` is evaluated in the order the operator wrote it, first match wins, and a list of two or more entries is refused at commit if that order cannot be delivered to the filter rather than evaluated in the wrong order.

## The shape of a policy chain

Every filter chain has the same shape:

1. Default filters (auto-populated from `loop-detection` entries under the top-level `policy` root).
2. User filters from the `bgp { filter { } }` block.
3. User filters from the `group { filter { } }` block.
4. User filters from the `peer { filter { } }` block.

The chains are cumulative. A peer inherits the BGP-level chain plus its group's chain plus its own. Each filter in the chain sees the previous filter's output, and each one can accept, reject, or modify. A reject short-circuits the chain.

Neither `accept` nor `modify` grants final acceptance. Each configured direction block lists its instances under `filters` and states `final accept;` or `final reject;`, even when it names no filter, and that decision applies after the chain completes. The most specific configured direction supplies the effective final decision; an absent direction inherits its parent's policy. With no configured policy at any level, operator policy stays absent: EBGP rejects at exhaustion (RFC 8212 Section 3), while IBGP accepts. Automatic and inactive references do not supply a policy.

```text
bgp {
    peer upstream {
        filter {
            import { filters [ rpki:validate too-long ]; final accept; }
            export { final reject; }
        }
    }
}
```

To insert a filter at a specific position in the chain rather than appending, use `insert` in the CLI editor:

```text
insert filter import filters reject-bogons before rpki:validate
```

A filter that modifies an attribute writes into a `ModAccumulator`, which is lazy: if no modification happens, no copy of the wire bytes is allocated. This is the engine's copy-on-need story, described in [architecture](architecture).

## Ingress vs egress, when it matters

Ingress filters run on routes as they come in from a peer. They can mark metadata on the cached entry (which shows up in best-path selection and in later filters) and they can reject routes before they enter the RIB.

Egress filters run per destination peer, per route, as the route is being forwarded. They are the right place to modify per-peer attributes (prepending AS path for a specific peer, adding a customer community, rewriting next-hop).

Because the destination peer is different on every egress, the same underlying cached UPDATE can produce different wire bytes on the way out to different peers. Ze only materialises those different bytes when a filter actually changes something. A destination peer with no egress-modifying filters gets the cached bytes unchanged when source and destination share an encoding context.

### Rules a policy cannot override

Five RFC 4271 rules are asked after the export chain has run, so a filter cannot grant what the RFC refuses:

- LOCAL_PREF is removed from every UPDATE toward an external peer (Section 5.1.5). A filter that sets it does not win.
- A MULTI_EXIT_DISC that arrived from one neighboring AS is removed before the route reaches another (Section 5.1.4). A metric a filter sets is kept, because that is Ze originating one rather than relaying somebody else's.
- Post-selection MULTI_EXIT_DISC is preserved on iBGP readvertisement (Section 9.1.2.2). Because Ze compares MED across same-neighbor-AS iBGP and eBGP candidates, Ze restores the selected MED on internal readvertisement if a raw export replacement omitted it, while standing aside for an explicit egress MED set and never synthesizing MED when the selected route carried none.
- A route whose final next hop is the destination peer's own address is withheld from that peer rather than rewritten (Section 5.1.3).
- An UPDATE that advertises no reachable NLRI keeps no attribute a filter would have created on it (Sections 4.3 and 6.3). A prepend, a community tag or a next-hop rewrite is held back on a withdrawal.

The full table is on the [bgp page](bgp#attribute-rules-on-egress).

**When a modification cannot be applied, the route is suppressed for that destination.** An oversize or malformed rewrite used to forward the route unmodified, which leaks exactly what the policy exists to strip. Every failure increments `ze_bgp_update_modify_failed_total` with a `reason` label. Treat any increment as a policy that did not take effect.

## What to use today

The honest picture of what the shipping policy surface covers.

**What works well today.** Loop detection (`loop-detection` filter type), RFC 9234 role enforcement (role plugin), RPKI origin validation (`bgp-rpki`), community tagging and stripping (`bgp-filter-community`), route attribute modification including set/increment/decrement, community add/remove, community-conditioned modification and MULTI_EXIT_DISC removal (`bgp-filter-modify`, see [route attribute modifier](bgp-route-modify)), export-chain next-hop policy (`next-hop:auto`, `next-hop:self`, `next-hop:unchanged`, and `policy { modify }`), private-AS removal (`bgp-filter-remove-private-as`), AS-path length filtering (`bgp-filter-aspath-length`), prefix-list filtering with `ge`/`le` (`bgp-filter-prefix`), AS-path regex filtering (`bgp-filter-aspath`), community matching (`bgp-filter-community-match`), `show policy test` dry-run, session-level AS override / community-send control / default-originate (under [`session`](peers#session-policy)), iBGP route reflection (`route-reflector-client` and `cluster-id`), and custom policy through external plugins.

**What does not.** A named-policy DSL in the style of a route-map or a filter language. If that is load-bearing for your deployment, Ze is the wrong answer today.

## See also

- [Route filters](redistribution) for the filter chain configuration syntax.
- [Peers: session policy](peers#session-policy) for session-level route reflection, AS override, and community filtering.
- [BGP Role](configuration-bgp-role) for RFC 9234.
- [RPKI](rpki) for origin validation.
- [Architecture](architecture) for the egress copy-on-need story.

> Adapted from [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md) and [main/docs/guide/redistribution.md](https://github.com/ze-software/ze/blob/main/docs/guide/redistribution.md).
