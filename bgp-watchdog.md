> **Pre-Alpha.** This page describes behavior that may change.

Deferred route announcement controlled by named watchdog groups. Pairs with the healthcheck plugin to drive announce and withdraw based on external service state.

## Category

Resilience.

## Configuration

Static routes attach to a watchdog group. The group is either announced (when UP) or withdrawn (when DOWN).

```text
bgp {
    peer upstream {
        update {
            attribute { origin igp; next-hop self; }
            nlri      { ipv4/unicast add 10.0.0.1/32; }
            watchdog  { name hc-dns; withdraw true; }
        }
    }
}
```

When `withdraw true`, the route is announced on UP and withdrawn on DOWN. When `withdraw false`, the route is re-announced with a different MED instead of withdrawn.

`withdraw` also sets the route's initial state. With `withdraw true` the route stays held until the group is announced (by a healthcheck probe or `request bgp watchdog announce`). With `withdraw` omitted or `false`, the route is announced when the BGP session reaches Established, matching ExaBGP. Earlier builds ignored the configured value. A reload preserves the runtime state of an existing route; a newly added route uses its configured initial state.

## Behaviour

The plugin tracks a set of named watchdog groups. Each route attached to a group is held in a deferred state until the group becomes active. When the group flips to UP, the plugin dispatches the announce. When it flips to DOWN, the plugin dispatches the withdraw (or re-announce, depending on `withdraw`).

Multiple routes can share the same watchdog group. The group flips once, and every attached route updates together.

## Commands

| Command | Meaning |
|---|---|
| `request bgp watchdog announce <name>` | Announce the routes of a watchdog group to its peers. A MED override and a peer (address or `*`) can be given. |
| `request bgp watchdog withdraw <name>` | Withdraw the routes of a watchdog group, from one peer or `*`. |
| `request bgp watchdog give <name> ...` | A process gives one route to a watchdog, sent now or held. The ExaBGP bridge uses it. |
| `request bgp watchdog forget <owner>` | Take every route the owner gave any watchdog off it, and withdraw the ones sent. |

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
