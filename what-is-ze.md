> **Pre-Alpha.** This page describes behavior that may change.

Ze is a network operating system with programmable routing. It speaks BGP, manages network interfaces, programs the kernel FIB, and serves one config tree over an SSH-accessible CLI, a web UI, a REST + gRPC API (both transports share one engine), gNMI, and an MCP server for AI assistants. A Birdwatcher-compatible Looking Glass gives a read-only public view. Everything beyond the supervisor is a plugin. Plugins can be Go modules compiled into the binary, or external processes written in any language that reads and writes lines.

The engine itself has no knowledge of BGP. It is a supervisor that composes a message bus, a config provider, and a plugin manager. BGP is implemented as a subsystem that plugs into those pieces like any other protocol, which is how interface management and the FIB pipeline slot in later without touching the core. That is the whole point of the architecture, and it is described in more detail on the [architecture page](architecture).

## What Ze is not

Ze is not tied to one kind of install. You can run it as a service on an existing Linux box, like you would run ExaBGP, FRR, or BIRD, in a [Docker container](docker), or as an immutable [appliance](appliance) built with Linux and gokrazy, with a read-only root filesystem and persistent storage under `/perm`. You also do not have to use all of it: a route-injection deployment can use the BGP functions and configure nothing else.

Ze is not a Quagga or FRR fork. There is no shared lineage with either codebase. It is not a mature multi-protocol routing suite either: Ze does BGP, OSPFv2/OSPFv3, IS-IS, BFD, LDP, RSVP-TE, L2TP/PPP, PPPoE, IPsec/IKE, static routes, VRRP, and route redistribution. Its OSPF and IS-IS are native but young and still partial, and PIM is not implemented. If you need a production-proven IGP suite, use FRR.

Ze is not production-ready. The core engine works, but there are no releases, zero production deployments, and the APIs and config syntax are unstable. The [status page](status) is the honest list of what works and what does not.

## The headline features

The features are grouped by what they let you do, not by internal component name.

**Programmable BGP.** JSON events out, text or hex commands in. You can write a plugin in Go that links into the binary, or an external process in Python, Rust, or anything else that speaks the line protocol. ExaBGP users will recognise the model immediately, because Ze is its successor.

**YANG-modeled configuration with atomic commits.** Every config field, every CLI prompt, and every web UI form is driven by a YANG schema. Edits happen in a per-user draft session. You run `diff`, `commit`, and if needed `rollback`, or `commit confirmed` with an auto-rollback timer. No daemon restart.

**One config tree behind every operator surface.** The CLI, web UI, MCP, gNMI, and the REST + gRPC API work on the same tree through the same validators. The Looking Glass reads and never writes. REST and gRPC share one API engine: the same commands, the same output, different wire formats. An AI assistant using the MCP server sees the same schema as a human editing at the CLI.

**Chaos testing as a first-class citizen.** `./le chaos run`, the chaos orchestrator in Ze's development launcher, runs deterministic fault injection against a live Ze and verifies protocol-level invariants. It is not an add-on, it is part of how the project is built. See the [chaos testing section](chaos-testing).

**Plugin ecosystem.** `show plugin list` reports the registered plugins, covering the RIB, route server, route reflector, graceful restart, RPKI, AIGP, BFD, BMP, route filters (community, AS-path, AS-path-length, prefix, attribute modify, private-AS removal), route refresh, Role (RFC 9234), FIB backends (kernel, VPP, P4), route redistribution, and every non-unicast address family (EVPN, FlowSpec, BGP-LS, VPNv4, VPNv6, labeled unicast, VPLS, MVPN, RTC, MUP, SR Policy). IPv4 and IPv6 unicast and multicast are built into the engine itself. Run `show plugin list` for the current list.

**L2TP/PPP BNG.** Native L2TPv2 (RFC 2661) subsystem: tunnel and session FSMs, PPP negotiation (LCP, CHAP/PAP/MS-CHAPv2 authentication, IPCP/IPv6CP), kernel data plane via `l2tp_ppp`, and subscriber route redistribution into BGP.

**BFD for sub-second failure detection.** Full RFC 5880/5881/5882/5883 implementation with echo mode, keyed SHA1/MD5 authentication, BGP peer opt-in, and Prometheus metrics.

**VPP data plane.** Optional VPP integration for DPDK-speed forwarding. It works, but it is not supported in the first release, which uses the kernel data plane. Ze manages the VPP process lifecycle, binds NICs, programs the FIB via GoVPP, manages interfaces, and exports stats telemetry.

**Firewall and traffic control.** An nftables backend with commit-time capability checks, stateful rules, conntrack, and per-interface queueing disciplines. A VPP backend exists too, and like the rest of VPP it is not supported in the first release.

**Containers.** Ze runs OCI containers itself on Linux, from the same config tree, with their own networks, volumes and resource limits. See [Containers](containers).

## How Ze relates to ExaBGP

Ze is the successor to [ExaBGP](https://github.com/Exa-Networks/exabgp), written by the same author. The programmable model is the same: processes read structured events from stdin and write text commands to stdout. What changes is everything under the hood. Ze is written in Go instead of Python, is multithreaded, supports far more address families end to end, and has a typed plugin SDK for deeper integration than the line protocol allows.

If you already run ExaBGP, `ze exabgp migrate` converts most config files, and `ze exabgp plugin` runs your existing scripts unchanged through a bridge. The [ExaBGP migration guide](exabgp-migration) is the right entry point.

## See also

- [Architecture](architecture) for the mental model.
- [Status](status) for what works today.
- [Quick start](quick-start) to get a peer up in five minutes.
- [Comparison](comparison) against FRR, BIRD, GoBGP, OpenBGPd, and ExaBGP.

> Adapted from [main/docs/why-ze.md](https://github.com/ze-software/ze/blob/main/docs/why-ze.md) and [main/README.md](https://github.com/ze-software/ze/blob/main/README.md).
