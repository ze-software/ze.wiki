> **Pre-Alpha.** This page describes behavior that may change.

Route injection is one of the two things Ze was built for. You announce routes at runtime from a script, from the CLI, or from a plugin, and Ze sends them to the peers you selected. The mechanism is the same whether the source is a human typing at `ze cli` or a Python process reading events from stdin.

## Announce commands

The shortest path to a route on the wire is an on-demand announcement under `send bgp`. Ze builds the UPDATE, sends it to the sessions the selector matches, and keeps the announcement, so you can withdraw it later by tag or by id. There are three forms, and each one is a command of its own, because the words after the form differ between them.

```text
send bgp <selector> unicast <prefix> [next-hop <address>] [community <value>] [tag <key> <value>] [for <duration>]
send bgp <selector> blackhole <prefix> [tag <key> <value>] [for <duration>]
send bgp <selector> flowspec <components...> (community <value> | rate-limit <bytes-per-second> | discard) [tag <key> <value>] [for <duration>]
```

```bash
ze cli -c "send bgp * unicast 10.0.0.0/24 next-hop 192.168.1.1 community 65000:100 tag customer acme"
ze cli -c "send bgp upstream blackhole 192.0.2.7/32 for 30m"
```

The address family follows the prefix. `next-hop` takes an address, or `self` for this router, and defaults to this router. `community` is repeated once for each community. `tag` carries a key and a value, so a later withdraw can name the announcement. `for` takes a Go duration (`30m`) or whole seconds (`1800`), and Ze withdraws the announcement when it ends.

`send bgp <selector> blackhole` takes no community argument, because the command attaches the blackhole community itself. It reaches only the sessions that agreed a blackhole community (RFC 7999 Section 3.1); see [Community filters](community-filters#blackhole-honoring-rfc-7999).

`send bgp <selector> flowspec` takes match components in front of the action. The FlowSpec plugin declares those keywords through a YANG augment, so the plugin contributes its own grammar. See [FlowSpec injection](flowspec-injection) for the match vocabulary.

## Withdraw commands

An on-demand announcement is withdrawn by tag, by id, or all at once.

```text
send bgp <selector> withdraw tag <key> [value <value>]
send bgp <selector> withdraw id <id>
send bgp <selector> withdraw all
```

```bash
ze cli -c "send bgp upstream withdraw tag customer value acme"
ze cli -c "send bgp as65001 withdraw all"
```

A key of `*` withdraws every tagged announcement. An absent `value` withdraws every value of the key. `show announcements` reports the id that `withdraw id` takes. The selector takes the shapes listed under [Peer selectors](#peer-selectors) below.

The earlier bare `announce ...` and `withdraw ...` forms and the `peer <selector> announce ...` order are gone: every on-demand command now starts with `send bgp <selector>`.

## Policy applies to injected routes

An injected announcement passes the destination's export policy like any other route. On an EBGP session with no export policy (RFC 8212), announcements are suppressed; IBGP accepts when policy is absent. The raw diagnostic `send bgp <selector> raw <hex|b64> <data> [type <type>]` obeys the same rule: announcements are suppressed when an EBGP destination has no export policy, while explicit withdrawals and End-of-RIB still go out. A successful command response does not prove policy admitted the bytes.

Three wire formats are supported for UPDATE commands: text (human readable), hex (wire-level), and base64 (compact). Text is what you use day to day. Hex and base64 are for debugging, replay, and scripts that already produce wire bytes.

## Text format

```bash
ze cli -c "send bgp upstream update text \
    origin igp \
    nhop 192.168.1.1 \
    local-preference 200 \
    as-path [ 65001 65002 ] \
    community [ 65000:100 no-export ] \
    nlri add 10.0.0.0/24 10.0.1.0/24"
```

Attributes are flat: keyword followed by value. There is no `set`/`add`/`del` on attributes. `add` and `del` are NLRI-only operations (announce versus withdraw).

### Attribute keywords

| Keyword | Example |
|---|---|
| `origin` | `origin igp`, `origin egp`, `origin incomplete` |
| `nhop` | `nhop 192.168.1.1` or `nhop self` |
| `med` | `med 100` |
| `local-preference` | `local-preference 200` |
| `as-path` | `as-path [ 65000 65001 ]` |
| `community` | `community [ 65000:100 no-export ]` |
| `large-community` | `large-community [ 65000:1:1 ]` |
| `extended-community` | `extended-community [ target:65000:100 ]` |

### AS_PATH and the local AS

An `as-path` you supply is not always what goes on the wire. For a plain eBGP peer, Ze prepends the local AS unless your path already leads with it, because RFC 4271 section 5.1.2 requires the announcing speaker's AS at the front. A path that omits it would be non-conformant and, worse, invisible to the receiver's own loop detection.

Two cases keep the path verbatim: an iBGP peer, where nothing is prepended, and a peer marked as a route-server client, where RFC 7947 section 2.2.2.1 grants exactly this transparency. That transparency is scoped to RS clients and to nothing else. Because the two shapes differ, a route-server client and an ordinary eBGP peer never share a built UPDATE, even when they are announced in the same batch.

### Well-known communities

Every well-known community that IANA registers is accepted by name: `no-export`, `no-advertise`, `no-export-subconfed`, `nopeer`, `graceful-shutdown` (or `gshut`), `accept-own`, `accept-own-nexthop`, `llgr-stale`, `no-llgr`, `standby-pe`, `blackhole`, and the four `route-filter` names. Any other community uses the numeric `high:low` form.

### Four-byte ASN in `target:`

`target:ASN:NN` picks its wire form from the size of ASN. An ASN of 65535 or below writes the two-octet AS form (RFC 4360 Section 3.1), where NN is a four-octet number. An ASN above 65535 writes the four-octet AS form (RFC 5668 Section 2), where NN is only two octets wide. An NN above 65535 in that second case is refused with an error naming the limit, rather than truncated onto the wire.

```bash
ze cli -c "send bgp upstream update text origin igp nhop self \
    extended-community [ target:65536:100 ] \
    nlri add 10.0.0.0/24"
```

`origin:ASN:IP` and `origin:IP:ASN` take a two-octet ASN only; the four-octet AS form does not apply to `origin:` through `update text`.

### Colon-less FlowSpec actions

Most extended communities carry their value after a colon, so `extended-community` splits on the first one. Three FlowSpec traffic actions (RFC 8955 Section 7) carry their whole meaning in the name and have no colon. They are accepted as written, in `update text` and in config alike.

| Keyword | Meaning |
|---|---|
| `discard` | Traffic-rate 0. Drop matching traffic. |
| `copy-to-nexthop` | Copy and redirect to next hop. |
| `redirect-to-nexthop-draft` | Redirect to next hop, pre-IETF draft encoding. |

```bash
ze cli -c "send bgp upstream update text \
    origin igp nhop self \
    extended-community [ discard ] \
    mp ipv4/flow add <flowspec-nlri>"
```

`copy-to-nexthop` and `redirect-to-nexthop-draft` differ in one bit of the last octet, which is the copy semantic. Picking the wrong one drops the traffic you meant to keep.

An unknown keyword is refused with an error that names the keywords Ze does accept, derived from the same table both parsers read.

### Next-hop self

`nhop self` resolves to the local bind address of each destination peer at wire time. This is usually what you want on route servers and iBGP next-hop-self configurations.

### An announce must name a next hop

An `update text` announce that names no next hop is refused before any peer is tried, established or still coming up, with the error `the announce of <family> routes names no next hop`, the reason, and the fix: put `next-hop <address>` or `next-hop self` before the first `nlri` or `mp` section (`nhop set` in `update hex` or `b64`). A family whose routes carry no next hop, such as FlowSpec, is not refused. A next hop the session cannot carry for the route's family is skipped for that peer, with an error naming the family, the next hop, the session's address family and the peer, and the fixes: a next hop of the route's own address family (IPv4-mapped for an IPv6 route on an IPv4 session), `next-hop self` on a session of the route's family, each in its text and hex/b64 form, or the extended next hop capability.

### A peer never receives its own address as next hop

RFC 4271 Section 5.1.3 states that a route originated by a speaker shall not be advertised to a peer using an address of that peer as NEXT_HOP. Ze asks that question of the built body, after the export filter chain, on every rail that originates a next hop: configured static routes, default-originate, the RIB queue drain, the announce batch, and the RFC 9494 stale re-advertise.

The route is withheld from that one peer and the refusal is logged with the peer, the next hop and the section. Ze does not rewrite the address, because rewriting would invent a next hop nobody configured. Other peers in the same selector still receive the route, and withdrawals in the same UPDATE still reach the withheld peer.

### A link-local next hop needs the capability

A next hop in `fe80::/10` is sent only to a peer whose session negotiated the link-local next hop capability. IPv4 routes also need the extended next hop capability. On any other session the route is left out for that peer and the skip is logged. Enable it on the peer or its group with `session { capability { link-local-nexthop enable; } }` together with `session { link-local <fe80::...>; }`: Ze refuses the capability without that address.

### A withdrawal needs a session that advertised something

A session that has advertised no route has nothing for a withdrawal to name (RFC 4271 Section 4.3). Ze sends no withdrawal to such a peer. The command still answers `done`, with a warning that names the peers. Once the session has carried one announcement, configured and relayed routes included, every later withdrawal is sent.

### NLRI operations

The section keyword names the UPDATE section the routes travel in. `nlri` takes no family: it is IPv4 unicast in the NLRI and Withdrawn Routes fields. `mp <family>` is every other family, in MP_REACH_NLRI and MP_UNREACH_NLRI. `add` announces and `del` withdraws. IPv4 unicast with an IPv6 next hop travels in MP_REACH_NLRI (RFC 8950), so it is written `next-hop <ipv6-address> mp ipv4/unicast add <prefix>`. A family typed after `nlri` is refused as a word before `add` or `del`. The hex and base64 formats below keep the family after `nlri`.

```text
nlri add 10.0.0.0/24 10.0.1.0/24                 # Announce IPv4 unicast prefixes
nlri del 10.0.2.0/24                             # Withdraw an IPv4 unicast prefix
nlri eor                                         # IPv4 unicast End-of-RIB marker
mp ipv6/unicast add 2001:db8::/32                # Announce an IPv6 unicast prefix
mp ipv6/unicast eor                              # IPv6 unicast End-of-RIB marker
```

A requested End-of-RIB is never dropped. One that arrives during the peer's initial sync is held in its forward queue and written after the routes already queued for it. Ze sends one automatic marker per family per session; a requested marker that reaches the family first takes that place, so the initial sync sends none of its own for it. With `behavior { manual-eor true; }` the requested marker is the only one the peer receives.

Multiple families in one command:

```text
nlri add 10.0.0.0/24 \
mp ipv6/unicast add 2001:db8::/32
```

## Hex format

Wire-encoded bytes. Use this for replay or for scripts that already have the bytes.

```bash
ze cli -c "send bgp upstream update hex \
    attr set 40010100400200400304c0a80101 \
    nhop set c0a80101 \
    nlri ipv4/unicast add 180a0000"
```

## Base64 format

Compact alternative to hex.

```bash
ze cli -c "send bgp upstream update b64 \
    attr set QAEBAA== \
    nhop set wKgBAQ== \
    nlri ipv4/unicast add GAoAAA=="
```

## Peer selectors

Routes are sent to the peers that match the selector, which comes right after `send bgp`.

| Selector | Example | Effect |
|---|---|---|
| `*` | `send bgp * ...` | Every peer. |
| Name | `send bgp upstream ...` | One peer by its configured name. |
| IP | `send bgp 10.0.0.1 ...` | One peer by IP. |
| Glob | `send bgp 192.168.*.* ...` | Every peer matching the pattern. |
| Exclusion | `send bgp !10.0.0.1 ...` | Every peer except this one. |
| ASN | `send bgp as65001 ...` | Every peer with this remote ASN. |

`send bgp * update text ...` announces the route to every established session. `send bgp !upstream update text ...` announces it to every session except the one named `upstream`.

## Injecting into the local RIB

The commands above announce a route to peers. A separate command, `request bgp rib inject`, inserts a synthetic candidate directly into Ze's own BGP RIB without needing a live session. If the candidate wins best-path selection it continues through the system RIB and the configured FIB backends, so this is how you place a route into forwarding from a script or a test.

```bash
ze cli -c "request bgp rib inject 192.0.2.10 ipv4/unicast 198.51.100.0/24 origin igp nexthop 127.0.0.1 med 42"
ze cli -c "show rib bgp | limit prefix 198.51.100.0/24 | best"
ze cli -c "show rib | best"
```

Withdraw the same candidate with the matching synthetic peer, family, and prefix:

```bash
ze cli -c "request bgp rib withdraw peer 192.0.2.10 ipv4/unicast 198.51.100.0/24"
```

The peer address only labels the candidate. A route learned from a real peer at the same address is a separate route, and withdrawing the injected one leaves it in place. Injecting a candidate does not by itself announce it to BGP peers: use `send bgp` for that.

An injected IPv4 route may carry an IPv6 next hop (RFC 8950 extended next hop). The `bgp-rib` and `rib` plugins provide best-path and system-RIB selection; on Linux, `fib-kernel` programs the selected route through netlink.

## Commit workflow

A named commit holds announcements and withdrawals, so you can prepare and check a group of changes before any of it is sent. Nothing goes out until you end the commit.

```bash
ze cli -c "request commit start my-batch"
ze cli -c "request commit announce my-batch peer upstream text nhop 192.168.1.1 nlri add 10.0.2.0/24"
ze cli -c "request commit withdraw my-batch route 10.0.0.0/24"
ze cli -c "request commit show my-batch"
ze cli -c "request commit end my-batch"
```

`request commit announce <name> peer <selector> text ...` takes the same text as `send bgp <selector> update text`. `request commit withdraw <name> route <prefix>` applies to every peer. A bad line of either kind is refused when you type it. A withdrawal cancels an announcement of the same prefix that the commit already holds.

**`send bgp` always sends at once, even while a commit is open.** Only `request commit announce` and `request commit withdraw` put a change in the commit.

`request commit end` sends the withdrawals first, then the announcements in the order you typed them. They go out one after another, not as one atomic change, so a peer can briefly hold some of them and not the rest. `request commit eor <name>` does the same and adds an End-of-RIB after the last route. `request commit rollback <name>` discards everything and sends nothing. `request commit list` names the open commits, and a daemon restart loses them.

A peer whose session is down at `end` receives its changes once the session establishes. If no configured peer is left for one of the routes, `end` sends nothing and the commit stays open. When an announcement or a withdrawal fails while it is sent, the command answers `error`. Run `show rib bgp | advertised` to see what the peers were sent.

## From plugins

External plugins send the same commands over the plugin hub, and the protocol does not depend on the language. See [External plugins](external-plugins).

In Go, the SDK call is `UpdateRoute`:

```go
p.UpdateRoute(ctx, "*", "update text nhop 10.0.0.1 nlri add 10.0.0.0/24")
```

The selector in the SDK is the second argument (`"*"` here). The command string starts with `update` because the plugin is already scoped to "a route injection command".

## From the MCP server

An AI assistant announces a route through the `ze_execute` tool, which runs a Ze command. The command is the one you would type, for example `send bgp * update text nhop 10.0.0.1 nlri add 10.0.0.0/24`.

See [MCP](mcp) for the full tool surface.

## See also

- [BGP peers](peers) for the surrounding peer configuration.
- [MCP](mcp) for the AI-facing tool surface.
- [CLI](cli) for the pipe operators you can chain with these commands.
- [In-tree route injection guide](https://github.com/ze-software/ze/blob/main/docs/guide/route-injection.md).

> Adapted from [main/docs/guide/route-injection.md](https://github.com/ze-software/ze/blob/main/docs/guide/route-injection.md).
