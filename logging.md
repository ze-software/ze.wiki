> **Pre-Alpha.** This page describes behavior that may change.

Ze uses hierarchical, structured logging with runtime-configurable levels per subsystem. You set a base level, you override it for the subsystem you actually care about, and you do not restart the daemon to change either one.

## Levels

```text
disabled  no output
debug     detailed diagnostics (FSM transitions, wire events, plugin IPC)
info      informational messages (peer up/down, config reload)
warn      warnings and errors (default)
err       errors only
```

`warn` is the default for a reason: on a healthy daemon, `warn` should be silent. If you see `warn` output on a stable system, something is actually wrong. `info` is what you turn on when you want to watch peers coming up and going down without debug noise. `debug` is what you turn on when you are chasing a specific bug.

## Configuration

Three places can set a level, and the most specific one wins.

### In the config file

```text
environment {
    log {
        level        warn;
        backend      stderr;
        bgp.reactor  debug;
        bgp.routes   info;
        plugin.relay warn;
    }
}
```

The `level` leaf is the base. Every subsystem starts there. The other leaves are per-subsystem overrides. Subsystem names are hierarchical (`bgp.reactor`, `bgp.reactor.session`): setting a parent applies to every child. `ze.log.bgp=debug` turns debug on for every `bgp.*` subsystem at once.

### From the environment

```bash
export ZE_LOG=debug
export ZE_LOG_BGP_FSM=debug
export ZE_LOG_PLUGIN=info
```

Environment beats config file. Every notation is equivalent: `ze.log.bgp.fsm`, `ZE_LOG_BGP_FSM`, `ze_log_bgp_fsm`.

### At runtime

```bash
ze cli -c "request log level bgp.fsm debug"
ze cli -c "request log level bgp.reactor info"
ze cli -c "request log level bgp.reactor disabled"   # silence one subsystem
ze cli -c "show log levels"                          # show current levels
```

The levels are `debug`, `info`, `warn`, `err` and `disabled`. `disabled` silences the subsystem until a later `request log level` sets a level again. `show log levels` reports it as `disabled`, and a subsystem that started disabled through `ze.log.<subsystem>=disabled` is listed the same way, so the runtime command can turn it back on.

Runtime changes are the highest precedence. They last for the life of the process. On restart, the daemon falls back to the config file and environment.

### Recent entries

`show log recent` reads the daemon's in-memory ring of recent log entries. `level <debug|info|warn|err>`, `component <name>` and `count <n>` narrow it. The level filter used to match nothing at all, so every filtered query answered an empty list that read as an empty ring; it now selects the entries it names.

Each entry carries `timestamp`, `level`, `component` and `message`, with the record's structured fields in `attributes` (an object, or null when there are none). Logger-bound attributes, nested groups and resolved values are kept, JSON scalars stay typed, and redaction is preserved, so the reason for an error or a protocol rejection is in the same entry as its message rather than inferred from another line.

### Credentials stay out of the log

A password typed on a command line is not written to the CLI transcript on disk, and a URL carrying a username and password (a `ze init --from` source, for example) is logged with the credentials redacted. That includes the console of a machine being installed. A command that sets a secret leaf answers `set <leaf> /* SECRET-DATA */` rather than echoing the value back.

## Backends

```text
backend stderr      # default, color auto-detected on TTY
backend stdout
backend syslog
```

For syslog, set the destination:

```text
environment {
    log {
        level       info;
        backend     syslog;
        destination 10.0.0.100:514;
    }
}
```

## Plugin stderr relay

External plugins (separate processes) write to their own stderr. Ze captures that output and relays it through the same logging system, tagged with the subsystem `plugin.relay`. The relay has its own level, separate from the engine's base level.

```bash
export ZE_LOG_PLUGIN_RELAY=debug       # see everything
export ZE_LOG_PLUGIN_RELAY=disabled    # silence the plugin
```

The default relay level is `warn`, so plugins that write to stderr at `info` or below do not clutter the engine log.

The relay keeps the LAST line a plugin wrote. Ze attaches its own pipe to the child and drains it after reaping the process, with a bounded grace period, so a verdict written immediately before the plugin exits still reaches the log. A grandchild that holds the descriptor open cannot hold the drain open forever.

If the relay stops while the plugin still runs (a read error, a line longer than the scanner's limit), what the plugin writes to stderr is lost. ze then raises `doctor-plugin-stderr-relay-stopped`, which `ze doctor` reports with `ze request plugin restart <name>` as its fix.

A quoted value in a relayed line arrives decoded. The parser reads the escapes Go's structured logger wrote, so a backslash no longer doubles at every relay hop, and a value that ends in a backslash no longer runs the parser into the attributes after it.

A fatal diagnostic from a dying process goes to the real stderr rather than to the crash-capture pipe. Crash capture redirects `os.Stderr` into a pipe whose reader goroutine dies with the process, so a fatal message written there was lost. The last thing a dying process says now reaches the terminal.

## Subsystems

The full list is under `ze env list`. The ones you will touch most often:

| Subsystem | What it covers |
|---|---|
| `bgp.config` | Config parsing and loading. |
| `bgp.reactor` | Reactor event loop and peer management. |
| `bgp.reactor.peer` | Peer lifecycle and FSM transitions. |
| `bgp.reactor.session` | Session wire protocol. |
| `bgp.reactor.forward` | Per-peer forward worker pool. |
| `bgp.reactor.cache` | UPDATE cache, gap-based eviction. |
| `bgp.routes` | Route processing and announcements. |
| `bgp.filter` | Route filtering (AS loop, ORIGINATOR_ID). |
| `bgp.gr` | Graceful Restart marker handling. |
| `bgp.server` | TCP server and connection handling. |
| `plugin` | Plugin lifecycle and event delivery. |
| `plugin.manager` | Multi-plugin coordination and respawn. |
| `plugin.relay` | Plugin stderr relay to the engine log. |
| `web.server`, `web.auth` | Web UI. |
| `chaos` | Chaos fault injection. |

Setting a parent level applies to every child. `ze.log.bgp.reactor=debug` turns debug on for `bgp.reactor`, `bgp.reactor.peer`, `bgp.reactor.session`, `bgp.reactor.forward`, and `bgp.reactor.cache` in one go.

## Priority order

When you set overlapping things, the resolution order is:

1. Runtime CLI changes (highest precedence, lasts for the life of the process).
2. Environment variables (override config globally).
3. Config file.
4. Default (`warn`).

## Inspecting what is set

```bash
ze env list -v                      # every env var with current values
ze env get ze.log                   # details for one variable
ze cli -c "show log levels"         # runtime levels on the running daemon
```

## See also

- [Starting and stopping](starting-and-stopping) for the `-d` debug shortcut.
- [Operational reports](operational-reports) for `show warnings` and `show errors` (which are not log lines).
- [Command reference](command-reference) for every `ze env` subcommand.

> Adapted from [main/docs/guide/logging.md](https://github.com/ze-software/ze/blob/main/docs/guide/logging.md).
