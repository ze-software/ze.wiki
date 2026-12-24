> **Pre-Alpha.** This page describes behavior that may change.

The Ze CLI is a network-OS shell, not a Unix CLI bolted on top of a daemon. You connect over SSH, you get tab completion driven by the YANG schema, and the workflow is the one you would expect from a JunOS or Cisco operator: you edit, you compare, you commit, and you can roll back. This page is the five-minute tour. The full reference is the [CLI page](cli).

## Connecting

Ze does not have a separate management daemon. Every CLI access goes through the SSH server built into the Ze process. Once `ze start` is running, you have three ways to talk to it.

```bash
ze cli                                            # Interactive shell
ze cli -c "show bgp peer"                         # One-shot command
ze cli -c "show bgp peer | limit name upstream"   # One peer
ze show bgp                                       # Read-only query, safe in scripts
```

The interactive shell (`ze cli`) is what you use day to day. `ze show` is the read-only path you put in monitoring scripts and dashboards because it cannot mutate state.

**Every command starts with its verb.** `show`, `monitor`, `clear`, `request`, `set`, and `delete` are the ones you meet first, and the words after the verb name the subject. The bare forms that used to work without a verb (`bgp summary`, `system memory`, `daemon reload`) were removed, and the dispatcher refuses them. Write `show bgp`, `show system memory`, and `request reload`.

## A first session

Drop into the shell, list your peers, and look at one in detail. The prompt `ze>` means operational mode, where commands reach the running daemon.

```text
$ ze cli
ze> show bgp peer
ze> show bgp peer | limit name upstream
ze> show bgp peer | limit name upstream | capabilities
ze> show bgp peer | where state == established
```

Tab completion works on every position: command verbs, peer names, address families, log levels. Tab opens a menu when several words fit, and shows the long explanation of a command that is already complete. `?` explains the highlighted candidate.

On an action command such as `request peer <selector> refresh <family>`, the selector accepts a name, an address, an ASN (`as65001`), or a prefix. One resolver answers for every peer-scoped command, so a selector that works on one verb works on all of them. A destructive command that acts on ONE peer refuses a wildcard (`*`) and refuses an exclusion selector (`!edge1`, `!as65001`), because a set complement cannot name one target and its meaning would change the day you add another peer.

## Edit, compare, commit, rollback

This is the part that distinguishes Ze from a script-driven daemon. Configuration changes happen in a draft session that belongs to you. They are invisible to other users until you commit them, and they survive disconnection. Type `configure` to enter the editor. The prompt becomes `ze#`, and your account needs the `config enter` permission to get there.

```text
ze> configure
ze# edit bgp peer upstream
ze[bgp peer upstream]# set timer receive-hold-time 180
ze[bgp peer upstream]# top
ze# show | compare
ze# commit now
Configuration committed and reloaded
```

`show | compare` prints only the parts your draft changes. If you mistype, `discard all` throws away the draft, and `discard <path>` drops one part of it. If you want a safety net for a remote change you might lock yourself out of, `commit confirmed <seconds>` runs a rollback timer: if you do not type `commit accept` within the window, Ze reverts. `commit` always takes a subcommand (`now`, `confirmed`, `accept`, `abort`, `verify`), so a bare `commit` is refused rather than applied.

```text
ze# commit confirmed 60
ze# commit accept
```

Every committed config is kept. `show | history` lists the revisions with their numbers, and `rollback <N>` loads one of them back into your draft. Check it with `show | compare`, then `commit now`.

## Pipes, JSON, and one-liners

The shell has a small set of pipe operators borrowed from network OS shells, not from Unix.

```text
ze> show bgp | json
ze> show bgp | summary
ze> show bgp peer | match upstream
ze> show bgp peer | where uptime > 1h | sort uptime desc
ze> show log recent | match "link down"
ze> show bgp peer | count
ze> show rib bgp | limit peer upstream | received | count
ze> show host | cpu
ze> show system diagnostics
```

`| json` is the one you will use most often, both interactively (to inspect a structure) and from scripts (to parse the output cleanly). `| summary` gives a compact overview, `| status` gives the health of the subject, and `| get <field>` takes one branch of the answer. `| where` keeps the rows that pass a comparison, `| exclude` drops the rows that hold a text, and `| count` counts what is left. Double quotes keep literal pipes or spaces inside one match value (`| match "a|b"`). `| no-more` disables paging when you want to dump a long table. `| select <field>...` picks the columns, `| hide <field>...` drops some, and `| fill` brings the rest back. `| save <path>` writes the answer to a file and still shows it on screen.

`show system diagnostics` returns a single-call live snapshot for triage. Outside the shell, `ze thanks` prints the open-source credits list locally without a running daemon.

For automation, the one-shot form is what you want. `ze cli -c` runs a single command and exits, and `ze show` does the same for read-only queries. The exit code is non-zero on error, so you can chain it into shell pipelines without surprises.

## Where to go next

- The [web UI tour](web-ui-tour) shows the same operations through a browser.
- The [Configuration overview](overview) explains the YANG model that drives every prompt and form.
- The [CLI reference](cli) is the long version of this page.

> Adapted from [main/docs/guide/cli.md](https://github.com/ze-software/ze/blob/main/docs/guide/cli.md).
