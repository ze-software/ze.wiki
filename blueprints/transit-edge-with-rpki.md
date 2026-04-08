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
plugin {
    external rib         { run "ze plugin bgp-rib";         encoder json; }
    external adj-rib-in  { run "ze plugin bgp-adj-rib-in";  encoder json; }
    external rpki        { run "ze plugin bgp-rpki";        encoder json; }
    external role        { run "ze plugin bgp-role";        encoder json; }
    external gr          { run "ze plugin bgp-gr";          encoder json; }
}

system {
    host edge-01;
}

bgp {
    router-id 10.0.0.100;
    local { as 65000; }

    rpki {
        cache-server 10.0.0.50 { port 323; }
        policy { invalid-action reject; }
    }

    group transit {
        capability {
            asn4;
            route-refresh;
            graceful-restart { restart-time 120; }
        }
        role {
            import customer;
            strict true;
        }
        family {
            ipv4/unicast { prefix { maximum 1000000; } }
            ipv6/unicast { prefix { maximum 200000;  } }
        }
        process rib         { receive [ update state ]; send [ update ] }
        process adj-rib-in  { receive [ update state ] }
        process rpki        { receive [ update ] }
        process gr          { receive [ state eor ] }
    }

    group customers {
        capability {
            asn4;
            route-refresh;
            graceful-restart { restart-time 120; }
        }
        role {
            import provider;
            strict false;
        }
        family {
            ipv4/unicast { prefix { maximum 10000; } }
            ipv6/unicast { prefix { maximum 10000; } }
        }
        process rib         { receive [ update state ]; send [ update ] }
        process adj-rib-in  { receive [ update state ] }
        process rpki        { receive [ update ] }
        process gr          { receive [ state eor ] }
    }

    peer transit-a {
        inherit transit;
        remote { ip 10.0.0.1; as 64501; }
        local  { ip 10.0.0.100; }
    }

    peer transit-b {
        inherit transit;
        remote { ip 10.0.0.2; as 64502; }
        local  { ip 10.0.0.100; }
    }

    peer customer-x {
        inherit customers;
        remote { ip 10.0.1.1; as 65100; }
        local  { ip 10.0.1.100; }
    }
}
```

Two groups: `transit` (where you are a customer of the remote side) and `customers` (where you are their provider). Each group sets the correct Role direction, the right prefix limits, and the plugin bindings.

## Verification

```bash
ze cli -c "bgp summary"
```

Every session should be ESTABLISHED. Prefix counts should make sense: around a million v4 from each transit, a few hundred or low thousands from the customer.

```bash
ze cli -c "peer transit-a capabilities"
```

Look for `graceful-restart: yes`, `bgp-role: yes` with the role pair `(provider, customer)`, and ADD-PATH not negotiated (you do not need it for a customer edge).

```bash
ze cli -c "rpki status"
```

Look for a non-zero VRP count and an established RTR session. If the count is zero, RPKI is not actually validating anything.

```bash
ze cli -c "rib routes received transit-a ipv4/unicast | count"
```

The count should roughly match the global v4 table size. If it is much smaller, something is filtering upstream.

```bash
ze show warnings
```

This is where you catch the interesting operational problems: prefix threshold crossings, RPKI stale warnings, session drops that did not exchange a NOTIFICATION.

## What to watch

**RPKI Invalid counts.** `ze show errors | jq '.errors[] | select(.code == "rpki-invalid")'` surfaces the Invalid drops. A handful per day is normal. Thousands means something is wrong with your cache or with your transit provider.

**Role mismatches.** `ze show errors | jq '.errors[] | select(.code == "notification-sent")'` and look for subcode 11. If a transit session bounces with Role Mismatch, either the transit provider did not expect you to declare yourself as `customer`, or their role is misconfigured.

**Prefix threshold.** `ze show warnings` during full-table reconvergence. If you cross the warning threshold on a transit link, the report bus pushes a warning and the login banner shows it.

## What could go wrong

**RPKI cache unreachable on startup.** The daemon starts normally but drops nothing, because the VRP count stays at zero. Monitor `ze show warnings` for the RPKI health state. Alternatively, set `rpki/policy/not-found-action reject` during RPKI outages as a belt-and-braces measure (dangerous: drops everything until the cache comes back).

**Transit AS-path regex rejection.** Ze does not do AS-path regex today. If your policy is "reject routes whose path goes through AS X", the filter-community plugin does not cover it. You need a custom plugin. Until it is written, put an explicit static deny at your upstream.

**Customer announcing more than you expect.** The customer's prefix maximum is 10,000 here. If they accidentally leak their full table, Ze tears down the session with Cease/MaxPrefixes. That is usually what you want, but it can be a surprise if the customer never hits that limit in normal operation.

**Missing community scrubbing on the customer ingress.** This config does not include a community-scrub filter. A real transit edge would scrub customer communities on ingress to prevent control leakage. The `filter-community` plugin does this; the specific filter set is deployment-specific.

## See also

- [BGP peers](../configuration/bgp/peers.md) for the peer reference.
- [RPKI](../configuration/rpki.md) for the full origin validation reference.
- [BGP Role](../configuration/bgp/bgp-role.md) for RFC 9234.
- [Graceful Restart](../configuration/bgp/graceful-restart.md) for the restart-time story.
- [Operational reports](../operation/operational-reports.md) for `ze show warnings` and `ze show errors`.
