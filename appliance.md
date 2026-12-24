> **Pre-Alpha.** This page describes behavior that may change.

Build a bootable appliance image from source with [gokrazy](https://gokrazy.org). It runs Ze on a minimal Linux system with process supervision and two root slots, with no package manager or general shell beyond the emergency serial console. Public release images are not available. The default target is x86_64; `image.arch` in the named appliance configuration selects another architecture. Build cold-cache kernels and images on a host of that architecture.

If you just want to run Ze on an existing Linux host, use the binary or container builds from the [install](install) page instead. The appliance is for when you want a locked-down, single-purpose networking box.

## Prepare the build-host command

From the source checkout, build the native host driver and select the patched Go environment:

```bash
./le build host-driver
GOROOT="$(./le go stdpatch goroot)"
export GOROOT GOTOOLCHAIN=local PATH="$GOROOT/bin:$PATH"
```

Use `./bin/ze-host` for appliance and PXE commands. The ordinary `./ze` launcher builds the Linux daemon and does not carry the `appliance` command. The host driver always runs on the build machine; do not cross-compile it.

## What's in the image

| Component | Purpose |
|---|---|
| Linux kernel | Boot and hardware drivers. |
| Gokrazy init | Process supervisor, entropy seeding, watchdog heartbeat. |
| Ze | BGP daemon with DHCP client, NTP, and all internal plugins compiled in. |
| ze-serial-shell | Authenticated emergency shell on the serial console (login required). |

The gokrazy default DHCP and NTP packages are excluded. Ze's shipped seed enables interface DHCP auto-discovery and leaves Ze NTP disabled until the operator enables it in configuration.

The root filesystem is a read-only SquashFS. Persistent data lives on a separate ext4 partition mounted at `/perm`.

The bundled gokrazy init is kept current. The pinned release pulls in `golang.org/x/net` 0.56.0 or newer, which clears CVE-2026-25680.

## Prerequisites

Install once on the build machine. macOS:

```bash
brew install e2fsprogs    # ext4 filesystem tools
brew install qemu         # VM runtime (testing only)
```

Linux:

```bash
sudo apt-get install -y e2fsprogs qemu-system-x86   # Debian, Ubuntu
sudo dnf install -y e2fsprogs qemu-system-x86       # Fedora
```

For ISO creation, also install `grub-mkstandalone` (or `grub2-mkstandalone`) with the GRUB EFI modules for the target (`x86_64-efi` or `arm64-efi`), plus `xorriso`. `./bin/ze-host appliance iso` checks the tools and the modules before staging. An installed GRUB executable alone is not enough: Debian and Ubuntu supply the modules in `grub-efi-amd64-bin` or `grub-efi-arm64-bin`.

`./bin/ze-host appliance iso` cannot build an ISO on a stock macOS host. Homebrew has no GRUB package with `arm64-efi` modules, and its `x86_64-elf-grub` installs the `x86_64-efi` modules under `lib/x86_64-elf/grub`, which the ISO build does not search. The build looks for `<target>/modinfo.sh` under `lib/grub`, `lib/grub2`, `lib64/grub`, `lib64/grub2` or `share/grub`, below the builder's prefix, `/usr`, `/usr/local` and `/opt/homebrew`. Build the ISO on a Linux host, or pass `--builder` a `grub-mkstandalone` whose GRUB installation has the target's modules in one of those places.

### Where the build finds e2fsprogs

`./bin/ze-host appliance build` needs e2fsprogs 1.43 or later, with all four of `mkfs.ext4`, `debugfs`, `tune2fs` and `e2fsck`. It fails closed rather than get part-way and stop, and its error names the tool that is missing rather than the package.

It resolves each tool on its own, with `PATH` consulted last. Distributions that split the package are therefore supported: Alpine ships `debugfs` in `e2fsprogs-extra`, so no single directory holds them all.

The gokrazy build tool (`gok`) is vendored in the repo at `vendor/github.com/gokrazy/` and runs in process inside `./bin/ze-host appliance build` (`runGokInProcess`, `internal/appliance/cmd_build.go`), so there is no separate binary to build or install. A vendored gokrazy updater handles OTA pushes.

## First-time setup

Initialize the named appliance before its first build:

```bash
./bin/ze-host appliance init edge-01
```

The build resolves pinned system packages (gokrazy init, serial console) through the Go module graph.

### The build runs under Ze's patched standard library

The image's ze compiles only against Ze's patched Go standard library, so the build runs under the patched GOROOT. `./le build gokrazy` inherits it from le. `./bin/ze-host appliance build` refuses unless its environment already selects it (`GOROOT` set to the tree, `GOTOOLCHAIN=local`, and `$GOROOT/bin/go` first on `PATH`), and the refusal ends with the command line that sets all three:

```bash
GOROOT="$(./le go stdpatch goroot)" && export GOROOT GOTOOLCHAIN=local PATH="$GOROOT/bin:$PATH" && ./bin/ze-host appliance build <name>
```

## Build an image

`init` creates the SSH credentials and the TLS certificate for the web UI, and `build` bakes them into an image:

```bash
./bin/ze-host appliance init lab      # prompts for the credentials and the target address
./bin/ze-host appliance build lab
```

`init` writes the appliance directory `~/.config/ze/appliances/lab/`, holding `appliance.json`, the encrypted secrets, and the TLS certificate. `./bin/ze-host appliance init --config input.json lab` fills the same directory from a file instead of prompting.

Subsequent rebuilds read that directory again, so the credentials and the TLS certificate stay the same:

```bash
./bin/ze-host appliance build lab
```

`./bin/ze-host appliance build --all` builds every appliance in the directory. To move an appliance to another machine, use `./bin/ze-host appliance export` and `./bin/ze-host appliance import` rather than copying a database file.

A build does these things:

1. Assembles `database.zefs` from the appliance directory: the credential hash, the TLS certificate and key, and the seed config.
2. Cross-compiles Ze for the target arch (`linux/amd64` by default, `linux/arm64` with `image.arch` in `appliance.json`).
3. Builds a disk image of `image.size-bytes`, 2 GiB by default.
4. Formats the persistent `/perm` partition.
5. Injects `database.zefs` (credentials plus TLS cert) into `/perm/ze/`.
6. Bakes a build manifest (appliance, timestamp, arch, image name) into `/perm/ze/build.json` so `ze version` on the installed box can report which build it runs.

### Build verification

After injecting the database, the builder verifies the write rather than trusting the tool's exit code. It reads the `/perm` image back and confirms the source database bytes are present (catching silent `debugfs` failures, which can exit 0 on internal errors), runs `e2fsck -fn` for ext4 structural integrity, and on a Linux root also loop-mounts the partition. The build fails loudly on the first error.

The TLS certificate lives in the appliance directory and every build reads it again, so browsers that trust it on first use will not prompt again after an image rebuild. `database.zefs` itself is assembled per build and deleted afterwards, because it carries plaintext secrets; `./bin/ze-host appliance assemble --keep` retains it when you need to inspect one. The image lands at `~/.config/ze/appliances/<name>/ze-<timestamp>.img`.

## Test in QEMU

```bash
./bin/ze-host appliance run lab
```

This boots the image with the ports you care about forwarded to localhost:

| Host port | Guest service | How to use it |
|---|---|---|
| 18080 | Gokrazy HTTPS (port 443) | `https://localhost:18080/` |
| 28080 | Ze HTTPS (port 8080) | `https://localhost:28080/` |
| 2222 | Ze SSH CLI (port 22) | `ssh -p 2222 YOUR_USERNAME@localhost` |

Quit QEMU with **Ctrl-A X**.

The gokrazy web UI shows process status, logs and resource usage. Named builds use the named appliance's TLS material and updater token, rather than credentials from the checked-in instance. Treat the appliance directory and seeded images as authentication material.

For optical installer media and selected-disk installation, follow [ISO installation](ze-install#appliance-iso-installation).

## Deploy to hardware

> **Warning: `dd` erases the whole disk you name, without asking.** That includes a finished Ze install and its `/perm`. To reinstall and keep `/perm`, use the [ISO or network installer](ze-install#what-an-install-erases).

Write the image to a USB drive or internal disk on your target machine:

```bash
# Linux
sudo dd if=/path/to/selected-ze-image.img of=/dev/sdX bs=4M status=progress

# macOS
sudo dd if=/path/to/selected-ze-image.img of=/dev/rdiskN bs=4m
```

Or import into Proxmox:

```bash
qm importdisk <vmid> /path/to/selected-ze-image.img <storage>
```

A raw image keeps its built size, even on a larger disk. Run `request system storage grow` on the booted appliance to use the rest (see [Persistent storage](#persistent-storage)).

The machine boots to a serial console (`ttyS0`, 115200 baud; the gokrazy config sets `SerialConsole: ttyS0,115200` and `loglevel=8`). `ze-serial-shell` requires authentication with the local admin credentials before granting shell access. It fails closed: if the store is missing or unreadable, or the credentials cannot be read, login is refused with the error named (there is no unauthenticated emergency access). When `admin-enabled: false` is set in the appliance config, the serial console denies the built-in admin (fail-closed) and prints "local admin login disabled".

On first boot Ze imports the seed `/perm/ze/database.zefs` into the live store `/perm/ze/database/`, logs the import, and retires the seed as `database.zefs.replaced-*`; later starts use the live store. With no seed at all it creates an empty store. If the store has no committed config, Ze enters bootstrap mode (DHCP client on every ethernet interface, SSH enabled) so the box is reachable before any operator config exists. See [Zero-Touch Provisioning](ze-install) for the bootstrap details. Once configured, Ze starts automatically, gets a DHCP address, and listens for BGP connections per the effective config.

## Configuration

### Seed config

The initial Ze config is stored as the seed template in `deploy/appliance/ze/ze.conf` in `set` format. `./bin/ze-host appliance assemble` uses it when no base or per-appliance overlay exists. The shipped seed enables the web UI on `:8080`, SSH on `:22`, and interface DHCP auto-discovery, while leaving NTP disabled and logging at info level:

```text
set environment log level info
set environment web enabled true
set environment web server default ip 0.0.0.0
set environment web server default port 8080
set environment ssh enabled true
set environment ssh server default ip 0.0.0.0
set environment ssh server default port 22
set environment ntp enabled false
set interface dhcp-auto true
```

To change the seed config, edit `deploy/appliance/ze/ze.conf`, or use `config-base` and per-appliance `ze.conf` overlays.

### Runtime config

Once booted, use `ze config edit` over SSH to modify the running configuration. Changes are stored in the live store `/perm/ze/database/` and persist across reboots and image updates. `request data backup path <file>` copies that store to one file on a running box; see [Backup and restore](backup-and-restore).

### Environment variables

Ze's environment is set in `deploy/appliance/ze/config.json` under `PackageConfig`:

| Variable | Value | Purpose |
|---|---|---|
| `ze.config.dir` | `/perm/ze` | Configuration folder holding the live `database/` store. |
| `ze.bgp.api.socketpath` | `/tmp/ze.socket` | Unix socket for the local API. |
| `ze.bgp.daemon.drop` | `false` | No privilege dropping (no `zeuser` on gokrazy). |
| `ze.log` | `info` | Log level. |
| `ze.log.backend` | `kmsg,stderr` | Logs go to `kmsg` and the gokrazy ring buffer. |
| `ze.gokrazy.enabled` | `true` | Enables appliance auto-init fallback, coldplug driver loading, and the `/gokrazy/` management proxy. |

## Kernel crash capture

An appliance that suffers a kernel panic would otherwise reboot and tell you nothing: root is read-only SquashFS and the image has no shell. Crash capture asks the kernel to write its own panic message and backtrace into a reserved memory region that a warm reboot does not clear, and Ze reads it back on the next healthy boot. No Ze code runs at the moment of the fault.

| Half | Where | What it does |
|---|---|---|
| The reservation | `image.crash-dump.reserve` in the appliance config, for example `"crash-dump": {"reserve": "16mb"}` | Puts `reserve_mem=<N>M:4096:zecrash` and `ramoops.mem_name=zecrash` on the built image's kernel command line. 4mb to 256mb in whole megabytes; 16mb is the default. |
| The intent | `system crash-dump enabled true` in the Ze config | Tells the daemon to harvest the record at boot and store it as a crash report. |

The reservation takes effect at the next boot of an image built with it, never at a commit. `show crashes` reports the two halves separately as `configured` and `armed`, and `ze doctor` raises `doctor-crash-capture-unarmed` while they disagree. Records land in `/perm/ze/crash`, which survives the A/B update that follows a crash, and share the `ze.crash.keep` retention count with Go panic reports.

## Updating

Build the named appliance and test the new root through the authenticated updater:

```bash
./bin/ze-host appliance build <name>
./bin/ze-host appliance push --testboot <name>
```

Push validates the GPT image, writes bounded root, shared boot-filesystem and boot-code payloads, then reboots. It preserves the target disk identities and `/perm`. The two root slots protect the previous root filesystem; the shared boot filesystem still needs recovery media if its write is interrupted. Keep a known-good installer and backups of the live store and named appliance directory.

`--testboot` leaves the previous root selected for the next reboot; ordinary push selects the new root persistently. A root-slot recovery does not undo configuration edits. After update and recovery, query the selected image's version and doctor through authenticated SSH, then inspect configuration, peers and routes. Upload completion alone is not a routing-health check. A partition-layout change requires reinstalling the disk image.

The ISO installation check has passed on both architectures, each on its native accelerator: amd64 under KVM, and arm64 under HVF on macOS. The image update check has passed on amd64 under KVM. The ISO check covered selected-disk installation, preservation of another disk, the installed GPT layout and SSH access to the installed disk. The update check covered real image upload, reboot, live health, retained login and configuration, and previous-slot recovery. Neither proves routing or VPN traffic, and neither is a physical-hardware result.

## Removing an appliance

Back up the live store separately from exporting the named appliance directory: exports retain build configuration and secrets but exclude disk images and ZeFS databases. Stop Ze gracefully and power off before removing storage. For a VM, explicitly choose whether its hypervisor retains or deletes the disks. For dedicated hardware, identify the disk before installing a replacement system, and use the storage device's erasure procedure before transfer or disposal.

Images, installer ISOs, appliance directories and retained disks contain configuration and credentials. Protect recovery copies and revoke access that should end at retirement.

## Architecture notes

### Internal plugins only

Gokrazy has no shell and no `PATH`. Ze's external plugin mechanism uses `/bin/sh -c` to fork processes, so it does not work here. Instead, every Ze plugin (`bgp-rib`, `bgp-gr`, `bgp-adj-rib-in`, and others) is compiled into the `ze` binary as an internal plugin and runs as a goroutine. This is the default build and covers all standard BGP functionality. If a configuration still names an `external` plugin, `ze doctor` reports `doctor-plugin-shell-missing`, naming the absent shell and the affected plugins.

### Hardware driver loading (coldplug)

The appliance kernel builds virtual NICs, storage, boot devices, and every networking feature Ze configures directly into the kernel, and loads physical hardware drivers (physical NICs and PHYs, wireless, sensors) from `/lib/modules` on demand. On an appliance image (`ze.gokrazy.enabled=true`), Ze runs a one-time coldplug pass at startup before listing interfaces. It does not hotplug cards added later, and a slow-registering device (such as a USB NIC) receives its interface config at the next commit.

If a module fails to load, the appliance still starts and logs a warning with `code=doctor-module-missing`, naming the module, device, and fix. For driver load or dependency failures, inspect the kernel reason with `show system kernel-log | limit level warning`. For a missing module index or compressed modules (Ze loads uncompressed modules only), rebuild and push the appliance image. On distribution Linux installs, udev loads drivers and Ze coldplug does not run.

### Process supervision

Gokrazy's init restarts Ze if it exits with a non-zero status, except exit code 125 which means "don't restart". Ze handles `SIGTERM` for graceful shutdown. Logs (stdout/stderr) are captured in ring buffers visible through the gokrazy web UI.

### The gokrazy management UI

Ze's authenticated web UI shows the gokrazy management UI at `/gokrazy/`. The proxy reads gokrazy's password from its standard password-file locations and adds it to each request it forwards. gokrazy knows only that one credential, and it opens every gokrazy handler, the image update included, so Ze's own authorization decides what each web account reaches: the proxy forwards a gokrazy page only when the account's authorization profile grants the Ze command that does the same thing on the device. A refused request never reaches gokrazy and never carries the password.

| gokrazy page | Methods | Granted by the Ze command | Profile section |
|--------------|---------|---------------------------|-----------------|
| `/gokrazy/`, `/gokrazy/status`, `/gokrazy/log`, `/gokrazy/assets/...` | GET, HEAD | `show status` | `run` |
| `/gokrazy/update/...` | any | `update system firmware apply` | `edit` |
| `/gokrazy/reboot` | any | `request reboot` | `edit` |
| `/gokrazy/stop`, `/gokrazy/restart` | any | `request shutdown` | `edit` |
| `/gokrazy/divert`, `/gokrazy/uploadtemp/...` | none | never forwarded | |
| `/gokrazy/poweroff` | none | never forwarded | |

The built-in `read-only` profile therefore sees the status pages and nothing that changes the device, and `admin` reaches every forwarded page. A page not in the table, a path that is not clean (`..`, a doubled slash) and a write to a read-only page are refused too. `divert` and `uploadtemp` start a program uploaded through the browser, outside the image the appliance was built from, so no profile grants them: to change the software, push an image with `./bin/ze-host appliance push <name>`. No Ze command powers off the device, so `poweroff` is refused as well. A refusal names the Ze command the page needs, so an administrator knows which entry to allow (see [Authorization](authorization#web-pages-that-a-command-grants)).

### Persistent storage

The `/perm` partition (ext4) survives image updates. Ze stores its live store (`database/`), TLS certificates, and config state there. The pointer is `ze.config.dir=/perm/ze`.

The ISO and network installers extend `/perm` to the end of the disk. It stays smaller than the disk when you write a raw image to a larger disk, enlarge a virtual disk later, or reinstall over a Ze install whose `/perm` was already smaller. `ze doctor` then reports `doctor-storage-not-grown`. Grow it while the appliance runs, with no reboot:

```text
show host | storage
request system storage grow
```

In the first answer, `growth` says whether the storage fills the disk. `project-quota` says whether the filesystem enforces storage caps, which [containers](containers) need for their volumes and writable layers.

### Startup resilience

Ze reaches out to external services from background workers, off the critical boot and commit path. An unreachable NTP time source, RADIUS change-of-authorization server, or managed fleet hub no longer stalls startup or a config commit/apply. The daemon comes up (or the commit completes) and the worker keeps retrying in the background.

A physical interface named in the config but absent from the machine is warned and skipped rather than aborting the whole apply. One image can boot on hardware where a configured NIC is missing or a cable is unplugged, without failing every other interface in the config. A genuine error on a present interface still aborts and rolls back.

## Repo layout

```text
deploy/appliance/
  .gitignore              # excludes *.img
  ze/
    config.json           # gokrazy instance config (what to build, how to start)
    builddir/
      github.com/ze-software/ze/
        go.mod            # ze dependency pins + relative replace directive
        go.sum
      ze.invalid/kernel/
        go.mod            # requires ze's runtime kernel, replaced per build
      github.com/gokrazy/gokrazy/
        go.mod, go.sum    # gokrazy init version pin
        cmd/dhcp/         # DHCP client
        cmd/ntp/          # NTP client
        cmd/heartbeat/    # watchdog heartbeat
        cmd/randomd/      # entropy seeder
cmd/ze-serial-shell/        # serial console login gate (replaces serial-busybox)
internal/le/build/gokrazy/  # `le build gokrazy`: vendored gokrazy command wrapper
```

The `gok` build tool source is vendored in the main `vendor/github.com/gokrazy/` directory. The `builddir/` files are small text (`go.mod` + `go.sum`, ~27 KB). System packages (kernel, init) live in `third_party/gokrazy/modcache` after the module download above.

## The build-host binary

Appliance build commands (`./bin/ze-host appliance`) and PXE provisioning (`./bin/ze-host install remote`) live in a build-host binary, which keeps build-host tooling out of the on-device `ze` binary. Build it from the repo root:

```bash
./le build host-driver      # produces ./bin/ze-host
```

`ze-host` carries the `ze_core` and `ze_setup` build tags and is always compiled for the machine that runs it. Never cross-compile it: a target-arch binary cannot exec on the build host.

## Appliance management CLI

The `./bin/ze-host appliance` command (in the `ze-host` binary) provides a structured workflow for managing appliance fleets from a bastion host. Each appliance has its own directory under `~/.config/ze/appliances/<name>/` with a JSON config, encrypted secrets, and a TLS certificate (override the location with `--dir` or `ZE_APPLIANCE_DIR`).

| Command | Purpose |
|---|---|
| `./bin/ze-host appliance init <name>` | Interactive wizard: set target IP, SSH user, passphrase. Creates the encrypted appliance directory. |
| `./bin/ze-host appliance build <name>` | Build a full disk image (assemble ZeFS + gok + ext4 inject + checksum + manifest). `--all` builds every appliance. |
| `./bin/ze-host appliance kernel <name>` | Download or build the installer kernel (reads arch/profile from config). |
| `./bin/ze-host appliance initrd` | Download or build the installer initrd. |
| `./bin/ze-host appliance iso <name>` | Build a bootable installer ISO from an existing image. |
| `./bin/ze-host appliance run <name>` | Boot the image in QEMU for local testing. |
| `./bin/ze-host appliance push <name>` | OTA update to the running appliance (A/B partition swap). |
| `./bin/ze-host appliance config-push --dry-run <name>` | Print merged configuration without contacting a device. |
| `./bin/ze-host appliance config-push <name>` / `--all --parallel 4` | Validate and apply the merged replacement through authenticated SSH. |
| `./bin/ze-host appliance list` | List all configured appliances. |
| `./bin/ze-host appliance show <name>` | Show config summary, cert expiry, managed status. |
| `./bin/ze-host appliance export <name>` | Export encrypted archive for disaster recovery (`--all` for everything). |
| `./bin/ze-host appliance import <archive>` | Restore appliance from encrypted archive. |
| `./bin/ze-host appliance replace-cert <name>` | Replace the web UI TLS certificate: reissue it from the appliance's own certificate authority, or supply a pair from another CA with `--cert`/`--key`. |
| `./bin/ze-host appliance key show <name>` | Show the public keys that the appliance trusts for signed images. |
| `./bin/ze-host appliance key generate --rotate <name>` | Replace the image signing key. Only `ecdsa-sha2-nistp384` and `ssh-mldsa-87` keys are accepted. |

Back up the signing keys with `./bin/ze-host appliance export`. If you lose every trusted key of an appliance, you can no longer push an image to it, and must reinstall from installer media.

Appliance secrets are encrypted at rest using Argon2id + XChaCha20-Poly1305 when a passphrase is set. For fleet operations, `./bin/ze-host appliance unlock` starts a passphrase agent (like ssh-agent) holding the derived key in memory.

### Certificate replacement is validate-then-write

`replace-cert` validates the supplied material before it touches disk. It refuses a certificate and key that are not a matching pair, a file with no PEM data, and a certificate already past its not-after date (the refusal names both validity dates). A certificate whose validity starts in the future is accepted, because the material can be staged ahead of an image that boots later. `--cert` and `--key` must be given together; `--cert` alone used to fall through to self-signed regeneration and silently discard the operator's material.

Both files are written through a temp file and a rename, so an interrupted run leaves neither `cert.pem` nor `key.pem` truncated. A refusal leaves both files byte-identical to what the appliance already held, and if the key write fails after the certificate write, the command restores the previous certificate and reports it. `./bin/ze-host appliance init` validates and writes its generated pair the same way.

An appliance built by a `ze` older than this validation can already carry a certificate and key that do not load as a pair, and its web listener does not start. Run [`ze doctor`](health-checks): a mismatched stored pair is reported as `doctor-tls-invalid`, "certificate and key in storage are not a usable pair". `replace-cert` fixes it.

### Device-side config behavior

`config-push` authenticates with the operator's `ssh-agent` and verifies the device against `~/.ssh/known_hosts`. Verify the fingerprint through a trusted channel before pinning a host key. The account needs configuration commit permission. The daemon validates the complete replacement and applies it through its source-aware transaction, updating both the running configuration and its selected persistent source. Preserve the required management listeners and credentials in that replacement.

A push succeeds after an acceptance receipt and zero SSH exit status. If the connection ends without a receipt, inspect the live configuration through a fresh authenticated connection before retrying. The error prints the command for that check, `ssh -p <port> <user>@<host> 'show config running'`; a daemon that refuses the upload, or an SSH operation that ends before its receipt, names `show config running` the same way. The device accepts a replacement of up to four MiB, set-format lines of any length included, and refuses a larger body with `configuration upload exceeds four MiB`, applying nothing. `config-push --dry-run` prints the merged build configuration without contacting the device. Protect that output because it can contain secrets. Live upload has no automatic health-window rollback.

Stored startup follows the canonical active-version pointer. The legacy active entry is a fallback only when no pointer exists. The separate boot-time `/perm/ze/config-pushed.conf` inbox and its 30-second BGP peer-close monitor write only that legacy entry. These writes neither promote the active pointer nor reload the daemon. The startup hash is stored at `meta/config/active-hash` inside the live store and describes the legacy entry.

### Bootstrap SSH key login

Named appliance initialization accepts `credentials.ssh-authorized-keys`, an array of complete plain OpenSSH public-key lines for the bootstrap username. Assembly stores them with the local recovery credential. Password recovery remains available when no keys are supplied. A configured user with the same name replaces the bootstrap user, and disabling the bootstrap account disables both login methods.

Ze refuses malformed keys, SSH certificates and all `authorized_keys` options, including `from=`, `command=` and `restrict`. A dedicated plain public key can be exported with `ssh-keygen -y -f <recovery-private-key>`.

`ze doctor` reports `doctor-local-admin-credentials` when the daemon's credential reader refuses the stored recovery account. Explicit disable is separate from a credential fault. Keep console access or another working login during repair. Restore the affected `meta/auth/local/` frame from a known backup, then restart Ze:

```bash
ze data --path <database> write <credential-key> <credential-backup-file>
```

The daemon does not need to stop for the write when a working login exists: while Ze runs, `ze data write` sends the frame through the daemon as `update data key <key> content <base64>` (up to 195,840 bytes, with `<redacted>` in the audit log). Stop the daemon first only when no working login remains or when writing offline. The password frame holds a bcrypt hash. Restoring another frame does not repair the reported credential. A store that cannot be opened leaves this check unresolved. See the [authentication guide](https://github.com/ze-software/ze/blob/main/docs/guide/authentication.md) for accepted-user precedence and credential diagnosis.

## Reserving hugepages for VPP

VPP works, but it is not supported in the first release. When the appliance runs the VPP data plane, reserve hugepages at boot so VPP starts on a performant memory layout. Add `image.hugepages` to the appliance config and `./bin/ze-host appliance build` bakes the `hugepages` kernel arguments into the boot command line (the checked-in gokrazy config is left untouched):

```json
"image": {
    "arch": "amd64",
    "size-bytes": 2147483648,
    "memory": "8gb",
    "hugepages": { "size": "1gb", "page-size": "2mb" }
}
```

`hugepages.size` is the total reservation and `page-size` is `2mb` or `1gb`. Declare `image.memory` so the build rejects a reservation over half of target RAM and `./bin/ze-host appliance run` sizes QEMU's memory to match. 1 GiB pages need CPU `pdpe1gb` support and `CONFIG_HUGETLBFS` in the kernel profile. `ze doctor` surfaces both, and warns when the reservation is missing, insufficient, or clamped.

## ISO installer media

`./bin/ze-host appliance iso` builds a bootable UEFI installer ISO around an existing appliance image. The image is gzip-compressed inside the ISO (a 2 GiB image with ~100 MiB of content compresses to roughly 100 MiB), and a minimal initrd decompresses and writes it to the target disk on boot. The architecture comes from the appliance config (`image.arch`); amd64 produces `BOOTX64.EFI`, arm64 produces `BOOTAA64.EFI`.

```bash
./bin/ze-host appliance build prod
./bin/ze-host appliance kernel --profile hardware prod   # installer kernel (reads arch from config)
./bin/ze-host appliance initrd                           # installer initrd
./bin/ze-host appliance iso prod
```

Use `./bin/ze-host appliance iso --check` to verify prerequisites (kernel, initrd, grub, xorriso) before building. The shortcut that ran the whole pipeline in one command is gone: run `./bin/ze-host appliance init --config prod.json prod` first, then the four commands above.

The ISO verifies the embedded image checksum before writing and matches the booted media by a builder-generated `ze.media-id` token. It does not regenerate credentials or fetch a separate ZeFS database; the installed disk receives the selected image bytes, including the `/perm/ze/database.zefs` and `/perm/ze/build.json` that `build` already injected. The installer then extends `/perm` to fill the disk. If the disk already holds a finished Ze install with a usable `/perm`, the installer keeps that `/perm` and updates the rest. **Any other disk is erased**, another operating system included: see [What an install erases](ze-install#what-an-install-erases) for the exceptions and the `--reformat accept|refuse|ask` option. After installation, the system powers off so removable media can be removed before the next boot.

With more than one fixed disk, pass an explicit whole-disk target at ISO creation time:

```bash
./bin/ze-host appliance iso --target /dev/vda prod
```

On arm64, the QEMU `virt` machine has no IDE bus and attaches the ISO as a SCSI CD-ROM, so the `qemu` installer kernel profile builds virtio SCSI in. The ISO can be written with `dd`, Etcher, or Rufus in DD mode. Ventoy works when the installer kernel includes loop and FAT/exFAT support (the `hardware` profile has this; the `qemu` profile does not).

## Installer initrd (pure Go)

The installer is a single statically-linked Go binary that runs as PID 1 in the initrd. There is no busybox and no shell: the old busybox shell initrd is gone. The same binary drives both install paths, downloading the disk image over HTTP for a PXE install or mounting the appliance ISO read-only for USB/optical media, then writing the selected image to a safe target disk.

It is built to survive an awkward first boot on unknown hardware:

| Feature | Behavior |
|---|---|
| Boot-NIC pinning | The kernel command line can pin the installer to the NIC it booted from (by MAC), so it does not race DHCP across every interface. |
| DHCP recovery | If the pinned NIC has no carrier or DHCP fails, the installer retries rather than aborting. |
| MAC-pinned recovery | A retry reuses the same boot-NIC identity, so it stays on the interface that has connectivity. |
| Gated rescue console | On repeated failure the installer offers a fixed recovery menu (retry network, diagnostics, reboot, power off). With `ze.rescue-auth` set, it gates on a dedicated salted argon2id rescue token minted by `ze plugin provision` (not the admin password). On ISO media without a credential it opens ungated. On a network install without a valid token it waits about 30 seconds and reboots. |

After an HTTP install the installer injects the credentials database and reboots. After an ISO install it powers off so the media can be removed before the next boot.

## Installer kernel profiles

The installer kernel (`./bin/ze-host appliance kernel`, for PXE and ISO installs) supports named profiles that select the driver set. This is separate from the on-device runtime kernel below.

| Profile | Drivers | Use case |
|---|---|---|
| `qemu` (default) | virtio NIC + block + SCSI | QEMU tests, fast build. |
| `hardware` | virtio + EFI + framebuffer + Intel/Realtek/Broadcom/Mellanox NICs + AHCI + NVMe | Bare-metal PXE/ISO install. |
| `hardware-kms` | `hardware` plus Intel iGPU KMS | Boxes with integrated graphics. |

Set `image.kernel-profile` in `appliance.json` so `./bin/ze-host appliance kernel <name>` picks it up, or pass `--profile`. The build script verifies every required option resolved to `=y` and fails loudly otherwise. The build backend defaults to Docker when available and falls back to the shared QEMU backend; force one with `--builder docker` or `--builder qemu`.

## Build outputs and incremental kernel builds

Installer artifacts land under a single `build/` tree: the installer kernel at `build/kernel/Image`, its resolved config at `build/kernel/config`, the initrd at `build/initrd/initrd.img.gz`, and (for PXE) the assembled TFTP root under `build/pxe/`. Resolved kernel and initrd artifacts are also cached under `~/.cache/ze/` and reused on later runs.

Kernel rebuilds are incremental. The QEMU kernel builder keeps a compiler cache (ccache) across runs, so a second kernel build after a small config change is much faster than the first.

`./bin/ze-host appliance kernel` caches as well. The durable cache under `~/.cache/ze/` is keyed on the target, the architecture, and the resolved config, so a repeated build with the same request copies the cached image and does no work at all, while a different architecture or profile is a different entry rather than an overwrite. `--print-cache-dir` names the entry for a request without downloading or building it, and `--evict-cache` bounds that namespace to the most recent entries.

One record survives a build, and it answers one question.

| Record | Written by | Says |
|---|---|---|
| `.variant` | `./bin/ze-host appliance kernel` | what was BUILT: architecture, profile, kernel version, backend. `./bin/ze-host appliance iso` reads it before accepting `build/kernel/Image` as an input |

`./bin/ze-host appliance kernel` deletes `.variant` before any path replaces the image, so an old architecture or profile record can never sit beside new bytes, and `./bin/ze-host appliance iso` cannot read a replaced image as the profile the old record named.

## Runtime kernel (L2TP / PPP / tunnels)

Every appliance image boots Ze's own runtime kernel and no other. `config.json` names `ze.invalid/kernel` as its `KernelPackage`, a path under a reserved domain that never resolves on its own. Each build resolves the runtime kernel for the image's architecture (the cache entry, else a native build), assembles a gokrazy kernel package from it inside the prepared copy, and points the kernel module's require at it. Preparation with no resolved kernel is refused, so `gok` never fetches a kernel, and no setting selects another kernel package. The kernel version is pinned in `internal/appliance/kernel.version` (7.4 today).

The runtime kernel keeps PPP and L2TP built in (`=y`): `CONFIG_PPP`, `CONFIG_PPPOL2TP`, `CONFIG_PPPOE`, `CONFIG_L2TP` and `CONFIG_L2TP_V3`, so every image can terminate L2TP and PPPoE subscribers. The image also sets a serial console (`SerialConsole: ttyS0,115200`) and `loglevel=8` for full boot diagnostics on a headless box.

`./bin/ze-host appliance build` and `./le build gokrazy` resolve the kernel themselves, so `./bin/ze-host appliance kernel` only fills the cache ahead of a build. A cold cache requires a kernel build, with network access to kernel.org and Docker or QEMU on a host of the image's architecture:

```bash
./bin/ze-host appliance kernel --target runtime --arch amd64                  # on an amd64 host
./bin/ze-host appliance kernel --target runtime --arch arm64 --builder qemu   # on an arm64 host without Docker
```

A kernel is built only on a host of its own architecture. On a host of the other architecture these commands, `./bin/ze-host appliance build` and `./le build gokrazy` with a foreign `GOARCH` are refused before anything starts; the refusal names the appliance's config file (set `image.arch` to the host's) and ends with the command to run.

The L2TP deployment proof is `./le test deployment gokrazy-l2tp-ppp`. Set `ZE_GOKRAZY_SKIP_BUILD=1` to run it against an existing proof image; an image whose kernel lacks PPPoL2TP crash-loops at first boot instead of serving.

The running appliance's kernel host name comes from `system host` in its Ze config, applied at start and on every reload. `identity.hostname` in `appliance.json` names the image's CA certificate and listings; the image boots as `ze` until Ze applies `system host`, and stays `ze` while it is unset.

### What the runtime kernel is required to carry

The two manifests beside the config fragments, `deploy/kernel/runtime/kernel.require` and `deploy/kernel/runtime/runtime.require`, pin the required symbols between them. Each is checked against the resolved config, and only `=y` is accepted, so a Kconfig answer of `m` fails the BUILD rather than shipping an appliance where a feature Ze accepts in config cannot work. The own-system QEMU proof boots the image's matching runtime kernel and module tree; the required networking floor is still built in.

Each symbol has a producer in Ze rather than a test that wanted it.

| Group | Symbols | What in Ze needs them |
|---|---|---|
| Subscriber | `PPP`, `PPPOL2TP`, `PPPOE`, `L2TP`, `L2TP_V3` | The L2TP LNS and the PPPoE server and client. |
| Firewall | `NF_TABLES`, `NF_TABLES_INET`, `NF_TABLES_IPV4`, `NF_TABLES_IPV6`, `NF_CONNTRACK`, `NF_NAT`, `NFT_CT`, `NFT_NAT`, `NFT_MASQ`, `NFT_REDIR`, `NFT_LIMIT`, `NFT_LOG`, `NFT_REJECT`, `NF_FLOW_TABLE`, `NF_FLOW_TABLE_INET`, `NFT_FLOW_OFFLOAD` | The nftables backend and control-plane policing, which emits the `inet` family. Without `NF_TABLES_INET` the kernel answers EOPNOTSUPP, the firewall plugin fails startup, and the daemon exits. The flowtable symbols carry a table's `flowtable` and the `flow-offload` action; without them the kernel refuses the whole table. |
| SRv6 | `IPV6_SEG6_LWTUNNEL` | The kernel FIB backend installs each RFC 9252 SRv6 service route as a seg6 encap lightweight tunnel. Without it no SRv6 service route is installed. |
| Tunnels | `NET_IPGRE_DEMUX`, `NET_IPGRE`, `IPV6_GRE`, `NET_IPIP`, `IPV6_TUNNEL`, `IPV6_SIT`, `VXLAN` | The nine tunnel kinds `ze-iface-conf.yang` models. Before these, a `gre`, `gretap`, `ip6gre`, `ip6gretap`, `ipip`, `ip6tnl`, `sit`, or `vxlan` block was accepted and produced no device. Cost: 98,304 bytes on the image, 0.60%. |
| Policy routing | `IP_MULTIPLE_TABLES`, `IPV6_MULTIPLE_TABLES`, `IP_ROUTE_MULTIPATH` | Policy routing and multipath. Without the IPv6 one the kernel folds every table id into the main table and says nothing. |
| Traffic control | `NET_SCH_HTB`, `TBF`, `FQ_CODEL`, `HFSC`, `FQ`, `SFQ`, `NETEM`, `PRIO`, `INGRESS`, `NET_CLS_U32`, `NET_CLS_FW`, `NET_CLS_MATCHALL`, `NET_ACT_MIRRED`, `NET_ACT_POLICE` | Class-of-service profiles, rate limiting, mirroring, and subscriber upload policing. |
| IPsec and WireGuard | `XFRM_USER`, `XFRM_INTERFACE`, `XFRM_MIGRATE`, `INET_AH`, `INET6_AH`, `WIREGUARD`, `CRYPTO_CBC`, `CRYPTO_DES`, `CRYPTO_NULL`, `CRYPTO_GCM`, `CRYPTO_CHACHA20POLY1305`, `CRYPTO_SHA1`, `CRYPTO_SHA256`, `CRYPTO_SHA512` | Every SA install, route-based IPsec, MOBIKE, OSPFv3 authentication, WireGuard links, and one symbol per ESP transform Ze accepts in config. |
| Interfaces and VPN | `DUMMY`, `VETH`, `MACVLAN`, `VLAN_8021Q`, `INET_ESP`, `INET6_ESP`, `XFRM_STATISTICS`, `HUGETLBFS`, `BPF_SYSCALL`, `BPF_JIT` | Interface creation, IPsec, hugepages for VPP, and the eBPF surfaces. |
| Container networking | `BRIDGE`, `BRIDGE_NETFILTER`, `VETH`, `NFT_FIB`, `NFT_FIB_IPV4`, `NFT_FIB_IPV6`, `NFT_FIB_INET`, `NF_NAT`, `NFT_NAT`, `NFT_MASQ` | Bridges and links of [containers](containers), outbound masquerading, and published ports. |
| Persistent storage | `EXT4_FS`, `QUOTA`, `QFMT_V2` | Mounting `/perm` with project quota support. |

`CONFIG_NET_UDP_TUNNEL` and `CONFIG_TUN` are set to `=y` in the config fragment but are not pinned in a manifest.

### VPN kernel proof

`./le test qemu vpn-kernel` boots Ze's docker-host image with its own kernel, on the host's native architecture (KVM on Linux, HVF on macOS). It runs AES-GCM, AES-CBC/SHA256, ChaCha20-Poly1305, 3DES/SHA1 and NULL/SHA256 against strongSwan, requiring installed SAs and received tunnel traffic, and a pair of Linux WireGuard peers that must complete a handshake and pass a ping. The guest disables module loading first, so only built-in support can pass. It proves kernel traffic, not Ze's config commit path, and an amd64 run does not replace the arm64 one.

## ze.wait kernel parameter

The `ze.wait` installer kernel parameter sets the maximum number of server probe attempts before giving up (default 30, `0` to skip the probe). It is useful for slow NIC carrier detection or debugging PXE boot sequences. See [Zero-Touch Provisioning](ze-install) for the full installer kernel command line.

## See also

- [Install](install) for non-appliance builds (binary, container, from source).
- [Zero-Touch Provisioning](ze-install) for PXE-based bare-metal provisioning.
- [Building](building) for host builds and toolchain setup.
- [CLI](cli) for editing the running config over SSH.
- [Web UI](web-ui) for the browser interface reachable on port 8080 of the appliance.

> Adapted from [main/docs/guide/appliance.md](https://github.com/ze-software/ze/blob/main/docs/guide/appliance.md).
