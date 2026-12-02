> **Pre-Alpha.** This page describes behavior that may change.

The gRPC API is the typed-RPC counterpart to the [REST API](rest-api). Both transports share the same API engine, so a command executed over gRPC returns the same data as the same command over REST. The difference is the wire format (protobuf instead of JSON), the discovery mechanism (gRPC reflection instead of OpenAPI), and the client ergonomics (generated typed stubs instead of hand-rolled HTTP calls).

Proto definitions live at `api/proto/ze.proto`, package `ze.api.v1`.

## Enabling the server

```text
environment {
    api-server {
        grpc {
            enabled true;
            server {
                ip 127.0.0.1;
                port 50051;
            }
        }
    }
}
```

Or via environment variable:

```text
ze.api-server.grpc.enabled=true
ze.api-server.grpc.listen=127.0.0.1:50051
```

Environment variables override YANG. Loopback listeners (`127.0.0.1` or `::1`) can run plaintext for local tooling. Non-loopback listeners require both authentication and TLS (`tls-cert` and `tls-key`). If a gRPC listener fails validation or lacks required auth or TLS at `ze start`, Ze leaves only gRPC down and reports it under `doctor-service-not-started` while REST and the rest of the daemon keep running. Config reloads carrying that problem are refused whole.

## Services

The proto exposes two services.

### `ZeService`

Generic command execution and discovery. This is the gRPC equivalent of the REST `/api/v1/execute` and `/api/v1/commands` endpoints.

| RPC | Type | Purpose |
|---|---|---|
| `Execute` | unary | Run a command, receive the result. |
| `Stream` | server-stream | Run a registered streaming command, for example `monitor event`. |
| `ListCommands` | unary | Enumerate every command registered with the dispatcher. A plugin command registered with `Hidden` true is absent, as it is from completion, help and the [MCP](mcp) tool list. |
| `DescribeCommand` | unary | Metadata for a single command. |
| `Complete` | unary | Tab completion (future). |

`CommandResponse.data` is JSON-encoded bytes, so the payload content matches what REST would return for the same command. Typed access comes from the command metadata returned by `DescribeCommand`, not from per-command protobuf messages.

Each `CommandInfo` carries two texts, declared separately and never derived from each other: `short_help`, the one-line summary from the YANG `ze:help` statement, and `description`, the long explanation from the YANG `description` statement. Each `ParamInfo` carries the same pair. An undeclared text is an empty string. In JSON the summary field is spelled `short-help`.

### `ZeConfigService`

Typed config-session management. Same session semantics as the REST config endpoints: enter, set, delete, diff, commit, discard.

| RPC | Purpose |
|---|---|
| `GetRunningConfig` | The configuration the daemon applied, as one JSON object (`show config running`). A daemon with no running configuration yet answers `UNAVAILABLE`. |
| `EnterSession` | Start a candidate session and return its ID. |
| `SetConfig` | Set a value in the candidate. |
| `DeleteConfig` | Delete a path from the candidate. |
| `DiffSession` | Preview pending changes. |
| `CommitSession` | Apply pending changes. |
| `DiscardSession` | Throw away the candidate. |

Sessions are owned by the authenticated user. Another user cannot touch a session they did not create. Idle sessions expire after 30 minutes. No-auth callers are read-only and cannot open config sessions.

`SetConfig` and `CommitSession` refuse values or list keys outside their YANG type before changing running state. Refusals return gRPC status `InvalidArgument` carrying the accepted values and a `fix:` line with the corrected command.

## Authentication

Same Bearer model as [REST](rest-api#authentication). Pass the token in the `authorization` metadata key on every RPC. A minimal Python client (with stubs generated from `ze.proto`):

```python
import grpc
import ze_pb2, ze_pb2_grpc     # from protoc output

channel = grpc.insecure_channel("localhost:50051")
stub = ze_pb2_grpc.ZeServiceStub(channel)

metadata = [("authorization", "Bearer alice:password123")]
resp = stub.Execute(
    ze_pb2.CommandRequest(command="show bgp"),
    metadata=metadata,
)
```

`CommandRequest` honors piped command strings and also carries an optional `repeated PipeOperation pipe` field (each with `name` and `repeated string args`). Both `Execute` and `Stream` apply those pipe stages in order (per event on streams):

```python
resp = stub.Execute(
    ze_pb2.CommandRequest(
        command="show bgp rib",
        pipe=[
            ze_pb2.PipeOperation(name="received"),
            ze_pb2.PipeOperation(name="count"),
        ],
    ),
    metadata=metadata,
)
```

The exact import path for `ze_pb2` depends on how you run `protoc`. `--python_out=.` puts it at the repo root, `--python_out=gen/` puts it under `gen/`, and so on. Generated names come from the proto filename (`ze.proto` -> `ze_pb2`), not from the `ze.api.v1` proto package.

Three auth modes, in precedence order:

| Mode | How to enable | How clients authenticate |
|---|---|---|
| Per-user (recommended) | `ze init` creates the `database/` store with its bootstrap user. | `authorization: Bearer username:password` |
| Single token | `ze.api-server.token=<secret>` or YANG `api-server { token "secret"; }`. | `authorization: Bearer <secret>` |
| No auth | Leave both unset. | No header required. Read-only authority only (no config sessions or write commands). |

Non-loopback listeners require authentication and TLS.

## Reflection

gRPC server reflection is enabled by default, so you can discover the schema with `grpcurl` without a proto file on disk:

```bash
# List available services
grpcurl -plaintext localhost:50051 list

# Describe one service
grpcurl -plaintext localhost:50051 describe ze.api.v1.ZeService

# Execute a command
grpcurl -plaintext \
    -H "authorization: Bearer alice:password123" \
    -d '{"command":"show bgp"}' \
    localhost:50051 ze.api.v1.ZeService/Execute
```

For clients that want generated stubs, copy `api/proto/ze.proto` out of the source tree and run `protoc` against it.

## TLS

TLS is configured via YANG. Both cert and key must be set:

```text
environment {
    api-server {
        grpc {
            enabled true;
            tls-cert "/etc/ze/server.pem";
            tls-key  "/etc/ze/server.key";
        }
    }
}
```

Minimum TLS version is 1.2. TLS is required for any non-loopback gRPC listener and is built into the transport with no reverse proxy needed. At `ze start`, a non-loopback listener without TLS leaves only gRPC down under `doctor-service-not-started`.

## Streaming commands

`Stream` is a server-stream RPC. The server sends one `CommandResponse` message per chunk until the command completes or the client closes the stream. Both piped command strings and `repeated PipeOperation pipe` apply per event on the stream. Use this for `monitor event` or any other registered streaming command.

```python
req = ze_pb2.CommandRequest(command="monitor event")
for chunk in stub.Stream(req, metadata=metadata):
    print(chunk.data)
```

The equivalent over REST is the Server-Sent Events endpoint.

## Input validation

The gRPC server applies the same command-string validation as REST: path-segment checks, whitespace rejection in `params`, and hex-format session IDs. These prevent tokenizer confusion when user input flows into dispatcher command strings.

## Generating clients

To generate client stubs from the proto:

```bash
# Go
protoc --go_out=. --go-grpc_out=. api/proto/ze.proto

# Python
python -m grpc_tools.protoc -I api/proto \
    --python_out=. --grpc_python_out=. api/proto/ze.proto

# Rust (with tonic)
# Add to build.rs: tonic_build::compile_protos("api/proto/ze.proto")?;
```

You need `protoc`, `protoc-gen-go`, and `protoc-gen-go-grpc` for the Go targets. See [building](building) for the dev-tool setup.

## See also

- [REST API](rest-api) for the HTTP/JSON counterpart.
- [Web UI](web-ui) for the interactive browser surface.
- [MCP](mcp) for an AI-assistant typed-tool surface.
- [Building](building) for protoc setup if you want to regenerate proto stubs.

> Adapted from [main/docs/guide/api.md](https://github.com/ze-software/ze/blob/main/docs/guide/api.md).
