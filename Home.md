# Ze: a different take on networking

Ze is a programmable network engine written in Go, built as the successor to [ExaBGP](https://github.com/Exa-Networks/exabgp). At its core, Ze is a content-agnostic event bus -- BGP is a component, everything else is a plugin.

- Network OS workflow: CLI, SSH, Web UI -- one interface for humans, machines, and AI
- YANG-modeled configuration with hot reconfiguration, rollback, and commit confirmed
- Plugin architecture: 25 plugins, each self-contained with YANG schemas
- AI-ready: MCP transport, `ze help --ai`, self-describing commands
- ExaBGP compatibility: `ze config migrate` converts your existing setup
- AGPL-3.0, hosted on [Codeberg](https://codeberg.org/thomas-mangin/ze)

Ze is still under heavy development, but if you're an ExaBGP user, give it a try -- your existing scripts and configs work with `ze exabgp plugin` and `ze config migrate`.

## CLI

Interactive config editor with tab completion driven by YANG schemas. Network OS workflow: edit, diff, commit, rollback.

![Ze CLI](images/cli.png)

## Web Interface

HTTPS interface with macOS Finder-style column navigation. Every UI element generated from YANG schemas. Per-user draft sessions with inline diff review.

![Ze Web UI](images/web-ui.png)

## Looking Glass

Built-in public looking glass with live peer dashboard and route lookup.

![Looking Glass - Peers](images/looking-glass-peers.png)

Route search with AS path topology graph (server-side SVG, Sugiyama layout, pure Go). Birdwatcher-compatible REST API for Alice-LG integration.

![Looking Glass - Route Search](images/looking-glass-route-search.png)

## Chaos Testing

`ze-chaos` is a chaos testing orchestrator with a web dashboard for convergence tracking and property verification.

![Chaos Dashboard](images/chaos-dashboard-overview.png)

![Convergence Histogram](images/chaos-dashboard-convergence.png)

## Presentation

A [presentation](https://thomas.mangin.com/data/html/net-manchester-2026-04-presentation.html) about Ze was given at net:manchester in April 2026.
