> **Pre-Alpha.** This page describes behavior that may change.

A BGP peer in Ze is a named entry under `bgp { peer <name> { } }`. The name is a label you choose, not the peer's IP. You can rename it without losing state, you can refer to it from CLI commands by name, and you can group peers that share defaults under a `group { }` block.

This page covers the fields you need to bring up a session, the capabilities and address families you negotiate, prefix limits, and authentication. The configuration model is hierarchical, and most of the values can live at the global, group, or peer level.

## A minimal working peer

```text
bgp {
    router-id 192.0.2.1;
    local { as 65000; }

    peer upstream {
        remote { ip 10.0.0.1; as 65001; }
        family {
            ipv4/unicast { prefix { maximum 1000000; } }
            ipv6/unicast { prefix { maximum 200000; } }
        }
    }
}
```

That is a complete peer. The router ID and local AS are inherited from the BGP block, the remote IP and AS come from the peer's own `remote { }` container, and each address family carries its own prefix maximum. Ze will not start without those maximums (RFC 4486), and the migration from ExaBGP fills them in with a conservative default that you should adjust before you go anywhere near a full table.

## Required fields

After inheritance has been resolved, every peer must have these set somewhere in its parent chain.

| Field | Where it can live | Notes |
|---|---|---|
| `remote { ip }` | Peer | The peer's IP address. |
| `remote { as }` | Peer | The peer's AS. |
| `local { as }` | BGP, group, or peer | Your AS. |
| `local { ip }` | Suggested | Local bind address. `auto` lets Ze pick. |

If any required field is missing the validators reject the commit with a message naming the field.

## Peer types

The same `peer` block works for eBGP, iBGP, and route reflector clients. The difference is in the values, not in the syntax. eBGP is `local { as }` and `remote { as }` set to different ASNs. iBGP is the same ASN on both sides. A route reflector client adds the `cluster-id` and the reflector-side configuration described in the in-tree route reflection guide.

A peer can be passive (`connection { local { connect false; } }`), accept-only (`remote { accept true; }`), or both. The defaults initiate outbound and accept inbound, which is what you want for a normal eBGP session.

## Capabilities

Capabilities are configured under `capability { }` at any inheritance level. The most common ones are listed below; the full set is in the in-tree configuration guide.

```text
capability {
    asn4;                                # 4-byte ASN, RFC 6793, on by default
    route-refresh;                       # RFC 2918
    extended-message;                    # RFC 8654, 65535-byte messages
    graceful-restart { restart-time 120; }
}
role { import provider; }                # RFC 9234 BGP Role
```

`asn4` is on by default and you should not turn it off. `route-refresh` lets you ask the peer to re-send its full table without bouncing the session. `graceful-restart` is what keeps the RIB across a daemon restart and pairs with the `bgp-persist` plugin for the disk side. The `role` is configured at the peer level (not inside `capability`) as `role { import <role>; }`, and the values are `provider`, `customer`, `peer`, `rs`, and `rs-client`.

## Address families

Each family is a child of `family { }` and carries its own prefix limit.

```text
family {
    ipv4/unicast    { prefix { maximum 1000000; } }
    ipv6/unicast    { prefix { maximum 200000; } }
    ipv4/mpls-vpn   { prefix { maximum 500; } }
    l2vpn/evpn      { prefix { maximum 10000; } }
}
```

IPv4 and IPv6 unicast and multicast are built into the engine. Every other family (FlowSpec, EVPN, VPN, BGP-LS, MPLS labels, MUP, RTC, MVPN, VPLS) is provided by an `nlri` plugin and only available if the plugin is loaded. Run `ze --plugins` to see which families are registered.

## Prefix limits

Prefix limits are mandatory and are enforced per family per peer.

| Setting | Default | Behavior |
|---|---|---|
| `maximum` | required | Hard cap. Exceeded means the session is torn down with NOTIFICATION Cease/MaxPrefixes (subcode 1). |
| `warning` | 90% of `maximum` | Warning threshold. Logged and exported as a metric. |
| `teardown` | `true` | Tear down on exceed. Set `false` to warn-only and drop further NLRIs in the family. |
| `idle-timeout` | `0` | Seconds before automatic reconnect after a teardown. `0` means no reconnect. |

`ze resolve peeringdb max-prefix <ASN>` queries PeeringDB for each peer's ASN and updates the maximums automatically with a configurable margin. Review the change with `ze config diff` and commit it like any other edit.

## Authentication and TTL

```text
peer upstream {
    connection {
        md5 { password "shared-secret"; }
        ttl { set 255; max 254; }
    }
}
```

`connection { md5 { password } }` enables TCP MD5 (RFC 2385). `connection { ttl { set; max; } }` together implement RFC 5082 GTSM. TCP-AO is not implemented.

## Verification

```text
ze# peer list
NAME       REMOTE          AS       STATE
upstream   10.0.0.1        65001    ESTABLISHED

ze# peer upstream show
peer upstream {
    remote { ip 10.0.0.1; as 65001; }
    state established
    uptime 2h13m
    capabilities [ four-octet-asn add-path route-refresh graceful-restart ]
    families [ ipv4/unicast ipv6/unicast ]
    prefixes received 947213 / max 1000000
}

ze# peer upstream capabilities
```

`ze show peer <name> detail` is the long version. `ze show bgp summary` is the table view across all peers.

## Common problems

- Validation fails with "required field missing": one of `remote { ip }`, `remote { as }`, or `local { as }` is not set anywhere in the inheritance chain.
- Ze refuses to start with "prefix maximum required": every negotiated address family must have a `prefix { maximum }`. Add it.
- Session bounces immediately after Established: check `peer <name> show` for capability mismatches and the log for the peer's NOTIFICATION code.
- Session never makes it past Active: TCP is not getting through. Check `md5-password`, the source IP that `local { ip }` resolves to, and any `ttl-security` or firewall rules in the path.

## See also

- [Configuration overview](../overview.md) for the model and the commit workflow.
- [Quick start](../../first-steps/quick-start.md) for the shortest path to a session.
- [ExaBGP migration](../../first-steps/exabgp-migration.md) if you are converting an existing config.

> Adapted from [main/docs/guide/configuration.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/configuration.md) and [main/docs/features/bgp-protocol.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/features/bgp-protocol.md).
