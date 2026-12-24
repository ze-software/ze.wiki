> **Pre-Alpha.** This page describes behavior that may change.

Deferred route announcement controlled by named watchdog groups. Pairs with the healthcheck plugin to drive announce and withdraw based on external service state.

## Category

Resilience.

## Configuration

Static routes attach to a watchdog group. The group is either announced (when UP) or withdrawn (when DOWN).

```text
policy {
    statement SERVICES-OUT {
        rule dns {
            when { prefix 10.0.0.1/32; }
            action accept;
        }
    }
}
bgp {
    router-id 192.0.2.1;
    session { asn { local 65000; } }
    peer upstream {
        connection { local { ip 192.0.2.1; } remote { ip 192.0.2.2; } }
        session    { asn { remote 65001; } }
        filter     { export { filters [ SERVICES-OUT ]; final deny; } }
        update {
            attribute { origin igp; next-hop self; }
            nlri      { ipv4/unicast add 10.0.0.1/32; }
            watchdog  { name hc-dns; withdraw true; }
        }
    }
}
```

An `update` block can stand at the `bgp`, group or peer level, and the three accumulate, so a watchdog route written once under `bgp` reaches every peer. An external peer needs the export policy: without one it is sent nothing (RFC 8212).

`withdraw` sets the route's initial state. With `withdraw true` the route stays held until the group is announced (by a healthcheck probe or `request bgp watchdog announce`). With `withdraw` omitted or `false`, the route is announced when the BGP session reaches Established, matching ExaBGP. A reload preserves the runtime state of an existing route; a newly added route uses its configured initial state.

## Behaviour

The plugin tracks a set of named watchdog groups, and announces or withdraws the routes of a group together. A [healthcheck](healthcheck) probe drives a group. When the probe goes UP it announces the group. When it goes DOWN, the probe's own `withdraw-on-down` leaf decides whether it withdraws the group or announces it again with another MED.

Multiple routes can share the same watchdog group. The group flips once, and every attached route updates together.

## Commands

| Command | Meaning |
|---|---|
| `request bgp watchdog announce <name> [med <n>] [peer <peer>] [if-exists]` | Announce the routes of a watchdog group. `med` replaces the MED of each route. |
| `request bgp watchdog withdraw <name> [peer <peer>] [if-exists]` | Withdraw the routes of a watchdog group. |
| `request bgp watchdog give <name> ...` | A process gives one route to a watchdog, sent now or held. The ExaBGP bridge uses it. |
| `request bgp watchdog forget <owner>` | Take every route the owner gave any watchdog off it, and withdraw the ones sent. |

`<peer>` is one peer address. Without it, or with `*`, the command acts on every peer that has the group. The words after the name can be in any order. To use a group whose name is a keyword, type `name` before it: `request bgp watchdog announce name med`.

If no selected peer has the group, Ze refuses the command and names the groups it knows. `if-exists` makes that case a success. A group that is already in the state you ask for is no error. `med` is refused for a group that holds routes a process gave, because Ze cannot change their MED. The state survives a reconnect.

A route attribute that does not parse is refused, and a given route the engine refuses answers an error rather than being held silently. A reload keeps each group's announce state and withdraws the routes of a removed group. Attaching the plugin to a running session does not repeat its peer-up announce.

## Metrics

Registered via `ConfigureMetrics` on the plugin registration. All are on the main Prometheus endpoint.

| Metric | Type | Meaning |
|---|---|---|
| `ze_watchdog_peers_up` | gauge | Watchdog peers with established sessions. |
| `ze_watchdog_route_announcements_total` | counter | Watchdog routes announced to peers. |
| `ze_watchdog_route_withdrawals_total` | counter | Watchdog routes withdrawn from peers. |

See [plugin metrics](go-plugins#prometheus-metrics) for the registration pattern.

## Interactions

- `bgp-healthcheck` drives watchdog groups from shell-command probes.
- Plugins can dispatch group state changes programmatically through the SDK.

## Source

`main/internal/component/bgp/plugins/watchdog/`

## See also

- [Healthcheck](healthcheck) for the probes that drive a group.
- [Route injection](route-injection) for announcing routes on demand.
- [Plugins](plugins) for the plugin catalogue.

> Adapted from [main/docs/guide/healthcheck.md](https://github.com/ze-software/ze/blob/main/docs/guide/healthcheck.md) and [main/docs/guide/command-reference.md](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md).
