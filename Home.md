> **Unreviewed draft.** This wiki was authored in bulk and has not been reviewed. Expect inaccuracies. File corrections on the [issue tracker](https://github.com/ze-software/ze/issues).
>
> **Pre-Alpha.** APIs and config syntax will change without notice. The first release supports BGP and BMP on the kernel data plane. Every other capability ships Experimental. VPP and Fleet management work but are not supported in the first release. Containers ship in the default builds and have no maturity level yet.

**Ze is a network operating system with programmable routing.** It speaks BGP, manages interfaces, programs the FIB, and exposes one config tree over the CLI, Web UI, REST, gRPC, gNMI and MCP, with a read-only Looking Glass beside them. Everything beyond the engine is a plugin, in Go or any other language. Run it as a Linux service, in [Docker](docker), or as an immutable [gokrazy appliance](appliance).

Ze is the successor to [ExaBGP](https://github.com/Exa-Networks/exabgp). `ze exabgp plugin` runs unconverted ExaBGP scripts as external `bus { endpoint }` wrappers, and `ze exabgp migrate` converts ExaBGP config files.

## Where to start

| | |
|---|---|
| **[Try Ze](quick-start)** | First peer up in five minutes. |
| **[Install](install)** | Build from source, [Docker](docker), or binary. |
| **[Configure](overview)** | YANG model, atomic commits, rollback, hot reload. |
| **[Plugins](plugins)** | Every plugin shipped in-tree, by category. |
| **[Automate](mcp)** | MCP, REST, gRPC, gNMI, SSH. Pick your surface. |
| **[Test with an AI agent](ai-agent)** | `ze create agent skill` sets Claude Code or Codex up to use the Ze you installed. |
| **[Contribute](contributing)** | Build it, test it, send a patch. |

## What Ze looks like

The interactive CLI, with YANG-driven completion and a network OS workflow (edit, diff, commit, rollback).

![Ze CLI](images/cli.png)

The web UI, with macOS Finder-style column navigation and per-user draft sessions.

![Ze Web UI](images/web-ui.png)

The built-in Looking Glass, with live peer dashboard, route search, and a server-side SVG topology graph.

![Looking Glass peers](images/looking-glass-peers.png)

## Coming from ExaBGP

If you run ExaBGP today, the [ExaBGP migration guide](exabgp-migration) is the right entry point. `ze exabgp migrate` converts most setups, and `ze exabgp plugin` runs unconverted scripts as external `bus { endpoint }` wrappers. The [ExaBGP Migration Walkthrough](exabgp-migration-walkthrough) is the worked example end to end.

## Why Ze exists

Read [What is Ze](what-is-ze) for the five-minute version. The [comparison page](comparison) lines Ze up against FRR, BIRD, GoBGP, OpenBGPd, and ExaBGP.

## Project

[AGPL-3.0](https://github.com/ze-software/ze/blob/main/LICENSE). Source and development on [GitHub](https://github.com/ze-software/ze). Community on [Discord](https://discord.gg/T8s7CjPDne).

> Adapted from [main/README.md](https://github.com/ze-software/ze/blob/main/README.md).
