> **Pre-Alpha.** This page describes behavior that may change.

Ze can automatically download, verify, and install firmware updates on direct `/usr/local` Linux deployments. Every update path (automatic `auto-apply`, manual `download` and `apply`, and passive `update-check`) verifies an OpenSSH SSHSIG cryptographic signature (`ecdsa-sha2-nistp384` or `ssh-mldsa-87`, namespace `ze-update@ze-software.net`, SHA-512; `ssh-ed25519` and other key types are rejected) over exact statement bytes before advertising or downloading a release, with no unverified fallback. Verified release archives unpack into a new version directory (`<prefix>/lib/ze/<release>/`) beside the running version behind the root-owned `<prefix>/bin/ze` POSIX launcher, and optionally restart into the new release.

## Platform-aware backend

The update path depends on the platform and installation method:

| Platform / install method | Backend | Behaviour |
|----------|---------|-----------|
| Direct Linux (`/usr/local`) | `ze-self-update` | Signed manifest verification (`ecdsa-sha2-nistp384` / `ssh-mldsa-87`), bounded `.tar.gz` archive download and SHA-256 verification (re-hashed before staging), atomic rename into `<prefix>/lib/ze/<release>/` beside the running version, deterministic spread scheduling, maintenance windows, server-side pause, and persisted update history. Everything on this page applies. |
| Package-managed (`.deb`, `.rpm`, Homebrew) | `package-managed` | Selected whenever `<prefix>/share/ze/install-method` is present (`deb`, `rpm`, `homebrew`) or unreadable/unrecognized (fail-closed). Refuses all self-update mutations and prints the exact host package-manager upgrade command. `ze doctor` warns with `doctor-update-package-managed` when `auto-apply true` is configured. |
| Gokrazy appliance | `gokrazy-ab` | Probes the gokrazy management socket for reachability and features and refuses self-update commands. Gokrazy owns image updates (atomic A/B partition swap); images verify signed root, boot, bootonly, and MBR payloads against `/etc/ze/image-signing.pub` and a monotonic signing-time floor (with `/divert` and `/uploadtemp/` disabled), and older unsigned images report `doctor-image-verification-inactive`. Push images with `./ze-host appliance push <name>`. See [Appliance](appliance). |

`show system update` reports the active backend and verifying `signing-key-fingerprint`. The rest of this page describes the direct Linux `ze-self-update` backend.

## Server setup

### ze update serve

Ze includes a standalone update server for build infrastructure:

```bash
ze appliance sign binary /path/to/ze_26.12.03_linux_amd64.tar.gz version 26.12.03
ze update serve --archive /path/to/ze_26.12.03_linux_amd64.tar.gz --listen :8080
```

| Path | Purpose |
|------|---------|
| `GET /version.json` | Signed manifest envelope (`statement`, `signature`, `paused`). |
| `GET /<goos>/<goarch>` | Signed release archive (`.tar.gz`) download. |
| `GET /<goos>/<goarch>/sha256` | Hex SHA-256 digest (text/plain). |

`ze update serve` validates the `.statement` and `.statement.sig` sidecars and the archive's SHA-256 at startup, refusing to start without valid sidecars. If the archive changes on disk, re-sign it and restart the server.

### Under the daemon

A running daemon can serve the same endpoints itself, from any command surface (`ze cli`, SSH, the web, REST, gRPC, MCP):

```text
update serve                                                                # answers {"running": false, "paused": false}
update serve start listen :8080 archive /path/to/ze_26.12.03_linux_amd64.tar.gz
update serve pause                                                          # toggles the pause, answers the state it left
update serve stop                                                           # answers once the server has ended
```

`update serve` alone answers the status of the daemon's server and starts nothing. Without `listen`, the server listens on `:8080`; port 0 picks a free port and the answer names it. A daemon runs one update server at a time, so a second `update serve start` is refused until `update serve stop`. Stopping the daemon stops its update server, and the daemon finishes stopping only once the server has ended.

### Pause mechanism

Two mechanisms, ORed together:

- **File:** create a file named `update-paused` in the archive's directory. Remove to unpause.
- **Signal:** send `SIGUSR1` to the foreground `ze update serve` to toggle the in-memory pause state. A signal sent to a daemon reaches the daemon, not its server, so under the daemon `update serve pause` toggles it instead.

When paused, the manifest returns `"paused": true`. Clients with `auto-apply` stop downloading. Manual commands (`update system firmware download`, `apply`) bypass pause, spread, and the maintenance window, but never bypass signature or digest verification.

### Custom server

Any HTTPS server returning the signed manifest envelope works:

```json
{
    "statement": "<base64-encoded exact bytes of BinaryStatement JSON>",
    "signature": "-----BEGIN SSH SIGNATURE-----\n...\n-----END SSH SIGNATURE-----\n",
    "paused": false,
    "download-url": "https://cdn.example.com/releases/ze_26.12.03_linux_amd64.tar.gz"
}
```

The `statement` field holds base64-encoded exact JSON bytes signed under OpenSSH SSHSIG namespace `ze-update@ze-software.net` with SHA-512 using an `ecdsa-sha2-nistp384` (ECDSA P-384) or `ssh-mldsa-87` (ML-DSA-87) key:

```json
{
    "format": "ze-update-statement-1",
    "version": "26.12.03",
    "os": "linux",
    "arch": "amd64",
    "flavor": "distro",
    "sha256": "a1b2c3d4...64hex",
    "size": 52428800,
    "minimum-version": "26.11.28",
    "issued": "2026-12-03T12:00:00Z"
}
```

`statement` and `signature` are mandatory for every update path. Release versions follow numeric CalVer order (`YY.MM.DD` or `YY.MM.DD.N` day-counter versions). Optional envelope fields are `paused` and `download-url` (under the same HTTPS/loopback URL rule as `url` below); optional statement field `minimum-version` enforces sequential upgrades.

The server answers each request where it is asked. Ze follows a redirect of the manifest or of the archive only within the scheme and host of the request: a redirect to another host, or from `https` to `http`, is refused, and the target receives nothing. Configure the `url` the manifest really lives at, and name an archive on another host in `download-url`. The refusal reads "redirects to ..., and Ze did not follow it", and its `fix:` line sets `url` to the final manifest location, or asks the server to publish the archive's location as `download-url`, or to answer over `https` with no redirect.

## Client configuration

Configure up to 16 `trusted-key` OpenSSH public key lines (`ecdsa-sha2-nistp384` or `ssh-mldsa-87`) when running your own update server or pinning keys. When at least one `trusted-key` is configured, it replaces the compiled-in Ze release keys rather than adding to them. When neither configured nor compiled-in keys are present, `ze doctor` reports `doctor-update-no-trusted-key` and verification fails closed. Signature failures raise `doctor-update-signature-invalid`.

### Check-only (default)

```text
system {
    update-check {
        url https://update.example.com/version.json;
        trusted-key "ecdsa-sha2-nistp384 AAAAE2VjZHNhLXNoYTItbmlzdHAzODQ... ops@example.com";
    }
}
```

Daily signed check, report via `show system update` (including `signing-key-fingerprint`) and `show warnings`. No download.

The `url`, and a manifest's `download-url`, must be HTTPS. Plain HTTP is accepted only when the host is the router itself (`127.0.0.1`, `::1` or `localhost`). The host is compared after the URL is parsed, so a name such as `127.0.0.1.example.com` is not loopback. Every URL Ze reads a file from answers to this one rule, including the [RIR delegation sources](dns#rir-delegation-table).

### Fleet (automated with scheduling)

```text
system {
    update-check {
        url https://update.example.com/version.json;
        trusted-key "ecdsa-sha2-nistp384 AAAAE2VjZHNhLXNoYTItbmlzdHAzODQ... ops@example.com";
        interval 3600;
        auto-apply true;
        spread 1800;
        maintenance-window {
            start 02:00;
            end 06:00;
        }
        restart {
            time 03:00;
        }
    }
}
```

Check hourly. On new version: wait a random delay up to 30 minutes (spread), download and verify at any time, stage into `<prefix>/lib/ze/<release>/` only between 02:00 and 06:00 (re-hashing the held archive immediately before unpacking), and restart at 03:00 through `<prefix>/bin/ze` with `ZE_VERSION` unset.

### Lab (immediate)

```text
system {
    update-check {
        url https://update.example.com/version.json;
        trusted-key "ecdsa-sha2-nistp384 AAAAE2VjZHNhLXNoYTItbmlzdHAzODQ... ops@example.com";
        interval 300;
        auto-apply true;
        spread 0;
        restart {
            immediate;
        }
    }
}
```

Check every 5 minutes. Download immediately, verify, stage, and restart within 5 seconds.

## CLI commands

```bash
show system update              # Current status, backend, and signing-key-fingerprint
show system update history      # Last 20 update events

update system firmware check       # Trigger immediate signed version check
update system firmware download    # Download now (bypass spread, window, pause)
update system firmware apply       # Full cycle: verify+download+stage+restart
update system firmware restart     # Restart into staged version
update system firmware rollback    # Prints the three-step versioned rollback commands
```

Manual commands bypass spread and maintenance window. `download` and `apply` also bypass server-side pause, while always enforcing signature and digest verification.

## Rollback

Versioned `/usr/local` installs keep previous releases intact under `<prefix>/lib/ze/<release>/` and never create a `.prev` backup file. Because a running daemon cannot remove the version directory it runs from, `update system firmware rollback` refuses and prints the three rollback commands:

```bash
sudo systemctl stop ze.service
sudo ze uninstall version <running-release>
sudo systemctl start ze.service
```

Once the bad release directory is removed, starting `ze.service` runs `/usr/local/bin/ze`, which selects the next-latest installed release automatically.

## Fleet deployment

### Spread

Each device computes a deterministic delay from its identity (machine-id or hostname) and the target version string. Default: 3600 seconds (1 hour). A fleet of 100 devices distributes downloads over approximately 1 hour.

### Maintenance windows

The maintenance window gates only staging into `<prefix>/lib/ze/<release>/` (the atomic rename step). Download and verification proceed at any time, and the held archive is re-hashed right before unpacking. Windows crossing midnight are valid: `start 22:00` / `end 06:00`. The root-owned `<prefix>/bin/ze` launcher is never overwritten by the daemon (`ze doctor` reports `doctor-launcher-outdated` if a newer release ships an updated launcher).

### Sequential upgrades

If the server sets `minimum-version` in the signed statement, devices running an older version are blocked from updating. They must update to the intermediate version first.

## Troubleshooting

| Symptom | Cause |
|---------|-------|
| "not configured" | No `url` in `update-check` config. |
| "sent no signature" | Server manifest lacks `statement` or `signature`; sign with `ze appliance sign binary <path> version <v>`. |
| "which this router does not trust" | Signing key fingerprint is not in `trusted-key` (or compiled-in release keys); add it with `set system update-check trusted-key "<key line>"`. |
| "no update key is trusted" | Neither `trusted-key` nor compiled-in keys are present; configure `trusted-key` (`doctor-update-no-trusted-key`). |
| "unsupported SSH key type" | Only `ecdsa-sha2-nistp384` and `ssh-mldsa-87` are accepted (`ssh-ed25519` is rejected). |
| "waiting for spread" | Spread delay not elapsed. Use `update system firmware download` to bypass. |
| "waiting for maintenance window" | Outside configured window. Use `update system firmware apply` to bypass. |
| "paused by server" | Server manifest has `paused: true`; remove the pause file, send SIGUSR1, or run `update serve pause` on a daemon's server. |
| "checksum mismatch" | Archive changed on server or on disk during wait; re-sign and restart `ze update serve`. |
| "Ze home ... is not writable" | `<prefix>/lib/ze` is not writable by `ze` (`doctor-ze-home-not-writable`); run `sudo ze install systemd` and verify with `ze doctor`. |
| "in-place firmware rollback is not supported" | Stop the service, run `sudo ze uninstall version <release>`, and start the service again. |
| "redirects to ..., and Ze did not follow it" | Follow the error's `fix:` line to point `url` or `download-url` at the final HTTPS target. |

## See also

- [System](system) for the `update-check` configuration block.
- [Upgrade and Restart](upgrade-and-restart) for the manual upgrade workflow.
- [Health Checks](health-checks) for update-related warnings.

> Adapted from [main/docs/guide/self-update.md](https://github.com/ze-software/ze/blob/main/docs/guide/self-update.md).
