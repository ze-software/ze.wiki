> **Pre-Alpha.** This page describes behavior that may change.

This is the day-2 operator's quick reference for the `ze show` family. The full command list is in [reference/command-reference.md](../reference/command-reference.md). What follows is the ten you will type the most.

`ze show` is the read-only path. It cannot mutate state, which makes it the right thing to put in monitoring scripts and dashboards. The same commands work inside the interactive shell after `ze cli`, just without the `ze ` prefix.

## The ten most-used

```bash
ze show peer list                 # Brief peer list with state
ze show bgp summary               # The BGP summary table
ze show peer <name> detail        # Everything about one peer
ze show peer <name> capabilities  # Negotiated capabilities for one peer
ze show rib routes received <peer> [family]
ze show rib routes sent <peer> [family]
ze show rpki status               # RTR sessions and VRP counts
ze show warnings                  # Active operational warnings
ze show errors                    # Recent error events
ze show version                   # Version, build, plugin list
```

## peer list

Brief table for "is anything down right now".

```text
$ ze show peer list
NAME       REMOTE          AS       STATE
upstream   10.0.0.1        65001    ESTABLISHED
ixp        192.0.2.42      65010    ESTABLISHED
backup     10.0.0.2        65001    CONNECT
```

## bgp summary

The same shape network operators have been reading for thirty years.

```text
$ ze show bgp summary
NEIGHBOR        AS       UP        STATE          PFXRCVD
10.0.0.1     65001    2h13m     ESTABLISHED      947213
192.0.2.42   65010    18d4h     ESTABLISHED       12047
10.0.0.2     65001    -         CONNECT               -
```

## peer <name> detail

Everything Ze knows about one session, including capability negotiation, families, prefix counters, and timer state. Use it the moment a peer behaves oddly.

## rib routes received and rib routes sent

The Adj-RIB-In and Adj-RIB-Out, filterable by peer and family. Pipe through `| match` for a regex filter, `| count` for a row count, or `| json` for structured output.

```bash
ze show rib routes received upstream ipv4/unicast | count
ze show rib routes received upstream | match 192.0.2 | no-more
```

## rpki status, warnings, errors

`rpki status` shows your RTR session count, the cache server, and the VRP totals. `warnings` and `errors` query the operational report bus that the BGP reactor and the rest of the subsystems publish to. Warnings are state-based (something is wrong right now). Errors are events (something happened, with a timestamp). Both return JSON by default.

```bash
ze show warnings | json
ze show errors  | json
```

The login banner reads from the same bus and surfaces the active warnings when you connect.

## Pipes

The shell understands a small set of pipe operators borrowed from network OS shells.

| Pipe | Effect |
|---|---|
| `\| json` | Render the structured response as JSON. |
| `\| table` | Render as a table. |
| `\| match <regex>` | Drop rows that do not match. |
| `\| count` | Just the row count. |
| `\| no-more` | Disable paging for long output. |

## See also

- [Monitoring](monitoring.md) for live event streams and the auto-refreshing dashboard.
- [Command reference](../reference/command-reference.md) for every command and every flag.
- [CLI reference](../interfaces/cli.md) for the interactive shell, history, and tab completion.

> Adapted from [main/docs/guide/command-reference.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/command-reference.md) and [main/docs/features/cli-commands.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/features/cli-commands.md).
