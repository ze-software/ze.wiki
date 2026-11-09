> **Pre-Alpha.** This page describes behavior that may change.

Link-Local Next Hop capability (BGP capability code 77). It tells a peer that Ze can send, and accepts, a single IPv6 link-local address as the next hop, without a global address beside it.

## Category

Capabilities.

## Configuration

```text
plugin {
    internal llnh { use bgp-llnh; }
}

bgp {
    peer upstream {
        session {
            capability {
                link-local-nexthop enable;
            }
        }
    }
}
```

`link-local-nexthop` takes `enable` or `disable` (`disable` overrides a group's `enable`); any other value, the bare word included, is refused. A reload that changes it restarts a running session whose peer advertised capability 77, and otherwise the session keeps running and sends the new value in its next OPEN.

## Behaviour

The capability is negotiated only when both OPENs carry it. On such a session Ze can send a link-local-only next hop (an address in fe80::/10); on any other session it refuses to resolve one. IPv4 routes carried over an IPv6 next hop (RFC 8950) get the 32-octet form, global plus link-local, instead of losing the link-local.

Ze now accepts the 32-octet next hop RFC 8950 Section 3 defines for IPv4 unicast and multicast, and 48 octets for VPN-IPv4. It used to judge that form malformed and reset the session, so a conformant peer carrying IPv4 routes over an IPv6 next hop was dropped.

On a session that negotiated the capability, a received 32-octet Next Hop field must be a Global (or `::`) followed by a Link-Local, or two Link-Locals; any other pair makes the UPDATE treat-as-withdraw (RFC 7606 Section 7.3). Without the capability, only the length is judged. The link-local address is appended after the global one only when this speaker shares a connected subnet with the peer and the global next hop is this speaker's own address.

A route reflector does not leak a link-local-only next hop. It reaches only a client that shares a connected subnet with the advertiser, or one whose next-hop mode already rewrote it to Ze's own address. Every other client gets a withdrawal and a warning line.

## Interactions

- Works with `bgp-nlri-*` family plugins that carry IPv6 NLRIs.

## Source

`main/internal/component/bgp/plugins/llnh/`
