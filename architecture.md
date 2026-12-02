> **Pre-Alpha.** This page describes behavior that may change.

This page is the mental model. It covers the four things that make up Ze, how a BGP UPDATE travels through the system, and where plugins get to intercept it. It is deliberately short. If you want the deep version, read [core-design.md](https://github.com/ze-software/ze/blob/main/docs/architecture/core-design.md), [overview.md](https://github.com/ze-software/ze/blob/main/docs/architecture/overview.md), and [system-architecture.md](https://github.com/ze-software/ze/blob/main/docs/architecture/system-architecture.md) in the main repo. A rendered SVG of the full diagram lives at [ze-architecture.svg](https://github.com/ze-software/ze/blob/main/docs/ze-architecture.svg).

## The four things

The engine knows nothing about BGP. It is a supervisor that wires four components together and starts them in the right order.

**The Supervisor** (`internal/component/engine/`) owns the startup and shutdown sequence. It creates the bus, the config provider, and the plugin manager, then starts subsystems. It has no protocol knowledge of its own. Adding a new protocol later does not require touching the engine.

**The Bus** (`pkg/ze/eventbus.go`) is a content-agnostic pub/sub backbone. Topics are hierarchical with `/` separators and subscriptions match on a prefix. Payloads are opaque bytes (JSON for the FIB pipeline, nil for simple notifications). The bus is used for cross-component signals that do not need to be strongly typed. Hot-path BGP data does not go through the bus.

**The ConfigProvider** is the single authority for the config tree. Built-in YANG schemas live in `yang/` directories beside each package and compile at build time. A YANG-parsed tree is pushed in via `SetRoot()`, at boot and at every reload, in the plugin-facing lowering that keeps the entry order of ordered lists. Subsystems and plugins read their own slice of the tree out, by path. SIGHUP (or a commit) triggers a re-parse and a `SetRoot()`, which is how add-remove-update-a-peer at runtime works without a restart. A reload that fails replays the previous snapshot to the plugins.

**The PluginManager** (`internal/component/plugin/manager/`) owns plugin lifecycle: spawning in-process plugins via DirectBridge, spawning external plugins via a `ProcessSpawner`, running the five-stage handshake, dispatching events, and routing commands back. Operators declare plugins, external programs, and message delivery overrides under the unified `bus { }` block (which replaced the retired `plugin { }` and `attach process` blocks). Every plugin declares a `Registration` with its config roots, event types, send types, and dependencies, and the manager handles the rest. Plugins are discovered through `init()` registration, never imported directly by the engine, because any plugin may run as an external process.

BGP itself is a subsystem (`internal/component/bgp/reactor/`) that plugs into those four components the same way any other protocol does. Interface management (`interface`) and the FIB pipeline (`rib`, `fib-kernel`, `fib-dummy`, and post-release `fib-vpp`) follow the same pattern. Across the codebase, Ze organizes 47 component directories (`internal/component/`), 71 system plugin directories (`internal/plugins/`), and 31 BGP plugin directories (`internal/component/bgp/plugins/`). If your config has no `bgp { }` block, BGP does not load. If you add one and SIGHUP, it loads. This is the "modular deployment" property of the engine.

## Inside the BGP subsystem

The BGP subsystem is the part that most operators think of as "Ze". It is built from five layers, which run in-process and talk through direct calls rather than the bus.

**Peer FSMs** implement the RFC 4271 state machine: Idle, Connect, Active, OpenSent, OpenConfirm, Established. One goroutine per peer handles timers, TCP, and the read loop.

**The Wire layer** (`internal/core/bgp/wire/`, `internal/component/bgp/wireu/`) parses BGP messages lazily. A received UPDATE becomes a `WireUpdate`: a thin struct holding a byte slice reference into the TCP read buffer plus a `ContextID` identifying the peer's negotiated capabilities. Nothing is decoded into intermediate structs on the receive path. Iterators parse attributes and NLRI on demand.

**Capability negotiation** (`internal/core/bgp/capability/`) tracks what each peer agreed to (ASN4, ADD-PATH, Extended Messages, Extended Next-Hop, Route Refresh, Graceful Restart, Role, Hostname, Software Version). The `ContextID` lets the reactor decide at forward time whether wire bytes can be sent to a destination peer unchanged (same context) or must be re-encoded (different context).

**The Reactor** (`internal/component/bgp/reactor/`) is the event loop and BGP message cache. Every received UPDATE gets a `message-id` and is cached as `WireUpdate + metadata`, so that plugins can ask to forward or withdraw by id later without paying the parse cost again.

**The EventDispatcher** (`internal/component/bgp/server/`) is the plugin-facing bridge. Internal plugins receive a `*rpc.StructuredEvent` via DirectBridge, which is a `*RawMessage` containing the cached `WireUpdate`, not a JSON round-trip. External plugins receive formatted JSON text on a pipe, with base64-encoded wire bytes inside. The format negotiation happens once at handshake.

## How a BGP UPDATE flows

The receive path is the hot path, so the reactor works hard to avoid copies and parsing. Two redistribution models share the same cache.

In the **ExaBGP model**, plugins control redistribution themselves. A received UPDATE is parsed lazily into a `WireUpdate`, cached against a `message-id`, and delivered as an event to subscribed plugins. Each plugin decides what to do with it: store it, drop it, forward it to other peers by id, or rewrite and forward it. There is no automatic best-path selection on this path.

In the **RIB model**, the `bgp-rib` plugin generates a RIB entry from the same cached `WireUpdate`. From there, route generation runs the way operators expect: best-path selection picks a winner, the result is fanned out to eligible ordinary peers and route-server clients, and the egress filter chain runs per destination.

```
TCP recv -> WireUpdate (lazy) -> Reactor cache --+--> EventDispatcher --> ExaBGP-style plugins
                                                 |       (forward by id, drop, rewrite)
                                                 |
                                                 +--> bgp-rib --> RIB entry --> Best path
                                                                                     |
                                                                                Per-peer egress
                                                                                     |
                                                                                  Wire out
```

Both flows share the same copy-on-need optimisation. When a forward target shares the source peer's `ContextID`, the cached wire bytes go straight back out. No parsing, no re-encoding. When the contexts differ, or when an egress filter on the destination peer queues a modification against its `ModAccumulator`, a progressive build walks the cached attributes, applies the modifications, and emits a freshly encoded UPDATE. The accumulator is lazy: if nothing needs to change, no allocation happens at all.

The announce path goes the other way. A plugin command (text or hex) goes through `ParseUpdate`, which builds a `WireUpdate` once, and the reactor sends it to the selected peers.

## Where plugins hook in

Plugins are the interesting part. There are five hook points, and a plugin can use any combination of them.

**Event subscribers.** Any plugin can subscribe to events the reactor emits: session state changes, received UPDATE, sent UPDATE, withdrawals, NOTIFICATION, cache eviction. This is how `bgp-rib` builds its store, how `bgp-adj-rib-in` replays raw hex, and how monitoring plugins get their data.

**Ingress and egress filters.** Every route-processing step is a member of the peer's filter list, declared at bgp, group or peer level in `filter { import { filters [ ... ]; final accept; } export { ... } }`. Each present direction needs a `final` decision. Ingress filters run when a route is received, after the engine's own loop detection and before the route is cached, and can attach read-only metadata to it. Egress filters run when a route is sent and emit attribute modifications against a `ModAccumulator`; the engine owns no egress step of its own.

A procedure that a feature's config implies is auto-inserted into that list by the feature's own plugin, through `filter-insertions` in its stage-1 registration, and stays visible like any other member. A required one refuses an operator edit that removes, moves or deactivates it. The RFC 9234 Role plugin works this way: `bgp-role:otc-ingress` and `bgp-role:otc-egress` run at the head of the list of each peer with a role, and the egress member adds the OTC attribute, when the route carries none, toward a customer, a peer or a route-server client (RFC 9234 Section 5). The config loader reads only the declarations and names no plugin.

The Loc-RIB import chains of `isis`, `ospf`, `static`, `connected` and `rib` use the same `policy {}` filter instances, through in-process route evaluators each filter type registers.

**Command handlers.** A plugin can register CLI and API commands. The same schema drives the CLI, the web UI, the REST API, the Looking Glass, and the MCP server, so exposing a command exposes it on every surface at once.

**NLRI family handlers.** Every non-unicast address family ships as a plugin (EVPN, FlowSpec, VPNv4, VPNv6, labeled unicast, BGP-LS, VPLS, MVPN, RTC, MUP). The plugin registers decode and encode functions against the family identifier, and the reactor dispatches to them by family. IPv4 and IPv6 unicast and multicast are built into the engine itself because they predate the plugin interface.

**Config schema augmentation.** A plugin can augment another plugin's schema. Graceful Restart, for example, augments the BGP peer schema so that `peer x { session { capability { graceful-restart { ... } } } }` is a valid path even though the `bgp-gr` plugin is logically separate.

## Command surface ownership

Every CLI command, schema definition, and show handler is owned by the plugin or component that implements the feature. Commands register themselves in `register.go` via the leaf registry pattern. The verb-first grammar (`show bgp peer list`, `request peer <sel> teardown`, `clear dns cache all`) is consistent across the 47 components, 71 system plugins, and 31 BGP plugins.

For the architectural details, see [command-ownership.md](https://github.com/ze-software/ze/blob/main/docs/architecture/command-ownership.md).

## Deep dive

- [core-design.md](https://github.com/ze-software/ze/blob/main/docs/architecture/core-design.md). The canonical architecture reference.
- [overview.md](https://github.com/ze-software/ze/blob/main/docs/architecture/overview.md). The guided tour.
- [system-architecture.md](https://github.com/ze-software/ze/blob/main/docs/architecture/system-architecture.md). Hub mode and external plugin orchestration.
- [command-ownership.md](https://github.com/ze-software/ze/blob/main/docs/architecture/command-ownership.md). Command surface ownership and the leaf registry.
- [mrt.md](https://github.com/ze-software/ze/blob/main/docs/architecture/mrt.md). MRT recording component design.
- [pool-architecture.md](https://github.com/ze-software/ze/blob/main/docs/architecture/pool-architecture.md). AttrPool sharding and deduplication.
- [runner-architecture.md](https://github.com/ze-software/ze/blob/main/docs/architecture/testing/runner-architecture.md). Functional test runner design.
- [ze-architecture.svg](https://github.com/ze-software/ze/blob/main/docs/ze-architecture.svg). The full-resolution diagram.

## See also

- [What is Ze](what-is-ze) for the product pitch.
- [Status](status) for what actually works.
- [Plugin development](plugin-development) for writing your own.

> Adapted from [main/docs/architecture/overview.md](https://github.com/ze-software/ze/blob/main/docs/architecture/overview.md), [main/docs/architecture/core-design.md](https://github.com/ze-software/ze/blob/main/docs/architecture/core-design.md), and [main/docs/architecture/system-architecture.md](https://github.com/ze-software/ze/blob/main/docs/architecture/system-architecture.md).
