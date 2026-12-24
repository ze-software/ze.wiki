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
p.OnExecuteCommand(func(serial, command string, args []string, peer string, pipe []sdk.PipeOperation) (string, any, error) { ... })
p.OnConfigVerify(func(sections []sdk.ConfigSection) error { ... })
p.OnConfigApply(func(diffs []sdk.ConfigDiffSection) error { ... })
p.OnValidateOpen(func(input *sdk.ValidateOpenInput) *sdk.ValidateOpenOutput { ... })
p.OnPeerReady(func(input *sdk.PeerReadyInput) *sdk.PeerReadyOutput { ... })
p.OnFilter(func(route *sdk.FilterRoute) (*sdk.FilterUpdateOutput, error) { ... })

// NLRI codecs
p.OnEncodeNLRI(func(family string, args []string) (string, error) { ... })
p.OnDecodeNLRI(func(family, hex string, addPath, withdraw bool) (any, error) { ... })

// Lifecycle
p.OnStarted(func(ctx context.Context) error { ... })
p.OnRoutingActivate(func(ctx context.Context) error { ... })
p.OnBye(func(reason string) error { ... })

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

A plugin that adds BGP capabilities to the OPEN registers an extractor with `p.DeclareCapabilitiesFrom(...)` before `Run`. The SDK runs it on the stage-2 config and declares its result at stage 3, then runs it again on each reload, so a changed capability takes effect without a restart of Ze.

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

A post-stage-5 hook. Safe to call engine methods here (`EmitEvent`, `UpdateRoute`). A command that belongs to another plugin goes in `OnAllPluginsReady` instead, because that plugin may not be loaded yet. `OnStarted` runs before the event loop, so do not block it forever, and an error makes `Run` return.

```go
p.OnStarted(func(ctx context.Context) error {
    _, err := p.EmitEvent(ctx, "my-plugin", "ready", "", "", `{"ok":true}`)
    return err
})
```

The bus refuses a message the registration does not declare in `Sends`.

`OnStarted` is also where a plugin first raises problems for the operator. `p.RaiseIssue(ctx, sdk.Issue{...})` puts a warning or an error on the daemon's report bus under the plugin's configured name, with the command that fixes it, and `p.ClearIssue(ctx, code, subject)` clears a warning. `show warnings`, `show errors` and `show doctor` read them. Never import `internal/core/report` directly: in a forked plugin that bus is a private copy nothing reads. The code must be a registered event code; the engine refuses an unknown code, an oversized field, a flood (more than 60 raises a minute) and a warning past the plugin's share, answering with an error naming the field.

Every error `Run` returns before stage 5 completes is an `*sdk.StartupError` naming the stage, so a plugin can tell "never started" (log under `doctor-plugin-startup-phase-failed`) from "started then stopped" (`doctor-plugin-stopped`) with `errors.As`.

## The runtime handlers

### `OnEvent`

The BGP event delivery path. List the messages you want in the registration, and the engine delivers each one as a JSON string:

```go
reg.Receives = []sdk.MessageReceiveDecl{
    {Message: "bgp:update"},
    {Message: "bgp:state"},
}
```

Ze activates these subscriptions when the plugin reports ready, before any peer starts. `p.SetEventFormat`, `p.SetEncoding` and `p.SetEnvelope`, called before `Run`, choose how the events are written.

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
p.OnExecuteCommand(func(serial, command string, args []string, peer string, pipe []sdk.PipeOperation) (string, any, error) {
    switch command {
    case "show my-plugin status":
        return "done", map[string]any{"status": "running", "uptime": 3600}, nil

    case "request my-plugin check":
        // Ze checked the value against the command's YANG leaf.
        return "done", performCheck(args[0]), nil
    }
    return "", nil, fmt.Errorf("my-plugin does not serve %q", command)
})
```

Each command is the path of a `ze:command` node in a `-cmd` YANG module the plugin sends, and starts with a verb (`show`, `request`, `clear`, ...). Ze checks the arguments against that node before it calls the handler. `pipe` holds the pipe operations the command declares, in the order typed. See [Commands](commands).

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

`sdk.NewConfigTx(initial, parse, install).Register(p)` wires configure, verify, apply and rollback from one parse function and one install function. [YANG schema](yang-schema#a-complete-example) shows it in a complete plugin.

`ConfigDiffSection` carries added, removed, and changed paths, so you can react minimally instead of re-parsing the full tree. When a leaf of yours refers to a `policy address-group`, `Resolved` carries the prefixes, and a change to the group alone arrives with only `Root` and `Resolved` set.

A plugin that reads config must either register `OnConfigApply` or call `p.DeclareAppliesNothing("<reason>")`, which states that it holds nothing a reload can apply (it reads no leaf, or only capability leaves). The reason is required, and each accepted apply logs it at debug level with the plugin and the changed roots. A plugin that does neither refuses at verify every reload that changes one of its `WantsConfig` roots, before its own `OnConfigVerify` handler runs, because it would accept the change and keep running the old config. The error names the plugin and the changed roots, and gives the steps to restart the daemon so the change takes effect.

Shutdown does not arrive as a wave of plugin crashes. A daemon that stops while a transaction is running cancels the transaction, names shutdown as the cancellation cause, and waits up to 3 seconds for it to unwind before any plugin connection closes. A transaction cancelled for shutdown emits no abort and no rollback: there is no running system left to restore. Every other cancellation still rolls back.

A plugin is selected for a reload by the config roots it declares in its `Registration`. A config root no plugin claims is stored and delivered to nobody, which `ze doctor` reports as `doctor-config-root-unclaimed`.

### `OnValidateOpen`

Called when a peer sends an OPEN message. The plugin accepts or rejects the session before the FSM moves to OpenConfirm. A rejection carries the NOTIFICATION code, subcode and reason to send. The Role plugin uses this hook to enforce RFC 9234 role compatibility; the Hostname and Software Version plugins use it to surface the peer's identity to subscribers.

```go
p.OnValidateOpen(func(in *sdk.ValidateOpenInput) *sdk.ValidateOpenOutput {
    // in.Peer is the peer address. in.Local and in.Remote are the two OPEN
    // messages, each with ASN, RouterID, HoldTime and Capabilities.
    if in.Remote.HoldTime != 0 && in.Remote.HoldTime < 30 {
        return &sdk.ValidateOpenOutput{
            NotifyCode:    2, // OPEN Message Error
            NotifySubcode: 6, // Unacceptable Hold Time
            Reason:        "hold time too low",
        }
    }
    return &sdk.ValidateOpenOutput{Accept: true}
})
```

### `OnPeerReady`

Says whether a peer may start. A filter that judges routes against data it fetches declares `PeersWait`, and its plugin must register this handler: `Run` refuses the plugin without it.

```go
p.OnPeerReady(func(in *sdk.PeerReadyInput) *sdk.PeerReadyOutput {
    if in.RemoteAS == 0 {
        return &sdk.PeerReadyOutput{Answer: sdk.PeerReadyNeedsAS}
    }
    if lists.stored(in.RemoteAS) {
        return &sdk.PeerReadyOutput{Answer: sdk.PeerReadyStart}
    }
    return &sdk.PeerReadyOutput{
        Answer: sdk.PeerReadyWait,
        Reason: "the prefix list of this AS is not stored yet",
        Fix:    "ze request my-filter update", // the command that fetches it
    }
})
```

Answer from what the plugin holds, within 5 seconds, and never fetch here. No answer means the peer waits. [Holding a peer until a filter is ready](external-plugins#holding-a-peer-until-a-filter-is-ready) gives the rules and the event that makes Ze ask again.

### `OnFilter`

Judges one route for a filter the registration declares in `Filters`. The answer is `sdk.FilterAccept`, `sdk.FilterReject`, or `sdk.FilterModify` with the fields to set. A filter can read and set only the route fields it declared.

```go
p.OnFilter(func(route *sdk.FilterRoute) (*sdk.FilterUpdateOutput, error) {
    return &sdk.FilterUpdateOutput{Action: sdk.FilterModify, Sets: []rpc.FilterSet{
        {Field: "local-preference", Action: rpc.FilterSetActionSet, Value: json.RawMessage(`200`)},
    }}, nil
})
```

The filter takes effect when a peer's `filter import` or `filter export` list names it as `<endpoint>:<filter>`. Inside the daemon the function runs concurrently on the engine's goroutines, so it must not block and must read its state from a snapshot. Test it with `sdk.CheckFilterConformance`.

### `OnInteractiveOpen`

Serves a command declared with `Interactive: true` and `InteractiveOneShot: rpc.InteractiveOneShotBounded`: a session with input and output, such as a shell, rather than one answer.

```go
p.OnInteractiveOpen(func(ctx context.Context, sess *sdk.InteractiveSession, req sdk.InteractiveRequest) (sdk.InteractiveLimits, error) {
    sess.OnInput(func(data []byte, eof bool) error { ... })
    sess.OnResize(func(cols, rows int) error { ... })
    sess.OnSignal(func(sig string) error { ... })
    sess.OnClose(func(reason string) error { ... })
    return sdk.InteractiveLimits{
        IdleTimeout:     60 * time.Second,
        AbsoluteTimeout: 120 * time.Second,
    }, nil
})
```

Register the session callbacks before you return the limits. They run in order, one at a time for each session. Write with `sess.WriteOutput(stream, data)` and finish with `sess.SendExit(exit)`. The idle timeout is 30 seconds to 24 hours, the absolute one 60 seconds to 24 hours.

## The codec handlers

`OnEncodeNLRI` and `OnDecodeNLRI` let a plugin provide encode and decode functions for a custom address family. These are the hooks every `bgp-nlri-*` plugin uses.

```go
p.OnEncodeNLRI(func(family string, args []string) (string, error) {
    // Return hex-encoded NLRI bytes.
})

p.OnDecodeNLRI(func(family, hex string, addPath, withdraw bool) (any, error) {
    // Return the parsed NLRI as a Go value: the SDK marshals it once.
})
```

`addPath` says that a 4-octet Path Identifier comes before each NLRI ([ADD-PATH](add-path)). The bytes do not announce it, so a decoder that ignores the flag misreads the prefix. `withdraw` says the NLRI comes from a withdrawal.

There is no capability decode handler. A plugin decodes a capability only for `ze bgp decode --plugin`.

## The lifecycle handlers

### `OnBye`

The engine is removing the plugin while the daemon keeps running, or stopping its subsystem. The reason string tells you which. Withdraw what the plugin installed here. An error keeps the plugin running.

A daemon stop sends no `bye`: it closes the connection and `Run` returns nil. Put the cleanup you owe on a daemon stop after `Run`.

```go
p.OnBye(func(reason string) error {
    log.Printf("plugin removed: %s", reason)
    return cleanUp()
})
```

### `OnRoutingActivate`

For a routing protocol plugin. It opens its sockets and forms its adjacencies here rather than in `OnStarted`, so that interfaces and the management plane are up first. The registration names the protocol's `rib distance` key in `RoutingDistanceKey`, and Ze activates the protocols in the order of their distance. An error aborts the startup or rolls back the reload.

## See also

- [Go plugins](go-plugins) for the overall SDK surface.
- [YANG schema](yang-schema) for the schema that defines `ConfigSection`.
- [Commands](commands) for declaring commands that `OnExecuteCommand` handles.
- [In-tree handlers reference](https://github.com/ze-software/ze/blob/main/docs/plugin-development/handlers.md) for the long version.

> Adapted from [main/docs/plugin-development/handlers.md](https://github.com/ze-software/ze/blob/main/docs/plugin-development/handlers.md).
