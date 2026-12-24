> **Pre-Alpha.** This page describes behavior that may change. Not for production use.

Inject BGP FlowSpec rules from a script for DDoS mitigation. The scenario: a detection system identifies a DDoS target, your script constructs a FlowSpec rule that drops or rate-limits traffic matching the attack signature, and Ze advertises the rule to upstream providers that will apply the filter in their routers.

FlowSpec (RFC 8955) is the part of BGP that distributes traffic filtering rules instead of routing information. It lets you push a filter (source prefix, destination prefix, protocol, source port, destination port) to every peer that understands FlowSpec, and it is a standard mechanism for remote-triggered blackholing and traffic scrubbing.

## What ships today

The `bgp-nlri-flowspec` plugin encodes and decodes IPv4 and IPv6 FlowSpec NLRIs, including the VPN variants. Ze loads it when a peer configures a FlowSpec family under `session { family { } }`, so you do not declare it.

Two paths reach the wire. `send bgp <selector> flowspec` builds the rule from named match components. The `update text` and `update hex` commands take a hand-constructed NLRI, and this page covers both.

## Configuration

```text
bgp {
    router-id 10.0.0.100;
    session { asn { local 65000; } }

    peer upstream-flowspec {
        connection {
            remote { ip 10.0.0.1; }
            local  { ip 10.0.0.100; }
        }
        session {
            asn { remote 65001; }
            capability {
                asn4 enable;
                route-refresh enable;
            }
            family {
                ipv4/unicast { prefix { maximum 1000; } }
                ipv4/flow    { prefix { maximum 1000; } }
            }
        }
        filter {
            import { final deny; }
            export { final accept; }
        }
    }
}
```

`final accept` on export lets the session send what you inject. Without an export policy, an external peer is sent nothing (RFC 8212).

The upstream must negotiate the `ipv4/flow` family. If it does not, FlowSpec rules you announce will not reach them; the session will still be up, just without FlowSpec.

## Injecting a rule

### With `send bgp ... flowspec`

`send bgp <selector> flowspec` builds the rule from named match components, so you encode no NLRI by hand. Ze keeps the announcement, and a later withdraw names it by tag or by id. `send` is the verb for every form that puts a message on the wire, and the selector comes before the form: a peer name, an address, or `*` for every peer.

```text
send bgp <selector> flowspec <components...> (community <value> | rate-limit <bytes-per-second> | discard) [tag <key> <value>] [for <duration>]
```

```bash
ze cli -c "send bgp * flowspec destination-ipv4 192.0.2.0/24 protocol tcp destination-port 80 discard"
ze cli -c "send bgp upstream-flowspec flowspec destination-ipv4 192.0.2.0/24 rate-limit 1000000 tag incident 4711 for 1h"
```

The match components come in front of the action. Prefix components name their family: `destination-ipv4`, `destination-ipv6`, `source-ipv4`, `source-ipv6`. The FlowSpec plugin declares those keywords itself, so the plugin contributes its own grammar and the command module restates nothing.

`rate-limit` and `discard` are two spellings of the traffic-rate extended community that RFC 8955 Section 7 defines (a rate of 0 is discard). `ze send bgp flowspec help` prints the full grammar.

### With `update text`

From the CLI:

```bash
ze cli -c "send bgp upstream-flowspec update text \
    origin igp \
    nhop self \
    mp ipv4/flow add <flowspec-nlri>"
```

The `<flowspec-nlri>` is the hex-encoded FlowSpec NLRI for the rule you want to advertise. Use `send bgp <selector> flowspec` when you want Ze to build the NLRI from keywords instead. See the [in-tree FlowSpec notes](https://github.com/ze-software/ze/tree/main/internal/component/bgp/plugins/nlri/flowspec) for the encoding format and the tests for examples.

Use `ze bgp encode` or the in-tree test fixtures to build the hex once, and have your script reuse it with parameter substitution.

## From a script

A script that runs under the [ExaBGP bridge](exabgp-migration) (`ze exabgp plugin`) writes the same command to its stdout.

```python
# inject.py
import sys

def send_flowspec(peer, hex_nlri):
    cmd = (
        f"send bgp {peer} update text "
        f"origin igp nhop self "
        f"mp ipv4/flow add {hex_nlri}"
    )
    sys.stdout.write(cmd + "\n")
    sys.stdout.flush()

# ... detection loop ...
send_flowspec("upstream-flowspec", "<hex>")
```

The script reads events from stdin (the bridge delivers them as JSON), and writes commands to stdout. Ze's process manager forwards the commands to the reactor.

## Withdrawing a rule

```bash
ze cli -c "send bgp upstream-flowspec update text \
    mp ipv4/flow del <flowspec-nlri>"
```

`del` uses the same NLRI format as `add`. The rule is withdrawn from the peer and the upstream removes the filter.

A rule announced with `send bgp <selector> flowspec` is withdrawn by tag, by id, or all at once. The selector scopes the withdraw to the peers it matches.

```bash
ze cli -c "send bgp * withdraw tag incident value 4711"
ze cli -c "send bgp upstream-flowspec withdraw all"
```

## Validation on the receiving side

A Ze that receives FlowSpec authorizes each rule against the best covering unicast route before it selects or installs it (RFC 8955 Section 6, revised by RFC 9117). The peer that sends the rule must also send, or reflect with a matching ORIGINATOR_ID, the unicast route that covers its destination, so enable the unicast family on that session. The firewall installs only the rule BGP selected. See [FlowSpec](bgp-nlri-flowspec#validation-against-unicast-routes-rfc-8955-section-6).

## What could go wrong

**FlowSpec family not negotiated.** If the upstream does not advertise the `ipv4/flow` capability, your FlowSpec rules are silently not delivered. Check the capability negotiation:

```bash
ze cli -c "show bgp peer | limit name upstream-flowspec | capabilities"
```

Look for `ipv4/flow` in the family list. If it is missing, FlowSpec cannot work on that session.

**Missing prefix limit.** FlowSpec counts as a family, so it needs a `prefix { maximum }`. Forgetting it is the usual mistake.

**Rule that matches too much.** FlowSpec rules affect production traffic the moment they are accepted upstream. A rule that matches more flows than you intended can black-hole legitimate traffic. Always test a rule against a small subset first, and always have a withdrawal path ready.

**Hand-built NLRIs.** Constructing a FlowSpec NLRI by hand is error-prone. Use `send bgp <selector> flowspec` where you can. On the `update text` path, use canned rules with parameter substitution, and test every variation before you use it in production.

**Available traffic actions.** A FlowSpec traffic action rides in the EXTENDED_COMMUNITIES attribute. `drop` (discard matching traffic), `redirect` (steer to a VRF), and `rate-limit:N:bytes` (cap matching traffic to N bytes per second, per RFC 8955). The rate-limit action is useful when you want to throttle rather than blackhole an attack.

Three actions are written as a single word with no colon, and `update text` accepts them in that form:

| Keyword | Meaning |
|---|---|
| `discard` | Traffic-rate 0. Drop matching traffic. |
| `copy-to-nexthop` | Copy and redirect to next hop. |
| `redirect-to-nexthop-draft` | Redirect to next hop, pre-IETF draft encoding. |

```bash
ze cli -c "send bgp upstream-flowspec update text \
    origin igp nhop self \
    extended-community [ discard ] \
    mp ipv4/flow add <flowspec-nlri>"
```

`copy-to-nexthop` and `redirect-to-nexthop-draft` differ in one bit of the last octet, which is the copy semantic. Picking the wrong one drops the traffic you meant to keep. An unknown keyword is refused with an error naming the keywords Ze accepts.

`mark 0` and `rate-limit 0` are both meaningful values, not omissions: DSCP 0 is CS0, and RFC 8955 Section 7.1 gives a traffic-rate of 0 the meaning "discard all traffic for this flow." Both are encoded onto the wire rather than silently dropped. A `mark` value outside 0-63 is refused with the bound in the error, matching RFC 8955 Section 7.5's 6-bit DSCP field, and a rate that parses as NaN or infinity is refused rather than being written as a 0-byte-per-second discard the operator did not ask for.

**Upstream policy.** Most transit providers apply their own policy to FlowSpec rules they receive from customers. A well-constructed rule may still be rejected because the provider does not trust customer FlowSpec in general. Check with your upstream before building anything on top of this.

## See also

- [Address families](address-families) for the FlowSpec capability.
- [Route injection](route-injection) for the command syntax.
- [Plugins: address families](plugins#address-families) for `bgp-nlri-flowspec`.
- [In-tree FlowSpec family source](https://github.com/ze-software/ze/tree/main/internal/component/bgp/plugins/nlri/flowspec) for the encoding detail.

> Adapted from [main/docs/guide/route-injection.md](https://github.com/ze-software/ze/blob/main/docs/guide/route-injection.md) and [main/docs/guide/flowspec-route-reflector.md](https://github.com/ze-software/ze/blob/main/docs/guide/flowspec-route-reflector.md).
