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

Clone the repository and run the default build target:

```bash
git clone https://codeberg.org/thomas-mangin/ze.git
cd ze
make build
```

The `build` target runs the code generator (to wire up plugin imports) and then compiles four binaries into `bin/`:

- `bin/ze`. The main daemon and CLI. This is the one you will use every day.
- `bin/ze-test`. Test helpers: a sink peer that accepts any BGP session, encoding and protocol test fixtures. Handy for trying Ze without a second real router.
- `bin/ze-chaos`. The deterministic chaos orchestrator. Not needed for a first peer, but shipped so the chaos dashboard works out of the box.
- `bin/ze-analyse`. Offline analysis tools.

If you only want the daemon, `make ze` builds `bin/ze` alone and skips the rest.

## Verify

Check the binary runs and reports a version:

```bash
bin/ze version
```

You should see a version string and the build commit. If `ze version` prints nothing or errors out, the build is broken and you should file an issue before going any further.

## Install on PATH

There is no `make install`. The simplest path is to copy the binary wherever you want it:

```bash
sudo install -m 0755 bin/ze /usr/local/bin/ze
```

Or leave it in `bin/ze` and run it from there. Ze does not assume a specific install location and all its state lives in a single database file that you control.

Alternatively, `ze install local` copies the running binary to a standard FHS prefix (`/usr/local`, `/usr`, or `/opt/ze`), auto-detects systemd, and scaffolds the config directory when no `database.zefs` exists yet:

```bash
sudo ze install local --prefix /usr/local --no-systemd
```

Use `--systemd` / `--no-systemd` to force or skip the systemd unit, and `--dry-run` to preview without making changes. `ze uninstall` reverses a local installation (removing the binary and unit, and the config directory with `--purge`).

## Running as a service

You can write the systemd unit by hand, or let Ze manage it. A hand-written unit execs `ze <config-file>` as a dedicated user with the capabilities it needs (`CAP_NET_ADMIN` for FIB programming, `CAP_NET_BIND_SERVICE` if you want BGP on port 179). The [Starting and Stopping](starting-and-stopping) page has an example unit.

To let Ze own the service unit, install the binary, initialise the database, then run `ze service install`:

```bash
sudo ze install local --prefix /usr/local --no-systemd
sudo ze init
sudo ze service install --start
```

`ze service install` requires an existing `database.zefs`. It creates the `ze` user and group, writes `/etc/systemd/system/ze.service` with the needed network capabilities, runs `systemctl daemon-reload`, enables the unit, and starts it with `--start`. `ze service uninstall` stops, disables, and removes only the service unit (leaving the binary and config in place).

## What next

- [Quick Start](quick-start). Initialize credentials, write a config, bring up a peer.
- If you are coming from ExaBGP, read [ExaBGP Migration](exabgp-migration) first.
- For bare-metal PXE provisioning of many machines, see [Zero-Touch Provisioning](ze-install).
- For a locked-down single-purpose box, see [Appliance](appliance).

> Adapted from [main/README.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/README.md) and [main/Makefile](https://codeberg.org/thomas-mangin/ze/src/branch/main/Makefile).
