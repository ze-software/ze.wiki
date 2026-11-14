> **Pre-Alpha.** This page describes behavior that may change.

The REST API is Ze's programmatic HTTP surface for running commands and editing configuration from anywhere that can speak JSON. It is a dedicated server that you enable explicitly, separate from the interactive [Web UI](web-ui). REST and [gRPC](grpc-api) share one engine, so they produce identical results and support the same commands — pick the transport your client prefers.

## Enabling the server

In YANG config:

```text
environment {
    api-server {
        rest {
            enabled true;
            server { ip 0.0.0.0; port 8081; }
        }
    }
}
```

Or via environment variable:

```text
ze.api-server.rest.enabled=true
ze.api-server.rest.listen=0.0.0.0:8081
```

Environment variables win over YANG. Default listen is `0.0.0.0:8081`.

Once running, hit it with `curl`:

```bash
curl http://localhost:8081/api/v1/commands
curl -X POST http://localhost:8081/api/v1/execute \
     -H "Content-Type: application/json" \
     -d '{"command":"show bgp summary"}'
```

Interactive docs (Swagger UI) are at `http://localhost:8081/api/v1/docs`.

## Authentication

Three modes, in precedence order:

| Mode | How to enable | How clients authenticate |
|---|---|---|
| Per-user (recommended) | Run `ze init` to create the `database/` store with its bootstrap user. | `Authorization: Bearer username:password` |
| Single token | Set `ze.api-server.token=<secret>` or YANG `api-server { token "secret"; }`. | `Authorization: Bearer <secret>` |
| No auth | Leave both unset. | No header required. |

Per-user mode uses the same user list as the SSH CLI, the [Web UI](web-ui), and [gRPC](grpc-api): one accepted generation of users, published at boot and republished atomically on a successful config reload. A user created with `ze init` can log in to all four surfaces. Each request authenticates as a specific user, and the dispatcher enforces per-user authorization.

API authentication does not depend on SSH. An `environment { ssh { ... } }` block is not required to run REST or gRPC with per-user or single-token auth, and this holds even in a build with SSH compiled out entirely (SSH is an optional component, build tag `ze_ssh`).

On startup, Ze prints the active auth mode:

```text
API auth mode: per-user (1 users)
```

If neither per-user nor token is configured, Ze warns loudly:

```text
warning: API auth mode: NONE (no users, no token) -- set ze.api-server.token or initialize zefs
```

Do not run with no auth on anything reachable from the network.

## Command execution

The core endpoints are uniform — any command exposed by the dispatcher (BGP, RIB, config, plugins, ops) is reachable through them.

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/commands` | List all commands with metadata. A plugin command registered with `Hidden` true is absent, as it is from completion, help and the [MCP](mcp) tool list. |
| `GET` | `/api/v1/commands/{path}` | Describe one command, e.g. `/bgp/summary`. |
| `POST` | `/api/v1/execute` | Execute any command. |
| `GET` | `/api/v1/execute/stream?command=...` | Stream command output via Server-Sent Events. |
| `GET` | `/api/v1/complete?partial=...` | Tab completion (future). |

Each command in the listing carries two texts, declared separately and never derived from each other: a one-line summary (`ShortHelp`, from the YANG `ze:help` statement or the plugin's registration) and a long explanation (`Description`, from the YANG `description` statement). Each parameter carries the same pair. An undeclared text is empty. The [OpenAPI document](#openapi-and-swagger-ui) maps them to the operation's `summary` and `description`, and a parameter's to its schema `title` and `description`; a command with no explanation carries no `description` key.

Each command in the list, and the object that `/api/v1/commands/{path}` returns, carries the keys `name`, `short-help`, `description`, `read-only` and `params`. Each entry in `params` carries `name`, `type`, `short-help`, `description` and `required`. An empty `short-help`, `description` or `params` is omitted. `read-only` and `required` are always sent.

```json
{
  "name": "show bgp rib",
  "short-help": "Show routes",
  "read-only": true,
  "params": [{"name": "family", "type": "string", "required": false}]
}
```

`POST /api/v1/execute` body:

```json
{
  "command": "show bgp rib",
  "params": {"family": "ipv4/unicast"}
}
```

Response:

```json
{
  "status": "done",
  "data": { ... }
}
```

### Refused commands

A command line holding a pipe character outside double quotes is refused: the answer is data, and a pipe chain renders text. The error names the command and the chain and gives the line to send instead: the command's own filters folded in as arguments when every operator is one it registered (`show bgp rib received first 3 count`), otherwise the bare command, with the `ze cli -c` form of the original line named in the explanation. A pipe inside double quotes is an ordinary argument. The same refusal applies to MCP `ze_execute`, gRPC and a plugin's dispatched command.

An argument outside its YANG enumeration, union, range, length or pattern is refused like a config value: the argument and the refused value, the accepted values with their help (or the bounds or format), a closest match, and a last `fix:` line restating the whole command with a placeholder where the bad value was. When several mandatory arguments are missing, each is listed with its usage, and the fix line gives the whole command.

### Convenience routes

Most of these map to the generic `execute` endpoint internally, and the data they return is identical to the equivalent `execute` call. The refresh row is the exception: it gives the generic `execute` command to send instead.

| Method | Path | Maps to |
|---|---|---|
| `GET` | `/api/v1/peers` | `show bgp summary` |
| `GET` | `/api/v1/peers/{name}` | `show bgp peer {name} detail` |
| `DELETE` | `/api/v1/peers/{name}` | `request peer {name} teardown` |
| `POST` | `/api/v1/peers/{name}/refresh` | Use `/api/v1/execute` with `request peer {name} refresh {family}` |
| `GET` | `/api/v1/rib/{family}` | `show bgp rib family {family}` |
| `GET` | `/api/v1/rib/{family}/best` | `show bgp rib best family {family}` |
| `GET` | `/api/v1/system/version` | `show version` |
| `GET` | `/api/v1/system/status` | `show status` |
| `POST` | `/api/v1/system/reload` | `request reload` |

### Streaming

`/api/v1/execute/stream?command=...` opens a Server-Sent Events stream for a registered streaming command, for example `monitor event`. Each chunk is one SSE event with a JSON payload. Close the connection to stop the stream. It uses the same handler registry, authorization, and accounting path as the SSH monitor commands.

## Config editing

Config changes go through explicit sessions, same model as the CLI editor: enter a session, modify the candidate, diff, commit.

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/config/running` | The configuration the daemon applied, from memory (`show config running`). After a refused reload it still answers the config in force, not the file. Secret values are replaced with a placeholder. |
| `POST` | `/api/v1/config/sessions` | Start a candidate session. Returns `{"session-id": "..."}`. |
| `PUT` | `/api/v1/config/sessions/{id}` | Set a value: `{"path":"bgp.router-id","value":"10.0.0.1"}`. |
| `DELETE` | `/api/v1/config/sessions/{id}/{path}` | Delete a config path. |
| `GET` | `/api/v1/config/sessions/{id}/diff` | Preview pending changes. |
| `POST` | `/api/v1/config/sessions/{id}/commit` | Apply changes. |
| `DELETE` | `/api/v1/config/sessions/{id}` | Discard the session. |

A session refuses a value its YANG type does not accept, including a new list key, before changing the candidate. The answer lists the accepted values with their help and ends with the complete corrected `set` command: setting `ospf.redistribute.bogus.nssa-propagate` to `true` proposes `fix: set ospf redistribute <connected|static|kernel|bgp|isis> nssa-propagate true`. REST answers HTTP 400 and gRPC `InvalidArgument`; gNMI `Set` uses the same editor and answers the same refusal.

Sessions are owned by the authenticated user. A different user cannot touch a session they did not create (the server returns 403). Idle sessions expire after 30 minutes.

While a `commit confirmed` window is open, a session commit is refused for every user with the window's refusal naming its owner and the seconds left, and the session stays open for a retry once the window is accepted or aborted.

Session commits apply one at a time. A commit that arrives while another is being applied waits its turn, then applies as its own commit with its own version in the config history, so two commits land in arrival order and both answer `{"status":"committed"}`. Each session commits the whole candidate it built, so the later commit replaces what the earlier one changed wherever the two sessions edited the same value.

## OpenAPI and Swagger UI

| Path | Purpose |
|---|---|
| `/api/v1/openapi.json` | OpenAPI 3.1 specification, generated from YANG on first request. |
| `/api/v1/docs` | Interactive Swagger UI. Assets are vendored (Swagger UI 5.32.2), so the page works offline. |

The OpenAPI spec is generated lazily on the first request so it captures every plugin command registered during startup, including external plugins that register late.

## TLS

TLS is configured via YANG. Both cert and key must be set:

```text
environment {
    api-server {
        rest {
            enabled true;
            tls-cert "/etc/ze/server.pem";
            tls-key  "/etc/ze/server.key";
        }
    }
}
```

Minimum TLS version is 1.2. When TLS is configured, the server listens HTTPS on the configured port.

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
- Config session IDs must match the hex format returned by the `sessions` endpoint.

These checks prevent tokenizer confusion when user-supplied strings flow into dispatcher command strings.

## Environment variables

| Variable | Default | Description |
|---|---|---|
| `ze.api-server.rest.enabled` | `false` | Enable the REST API server. |
| `ze.api-server.rest.listen` | `0.0.0.0:8081` | REST listen address. |
| `ze.api-server.grpc.enabled` | `false` | Enable the [gRPC](grpc-api) API server. |
| `ze.api-server.grpc.listen` | `0.0.0.0:50051` | gRPC listen address. |
| `ze.api-server.token` | (empty) | Single bearer token (if per-user auth is not wanted). |

Env vars override YANG. This makes it easy to start the API server for test setups without editing config.

## REST or gRPC?

The transports are functionally equivalent. Pick based on the client:

| Feature | REST | [gRPC](grpc-api) |
|---|---|---|
| Discovery | OpenAPI 3.1 + Swagger UI | gRPC reflection + grpcurl |
| Streaming | Server-Sent Events | server-stream RPC |
| Browser support | Yes (with CORS) | Needs grpc-web proxy |
| Tooling | `curl`, any HTTP client | `grpcurl`, any gRPC client |
| Wire format | JSON | Protobuf (smaller) |
| Transport security | TLS 1.2+ | TLS 1.2+ (built-in) |

Use REST when the client is a browser, a shell script, or anything that already speaks HTTP. Use gRPC when you want typed clients (Python, Go, Rust) against a proto schema, or when streaming efficiency matters.

## See also

- [gRPC API](grpc-api) for the typed-RPC version of everything on this page.
- [Web UI](web-ui) for the interactive browser surface (separate server, cookie sessions).
- [CLI](cli) for the SSH command shell.
- [MCP](mcp) if you want a typed-tool surface for an AI assistant rather than raw HTTP.

> Adapted from [main/docs/guide/api.md](https://github.com/ze-software/ze/blob/main/docs/guide/api.md).
