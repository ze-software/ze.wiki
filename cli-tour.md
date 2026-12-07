> **Pre-Alpha.** This page describes behavior that may change.

The Ze CLI is a network-OS shell, not a Unix CLI bolted on top of a daemon. You connect over SSH, you get tab completion driven by the YANG schema, and the workflow is the one you would expect from a JunOS or Cisco operator: you edit, you diff, you commit, and you can roll back. This page is the five-minute tour. The full reference lives at [interfaces/cli.md](cli).

## Connecting

Ze does not have a separate management daemon. Every CLI access goes through the SSH server built into the Ze process. Once `ze start` is running, you have three ways to talk to it.

```bash
ze cli                                                      # Interactive shell
ze cli -c "show bgp peer"                                   # One-shot command
ze cli -c "show bgp peer | limit peer upstream | extensive" # Narrowed peer detail
ze show bgp                                                 # Read-only query, safe in scripts
```

The interactive shell (`ze cli`) is what you use day to day. `ze show` is the read-only path you put in monitoring scripts and dashboards because it cannot mutate state.

**Every command starts with its verb.** `show`, `clear`, `monitor`, `request`, `set`, and `delete` are the six, and the words after the verb are the YANG path. The bare forms that used to work without a verb (`bgp summary`, `system memory`, `daemon reload`) were removed from the command tree: the dispatcher answers `unknown command` for them. Write `show bgp`, `show system memory`, and `request reload`.

## A first session

Drop into the shell, list your peers, and look at one in detail.

```text
$ ze cli
ze# show bgp peer
NAME       REMOTE          AS       STATE
upstream   10.0.0.1        65001    ESTABLISHED
ixp        192.0.2.42      65010    ESTABLISHED

ze# show bgp peer | limit peer upstream | extensive
peer upstream {
    connection { remote { ip 10.0.0.1; } }
    session    { asn { remote 65001; } }
    state established
    uptime 2h13m
    capabilities [ four-octet-asn add-path route-refresh ]
}
```

Tab completion works on every position: command verbs, peer names, address families, log levels. Hit Tab twice to see the candidates.

A peer selector accepts a name, an address, an ASN (`as65001`), or a prefix. One resolver answers for every peer-scoped command, so a selector that works on one verb works on all of them. A destructive command that acts on ONE peer refuses a wildcard (`*`) and refuses an exclusion selector (`!edge1`, `!as65001`), because a set complement cannot name one target and its meaning would change the day you add another peer.

## Edit, diff, commit, rollback

This is the part that distinguishes Ze from a script-driven daemon. Configuration changes happen in a draft session that belongs to you. They are invisible to other users until you commit them, and they survive disconnection.

```text
ze# edit bgp peer upstream
ze[bgp peer upstream]# set timer receive-hold-time 180
ze[bgp peer upstream]# top
ze# diff
+ bgp peer upstream timer receive-hold-time 180
- bgp peer upstream timer receive-hold-time 90
ze# commit now
Commit successful.
```

If you mistype, `discard` throws away the draft. If you want a safety net for a remote change you might lock yourself out of, `commit confirmed <seconds>` runs a rollback timer: if you do not type `commit accept` within the window, Ze reverts. `commit` always takes a subcommand (`now`, `confirmed`, `accept`, `abort`, `verify`), so a bare `commit` is refused rather than applied.

```text
ze# commit confirmed 60
Commit applied. Auto-rollback in 60s if not confirmed.
ze# commit accept
```

`rollback 1` undoes the last commit. The archive keeps every committed config, so `rollback 5` is also legal, and you can `show archive` to see what is in the history.

## Pipes, JSON, and one-liners

The shell has a small set of pipe operators borrowed from network OS shells, not from Unix.

```text
ze# show bgp | json
ze# show bgp | summary
ze# show bgp peer | match upstream
ze# show log recent | match "error|warn"
ze# show bgp peer | count
ze# show bgp rib | received | limit peer upstream | count
ze# show system triage
```

`| json` is the one you will use most often, both interactively (to inspect a structure) and from scripts (to parse the output cleanly). `| summary` and `| peers` are pipe aliases on `show bgp`: fixed names for the aggregate fields and the peer rows, so you do not type the field list out. `| count` counts matching rows, and double quotes keep literal pipes or spaces inside one match value (`| match "a|b"`). `| no-more` disables paging when you want to dump a long table into a file. `| display <field>...` and `| fill` narrow or restore a table's columns. `| save <path>` writes the answer to a file and still shows it on screen.

`show system triage` returns a single-call live diagnostic snapshot covering health, doctor checks, errors, crashes, plugins, and recent reloads. Outside the shell, `ze thanks` prints the open-source credits list locally without a running daemon.

For automation, the one-shot form is what you want. `ze cli -c` runs a single command and exits, and `ze show` does the same for read-only queries. The exit code is non-zero on error, so you can chain it into shell pipelines without surprises.

## Where to go next

- The [web UI tour](web-ui-tour) shows the same operations through a browser.
- The [Configuration overview](overview) explains the YANG model that drives every prompt and form.
- The [CLI reference](cli) is the long version of this page.

> Adapted from [main/docs/guide/cli.md](https://github.com/ze-software/ze/blob/main/docs/guide/cli.md).
