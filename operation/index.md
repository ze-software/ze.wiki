> **Pre-Alpha.** This page describes behavior that may change.

This section is for the day-2 operator. You have Ze running, a few peers up, and you need to know what it is doing, how to watch it in real time, and how to restart it without dropping traffic.

## Pages

- [Starting and Stopping](starting-and-stopping.md). `ze init`, signals, systemd, health checks.
- [Show commands](show-commands.md). The ten most-used `ze show` invocations with example output. Points at the full command reference for the long tail.
- [Monitoring](monitoring.md). The live peer dashboard, the event stream, and the Prometheus metrics endpoint.
- [Logging](logging.md). Levels, backends, per-subsystem overrides, and runtime changes.
- [Operational Reports](operational-reports.md). `ze show warnings` and `ze show errors` from the in-process report bus.
- [Healthcheck](healthcheck.md). Service probes that drive announce and withdraw through watchdog groups.
- [MRT Analysis](mrt-analysis.md). The offline `ze-analyse` tool for RIPE RIS and RouteViews data.
- [Upgrade and Restart](upgrade-and-restart.md). Replace the binary, reload the config, or restart the daemon without dropping BGP sessions. Covers Graceful Restart, Long-Lived GR, and the `bgp-persist` plugin.

## See also

- [CLI reference](../interfaces/cli.md) for the interactive shell and its pipe operators.
- [Command reference](../reference/command-reference.md) for every command, flag, and exit code.
- [Peers](../configuration/bgp/peers.md) if you are still getting a session up.
