> **Pre-Alpha.** This page describes behavior that may change.

Service healthcheck plugin with watchdog route control. Monitors service availability by running shell commands on a timer and drives BGP route announcement or withdrawal through watchdog groups.

## Category

Core.

## Configuration

Auto-loaded when a `bgp` block containing a `healthcheck` section is present. The config root is `bgp`.

```text
bgp {
    healthcheck {
        probe dns-check {
            command        "/usr/local/bin/check-dns.sh";
            interval       5;
            timeout        3;
            rise           3;
            fall           2;
            group          hc-dns;
            withdraw-on-down true;
        }
    }
}
```

See the [Healthcheck operator guide](healthcheck) for the full configuration reference, FSM details, hook execution, IP management, and worked examples.

## Behaviour

Each configured probe runs a shell command at a fixed interval. After a configurable number of consecutive successes (rise), the probe transitions to UP. After consecutive failures (fall), it transitions to DOWN. The probe state drives the named watchdog group: UP announces the attached routes, DOWN withdraws them (or adjusts their MED when `withdraw-on-down` is false, the default).

Probes start once startup is complete, not when the plugin is configured. A probe dispatches watchdog commands at the engine, and a dispatch frame written during the configure stage lands in the stream where the engine expects the stage-5 ready message, which kills the plugin for the rest of the process lifetime. This is the general rule for any plugin that dispatches at startup: do it from the all-plugins-ready callback, once the registries are frozen. See [Go plugins](go-plugins#the-lifecycle).

## Commands

| Command | Meaning |
|---|---|
| `show bgp healthcheck` | One row for each probe, with its ten fields. `\| status` and `\| summary` give shorter views. |
| `show bgp healthcheck \| limit name <name>` | The row of one probe. |
| `clear bgp healthcheck <name>` | Withdraw the current route, reset the FSM to INIT, and re-check once the withdraw is done. The reply can return before the withdraw has run. An error if the probe is DISABLED, and a reset that names no probe answers with the form that picks one. |

A reload applies probe changes without waiting for a running probe command to exit.

## Interactions

- Depends on `bgp` and `bgp-watchdog`. The engine starts both before this plugin.
- Drives watchdog groups that `bgp-watchdog` manages. Each probe maps to a named group.
- Supports hooks (on-up, on-down, on-change, on-disabled) for external side-effects.

## Source

`main/internal/component/bgp/plugins/healthcheck/`

## See also

- [Healthcheck operator guide](healthcheck)
- [bgp-watchdog](bgp-watchdog)
- [bgp](bgp)

> Adapted from [main/docs/guide/healthcheck.md](https://github.com/ze-software/ze/blob/main/docs/guide/healthcheck.md).
