> **Pre-Alpha.** This page describes behavior that may change.

For an existing Linux distribution, install a `.deb`/`.rpm` package (which creates the locked `ze:ze` account, runs `ze init --automatic`, installs vendor completions, and starts `ze.service`) or use a versioned `/usr/local/lib/ze/<release>/ze` install behind `/usr/local/bin/ze` with `sudo ze install` and `sudo ze install release <tarball>`. Removal uses `sudo ze uninstall version <release>` or `sudo ze uninstall all` (bare `ze uninstall` is refused). See [Install](install) for that lifecycle.

This page covers appliance installation. ISO media installs a provisioned image onto a selected disk; PXE uses the build-host driver's `install remote` provisioning server. Build that driver with `./le build host-driver` and use `./bin/ze-host`, rather than the ordinary on-device daemon.

## Appliance ISO installation

Select the named appliance's architecture and installer profile, then build on a host of that architecture. Follow [Appliance](appliance#prepare-the-build-host-command) to select the patched Go environment first:

```bash
./bin/ze-host appliance init lab
./bin/ze-host appliance build lab
./bin/ze-host appliance kernel lab
./bin/ze-host appliance initrd
./bin/ze-host appliance iso --check lab
./bin/ze-host appliance iso --target /dev/vda lab
```

The ISO needs `grub-mkstandalone`, matching target EFI modules and `xorriso`. On Debian/Ubuntu the module packages are `grub-efi-amd64-bin` or `grub-efi-arm64-bin`. A stock macOS host cannot build the ISO, because Homebrew packages no GRUB with modules where the build looks; build it on Linux (see [Appliance prerequisites](appliance#prerequisites)). `--check lab` checks that appliance's target; a custom builder must exist and be executable. The ISO uses the selected image's existing credentials and persistent seed.

Choose the target disk for the actual VM or machine. Without an explicit target, installation proceeds only when one eligible fixed disk remains after excluding the installer media. Optical devices can provide the ISO but cannot be installation targets. The installer matches its media identity, writes the selected image and powers off. Remove the ISO before booting from the written disk.

After boot, authenticate through the provisioned SSH address and port, inspect `show version | extensive` and `show doctor`, and verify configuration and routing. The ISO check has passed on both architectures, each on its native accelerator: amd64 under KVM, and arm64 under HVF on macOS. It covered selected-disk installation, preservation of an extra disk, the installed GPT layout and installed-disk SSH. The installer scenarios and Ventoy media have no recorded pass on either architecture, and no physical-hardware installation result follows from these checks.

## What an install erases

> **Installing erases the target disk**, unless that disk already holds a finished Ze install. Do not count on the installer to stop for another operating system: it writes the whole image over it. Check which disk you name before you boot the installer.

This applies to the ISO and to the network install. The installer looks at the target disk before its first write:

| The disk holds | What the installer does |
|----------------|-------------------------|
| A finished Ze install with a usable `/perm` | Updates it in place. It keeps the persistent partition, with your configuration, keys and identity, and writes only the boot partition, both root slots and the boot code. |
| A Ze install whose `/perm` cannot be used | Follows the reformat setting below. |
| Ze partitions that are not one whole install, with a usable `/perm` among them | Refuses, to keep that `/perm`. Copy its configuration to another place, or choose another disk with `ze.target`. |
| ONIE, or a partition table that the installer cannot read | Refuses, whatever the setting. Ze does not install through ONIE. |
| Anything else | Writes the whole image. |

The reformat setting decides what happens to an install whose `/perm` cannot be used:

| Value | Effect |
|-------|--------|
| `refuse` | Writes nothing and prints how to continue. The default for a network install. |
| `ask` | Asks `[y/N]` on the console, and refuses when no terminal is attached. The default for an ISO. |
| `accept` | Announces the reformat and writes the whole image. |

Set it with `./bin/ze-host appliance iso --reformat accept <name>` for an ISO, with `service image-server reformat` for a network install, or with `ze.reformat=` on the installer's kernel command line.

After it writes a whole image, the installer extends the persistent partition to the end of the disk. If that fails, the install still finishes, and `ze doctor` on the booted device reports `doctor-storage-not-grown`. See [Persistent storage](appliance#persistent-storage).

## Network installation (PXE)

> **Warning: the provisioning network MUST be isolated.** Run `./bin/ze-host install remote` only on a dedicated segment with no other DHCP server. On a shared network a foreign DHCP server (for example a corporate one) can win the boot-time race and hand the target a lease with no route back to `ze.server`. See [Foreign DHCP recovery](#foreign-dhcp-recovery).

## How it works

1. The operator runs the native build-host driver, `./bin/ze-host install remote`, on a build host connected to the isolated provisioning segment.
2. Ze generates a config enabling DHCP (with PXE extensions), TFTP, and an HTTP image server, then forks itself (`ze -`) with the config piped to stdin.
3. A target machine PXE-boots: DHCP assigns an IP and directs it to the TFTP bootloader, which chain-loads the installer kernel and initrd via HTTP.
4. The installer writes the gokrazy image to disk, or updates a finished Ze install in place. After a whole-image write it adds the credential seed `database.zefs` when the image carries none, and reboots.
5. On first boot Ze imports the seed into its live store, the `/perm/ze/database/` directory, and keeps the seed file as `database.zefs.replaced-<stamp>`. A credential-only seed boots into [bootstrap mode](#bootstrap-mode): Ze discovers all interfaces, enables a DHCP client on each ethernet NIC, and starts SSH for operator access.

## Quick start

```bash
sudo ./bin/ze-host install remote \
  --interface eth0 \
  --network 192.168.1.0/24 \
  --image /path/to/gokrazy.img \
  --ssh-username admin \
  --ssh-password changeme
```

This starts three servers on `eth0`:

| Protocol | Port | Purpose |
|----------|------|---------|
| DHCP | 67/udp | IP assignment with PXE options (bootfile, next-server). |
| TFTP | 69/udp | Bootloader delivery (iPXE for BIOS/UEFI), read-only per RFC 1350. |
| HTTP | 80/tcp | Disk image and boot file serving (supports Range requests). |

## Auto-configured interface address

The server IP is resolved from the interface's first IPv4 address. If the interface has no IPv4 address, the address from `--network` is added via netlink and removed again on exit. When `--network` is a network address such as `192.168.1.0/24`, the first host (`192.168.1.1`) is used. Pass `--address` to override.

The DHCP pool scales with the subnet size and excludes the server IP:

| Network | Server | Pool start | Pool stop |
|---------|--------|------------|-----------|
| 10.0.0.0/24 | 10.0.0.1 | 10.0.0.2 | 10.0.0.254 |
| 192.168.1.0/28 | 192.168.1.1 | 192.168.1.2 | 192.168.1.14 |
| 10.1.1.0/30 | 10.1.1.1 | 10.1.1.2 | 10.1.1.2 |

## Flags

| Flag | Required | Default | Description |
|------|----------|---------|-------------|
| `--interface` | Yes | | Network interface to bind all servers. |
| `--network` | Yes | | Provisioning subnet CIDR (/8 to /30). |
| `--image` | Yes | | Path to gokrazy disk image file. |
| `--ssh-username` | Yes | | Admin username for the installed target. |
| `--ssh-password` | Yes | | Admin password (bcrypt-hashed, cost 10, before embedding). |
| `--address` | No | First IPv4 on interface (or first host of `--network`) | Server IP override. |
| `--kernel` | No | | Path to installer kernel (copied to the boot directory). |
| `--initrd` | No | | Path to installer initrd (copied to the boot directory). |
| `--pxe-dir` | No | `build/pxe` | Directory to serve from: boot files under `<dir>/boot`, TFTP files under `<dir>/tftp`. |

`--kernel` and `--initrd` copy the installer files to `build/pxe/boot/`. Stock iPXE binaries from `third_party/ipxe/` are staged to `build/pxe/tftp/` automatically. Once staged from a previous run, omit both flags.

The `--ssh-password` plaintext is never written to disk or config (only its bcrypt hash is embedded), but it is visible in the process listing (`ps aux`) while the server runs.

## PXE boot

The DHCP server detects PXE clients via option 60 (`PXEClient:`) and reads option 93 (client architecture) to select the bootfile.

| Architecture | Bootfile |
|-------------|----------|
| UEFI x64 (type 7) | `ipxe.efi` |
| Everything else, including BIOS (type 0) and UEFI types 6 and 9 | `ipxe.pxe` |

iPXE chainloading is automatic. The DHCP server detects iPXE via the option 77 user-class prefix `iPXE` and, instead of the TFTP binary, returns the HTTP boot-script URL pointing at a dynamically generated `boot.ipxe`. That script sets the kernel command line with `ze.server`, `ze.image` (lexicographically last `.img`), `ze.reformat`, `ze.port` (when not 80), and `ip=dhcp`. A static `boot.ipxe` in the boot directory takes precedence for operator customization. This two-stage chainload (firmware -> iPXE via TFTP -> `boot.ipxe` via HTTP) removes the need for custom-embedded iPXE builds.

The TFTP server implements RFC 2347 option negotiation (OACK), required for UEFI PXE boot.

In a config you write yourself, `service tftp-server` and `service image-server` accept `allow-from` and `deny-from`, which limit the clients that may fetch boot files and images.

## Installer kernel

The initrd carries **no kernel modules**, so the kernel it boots alongside must have NIC drivers, disk drivers, ext4, devtmpfs, initramfs, and `ip=dhcp` autoconfiguration all built in (`=y`). Stock distro/cloud kernels ship these as modules and cannot boot the initrd. Ze deliberately ships no installer kernel: the right kernel is site-specific. Build one with `./bin/ze-host appliance kernel` and the build fails loudly if a required option did not resolve to `=y`. The output is `build/kernel/Image` with its resolved config beside it at `build/kernel/config`. See [Appliance](appliance) for the kernel build.

| Profile | File | Added driver requests | Use case |
|---|---|---|---|
| `qemu` (default) | `qemu.config` | virtio NIC + block + SCSI | QEMU installer tests |
| `hardware` | `hardware.config` | virtio + EFI + framebuffer + Intel/Realtek/Broadcom/Mellanox NICs + AHCI + NVMe | Bare-metal PXE/ISO install |

### Seeding a running device

A device that already runs Ze can take the same seed without reinstalling:

```bash
ze init --from http://<server>/install/database.zefs --sha256 <hex>
ze init --from tftp://<server>/install/database.zefs --sha256 <hex>
ze init --from ./backup.zefs
```

With a URL, Ze fetches the file, checks it against `--sha256` and checks every entry before a key is written, imports it into `database/`, and removes the fetched copy. A `tftp://<server>[:port]/...` source is fetched with Ze's own TFTP client in octet mode, from port 69 unless you name another; TFTP authenticates nothing, so always give `--sha256` with it. A local path is imported in place and the file is retired as `.replaced-<stamp>`. See [Backup and restore](backup-and-restore).

## Installer initrd

The target PXE-boots an installer kernel plus initrd, not the disk image directly. The installer initrd holds exactly one file: the `cmd/ze-installer` Go binary, packed as the `/init` entry of a pure-Go newc cpio. There is no busybox and no shell, so there is no applet that can be `not found` at install time. Everything the old init shelled out to (mount, DHCP, HTTP download, link, address, route, reboot) is an in-process syscall or a vendored library call. It performs the disk write on the target:

1. Parses `ze.source`, `ze.server`, `ze.port`, `ze.image`, `ze.target`, `ze.media-id`, and `ze.reformat` from the kernel command line.
2. Judges the target disk before any write (see [What an install erases](#what-an-install-erases)). The target is the one fixed block device it finds (selected via the sysfs `removable` attribute; virtual, optical, floppy, and `mtdblock` flash devices are skipped). Supported targets include `/dev/sda`, `/dev/vda`, `/dev/nvme0n1`, and `/dev/mmcblk0`. With several candidates the installer stops and names them rather than picking one: pass `ze.target=/dev/vda` on the kernel command line, or detach the extra disks.
3. Takes the image from the install server over HTTP (PXE mode), or from the installer media (ISO mode). It writes the whole image and extends partition 4 to fill the disk, or it updates the existing install in place.
4. After a whole-image write in HTTP mode, mounts partition 4 (ext4, `/perm`). A `database.zefs` seed the image already carries, or an existing `database/` store, is preserved. Only a partition with neither receives the pre-provisioned `database.zefs` (SSH credentials) at `/perm/ze/database.zefs`, which Ze imports on first boot.
5. Reboots (HTTP mode) or powers off (ISO mode, so the media can be removed first).

Build it with the build-host binary. The Go toolchain is the only prerequisite: no `busybox`, `cpio`, or `gzip` host tool is needed.

```bash
./bin/ze-host appliance initrd
```

It cross-compiles `cmd/ze-installer` for the target architecture and prints the resolved initrd artifact path. Pass that artifact with `--initrd`, alongside the selected `--kernel`, when starting the provisioning server.

On a missing server IP, no writable disk, or a download that fails three times, the installer opens a fixed Go recovery console menu (retry network, diagnostics, reboot, power off), not a shell. Its authentication policy has three branches:

- **With `ze.rescue-auth` set**: gated on a dedicated rescue token whose salted argon2id digest is passed on the kernel command line. `ze plugin provision` mints this token, prints it once, and stores only the digest as `rescue-auth` (not the admin password, because the iPXE script is served unauthenticated over HTTP). Verifying a typed token requires 64 MiB of free RAM.
- **ISO media with no credential**: opens ungated because the operator is physically present.
- **Network install with no credential or a malformed `ze.rescue-auth`**: prints the error, waits about 30 seconds, and reboots automatically so an unattended machine never hangs or exposes an unauthenticated console.

## Visible installer console output

The installer fans its progress and `FATAL:` lines to every console listed in `/sys/class/tty/console/active`, not just the single `/dev/console` the kernel marks preferred. On a headless box the preferred console can be a dead VGA tty while kernel messages still reach the serial line, which would otherwise hide all installer output. The generated `boot.ipxe` selects the console set per client architecture: x86 clients get `console=tty0 console=ttyS0`, while arm64 also keeps `console=ttyAMA0`. The recovery console on error is bound to a real working console, preferring serial since headless installs are driven over serial.

On the server side, `./bin/ze-host install remote` runs at `info` log level by default, so the terminal shows the live boot sequence:

- **dhcpserver** logs each lease: `dhcpserver: lease request=DISCOVER reply=OFFER mac=... ip=... bootfile=...`
- **tftpserver** logs each bootloader fetch: `tftpserver: read request file=ipxe.efi client=...`
- **imageserver** logs each HTTP request and, at startup, the image it serves with its build identity: `imageserver: image to install image=ze-<ts>.img built=<ts> ze-version=... sha256=...`

If you see the iPXE downloads (`boot.ipxe`, `vmlinuz`, `initrd.img.gz`) but never an `/install/image/<name>` request, the target booted the kernel but its initrd could not reach the server to pull the image (commonly a foreign DHCP lease on a non-isolated network) and the install did not complete.

## Foreign DHCP recovery

On some hardware (for example Intel I226-V) the kernel `ip=dhcp` autoconfiguration races against NIC carrier detection, and on a non-isolated network it can win a lease from a foreign DHCP server whose default route cannot reach `ze.server`. The initrd guards against both:

- It trusts the kernel-provided default route only when `ze.server` actually answers an HTTP probe.
- If there is no default route, or the route present cannot reach the server, it brings up all non-loopback interfaces, waits up to 10 seconds for carrier, and runs its own in-process DHCP client on each interface, verifying the server is reachable before accepting the lease.
- Interfaces that obtain a lease but cannot route to `ze.server:ze.port` are flushed and skipped.
- If no interface produces a working route, the installer offers the gated rescue console described above.

Even after the network is up, the server may not be reachable yet (switch STP port transitions can block traffic for 30-50 seconds after a reboot). The initrd probes the server with a 2-second timeout, retrying up to 30 times, distinguishing "TCP unreachable" from "HTTP error response" so a 404 still counts as reachable. A foreign DHCP server on a shared segment can still defeat this if it also wins the per-interface lease race, which is why the provisioning network must be isolated.

## Bootstrap mode

When Ze starts with a live store but no config file and no template (the state after a freshly-provisioned device imports a credential-only seed), it auto-inits into bootstrap mode on first boot:

1. Interface discovery enumerates all OS network interfaces.
2. A minimal config is generated: a DHCP client on every ethernet interface, SSH server enabled.
3. DHCP clients acquire addresses and SSH becomes reachable.

Non-ethernet interfaces (bridge, veth, dummy, loopback, wireguard, xfrm) are skipped. The SSH credentials come from the store (imported from the seed the installer wrote), not from the generated config. Once you SSH in, configure Ze with `ze config edit` and commit; the committed config replaces the bootstrap config on the next restart, and Ze then starts in normal mode.

Bootstrap mode is intended only for trusted provisioning networks (SSH is enabled on all interfaces). If no ethernet interface is found, or the kernel backend is unavailable, bootstrap mode does not activate.

## Generated config

`./bin/ze-host install remote` generates a standard Ze config in brace format and pipes it to a child `ze` process. The config enables three plugins: **dhcpserver** (PXE options, shared-network, computed pool), **tftpserver**, and **imageserver** (with the SSH credentials). The same setup can be written by hand and run with `ze start <config-file>`.

SIGTERM or SIGINT sent to `./bin/ze-host install remote` is forwarded to the child, which shuts down cleanly. Closing the parent sends EOF on the stdin pipe, which Ze treats as a shutdown signal.

## Requirements

- An **isolated** provisioning network: no second DHCP server on the L2 segment.
- Root privileges (DHCP, TFTP, and HTTP bind to privileged ports; interface auto-configuration uses netlink).
- Disk image at the path given to `--image`.
- Installer kernel and initrd: pass `--kernel`/`--initrd` on first run, or pre-stage them in `build/pxe/boot/`.
- iPXE binaries: bundled in `third_party/ipxe/`, auto-staged if not present.

## Building the image and the installer kernel

The image's ze compiles only against Ze's patched Go standard library, so `./bin/ze-host appliance build` refuses unless its environment selects the patched GOROOT:

```bash
GOROOT="$(./le go stdpatch goroot)" && export GOROOT GOTOOLCHAIN=local PATH="$GOROOT/bin:$PATH"
./bin/ze-host appliance build prod
```

A kernel is built only on a host of its own architecture: an arm64 kernel on an arm64 machine (a Mac), an amd64 kernel on an amd64 machine. A request for the other architecture is refused before any backend starts, because a build under CPU emulation runs for hours and fails late. For the same reason the QEMU backend runs only under a hardware accelerator (`hvf` on macOS, `kvm` on Linux) and never falls back to `tcg`. On Linux `/dev/kvm` must open for your user (on a permission error, `sudo usermod -aG kvm $USER` and log in again); on macOS `sysctl kern.hv_support` must print `1`. Each check is bounded at fifteen seconds, so a hung QEMU or Docker daemon is reported, not waited on, and `ze doctor` reports the same condition.

## End-to-end QEMU verification

`./le test qemu installer` exercises the whole PXE chain in QEMU with no hardware: it builds the initrd, builds a real appliance image, boots the installer kernel + initrd against a blank virtio disk, has the initrd download and write the image and zefs over HTTP, then boots the written disk and logs in over SSH as the provisioned power user.

```bash
ZE_INSTALL_KERNEL=$PWD/build/kernel/Image ./le test qemu installer
```

`./le test qemu installer-iso` does the same for the ISO transport. Both self-skip (do not fail) when `ZE_INSTALL_KERNEL` is unset or QEMU is unavailable, because there is no safe default installer kernel.

## See also

- [Appliance](appliance) for building gokrazy images, the installer kernel, and ISO media.
- [Install](install) for installing Ze on an existing Linux host (`ze install local`, `ze install systemd`).

> Adapted from [main/docs/guide/ze-install.md](https://github.com/ze-software/ze/blob/main/docs/guide/ze-install.md).
