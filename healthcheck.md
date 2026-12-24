> **Pre-Alpha.** This page describes behavior that may change.

The Ze healthcheck monitors a service by running a shell command on a timer and controls BGP route announcement or withdrawal through a watchdog group. It is the successor to ExaBGP's `healthcheck.py`, integrated into the daemon instead of living alongside it.

The model is simple. You declare a probe. The probe runs a shell command every few seconds. After N consecutive successes, the probe is UP. After M consecutive failures, the probe is DOWN. Routes attached to the same watchdog group are either announced or withdrawn based on the state, or their MED is manipulated to shift traffic without withdrawing.

## A minimal working probe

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
    healthcheck {
        probe dns {
            command "dig @127.0.0.1 example.com +short";
            group hc-dns;
            withdraw-on-down true;
        }
    }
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

The probe runs `dig` every 5 seconds (the default interval). After 3 consecutive successes, `10.0.0.1/32` is announced. After 3 consecutive failures, it is withdrawn, because the probe sets `withdraw-on-down true`. An external peer needs the export policy: without one it is sent nothing (RFC 8212). The `bgp-healthcheck` plugin depends on `bgp-watchdog`, and both load automatically when any `healthcheck { }` block is present.

## Configuration reference

Every leaf goes under `bgp { healthcheck { probe <name> { ... } } }`.

| Leaf | Type | Default | Description |
|---|---|---|---|
| `command` | string | required | Shell command. Exit 0 is success, non-zero is failure. |
| `group` | string | required | Watchdog group name. Must be unique across probes. |
| `interval` | uint32 | 5 | Seconds between checks. 0 checks every `fast-interval` until the probe is UP or DOWN, then goes dormant. |
| `fast-interval` | uint32 | 1 | Seconds between checks during RISING and FALLING. |
| `timeout` | uint32 | 5 | Command timeout in seconds. Process group killed on timeout. |
| `rise` | uint32 | 3 | Consecutive successes before UP. |
| `fall` | uint32 | 3 | Consecutive failures before DOWN. |
| `withdraw-on-down` | bool | false | True: withdraw on DOWN/DISABLED. False: re-announce with `down-metric` / `disabled-metric`. |
| `disable` | bool | false | Admin disable. Probe enters DISABLED immediately. |
| `debounce` | bool | false | True: send a watchdog command only on a state change, not after every check. A command that failed is sent again after the next check. |
| `up-metric` | uint32 | 100 | MED value when UP. |
| `down-metric` | uint32 | 1000 | MED value when DOWN (only if `withdraw-on-down` is false). |
| `disabled-metric` | uint32 | 500 | MED value when DISABLED (only if `withdraw-on-down` is false). |

## Two modes

There are two ways to react when the probe goes DOWN, and picking between them is usually the first design decision.

**Withdraw mode** (`withdraw-on-down true`). Routes are announced when UP and withdrawn when DOWN or DISABLED. Traffic moves to whatever the upstream chooses as the next-best path. This is the right choice when you want traffic to actually go somewhere else.

**MED mode** (`withdraw-on-down false`, the default). Routes are always announced, but the MED changes. `up-metric` when UP, `down-metric` when DOWN, `disabled-metric` when DISABLED. Upstream routers prefer the lowest MED, so traffic shifts gracefully without a withdrawal. This is the right choice when you want soft failover rather than a hard withdrawal.

The mode is set on the probe. The `withdraw` leaf in the route's own `watchdog` block is something else: it only sets the route's initial state. With `withdraw true` the route is held until the probe announces it, and with `false` (the default) it is announced as soon as the session establishes, before the first check has decided anything. A group belongs to one probe, and one group can hold many routes.

## Virtual IP management

In internal mode, a probe can add and remove virtual IPs on a local interface alongside the route changes.

```text
probe dns {
    command "dig @127.0.0.1 example.com +short";
    group   hc-dns;
    ip-setup {
        interface lo;
        dynamic   false;
        ip        10.0.0.1/32;
        ip        10.0.0.2/32;
    }
}
```

With `dynamic false`, the IPs are added at probe startup and stay present across every state except EXIT. With `dynamic true`, the IPs are removed on DOWN and DISABLED and restored on UP. This feature is internal-mode only and is not available when the healthcheck runs as an external plugin.

## Hooks

Probes can fire shell commands on state changes.

```text
on-up       "curl -X POST http://notify/up";
on-down     "curl -X POST http://notify/down";
on-disabled "curl -X POST http://notify/disabled";
on-change   "logger -t healthcheck state=$STATE";
```

Each hook is a leaf-list, so multiple commands per event are allowed. Hooks run asynchronously with a 30-second timeout and a process-group kill on expiry, because runaway hook processes are a classic production hazard. `$STATE` is set to the current state name. State-specific hooks fire before `on-change`.

## FSM states

| State | Description |
|---|---|
| INIT | Initial state at startup. |
| RISING | Successes accumulating (count below `rise`). |
| UP | Service healthy. Routes announced with `up-metric`. |
| FALLING | Failures accumulating (count below `fall`). |
| DOWN | Unhealthy. Routes withdrawn, or re-announced with `down-metric`. |
| DISABLED | Admin disabled. Command not executed. |
| EXIT | Shutdown. Routes withdrawn, IPs removed. |
| END | State decided with `interval 0`, checks over. Routes and IPs left in place. |

With `interval 0`, the probe checks every `fast-interval` until it is UP or DOWN, then goes to END. A probe in END still counts as the state it decided. When that is DOWN, `show bgp healthcheck | status` answers `healthy` false and `ze show doctor` reports the probe. It runs no more checks, so run `clear bgp healthcheck <name>` after you repair the service.

## CLI commands

| Command | Description |
|---|---|
| `show bgp healthcheck` | One row per probe, with its ten fields. `\| status` and `\| summary` give shorter views. |
| `show bgp healthcheck \| limit name <name>` | The row of one probe. |
| `clear bgp healthcheck <name>` | Withdraw the current route, reset the FSM to INIT, and re-check once the withdraw is done. The reply can return before the withdraw has run. Fails if the probe is DISABLED. |

The answer is a row set, so `| count`, `| first`, `| last`, `| match`, `| where`, `| sort`, `| select` and `| fill` work on it. The rows come back in ascending probe name.

To announce or withdraw a group by hand, use `request bgp watchdog announce <name>` or `request bgp watchdog withdraw <name>`. See [Watchdog](bgp-watchdog#commands).

## When no peer has the group

If no peer has the group of a probe, Ze cannot announce or withdraw its routes, and `ze show doctor` reports the probe. Add the group to a peer, or correct `group`. The probe sends the refused command again after its next check (every `fast-interval` with `interval 0`) until it succeeds, so a group that a reload adds gets the state the probe is in. This holds with `debounce true` too.

## Migrating from ExaBGP

Ze's healthcheck replaces the ExaBGP `healthcheck.py` program. A few things change.

- Route attributes (communities, AS path, next-hop) are defined in the BGP config, not in the healthcheck config.
- MED override through a single watchdog group replaces per-state route definitions.
- Disabling a probe is `ze config set ... disable true`, not a file-poll mechanism.
- Hooks have a 30-second timeout. ExaBGP hooks could hang forever.
- Per-state community or AS-path variation is not supported. Use separate watchdog groups if you need it.

## See also

- [Operational reports](operational-reports) for `show warnings` and `show errors`.
- [Watchdog](bgp-watchdog) for the groups a probe drives.
- [BGP peers](peers) for the surrounding peer configuration.

> Adapted from [main/docs/guide/healthcheck.md](https://github.com/ze-software/ze/blob/main/docs/guide/healthcheck.md).
