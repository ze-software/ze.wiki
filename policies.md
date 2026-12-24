> **Pre-Alpha.** This page describes behavior that may change.

Ze combines composable in-process `policy { statement }` blocks with plugin filters, assembled by referencing named filters in a peer's `filter { import/export }` block and defining named instances under the top-level `policy { }` root. Statement rules run in process with zero per-route allocation on single-outcome paths, while external or specialized plugins (IRR, community tagging, private-AS removal, custom external filters) attach through the same chain model. RPKI origin validation is not a chain member: it is configured under [`bgp { rpki { } }`](rpki) and runs beside the chain.

This page covers what the current policy surface looks like, how the chain is built, live export policy reload and route-refresh behavior, and what the shipping plugins provide. The filter chain mechanics, default-filter auto-population, and the `inactive:` / `deactivate` mechanism are documented under [route filters](redistribution); this page is for operators picking policy, not authors writing plugins.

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

`bgp-filter-community` tags and strips communities (standard, large, extended). A typical use:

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
        session {
            asn { remote 65001; }
            family { ipv4/unicast { prefix { maximum 1000000; } } }
        }
        filter {
            import { filters [ bgp-filter-community:ingress ]; final accept; }
            export { filters [ bgp-filter-community:egress ]; final accept; }
            ingress { community { tag   [ customer ]; } }
            egress  { community { strip [ internal ]; } }
        }
    }
}
```

The `ingress` and `egress` blocks hold the settings, and the chain names the member that runs them. The member names are fixed: `bgp-filter-community:ingress`, `:relation` and `:egress`. Ze refuses a peer whose settings no member runs. See [Community filters](community-filters).

If you only need to stop Ze from sending standard, large, or extended communities to a specific peer, use the [`session/community/send`](peers#community-filtering) leaf instead of a filter. That is a session-level knob, not a filter.

## Policy statements and filters under the top-level `policy { }` root

Every policy object is defined once under the top-level `policy { }` root, which BGP shares with the Loc-RIB import chains of IS-IS, OSPF, static and connected routes, with `redistribute` rules, and with policy routing's `policy route` list. One name belongs to one type only. A list such as `route` that is not marked as a filter type cannot be named in a chain.

Unified, in-process `policy { statement <name> { rule <name> { ... } } }` blocks replace the retired `policy { match }` and standalone `policy { modify }` constructs across BGP, Loc-RIB, IGP export, and `redistribute`. Each rule combines optional `when` conditions, optional `set`/`del`/`increment`/`decrement` edits, and a mandatory `action`:

| Action | Meaning |
|---|---|
| `accept` | Apply the rule's edits and accept immediately across the chain. On BGP export, trailing `next-hop:auto`, RFC 4271 Section 5 egress rules, RFC 1997 well-known community suppression, RFC 9494 `llgr-egress` final judges, RFC 7999 BLACKHOLE agreement checks, and RFC 8893 post-policy RPKI validation still run after acceptance. |
| `deny` | Drop the route immediately across the chain. |
| `next` | Apply the rule's edits (making them visible to later rules in the same statement) and step to the next rule, walking into `default` after the last rule. |
| `continue` | Apply the rule's edits, exit the statement past `default`, and advance to the next member in `filters [ ... ]`. |

A statement's optional `default` (`continue` when omitted, or `accept` / `deny`) applies when no rule matched or when the last rule used `action next`. `ze config validate` and `ze doctor` warn under `doctor-policy-next-into-default-deny` when a statement's last rule uses `action next` with `default deny`. Each direction block ends with `final accept;` or `final deny;`.

Match lists (`prefix-list`, `as-path-list`, `community-match`) are pure data with no per-entry `action`: reference them inside a `statement` rule's `when` block rather than placing them directly in `filters [ ... ]`. `prefix-list` entries are keyed by name and default to an exact prefix-length match when `ge` and `le` are omitted, and rules can also match prefixes inline with `when { prefix <cidr> { ge; le; } }`. See [Route policy](route-policy) for the full condition table and non-BGP attachments.

When a single packed BGP UPDATE carries prefixes that hit statement rules producing distinct attribute edits, Ze splits the accepted prefixes by attribute delta (`Sets.Equal`) into separate rewritten UPDATEs while keeping single-outcome evaluation zero-allocation and passing explicit withdrawals once without judging them.

Beyond `statement` and `loop-detection`, several plugins define named objects under `policy { }`:

| Plugin | Type | Policy block | Role |
|---|---|---|---|
| `policy` (built-in) | `statement` | `statement <name> { rule <name> { when { ... }; set/del/increment/decrement { ... }; action accept\|deny\|next\|continue; } default continue\|accept\|deny; }` | Composable in-process match and attribute editing across BGP, Loc-RIB, IGP export, and `redistribute`. |
| `bgp-filter-remove-private-as` | `remove-private-as` | `remove-private-as <name> { replace-with peer-as; }` | Modify (omit `replace-with` to strip RFC 6996 private ASNs from AS_PATH; `peer-as` replaces them with the peer AS). |
| `bgp-filter-prefix` | `prefix-list` | `prefix-list <name> { entry <id> { prefix <cidr>; ge N; le N; } }` | Pure-data prefix set referenced from `statement` `when { prefix-list <name>; }`. Exact match when `ge` and `le` are omitted. `prefix` also takes `@<address-group>`. |
| `bgp-filter-aspath` | `as-path-list` | `as-path-list <name> { entry "<regex>"; }` | Pure-data AS-path regex set referenced from `statement` `when { as-path <name>; }`. |
| `bgp-filter-aspath-length` | `as-path-length` | `as-path-length <name> { max N; min N; }` | AS_PATH hop-count range referenced from `statement` `when { as-path-length <name>; }`. |
| `bgp-filter-community-match` | `community-match` | `community-match <name> { entry <val> { type standard\|large\|extended; } }` | Pure-data community set referenced from `statement` `when { community-match <name>; }`. |

A small example combining pure-data lists, composable statement rules, and private-AS removal:

```text
policy {
    prefix-list customer-nets {
        entry net-a { prefix 198.51.100.0/22; le 24; }
    }
    as-path-length reasonable-len { max 50; }
    remove-private-as scrub { }
    statement customer-in {
        rule allow-and-prefer {
            when {
                prefix-list customer-nets;
                as-path-length reasonable-len;
            }
            set { local-preference 150; }
            action accept;
        }
        default deny;
    }
}

bgp {
    peer upstream {
        filter {
            import { filters [ customer-in ]; final deny; }
            export { filters [ scrub ]; final accept; }
        }
    }
}
```

### Address groups in a policy

`policy { address-group <name> { cidr [ ... ]; } }` names a set of prefixes once, and `@<name>` uses it. A `prefix-list` entry, `when { prefix @<name>; }`, `when { next-hop [ @<name> ]; }` and `blackhole { prefixes [ @<name> ]; }` all accept one:

```text
policy {
    address-group customers {
        cidr [ 203.0.113.0/24 198.51.100.0/24 ];
    }
    statement customers-only {
        rule allow {
            when { prefix @customers { le 26; } }
            action accept;
        }
        default deny;
    }
}
```

The `ge` and `le` bounds apply to every member, and one member that cannot satisfy them refuses the configuration. These places read only groups written with `cidr`: a group filled from `url`, `dns` or `country` is refused. A prefix with host bits set, such as `198.51.100.7/24`, is refused everywhere in a policy. See [Route policy](route-policy#address-groups-in-when-prefix-and-when-next-hop).

### Conditioning edits without dropping the rest

Use a `statement` rule with `action continue;` (or `action next;` when later rules in the same statement should also run). Routes that do not match fall into `default continue` and pass through unchanged:

```text
policy {
    statement blackhole-to-discard {
        rule rewrite-nh {
            when { community [ blackhole ]; }
            set  { next-hop 192.0.2.1; }
            action continue;
        }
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

A route carrying `blackhole` (`65535:666`) gets the rewrite, and every other route from that peer leaves the statement unchanged and continues down the chain. On export, the RFC 7999 Section 3.1 BLACKHOLE agreement gate runs over the final egress communities Ze will transmit, withholding policy-added or egress-tagged `65535:666` routes from unagreed bilateral eBGP neighbors while delivering them to agreed eBGP peers, iBGP peers, and route-server clients.

### Referencing filters by name

A chain entry can reference a policy instance in three forms:

- **Plain name**: `[ customer-in scrub ]`. Plain names (no colon) are validated against the policy registry at commit time, so a typo is rejected up front.
- **Type form**: `[ statement:customer-in remove-private-as:scrub ]`.
- **Plugin form**: `[ bgp-filter-remove-private-as:scrub ]`. The part before the colon is the plugin's own name, never the name of its `bus` endpoint.

A plugin compiled into Ze that declares a filter named `default` can also be named alone: `[ bgp-filter-irr ]`. A `policy` instance of the same name wins over it.

Ze refuses a wrong name of a compiled-in plugin at `ze config validate` and at commit, and prints the commands that replace the entry. A chain that names a filter of a plugin that is not running rejects every route.

### Inspecting and dry-running policy

`show policy list` lists configured policy objects. `show policy chain [import|export] | limit peer <selector>` shows a peer's effective chains and `final`.

`show policy test` runs a peer's configured filter chain (or a single named filter) against a hex-encoded BGP UPDATE without forwarding the route, touching the RIB, populating cache, or mutating peer state:

```text
show policy test import update <HEX> | limit peer upstream
show policy test export update <HEX> | limit peer upstream
show policy test export route-kind local update <HEX> | limit peer upstream
show policy test export filter scrub update <HEX> | limit peer upstream
```

`<HEX>` is a full BGP UPDATE message including the 19-byte header (the `0x` prefix is optional). Narrow the peer with `| limit peer <selector>`. The direction (`import` or `export`) is required, followed by optional `route-kind learned|local` (export only, defaults to `learned`, refused on import), optional `filter <NAME>`, and `update <HEX>`. Add `source-asn4 false` to test with an ASN2 encoding context (default ASN4), which makes AS4_PATH (RFC 6793) the active path carrier.

Output is structured JSON with `direction`, `peer`, `action` (accept/reject/modify/withdraw/undetermined), `trace` (per-filter and per-rule decisions, including split groups when prefixes in a packed UPDATE take different edits), `text-before`, `text-after`, `changed-attrs`, and `wire-changes` (wire-level ops such as `AS4_PATH suppressed` that the flat filter text cannot express).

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
            local {
                ip 198.51.100.1;
            }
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
            local {
                ip 203.0.113.1;
            }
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

2. **Conditional or explicit `policy { statement }` rules**, where `set { next-hop }` accepts `self`, `unchanged`, `auto`, an IPv4 address, or a global IPv6 address:

```text
policy {
    statement rtbh-v4 {
        rule set-nh {
            when {
                community [ 65000:666 ];
            }
            set {
                next-hop 192.0.2.66;
            }
            action continue;
        }
    }
}
```

Key rules:

- **Auto-appended `next-hop:auto`:** Ze appends `next-hop:auto` at the tail of every export chain unless an unconditional `next-hop:self`, `next-hop:unchanged`, or `next-hop:auto` is already present. On ordinary eBGP it rewrites to the local session address (RFC 4271 Section 5.1.3). On iBGP and route-server clients it preserves the received next hop. Deactivating it with `inactive:next-hop:auto` is refused at config load. Use `next-hop:unchanged` to keep third-party next hops on eBGP.
- **Import vs. export scope:** Explicit IPv4 and global IPv6 addresses work on both import and export chains. The modes `self`, `unchanged`, and `auto` (as built-in `next-hop:*` references or inside `policy { statement }`) are export-only and refused on import chains at config load.
- **BGP-LS and BGP-LS VPN next hops:** BGP-LS (SAFI 71) carries native 4-octet, 16-octet, or 32-octet next hops, and BGP-LS VPN (SAFI 72) carries 12-octet, 24-octet, or 48-octet next hops with per-address zero Route Distinguishers (RFC 9552 Section 5.5).

## Import `as-path-prepend` guards

Attaching an active import `policy { statement }` carrying `set { as-path-prepend }` is refused fail-closed at config load in two cases:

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
    statement reject-transit {
        rule allow-clean {
            when { reject-asn NO-TRANSIT; }
            action continue;
        }
        default deny;
    }
}

bgp {
    peer customer-a {
        filter {
            import { filters [ reject-transit ]; final accept; }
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

Reference a `reject-asn` list from a `policy { statement }` rule's `when { reject-asn <name>; }` condition (or as `reject-asn:NAME` / `bgp-filter-path-asn:NAME`). ASNs accept any RFC 5396 notation. `show bgp reject-asn` lists each list, its ASNs, and how many peers use it on import and export (add `| limit name <name>` for one list), and `show bgp reject-asn known transit-free` prints the curated set of well-known transit-free networks (BCP 194) as a config block to paste.

## Prefix list and AS-path regex matching

Prefix list matching with `ge`/`le` modifiers ([`bgp-filter-prefix`](bgp-filter-prefix)) and AS-path regular expression matching ([`bgp-filter-aspath`](bgp-filter-aspath)) are pure-data lists under the top-level `policy { }` root with no per-entry `action`, referenced from `policy { statement }` `when` blocks. `prefix-list` entries are keyed by name (allowing multiple length ranges on the same base prefix) and default to an exact prefix-length match when `ge` and `le` are omitted. For a single prefix or length range, write `when { prefix <cidr> { ge; le; } }` directly inside a rule without a `prefix-list` wrapper.

## Live export policy reload and route-refresh

Committing or reloading a BGP export policy or egress filter-definition change (a filter chain, `statement` rule, built-in `next-hop:*` step, export `prefix-list`, `remove-private-as`, `family-filter`, `community` or `blackhole` rule, or `role` export rule) reconciles previously advertised routes on every affected established peer without restarting its BGP session:

- Modified attributes are re-advertised, newly permitted routes are announced, newly rejected routes are withdrawn, and unchanged local routes are suppressed.
- Editing a `policy address-group` that an export `prefix-list` or `statement` names counts as an export policy change. An import policy change, a group edit included, applies to the routes received after the reload.
- Unaffected peers stay silent, fail-closed filter errors preserve held advertisements, and rolled-back reloads send nothing.
- On explicit route-server or route-reflector peers without `bgp-adj-rib-in`, configured local and FlowSpec routes still reconcile and Ze logs a warning naming the `bgp-adj-rib-in` configuration needed for received routes.
- No-op config reloads compare compiled policies semantically and leave peer sessions and export watermarks untouched.

For every advertised route, Ze retains its pre-policy export input beside its sent Adj-RIB-Out view. On ROUTE-REFRESH (RFC 2918 / RFC 7313) and whole-chain Graceful Restart / LLGR stale re-advertisement, Ze evaluates the current export policy chain once over that original pre-policy input rather than feeding already-exported attributes back into the chain, so non-idempotent edits such as `as-path-prepend` never double across refreshes. When current export policy denies a held route on a plain RFC 2918 refresh or whole-chain stale pass, Ze emits an ownership-fenced bare withdrawal and removes it from Adj-RIB-Out.

## The shape of a policy chain

Every filter chain has the same shape:

1. Default filters (auto-populated from `loop-detection` entries under the top-level `policy` root and plugin-declared insertions).
2. User filters from the `bgp { filter { } }` block.
3. User filters from the `group { filter { } }` block.
4. User filters from the `peer { filter { } }` block.

The chains are cumulative. A peer inherits the BGP-level chain plus its group's chain plus its own. Each `statement` rule executes `accept` (immediate chain accept, while post-policy RFC egress guards and trailing `next-hop:auto` still run), `deny` (immediate drop), `next` (next rule or `default`), or `continue` (next filter in `filters [ ... ]`). External plugin filters return accept (continue), reject (drop), or modify (continue with edits).

Each configured direction block lists its instances under `filters` and states `final accept;` or `final deny;`, even when it names no filter, and that decision applies when the chain completes without an immediate `accept` or `deny`. The most specific configured direction supplies the effective final decision; an absent direction inherits its parent's policy. With no configured policy at any level, operator policy stays absent: EBGP rejects at exhaustion (RFC 8212 Section 3), while IBGP accepts (except ordinary learned transit export, which requires explicit policy). Automatic and inactive references do not supply a policy.

```text
bgp {
    peer upstream {
        filter {
            import { filters [ customer-in ]; final deny; }
            export { final deny; }
        }
    }
}
```

To insert a filter at a specific position in the chain rather than appending, use `insert` in the CLI editor:

```text
insert filter import filters reject-bogons before customer-in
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

**What works well today.** Composable in-process `policy { statement }` rules with `when` conditions, `set`/`del`/`increment`/`decrement` edits, `accept`/`deny`/`next`/`continue` actions, and multi-prefix UPDATE splitting; live export policy reload re-advertisement without session restart and pre-policy ROUTE-REFRESH re-evaluation; loop detection (`loop-detection` filter type); RFC 9234 role enforcement (`bgp-role`); RPKI origin validation (`bgp-rpki`); IRR filtering (`bgp-filter-irr`); community tagging, scrubbing, and RFC 7999 BLACKHOLE agreement enforcement (`bgp-filter-community`); export-chain next-hop policy (`next-hop:auto`, `next-hop:self`, `next-hop:unchanged`, and `policy { statement }`); private-AS removal (`bgp-filter-remove-private-as`); pure-data match lists (`prefix-list` with `ge`/`le`, `as-path-list`, `as-path-length`, `community-match`, `reject-asn`); `show policy list`, `show policy chain`, and `show policy test` dry-run; session-level AS override / community-send control / default-originate (under [`session`](peers#session-policy)); iBGP route reflection (`route-reflector-client` and `cluster-id`); and custom policy through external plugins.

**What does not.** Arbitrary imperative scripting inside the daemon (complex programmatic logic belongs in external plugins over the plugin RPC protocol).

## See also

- [Route filters](redistribution) for the filter chain configuration syntax.
- [Peers: session policy](peers#session-policy) for session-level route reflection, AS override, and community filtering.
- [BGP Role](configuration-bgp-role) for RFC 9234.
- [RPKI](rpki) for origin validation.
- [Architecture](architecture) for the egress copy-on-need story.

> Adapted from [main/docs/guide/bgp-policy.md](https://github.com/ze-software/ze/blob/main/docs/guide/bgp-policy.md), [main/docs/guide/plugins.md](https://github.com/ze-software/ze/blob/main/docs/guide/plugins.md) and [main/docs/guide/redistribution.md](https://github.com/ze-software/ze/blob/main/docs/guide/redistribution.md).
