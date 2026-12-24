> **Pre-Alpha.** This page describes behavior that may change. Not for production use.

A transit customer edge router. Two upstream providers, one customer downstream, RPKI origin validation to drop Invalid routes at the door, and BGP Role (RFC 9234) to prevent accidental route leaks.

## Topology

```text
     +-----------+         +-----------+
     | Transit A |         | Transit B |
     | AS64501   |         | AS64502   |
     | 10.0.0.1  |         | 10.0.0.2  |
     +-----+-----+         +-----+-----+
           |                     |
           +----------+----------+
                      |
              +-------+-------+
              |   Ze Edge     |
              |   AS65000     |
              +-------+-------+
                      |
              +-------+-------+
              | Customer X    |
              | AS65100       |
              | 10.0.1.1      |
              +---------------+
```

Two eBGP sessions upstream, one eBGP session downstream. Ze enforces:

- RPKI validation on routes received from transit providers.
- BGP Role customer on the transit sessions and provider on the customer session.
- Prefix limits that match the expected table sizes.
- Sensible GR and timers.

## Configuration

```text
system {
    host edge-01;
}

bgp {
    router-id 10.0.0.100;
    session { asn { local 65000; } }

    rpki {
        cache-server 10.0.0.50 { port 323; trusted-network true; }
        action { invalid reject; }
    }

    group transit {
        session {
            capability {
                route-refresh enable;
                graceful-restart { short-lived { restart-time 120; } }
            }
            family {
                ipv4/unicast { prefix { maximum 1000000; } }
                ipv6/unicast { prefix { maximum 200000;  } }
            }
        }
        role {
            import customer;
            strict true;
        }
        filter {
            import { final accept; }
            export { final accept; }
        }

        peer transit-a {
            connection { remote { ip 10.0.0.1; } local { ip 10.0.0.100; } }
            session    { asn { remote 64501; } }
        }

        peer transit-b {
            connection { remote { ip 10.0.0.2; } local { ip 10.0.0.100; } }
            session    { asn { remote 64502; } }
        }
    }

    group customers {
        session {
            capability {
                route-refresh enable;
                graceful-restart { short-lived { restart-time 120; } }
            }
            family {
                ipv4/unicast { prefix { maximum 10000; } }
                ipv6/unicast { prefix { maximum 10000; } }
            }
        }
        role {
            import provider;
            strict false;
        }
        filter {
            import { final accept; }
            export { final accept; }
        }

        peer customer-x {
            connection { remote { ip 10.0.1.1; } local { ip 10.0.1.100; } }
            session    { asn { remote 65100; } }
        }
    }
}
```

Two groups: `transit` (where you are a customer of the remote side) and `customers` (where you are their provider). Each group sets the correct Role direction and the right prefix limits, and holds its own peers. Each also states an explicit `final` per direction: RFC 8212 lets an EBGP session establish without policy but exchange no routes. Replace `final accept` with the filters your agreements require. Because the `transit` group declares `role import customer`, the role plugin derives your providers from it and inserts the RFC 7454 upstream check on the customer sessions' import, so a customer route whose path carries a transit ASN is rejected with nothing to write (see [BGP role](configuration-bgp-role#the-upstream-check)).

No plugin is declared. The `bgp` section loads the RIB, RPKI, BGP Role and Graceful Restart, and each one receives the messages it needs from every peer.

## Verification

```bash
ze cli -c "show bgp | summary"
```

Every session should be ESTABLISHED. Prefix counts should make sense: around a million v4 from each transit, a few hundred or low thousands from the customer.

```bash
ze cli -c "show bgp peer transit-a | capabilities"
```

Look for Graceful Restart and BGP Role among the negotiated capabilities, and for ADD-PATH not negotiated (you do not need it for a customer edge).

```bash
ze cli -c "show bgp rpki | status"
```

Look for `"synced":true` and a non-zero VRP count. `"running":true` alone says only that a cache server is CONFIGURED. While `synced` is false ze holds no VRP set, so every prefix reads `not-found` and the default `not-found accept` action accepts it: the daemon looks like a healthy validating router and validates nothing.

```bash
ze cli -c "show rib bgp | limit peer transit-a | limit family ipv4/unicast | received | count"
```

The count should roughly match the global v4 table size. If it is much smaller, something is filtering upstream.

```bash
ze show warnings
```

This is where you catch the interesting operational problems: prefix threshold crossings, stale prefix limits, flapping or stuck sessions.

## What to watch

**RPKI Invalid counts.** `ze cli -c "show rib bgp | limit rpki invalid | count"` counts the routes validation marked Invalid, and `show rib bgp | hidden` lists the routes Ze holds back, with the reason `validation-ineligible`. A handful is normal. Thousands means something is wrong with your cache or with your transit provider.

**Role mismatches.** `ze show errors | jq '.errors[] | select(.code == "doctor-bgp-notification-sent")'` and look for subcode 11. If a transit session bounces with Role Mismatch, either the transit provider did not expect you to declare yourself as `customer`, or their role is misconfigured.

**Prefix threshold.** `ze show warnings` during full-table reconvergence. If you cross the warning threshold on a transit link, the report bus pushes a `doctor-bgp-prefix-threshold` warning and the login banner shows it.

## What could go wrong

**RPKI cache unreachable on startup.** The daemon starts normally but drops nothing, because the VRP count stays at zero. `show bgp rpki | status` reports `"synced":false` in that state, so monitor that field. Alternatively, set `rpki/action/not-found reject` during RPKI outages as a belt-and-braces measure (dangerous: drops everything until the cache comes back).

Routes that arrived before the first sync are NOT stranded on their arrival state. When the cache syncs, every tracked route is re-validated and the decision is applied to the routes already installed, so an Invalid one is removed then (RFC 6811 Section 4).

**RTBH announcements dropped as Invalid.** `action { invalid reject; }` on a session drops a /32 blackhole announcement, because a ROA for the covering block carries its maxLength at the aggregate and RFC 6811 makes the /32 Invalid on length alone. The symptom is a peer that reports the announcement as sent and a ze that installs nothing. Set `blackhole-exempt true` on the same session that names a blackhole community.

```text
peer transit-a {
    rpki {
        action { invalid reject; }
        blackhole-exempt true;
    }
    blackhole {
        communities blackhole;
        prefixes    192.0.2.0/24;
    }
}
```

The exemption is narrow: a wrong origin AS stays Invalid, and a prefix with no covering VRP is NotFound rather than Invalid. See [RPKI](rpki#keeping-a-blackhole-route-that-is-invalid-on-length-alone).

**Transit AS-path regex rejection.** If your policy is "reject routes whose path goes through AS X", define the regular expressions in a `policy { as-path-list <name> }`, test the list from a `policy { statement }` rule (`when { as-path <name>; }` with `action deny`), and name that statement in the peer's import `filters`. A list does not go in `filters` by itself: only a statement accepts or denies.

**Customer announcing more than you expect.** The customer's prefix maximum is 10,000 here. If they accidentally leak their full table, Ze tears down the session with Cease/MaxPrefixes. That is usually what you want, but it can be a surprise if the customer never hits that limit in normal operation.

**Missing community scrubbing on the customer ingress.** This config does not scrub customer communities. A real transit edge scrubs them on ingress to prevent control leakage. The `bgp-filter-community` plugin has a built-in leaf for it, so you do not need to write a filter, only to name the plugin's own in the import chain:

```text
group customers {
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

`scrub-own-ga` removes every inbound community whose Global Administrator is AS 65000, and `scrub-keep-function` is the carve-out for the function numbers customers are allowed to signal with. It is a keep-list, so an empty list keeps nothing. Ze refuses a peer that has these settings and no `bgp-filter-community:ingress` in its chain, because nothing would run them. Well-known communities are never reached, so a customer's `NO_EXPORT` or `BLACKHOLE` survives. See [community filters](community-filters#ingress-rules-from-the-rfcs).

## See also

- [BGP peers](peers) for the peer reference.
- [RPKI](rpki) for the full origin validation reference.
- [Community filters](community-filters) for the ingress scrub, the relation tag, and blackhole honoring.
- [BGP Role](configuration-bgp-role) for RFC 9234.
- [Graceful Restart](graceful-restart) for the restart-time story.
- [Operational reports](operational-reports) for `ze show warnings` and `ze show errors`.

> Adapted from [main/docs/guide/rpki.md](https://github.com/ze-software/ze/blob/main/docs/guide/rpki.md) and [main/docs/guide/bgp-role.md](https://github.com/ze-software/ze/blob/main/docs/guide/bgp-role.md).
