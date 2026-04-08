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
            withdraw true;
        }
    }
}
```

See the [Healthcheck operator guide](../../operation/healthcheck.md) for the full configuration reference, FSM details, hook execution, IP management, and worked examples.

## Behaviour

Each configured probe runs a shell command at a fixed interval. After a configurable number of consecutive successes (rise), the probe transitions to UP. After consecutive failures (fall), it transitions to DOWN. The probe state drives the named watchdog group: UP announces the attached routes, DOWN withdraws them (or adjusts their MED when `withdraw` is false).

## Interactions

- Depends on `bgp` and `bgp-watchdog`. The engine starts both before this plugin.
- Drives watchdog groups that `bgp-watchdog` manages. Each probe maps to a named group.
- Supports hooks (on-up, on-down, on-change, on-disabled) for external side-effects.

## Source

`main/internal/component/bgp/plugins/healthcheck/`

## See also

- [Healthcheck operator guide](../../operation/healthcheck.md)
- [bgp-watchdog](../resilience/bgp-watchdog.md)
- [bgp](bgp.md)
