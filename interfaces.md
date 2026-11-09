> **Pre-Alpha.** This section describes behavior that may change.

Ze exposes the same engine through several surfaces. They share one config tree, one set of YANG validators, one user database, and one set of commands. The surface you choose is the one that fits the operator or the script you are writing, not a different feature set.

They are an interactive CLI over SSH, a browser-based web UI, a public Looking Glass, an MCP server for AI assistants, a REST API and its gRPC counterpart for programs, and a gNMI server for model-driven management tools.

## Pages

- [CLI](cli). The interactive shell over SSH. Tab completion, pipe operators, edit/diff/commit/rollback.
- [Web UI](web-ui). HTTPS, Finder-style column navigation, per-user draft sessions, integrated CLI bar.
- [Looking Glass](looking-glass). Public, read-only peer dashboard and route lookup with a server-side SVG topology graph. Birdwatcher-compatible API for Alice-LG.
- [MCP](mcp). The Model Context Protocol server. Typed tools auto-generated from the command registry, plus `ze_execute` for arbitrary commands.
- [REST API](rest-api). HTTPS-based programmatic access. Same auth as the web UI.
- [gRPC API](grpc-api). The typed-RPC counterpart to the REST API, on the same API engine, with protobuf and gRPC reflection.
- [gNMI](gnmi). The YANG-modeled configuration over the gNMI protocol, for gnmic, Ansible, and network controllers. Disabled by default.
- [Introspection](introspection). Discovery commands that describe the commands, plugins, environment variables, and YANG schemas a binary or a running daemon carries.

## See also

- [CLI tour](cli-tour) and [Web UI tour](web-ui-tour) for the five-minute introductions.
- [Configuration overview](overview) for the model these surfaces share.
