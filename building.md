> **Pre-Alpha.** This page describes behavior that may change.

Building Ze from source is a single command if you have Go 1.26 and a working toolchain on the path. CGO is disabled globally. `./le` is the repository's development entry point and the source of truth for every build, test, and verification action; typing `./le` on its own lists them all grouped by category. This page is the short version.

## Prerequisites

You need Go 1.26 or newer. The repo and the module path are both `github.com/ze-software/ze`.

```bash
go version    # 1.26 or newer
git clone https://github.com/ze-software/ze.git
cd ze
```

If you only want a `ze` binary and no checkout, `go install` works, but it needs the feature tags spelled out because they are off by default:

```bash
go install -tags 'ze_core ze_distro ze_anomaly ze_as112 ze_bfd ze_bgp ze_bmp ze_copp ze_cos ze_ddos ze_dhcpserver ze_exabgp ze_flowexport ze_geodns ze_gnmi ze_grpc ze_ike ze_isis ze_l2tp ze_ldp ze_lg ze_mcp ze_mpls ze_mrt ze_ntp ze_ospf ze_policyroute ze_pxe ze_radius ze_rest ze_rsvpte ze_ssh ze_tacacs ze_telemetry ze_trafficusage ze_vpp ze_vrrp ze_web' github.com/ze-software/ze/cmd/ze@latest
```

## The shortest path

`./le` builds itself on first use, and every native test and verification action builds the binaries it needs into the calling session's own directory. There is no shared `bin/ze` to build first.

```bash
./le verify current mode full
```

When you want a `ze` binary of your own, one `go build` produces it. The feature tags are off by default, so derive them from `feature-gates.txt`:

```bash
CGO_ENABLED=0 go build \
  -tags "ze_core ze_distro $(awk '$1 ~ /^ze_/ {print $1}' feature-gates.txt | sort -u | tr '\n' ' ')" \
  -o bin/ze ./cmd/ze
```

The other personalities are the same command with another tag set: `ze_test` for the functional test driver, `ze_chaos ze_bgp` for the chaos orchestrator, `ze_analyze` for the MRT and RIB analysis tool, and `ze_perf ze_bgp` for the benchmark tool. Every le-driven build injects the version via `ldflags` from the current date, in the form `YY.MM.DD`.

## Protocol buffer toolchain

Regenerating the gRPC API stubs requires `protoc` on the PATH. It is only needed if you edit `api/proto/*.proto`; the committed generated Go files are enough for a normal build.

```bash
./le setup tools            # Install protoc and the rest of the dev toolchain
./le setup proto-generate   # Regenerate api/proto/*.pb.go
```

`./le setup proto-generate` builds `protoc-gen-go` and `protoc-gen-go-grpc` itself from the versions `go.mod` pins, so only `protoc` comes from elsewhere. `./le setup tools` installs it through your system package manager, or take it from the [protocol buffers release page](https://github.com/protocolbuffers/protobuf/releases). See [gRPC API](grpc-api) for the resulting service surface.

## Gokrazy VM appliance

`ze appliance build` assembles the bootable VM image: it builds the ZeFS database, runs `gok`, and formats and injects the `/perm` ext4 partition. `ze appliance run <name>` boots the result in QEMU for testing. The binary that drives these on the build host is `ze-host`, which `./le build-artifacts host` produces. The full appliance build walkthrough is on the [appliance](appliance) page.

`ze appliance kernel` builds or materializes the runtime kernel the appliance and every QEMU target boot. It goes through a durable cache under `~/.cache/ze`, keyed on architecture and resolved config, so a second build with the same key materializes instead of spending about 30 minutes. `./le build-artifacts host` owns that cache key, which is why every QEMU target declares it as a prerequisite.

## Build tags

Ze uses a unified binary with positive build tags to select personalities. The main binary (`bin/ze`) is built with the `ze_core` tag. Other binaries are build-tag variants of the same source:

| Binary | Build tag | Purpose |
|---|---|---|
| `bin/ze` | `ze_core` | Daemon, CLI, SSH server. |
| `bin/ze-test` | `ze_test` | Functional test driver. |
| `bin/ze-chaos` | `ze_chaos` | Chaos testing orchestrator. |
| `bin/ze-perf` | `ze_perf` | Performance benchmark tool. |
| `bin/ze-analyze` | `ze_analyze` | MRT and RIB analysis tool. |

Additional tags layer features on top:

| Tag | Purpose |
|---|---|
| `ze_distro` | Linux distribution features (systemd, package management). |
| `ze_appliance` | Appliance management commands. |
| `ze_setup` | Build tooling and setup commands. |
| `ze_stripped` | Minimal build with reduced feature set. |
| `maprib` | Swaps the BART trie RIB for a Go map (benchmarking). |

```bash
ZE_TAGS=maprib ./le test-unit bgp          # every le-driven build and test carries the extra tag
go build -tags 'ze_core maprib' ./cmd/ze   # or name it directly
```

## Feature gates

Beyond the personality tags above, Ze can compile whole subsystems out at build time. Each optional subsystem is guarded by a `ze_<feature>` build tag. Leaving the tag off drops that subsystem's code from the binary, for a smaller image and less attack surface. A build with a subsystem compiled out does not link it and rejects its config block as unknown.

The default-on set lives in one place, `feature-gates.txt`, and every consumer derives from it: `internal/le/gotoolchain` for every native build and test, the functional-test build tags, the plugin-import generator, the tier check, and the generated tag lists in `.golangci.yml`, `gokrazy/ze/config.json`, the quickstart `go install` line, and the CodeQL workflow. Adding a gate is a one-line edit to that file plus `./le repository generate`. Every native build carries every default-on feature; `ze-stripped` is built with `ze_core ze_ssh` alone and drops the rest; a bare `go build -tags ze_core` drops all of them.

Thirty-six subsystems gate today.

**Management and API surfaces**

| Tag | Subsystem |
|---|---|
| `ze_ssh` | SSH server (the base operator management plane). |
| `ze_web` | Web interface. |
| `ze_lg` | Looking Glass. |
| `ze_gnmi` | gNMI server. |
| `ze_mcp` | MCP server. |
| `ze_rest` | REST API transport. |
| `ze_grpc` | gRPC API transport. |
| `ze_telemetry` | Prometheus / telemetry exporter. |

**Routing protocols**

| Tag | Subsystem |
|---|---|
| `ze_bgp` | The BGP engine, codec, and every BGP plugin. The largest gate. |
| `ze_bmp` | BMP receiver and sender. Requires `ze_bgp`. |
| `ze_mrt` | MRT routing-information export. Independent of `ze_bgp`. |
| `ze_ospf` | OSPF (v2 and v3). |
| `ze_isis` | IS-IS. |
| `ze_ldp` | LDP. |
| `ze_rsvpte` | RSVP-TE. |
| `ze_bfd` | BFD engine. The `bfd/api` client seam stays always-on. |
| `ze_vrrp` | VRRP. |
| `ze_mpls` | MPLS show-forwarding surface. Kernel MPLS forwarding stays on. |
| `ze_exabgp` | ExaBGP compatibility bridge and the `ze exabgp` root command. |

**Subscriber, VPN, and dataplane**

| Tag | Subsystem |
|---|---|
| `ze_l2tp` | The BNG: L2TP LNS, PPPoE server and client, subscriber management. |
| `ze_ike` | IKEv2 / IPsec control plane. |
| `ze_radius` | RADIUS client and AAA backend. |
| `ze_tacacs` | TACACS+ AAA backend. |
| `ze_vpp` | VPP dataplane and every per-plugin VPP backend. |
| `ze_cos` | Class-of-service profiles. |
| `ze_copp` | Control-plane policing. |
| `ze_policyroute` | Policy-routing engine. |

**Services and telemetry plugins**

| Tag | Subsystem |
|---|---|
| `ze_dhcpserver` | DHCP server. |
| `ze_ntp` | NTP client. |
| `ze_as112` | AS112 reverse-DNS sink. |
| `ze_geodns` | Geo-aware authoritative DNS. |
| `ze_pxe` | Netboot pair: TFTP server plus HTTP image server. |
| `ze_flowexport` | NetFlow v9, IPFIX, and sFlow export. |
| `ze_trafficusage` | Per-host traffic accounting. |
| `ze_anomaly` | Traffic anomaly detection and shaping response. |
| `ze_ddos` | DDoS detection and mitigation responders. |

Build a hardened, minimal daemon or add specific features on top:

```bash
go build -tags 'ze_core ze_ssh' -o bin/ze-stripped ./cmd/ze  # SSH only, all optional features dropped
go build -tags 'ze_core ze_ssh ze_web' ./cmd/ze              # SSH plus web only
go build -tags 'ze_core ze_ssh ze_ospf' ./cmd/ze             # An OSPF-only router, no BGP
```

Gates compose independently where the code allows it. REST and gRPC gate separately, so a build can ship one transport without the other. Metric collection stays linked in every build; only the HTTP exporter is behind `ze_telemetry`, so a no-telemetry binary still records counters but cannot expose them over HTTP.

Two gates depend on another: `ze_bmp` needs `ze_bgp` because BMP monitors the BGP RIB, and the l2tp RADIUS auth plugin needs both `ze_l2tp` and `ze_radius`. `ze_mrt` is deliberately independent, and loads inert without a BGP source.

Some contracts stay always-on so a dropped feature degrades rather than breaks. `bfd/api` is a nil-able seam that BGP, OSPF, and static consume, and every consumer nil-checks it, so a BFD-less build runs those protocols unchanged. Kernel XFRM programming stays on for OSPF RFC 4552 authentication even without `ze_ike`. A config that selects a compiled-out subsystem is rejected as unknown rather than silently ignored, so `ze_tacacs` off means `system { authentication { tacacs {} } }` fails to load instead of falling through to another method.

## Tests

The test actions split by layer so you can run only what you need.

| Action | What it runs |
|---|---|
| `./le test-unit` | Go unit tests, the five component groups plus the installer group. |
| `./le test-unit bgp` | One component group: `bgp`, `core`, `plugins`, `config`, `cli`, `installer`. |
| `./le functional` | Functional tests against the binaries built into your session directory. |
| `./le fuzz run` | All fuzz targets. |
| `./le test-chaos unit` | Chaos simulator unit tests; `cli-unit` runs the reduced-tag CLI tests. |
| `./le verify current mode full` | The full pre-commit gate: lint, wiring and docs, dependency audit, unit, functional, and ExaBGP. |
| `./le verify current mode changed` | The same gate, scoped to the packages your branch touched. |
| `./le verify list mode full` | Print the stage list without running it. |
| `./le repository tracked-build check` | Compile what git holds, not the working tree. |

`./le verify current mode full` is the one that must pass before you submit a patch. CI runs the same population: the workflow asks `./le verify list mode full` for the stage list and splits it across shards, so a green CI and a green local run judge the same stages.

## The tracked-build gate

Every other build and test action here compiles the WORKING TREE. A commit that lands a consumer while its producer stays uncommitted therefore passes every gate and breaks `main` for everyone else. On one day in August 2026 four commits did exactly that, each green at the moment it landed.

```bash
./le repository tracked-build check              # judge HEAD
REV=<sha> ./le repository tracked-build check    # judge any past commit
```

It extracts the commit with `git archive` and compiles the extracted tree over six build-tag flavors. Each flavor names a tag-gated file its own tags must select, and the run counts the selected packages against a floor, because `go build ./...` exits 0 over a pattern that matched nothing buildable. A warm run is about 45 seconds.

The gate is detective rather than preventive: it judges what git already holds, so the commit that breaks HEAD is caught by the next run. `_test.go` files are outside it forever, because `go build` never compiles them.

## Cadence checks

`./le verify current mode full` runs 43 stages and the nightly workflows run about a dozen more. The repository registers many more check, census, and audit actions than either list runs, so the set in neither was run by nobody. The Makefile collected that set into three run targets by how often it is worth running. Those collectors went with the Makefile, and their members are now typed one at a time.

| Cadence | Cost | Members |
|---|---|---|
| Daily | seconds, no Docker and no job admission | `./le repository check`, `./le ste check`, `./le spec status`, `./le journal report`, `./le setup check` |
| Weekly | minutes, local | `./le consistency`, `./le test-chaos lint`, `./le test-chaos unit`, `./le test-chaos cli-unit`, `./le rules router-report`, `./le rfc extraction-status`, `./le vendor-web update-report`, `./le test-health record`, and the reactor race run `./le job run label reactor-race command go test -race -count=20 ./internal/component/bgp/reactor/...` |
| Monthly | needs Docker, QEMU, or root | `./le setup check`, `./le qemu all-tests`, `./le perf-bench evidence-record`, the changed-file mutation run, and `./le ste review` |

A member is a **gate** or a **note**. A gate has a verdict and its non-zero exit fails the run. A note is a census that exits 0 whatever it finds, so it is printed and never fails the run. Every monthly member is a note, because a machine without Docker or QEMU would otherwise learn only that the run always fails.

The weekly members take the same repository-wide job admission as `./le verify current mode full`, so do not start one beside a verify: it queues rather than fails, which looks like a hang.

## Test parallelism

`internal/le/gotoolchain` caps each Go process and test run at a quarter of the available cores, so a verify run does not pin every core on the box. If you want to override that, set `GOMAXPROCS` directly. The Go build cache lives at `cache/go-cache` inside the checkout, not in `TMPDIR`, because Unix socket tests can hit the path-length limit on `/tmp`. `cache/` is a symlink to a durable location outside the tree, so wiping scratch does not cost you a full rebuild.

Go through `./le` rather than calling `go test` directly. A bare `go test` drops the feature build tags, so it compiles a different binary from the one the suites run and can report a red that does not exist. To test one package while you develop it, `./le job run label unit-pkg command go test -race -tags "$tags" ./internal/...` takes the same admission slot and carries the tags you name.

## Build outputs

Native test and verification actions build `ze`, `ze-test`, `ze-stripped`, and `ze-chaos` into the calling session's own directory rather than a shared `bin/`, so a suite running in one session never overwrites another session's binary. `./le session scratch ensure` names that directory. Never hardcode `bin/ze`.

Four paths are fixed, because they are the launcher and the release artifacts rather than a session's binaries:

```text
bin/le                   # the launcher's own binary, built on first use
ze-host                  # the `ze appliance ...` driver for the BUILD host, from `./le build-artifacts host`
bin/ze-installer-amd64   # the installer initrd PID 1, from `./le build-artifacts installer-amd64`
bin/ze-installer-arm64   # the same for arm64
```

## Docker

```bash
docker build -f docker/Dockerfile -t ze:latest .                              # Build ze:latest
docker build -f docker/Dockerfile -t myregistry/ze:latest .                   # Custom image name
docker build -f docker/Dockerfile --build-arg ZE_TAGS=maprib -t ze:latest .   # With extra build tags
docker build -f docker/Dockerfile.lab -t netlab/ze:latest .                   # Build netlab/ze:latest
```

There are two images. `ze:latest` is a static binary on a scratch base (119 MB) for deployments. `netlab/ze:latest` is an Alpine base with `tini` and `iproute2` (137 MB) for labs under netlab and containerlab. Both derive their feature tags from `feature-gates.txt` inside the build, and `ZE_TAGS` adds to that set rather than replacing it. `--build-arg ZE_VERSION=` and `--build-arg ZE_BUILD_DATE=` stamp the version; without them the image reports `dev`. See [Docker](docker) for the full guide and [netlab](netlab) for the lab image.

## Other useful actions

```bash
./le                        # The full action list, grouped by category
./le repository generate    # Regenerate the generated files (plugin imports, YANG glue, feature tags, web assets, templ)
./le verify lint run        # Lint every Go build flavor
./le spec status            # Spec status report
./le command list           # Every registered command, by verb
./le docvalid doc-drift     # Detect docs that have drifted from the code
./le perf-bench run         # BGP propagation benchmarks
```

## See also

- [Contributing](contributing) for what to do once you have a working build.
- [In-tree CONTRIBUTING.md](https://github.com/ze-software/ze/blob/main/CONTRIBUTING.md) for the canonical version.
- [Plugin development](plugin-development) if you are extending Ze rather than modifying the core.

> Adapted from [main/docs/contributing/running-commands.md](https://github.com/ze-software/ze/blob/main/docs/contributing/running-commands.md) and [main/CONTRIBUTING.md](https://github.com/ze-software/ze/blob/main/CONTRIBUTING.md).
