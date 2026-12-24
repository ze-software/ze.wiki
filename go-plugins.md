> **Pre-Alpha.** This page describes behavior that may change.

This page is the five-minute version of writing a Go plugin against the Ze SDK. It covers the skeleton, the lifecycle, registration, the callback model, and how to make engine calls. See [YANG schema](yang-schema), [Handlers](handlers), [Commands](commands), and [Testing](plugin-testing) for the deeper material, or the [in-tree plugin development guide](https://github.com/ze-software/ze/tree/main/docs/plugin-development) for the authoritative reference.

Read the [plugin development index](plugin-development) first if you want the trade-off between the Go path and the external path. This page assumes you have already picked Go.

## A minimal plugin

```go
package main

import (
    "context"
    "fmt"
    "os"

    "github.com/ze-software/ze/pkg/plugin/sdk"
)

func main() {
    reg := &sdk.Registration{
        Receives: []sdk.MessageReceiveDecl{{Message: "bgp:update"}},
    }
    os.Exit(sdk.RunOrDeclare(reg, func() int {
        if err := start(reg); err != nil {
            fmt.Fprintln(os.Stderr, err)
            return 1
        }
        return 0
    }))
}

func start(reg *sdk.Registration) error {
    p, err := sdk.NewFromEnv("my-plugin")
    if err != nil {
        return err
    }
    defer p.Close()

    p.OnEvent(func(event string) error {
        fmt.Println("event:", event)
        return nil
    })

    return p.Run(context.Background(), reg)
}
```

That is a complete plugin. It connects to the engine over TLS, declares that it receives `bgp:update`, prints each event to stdout, and runs until the engine closes the connection or removes the plugin.

`sdk.RunOrDeclare` is what lets Ze ask the program what it declares without starting it. `ze config validate` and the conformance check both do that, so keep every side effect (a file, a socket, a timer) inside the start function.

```bash
go build -o my-plugin
ze show plugin conformance run "./my-plugin"
```

The checker answers one row for each check, with a verdict of `pass`, `fail` or `not-judged`. See [Testing](plugin-testing#checking-that-a-program-is-a-valid-plugin).

## Connecting

`sdk.NewFromEnv(name)` reads the environment variables Ze sets when it launches a plugin.

| Variable | Purpose |
|---|---|
| `ZE_PLUGIN_HUB_HOST` | TLS host. Default `127.0.0.1`. |
| `ZE_PLUGIN_HUB_PORT` | TLS port. Default `12700`. |
| `ZE_PLUGIN_HUB_TOKEN` | Per-plugin auth token. Cleared from the environment after the SDK reads it. |
| `ZE_PLUGIN_CA_PEM` | PEM root certificate of the CA that issued the engine's TLS certificate. Required. |
| `ZE_PLUGIN_NAME` | Plugin name as configured in Ze. |

The token is bound to the plugin name. A plugin cannot impersonate a different plugin with its own token. The plugin verifies the engine's certificate chain against `ZE_PLUGIN_CA_PEM` during the TLS handshake to prevent man-in-the-middle attacks. An absent or unreadable CA root fails before dialing. The token is cleared from `/proc/<pid>/environ` after the SDK has read it.

For testing or for in-process plugins, use `sdk.NewWithConn(name, conn)` to pass an existing `net.Conn`.

## The lifecycle

The SDK runs the five-stage startup protocol for you. You register callbacks before `Run`. The SDK invokes them at the right stage.

| Stage | Method | Purpose |
|---|---|---|
| 1 | argument to `Run` | Plugin declares its `Schemas` (`[]sdk.SchemaDecl`), `Sends`, `Receives`, `Families`, `Commands`, `Pipes`, `DoctorChecks`, and `DriftSubsystems`. The `Receives` become its event subscriptions at stage 5, before any peer starts. |
| 2 | `OnConfigure` | Engine delivers the plugin's config sections, `BusCatalog`, `ParticipantFilter`, and `Claims`. |
| 3 | `DeclareCapabilitiesFrom` | Plugin declares BGP capabilities to inject, computed from its config sections. |
| 4 | `OnShareRegistry` | Engine delivers the full command registry. |
| 5 | (implicit) | Plugin enters the runtime event loop. |

After ready, the runtime callbacks are the ones that matter.

| Callback | Signature | When called |
|---|---|---|
| `OnEvent` | `func(string) error` | A bus event is delivered to the plugin. |
| `OnExecuteCommand` | `func(serial, command string, args []string, peer string, pipe []sdk.PipeOperation) (status string, data any, err error)` | A command from another surface targets this plugin. `pipe` holds the pipe operations the command declares. `data` can be an `sdk.Records` for a row-by-row answer. |
| `OnEncodeNLRI` | `func(family string, args []string) (string, error)` | NLRI encode request for a registered family. |
| `OnDecodeNLRI` | `func(family, hex string, addPath, withdraw bool) (any, error)` | NLRI decode request for a registered family. `addPath` says each NLRI carries a Path Identifier first. |
| `OnConfigVerify` | `func([]ConfigSection) error` | Engine asks the plugin to validate a candidate config (reload time). |
| `OnConfigApply` | `func([]ConfigDiffSection) error` | Engine asks the plugin to apply a config diff. A plugin with `WantsConfig` registers it or calls `DeclareAppliesNothing(reason)`; with neither, every reload that changes one of its roots is refused. |
| `OnValidateOpen` | `func(*ValidateOpenInput) *ValidateOpenOutput` | Plugin can accept or reject a peer's OPEN. |
| `OnPeerReady` | `func(*PeerReadyInput) *PeerReadyOutput` | Says whether a peer may start. Required with a filter that declares `PeersWait`. |
| `OnFilter` | `func(*FilterRoute) (*FilterUpdateOutput, error)` | Judges one route for a filter the plugin declares. |
| `OnInteractiveOpen` | `func(ctx, *InteractiveSession, InteractiveRequest) (InteractiveLimits, error)` | An operator opens an interactive session on a command declared `Interactive`. |
| `OnDoctorCheck` | `func(name string) ([]rpc.DoctorCheckDiagnostic, error)` | Engine runs a declared runtime doctor check for this plugin. |
| `OnDriftCheck` | `func(subsystem string) (rpc.DriftCheckOutput, error)` | Engine inspects dataplane drift for declared `DriftSubsystems`. |
| `OnParticipantFilter` | `func(*rpc.BusParticipantFilter)` | Engine delivers this participant's compiled bus filter at Stage 2 and on delivery-graph rebuilds. |
| `OnBye` | `func(reason string) error` | The plugin is removed while the daemon keeps running, or its subsystem stops. A daemon stop sends no `bye`: `Run` returns nil. |
| `OnStarted` | `func(ctx) error` | Local setup after the engine accepted ready: start goroutines, open resources, initialize per-plugin state. An error makes `Run` return it. |
| `OnRoutingActivate` | `func(ctx) error` | The engine opens this routing protocol's slot: open sockets and form adjacencies here. Needs `RoutingDistanceKey` in the registration. |
| `OnAllPluginsReady` | `func() error` | Fires once every plugin registry is frozen. The safe place to dispatch a command at another plugin. |

The SDK also runs an independent runtime-inspection worker goroutine so `| plugin <name>` diagnostics (`show system goroutines`, `show system profile`, `show runtime memory`, `show system memory`, `show log recent`) still answer when the plugin's ordinary event loop is blocked.

Use `p.BusCatalog()` to read the Stage 2 bus message catalog and `p.ParticipantFilter()` to read a deep copy of the participant's compiled bus filter at any time after Stage 2.

**`OnStarted` or `OnAllPluginsReady`?** `OnStarted` runs inside stage 5, and
plugins in later startup phases may not be loaded yet, so the engine may not
know the command you dispatch. Anything that calls `DispatchCommand` on another
plugin's command, or that starts a goroutine which will, belongs in
`OnAllPluginsReady`. The shipped `bgp-healthcheck` plugin starts its probe
goroutines there for exactly this reason.

## Startup timing

Each handshake stage is bounded by *progress*, not by wall clock. The engine
fails a startup tier only when the whole tier goes `ze.plugin.stage.timeout`
(default 5s) with no plugin completing a stage; every completion re-arms the
window. A BGP config loads twenty-plus plugins in one tier, so a flat
per-tier budget meant a CPU-starved or slow-disk box could lose all of them at
once and come up with its BGP plugins missing. Uniform slowdown no longer
reaches the barrier. A genuinely wedged tier still trips within one timeout of
the last progress, and a plugin that loops without advancing cannot hold the
window open, because a repeated stage completion is ignored.

## Exclusive roles

Two plugins can both implement a behavior where only one should run it. The
plugin that takes over declares the role in its static registration; the other
stands down.

```go
reg := registry.Registration{
    Name:   "bgp-rs",
    Claims: []string{"bgp-peer-up-replay"},
}
```

The engine unions the claims of every plugin in the startup set and delivers
the union on each plugin's Stage-2 configure callback. The standing-down
plugin reads it from its `OnConfigure` handler:

```go
if p.ClaimActive("bgp-peer-up-replay") {
    // another plugin owns this; do not also do it
}
```

Stage 2 is part of the sequential handshake, so the answer is recorded before
this plugin sends stage-5 ready, and therefore before the engine starts peers.
A handler reading it during a runtime event always sees the final answer.

Do not re-derive a role decision from `OnAllPluginsReady`: that callback is
fanned out on detached goroutines and races session establishment. An
unclaimed or unresolvable role reads `false`, which must be the fail-closed
direction for the caller ("nobody promised to do this, keep doing it
yourself").

`bgp-rs` and `bgp-adj-rib-in` use this for peer-up replay ownership. Without
it both replayed, and a peer received a byte-identical duplicate UPDATE.

A claim is daemon-wide, because Stage 2 runs before any session exists, but
event delivery is per-peer. A peer whose `bus` filter does not deliver to
the claim holder never delivers that peer's events to it, so the engine
retracts the claim on that peer's own events instead of leaving it standing
with nobody driving it. Each peer-scoped event carries the claimed roles that
no process taking delivery of *that* event holds: the `unheld-roles` array on
a JSON event, or `rpc.StructuredEvent.UnheldRoles` on the direct bridge. A
plugin that stood a role down in `OnConfigure` MUST still check this list on
each event and run its own default behavior when the role it stood down for is
named, because for that peer nothing else will. The list is absent when every
claim holds, which is the common case and costs no bytes.

## Peer-up barrier

A plugin that decides, *on the peer-up event*, whether a peer is eligible to
receive traffic sets `PeerUpBarrier: true`:

```go
reg := registry.Registration{
    Name:          "bgp-rs",
    PeerUpBarrier: true,
}
```

The engine then holds that peer's initial-sync End-of-RIB until every
barrier-declaring plugin subscribed to state events has taken delivery of the
peer-up event. This makes "End-of-RIB sent" mean "every barrier plugin has
registered this peer", which is the property a peer, or a test, needs before
treating the End-of-RIB as a go-ahead to send.

Without it, an UPDATE arriving between the peer coming up and the plugin
registering it as a forward target is forwarded nowhere. The wait is bounded
and never blocks establishment: a plugin that does not acknowledge only delays
the End-of-RIB to the timeout, which logs a WARN naming the peer and the
shortfall. The count is taken over the plugins the peer-up event is actually
delivered to, so declaring the field without subscribing to state events does
not stall anything.

## Calling the engine

After startup, the plugin can call back into the engine through methods on the `*sdk.Plugin`.

| Method | Purpose |
|---|---|
| `UpdateRoute(ctx, peerSelector, command)` | Inject route updates to matching peers. |
| `DispatchCommand(ctx, command)` | Route a command through the engine's dispatcher. |
| `EmitEvent(ctx, namespace, eventType, direction, peer, payload)` | Push an event onto the bus for other plugins to consume. |
| `UnsubscribeEvents(ctx)` | Stop event delivery. The subscriptions themselves are declared in `Registration.Receives`. |
| `RaiseIssue(ctx, Issue)`, `ClearIssue(ctx, code, subject)` | Put a problem on the daemon's report bus, with the command that fixes it, or clear it. |
| `DecodeNLRI(ctx, family, hex, addPath, withdraw)`, `EncodeNLRI(ctx, family, args)` | Use the engine's family registry. |
| `DecodeMPReach`, `DecodeMPUnreach`, `DecodeUpdate` | UPDATE message codec helpers, each `(ctx, hex, addPath)`. |

An operator's own `request subscribe` at a running daemon cannot widen what a
peer grants: it can only add an event type the participant's compiled `bus`
filter already authorizes, and a config apply discards a runtime addition and
rebuilds the subscription set from the document.

## Declaring what a command's answer holds

A `CommandDecl` can declare `Shape`, `Columns`, and `AddressFields` for what
its answer holds, and `sdk.Registration.Pipes` declares custom pipe operations
for the plugin's commands. The engine then publishes the pipe operators the command
supports (`first`, `last`, `select`, `resolve`, `origin`, plus custom pipes) and refuses the
others by name before your handler runs, instead of guessing from the payload
after the fact.

```go
err := p.Run(ctx, &sdk.Registration{
    // cmdYANG holds the ze:command node "show my-plugin peers".
    Schemas: []sdk.SchemaDecl{
        {Module: "my-plugin-cmd", Namespace: "urn:example:my-plugin:cmd", YANGText: cmdYANG},
    },
    Commands: []sdk.CommandDecl{{
        Name:          "show my-plugin peers",
        Shape:         "tab",
        Columns:       []string{"address", "state", "up"},
        AddressFields: []string{"address"},
    }},
})
```

| Shape | Your handler answers |
|---|---|
| `doc` | one document or one value. No row operator applies. |
| `map` | rows that carry their own keys, such as a map of name to object. |
| `tab` | rows read positionally against the declared `Columns`. |
| `blob` | text or bytes, read as they are. |

The name is the path of a `ze:command` node in the `-cmd` module the plugin
sends, and starts with a verb. A command with no node refuses the start. See
[Commands](commands).

Declaring nothing is not an error: the shape of an answer in hand is derived
at apply time either way, so an undeclared command still refuses what it
cannot support. It refuses later, and it is not published in advance. See
[in-tree Commands: Declaring What Your Answer Holds](https://github.com/ze-software/ze/blob/main/docs/plugin-development/commands.md#declaring-what-your-answer-holds)
for the full field rules.

## Doctor checks

Plugins declare offline and config-phase doctor checks in `registry.Registration.DoctorChecks` using `registry.DoctorCheckDef` (`Name`, `Phase`, `Order`, `Dependencies`, `Platforms`, `Codes`, and `Check`). Runtime checks that read live plugin state MUST be declared in `sdk.Registration.DoctorChecks` and answered through `p.OnDoctorCheck(...)` so they execute inside the plugin process whether it runs in-daemon or forked. The phases are `pre-config`, `missing-config`, `parsed-config`, `post-config` and `runtime`.

```go
reg := registry.Registration{
    Name: "my-plugin",
    DoctorChecks: []registry.DoctorCheckDef{
        {
            Name:  "myplugin-config",
            Phase: rpc.DoctorPhaseParsedConfig,
            Codes: []string{"doctor-myplugin-reachable"},
            Check: func(ctx registry.DoctorCheckContext) []rpc.DoctorCheckDiagnostic {
                /* ... */
                return nil
            },
        },
    },
}
```

## Dataplane drift checks

Plugins that program external or kernel state declare their subsystem names in `sdk.Registration.DriftSubsystems` and answer `ze-plugin-callback:drift-check` through `p.OnDriftCheck(...)`. That integrates directly with `show system drift` and the `dataplane-drift` check in `show doctor`.

## Show enricher

Plugins can contribute data to `show` commands through the show enricher registry. In-process plugins register via `show.MustRegister()` in `init()`. When a `show` command calls `show.Enrich()`, registered enrichers are invoked to add plugin-contributed fields to the output. External plugins use the `ze-plugin-callback:enrich-show` callback protocol instead. See [External Plugins](external-plugins#show-enricher-callbacks) for the wire-level details.

## Prometheus metrics

A Go plugin that wants to expose Prometheus metrics declares a `ConfigureMetrics` callback in its `Registration`. The engine calls it with a `metrics.Registry` before `RunEngine`. The plugin uses the registry to register counters and gauges, then holds them in package-level state:

```go
import "github.com/ze-software/ze/internal/core/metrics"

var metricsPtr atomic.Pointer[pluginMetrics]

type pluginMetrics struct {
    peersUp    metrics.Gauge
    routesSent metrics.Counter
}

func SetMetricsRegistry(reg metrics.Registry) {
    metricsPtr.Store(&pluginMetrics{
        peersUp:    reg.Gauge("ze_myplugin_peers_up",
                              "Peers currently up."),
        routesSent: reg.Counter("ze_myplugin_route_sends_total",
                                "Routes sent by this plugin."),
    })
}
```

Then in `pluginSetup`:

```go
reg := registry.Registration{
    Name: "my-plugin",
    // ...
    ConfigureMetrics: func(reg metrics.Registry) {
        SetMetricsRegistry(reg)
    },
}
```

Metrics land in Ze's Prometheus endpoint automatically, alongside the engine's own metrics. No second scrape target, no separate exporter.

This holds for a plugin that runs in its own process too: its metrics are created in the daemon under the same names, and its updates are published every 5 seconds, or at the interval `p.SetMetricsInterval(d)` sets before `Run` (100 ms to one hour). A Go plugin outside the Ze repository gets the same registry from `p.MetricsRegistry()`.

**Naming convention.** `ze_{scope}_{subject}_{detail}`. The scope is the plugin name with its hyphens removed (`watchdog`, `rpki`, `fibkernel`, `systemrib`). The subject is a singular noun, the thing being measured (`peer`, `route`, `vrp`). The detail is the event or the state (`installs_total`, `installed`, `cached`). Counters end in `_total`. Gauges do not.

**Shipped examples.** The in-tree plugins `bgp-rib`, `bgp-watchdog`, `bgp-rpki`, `fib-kernel`, and `sysrib` each export their own metrics through `ConfigureMetrics`. Grep for `SetMetricsRegistry` in the source tree for concrete patterns.

The engine also exposes standard delivery-queue and bus-enforcement metrics for every plugin: `ze_plugin_delivery_queue_depth{plugin}`, `ze_plugin_delivery_backpressure_waits_total{plugin}`, `ze_plugin_delivery_failures_total{plugin}`, `ze_plugin_delivery_slow_batches_total{plugin}`, and `ze_bus_send_refused_total{participant,message}`.

## Configuration in the Ze tree

Optional built-in plugins and external programs are declared as endpoints under `bus { }`. Built-in plugins use `internal <plugin-name>;` (optionally with `process separate;` to run out of process over TLS while keeping their compiled registration identity and grants). External programs use `external { run "..."; }`.

Registered defaults auto-load and connect automatically: with nothing written on a peer, every configured participant sends and receives what it registered for. Add a `bus { receive { ... } send { ... } }` block on an endpoint or participant only to override those defaults:

```text
bus {
    endpoint my-plugin {
        external {
            run "/usr/local/bin/my-plugin";
        }
        encoding json;
        receive {
            allow [ bgp:update bgp:state ];
        }
    }
}

bgp {
    peer upstream {
        connection {
            remote {
                ip 10.0.0.1;
            }
        }
        session {
            asn {
                remote 65001;
            }
        }
        bus {
            send {
                message bgp:update {
                    to [ /bus/endpoint/my-plugin ];
                }
            }
        }
    }
}
```

A plugin whose registration sets `RunsInProcessOnly` works only inside the daemon, because a forked process does not hold the state it reaches. The commit refuses `process separate;` for it, and `ze doctor` reports an `external` block that runs it under `doctor-plugin-external-unsupported`.

Renaming an internal endpoint (an alias) or setting `process separate;` preserves the plugin's compiled registration identity (`Sends`, `Receives`, and grants).

## Config roots and auto-start

An in-tree plugin registration names two kinds of config section. `ConfigRoots` are the sections the plugin owns: a config that contains one starts the plugin automatically. `ConfigReads` are sections it only reads, delivered to it with its own roots but never a reason to start it. `bgp-rpki`, for example, owns `bgp` and reads `pki` and `policy`, so a config with a `pki` block and no `bgp` block no longer starts it. Claim the narrowest root you can: BMP and NTP used to claim the whole `environment` and `system` sections and started whenever either existed; BMP now owns `bgp bmp` (the sender) and `environment bmp` (the receiver), and NTP owns `environment ntp`.

## When your plugin fails

The plugin, not the configuration, decides what its own failure means. It declares a failure policy at registration (`failure-policy` in `declare-registration` for an external plugin):

| The plugin declares | What Ze does when it fails |
|---|---|
| `restart` | Starts it again, up to 5 times in 60 seconds and 20 in the life of the daemon. Past that it is disabled and `show health` / `show doctor` reports `doctor-plugin-stopped`. |
| `ignore` | Logs it and carries on without the plugin. |
| `fatal` | Stops Ze, which exits with status 1 so a service manager sees a failure. |
| nothing | The same as `ignore`. |

The operator's `respawn` leaf on an `external` block can ask for less than the plugin permits, never more. `respawn false` on a `restart` plugin leaves it stopped when it exits. `respawn true` on a plugin that declares `ignore`, `fatal` or nothing stops Ze at startup, with an error naming the plugin and the policy it declared, rather than silently picking a side. The leaf is spelled as in ExaBGP, so a migrated process block keeps working.

`ze start` exits 0 after a stop nothing failed in. A stop a plugin caused exits 1, as a refused startup does: a plugin under the `fatal` policy failed, or a plugin declares it must not be restarted while its block asks for `respawn true`. The error on stderr names the plugin and the reason, so `Restart=on-failure` restarts Ze and a script sees the failure. For a `fatal` plugin the fix is `ze doctor`; when the store could not record the stop, doctor cannot name it, and the error sends you to the log lines that name the plugin instead. For the respawn disagreement the fix is the config change: remove the `respawn` leaf, or run a plugin that declares `restart`. A fatal plugin that fails on every boot therefore restarts Ze in a loop under `Restart=on-failure` until systemd's start limit (`StartLimitBurst` within `StartLimitIntervalSec`) stops it. A plugin that exits after the stop has begun does not change the exit status, and a forced exit (a signal during teardown) is also 1.

## See also

- [Plugin development index](plugin-development) for the trade-off between Go and external plugins.
- [Plugins](plugins) for the catalogue of plugins already shipped.
- The [Go example plugin](https://github.com/ze-software/ze/tree/main/examples/plugin/go) for a complete worked example.

> Adapted from [main/docs/plugin-development/README.md](https://github.com/ze-software/ze/blob/main/docs/plugin-development/README.md).
