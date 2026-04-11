> **Pre-Alpha.** This page describes behavior that may change.

This is the day-2 operator's quick reference for the `ze show` family. The full command list is in [reference/command-reference.md](command-reference). What follows is the ten you will type the most.

`ze show` is the read-only path. It cannot mutate state, which makes it the right thing to put in monitoring scripts and dashboards. The same commands work inside the interactive shell after `ze cli`, just without the `ze ` prefix.

## The ten most-used

```bash
ze show peer list                 # Brief peer list with state
ze show bgp summary               # The BGP summary table
ze show uptime                    # Uptime for every peer at a glance
ze show peer <name> detail        # Everything about one peer
ze show peer <name> capabilities  # Negotiated capabilities for one peer
ze show rib routes received <peer> [family]
ze show rib routes sent <peer> [family]
ze show interface brief           # Interface state one-liner (all interfaces)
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

## uptime

`ze show uptime` reports session uptime for every peer in one shot. Useful when the question is "which sessions bounced overnight" and you do not want to read fifty peer-detail blocks.

```text
$ ze show uptime
NAME       STATE          UPTIME
upstream   ESTABLISHED    2h13m
ixp        ESTABLISHED    18d4h
backup     CONNECT        -
```

## peer <name> detail

Everything Ze knows about one session, including capability negotiation, families, prefix counters, and timer state. Use it the moment a peer behaves oddly.

## rib routes received and rib routes sent

The Adj-RIB-In and Adj-RIB-Out, filterable by peer and family. Pipe through `| match` for a regex filter, `| count` for a row count, or `| json` for structured output.

```bash
ze show rib routes received upstream ipv4/unicast | count
ze show rib routes received upstream | match 192.0.2 | no-more
```

## interface brief

`ze show interface brief` is the one-liner view of every interface and its state. Drop the `brief` to get the long form. Add a name to focus on one interface; add `counters` to include the RX/TX counter block.

```text
$ ze show interface brief
NAME     STATE    MTU    IPv4              IPv6
lo       up       65536  127.0.0.1/8       ::1/128
eth0     up       1500   10.0.0.254/24     fe80::...
eth1     down     1500   -                 -

$ ze show interface eth0 counters
eth0 counters {
    rx { bytes 9 183 742 packets 18 914 }
    tx { bytes 4 318 005 packets  9 321 }
}
```

## Connectivity tests: resolve ping, resolve traceroute

`ze resolve ping` and `ze resolve traceroute` wrap the host's `ping` / `traceroute` and make them available inside the shell (and over the API) without needing a separate shell account on the router.

```bash
ze resolve ping 10.0.0.1
ze resolve ping --source 192.0.2.1 --count 5 --size 1500 10.0.0.1
ze resolve traceroute 10.0.0.1
ze resolve traceroute --source 192.0.2.1 10.0.0.1
```

| Flag | Subcommand | Purpose |
|---|---|---|
| `--source <addr>` | both | Bind to a specific local address. |
| `--count <N>` | `ping` | Number of probes. |
| `--size <bytes>` | `ping` | Payload size. |

`ping` has a 15-second wall-clock timeout, `traceroute` has 30 seconds. Both use context-based cancellation under the hood so they cannot stall the dispatcher indefinitely. Tab-completion walks YANG and suggests the known interfaces for the source address.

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

- [Monitoring](monitoring) for live event streams and the auto-refreshing dashboard.
- [Command reference](command-reference) for every command and every flag.
- [CLI reference](cli) for the interactive shell, history, and tab completion.

> Adapted from [main/docs/guide/command-reference.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/command-reference.md) and [main/docs/features/cli-commands.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/features/cli-commands.md).
