> **Pre-Alpha.** This page describes behavior that may change.

You build Ze from source. There are no packaged binaries, no container images, no Homebrew tap. This is pre-alpha software and install is intentionally manual so you know what you are running.

## Prerequisites

You need a Linux host with:

- **Go 1.25 or newer.** Ze uses language features from 1.25. Older toolchains will not compile.
- **Git** to clone the repository.
- **Make** to drive the build.
- **A modern kernel.** Ze programs the FIB through netlink, manages interfaces, and opens raw BGP sockets. Anything from the last few major distributions should work. If you are inside an LXC or a restrictive container, expect trouble with netlink and raw sockets.

macOS and Windows are not supported runtime targets. You can build on macOS for development, but the FIB and interface plugins only do anything useful on Linux.

## Build

Clone the repository and compile the daemon:

```bash
git clone https://github.com/ze-software/ze.git
cd ze
CGO_ENABLED=0 go build -tags 'ze_core ze_distro ze_anomaly ze_as112 ze_bfd ze_bgp ze_bmp ze_copp ze_cos ze_ddos ze_dhcpserver ze_exabgp ze_flowexport ze_geodns ze_gnmi ze_grpc ze_ike ze_isis ze_l2tp ze_ldp ze_lg ze_mcp ze_mpls ze_mrt ze_ntp ze_ospf ze_policyroute ze_pxe ze_radius ze_rest ze_rsvpte ze_ssh ze_tacacs ze_telemetry ze_trafficusage ze_vpp ze_vrrp ze_web' -o bin/ze ./cmd/ze
```

That is the whole build. `bin/ze` is the daemon and the CLI, and it is the one you will use every day. The build tags select which subsystems are compiled in; the list above turns on everything, and [Building](building) covers trimming it.

The development binaries are separate builds of the same `./cmd/ze` tree under other tags, and you do not need them to run a peer:

- `bin/ze-test`. Test helpers: a sink peer that accepts any BGP session, encoding and protocol test fixtures. Built for you by `./le functional ...` into the running session's own directory.
- `bin/ze-chaos`. The deterministic chaos orchestrator. Built for you when a chaos suite needs it.
- `bin/ze-analyse`. Offline analysis tools: `go build -tags ze_analyze -o bin/ze-analyse ./cmd/ze`.

## Verify

Check the binary runs and reports a version:

```bash
bin/ze version
```

You should see a version string and the build commit. If `ze version` prints nothing or errors out, the build is broken and you should file an issue before going any further.

## Install on PATH

There is no install target. The simplest path is to copy the binary wherever you want it:

```bash
sudo install -m 0755 bin/ze /usr/local/bin/ze
```

Or leave it in `bin/ze` and run it from there. Ze does not assume a specific install location and all its state lives in a single database file that you control.

Alternatively, the Go installer (`ze install local`) copies the running binary to a standard FHS prefix (`/usr/local`, `/usr`, or `/opt/ze`) and scaffolds the config directory when no `database.zefs` exists yet. The whole installer is Go; there is no shell installer to source or trust. Run without `--prefix` for an interactive prefix menu, or pass it for non-interactive use:

```bash
sudo ze install local --prefix /usr/local
```

| Flag | Default | Description |
|------|---------|-------------|
| `--prefix` | interactive menu | Installation prefix (binary goes to `<prefix>/bin/ze`). |
| `--dry-run` | | Print what would be done without making changes. |

The config directory is derived from the binary path: `/usr/local/bin/ze` and `/usr/bin/ze` map to `/etc/ze`, while `/opt/ze/bin/ze` maps to `/opt/ze/etc/ze`. After installing, run `ze init` to bootstrap the database.

`ze uninstall local` reverses a local installation. It removes the binary, and with `--purge` also removes the config directory and database. Without `--yes` it prints what will be removed and asks for confirmation.

```bash
ze uninstall local              # remove binary
ze uninstall local --purge      # also remove config directory and database
ze uninstall local --dry-run    # preview only
```

## Running as a service

You can write the systemd unit by hand, or let Ze manage it. A hand-written unit execs `ze start <config-file>` as a dedicated user with the capabilities it needs (`CAP_NET_ADMIN` for FIB programming, `CAP_NET_BIND_SERVICE` if you want BGP on port 179). The [Starting and Stopping](starting-and-stopping) page has an example unit.

To let Ze own the service unit, install the binary, initialise the database, then run `ze install systemd`:

```bash
sudo ze install local --prefix /usr/local
sudo ze init
sudo ze install systemd --start
```

`ze install systemd` refuses to run unless the live store `<config-dir>/database/` exists, and refuses while a daemon owns it. It creates the `ze` user and group if missing, transfers the config directory, the store and its ownership lock to `ze:ze`, writes `/etc/systemd/system/ze.service` (with `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_NET_BIND_SERVICE`, `NoNewPrivileges`, and `XDG_RUNTIME_DIR=/run/ze`, and with SIGHUP ignored until ze installs its own handler; see [Starting and stopping](starting-and-stopping#under-systemd)), runs `systemctl daemon-reload`, and enables the unit. `ExecReload` sends SIGHUP with the shell's builtin `kill` (`/bin/sh -c 'kill -HUP $MAINPID'`), so the unit needs no program beyond `/bin/sh` and ze. `TimeoutStopSec=90` and `KillMode=mixed` serve the stop drain: ze drains its routing protocols for up to 60 s, then tears down for up to 30 s, and `mixed` sends the stop SIGTERM to ze alone so it can drain its external plugins first. `ze doctor` reads the values systemd actually applies, drop-ins included, and warns under `doctor-service-stop` when either is weaker, and under `doctor-service-executable` when a program `ExecStart` or `ExecReload` runs is missing. Add `--start` to start it. Use `--dry-run` to print the unit without root, `--config <dir>` to override the config directory, and `--force` to overwrite an existing unit.

Because the unit sets `XDG_RUNTIME_DIR=/run/ze`, the daemon socket is `/run/ze/ze.socket`. For local operator CLI access, configure `daemon { socket "/run/ze/ze.socket"; }` or export `XDG_RUNTIME_DIR=/run/ze`.

`ze uninstall systemd` stops, disables, and removes the service unit (`--purge` also removes the `ze` user and group). Check status with `systemctl status ze.service`.

## What next

- [Quick Start](quick-start). Initialize credentials, write a config, bring up a peer.
- If you are coming from ExaBGP, read [ExaBGP Migration](exabgp-migration) first.
- For bare-metal PXE provisioning of many machines, see [Zero-Touch Provisioning](ze-install).
- For a locked-down single-purpose box, see [Appliance](appliance).

> Adapted from [main/README.md](https://github.com/ze-software/ze/blob/main/README.md).
