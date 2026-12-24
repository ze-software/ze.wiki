> **Pre-Alpha.** This page describes behavior that may change.

This section is for the day-2 operator. You have Ze running, a few peers up, and you need to know what it is doing, how to watch it in real time, and how to restart it without dropping traffic.

## Pages

- [Starting and Stopping](starting-and-stopping). `ze init`, signals, the stop drain that runs before sessions close, systemd, health checks.
- [Show commands](show-commands). The ten most-used `ze show` invocations with example output. Points at the full command reference for the long tail.
- [Monitoring](monitoring). The live peer dashboard, the event stream, and the Prometheus metrics endpoint.
- [Telemetry](telemetry). Configure the Prometheus endpoint: listeners, authentication, and the OS metrics.
- [Health Checks](health-checks). `ze doctor` before you start, `show health` and the report bus while Ze runs.
- [Production Diagnostics](production-diagnostics). Start from a symptom and find the command that explains it.
- [Logging](logging). Levels, backends, per-subsystem overrides, and runtime changes.
- [Operational Reports](operational-reports). `ze show warnings` and `ze show errors` from the in-process report bus.
- [Healthcheck](healthcheck). Service probes that drive announce and withdraw through watchdog groups.
- [MRT Analysis](mrt-analysis). Offline analysis of RIPE RIS and RouteViews MRT data with `./le mrt` (analyse, filter, convert, replay and serve MRT files).
- [Backup and Restore](backup-and-restore). Back up, restore, check and repair the store that holds credentials, keys and every committed config.
- [Audit Trail](audit). Who committed, discarded or reloaded, and every failed login, with secrets masked.
- [Upgrade and Restart](upgrade-and-restart). Replace the binary, reload the config, or restart the daemon. Covers Graceful Restart, Long-Lived GR, and the difference between process-memory reconnect replay and a daemon restart.

## See also

- [CLI reference](cli) for the interactive shell and its pipe operators.
- [Command reference](command-reference) for every command, flag, and exit code.
- [Peers](peers) if you are still getting a session up.
