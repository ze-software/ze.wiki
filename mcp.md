> **Pre-Alpha.** This page describes behavior that may change.

The MCP server lets an assistant invoke Ze's daemon commands through the [Model Context Protocol](https://modelcontextprotocol.io). Clients discover tools from the running daemon. Typed inputs are available where command metadata supplies them; other generated groups take an `arguments` string. The caller's permissions and the command's supported surface still apply, so an interactive CLI view is not automatically a one-shot MCP operation.

To set a coding agent such as Claude Code or Codex up to use Ze, see [Use Ze with an AI agent](ai-agent).

## Starting the server

```bash
ze start --mcp 8080                # start from the stored config; run `ze init` first
ze start config.conf --mcp 8080    # start from a config file
```

```text
environment {
    mcp {
        enabled true;
        auth-mode secret;
        secret replace-with-a-private-secret;
        server main {
            ip   127.0.0.1;
            port 8080;
        }
    }
}
```

The default listener is `127.0.0.1:8080`. That is deliberate: MCP is local-only unless you explicitly override it with `ze.mcp.listen=ip:port`. A `server` entry that omits `port` binds the YANG default, `8080`; one that omits `ip` binds `127.0.0.1`; an `mcp` block with no `server` entry at all binds `127.0.0.1:8080`. A shared secret comes from the `secret` leaf in the config, the `ze.mcp.secret` environment variable (`ZE_MCP_SECRET` in a shell), or the `--mcp-token` flag. The flag and the variable win over the config, and a secret in a flag can show in the process list. The auth mode and secret in the `environment mcp` block apply whichever way you start the server. A port flag alone supplies no credential.

## Authentication and remote access

| Leaf under `environment mcp` | Meaning |
|---|---|
| `bind-remote` | Allow a non-loopback `server` address. Authentication is then required. |
| `auth-mode` | `none`, `secret` (one shared `secret`), `secret-list` (named `identity` entries, each with its own `secret` and `scope` list), or `oauth`. A `secret` with no `auth-mode` selects `secret`. With neither, Ze uses `none`. |
| `allow-from`, `deny-from` | Client addresses that may, or may not, connect. Refusals are counted in `ze_mcp_source_refused_total`. They add to authentication and TLS, and replace neither. See [source access lists](source-access-lists). |
| `oauth { authorization-server; audience; required-scopes; }` | Validate JWT access tokens issued by an external authorization server. |
| `tls { cert; key; }` | Serve the endpoint over native TLS. |

**`none` and `secret` are not read-only.** These callers have no user name. On a router where no authorization profile is defined or named, which includes a router with only the `ze init` account, they can run every command except the ones that need an explicit grant, commands that change the router included. Once a profile is in use, Ze refuses them every command. To limit callers, use `secret-list` with a scope for each identity:

```text
environment {
    mcp {
        enabled true;
        auth-mode secret-list;
        identity alice { secret <alice-secret>; scope [ mcp.read mcp.write ]; }
        identity bob   { secret <bob-secret>; scope [ mcp.read ]; }
    }
}
```

Callers of `secret-list` and `oauth` have a name. Once authorization is in use, Ze judges them as the local user of that name: create that user with a `profile`, or every command is refused. Scopes only narrow what the profile allows.

After 10 refused secrets in a minute from one client, Ze answers that client HTTP `429` with `Retry-After`, even when the secret is right. A loopback client is never limited.

Naming either `tls cert` or `tls key` asks for TLS, and MCP serves TLS or nothing. It never falls back to plain text. A non-loopback listener requires both authentication (`auth-mode` `secret`, `secret-list`, or `oauth`) and TLS (`tls cert` and `tls key`). If a listener fails validation, is exposed off loopback without auth and TLS, or has unreadable or mismatched TLS files, Ze leaves only the failing MCP listener down and logs an error with the fix under `doctor-service-not-started`. Safe addresses and the rest of the daemon keep running. `ze config validate` and `ze doctor` report the same refusal and fix before startup. Correct the file or the leaf, then restart Ze. See [System](system) for the same rule on gNMI.

With `auth-mode secret-list`, an identity with a `scope` list may call only what those scopes grant. **An empty or omitted `scope` list sets no scope restriction**, so give a reader `scope [ mcp.read ]` explicitly. Supported scopes are `mcp.read` (read-only commands, `ze_reference`, and `ze://diagnostics`), `mcp.write` (commands that change state and provider tools), and `mcp.admin` (all tools, including handcrafted tools with no separate scope rule). `mcp.write` does not include `mcp.read`, so an identity that reads and writes must list both. Any piped command using `| save`, and any unrecognized command, requires `mcp.write`. A missing scope returns HTTP 403 with OAuth error code `insufficient_scope` and the required scope name. An OAuth token without a configured `required-scopes` entry gets HTTP 401 with the same code.

With `auth-mode oauth`, `iss` and `aud` must equal the configured `authorization-server` and `audience` exactly: Ze does not normalise case, ports, path escaping or a trailing slash. Discovery fetches `/.well-known/oauth-authorization-server` inserted before the issuer's path (RFC 8414), over HTTPS only, and the listener does not start if discovery or key loading fails. The JWKS is cached for 15 minutes. Tokens are validated locally, so revoking one at the authorization server does not revoke it in Ze immediately.

Ze publishes its RFC 9728 protected-resource metadata at the well-known suffix inserted between the host and the path of `audience`. An audience of `https://mcp.example/mcp` publishes at `https://mcp.example/.well-known/oauth-protected-resource/mcp`, and the 401 challenge names that URL in `resource_metadata`. Set `audience` to the URL clients use for the endpoint, because a client checks the published `resource` against it. The `resource` value keeps the configured spelling and never comes from the request's Host header.

### What a reload can change

A reload can move MCP listen addresses. Authentication, OAuth discovery settings and TLS material are fixed when the listener starts, and a reload that changes any of them, even a secret rotation within the same auth mode, is refused with `mcp authentication or TLS settings cannot change while running; restart ze to apply them`. When the config decided at boot whether MCP runs, flipping `enabled` is refused too, with `mcp enabled cannot change while running`. A daemon started with `--mcp` is not judged on `enabled`. A secret supplied by flag or environment keeps its precedence over the config-file secret, and removing the whole `mcp` block leaves the running listener and its credentials in place.

## The tools

Two tools are fixed: `ze_execute` and `ze_reference`. Generated tool groups read the live command list at `tools/list` time. Groups with named actions expose an `action` enum, and YANG RPC input metadata supplies typed parameters where available. For example, `ze_show_system` exposes action `diagnostics` alongside the other system diagnostics. External plugins that declare `-cmd` and `-api` YANG modules at startup surface automatically as typed MCP tools in the same catalog. Discover the current names and schemas rather than assuming a route-specific tool exists.

| Tool | Description |
|---|---|
| `ze_execute` | Dispatch a supported daemon command string with the caller's permissions. |
| `ze_reference` | Reference assembled from this binary's registries and schemas; the same JSON data as `ze help ai '|' json`. |
| Generated groups | Names, actions and input schemas discovered through `tools/list`. |

A command marked `ze:hidden` in YANG, or under a node that is, reaches no tool list, as it reaches no completion, help or [REST](rest-api) command list.

When Ze cannot build one tool's definition, `tools/list` does not return the list without it. It answers JSON-RPC error `-32603` (internal error) naming the tool and why its input schema cannot be written as JSON, so a client sees no tool at all rather than an incomplete list that looks complete. No command Ze registers causes this today; if you see it, report the full message at <https://github.com/ze-software/ze/issues>.

Pipe chains are honored on MCP. `ze_execute` accepts piped command lines directly, and every generated tool accepts an optional structured `pipe` array of ordered `{"name": "...", "args": [...]}` stages (omit `args` when the stage takes no argument). Filters are `limit` stages that name a key and a value, for example `pipe: [{"name": "limit", "args": ["plugin", "bgp"]}, {"name": "summary"}]`. Each stage name must be one of the command's registered pipe operations. A refused argument or pipe name lists the accepted values and ends with a `fix:` line. See [REST API](rest-api#refused-commands).

`ze_execute` uses the daemon command grammar. Offline commands may have a different daemon path, and interactive or streaming-only operations are not automatically equivalent MCP calls. Notification metadata in `ze_reference` describes the schema and does not provide an event subscription.

## A typical flow

An assistant connected through MCP can:

1. Read `tools/list` and call `ze_reference` to discover this daemon's commands.
2. Call `ze_execute` with `show bgp peer` to inspect configured peers.
3. Call `ze_execute` with `send bgp * update text origin igp next-hop 10.0.0.1 nlri add 10.0.0.0/24` to announce a route.
4. Call `ze_execute` with `show rib bgp | limit peer peer1 | limit family ipv4/unicast | advertised` to inspect the routes advertised to that peer.
5. If withdrawal is needed, use the current `send bgp` withdrawal grammar through `ze_execute`, rather than assuming a `ze_withdraw` tool exists.

Current tool results use MCP text-content envelopes. JSON references and rendered command data are carried in that text; clients should not assume every tool returns a separate typed result object.

## Generating an AI command reference

`ze help ai` prints a summary. Use `all` for detailed listings and maintained guidance, or pipe to `json` for the registry-derived reference. The pipe is quoted so your shell passes it to Ze:

```bash
ze help ai all
ze help ai '|' json > ze-commands.json
ze help ai api                      # daemon RPCs, update syntax, families and plugins
```

Listings read this binary's registrations and schemas. Descriptions can still be wrong, and recipes need maintenance when command behavior changes. `ze_reference` returns the JSON reference inside MCP text content.

## Testing and CI

`./le test mcp` (formerly `ze-test mcp`) provides a functional test client with a `wait-established` synchroniser that is what you want in a CI pipeline if you want to test that MCP-driven changes apply correctly without racing the BGP FSM.

The `tools-size` directive measures the `tools/list` answer a running daemon serves: tool count, total bytes, the largest tool, and each tool's input schema size and depth. It prints a violation line for each tool that breaks a limit strict clients enforce: an input schema above 13,312 bytes, nesting deeper than 10 levels, an `enum` with no sibling `type`, or a `oneOf`, `allOf` or `anyOf`. A functional test refuses a catalog that prints a violation.

It also provides a `probe-*` directive family, which drives deliberately malformed requests at the conformance surface: header mismatch, unsupported version, malformed `_meta`, GET and DELETE. Task behavior is driven by `task-call`, its twin `call-sync` (which requires a synchronous answer and no taskId), then `task-get`, `task-update`, `task-cancel` and `task-wait`. The `--tasks` flag declares the Tasks extension on every request; a run without the flag is itself a test, because the server must still serve an undeclaring client synchronously.

## Protocol revision 2026-07-28

Ze speaks MCP protocol revision `2026-07-28` and no other. Revisions 2024-11-05 through 2025-11-25 were dropped rather than maintained alongside it.

The profile is stateless. Every message is its own HTTP POST to `/mcp`, carrying its own protocol version, client capabilities and credential in three standard headers and a `_meta` block inside `params`. Four things the old transport was built on are gone, because the revision removes them: the `initialize` handshake, protocol-level sessions and `Mcp-Session-Id`, the GET stream, and server-initiated JSON-RPC requests.

A client that opens with the `initialize` handshake of an earlier revision gets error `-32020`, which names the revision Ze speaks, and cannot connect until it updates. In the first recorded round of real-client checks (2026-11-11), Claude Code 2.1.322 connected and called `ze_reference`; Codex 0.167.1 opened with the `2025-06-18` handshake and could not connect.

Two consequences are worth stating plainly.

**Authentication runs on every request.** A revoked token stops working on the very next call rather than at session expiry, and there is no long-lived identifier acting as a bearer credential in its own right. A stolen session id used to be exactly that.

**Elicitation is inverted, not gone.** A server can no longer push a prompt, because the revision forbids it to send an independent request on any stream. The server returns the prompt instead: `ze_execute` called with no `command` answers `resultType: "input_required"` with an `inputRequests` map carrying an `elicitation/create` request. The client retries the original call with `inputResponses`. Ze holds nothing between the two requests and authenticates each one on its own. A client that did not declare form-mode elicitation is never prompted; it gets the missing-argument error instead.

### Discovery, caching and extensions

Capability discovery is a single optional call. `server/discover` returns the supported versions, the server's capabilities, and natural-language instructions. Its `capabilities.extensions` names two: `io.modelcontextprotocol/ui` (MCP Apps) and `io.modelcontextprotocol/tasks` (Tasks). The second is what makes the `task` result type interpretable, because a client may reject a `resultType` that no advertised extension defines.

`server/discover`, `tools/list`, `resources/list` and `resources/read` return `ttlMs` and `cacheScope`, so a client can hold a result rather than re-fetch it every turn. The tool inventory and the discovery result are fresh for 60 seconds (`ttlMs: 60000`). Embedded `ui://` assets are fresh for one hour (`ttlMs: 3600000`). Live-state `ze://` resources such as `ze://diagnostics` are fresh for 5 seconds (`ttlMs: 5000`). Every cacheable result carries `cacheScope: "private"`, so a shared gateway may not serve one caller's response to another. `tools/call` and the `tasks/*` methods return no hints and are not cacheable.

Ze has no push invalidation, so that 60-second TTL is also the window in which a client can still offer a command a config reload has removed. Calling it returns an error, which the protocol names as grounds for an early re-fetch.

### Long-running work

Background execution goes through the Tasks extension: a `tools/call` the server answers with a task handle, then polling with `tasks/get`, client-to-server input with `tasks/update`, and `tasks/cancel`. The redesigned extension replaced the blocking `tasks/result` with polling and removed `tasks/list`, so Ze implements neither and answers both `-32601`. A client that declares no extension is still served, synchronously, which is itself a tested case.

### Resources and MCP Apps

`resources/list` and `resources/read` serve every conformant caller, with no client-capability gate. `resources` is a member of `ServerCapabilities`, not of `ClientCapabilities`, so a conformant client never declares it and a gate on it refused everybody. A `ui://` URI is validated before any read: the scheme must match, the cleaned path must equal the given path, and the depth is capped at eight segments.

Ze also exposes the read-only live-state resource `ze://diagnostics` through `resources/read` when command dispatch is active. Reading it checks the caller's command scope against `show system diagnostics`, runs that command in JSON format, and returns the live snapshot with `ttlMs: 5000` and `cacheScope: "private"`. Unknown `ze://` URIs return `resource not found`.

Tool descriptors for command groups carrying a `ze:ui-resource` YANG annotation include `_meta.ui`, pointing at a `ui://` asset the host renders in a sandboxed panel. That metadata is emitted only when the request declared the UI extension. A host without MCP Apps support gets the same tool list, the same tools and the same behavior, minus the panel metadata. Ze rejects nothing.

## See also

- [Use Ze with an AI agent](ai-agent) to give a coding agent the `ze` skill, on its own machine or over this connection.
- [SSH AI Assistant](ssh-ai-assistant) for the reverse direction, on a router with no internet access.
- [Introspection](introspection) for `ze help ai` and the schema discovery surfaces.
- [REST API](rest-api) if you would rather drive Ze with plain HTTP.
- [CLI](cli) for the human-facing equivalent.

> Adapted from [main/docs/features/mcp-integration.md](https://github.com/ze-software/ze/blob/main/docs/features/mcp-integration.md) and [main/docs/guide/mcp/overview.md](https://github.com/ze-software/ze/blob/main/docs/guide/mcp/overview.md).
