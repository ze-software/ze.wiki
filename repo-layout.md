> **Pre-Alpha.** This page describes behavior that may change.

The Ze repo is organized around three top-level Go directories (`cmd/`, `internal/`, `pkg/`) and supporting directories for docs, tests, standards, and tooling. This page is a fast tour. When you need more than a tour, the canonical map is `main/AGENTS.md`.

## The top level

```text
main/
├── cmd/                  # Executables (programs)
├── internal/             # Unexported packages
├── pkg/                  # Exported packages (SDK surface)
├── docs/                 # In-tree documentation
├── standards/            # Standards contracts: standards/rfc/ and standards/<publisher>/
├── features/             # Feature declarations generating docs/features.md
├── plan/                 # Specs and design planning documents
├── test/                 # Functional test fixtures (.ci files)
├── third_party/          # Vendored third-party code
├── ai/                   # Agent rules, maps, and code patterns
├── le                    # Launcher: builds and execs the le development entry point
├── ze                    # Launcher: builds and execs the ze daemon and CLI
├── README.md             # Project statement
├── CONTRIBUTING.md       # Contribution process
├── AGENTS.md             # Project-specific agent instructions and architecture map
└── CLA.md                # Contributor licence agreement
```

`AGENTS.md` is the first file to read if you plan to touch the code. Everything else in this page is expanded from it.

## The executables

Each subdirectory under `cmd/` is a Go main package that produces one binary.

| Binary | Purpose |
|---|---|
| `ze` | The daemon, CLI, SSH server, web UI, Looking Glass, MCP, and every subcommand. |
| `le` | Development launcher built from `cmd/ze` with build tag `ze_le`. Carries `./le test`, `./le chaos run`, `./le chaos fuzz`, `./le perf`, `./le mrt`, and `./le build gokrazy`. |
| `ze-installer`, `ze-serial-shell` | Target binaries cross-compiled for the appliance. |
| `ze-docker-host` | Docker host helper binary. |

The former standalone `ze-chaos`, `ze-perf`, `ze-analyse`, and `ze-test` binaries are retired and folded into `./le`. There is no shared build target. The `./ze` and `./le` launchers build `bin/ze` and `bin/le` on first use, and a functional or integration run builds the binaries it needs into the invoking session's own directory (`internal/le/functional/binaries.go`), so two sessions never share one.

## internal

`internal/` is the bulk of the codebase. Components are independent unless they explicitly depend on each other, and they communicate through `init()` registration instead of direct imports. Built-in YANG schemas live in `yang/` directories beside each package and compile at build time.

### Components

`internal/component/` holds the subsystem directories. Core infrastructure and key subsystems include:

| Directory | Subsystem |
|---|---|
| `bgp/` | The BGP engine: reactor, FSM, wire parser, peer lifecycle, message cache. |
| `config/` | Config loading, YANG parser, commit workflow, archive, validators. |
| `cli/` | The interactive shell and the editor state. |
| `ssh/` | The SSH server. |
| `web/` | The HTTPS web UI and the REST API handlers. |
| `lg/` | The Looking Glass server and the AS path graph renderer. |
| `mcp/` | The MCP server. |
| `iface/` | Interface management via netlink. |
| `resolve/` | DNS, Team Cymru, PeeringDB, IRR, and RIR resolution backends (`resolve/dns/` for built-in DNS). |
| `telemetry/` | Prometheus metrics. |
| `cmd/` | Command dispatch and execution. |
| `command/` | CLI command definitions and pipe layer. |
| `engine/` | The supervisor. |
| `hub/` | Plugin TLS transport and fleet hub (`bus { hub }`). |
| `managed/` | Managed-mode fleet client and hub registry (Experimental / post-release). |
| `plugin/` | Plugin lifecycle, registry, process manager, and generated `all/all.go`. |
| `authz/` | Authorization and login-service enforcement. |
| `doctor/`, `support/` | Pre-start and runtime readiness checks, tech-support archive generator. |
| `firewall/`, `gnmi/`, `ike/`, `l2tp/`, `mpls/`, `mtu/`, `pki/`, `policy/`, `sysrib/`, `traffic/` | Additional network OS components (`vpp/` is post-release). |

The EventBus interface is defined in `pkg/ze/eventbus.go`, not in a separate component directory.

### BGP plugins

`internal/component/bgp/plugins/` holds the BGP plugin directories. Each plugin is a self-contained directory with its `register.go`, handler code, built-in YANG schema under `yang/`, and tests.

```text
internal/component/bgp/plugins/
├── rib/                  # bgp-rib
├── adj_rib_in/           # bgp-adj-rib-in (and opt-in bgp/pre-policy-rib)
├── rs/                   # bgp-rs (route server)
├── rr/                   # Route reflector
├── gr/                   # bgp-gr (Graceful Restart, LLGR)
├── bmp/                  # BMP receiver and sender
├── rpki/                 # bgp-rpki
├── rpki_decorator/       # bgp-rpki-decorator
├── role/                 # BGP Role (RFC 9234)
├── epe/                  # BGP EPE (bgp { epe })
├── ls_export/            # BGP-LS export (bgp { ls-export })
├── watchdog/             # bgp-watchdog
├── healthcheck/          # bgp-healthcheck
├── route_refresh/        # bgp-route-refresh
├── aigp/                 # bgp-aigp
├── hostname/             # bgp-hostname
├── softver/              # bgp-softver
├── llnh/                 # bgp-llnh
├── capa/, cmd/           # Capability negotiation and BGP CLI command providers
├── filter_*/             # Policy filters (aspath, community, irr, modify, path_asn, prefix, ...)
└── nlri/                 # bgp-nlri-* (EVPN, FlowSpec, VPN, BGP-LS, ...)
```

### System plugins

`internal/plugins/` holds the non-BGP plugin directories, handling domain policy outside the BGP engine and CLI verb providers (`*-cmd`). Examples include `fib/` (`fib/kernel`, `fib/dummy`, and post-release `fib/vpp`), `iface/`, `firewall/`, `ospf/`, `isis/`, `ldp/`, `rsvpte/`, `vrrp/`, `static/`, `irr/`, `flowexport/`, `trafficusage/`, `dhcpserver/`, `dnsresolver/`, `ntp/`, `exabgp/`, `init/`, `support/`, `thanks/`, and `container/`. Configuration binds plugins and external programs under the unified `bus { }` block.

### Core

`internal/core/` holds cross-cutting leaf packages that do not belong to a single subsystem: the report bus, structured logging, config environment, registration helpers, plus diagnostic and runtime infrastructure (`flightrec/`, `watchdog/`, `drift/`, `badpacket/`, `supportreg/`, `credits/`).

### Chaos

`internal/chaos/` holds the chaos testing orchestrator's reporter, scheduler, property validators, swarm fuzzer (`fuzz/`), and web dashboard code, driven through `./le chaos run` and `./le chaos fuzz`.

## pkg

`pkg/` is the exported surface. Anything here is meant to be importable from outside the repo.

| Directory | Purpose |
|---|---|
| `pkg/plugin/sdk/` | The Go plugin SDK: `NewFromEnv`, `Run`, the `On*` callbacks, the engine calls. |
| `pkg/plugin/rpc/` | The plugin wire protocol (message framing, MuxConn). |
| `pkg/ze/` | Re-exports the stable Ze API surface. |
| `pkg/zefs/` | The blob-store filesystem used for config storage. |
| `pkg/fleet/` | The fleet manager client. |

## docs

In-tree documentation. The wiki adapts from here but does not replace it. Subdirectories:

- `docs/guide/` - operator-facing guides.
- `docs/features/` - per-feature reference.
- `docs/architecture/` - deep architecture docs.
- `docs/plugin-development/` - plugin SDK reference.
- `docs/research/` - design research and analysis.
- `docs/exabgp/` - ExaBGP comparison and migration notes.

## test

Functional test fixtures, organized by category (`decode/`, `editor/`, `encode/`, `integration/`, `internet/`, `interop/`, `managed/`, `parse/`, `perf/`, `plugin/`, `reload/`, `stress/`, `ui/`, `web/`, `exabgp/`, `exabgp-compat/`, `chaos-web/`, ...). Each test is a `.ci` file: a small scripting language for the functional test runner driven by `./le test`.

## le

The development entry point. `le` at the root is a `/bin/sh` dispatcher that builds `cmd/ze` under the `ze_le` build tag from HEAD into `bin/builds/<commit time>-<sha>/le` and execs the newest good build; every gate, generator, suite and report is compiled Go under `internal/le/`. Run `./le` with no arguments to see the groups, and `./le help` for every command.

`./le repo update` writes the generated artifacts, the plugin import file that pulls every in-tree plugin into the binary among them (`internal/component/plugin/all/all.go`). `./le repo inventory` and `./le cli list` are the census reports. `./le doc yang-contract doc-drift` and `./le doc yang-contract command-contract` are the documentation gates.

## standards

Standards contracts and compliance indices. `standards/rfc/` holds the RFC indices, requirements, extraction sign-offs, and short extracts (moved from `rfc/`). Non-RFC publisher contracts live under `standards/<publisher>/` (`grub/`, `linux/`, `onie/`, `uefi/` and others).

## plan

The spec directory. Every feature lands as a spec under `plan/` before any code is written. `plan/templates/TEMPLATE.md` is the template, and the maintainer's workflow is spec-first.

## ai and .claude

`ai/` holds the authoritative agent rules (`ai/rules/`), patterns (`ai/patterns/`), doors (`ai/doors/`), and code-to-doc maps. `.claude/` holds synced Claude Code rules, hooks, and slash commands.

## See also

- [Building](building) for the build and test actions.
- [Contributing](contributing) for the contribution workflow.
- [Coding standards](coding-standards) for the rules that land inside files.
- `main/AGENTS.md` for the canonical repo map.

> Adapted from [main/ai/INSTRUCTIONS.md](https://github.com/ze-software/ze/blob/main/ai/INSTRUCTIONS.md).
