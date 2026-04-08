> **Pre-Alpha.** This section describes behavior that may change.

Ze exposes the same engine through five different surfaces. They share one config tree, one set of YANG validators, one user database, and one set of commands. The surface you choose is the one that fits the operator or the script you are writing, not a different feature set.

The five are an interactive CLI over SSH, a browser-based web UI, a public Looking Glass, an MCP server for AI assistants, and a REST API for everything that does not fit the other four.

## Pages

- [CLI](cli.md). The interactive shell over SSH. Tab completion, pipe operators, edit/diff/commit/rollback.
- [Web UI](web-ui.md). HTTPS, Finder-style column navigation, per-user draft sessions, integrated CLI bar.
- [Looking Glass](looking-glass.md). Public, read-only peer dashboard and route lookup with a server-side SVG topology graph. Birdwatcher-compatible API for Alice-LG.
- [MCP](mcp.md). The Model Context Protocol server. Typed tools auto-generated from the command registry, plus `ze_execute` for arbitrary commands.
- [REST API](rest-api.md). HTTPS-based programmatic access. Same auth as the web UI.

## See also

- [CLI tour](../first-steps/cli-tour.md) and [Web UI tour](../first-steps/web-ui-tour.md) for the five-minute introductions.
- [Configuration overview](../configuration/overview.md) for the model these surfaces share.
