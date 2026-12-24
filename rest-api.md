> **Pre-Alpha.** This page describes behavior that may change.

The REST API is Ze's programmatic HTTP surface for running commands and editing configuration from anywhere that can speak JSON. It is a dedicated server that you enable explicitly, separate from the interactive [Web UI](web-ui). REST and [gRPC](grpc-api) share one engine, so they produce identical results and support the same commands -- pick the transport your client prefers.

## Enabling the server

In YANG config:

```text
environment {
    api-server {
        rest {
            enabled true;
            server main {
                ip 127.0.0.1;
                port 8081;
            }
        }
    }
}
```

Or via environment variable:

```text
ze.api-server.rest.enabled=true
ze.api-server.rest.listen=127.0.0.1:8081
```

Environment variables win over YANG, except for the [token](#environment-variables). REST serves plaintext HTTP on loopback addresses (`127.0.0.1` or `::1`) only. If you configure a non-loopback address, Ze refuses to start REST and reports it under `doctor-service-not-started` while gRPC and the rest of the daemon keep running. Use a TLS-terminating reverse proxy or authenticated TLS [gRPC](grpc-api) for remote access.

Once running, hit it with `curl`:

```bash
curl http://localhost:8081/api/v1/commands
curl -X POST http://localhost:8081/api/v1/execute \
     -H "Content-Type: application/json" \
     -d '{"command":"show bgp peer"}'
```

Interactive docs (Swagger UI) are at `http://localhost:8081/api/v1/docs`.

## Authentication

Three modes, in precedence order:

| Mode | How to enable | How clients authenticate |
|---|---|---|
| Per-user (recommended) | Run `ze init` to create the `database/` store with its bootstrap user, or add a `system authentication user` entry to the config. | `Authorization: Bearer username:password` |
| Single token | Set `ze.api-server.token=<secret>` or YANG `api-server { token "secret"; }`. | `Authorization: Bearer <secret>` |
| No auth | Leave both unset. | No header required. Read-only authority only (no config sessions or write commands). |

As soon as one user exists, per-user mode is in force and the shared token is not a fallback for a failed login. A config user replaces a stored user of the same name.

Per-user mode uses the same user list as the SSH CLI, the [Web UI](web-ui), and [gRPC](grpc-api): one accepted generation of users, published at boot and republished atomically on a successful config reload. A user created with `ze init` can log in to all four surfaces. Each request authenticates as a specific user, and the dispatcher enforces per-user authorization.

API authentication does not depend on SSH. An `environment { ssh { ... } }` block is not required to run REST or gRPC with per-user or single-token auth, and this holds even in a build with SSH compiled out entirely (SSH is an optional component, build tag `ze_ssh`).

On startup, Ze prints the active auth mode:

```text
API auth mode: per-user (1 users)
```

With a shared token the line reads `API auth mode: single-token (shared bearer)`.

If neither per-user nor token is configured, Ze warns loudly:

```text
warning: API auth mode: NONE (no users, no token) -- set ze.api-server.token or run ze init
```

Do not run with no auth on a host you share: REST listens on loopback, and every local process can then read from it.

REST does not limit refused logins. When you put a reverse proxy in front of it, set that limit on the proxy.

### Restricting client addresses

`allow-from` and `deny-from` under `environment api-server rest` choose which client addresses may connect. Ze closes a refused connection before any HTTP, counts it in `ze_rest_source_refused_total`, and refuses a commit over REST that would exclude the client that sent it. Behind a reverse proxy Ze sees only the address of the proxy. See [source access lists](source-access-lists).

## Command execution

The core endpoints are uniform -- any command exposed by the dispatcher (BGP, RIB, config, plugins, ops) is reachable through them.

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/commands` | List all commands with metadata. A command marked `ze:hidden` in YANG, or under a node that is, is absent, as it is from completion, help and the [MCP](mcp) tool list. |
| `GET` | `/api/v1/commands/{path}` | Describe one command, its words separated by slashes, e.g. `/api/v1/commands/show/bgp/peer`. |
| `POST` | `/api/v1/execute` | Execute any command. |
| `GET` | `/api/v1/execute/stream?command=...` | Stream command output via Server-Sent Events. |
| `GET` | `/api/v1/complete?partial=...` | Tab completion (future). |

Each command in the listing carries two texts, declared separately and never derived from each other: a one-line summary (`ShortHelp`, from the YANG `ze:help` statement or the plugin's registration) and a long explanation (`Description`, from the YANG `description` statement). Each parameter carries the same pair. An undeclared text is empty. The [OpenAPI document](#openapi-and-swagger-ui) maps them to the operation's `summary` and `description`, and a parameter's to its schema `title` and `description`; a command with no explanation carries no `description` key.

Each command in the list, and the object that `/api/v1/commands/{path}` returns, carries the keys `name`, `short-help`, `description`, `read-only` and `params`. Each entry in `params` carries `name`, `type`, `short-help`, `description`, `required`, `anchor` and `flag`. `anchor` names the command-path keyword the value follows, and `flag` is `true` when the keyword alone supplies the argument. Empty `short-help`, `description`, `params`, and `anchor` values, and a `false` `flag`, are omitted. `read-only` and `required` are always sent.

```json
{
  "name": "show rib",
  "short-help": "Show routes",
  "read-only": true,
  "params": [{"name": "family", "type": "string", "required": false}]
}
```

`POST /api/v1/execute` body:

```json
{
  "command": "show rib",
  "params": {"family": "ipv4/unicast"}
}
```

Pipe chains are honored on `/api/v1/execute` and per event on `/api/v1/execute/stream` (including formatting pipes such as `| table`). Pass piped stages directly in `command`, or pass them as a structured `pipe` array of ordered `{"name", "args"}` objects:

```json
{
  "command": "show rib",
  "pipe": [{"name": "limit", "args": ["protocol", "bgp"]}, {"name": "received"}, {"name": "count"}]
}
```

This body answers what `show rib bgp | received | count` answers.

Each element holds a `name` and an optional `args` array (one word per element). Unknown pipe names and extra object keys are refused with a list of valid pipe operations.

Response:

```json
{
  "status": "done",
  "data": { ... }
}
```

### Refused commands

An argument outside its YANG enumeration, union, range, length or pattern is refused like a config value: the argument and the refused value, the accepted values with their help (or the bounds or format), a closest match, and a last `fix:` line restating the whole command with a placeholder where the bad value was. When several mandatory arguments are missing, each is listed with its usage, and the fix line gives the whole command.

### Paths that are not a route

An unknown path under `/api/v1/commands/`, `POST /api/v1/peers/`, or `/api/v1/config/sessions/` answers `404` with a last `fix:` line naming the closest route. For example, `POST /api/v1/peers/edge1/refresh` answers `fix: POST /api/v1/peers/edge1/refresh/ipv4/unicast`.

### Convenience routes

Each of these maps to the generic `execute` endpoint internally, and the data it returns is identical to the equivalent `execute` call.

| Method | Path | Maps to |
|---|---|---|
| `GET` | `/api/v1/peers` | `show bgp peer` |
| `GET` | `/api/v1/peers/{name}` | `show bgp peer \| limit name {name}`, or `show bgp peer \| limit ip {address}` when you give an IP address |
| `DELETE` | `/api/v1/peers/{name}` | `request peer {name} teardown` |
| `POST` | `/api/v1/peers/{name}/refresh/{family}` | `request peer {name} refresh family {family}` |
| `GET` | `/api/v1/rib/{family}` | `show rib \| limit protocol bgp \| limit family {family} \| sent-received` |
| `GET` | `/api/v1/rib/{family}/best` | `show rib \| limit protocol bgp \| limit family {family} \| best` |
| `GET` | `/api/v1/system/version` | `show version` |
| `GET` | `/api/v1/system/status` | `show status` |
| `POST` | `/api/v1/system/reload` | `request reload` |

A ROUTE-REFRESH asks for exactly one address family, so the refresh route ends with it: `POST /api/v1/peers/edge1/refresh/ipv4/unicast`. A family this router does not know is refused with `400` before anything is sent, and the refusal lists the ones it knows.

### Streaming

`/api/v1/execute/stream?command=...` opens a Server-Sent Events stream for a registered streaming command, for example `monitor event`. Pipe chains in the command string apply per event (including `| table`). Each chunk is one SSE event. Close the connection to stop the stream. It uses the same handler registry, authorization, and accounting path as the SSH monitor commands.

## Config editing

Config changes go through explicit sessions, same model as the CLI editor: enter a session, modify the candidate, diff, commit.

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/config/running` | The configuration the daemon applied, from memory (`show config running`). After a refused reload it still answers the config in force, not the file. Secret values are replaced with a placeholder. |
| `POST` | `/api/v1/config/sessions` | Start a candidate session. Returns `{"session-id": "..."}`. |
| `PUT` | `/api/v1/config/sessions/{id}` | Set a value: `{"path":"bgp.router-id","value":"10.0.0.1"}`. |
| `DELETE` | `/api/v1/config/sessions/{id}/{path}` | Delete a config path. |
| `GET` | `/api/v1/config/sessions/{id}/diff` | Preview pending changes. |
| `POST` | `/api/v1/config/sessions/{id}/verify` | Run static and live verify-only checks without applying or closing the session; returns `{"valid": true, "warnings": [...]}`. |
| `POST` | `/api/v1/config/sessions/{id}/commit` | Apply changes; accepts optional JSON body `{"force": bool}` to override non-lockout plugin `"risk"` warnings (empty body remains valid; client IP headers are ignored). Setting `confirmed: true` is refused with HTTP 400 because REST config sessions do not open an automatic rollback window; use `commit confirmed <seconds>` over SSH or the web editor for confirmed commits and direct ACL/VRF lockout changes. |
| `DELETE` | `/api/v1/config/sessions/{id}` | Discard the session. |

A session refuses a value its YANG type does not accept, including a new list key, before changing the candidate. The answer lists the accepted values with their help and ends with the complete corrected `set` command: setting `ospf.redistribute.bogus.nssa-propagate` to `true` proposes `fix: set ospf redistribute <connected|static|kernel|bgp|isis> nssa-propagate true`. REST answers HTTP 400 and gRPC `InvalidArgument`; gNMI `Set` uses the same editor and answers the same refusal.

Sessions are owned by the authenticated user. A different user cannot touch a session they did not create (the server returns 403). Idle sessions expire after 30 minutes.

While a `commit confirmed` window is open, a session commit is refused for every user with the window's refusal naming its owner and the seconds left, and the session stays open for a retry once the window is accepted or aborted.

Session commits apply one at a time. A commit that arrives while another is being applied waits its turn, then applies as its own commit with its own version in the config history, so two commits land in arrival order and both answer `{"status":"committed"}`. Each session commits the whole candidate it built, so the later commit replaces what the earlier one changed wherever the two sessions edited the same value.

No-auth callers are read-only and cannot create config sessions. Configure per-user authentication or a bearer token for API-driven config edits.

## OpenAPI and Swagger UI

| Path | Purpose |
|---|---|
| `/api/v1/openapi.json` | OpenAPI 3.1 specification, generated from YANG on first request. Each command is a schema under `components.schemas`, keyed by its camel-case name (`show rib` is `showRib`), with `command`, `params`, and optional `pipe`. |
| `/api/v1/docs` | Interactive Swagger UI. Assets are vendored (Swagger UI 5.32.2), so the page works offline. |
| `/api/v1/docs/swagger-ui.LICENSE`, `/api/v1/docs/swagger-ui.NOTICE` | Plain-text Swagger UI license and notice. |
| `/api/v1/docs/swagger-ui-bundle.js.LICENSE.txt` | Plain-text license banners for libraries in the Swagger UI bundle. |

All documentation routes, including the license files, use the same Bearer authentication policy as the API when auth is configured. The OpenAPI spec is generated lazily on the first request so it captures every plugin command registered during startup, including external plugins that register late.

## Loopback and TLS

REST listens over plaintext HTTP on loopback addresses (`127.0.0.1` or `::1`) only. It does not terminate TLS directly. For remote HTTPS access, place a TLS-terminating reverse proxy in front of the loopback listener, or use authenticated TLS [gRPC](grpc-api).

## Startup isolation

Ze starts even when an API transport cannot bind. If REST is configured with an invalid address, a non-loopback address, or a schema error, only REST stays down while gRPC and the rest of Ze keep running. Ze logs the refusal with its fix and reports it in `ze doctor` under `doctor-service-not-started`. Config reloads carrying any of those errors are refused whole so running listeners stay up.

## CORS

For browser clients on a different origin, allow the origin explicitly:

```text
environment {
    api-server {
        rest {
            enabled true;
            cors-origin "https://dashboard.example.com";
        }
    }
}
```

Preflight `OPTIONS` requests are handled automatically.

## Input validation

Both REST and gRPC validate command input against shell-injection style confusion before it reaches the dispatcher:

- URL path segments (peer name, RIB family) reject whitespace and control characters.
- `execute` `params` map keys and values reject whitespace.
- Each `pipe` entry `name` must be one of the command's registered pipe operations, and arguments are quoted automatically so no element opens another stage.
- Config session IDs must match the hex format returned by the `sessions` endpoint.

These checks prevent tokenizer confusion when user-supplied strings flow into dispatcher command strings.

## Environment variables

| Variable | Default | Description |
|---|---|---|
| `ze.api-server.rest.enabled` | `false` | Enable the REST API server. |
| `ze.api-server.rest.listen` | `127.0.0.1:8081` | REST listen address. Only loopback (`127.0.0.1` or `::1`) is accepted. |
| `ze.api-server.grpc.enabled` | `false` | Enable the [gRPC](grpc-api) API server. |
| `ze.api-server.grpc.listen` | `127.0.0.1:50051` | gRPC listen address. Non-loopback requires authentication and TLS. |
| `ze.api-server.token` | (empty) | Single bearer token (if per-user auth is not wanted). Used only when the config sets no `api-server token`. |

Env vars override YANG, except for the token, where the config wins. This makes it easy to start the API server for test setups without editing config.

## REST or gRPC?

The transports are functionally equivalent. Pick based on the client:

| Feature | REST | [gRPC](grpc-api) |
|---|---|---|
| Discovery | OpenAPI 3.1 + Swagger UI | gRPC reflection + grpcurl |
| Streaming | Server-Sent Events with per-event pipe chains | Server-stream RPC with per-event pipe chains |
| Browser support | Yes (with CORS) | Needs grpc-web proxy |
| Tooling | `curl`, any HTTP client | `grpcurl`, any gRPC client |
| Wire format | JSON | Protobuf (smaller) |
| Refused-login limit | None (set one on the proxy) | 10 a minute for each client |
| Transport security | Loopback plaintext HTTP (use reverse proxy for TLS) | TLS 1.2+ built-in (required off loopback) |

Use REST when the client is a browser, a shell script, or anything that already speaks HTTP. Use gRPC when you want typed clients (Python, Go, Rust) against a proto schema, or when streaming efficiency matters.

## See also

- [gRPC API](grpc-api) for the typed-RPC version of everything on this page.
- [Web UI](web-ui) for the interactive browser surface (separate server, cookie sessions).
- [CLI](cli) for the SSH command shell.
- [MCP](mcp) if you want a typed-tool surface for an AI assistant rather than raw HTTP.

> Adapted from [main/docs/guide/api.md](https://github.com/ze-software/ze/blob/main/docs/guide/api.md).
