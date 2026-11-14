> **Pre-Alpha.** This page describes behavior that may change.

Handlers are the callbacks a plugin registers with the SDK to react to engine-initiated events. They cover the whole plugin lifecycle: the stage-2 config delivery, the stage-4 registry share, runtime BGP events, command dispatch, NLRI codec requests, config reload, OPEN validation, and shutdown. Every handler is registered with an `On*` method on `*sdk.Plugin` before you call `Run()`.

The full list is in [`pkg/plugin/sdk/sdk_callbacks.go`](https://github.com/ze-software/ze/blob/main/pkg/plugin/sdk/sdk_callbacks.go). This page covers the ones you will touch first.

## Registration

Register every handler you need before calling `Run()`. The order of registration does not matter, but the fact that they are all registered before `Run()` does: the SDK wires them into the event loop at startup and handlers registered afterwards are ignored.

```go
p := sdk.NewWithConn("my-plugin", conn)

// Startup
p.OnConfigure(func(sections []sdk.ConfigSection) error { ... })
p.OnShareRegistry(func(commands []sdk.RegistryCommand) { ... })

// Runtime
p.OnEvent(func(event string) error { ... })
p.OnExecuteCommand(func(serial, command string, args []string, peer string) (string, any, error) { ... })
p.OnConfigVerify(func(sections []sdk.ConfigSection) error { ... })
p.OnConfigApply(func(diffs []sdk.ConfigDiffSection) error { ... })
p.OnValidateOpen(func(input *sdk.ValidateOpenInput) *sdk.ValidateOpenOutput { ... })

// NLRI codecs
p.OnEncodeNLRI(func(family string, args []string) (string, error) { ... })
p.OnDecodeNLRI(func(family, hex string) (string, error) { ... })
p.OnDecodeCapability(func(code uint8, hex string) (string, error) { ... })

// Lifecycle
p.OnStarted(func(ctx context.Context) error { ... })
p.OnBye(func(reason string) { ... })

p.Run(ctx, &sdk.Registration{ ... })
```

## The startup handlers

### `OnConfigure`

Stage 2. The engine delivers the plugin's config sections. Each section is a `{Root, Data}` pair where `Data` is the JSON encoding of the subtree under `Root`.

```go
p.OnConfigure(func(sections []sdk.ConfigSection) error {
    for _, s := range sections {
        var cfg MyConfig
        if err := json.Unmarshal([]byte(s.Data), &cfg); err != nil {
            return fmt.Errorf("parse config: %w", err)
        }
        // Store cfg for later use.
    }
    return nil
})
```

Return `nil` to accept the config. Return an error to reject it: that aborts startup, and the engine logs the failure.

`OnConfigure` can call the engine operations declared configure-safe, such as `RouteViewOpen` and `RouteViewDistances`; other engine methods are refused during configure. Engine calls made from `OnShareRegistry` still wait for that callback's answer, so they belong in `OnStarted`.

### `OnShareRegistry`

Stage 4. The engine hands you the command registry from every other loaded plugin. The handler is informational: use the registry to route command dispatches or to know which commands are available to `DispatchCommand`.

```go
p.OnShareRegistry(func(commands []sdk.RegistryCommand) {
    for _, cmd := range commands {
        // cmd.Name, cmd.Plugin, cmd.Encoding
    }
})
```

### `OnStarted`

A post-stage-5 hook. Safe to call engine methods here (`EmitEvent`, `DispatchCommand`, `SubscribeEvents`, `UpdateRoute`). Runs on the plugin's goroutine, so do not block it forever.

```go
p.OnStarted(func(ctx context.Context) error {
    return p.EmitEvent(ctx, "my-plugin", "ready", "", "", `{"ok":true}`)
})
```

`OnStarted` is also where a plugin first raises problems for the operator. `p.RaiseIssue(ctx, sdk.Issue{...})` puts a warning or an error on the daemon's report bus under the plugin's configured name, with the command that fixes it, and `p.ClearIssue(ctx, code, subject)` clears a warning. `show warnings`, `show errors` and `show doctor` read them. Never import `internal/core/report` directly: in a forked plugin that bus is a private copy nothing reads. The code must be a registered event code; the engine refuses an unknown code, an oversized field, a flood (more than 60 raises a minute) and a warning past the plugin's share, answering with an error naming the field.

Every error `Run` returns before stage 5 completes is an `*sdk.StartupError` naming the stage, so a plugin can tell "never started" (log under `doctor-plugin-startup-phase-failed`) from "started then stopped" (`doctor-plugin-stopped`) with `errors.As`.

## The runtime handlers

### `OnEvent`

The BGP event delivery path. The engine delivers each subscribed event as a JSON string, and you handle it.

```go
p.OnEvent(func(event string) error {
    // event is the full JSON envelope:
    // {"type":"bgp","bgp":{"peer":{"address":"10.0.0.1"},"message":{"type":"update"},...}}
    return nil
})
```

Event delivery is synchronous. The handler must return quickly. If you need to do real work, push the event onto a queue and process it on a worker goroutine.

### `OnExecuteCommand`

The CLI and API dispatch path. When a user runs a command that your plugin declared in its `Registration`, the engine delivers it through `execute-command`.

```go
p.OnExecuteCommand(func(serial, command string, args []string, peer string) (string, any, error) {
    switch command {
    case "show my-plugin status":
        return "done", map[string]any{"status": "running", "uptime": 3600}, nil

    case "request my-plugin check":
        if len(args) < 1 {
            return "error", "usage: request my-plugin check <target>", nil
        }
        result := performCheck(args[0])
        return "done", result, nil

    default:
        return "error", "unknown command: " + command, nil
    }
})
```

A command name starts with a canonical verb (`show`, `request`, `clear`, ...); the engine refuses any other name at registration.

The return tuple is `(status, data, error)`. `status` is a short string (`done`, `error`, or a custom status). `data` is `any`: a Go value the SDK marshals once, or an `sdk.Records` for a command that walks a large collection. If `error` is non-nil, the SDK sends an error response and the `status` and `data` values are ignored.

A command that answers `sdk.Records` hands the SDK the walk itself rather than a built collection: the SDK writes one line per row, so neither the plugin nor the engine holds the whole answer in memory. `Rows` is walked once, before the handler's call returns, so the handler must keep whatever it reads alive until then and must not store the sequence for later. See [Commands](https://github.com/ze-software/ze/blob/main/docs/plugin-development/commands.md#success-with-rows) for the field list and the wire shape.

A command that stops the daemon still gets its answer. The reply to a request already running is written on a context whose cancellation is removed, so stopping the server does not swallow the response. Two lifetimes are kept apart: reading the NEXT request stops when the server stops, while answering one already dispatched does not. The reply stays bounded by the write deadline and by the socket error if the plugin is gone.

### `OnConfigVerify` and `OnConfigApply`

The reload path. When the operator reloads the config, every plugin with a `Verify` handler gets the candidate config first, before anything is applied. If any plugin returns an error, the reload is rejected and nothing is applied.

```go
p.OnConfigVerify(func(sections []sdk.ConfigSection) error {
    // Read-only check. Return nil to accept, error to reject.
    return nil
})

p.OnConfigApply(func(diffs []sdk.ConfigDiffSection) error {
    // Apply the diff. The plugin's current state must match the new config after this returns.
    return nil
})
```

`ConfigDiffSection` carries added, removed, and changed paths, so you can react minimally instead of re-parsing the full tree.

A plugin that reads config must either register `OnConfigApply` or call `p.DeclareAppliesNothing("<reason>")`, which states that it holds nothing a reload can apply (it reads no leaf, or only capability leaves). The reason is required, and each accepted apply logs it at debug level with the plugin and the changed roots. A plugin that does neither refuses at verify every reload that changes one of its `WantsConfig` roots, before its own `OnConfigVerify` handler runs, because it would accept the change and keep running the old config. The error names the plugin and the changed roots, and gives the steps to restart the daemon so the change takes effect.

Shutdown does not arrive as a wave of plugin crashes. A daemon that stops while a transaction is running cancels the transaction, names shutdown as the cancellation cause, and waits up to 3 seconds for it to unwind before any plugin connection closes. A transaction cancelled for shutdown emits no abort and no rollback: there is no running system left to restore. Every other cancellation still rolls back.

A plugin is selected for a reload by the config roots it declares in its `Registration`. A config root no plugin claims is stored and delivered to nobody, which `ze doctor` reports as `doctor-config-root-unclaimed`.

### `OnValidateOpen`

Called when a peer sends an OPEN message. The plugin can accept, reject, or modify the session parameters before the FSM moves to OpenConfirm. The Role plugin uses this hook to enforce RFC 9234 role compatibility; the Hostname and Software Version plugins use it to surface the peer's identity to subscribers.

```go
p.OnValidateOpen(func(in *sdk.ValidateOpenInput) *sdk.ValidateOpenOutput {
    // Inspect in.Capabilities, in.RouterID, in.ASN, in.Peer.
    return &sdk.ValidateOpenOutput{Accept: true}
})
```

## The codec handlers

`OnEncodeNLRI`, `OnDecodeNLRI`, and `OnDecodeCapability` let a plugin provide encode and decode functions for a custom address family or capability. These are the hooks every `bgp-nlri-*` plugin uses.

```go
p.OnEncodeNLRI(func(family string, args []string) (string, error) {
    // Return hex-encoded NLRI bytes.
})

p.OnDecodeNLRI(func(family, hex string) (string, error) {
    // Return JSON-encoded parsed NLRI.
})
```

## The lifecycle handler

### `OnBye`

The engine is shutting the plugin down. The reason string tells you why. Use this to flush state, close files, or release external resources.

```go
p.OnBye(func(reason string) {
    log.Printf("plugin shutting down: %s", reason)
})
```

## See also

- [Go plugins](go-plugins) for the overall SDK surface.
- [YANG schema](yang-schema) for the schema that defines `ConfigSection`.
- [Commands](commands) for declaring commands that `OnExecuteCommand` handles.
- [In-tree handlers reference](https://github.com/ze-software/ze/blob/main/docs/plugin-development/handlers.md) for the long version.

> Adapted from [main/docs/plugin-development/handlers.md](https://github.com/ze-software/ze/blob/main/docs/plugin-development/handlers.md).
