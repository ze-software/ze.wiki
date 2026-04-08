> **Pre-Alpha.** This page describes behavior that may change.

This section is for the day-2 operator. You have Ze running, a few peers up, and you need to know what it is doing, how to watch it in real time, and how to restart it without dropping traffic.

## Pages

- [Starting and Stopping](operation/starting-and-stopping). `ze init`, signals, systemd, health checks.
- [Show commands](operation/show-commands). The ten most-used `ze show` invocations with example output. Points at the full command reference for the long tail.
- [Monitoring](operation/monitoring). The live peer dashboard, the event stream, and the Prometheus metrics endpoint.
- [Logging](operation/logging). Levels, backends, per-subsystem overrides, and runtime changes.
- [Operational Reports](operation/operational-reports). `ze show warnings` and `ze show errors` from the in-process report bus.
- [Healthcheck](operation/healthcheck). Service probes that drive announce and withdraw through watchdog groups.
- [MRT Analysis](operation/mrt-analysis). The offline `ze-analyse` tool for RIPE RIS and RouteViews data.
- [Upgrade and Restart](operation/upgrade-and-restart). Replace the binary, reload the config, or restart the daemon without dropping BGP sessions. Covers Graceful Restart, Long-Lived GR, and the `bgp-persist` plugin.

## See also

- [CLI reference](interfaces/cli) for the interactive shell and its pipe operators.
- [Command reference](reference/command-reference) for every command, flag, and exit code.
- [Peers](configuration/bgp/peers) if you are still getting a session up.
