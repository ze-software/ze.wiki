> **Pre-Alpha.** This page describes behavior that may change. Not for production use.

Running Ze as an IXP route server. The scenario is the one every IXP route server addresses: a handful of member networks peer with the route server, the server forwards every received route to every other member (with policy), and nobody has to do N-by-N bilateral sessions. ADD-PATH is on so every downstream router can make its own best-path decision. RPKI origin validation rejects obviously wrong routes at the door.

## Topology

```text
                            +-----------------+
                            |    Ze Route     |
                            |  Server AS65000 |
                            |  192.0.2.254    |
                            +--------+--------+
                                     |
                 +-------------------+-------------------+
                 |                   |                   |
         +-------+------+    +-------+------+    +------+-------+
         | Member A     |    | Member B     |    | Member C     |
         | AS65001      |    | AS65002      |    | AS65003      |
         | 192.0.2.1    |    | 192.0.2.2    |    | 192.0.2.3    |
         +--------------+    +--------------+    +--------------+
```

Every member has one session with the route server. A member that negotiated ADD-PATH gets every path and chooses for itself. A member without ADD-PATH gets one path per prefix: the one the route server's own RIB elects.

## Configuration

```text
system {
    host ix-rs-01;
}

bgp {
    router-id 192.0.2.254;
    session { asn { local 65000; } }

    rpki {
        cache-server 192.0.2.100 { port 323; trusted-network true; }
        action { invalid reject; }
    }

    group members {
        session {
            rs-client true;
            capability {
                route-refresh enable;
                add-path { direction send/receive; }
                graceful-restart { short-lived { restart-time 120; } }
            }
            family {
                ipv4/unicast { prefix { maximum 1000000; } }
                ipv6/unicast { prefix { maximum 200000;  } }
            }
        }
        role {
            import rs;
            strict false;
        }
        filter {
            import { final accept; }
            export { final accept; }
        }

        peer member-a {
            connection { remote { ip 192.0.2.1; } local { ip 192.0.2.254; } }
            session    { asn { remote 65001; } }
        }

        peer member-b {
            connection { remote { ip 192.0.2.2; } local { ip 192.0.2.254; } }
            session    { asn { remote 65002; } }
        }

        peer member-c {
            connection { remote { ip 192.0.2.3; } local { ip 192.0.2.254; } }
            session    { asn { remote 65003; } }
        }
    }
}
```

The `members` group holds everything shared: capabilities, the role declaration, the family list and the filter policy. `rs-client true` makes each member a route-server client: Ze passes its attributes through unchanged and reads its control communities. The `filter` block matters: RFC 8212 lets an EBGP session establish without policy but exchange no routes, so each direction states an explicit `final`. The role inserts its OTC procedures and the RFC 7454 upstream check into these chains by itself (see [BGP role](configuration-bgp-role#filter-list-members-a-role-inserts)). Each peer is written inside the group, inherits from it, and states only its addresses and ASN.

No plugin is declared. The `bgp` section loads the route server, the received-route store it replays from, RPKI, BGP Role and Graceful Restart, and each one receives the messages it needs. Write a `bus` block only to narrow that. If you narrow a client's `bus` `send > to` list to one that names `bgp-rs`, name `bgp-adj-rib-in` too, or Ze refuses the commit.

## Verification

After `ze signal reload`:

```bash
ze cli -c "show bgp peer"
ze cli -c "show bgp | summary"
```

Every peer should reach ESTABLISHED. If any stays in ACTIVE, check connectivity (port 179) and the peer's ASN.

Check the negotiated capabilities on each session:

```bash
ze cli -c "show bgp peer member-a | capabilities"
```

Every member should have ADD-PATH `send/receive`, Graceful Restart, and the RS role negotiated. If ADD-PATH is missing, that member receives one elected path per prefix instead of all of them.

Check the RIB is forwarding:

```bash
ze cli -c "show rib bgp | limit peer member-a | limit family ipv4/unicast | received | count"
ze cli -c "show rib bgp | limit peer member-b | limit family ipv4/unicast | advertised | count"
```

The first command counts what member A sent, the second what member B was sent. Member B's count covers the routes of every other member, less what the filters removed.

Expose the Looking Glass:

```text
environment {
    looking-glass {
        enabled true;
        auth-mode open;
        server main { ip 0.0.0.0; port 8443; }
    }
}
```

Members use the Looking Glass to verify what the route server thinks it sees from them. `GET /lg/peers` gives the peer dashboard, `GET /lg/search?prefix=...` gives the route search.

## Policy notes

This configuration does not show per-member filters. A real IX route server applies at least:

- **Prefix sanity.** Reject bogons, reject routes longer than `/24` (v4) or `/48` (v6), reject a default route.
- **AS-path sanity.** Reject routes with known bad AS_PATH attributes.
- **Community scrubbing.** Strip communities the IXP owns to prevent members from injecting control communities.
- **RPKI Invalid dropping.** Already in this config via `action { invalid reject; }`.

Community scrubbing is a built-in leaf rather than a filter you have to write. `scrub-own-ga true` under `filter { ingress { community { } } }` removes every inbound community whose Global Administrator is the IXP's own ASN, and `scrub-keep-function` lists the function numbers members are allowed to signal with. It is a keep-list, so an empty list keeps nothing. The route-server control communities are the exception: on an `rs-client` session the scrub leaves them in place, so members can still steer their routes. See [community filters](community-filters#the-scrub-is-a-keep-list).

The scrub runs only where the import chain names `bgp-filter-community:ingress`. Ze refuses a peer that has the settings and not the filter.

```text
group members {
    filter {
        import {
            filters [ bgp-filter-community:ingress ];
            final accept;
        }
        ingress {
            community {
                scrub-own-ga        true;
                scrub-keep-function [ 100 200 ];
            }
        }
    }
}
```

Do NOT add a filter that rejects routes carrying `no-export`. Ze honors RFC 1997 on egress with no configuration and before any operator policy, so a route received carrying `NO_EXPORT` or `NO_ADVERTISE` reaches no external peer. Every route-server client is external.

The rest of the chain is implemented as policy plugins. The [redistribution](redistribution) page covers the mechanism. The specific filter set is deployment-specific: not every filter ships in-tree, and some deployments use external scripts for parts of the chain.

## Member control communities and blackholes

A member steers its own routes with the control communities the route server reads and removes: `0:<asn>` to keep a route away from one member, `<rs-asn>:<asn>` to send it only to the listed members, `<rs-asn>:0` to send it to none. The large communities `<rs-asn>:101:<asn>`, `<rs-asn>:102:<asn>` and `<rs-asn>:103:<asn>` prepend the route server's ASN one, two or three times toward that member. Every matched tag is removed before forwarding, so no member sees another member's steering. A member the announcement excludes still receives the WITHDRAWALS in the same UPDATE, so it never keeps a prefix the route server can no longer take back. See [bgp-rs](bgp-rs#control-communities).

For RFC 7999 blackhole honoring, the listen-range group is where the agreement is written: a session the group accepts has no `peer` block of its own.

```text
group ix {
    connection { remote { ip dynamic; range 192.0.2.0/24; } }
    blackhole  { prefixes 192.0.2.0/24; }
}
```

`prefixes` alone turns standard RTBH on for every member of the range and resolves the community to the well-known 65535:666. Ze installs a discard route for a covered prefix a member tags. See [community filters](community-filters#blackhole-honoring-rfc-7999).

With `action { invalid reject; }` in this config, add `blackhole-exempt true` to the same group, or every /32 blackhole is dropped as RPKI Invalid on length alone.

## What could go wrong

**Forgotten prefix limits.** Every family on every peer needs a `prefix { maximum }`. Ze refuses to start without them. Pick a generous number for full-table peers and a tight one for leaf customers.

**Missing ADD-PATH on a peer.** A member without ADD-PATH gets the one path the RIB elects for each prefix. When that path is withdrawn, the member is sent the best remaining path, or the withdrawal when none is left. If a member should see every path, check its negotiated capabilities.

**Next-hop rewriting.** The RFC 7947 route server model does not rewrite the next hop. Routes from member A keep member A's IP as the next hop, which is what downstream members expect at the IX LAN.

**Role strict mode off.** This config runs with `strict false` for the RS role. That is the right choice during a deployment where not every member has updated to announce the Role capability. Tighten it to `strict true` once every member has caught up.

**RPKI cache unreachable.** If the RPKI cache server is down, routes are fail-open after a 30-second validation timeout. Tune `validation-timeout` per your risk tolerance.

**Congestion.** Under heavy churn, the forwarding pool can congest. Watch `ze_bgp_pool_used_ratio` in Prometheus. Values above 0.8 in steady state mean you are close to congestion teardown for slow peers.

## See also

- [BGP peers](peers) for the peer reference.
- [ADD-PATH](add-path) for the capability that makes the route server useful.
- [Route reflection](route-reflection) for the deeper route server reference.
- [BGP Role](configuration-bgp-role) for the RFC 9234 rs role.
- [RPKI](rpki) for origin validation.
- [Looking Glass](looking-glass) for exposing the member-facing view.

> Adapted from [main/docs/guide/route-reflection.md](https://github.com/ze-software/ze/blob/main/docs/guide/route-reflection.md).
