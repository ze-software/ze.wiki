> **Pre-Alpha.** This page describes behavior that may change.

Link-Local Next Hop capability (BGP capability code 77). It tells a peer that Ze can send, and accepts, a single IPv6 link-local address as the next hop, without a global address beside it.

## Category

Capabilities.

## Configuration

The plugin loads with the `bgp` section, so there is nothing to declare.

```text
bgp {
    router-id 192.0.2.1;
    peer upstream {
        connection {
            remote { ip 2001:db8::2; }
            local  { ip 2001:db8::1; }
        }
        session {
            asn { local 65000; remote 65001; }
            link-local fe80::1;
            family { ipv6/unicast { prefix { maximum 200000; } } }
            capability {
                link-local-nexthop enable;
            }
        }
    }
}
```

`link-local` is this router's own link-local address on the link to the peer. The capability needs it: Ze refuses `link-local-nexthop enable` on a peer that has no `session/link-local`, its own or its group's.

`link-local-nexthop` takes `enable` or `disable` (`disable` overrides a group's `enable`); any other value, the bare word included, is refused. A reload that changes it restarts a running session whose peer advertised capability 77, and otherwise the session keeps running and sends the new value in its next OPEN.

## Behaviour

The capability is negotiated only when both OPENs carry it. On such a session Ze can send a link-local-only next hop (an address in fe80::/10). On any other session a route whose next hop is link-local is left out of the announcement, and logged, whether Ze originates it or forwards it. IPv4 routes with a link-local-only next hop also need Extended Next Hop (RFC 8950) on the session.

Ze accepts the 32-octet next hop, global plus link-local, that RFC 8950 Section 3 defines for IPv4 unicast and multicast, and 48 octets for VPN-IPv4.

On a session that negotiated the capability, a received 32-octet Next Hop field must be a Global (or `::`) followed by a Link-Local, or two Link-Locals; any other pair makes the UPDATE treat-as-withdraw (RFC 7606 Section 7.3). Without the capability, only the length is judged. When Ze sends a global next hop, it appends the link-local address only when it shares a connected subnet with the peer and with the router the global address names. See [attribute rules on egress](bgp#attribute-rules-on-egress).

A route reflector does not leak a link-local-only next hop. It reaches only a client that shares a connected subnet with the advertiser, or one whose next-hop mode already rewrote it to Ze's own address. Every other client gets a withdrawal and a warning line.

## Interactions

- Works with `bgp-nlri-*` family plugins that carry IPv6 NLRIs.

## Source

`main/internal/component/bgp/plugins/llnh/`

> Adapted from [main/docs/features/bgp-protocol.md](https://github.com/ze-software/ze/blob/main/docs/features/bgp-protocol.md).
