> **Pre-Alpha.** This page describes behavior that may change.

`request container shell name <container>` opens a shell, or runs one program, inside a running container that Ze hosts. [Containers](containers) covers how to configure and run the container itself.

Container shells ship in the default daemon and appliance builds, with the rest of container support. They work on Linux only.

## Open a shell

From your own machine, ask SSH for a terminal with `-t`:

```bash
ssh -t router request container shell name web
```

Inside `ze cli`, run the command directly:

```text
request container shell name web
```

Without a `command`, Ze runs `/bin/sh`. Many small images do not contain one. Name a program that the image does have:

```text
request container shell name web command "/bin/bash"
```

Ze splits `command` into words itself. No host shell sees it.

## Run a command without a terminal

Without `-t`, SSH runs a piped session. Input, output, and error output stay separate, and SSH returns the program's exit status:

```bash
echo "id" | ssh router request container shell name web
ssh router 'request container shell name web command "/bin/echo hello"'
```

If a signal ended the program, the exit status is 128 plus the signal number.

## Which surface does what

| Surface | What you get |
|---------|--------------|
| SSH with a terminal (`ssh -t`) | Live shell, with window resizing and signals. |
| SSH without a terminal | Live piped session with an exit status. |
| `ze cli` | Live session on your terminal. |
| gRPC `ZeService.Session` | Live two-way stream, with or without a terminal. |
| REST, MCP, the web console, gRPC `ZeService.Execute` | One bounded run that returns a JSON record. |

A bounded run cannot hold a terminal, so give it a `command` or an `input`. It accepts up to 65,536 bytes of `input` and a `timeout` of 1 to 600 seconds (default 30). It keeps up to 1 MiB each of output and error output:

```bash
curl -X POST http://localhost:8081/api/v1/execute \
  -H "Authorization: Bearer alice:password123" \
  -H "Content-Type: application/json" \
  -d '{"command":"request container shell name web command \"/bin/sh -c id\"","params":{}}'
```

The record holds `exit-status` or `signal`, `stdout`, `stderr`, `truncated`, `timed-out`, and `duration`.

## Manage open sessions

```bash
ze show container session list
ze delete container session id <id>
```

The list shows each session's ID, container, user, surface, remote address, start time, and idle time. Deleting a session closes that session only. The container keeps running.

## Limits

Set these under `container shell`. New sessions use the new values. Running containers and open sessions are not affected.

```text
set container shell idle-timeout 900
set container shell absolute-timeout 28800
set container shell session-limit 4
```

| Setting | Range | Default | Meaning |
|---------|-------|---------|---------|
| `idle-timeout` | 30 to 86400 s | `900` | Ends a session with no input and no output for this long. Must not exceed `absolute-timeout`. |
| `absolute-timeout` | 60 to 86400 s | `28800` | Ends a session after this long, whatever its activity. |
| `session-limit` | 1 to 16 | `4` | Open sessions per container. |

The daemon also allows at most 16 open sessions across all containers. When Ze ends a live SSH session, it prints the reason, for example `session closed: idle timeout reached`.

## Security

- The audit log records the start and end of each session: the user, the remote address, the command, the outcome, and the byte counts. It never records what was typed or printed. See [Audit](audit).
- The process that enters the container runs from a sealed copy of `ze`, so a container cannot write back to the program on the host.
- Ze checks that the terminal a container hands over is a real one. It refuses anything else and reports `doctor-container-terminal-refused`.

## Troubleshooting

| Message | What to do |
|---------|------------|
| `program /bin/sh was not found or is not executable in the image` | Name a program that the image contains with `command`. |
| `has no /dev/pts mount configured` or `has no devpts mount at /dev/pts` | Run without a terminal and pass a `command`. |
| `container <name> is not running` | `ze request container restart name <name>` |
| `container <name> is disabled in the configuration` | `set container instance <name> enabled true` |
| `container <name> is waiting for its image` | `ze create container image reference <ref>` |
| `session limit reached` | List the sessions, then delete one that is no longer needed. |
| `doctor-container-session-process-survived` | A process outlived its session. `ze request container restart name <name>` ends it. |

## See also

- [Containers](containers) for configuration, images, networks, and logs.
- [Authorization](authorization) for who may run a command.
- [Audit](audit) for the audit log.
- [REST API](rest-api) and [gRPC API](grpc-api) for the programmatic surfaces.

> Adapted from [main/docs/guide/container-shell.md](https://github.com/ze-software/ze/blob/main/docs/guide/container-shell.md).
