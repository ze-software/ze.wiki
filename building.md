> **Pre-Alpha.** This page describes behavior that may change.

Building Ze from source is a single command if you have Go and a working toolchain on the path. CGO is disabled globally. `./le` is the repository's development entry point and the source of truth for every build, test, and verification action; typing `./le` on its own lists them all grouped by category. This page is the short version.

## Prerequisites

`go.mod` names the Go release Ze builds with on its `go` line (Go 1.27.5 today). Install that release from <https://go.dev/dl/>, or any Go 1.21 or newer, which downloads it on first use. The repo and the module path are both `github.com/ze-software/ze`.

`./le` builds Ze against a patched copy of that standard library, which it prepares itself under the per-user cache (`$XDG_CACHE_HOME/ze`, else `~/.cache/ze`). Put the Go toolchain's `bin` and the `go install` directory (`$(go env GOPATH)/bin`) on PATH, then run `./le setup install`, which installs `golangci-lint`, `staticcheck`, `goimports`, `gopls` and `govulncheck` and writes the editor shims. `./le setup check` reports what is still missing.

```bash
go version
git clone https://github.com/ze-software/ze.git
cd ze
```

For a daemon from this checkout, use its launcher. It selects the feature gates and patched standard library:

```bash
./ze version
```

`sudo ./ze install` from a checkout is refused, because the installer copies no program. To install what you built, see [Install from source](install#install-from-source).

## The shortest path

The [Ubuntu build and installation guide](https://github.com/ze-software/ze/blob/main/docs/guide/ubuntu-build-install.md) lists distribution prerequisites, native installation, and the separate manual bootstrap path. Ordinary direct Linux installation uses versioned `/usr/local/lib/ze/<release>/ze` directories behind `/usr/local/bin/ze` (`sudo ze install`, `sudo ze install release <tarball>`); removal uses `sudo ze uninstall version <release>` or `sudo ze uninstall all` (bare `ze uninstall` is refused). See [Install](install) for the `.deb`, `.rpm`, and `/usr/local` lifecycle.

`./le` builds itself on first use, and every native test action builds the binaries it needs into the calling session's own directory. There is no shared `bin/ze` to build first.

```bash
./le setup install
./le test unit bgp
```

For a custom `go build`, first select the checkout's patched Go environment. Feature tags are off by default, so derive them from `feature-gates.txt`:

```bash
GOROOT="$(./le go stdpatch goroot)"
export GOROOT GOTOOLCHAIN=local PATH="$GOROOT/bin:$PATH"
CGO_ENABLED=0 go build \
  -tags "ze_core ze_distro $(awk '$1 ~ /^ze_/ {print $1}' feature-gates.txt | sort -u | tr '\n' ' ')" \
  -o ./ze-custom ./cmd/ze
./ze-custom version
```

The separate `ze-test`, `ze-chaos`, `ze-perf` and `ze-analyse` programs are gone. Their work now lives in `le`, the development launcher, which is the same `cmd/ze` source built with the `ze_le` tag: `./le test <suite>` runs the functional tests, `./le chaos run` the chaos orchestrator, `./le perf` the benchmarks, and `./le mrt` the MRT and RIB analysis. Every le-driven build injects the version via `ldflags` from the current date, in the form `YY.WW.DR` (ISO week-year, ISO week, ISO weekday, release within the day).

## Protocol buffer toolchain

Regenerating the gRPC API stubs requires `protoc` on the PATH. It is only needed if you edit `api/proto/*.proto`; the committed generated Go files are enough for a normal build.

```bash
./le setup tools            # Install protoc and the rest of the dev toolchain
./le setup proto            # Regenerate api/proto/*.pb.go
```

`./le setup proto` builds `protoc-gen-go` and `protoc-gen-go-grpc` itself from the versions `go.mod` pins, so only `protoc` comes from elsewhere. `./le setup tools` installs it through your system package manager, or take it from the [protocol buffers release page](https://github.com/protocolbuffers/protobuf/releases). See [gRPC API](grpc-api) for the resulting service surface.

## Gokrazy VM appliance

`./bin/ze-host appliance build <name>` assembles the bootable image: it builds the ZeFS database, runs `gok`, and formats and injects the `/perm` ext4 partition. `./bin/ze-host appliance run <name>` boots it in QEMU. Build the native host driver with `./le build host-driver` and select the patched Go environment described on the [appliance](appliance#prepare-the-build-host-command) page.

`./bin/ze-host appliance kernel` selects the installer target by default; `--target runtime` selects the appliance runtime tree. The durable cache distinguishes target, architecture, profile, configuration and version. A matching request reuses the verified artifact. Cold-cache builds need a host of the selected architecture.

## Build tags

Ze uses a unified binary with positive build tags to select personalities. The main binary (`bin/ze`) is built with the `ze_core` tag. The development launcher is a build-tag variant of the same source:

| Binary | Build tag | Purpose |
|---|---|---|
| `bin/ze` | `ze_core` | Daemon, CLI, SSH server. |
| `le` | `ze_le` | Development launcher: functional test runner, chaos orchestrator, benchmarks, MRT analysis, mock servers, gates. No shipped build sets this tag. |

Additional tags layer features on top:

| Tag | Purpose |
|---|---|
| `ze_distro` | Linux distribution features (systemd, package management). |
| `ze_appliance` | Appliance management commands. |
| `ze_setup` | Build tooling and setup commands. |
| `ze_stripped` | Minimal build with reduced feature set. |
| `ze_fleet_ui` | Opt-in fleet web interface (`/fleet/`, requires `ze_web`). Stays outside `feature-gates.txt`: omitted from default shipped `ze` builds (distro, appliance, Docker, `go install`, `./ze`) and built by default only in `./zem` and `./zem-demo`. |
| `ze_fleet_ui_sample` | Opt-in sample estate source for `./zem-demo` (requires `ze_web` and `ze_fleet_ui`). Never linked into shipped `ze`. |
| `maprib` | Swaps the BART trie RIB for a Go map (benchmarking). |

```bash
ZE_TAGS=maprib ./le test unit bgp         # every le-driven build and test carries the extra tag
go build -tags 'ze_core maprib' ./cmd/ze   # or name it directly
./zem                                      # fleet manager with ze_fleet_ui enabled
./zem-demo                                 # fleet manager with ze_fleet_ui and sample estate
```

## Feature gates

Beyond the personality tags above, Ze can compile whole subsystems out at build time. Each optional subsystem is guarded by a `ze_<feature>` build tag. Leaving the tag off drops that subsystem's code from the binary, for a smaller image and less attack surface. A build with a subsystem compiled out does not link it and rejects its config block as unknown.

The default-on set lives in one place, `feature-gates.txt`, and every consumer derives from it: `internal/le/gotoolchain` for every native build and test, the functional-test build tags, the plugin-import generator, the tier check, and the generated tag lists in `.golangci.yml`, `deploy/appliance/ze/config.json`, the quickstart `go install` line, and the CodeQL workflow. Adding a gate is a one-line edit to that file plus `./le repo update`. Every native build carries every default-on feature (except opt-in tags like `ze_fleet_ui`, which stay outside `feature-gates.txt`); `ze-stripped` is built with `ze_core ze_ssh` alone and drops the rest; a bare `go build -tags ze_core` drops all of them.

Thirty-seven subsystems gate today. MRT is no longer a separate tag: it compiles with `ze_bgp`.

**Management and API surfaces**

| Tag | Subsystem |
|---|---|
| `ze_ssh` | SSH server (the base operator management plane). |
| `ze_ai` | AI assistant forwarded over SSH. Requires `ze_ssh`. |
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
| `ze_ospf` | OSPF (v2 and v3). |
| `ze_isis` | IS-IS. |
| `ze_ldp` | LDP. |
| `ze_rsvpte` | RSVP-TE. |
| `ze_bfd` | BFD engine. The `bfd/api` client seam stays always-on. |
| `ze_vrrp` | VRRP. |
| `ze_mpls` | MPLS show-forwarding surface. Kernel MPLS forwarding stays on. |
| `ze_exabgp` | ExaBGP compatibility: runs ExaBGP scripts as external bus endpoints via `ze exabgp plugin`, plus `ze exabgp migrate`. |

**Subscriber, VPN, and dataplane**

| Tag | Subsystem |
|---|---|
| `ze_l2tp` | The BNG: L2TP LNS, PPPoE server and client, subscriber management. |
| `ze_ike` | IKEv2 / IPsec control plane. |
| `ze_radius` | RADIUS client and AAA backend. |
| `ze_tacacs` | TACACS+ AAA backend. |
| `ze_vpp` | VPP dataplane and per-plugin VPP backends. Works today, but post-release (not supported in the first release, where the kernel dataplane ships). |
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
| `ze_container` | OCI container runtime plugin. |

Build a hardened, minimal daemon or add specific features on top:

```bash
go build -tags 'ze_core ze_ssh' -o bin/ze-stripped ./cmd/ze  # SSH only, all optional features dropped
go build -tags 'ze_core ze_ssh ze_web' ./cmd/ze              # SSH plus web only
go build -tags 'ze_core ze_ssh ze_ospf' ./cmd/ze             # An OSPF-only router, no BGP
```

Gates compose independently where the code allows it. REST and gRPC gate separately, so a build can ship one transport without the other. Metric collection stays linked in every build; only the HTTP exporter is behind `ze_telemetry`, so a no-telemetry binary still records counters but cannot expose them over HTTP.

Two gates depend on another: `ze_bmp` needs `ze_bgp` because BMP monitors the BGP RIB, and the l2tp RADIUS auth plugin needs both `ze_l2tp` and `ze_radius`. A plugin declares the config settings that need another plugin. When the config holds such a setting and no provider is compiled in, boot, reload, validate and commit refuse it with one message naming the leaf to turn off or the build tag to add, and a missing hard dependency refuses boot naming the plugin, the dependency and its tag. `./le plugin coupling check` reports any cross-gate coupling a plugin has not declared.

Some contracts stay always-on so a dropped feature degrades rather than breaks. `bfd/api` is a nil-able seam that BGP, OSPF, and static consume, and every consumer nil-checks it, so a BFD-less build runs those protocols unchanged. Kernel XFRM programming stays on for OSPF RFC 4552 authentication even without `ze_ike`. A config that selects a compiled-out subsystem is refused, naming the build tag that would bring it in, rather than silently ignored, so `ze_tacacs` off means `system { authentication { tacacs {} } }` fails to load instead of falling through to another method.

## Tests

The test actions split by layer so you can run only what you need.

| Action | What it runs |
|---|---|
| `./le test unit <group>` | One race-instrumented component group: `bgp`, `core`, `plugins`, `config`, `cli`, `installer`. |
| `./le test unit all` | The whole checkout under the race detector. |
| `./le test functional <suite>` | One functional suite against binaries built into your session directory. `./le test functional list` names every suite. |
| `./le test functional gating` | Every gating suite under its own time budget. |
| `./le test fuzz run` | Every Go fuzz target for a bounded time, stopped at the first crash. |
| `./le chaos selftest unit` | Chaos simulator unit tests; `cli-unit` runs the reduced-tag CLI tests. |
| `./le repo compiles check` | Compile what git holds, not the working tree. |

Day-to-day work is judged by the tests of what the change reaches: its packages, the feature tags those packages build under, and the functional suites that exercise them. `./le repo changed packages` lists the packages a change reaches, and `./le go lint run changed` lints only those.

The full verification (`./le verify current`, `./le verify worktree`) is the release check. It runs every stage in a fresh worktree at HEAD, takes hours, and refuses to start unless stdin and stdout are terminals, so only a person starts it. `./le verify changed` runs the scoped population of a change set in a fresh worktree. GitHub CI runs the full population on every push: the workflow asks `./le verify list full` for the stage list and splits it across shards, so a green CI and a green local run judge the same stages.

## The tracked-build gate

Every other build and test action here compiles the WORKING TREE. A commit that lands a consumer while its producer stays uncommitted therefore passes every gate and breaks `main` for everyone else. On one day in August 2026 four commits did exactly that, each green at the moment it landed.

```bash
./le repo compiles check       # judge HEAD in every shipped flavor
./le repo compiles matrix      # list the build flavors it judges
./le repo compiles selftest    # prove its vacuity guards fire
```

It extracts the commit and compiles the extracted tree over every shipped build-tag flavor. Each flavor names a tag-gated file its own tags must select, and the run counts the selected packages against a floor, because `go build ./...` exits 0 over a pattern that matched nothing buildable.

The gate is detective rather than preventive: it judges what git already holds, so it runs after a commit lands. `_test.go` files are outside it forever, because `go build` never compiles them.

## Checks outside the merge gate

The repository registers many more check, census, and audit actions than CI runs. Each is an action you run by name; `./le help` lists them all, grouped by area, with each one tagged `[gate]`, `[report]`, `[generate]`, `[suite]`, `[tool]` or `[workflow]`. A gate has a verdict and fails on a non-zero exit; a report is a census that exits 0 whatever it finds.

| Area | Examples |
|---|---|
| Repository | `./le repo check`, `./le repo inventory`, `./le repo working-tree` |
| Docs | `./le doc check`, `./le doc consistency`, `./le doc ste` |
| Specs | `./le spec status`, `./le spec journal`, `./le spec wip` |
| Tooling | `./le setup check`, `./le chaos selftest`, `./le test health` |
| Heavy | `./le test qemu all`, `./le perf run`, `./le test mutation` (need Docker, QEMU, or a known host) |

## Test parallelism

`internal/le/go/toolchain` caps each Go process and test run at a quarter of the available cores, so one run does not pin every core on a machine several sessions share. No process or test run gets more. The Go build cache lives at `cache/go-cache` inside the checkout, not in `TMPDIR`, because Unix socket tests can hit the path-length limit on `/tmp`. `cache/` is a symlink to a durable location outside the tree, so wiping scratch does not cost you a full rebuild.

Go through `./le` rather than calling `go test` directly. A bare `go test` drops the feature build tags, so it compiles a different binary from the one the suites run and can report a red that does not exist. To test one package while you develop it, `./le job run label unit-pkg command go test -race -tags "$tags" ./internal/...` takes the same admission slot and carries the tags you name.

## Build outputs

Native test actions build `ze`, `le` and the other binaries they need under bare names into the calling session's own directory rather than a shared `bin/`, so a suite running in one session never overwrites another session's binary. `./le session scratch ensure` names that directory. Never hardcode `bin/ze`.

These paths are fixed, because they are the launcher and the release artifacts rather than a session's binaries:

```text
bin/builds/<UTC commit time>-<sha>/le   # the launcher builds, one per commit that changed le's inputs
bin/le-<name>/le                        # a private launcher build of your working tree (./le --name <name>)
bin/ze-host                             # the appliance and PXE driver for the BUILD host, from `./le build host-driver`
bin/ze-installer-amd64                  # the installer initrd PID 1, from `./le build installer amd64`
bin/ze-installer-arm64                  # the same for arm64
```

## The launcher follows HEAD

`./le` is a dispatcher, and `bin/le` is an identical copy of it. Both run the newest build in `bin/builds/`. Builds follow HEAD, never your working tree, so a peer session's half-written source cannot break every call. When a commit changes le's inputs, the first `./le` call made 15 minutes or more after the newest build landed starts one build of HEAD in the background and keeps running the newest good build; the new one is smoke-tested and renamed into place only when it passes. A HEAD that fails to build is reported once on stderr, with its log at `bin/builds/.failed-<commit>.log`.

| Command | Effect |
|---|---|
| `./le rollback` | Set the newest build aside, so the next call runs the one before it. Nothing is deleted. |
| `./le --name <name> <command>` | Build the working tree as `bin/le-<name>/le` and run the command with it, so le carries your uncommitted edits. `--name session` names the build after the session id. |

`./le --update` is gone and says so with exit 2. Do not delete anything in `bin/builds/`: another session may be running that file.

`./le exec <program> [args]` runs a tool with its caches in the per-user cache and, inside a Ze checkout, with Ze's patched GOROOT. `./le setup install` writes shims for `gopls`, `golangci-lint` and `staticcheck` that go through it, so an editor that finds the tool on PATH gets the same toolchain the build uses.

## Docker

```bash
docker build -f deploy/docker/Dockerfile -t ze:local .                               # Build ze:local
docker build -f deploy/docker/Dockerfile -t myregistry/ze:latest .                   # Custom image name
docker build -f deploy/docker/Dockerfile --build-arg ZE_TAGS=maprib -t ze:maprib .   # With extra build tags
docker build -f deploy/docker/Dockerfile.lab -t netlab/ze:latest .                   # Build netlab/ze:latest
```

There are two local images. `ze:local` is a static binary on a scratch base for deployments. `netlab/ze:latest` adds a shell, `tini` and `iproute2` for netlab and containerlab. Both derive their feature tags from `feature-gates.txt`; `ZE_TAGS` adds to that set. Version and build-date arguments stamp the selected build; without them it reports `dev`. Public registry downloads are not available. See [Docker](docker) for persistent Compose setup and [netlab](netlab) for the exported lab workflow.

## Preview bundles

A preview lets a reviewer evaluate one source tree before a signed release exists. Preparing it publishes nothing. From the main checkout, choose a new output directory:

```bash
./le --name preview build preview run output /absolute/path/to/new-preview images
./le --name preview build preview check path /absolute/path/to/new-preview
```

`run` builds static Linux amd64 and arm64 daemon binaries with the default features and Ze's patched Go toolchain. Each target has a tar archive, with the launcher, `ze`, its licence and installation instructions at their installed paths, and a Debian package with the same binary. The version is `nightly-YY.WW.DR`, with `-dirty` added when the checkout had uncommitted changes. `manifest.json` records the targets, the source identity (preview version, commit, dirty flag and input hashes, captured when preparation starts) and the artifact hashes, and `SHA256SUMS` covers the manifest too. An existing output directory is refused, and so is a bundle whose selected inputs changed while the binaries and archives were built: the refusal names the first differing input. Both commands print the bundle directory, the manifest and checksum paths, the identity and the artifact inventory.

The optional `images` keyword packages the already checked binary for the Docker daemon's architecture into deployment and lab images, through `deploy/docker/Dockerfile.runtime`, with no Go compile and no source checkout sent. The preview images carry the binary's exact tags, `ze_distro` and its native installation commands included, so their command inventory differs from images built by `deploy/docker/Dockerfile` and `deploy/docker/Dockerfile.lab`. Each image is exported as a Docker archive, and `check` binds each archive to its manifest record: identity, OS and architecture, blob hashes and sizes, and layer hashes. These checks do not authenticate an unsigned bundle's sender, so transfer the bundle and its identity over a trusted channel.

To use a received bundle, verify it, then install the package for the machine's architecture on Debian or Ubuntu:

```bash
sha256sum --check SHA256SUMS
sudo apt install "./ze-nightly-<YY.WW.DR>-linux-$(dpkg --print-architecture).deb"
```

On another distribution, install the archive:

```bash
sha256sum --check SHA256SUMS &&
sudo tar -C / -xzf ze-nightly-<YY.WW.DR>-linux-amd64.tar.gz &&
sudo /usr/local/bin/ze install
```

The public [nightly builds](https://nightly.ze-software.net/ze/) are made the same way, under fixed file names. [Install](install#install-a-nightly-build) covers them.

Load an exported image and tag it by the immutable ID the manifest records, `sha256:` prefix included:

```bash
docker load --input ze-nightly-<YY.WW.DR>-deployment-linux-amd64.docker.tar
docker tag '<image-id-from-manifest>' ze-local:preview
```

Then follow [Docker](docker) for the deployment image, or [netlab](netlab) for the lab image.

## Release builds (`./le build release`)

`./le build release` produces deterministic release artifacts for `linux/amd64`, `linux/arm64`, `darwin/amd64`, and `darwin/arm64`:

- Versioned release tarballs packing `<prefix>/lib/ze/<release>/ze` behind the `<prefix>/bin/ze` POSIX launcher
- `.deb` and GPG-signed `.rpm` packages (installing under `/usr` with locked `ze:ze`, `ze init --automatic`, `sysusers.d`, `tmpfiles.d`, vendor bash/zsh/fish completions, and RPM `50-ze.preset` + `%license`)
- Pure-Go SPDX 2.3 binary SBOMs (`ze_<version>_linux_<arch>.spdx.json`), `release-manifest.json`, `SHA256SUMS`, `checksums.txt` / `checksums.txt.asc`, per-target signed update statements, Homebrew `ze.rb`, and `CHANGELOG.md`

No signed release packages are published until the first release is cut. Until then, use the unsigned [nightly builds](install#install-a-nightly-build). Operators can also build their own packages from source with `./le build release`.

## Build-time code generation

### Compiled YANG config schema

`./le repo update` pre-compiles Ze's YANG configuration schemas into Go code so the daemon loads a compiled schema at startup instead of parsing raw YANG files on every boot. On an M4 Max benchmark, this reduced median daemon startup time from 169 ms to 140 ms at a binary size cost of +11.4 MB.

### Third-party credits

Third-party license records and texts are generated into `internal/core/credits/data/` at build time so every binary can answer `ze thanks` and `ze thanks licence` offline (and `show thanks list` / `show thanks licence` on the daemon), scoped to the build tags compiled into that binary:

```bash
./le deps credits check     # Verify every linked Go module and vendored asset is credited
./le deps credits update    # Regenerate internal/core/credits/data/ from website/data/dependencies.json
```

`./le commit create` checks third-party credits automatically when dependencies change.

## Other useful actions

```bash
./le                        # The full action list, grouped by category
./le help                   # The same list with every keyword; `./le help <area>` for one area
./le repo update            # Regenerate the generated files (plugin imports, compiled YANG schema, feature tags, web assets, templ)
./le deps credits check     # Check that all third-party works in shipped builds are credited
./le go lint run            # Lint every Go build flavor
./le spec status            # Spec status report
./le cli list               # Every registered command, by verb
./le doc consistency        # Report where code and documentation disagree
./le perf run               # BGP convergence, throughput and latency benchmarks
```

## See also

- [Contributing](contributing) for what to do once you have a working build.
- [In-tree CONTRIBUTING.md](https://github.com/ze-software/ze/blob/main/CONTRIBUTING.md) for the canonical version.
- [Plugin development](plugin-development) if you are extending Ze rather than modifying the core.

> Adapted from [main/docs/guide/developer-setup.md](https://github.com/ze-software/ze/blob/main/docs/guide/developer-setup.md), [main/docs/contributing/running-commands.md](https://github.com/ze-software/ze/blob/main/docs/contributing/running-commands.md) and [main/CONTRIBUTING.md](https://github.com/ze-software/ze/blob/main/CONTRIBUTING.md).
