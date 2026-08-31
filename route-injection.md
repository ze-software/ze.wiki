> **Pre-Alpha.** This page describes behavior that may change.

Route injection is one of the two things Ze was built for. You announce routes at runtime from a script, from the CLI, or from a plugin, and Ze sends them to the peers you selected. The mechanism is the same whether the source is a human typing at `ze cli` or a Python process reading events from stdin.

## Announce commands

The shortest path to a route on the wire is `announce`. Ze builds the UPDATE, sends it, and keeps the announcement, so you can withdraw it later by tag or by id. There are three forms, and each one is a command of its own, because the words after the form differ between them.

```text
announce unicast <prefix> [next-hop <address>] [community <value>] [tag <key> <value>] [for <duration>]
announce blackhole <prefix> [tag <key> <value>] [for <duration>]
announce flowspec <components...> (community <value> | rate-limit <bps> | discard) [tag <key> <value>] [for <duration>]
```

```bash
ze cli -c "announce unicast 10.0.0.0/24 next-hop 192.168.1.1 community 65000:100 tag customer acme"
ze cli -c "announce blackhole 192.0.2.7/32 for 30m"
```

`next-hop` takes an address, or `self` for this router, and defaults to this router. `community` is repeated once for each community. `tag` carries a key and a value, so a later withdraw can name the announcement. `for` takes a Go duration (`30m`) or whole seconds (`1800`), and Ze withdraws the announcement when it ends.

`announce blackhole` takes no community argument, because the command attaches the blackhole community itself.

`announce flowspec` takes match components in front of the action. The FlowSpec plugin declares those keywords through a YANG augment, so the plugin contributes its own announce grammar and the announce module never restates it. See [FlowSpec injection](flowspec-injection) for the match vocabulary.

## Withdraw commands

An on-demand announcement is withdrawn by tag, by id, or all at once.

```text
withdraw tag <key> [value <value>]
withdraw id <id>
withdraw all
```

A key of `*` withdraws every tagged announcement. An absent `value` withdraws every value of the key. `show announcements` reports the id that `withdraw id` takes.

## Peer-scoped announce and withdraw

Every one of the six forms is reachable at two paths. A bare form reaches every peer. A peer-scoped form puts the selector first, before the verb, which is the ExaBGP order.

```text
peer <selector> announce unicast <prefix> [next-hop <address>] [community <value>] [tag <key> <value>] [for <duration>]
peer <selector> announce blackhole <prefix> [tag <key> <value>] [for <duration>]
peer <selector> announce flowspec <components...> (community <value> | rate-limit <bps> | discard) [tag <key> <value>] [for <duration>]
peer <selector> withdraw tag <key> [value <value>]
peer <selector> withdraw id <id>
peer <selector> withdraw all
```

```bash
ze cli -c "peer upstream announce unicast 10.0.0.0/24 next-hop self tag customer acme"
ze cli -c "peer upstream withdraw tag customer value acme"
ze cli -c "peer as65001 withdraw all"
```

The peer prefix is the only way to scope a withdraw. `withdraw all` carries no selector of its own. The selector takes the shapes listed under [Peer selectors](#peer-selectors) below.

Three wire formats are supported for UPDATE commands: text (human readable), hex (wire-level), and base64 (compact). Text is what you use day to day. Hex and base64 are for debugging, replay, and scripts that already produce wire bytes.

## Text format

```bash
ze cli -c "peer upstream update text \
    origin igp \
    nhop 192.168.1.1 \
    local-preference 200 \
    as-path [ 65001 65002 ] \
    community [ 65000:100 no-export ] \
    nlri ipv4/unicast add 10.0.0.0/24 10.0.1.0/24"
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

`no-export`, `no-advertise`, `no-export-subconfed`, and `nopeer` are recognised by name. Any other community uses the numeric `high:low` form.

### Four-byte ASN in `target:`

`target:ASN:NN` picks its wire form from the size of ASN. An ASN of 65535 or below writes the two-octet AS form (RFC 4360 Section 3.1), where NN is a four-octet number. An ASN above 65535 writes the four-octet AS form (RFC 5668 Section 2), where NN is only two octets wide. An NN above 65535 in that second case is refused with an error naming the limit, rather than truncated onto the wire.

```bash
ze cli -c "peer upstream update text origin igp nhop self \
    extended-community [ target:65536:100 ] \
    nlri ipv4/unicast add 10.0.0.0/24"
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
ze cli -c "peer upstream update text \
    origin igp nhop self \
    extended-community [ discard ] \
    nlri ipv4/flow add <flowspec-nlri>"
```

`copy-to-nexthop` and `redirect-to-nexthop-draft` differ in one bit of the last octet, which is the copy semantic. Picking the wrong one drops the traffic you meant to keep.

An unknown keyword is refused with an error that names the keywords Ze does accept, derived from the same table both parsers read.

### Next-hop self

`nhop self` resolves to the local bind address of each destination peer at wire time. This is usually what you want on route servers and iBGP next-hop-self configurations.

### A peer never receives its own address as next hop

RFC 4271 Section 5.1.3 states that a route originated by a speaker shall not be advertised to a peer using an address of that peer as NEXT_HOP. Ze asks that question of the built body, after the export filter chain, on every rail that originates a next hop: configured static routes, default-originate, the RIB queue drain, the announce batch, and the RFC 9494 stale re-advertise.

The route is withheld from that one peer and the refusal is logged with the peer, the next hop and the section. Ze does not rewrite the address, because rewriting would invent a next hop nobody configured. Other peers in the same selector still receive the route, and withdrawals in the same UPDATE still reach the withheld peer.

### NLRI operations

`add` and `del` are MP_REACH and MP_UNREACH respectively.

```text
nlri ipv4/unicast add 10.0.0.0/24 10.0.1.0/24    # Announce prefixes
nlri ipv4/unicast del 10.0.2.0/24                # Withdraw prefix
nlri ipv4/unicast eor                            # End-of-RIB marker
```

Multiple families in one command:

```text
nlri ipv4/unicast add 10.0.0.0/24 \
nlri ipv6/unicast add 2001:db8::/32
```

## Hex format

Wire-encoded bytes. Use this for replay or for scripts that already have the bytes.

```bash
ze cli -c "peer upstream update hex \
    attr set 40010100400200400304c0a80101 \
    nhop set c0a80101 \
    nlri ipv4/unicast add 180a0000"
```

## Base64 format

Compact alternative to hex.

```bash
ze cli -c "peer upstream update b64 \
    attr set QAEBAAQDAsCoBQE= \
    nlri ipv4/unicast add GAoAAA=="
```

## Peer selectors

Routes are sent to peers matching a selector. Every selector that applies to a route command is the same shape as the one `peer list` takes.

| Selector | Example | Effect |
|---|---|---|
| `*` | `peer *` | Every peer. |
| Name | `peer upstream` | One peer by its configured name. |
| IP | `peer 10.0.0.1` | One peer by IP. |
| Glob | `peer 192.168.*.*` | Every peer matching the pattern. |
| Exclusion | `peer !10.0.0.1` | Every peer except this one. |
| ASN | `peer as65001` | Every peer with this remote ASN. |

`peer * update text ...` announces the route to every established session. `peer !upstream update text ...` announces it to every session except the one named `upstream`.

## Injecting into the local RIB

The commands above announce a route to peers. A separate command, `request bgp rib inject`, inserts a synthetic candidate directly into Ze's own BGP RIB without needing a live session. If the candidate wins best-path selection it continues through the system RIB and the configured FIB backends, so this is how you place a route into forwarding from a script or a test.

```bash
ze cli -c "request bgp rib inject 192.0.2.10 ipv4/unicast 198.51.100.0/24 origin igp nexthop 127.0.0.1 med 42"
ze cli -c "show bgp rib best prefix 198.51.100.0/24"
ze cli -c "show rib"
```

Withdraw the same candidate with the matching synthetic peer, family, and prefix:

```bash
ze cli -c "request bgp rib withdraw 192.0.2.10 ipv4/unicast 198.51.100.0/24"
```

An injected IPv4 route may carry an IPv6 next-hop (RFC 5549 extended next-hop). The `bgp-rib` and `rib` plugins provide best-path and system-RIB selection; on Linux, `fib-kernel` programs the selected route through netlink.

## Commit workflow for atomic batches

When you need to announce several routes as one transaction, the commit workflow is what you want. Start a named window, add routes, end the window. Every route in the window is sent together.

```bash
ze cli -c "commit start my-batch"
ze cli -c "peer * update text nhop 10.0.0.1 nlri ipv4/unicast add 10.0.0.0/24"
ze cli -c "peer * update text nhop 10.0.0.1 nlri ipv4/unicast add 10.0.1.0/24"
ze cli -c "commit end my-batch"
```

`commit end` is the point at which the updates actually go out on the wire. `commit rollback <name>` discards the window without sending anything. `commit eor <name>` sends an End-of-RIB marker for the window.

The commit workflow is the right tool for announcing a group of routes together, for draining and re-announcing a customer's routes, and for any operation where the "many routes in flight, some sent, some not" state is unacceptable.

## From plugins

External plugins send routes through the SDK `UpdateRoute` call. The command string is the same text command you would type at the CLI.

Python, through the `ze_api` SDK:

```python
from ze_api import API

api = API()
# ... 5-stage startup ...
api.send("peer * update text nhop 10.0.0.1 nlri ipv4/unicast add 10.0.0.0/24")
```

Go, through the SDK:

```go
p.UpdateRoute(ctx, "*", "update text nhop 10.0.0.1 nlri ipv4/unicast add 10.0.0.0/24")
```

The selector in the SDK is the second argument (`"*"` here). The command string starts with `update` because the plugin is already scoped to "a route injection command".

## From the MCP server

The MCP server exposes a typed `ze_announce` tool that is the same mechanism with a structured API. An AI assistant calls `ze_announce` with `origin`, `next-hop`, `communities`, `prefixes`, and the peer selector, and the server translates the call into the same text command internally.

See [MCP](mcp) for the full tool surface.

## See also

- [BGP peers](peers) for the surrounding peer configuration.
- [MCP](mcp) for the AI-facing tool surface.
- [CLI](cli) for the pipe operators you can chain with these commands.
- [In-tree route injection guide](https://github.com/ze-software/ze/blob/main/docs/guide/route-injection.md).

> Adapted from [main/docs/guide/route-injection.md](https://github.com/ze-software/ze/blob/main/docs/guide/route-injection.md).
