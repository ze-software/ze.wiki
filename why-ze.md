> **Pre-Alpha.** This page describes behavior that may change.

This is the long version of "what is this for, should I care". It covers what Ze is good at, what it is bad at, and the honest trade-offs you take when you pick it. If you want the five-minute version, read [What is Ze](what-is-ze). If you want the per-feature comparison against every other open-source BGP daemon, read [comparison](comparison).

## When Ze is the right tool

### Programmable route injection

This is the core use case. If your problem is "receive BGP events in my Python, Go, or Rust program and inject routes back", Ze was built for you. JSON events out, text commands in, any language that reads and writes lines. ExaBGP pioneered this model and is deployed worldwide for DDoS mitigation, traffic engineering, and SDN integration. Ze is its successor. Same programmable model, multithreaded, broader protocol coverage, and a typed plugin SDK for deeper integration than the line protocol allows.

Your controller stays a separate program, in a language you choose, and it can run beside the rest of what Ze does for the device: interfaces, route installation, firewall, IPsec, L2TP and PPPoE. You can use the BGP functions without configuring any of those. The [comparison page](comparison) shows what other daemons offer for the same job.

### BGP monitoring and analysis

Ze decodes every common address family and every common path attribute. `ze bgp decode` turns hex wire bytes into structured JSON. The event subscription stream gives you every state transition and every route change in real time. The Adj-RIB-In plugin can replay raw hex for forensic analysis. If your problem is observing sessions, parsing UPDATEs, or building a monitoring tool, Ze saves you writing a BGP parser.

### Route server with custom policy

Ze separates the engine from policy. The engine handles the FSM, the wire parsing, and message forwarding. Plugins handle RIB storage, best-path selection, route-server forwarding, and Graceful Restart. Everyday policy is configuration: named filters and `statement` chains under `policy { }`, applied per peer and per direction. See [Route policy](route-policy). When that is not enough, you write policy in Go as a plugin, in Python as an external process, or in anything else that speaks the line protocol.

For IX operators who need policy that goes beyond prefix lists and AS-path regex (integration with member databases, real-time RPKI feeds, custom business rules), a plugin can call out to whatever holds the answer.

### ExaBGP migration

`ze exabgp migrate` converts ExaBGP configuration files. `ze exabgp plugin` runs existing ExaBGP processes with Ze as the BGP engine. If you have ExaBGP deployments today and you want multithreading, broader address-family support, or the plugin ecosystem, Ze is a migration path that does not require rewriting your scripts. The [ExaBGP migration guide](exabgp-migration) is the operational entry point.

### Wire-level protocol tooling

Some of Ze is useful without running a daemon at all. `ze bgp decode` and `ze bgp encode` convert between human-readable route descriptions and BGP wire bytes. `ze config validate` checks configuration files offline. `ze schema methods` introspects the YANG-modeled RPC surface. These are standalone tools for protocol debugging, test generation, and education.

## When Ze is the wrong tool

### You need a production-proven router

Ze has a FIB pipeline, static routes, connected and kernel route redistribution, policy routing, MPLS FIB programming, firewall, and interface management in tree. Those pieces are still pre-release. VPP forwarding works too, but it is not supported in the first release. If you need an established release and a support process, use an implementation that already has them. Treat Ze's dataplane features according to the status labels on the [status page](status).

### You need a full routing suite

Ze does BGP, OSPFv2/OSPFv3, IS-IS, BFD, LDP, RSVP-TE, static routes, VRRP, route redistribution, IPsec/IKE, L2TP/PPP, and PPPoE. Its OSPF, IS-IS and PPPoE are experimental and partial, and it does not implement PIM. That a protocol is in the binary is a reason to try it in a lab, not a reason to assume the whole suite is ready for your network.

### You need proven production stability

Ze has never been released. The test coverage is extensive (unit tests, functional tests, fuzz testing, chaos testing, and interop tests against other implementations such as FRR, BIRD and GoBGP). Those tests are evidence about specific behaviour. They do not establish a history of production operation. Production stability comes from production use, and Ze has none.

### You need features Ze does not have

See the [comparison page](comparison) for the full matrix.

| Missing feature | Impact | Alternative |
|---|---|---|
| Mature OSPF / IS-IS | Ze ships native OSPFv2/OSPFv3 and IS-IS, but both are young and still partial. | FRR, BIRD. |
| BGP confederations | Ze has no confederation support. It parses the AS path segments and no more. IETF [draft-ietf-idr-deprecate-as-set-confed-set](https://datatracker.ietf.org/doc/draft-ietf-idr-deprecate-as-set-confed-set/) deprecates the `AS_CONFED_SET` segment type. | BIRD, FRR, GoBGP. |
| PIM multicast routing | Not implemented. | FRR. |
| Embeddable library | Ze is not importable as a Go library. | GoBGP. |
| TCP-AO (RFC 5925) | Ze authenticates a session with TCP MD5 only. | BIRD, GoBGP, ExaBGP, rustbgpd, freeRtr. |
| VRFs | Ze runs one network instance and refuses a configuration that names another. | See the [comparison](comparison). |

### You need gRPC for every operation

Ze has REST and gRPC transports that expose command discovery and execution, with streaming for the commands that stream, and the gRPC service adds configuration sessions. The service uses Ze's own command model, so an integration written for another daemon's protobuf service needs an adapter. API completion is not implemented, and the feature is experimental. If your infrastructure is built around gNMI and YANG-modeled config, check the Ze gNMI guide and current API status before deciding.

### You need a permissive licence

Ze is AGPL-3.0-only. If your project requires a permissive licence, Ze does not meet that requirement.

### You need a large contributor community

Ze is developed with AI coding assistants, with Thomas Mangin directing the architecture and the development decisions. Specifications, tests and independent review constrain that process. For infrastructure you depend on, the bus factor matters. If your organisation requires a larger maintainer team or a contracted support arrangement, weigh that separately from the feature list.

## Honest trade-offs

### The plugin architecture

Ze's most distinctive design choice is also its most controversial: the RIB, best-path selection, Graceful Restart, and route-server forwarding are plugins, not part of the engine.

**The upside.** Any of them can be replaced, extended, or written in another language. The engine stays a minimal BGP speaker. New behaviour lands without touching the engine. External plugins run as separate processes, so a plugin crash does not kill the daemon.

**The downside.** Correctness is distributed across process boundaries. A GR bug could be in the plugin, in the IPC encoding, in the event dispatch, or in the cache forwarding path.

**The mitigation.** The shipped plugins all run in-process via DirectBridge, which bypasses IPC serialisation entirely. Internal plugins share the daemon's address space, so they get no isolation from it. The IPC overhead only applies to external plugins, which are out-of-process by design for isolation.

### Performance depends on the workload

Ze is written in Go. These are the costs that come with it, and what Ze does about each.

| Factor | Mitigation |
|---|---|
| Garbage collection | Pool-based dedup, `sync.Pool` for hot-path structs, stack-allocated caches. |
| Goroutine scheduling | Long-lived workers on channels; no per-event goroutines. |
| Bounds checking | Unavoidable in Go. |
| Interface dispatch | Concrete types in hot paths where possible. |

These techniques reduce particular costs, and their effect on throughput depends on the workload. There is no honest single percentage for "the cost of Go" or "the cost of a plugin boundary". The [performance page](performance) describes measured scenarios with their dates and environments. For a deployment decision, measure your own route counts, policies and peer topology, and check that every expected route arrives.

### Zero-copy claims

Ze's `WireUpdate` holds a byte-slice reference into the TCP read buffer. Lazy parsing avoids decoding into intermediate structs. When source and destination peers share the same encoding context, UPDATE messages are forwarded as cached wire bytes with no parsing at all.

This is not zero-copy in the strictest sense. Go's TCP layer copies bytes from the kernel into a Go slice. True zero-copy (kernel buffer to userspace without copying) requires `io_uring` or `mmap`, which Go does not expose. "Zero-copy" in Ze means no additional copies within the application, after the initial TCP read. The TCP read copy is a single `memcpy` per message.

### Custom IPC instead of gRPC

Ze uses a custom multiplexed text protocol (`#<id> <verb> [<json>]`) for plugin communication instead of gRPC. That was deliberate.

The protocol is human-readable and debuggable with `cat`. There is no code generation, no `.proto` files, no generated stubs, no protobuf dependency. Any language that reads and writes lines can be a plugin. There is no HTTP/2 framing overhead for in-process communication.

The cost is that every new RPC requires hand-writing a handler on both sides, and there is no auto-generated client library for external consumers. For a project with a small contributor base that is manageable. For a large ecosystem with many third-party integrations gRPC would scale better.

## See also

- [What is Ze](what-is-ze) for the five-minute version.
- [Architecture](architecture) for the mental model.
- [Status](status) for what actually works today.
- [Comparison](comparison) for the line-by-line feature matrix.

> Adapted from [main/docs/why-ze.md](https://github.com/ze-software/ze/blob/main/docs/why-ze.md).
