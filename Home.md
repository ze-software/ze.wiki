> **Unreviewed draft.** This wiki was authored in bulk and has not been reviewed. Expect inaccuracies. File corrections on the [issue tracker](https://github.com/ze-software/ze/issues).
>
> **Pre-Alpha.** APIs and config syntax will change without notice. The core BGP engine works; many advanced features are incomplete.

**Ze turns a Linux server into a programmable network device.** It speaks BGP, manages interfaces, programs the FIB, and exposes one config tree over five surfaces (CLI, Web UI, Looking Glass, MCP, REST/gRPC). Everything beyond the engine is a plugin, in Go or any other language. A [gokrazy VM appliance](appliance) build is also available for locked-down, single-purpose deployments.

Ze is the successor to [ExaBGP](https://github.com/Exa-Networks/exabgp). Existing ExaBGP scripts run unchanged through the bridge plugin, and `ze config migrate` converts ExaBGP config files.

## Where to start

| | |
|---|---|
| **[Try Ze](quick-start)** | First peer up in five minutes. |
| **[Install](install)** | Build from source, [Docker](docker), or binary. |
| **[Configure](overview)** | YANG model, atomic commits, rollback, hot reload. |
| **[Plugins](plugins)** | Over 40 plugins shipped in-tree, by category. |
| **[Automate](mcp)** | MCP, REST, SSH, Looking Glass. Pick your surface. |
| **[Contribute](contributing)** | Build it, test it, send a patch. |

## What Ze looks like

The interactive CLI, with YANG-driven completion and a network OS workflow (edit, diff, commit, rollback).

![Ze CLI](images/cli.png)

The web UI, with macOS Finder-style column navigation and per-user draft sessions.

![Ze Web UI](images/web-ui.png)

The built-in Looking Glass, with live peer dashboard, route search, and a server-side SVG topology graph.

![Looking Glass peers](images/looking-glass-peers.png)

## Coming from ExaBGP

If you run ExaBGP today, the [ExaBGP migration guide](exabgp-migration) is the right entry point. `ze config migrate` converts most setups, and the bridge plugin runs the parts it cannot. The [ExaBGP Migration Walkthrough](exabgp-migration-walkthrough) is the worked example end to end.

## Why Ze exists

Read [What is Ze](what-is-ze) for the five-minute version. The [comparison page](comparison) lines Ze up against FRR, BIRD, GoBGP, OpenBGPd, and ExaBGP.

## Project

[AGPL-3.0](https://github.com/ze-software/ze/blob/main/LICENSE). Source on [GitHub](https://github.com/ze-software/ze) (development on [Codeberg](https://codeberg.org/thomas-mangin/ze)). Community on [Discord](https://discord.gg/ykJb8meS4). A [presentation](https://thomas.mangin.com/data/html/net-manchester-2026-04-presentation.html) given at net:manchester in April 2026.
