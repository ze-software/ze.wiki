> **Pre-Alpha.** This page describes behavior that may change.

Download a [nightly Linux build](https://nightly.ze-software.net/ze/) for `amd64` or `arm64`, or build Ze from source. Nightly builds are unsigned development builds. No signed release has been published yet, so the steps below that use a signed release apply once the first one is out. Start with an isolated lab while Ze is pre-alpha.

## Choose a deployment path

| Goal | Guide | Success check |
|------|-------|---------------|
| Exchange routes on one Linux host | [Local two-peer quickstart](quick-start#local-two-peer-lab) | Both sessions establish and each received RIB contains the opposite prefix. |
| Run a Linux service | [Native installation](#install-on-path-versioned-usrlocal-layout) | Authenticated management works and repeat installation retains state. |
| Run a daemon in Docker | [Docker Compose](docker) | Configuration and login survive container recreation on the same volume. |
| Install a VM or dedicated router | [Appliance](appliance) and [ISO installation](ze-install#appliance-iso-installation) | Remove the installer media, boot the written disk, and query its version through SSH. |
| Run a protocol topology | [netlab](netlab) | The live check passes adjacencies, kernel routes, traffic between all three nodes and teardown. It last passed on arm64 on 2026-11-14. |

The appliance ISO installation check passed on amd64 under KVM and on arm64 under HVF. It covered selected-disk ISO installation, preservation of an extra disk and installed-disk SSH access. The image update check passed on amd64 under KVM. It covered an update followed by previous-slot recovery with retained configuration and login. They establish no physical-hardware boot result. The completed Compose recreation check used an earlier runtime image without captured source identity; it does not validate a current-source preview image.

## Prerequisites

You need a Linux host with **a modern kernel**. Ze programs the FIB through netlink, manages interfaces, and opens raw BGP sockets. Anything from the last few major distributions should work. If you are inside an LXC or a restrictive container, expect trouble with netlink and raw sockets.

To build from source you also need:

- **Go**, using the release named in the checkout's `go.mod`.
- **Git** to clone the repository.

macOS and Windows are not supported runtime targets. You can build on macOS for development, but the FIB and interface plugins only do anything useful on Linux.

## Install a nightly build

On Debian or Ubuntu, download the `.deb` for your host and `SHA256SUMS` from the [same build](https://nightly.ze-software.net/ze/#download). In the download directory, check the package, then install it:

```bash
package="ze-linux-$(dpkg --print-architecture).deb"
awk -v file="$package" '$2 == file' SHA256SUMS | sha256sum --check - &&
    sudo apt install "./$package"
```

On other Linux distributions, follow the [archive instructions](https://nightly.ze-software.net/ze/#verify-and-install). The archive holds the launcher and one version at their final paths: you extract it at `/`, then run `sudo ze install`.

A nightly has no signature, so `ze install release` refuses it once a version is installed. To update, see [Upgrading](#upgrading).

## Build

Clone the repository and compile the daemon:

```bash
git clone https://github.com/ze-software/ze.git
cd ze
./ze version
```

The launcher builds `bin/ze` with the checkout's feature gates and patched Go standard library. It is both the daemon and CLI. The fleet web interface (`ze_fleet_ui`) is omitted from default `ze` builds and built by default only in `./zem` and `./zem-demo`. [Building](building) covers custom builds and `./le build release`; the [Ubuntu build and installation guide](https://github.com/ze-software/ze/blob/main/docs/guide/ubuntu-build-install.md) covers distribution prerequisites and a manual RBAC setup.

This runs Ze from the checkout. To install what you built on the host, see [Install from source](#install-from-source).

## Linux packages (`.deb` and `.rpm`)

Linux `.deb` (Debian 12+, Ubuntu 24.04+) and GPG-signed `.rpm` (Rocky Linux 9+, Fedora 41+) packages can be built from source with `./le build release`. Unsigned nightly `.deb` packages are [ready to download](#install-a-nightly-build); no signed package has been published yet. Packages install Ze under `/usr`:

- `/usr/bin/ze` (POSIX shell launcher) and `/usr/lib/ze/<release>/ze` (root-owned versioned binary)
- `/usr/lib/systemd/system/ze.service`, `sysusers.d`, `tmpfiles.d`, and `/usr/share/ze/install-method` (`deb` or `rpm`)
- Vendor shell completions for bash, zsh, and fish, plus RPM `50-ze.preset` and `%license`
- Release artifacts include deterministic pure-Go SPDX 2.3 binary SBOMs (`ze_<version>_linux_<arch>.spdx.json`), `release-manifest.json`, and `SHA256SUMS` alongside `checksums.txt`

On fresh installation, the package creates the locked `ze:ze` system account, bootstraps a loopback-only `127.0.0.1:2222` store in `/etc/ze` via `/usr/bin/ze init --automatic` (with a 32-byte CSPRNG `admin` credential stored hashed only), and configures `ze.service`. The Debian package enables the service. The RPM applies the host's systemd preset, which can leave it disabled. An enabled service then starts, unless it is masked or local policy (`policy-rc.d`) blocks it. Check the result before you start the service yourself:

```bash
sudo runuser -u ze -- ze doctor
systemctl status ze.service
```

Because `/usr/lib/ze` is root-owned, packaged units run `ExecStartPre=+/usr/bin/ze kernel module load` (and matching `ExecReload`) to load vendor-kernel modules while reading `/etc/ze/database` safely as user `ze` and keeping the daemon unprivileged.

Upgrades, downgrades, and interrupted-transaction retries snapshot service state atomically in `/var/lib/ze-package/transaction.json` and preserve `/etc/ze` and administrator drop-ins byte-identically. Package removal (`apt remove ze` / `dnf remove ze`) keeps `/etc/ze` (removed only on Debian `apt purge ze` / `dpkg --purge ze`). Because the package manager owns binary upgrades, Ze selects the `package-managed` update backend and refuses self-update (`ze doctor` warns with `doctor-update-package-managed` if `system { update-check { auto-apply true; } }` is set).

## Install on PATH (versioned `/usr/local` layout)

Direct Linux installations use a versioned directory layout under `/usr/local` (and `/usr` for `.deb`/`.rpm` packages):

| Path | Purpose |
|------|---------|
| `<prefix>/bin/ze` | Regular-file POSIX `sh` launcher script (never a symlink). Runs the newest installed release, or `ZE_VERSION=<release>` for one invocation. |
| `<prefix>/lib/ze/<release>/ze` | Real `ze` binary for `<release>`. |
| `<prefix>/share/ze/install-method` | Package marker (`deb`, `rpm`, or `homebrew`); absent on direct `/usr/local` installs. |

A release is named `YY.WW.DR`: ISO week-year, ISO week, ISO weekday, and the release within that day. `26.50.31` is release `1` of Wednesday (day `3`) in week 50 of 2026.

Extract a release or nightly tarball at `/`, then initialize `/etc/ze` and `ze.service`:

```bash
sudo tar -C / -xzf ze_26.50.31_linux_amd64.tar.gz
sudo ze install
systemctl status ze.service --no-pager
```

`ze install` copies no program. It sets up the version that the tarball placed, and refuses with `Ze is not in place under <prefix>` when the launcher or the version is missing. The refusal prints the `tar` command that places them.

Once one release is installed, add later signed releases through the launcher, which verifies the signed statement, SHA-256 digest, size, and safe archive members before extracting:

```bash
sudo ze install release ze_26.51.20_linux_amd64.tar.gz
ze show version list
ZE_VERSION=26.50.31 ze show version
```

`ze version list` is refused and points to `ze show version list`. A fresh `sudo ze install` prompts for management credentials and creates loopback-only SSH access in `/etc/ze` without configuring host interfaces. Follow the connection command the installer prints, then run `ze doctor`.

Repeat installation preserves configuration, credentials and compatible service customizations. Select foreground operation or a dry run explicitly:

```bash
sudo ze install --no-service
sudo ze install --dry-run
```

Another prefix needs its own copy of the archive:

```bash
sudo mkdir -p /opt/ze &&
sudo tar -C /opt/ze --strip-components=2 -xzf ze_26.50.31_linux_amd64.tar.gz &&
sudo /opt/ze/bin/ze install --prefix /opt/ze
```

| Flag | Default | Description |
|------|---------|-------------|
| `--prefix` | `/usr/local` | Installation prefix (launcher at `<prefix>/bin/ze`, versions under `<prefix>/lib/ze/`). |
| `--no-service` | | Install for foreground operation without a service. |
| `--dry-run` | | Print what would be done without making changes. |

The config directory is derived from either the launcher or a version binary: `/usr/local/bin/ze` and `/usr/bin/ze` map to `/etc/ze`, while `/opt/ze/bin/ze` maps to `/opt/ze/etc/ze`. On standalone `/usr/local` installs, `sudo ze install` transfers `/usr/local/lib/ze` to `ze:ze` (with `ReadWritePaths=/usr/local/lib/ze`) so unattended self-updates need no root, while keeping `/usr/local/bin/ze` root-owned and omitting the root `ExecStartPre` kernel-module step. Without systemd, installation prints the foreground start command.

### Install from source

`sudo ./ze install` from a source checkout is refused, because the checkout is not an installed version. Build a bundle, extract its archive, then install:

```bash
./le build preview run output tmp/ze-preview &&
sudo tar -C / -xzf tmp/ze-preview/ze-nightly-*-linux-"$(dpkg --print-architecture)".tar.gz &&
sudo /usr/local/bin/ze install
```

[Preview bundles](building#preview-bundles) describes what the bundle holds. On a host without `dpkg`, write `amd64` or `arm64` in the archive name.

## Upgrading

On a direct `/usr/local` installation, install a newer signed release beside existing versions and restart the service:

```bash
sudo ze install release ze_26.51.20_linux_amd64.tar.gz
sudo systemctl restart ze.service
```

The command checks a private copy of the archive, so the disk needs room for it. For a nightly, extract the newer archive instead:

```bash
sudo tar -C / -xzf ze-linux-amd64.tar.gz &&
sudo systemctl restart ze.service
```

Older versions remain under `/usr/local/lib/ze/`. A running daemon stays on the version it started with until restart, when `/usr/local/bin/ze` runs the new latest release. If the new build has the same number as the running one, `ze show version list` prints `unknown` for the daemon until you restart it. Configuration and credentials in `/etc/ze` are untouched. On `.deb`/`.rpm` hosts, upgrade with `apt` or `dnf`.

The installer checks the selected paths before it changes anything, and refuses without changing anything in these cases:

| Condition | The message says |
|-----------|------------------|
| A component of the launcher, Ze home, or configuration path is a symbolic link | `selected path <path> is a symbolic link; select a real installation path` |
| The prefix holds no launcher or no version | `Ze is not in place under <prefix>`, each missing path, and the `tar` command that places them |
| The launcher path is not a regular file, or the Ze home or configuration path is not a directory | `... is not a regular file` or `... is not a directory; select a real installation path` |
| A `ze init --from` import did not finish | `existing import artifact <path> requires recovery; complete ze init --from before installing` |
| The store is not a private directory | `store <path> is not private; restore its mode to 0700 before installing` |
| A distribution package owns the binary or `/etc/ze` | `package-managed installation marker <path> exists` and names the package manager command |
| The command runs without root while a service is in use | `service installation requires root; run sudo ze install or use --no-service with a writable --prefix` |
| `ze.service` is masked, differs from the policy systemd loaded, or another service definition supplies Ze | the problem and the `systemctl cat`, `systemctl show` or `systemctl daemon-reload` command to run |

A refusal that has no command of its own starts with `Ze install did not finish` and names the `ze doctor` command for the selected configuration directory.

After the upgrade, confirm the installed releases and the same login:

```bash
/usr/local/bin/ze show version list
systemctl status ze.service --no-pager
ssh -p 2222 YOUR_USERNAME@127.0.0.1
```

To roll back from a bad latest release on a direct `/usr/local` install, stop the service, remove that version directory, and start the service again (the launcher automatically runs the previous installed release):

```bash
sudo systemctl stop ze.service
sudo ze uninstall version 26.51.20
sudo systemctl start ze.service
```

Configuration rollback is on [Archive and rollback](archive-and-rollback).

## Uninstalling

Bare `ze uninstall` is refused and names both explicit commands:

```bash
# Remove one stopped version directory (refuses any version a running daemon uses):
sudo ze uninstall version 26.50.31

# Remove all version directories, the launcher, and ze.service while keeping /etc/ze:
sudo systemctl stop ze.service
sudo ze uninstall all
sudo ze uninstall all --dry-run
sudo ze uninstall all --purge

# Remove an installation under another prefix with its own launcher:
sudo /opt/ze/bin/ze uninstall all
```

`ze uninstall all` removes the prefix of the launcher you run, and refuses any other `--prefix`. It also refuses while `ze.service` runs, or while a manual daemon holds the store of this prefix, and ends with `sudo systemctl stop ze.service`. It does not find a manual daemon that uses another configuration directory, so stop that one yourself. `--no-service` is refused while a `ze.service` file still starts this installation. Ordinary removal keeps `/etc/ze`, credentials, and the `ze` account; `--purge` also removes the selected standalone state. Without `--yes`, `ze uninstall all` asks for confirmation.

The default `/usr/local` prefix shares `/etc/ze` with distribution packages. Standalone installation and purge refuse while a package owns that shared state, including with `--no-service`, and `ze uninstall local --purge` refuses the same way even when the standalone launcher is absent. Remove a packaged installation with its package manager (`sudo apt remove ze`, `sudo dnf remove ze`, or `brew uninstall ze`). A custom prefix has its own state directory and can be installed or purged independently.

## Running as a service

You can write the systemd unit by hand, or let Ze manage it. A hand-written unit execs `ze start <config-file>` as a dedicated user with the capabilities it needs (`CAP_NET_ADMIN` for FIB programming, `CAP_NET_BIND_SERVICE` if you want BGP on port 179). The [Starting and Stopping](starting-and-stopping) page has an example unit.

The default `ze install` already handles a fresh systemd installation. For manual bootstrap and RBAC configuration before first service start, place the program, initialize the absent store, then install the service:

```bash
sudo tar -C / -xzf ze_26.50.31_linux_amd64.tar.gz
sudo ze init
sudo ze install systemd --start
```

`ze install systemd` refuses to run unless the live store `<config-dir>/database/` exists, and refuses while a daemon owns it. It creates the `ze` user and group if missing, transfers the config directory, the store and its ownership lock, and `/usr/local/lib/ze` to `ze:ze`, writes `/etc/systemd/system/ze.service` (with `CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_NET_BIND_SERVICE`, `CAP_BPF`, `NoNewPrivileges`, `ReadWritePaths=/usr/local/lib/ze`, and `XDG_RUNTIME_DIR=/run/ze`, and with SIGHUP ignored until ze installs its own handler; see [Starting and stopping](starting-and-stopping#under-systemd)), runs `systemctl daemon-reload`, and enables the unit. `ExecReload` sends SIGHUP with the shell's builtin `kill` (`/bin/sh -c 'kill -HUP $MAINPID'`), so the unit needs no program beyond `/bin/sh` and ze. `TimeoutStopSec=90` and `KillMode=mixed` serve the stop drain: ze drains its routing protocols for up to 60 s, then tears down for up to 30 s, and `mixed` sends the stop SIGTERM to ze alone so it can drain its external plugins first. `ze doctor` inspects systemd's effective vendor unit and ordered drop-ins in one bounded `systemctl show` call (`doctor-service-query` on failure) and warns under `doctor-service-stop` when stop settings are weaker, `doctor-service-executable` when a unit executable is missing, `doctor-install-method` / `doctor-ze-home-not-writable` / `doctor-launcher-outdated` for layout and launcher health, and `doctor-update-package-managed` when `auto-apply` is enabled on a packaged host. Add `--start` to start it. Use `--dry-run` to print the unit without root, `--config <dir>` to override the config directory, and `--force` to overwrite an existing unit.

The service runs as the `ze` user, not as root. [Containers](containers) that Ze hosts need Ze to run as root, so this service refuses a configuration that enables one.

To use the stored credentials for local CLI access, run the CLI as the service account:

```bash
sudo -u ze env ZE_CONFIG_DIR=/etc/ze XDG_RUNTIME_DIR=/run/ze ze cli
```

`ze uninstall systemd` stops, disables, and removes the service unit (`--purge` also removes the `ze` user and group). Check status with `systemctl status ze.service`.

## What next

- [Quick Start](quick-start). Initialize credentials, write a config, bring up a peer.
- If you are coming from ExaBGP, read [ExaBGP Migration](exabgp-migration) first.
- For bare-metal PXE provisioning of many machines, see [Zero-Touch Provisioning](ze-install).
- For a locked-down single-purpose box, see [Appliance](appliance).

> Adapted from [main/README.md](https://github.com/ze-software/ze/blob/main/README.md), [main/docs/guide/ze-install.md](https://github.com/ze-software/ze/blob/main/docs/guide/ze-install.md) and [main/docs/guide/quickstart.md](https://github.com/ze-software/ze/blob/main/docs/guide/quickstart.md).
