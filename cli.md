> **Pre-Alpha.** This page describes behavior that may change.

The CLI is a network OS shell, not a Unix wrapper. You connect over SSH, you get tab completion driven by the YANG schema, and the workflow is the one operators of JunOS or Cisco IOS already know: edit, diff, commit, rollback. This is the long version of the [CLI tour](cli-tour).

## The three entry points

```bash
ze cli                              # Interactive shell
ze cli -c "peer list"               # One-shot command, exits after
ze show peer upstream detail        # Read-only query, safe in scripts
```

`ze cli` is the interactive path. `ze cli -c` runs a single command and exits, with a non-zero exit code on error so it composes with shell pipelines. `ze show` is the read-only subset: it cannot mutate state, which is exactly what you want in a monitoring script.

A handful of `ze show` subcommands run locally without touching the daemon at all (`version`, `bgp decode`, `bgp encode`, `env`, `schema`, `yang`, `data` (ls, cat, registered), `config` (dump, diff, history, ls, cat, fmt), `interface`). The rest go through the SSH server built into the Ze process.

## Connecting

The SSH server is part of the daemon. `ze init` walks you through username, password, host, and port the first time. Defaults are `127.0.0.1:2222` with an auto-generated ED25519 host key. Credentials live in the Ze database (`database.zefs`) with bcrypt-hashed passwords.

Override the host or port from the environment when you talk to a remote daemon:

```bash
export ZE_SSH_HOST=10.0.0.1
export ZE_SSH_PORT=2222
ze cli
```

## Commands

The full list lives in [reference/command-reference.md](command-reference). The most-used groups are these.

### Peer commands

```text
peer list
peer * show
peer <selector> teardown <code>
peer <selector> capabilities
peer <selector> pause
peer <selector> resume
set bgp peer <name> with <config>
del bgp peer <name>
bgp summary
```

The peer selector takes `*` (all peers), an exact IP, a peer name, an ASN (`as65001`), an IP exclusion (`!<IP>`), or a comma-separated list of IPs.

### Route and RIB commands

```text
peer <sel> update text <attrs> nlri <family> <op> <prefix>
peer <sel> update hex <hex>
rib routes received [peer] [family]
rib routes sent     [peer] [family]
rib clear-in        [peer] [family]
rib clear-out       [peer] [family]
rib inject  <peer> <family> <prefix> [attrs...]
rib withdraw <peer> <family> <prefix>
rib rpf <family> <source-addr>
```

`rib inject` takes a peer label, not a live session, so you can prime the Adj-RIB-In without anyone connected.

### Commit windows

The commit workflow lets you batch multiple route operations into one named transaction.

```text
commit start <name>
commit end <name>
commit eor <name>
commit rollback <name>
commit show <name>
commit withdraw <name>
commit list
```

### Config editor verbs

```text
deactivate <path>               # Mark a node inactive (kept in file, skipped at apply)
activate <path>                 # Clear inactive flag
insert <path> before <ref>      # Insert into an ordered list
rename <old> <new>              # Rename a keyed list entry
copy <src> <dst>                # Copy a keyed list entry
```

`deactivate` and `activate` work on both containers and leaf nodes. An inactive node is kept in the config file but skipped at apply time.

### Host, diagnostics, RPKI, monitor, daemon

```text
show host [cpu|nic|memory|dmi|thermal|storage|kernel|all]
show policy list                # BGP filter types and named instances
show policy chain <peer>        # Effective BGP filter chain for a peer
show policy-routes              # Policy-based routing rules (PBR)
show static                     # Static routes with BFD status
show bmp sessions               # BMP receiver sessions
show bmp peers                  # BMP monitored peers
show bmp collectors             # BMP sender collector status
show bmp rib                    # BMP monitored routes
show rr status                  # Route reflector running state
show rr peers                   # Route reflector peer states
rpki status
rpki cache
rpki roa
bgp monitor                     # Live event stream (see Monitoring)
bgp monitor peer <addr> event update direction received
daemon shutdown
route-refresh <family>
help
command-list
command-help <name>
```

## Pipes

The shell understands a small set of network OS pipe operators. They are not Unix pipes.

| Pipe | Effect |
|---|---|
| `\| json` | Render the structured response as JSON. |
| `\| table` | Render as a table. |
| `\| match <regex>` | Drop rows that do not match. |
| `\| count` | Just the row count. |
| `\| no-more` | Disable paging on long output. |

`| json` is the one that matters most for scripting. The output is the same JSON envelope every other Ze surface produces, so you can pipe it through `jq` and get the same fields you would see from the REST API.

## Interactive features

In `ze cli`, tab completion works on every position: command verbs, peer names, address families, log levels. History is persisted across sessions. Ctrl-C cancels the current command, Ctrl-D exits. The prompt reflects your current edit context (`ze[bgp peer upstream]#`).

## Signals

`ze signal` is the SSH-based control surface for the daemon process itself, separate from the in-shell commands above.

| Command | Effect |
|---|---|
| `ze signal reload` | Reload the on-disk config. |
| `ze signal stop` | Graceful shutdown without the GR marker. |
| `ze signal restart` | Graceful restart with the GR marker. |
| `ze signal status` | Dump daemon status. |
| `ze signal quit` | Goroutine dump and exit. |

The same actions are available as Unix signals: `SIGHUP` reloads, `SIGTERM` and `SIGINT` shut down gracefully, `SIGUSR1` triggers a status callback logged at Warn level via the structured logger, `SIGQUIT` dumps goroutines (mapped to `ze signal quit`).

## See also

- [CLI tour](cli-tour) for the five-minute version.
- [Show commands](show-commands) for the operator's day-2 quick reference.
- [Command reference](command-reference) for the long list.
- [Web UI](web-ui) for the same operations through a browser.

> Adapted from [main/docs/guide/cli.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/cli.md), [main/docs/features/api-commands.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/features/api-commands.md), and [main/docs/guide/operations.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/operations.md).
