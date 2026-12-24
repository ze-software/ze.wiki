> **Pre-Alpha.** This page describes behavior that may change.

Ze uses shared registrations to describe commands, plugins, environment variables and YANG schemas. Discovery commands read the metadata carried by this binary or by the running daemon. This avoids maintaining separate lists for each interface, but generated descriptions are only as accurate as their registrations, and authored guidance can still become outdated.

This is useful both to AI assistants discovering commands and to human operators inspecting the system.
<!-- source: internal/component/aihelp/aihelp.go -- Build -->
<!-- source: internal/plugins/env/env.go -- showAll -->

## The CLI is the API

The CLI and MCP use the same command catalog and daemon dispatcher. Availability depends on each command's registration: offline commands can have a different daemon path, interactive views require a terminal, and streaming-only commands are not offered on one-shot surfaces. Sharing a registry does not mean every CLI interaction has an equivalent MCP or HTTP operation.

The shared availability rule is [`AnswerSurface`](https://github.com/ze-software/ze/blob/main/internal/component/command/surface.go). Registering a daemon command can make it available through the supported interfaces without adding a separate MCP tool implementation.
<!-- source: internal/component/command/surface.go -- AnswerSurface -->

## Generating the machine-readable reference

```bash
ze help ai '|' json > ze-reference.json       # the whole agent reference
ze help command '|' json > ze-commands.json   # the command catalog alone
```

`ze help ai '|' json` assembles a machine-readable reference from the binary's plugin registry, YANG schemas and command registrations. Quote the pipe so that your shell passes it to Ze. Without `| json`, `ze help ai` prints an AI-oriented summary; `ze help ai all` includes the detailed listings, recipes and guidance. Generation removes a separately maintained list of definitions, not the possibility of incorrect descriptions or stale hand-written examples.
<!-- source: internal/plugins/help/help_ai.go -- aiHelpAnswer, renderAIHelpDocument -->
<!-- source: internal/component/aihelp/aihelp.go -- Build -->

The flag forms `ze help --ai`, `ze help ai --json` and `ze help command --json` are refused. An assistant connected over [MCP](mcp) can call `ze_reference` for the same reference data. The MCP result is a `content` array containing a `type: "text"` item whose `text` is JSON, not a native structured result object.
<!-- source: internal/plugins/help/help_ai.go -- renderAIHelpDocument -->
<!-- source: internal/component/mcp/tools.go -- toolHandlers, TextResult -->

## Runtime introspection commands

The discovery commands below inspect schemas, environment variables, plugins and the AI reference.

| Command | What it shows |
|---|---|
| `ze schema list` | Every registered YANG module. |
| `ze schema show <module>` | The full YANG content of a module. |
| `ze schema methods [module]` | Registered YANG RPC names, modules and summaries. |
| `ze schema events [module]` | Notifications declared by the registered YANG schemas, not an event subscription. |
| `ze schema handlers` | Which handler serves which YANG module. |
| `ze schema protocol` | Protocol version and wire format info. |
| `ze env list` | Every registered environment variable with its type and default. |
| `ze env list -v` | The same, plus the current value of each. |
| `ze env get <key>` | Full details of one environment variable. |
| `show plugin list` | Every plugin compiled into this binary: what it does, its address families, RFCs and capability codes, and the setup outcome its own `init()` recorded (`succeeded`, `soft-failure`, `hard-failure` or `unknown`) with the reason it gave. A plugin that recorded nothing is listed as `unknown`, never omitted. `show plugins` is gone. |
| `show plugin declarations [config <path>]` | What each plugin declares about its command surface: commands, pipe operations, and whether its code is in this binary or an external `bus { endpoint ... }` program. With `config <path>`, Ze runs each external program the file names in declare mode (`ZE_PLUGIN_MODE=declare`, `ze.plugin.query.timeout` default 5s), reads its declaration and applies the Stage 1 checks. With no daemon running, `ze show plugin declarations config <path>` runs those programs in your own process, as your user, so name only a file whose programs you trust. Every row carries one of six states: `declared`, `declared-none`, `no-answer`, `unstartable`, `timeout` or `not-judged`. |
| `show command catalog [filter <text>]` | Every command this binary carries, with grammar and summary (the daemon form of `ze help command`). |
| `show command reference [cli\|api\|mcp\|dispatch\|all]` | The agent reference built from this binary's registries (the daemon form of `ze help ai`). |
| `show event delivery` | Multi-namespace deduplicated bus delivery edges compiled from the running config, with each edge's origin (`written`, `inherited`, `registered`, `required`, or `dormant`). |
| `show config running\|source\|dump \| implied` | Print registered bus and default settings alongside what you wrote in configuration. |
| `ze thanks` / `show thanks list` | Third-party works compiled into this binary, scoped to active build tags, with version, license, copyright, reason, and source URL. |
| `ze thanks licence` / `show thanks licence` | Full license texts for third-party works carried by this binary, optionally narrowed to one work with `\| limit name "<work>"`. |
| `ze help ai` | AI-oriented summary. Use `all` for detailed authored guidance and registry listings, `'\|' json` for the machine-readable reference, or `api` for daemon API endpoints. |

The schema and environment commands above are registered by their [schema owner](https://github.com/ze-software/ze/blob/main/internal/component/config/yang/cli/) and [environment owner](https://github.com/ze-software/ze/blob/main/internal/plugins/env/register.go). Their local producers determine the output shown here.
<!-- source: internal/component/config/yang/cli/main.go -- cmdList, cmdShow, cmdMethods, cmdEvents, cmdHandlers, cmdProtocol -->
<!-- source: internal/plugins/env/env.go -- Run, cmdList, showAll, showOne -->
<!-- source: internal/plugins/help/help_ai.go -- aiHelpAnswer, renderAIHelpDocument -->

Inside a running `ze cli`, use `system command list` to list every command the daemon knows, builtin and plugin-declared, and `system command help name "<name>"` for a command's help.
<!-- source: internal/core/ipc/yang/ze-system-cmd.yang -- container command -->
<!-- source: internal/component/plugin/server/system.go -- handleSystemCommandList, handleSystemCommandHelp -->

`show command help "<name>"` looks up a named command across both builtins and plugins. `show command help`, `ze help command '|' json`, and `./le cli list` publish each command's `short-help` (one-line summary), `description` (full explanation), and unified `pipe-operations` list. Each entry in `pipe-operations` names its `source` (`generic`, `override`, `command`, or `alias`), `argument`, `available`, and `description`, matching Tab completion.

### Third-Party Credits

`ze thanks` lists every third-party work compiled into the running binary, and `ze thanks licence` prints their license texts. Both run locally without a daemon, and the daemon exposes the same data as `show thanks list` and `show thanks licence` (the licence command takes `| limit name "<work>"`) over CLI, SSH, Web, REST, gRPC, and MCP. Results are build-tag-scoped: Go modules appear when linked into the binary, and non-module assets (such as HTMX, Swagger UI, or ExaBGP encoders) appear only when their feature tags are compiled in. If a linked module lacks a credits record, it is listed as `not recorded` and the command exits non-zero.
<!-- source: internal/plugins/meta/yang/ze-command-meta-cmd.yang -- container command -->
<!-- source: internal/plugins/meta/cmd/help.go -- handleBgpCommandHelp -->

A plugin command declared `Hidden: true` is not offered in the completion, help and command lists governed by `AnswerSurface`. This is a discovery rule, not access control: a hidden command can still run when typed in full. Registry inventories can include hidden declarations.
<!-- source: internal/component/command/surface.go -- AnswerSurface, CommandRegistration -->
<!-- source: internal/le/cli/list/commandlist.go -- Collect -->

## Build-time verification

The same registration machinery powers a set of `./le` commands that keep the documentation and the code honest.

| Command | What it does |
|---|---|
| `./le repo inventory` | Project inventory covering plugins, YANG modules, RPCs, families, tests and package sizes. |
| `./le repo inventory \| json` | The same report rendered as JSON. |
| `./le cli list` | Registered commands grouped by verb, with paths, wire methods, registration sources and declared answer metadata. |
| `./le doc yang-contract command-contract` | Check that YANG command nodes and handlers are paired. |
| `./le doc yang-contract doc-drift` | Check the documentation claims covered by the drift gate against the registries, tree and operator catalog. |
<!-- source: internal/le/repo/inventory/register.go -- init -->
<!-- source: internal/le/cli/list/register.go -- init -->
<!-- source: internal/le/cli/list/commandlist.go -- Collect -->

The inventory reads committed `HEAD` with the declared Linux feature set, so it does not depend on the host or on uncommitted edits. Each plugin row carries the package that defines its engine function and the YANG files beside its registered module; a plugin that declares no module takes its files from its package's `yang/` directory. The public plugin catalog publishes both.

`./le doc yang-contract` also carries `usage-contract` (every command states its grammar in the model) and `help-shape` (every command node declares a summary).
<!-- source: internal/le/doc/yangcontract/actions.go -- actions, runContract, runDrift -->

The drift gate runs specific checks over named documents, published command surfaces and the pipe operator reference. It is useful evidence, not a guarantee that every flag, parameter, family claim or prose example in the documentation is correct. Its current coverage is in [`checker.run`](https://github.com/ze-software/ze/blob/main/internal/le/doc/yangcontract/drift.go).
<!-- source: internal/le/doc/yangcontract/drift.go -- run -->

## How the registration works

The self-describing reference is assembled from the registrations available to the binary. [`aihelp.Build`](https://github.com/ze-software/ze/blob/main/internal/component/aihelp/aihelp.go) collects CLI roots, YANG RPCs and notifications, builtin RPCs, dispatch keys, plugin metadata, families and configuration services. It returns an error if schema loading or reference assembly fails rather than publishing a partial reference as complete.
<!-- source: internal/component/aihelp/aihelp.go -- Build -->

Shared metadata can feed several interfaces, but it does not establish that every schema node has a working handler or that every description matches its behavior. The command-contract check tests node/handler pairing; interface availability follows the command's registration.
<!-- source: internal/le/doc/yangcontract/actions.go -- actions -->
<!-- source: internal/component/command/surface.go -- AnswerSurface -->

## Why this matters

Ze exposes a command surface that an AI assistant or script can discover at runtime. `ze help ai` combines registry-derived listings with authored context. MCP builds generated command-group tools from the live command list at `tools/list` time. YANG RPC input metadata supplies typed parameters where available; a group without typed parameters exposes a generic `arguments` string. Clients should discover the current tool inventory rather than assume fixed route tools exist.
<!-- source: internal/component/mcp/tools.go -- CommandLister, groupCommands, buildToolDef -->
<!-- source: internal/component/mcp/streamable_tools.go -- allTools -->

The fixed daemon tools are `ze_execute` and `ze_reference`. Generated command results, like the reference, are returned in MCP text content; that text can contain JSON. Shared registrations reduce duplicate interface definitions, but do not prove that every operator workflow is supported through MCP.
<!-- source: internal/component/mcp/tools.go -- toolHandlers, dispatchGenerated, run, answerResult, TextResult -->
<!-- source: internal/component/command/surface.go -- AnswerSurface -->

## See also

- [MCP](mcp) for the AI-facing transport that consumes this surface.
- [REST API](rest-api) for the HTTP surface.
- [Command reference](command-reference) for the long list.

> Adapted from [main/docs/features/introspection.md](https://github.com/ze-software/ze/blob/main/docs/features/introspection.md) and [main/docs/features/ai-first.md](https://github.com/ze-software/ze/blob/main/docs/features/ai-first.md).
