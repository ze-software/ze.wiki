> **Pre-Alpha.** This page describes behavior that may change.

Running Ze is the same as running any other Unix daemon with one small twist: SSH credentials must exist before the daemon can expose its CLI. The first time you install Ze, you run `ze init` once to create the credentials, and after that you treat the process like any other long-running service.

## The first run

```bash
ze init
```

`ze init` is interactive. It prompts for a username, a password, an SSH host, an SSH port, and a name (instance name). Defaults are `127.0.0.1:2222`. The store is a `database/` directory in the configuration folder, created with bcrypt-hashed credentials; an ECDSA P-384 SSH host key (`ssh_host_ecdsa_key`) is auto-generated on first daemon start (existing `ssh_host_ed25519_key` files continue to load unchanged). Every key is written into a private staging directory before the directory is published, so an interrupted `ze init` never leaves partial credentials behind. You only run it once per install. Running it a second time fails with `error: database already exists`, which is deliberate.

Older releases kept the store in a single `database.zefs` file. The daemon refuses one found where the live store belongs, and the error names the way out: `ze init --from database.zefs` imports it into a new `database/` directory. See [Backup and restore](backup-and-restore).

If you genuinely need to re-initialise (credentials lost, database corrupted, fresh start on the same host), stop the daemon first and then use `--force`.

```bash
ze signal stop
ze init --force
```

`--force` stages the new store first, then moves the old directory aside as `database.replaced-<stamp>`, which keeps the previous credentials and configs. The data can come from piped stdin; only the confirmation "Type 'yes' to proceed" requires a terminal (either stdin if it is a terminal, or `/dev/tty` if stdin is a pipe), unless `--yes` is given. The replacement takes the same ownership lock the daemon holds, so it is refused while any process owns the store, a web-only daemon included.

| `ze init` flag | Effect |
|---|---|
| `--automatic` | Non-interactive bootstrap used by `.deb`/`.rpm` packages: creates a loopback-only `127.0.0.1:2222` store with a 32-byte CSPRNG `admin` credential stored hashed only. |
| `--confirm` | Ask about each discovered interface (showing kind, name, MAC address, bridge or bond membership, and alias) and write only those confirmed with `yes`/`y` (`no`/`n` skips). Refused with `--seed`, `--managed`, and `--from`. |
| `--managed` | Create a managed fleet client store (Experimental). It also asks for the hub address and this client's secret. See [Fleet](fleet). |
| `--hub-ca <file>` | With `--managed`: the hub's root, one PEM certificate. The client checks its hub against it. |
| `--hub-trust-first-use` | With `--managed`: keep the certificate authority the hub presents on the first connection. Cannot be given with `--hub-ca`. |
| `--force` | Replace an existing store, keeping the old one as `database.replaced-<stamp>`. |
| `--yes` | Confirm `--force` without a terminal prompt. |
| `--web-cert <address>` | Generate a web TLS certificate for the listen address. |
| `--web-cert-name <name>` | Add a DNS name to that certificate. |
| `--seed` | Build a `database.zefs` artifact for an appliance image, without build-host interface discovery. |
| `--from <path or URL>` | Create the store from a backup artifact instead of prompting. `http` and `https` URLs are fetched. |
| `--sha256 <hex>` | Refuse the `--from` source unless its bytes hash to this value, checked before any key is written. |

## Starting the daemon

```bash
ze start                          # Start from the database
ze start <config-file>            # Start with an explicit config file
ze -d start <config-file>         # Start with debug logging
ze -                              # Read the config from stdin
```

A bare `ze <config-file>` used to work and no longer does. Position 1 of `ze` accepted a command name or a free-form config path, so a config file named like a command (`bgp`, `signal`) was dispatched as that command and never loaded. The path now follows the `start` keyword. The one free-form value left at position 1 is `-`, which cannot collide with a command name and reads the config from stdin.

**Startup schema compilation and Stage 1 external plugins.** Built-in YANG modules compile at build time, which reduced median time-to-ready on an Apple M4 Max from 169 ms to 140 ms. At `ze start`, Ze reads the first-pass `bus` and `environment` blocks, launches any external plugins declared under `bus { endpoint ... }`, joins their Stage 1 YANG schemas, and then parses the full configuration. Once the daemon is running, reloads that add, remove, or alter external plugin declarations are refused with `doctor-config-reload-refused` (fix: restart `ze`).

The useful flags are all listed in the [command reference](command-reference). The short version:

| Flag | Purpose |
|---|---|
| `-d`, `--debug` | Shorthand for `ze.log=debug` and `ze.log.relay=debug`. |
| `-f <file>` | Use filesystem storage instead of the `database/` store. |
| `--plugin <name>` | Load an extra plugin at start. Repeatable. |
| `--pprof <addr:port>` | Start the pprof HTTP profiler. |
| `--chaos-seed <N>` | Deterministic chaos testing. `0` disables with zero overhead. |
| `--web <port>`, `--mcp <port>` | Start the web UI and the MCP server on specific ports. |

### Privilege drop and Linux capabilities (`ze.user`)

When `ze start <file>` or `ze -` runs as root on Linux with `ze.user` configured (via `ZE_USER` or `environment { daemon { user ...; } }`), Ze drops root privileges early -- before crashlog initialization, store open or creation, external plugin forks, engine startup, and PID file creation. The configuration database, lock file, crash directory, PID file, and all forked external plugins run under the configured user.

During the drop, Ze retains the retainable subset of four Linux daemon capabilities (`CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_NET_BIND_SERVICE`, and `CAP_BPF`) across every OS thread in `CapEff`, `CapPrm`, `CapInh`, and `CapAmb` (so forked plugins inherit them) and sheds all other root capabilities. On a restricted root host holding only a subset (for example `CAP_NET_ADMIN` alone), Ze keeps that subset and starts cleanly. If locked Linux securebits or capability verification prevent keeping held daemon capabilities, `ze` refuses startup before switching UID with an operator error naming the affected capabilities and remedy.

On bare `ze start` as root without `ZE_USER`, Ze refuses to switch users under an already-open root-owned database and prints ownership guidance. An unwritable PID directory fails startup with guidance to use a daemon-writable path such as `/run/ze/ze.pid`.

### Starting from an earlier configuration

When `ze start` refuses the startup configuration text (a parse error, a registered value validator refusal, a missing mandatory field, or a post-parse refusal inside a policy route), and an earlier configuration version has run on this router and still validates, Ze executes itself once in place and runs that earlier configuration instead of exiting `1`.

- The refused text is left untouched on disk or in the store.
- Ze reports `doctor-config-rescue` on the terminal, in the log, in `ze show doctor`, and at each SSH login. The notice names the running version timestamp, the refused setting (and line when the parser refused it), that no change made after that version is in force, and the fix command, without printing any refused value.
- Ze exits `1` when no earlier version is recorded, when reading from stdin (`ze -`), or when the earlier version is refused too. A plugin that fails while starting still stops startup as before.
- Commits stay refused until a corrected configuration is accepted: for an explicit file, correct the file and run `ze signal reload`; for a stored configuration, inspect the refused text with `ze config cat file/active/<name>` (note that `ze config cat` and `show config cat` include secrets in plain text), correct a copy, and run `ze config import --name <name> <file>`. When the earlier version runs whole, the startup notice also prints the `ze config rollback <rev> <name>` command that keeps it; when a block or data-plane feature was left out, correct and import that version or stop Ze for an offline rollback.
- On shutdown or return from the hub, the launcher cancels `HealthRevert` before releasing the store, so single-exec earlier-configuration restarts run immediately without waiting for the health monitor.

## Stopping

```bash
ze signal stop                    # Graceful stop, no GR marker
ze signal restart                 # Graceful stop WITH GR marker, for restart
```

`ze signal stop` tears down every session with NOTIFICATION Cease (`code 6, subcode 2`, Administrative Shutdown) and shuts the daemon down cleanly. Peers drop the routes. Use it when you want to stop, not when you want to replace the binary.

`ze signal restart` is the one you want for binary upgrades. It does the same shutdown but writes the GR marker file on the way out, so when you start the daemon again, peers that negotiated Graceful Restart hold their routes during the handover. The full story is in [Upgrade and restart](upgrade-and-restart).

Both commands exit non-zero on failure. `1` means the daemon is not running. `2` means no SSH credentials (you forgot `ze init`). `4` means delivery failed for another reason.

### Three-phase stop drain and `ze start` exit codes

Every stop runs three ordered phases, bounded by a 60-second drain ceiling counted from stop start:

| Phase | What happens | Next `Ctrl+C` or `SIGTERM` |
|---|---|---|
| 1. Config fence | Lets an in-flight config transaction finish before tearing down plugins. | Skips the drain phase. |
| 2. Drain | Runs opt-in routing protocol drains in parallel (up to 60 s ceiling) while active SSH PTY sessions stay responsive. | Aborts the drain and starts teardown. |
| 3. Teardown | Stops plugins (in their own process group), listeners, and BGP sessions, then closes the store. | Forces immediate exit with status `1`. |

Operators opt in per protocol with one uniform leaf (all defaulting to `0` so unconfigured stops stay fast; commit verification refuses values above `60` seconds):

- `bgp drain-on-shutdown <seconds>`: re-advertises covered eBGP, originated, and eBGP-to-iBGP routes with RFC 8326 `GRACEFUL_SHUTDOWN` (`65535:0`, plus `LOCAL_PREF 0` toward iBGP peers) before Cease 6/2; stays silent on `restart` and `reboot` so RFC 4724 Graceful Restart proceeds undisturbed.
- `ospf drain-on-shutdown <seconds>` (replacing the removed `ospf max-metric router-lsa on-shutdown`): advertises RFC 6987 `MaxLinkMetric` (`0xffff`) and raised stub/external metrics on stop; on `restart`/`reboot` with the restarter role enabled, originates RFC 3623/5187 Grace-LSAs and waits for acknowledgements.
- `isis drain-on-shutdown <seconds>`: sets the RFC 3787 overload bit in LSP 0 and raises IP reachability metrics (`0x7f000000` wide, `63` narrow) on both `stop` and `restart`.

`ze start` exits with one of three status codes:

| Exit code | Meaning |
|---|---|
| `0` | Ordinary clean stop (`ze signal stop`, `request shutdown`, `SIGTERM`, `SIGINT`). |
| `75` | Intentional in-place restart (`ze signal restart`, `request restart`, or an accepted live full store restore). The generated systemd unit sets `SuccessExitStatus=75` and `RestartForceExitStatus=75` so systemd restarts Ze cleanly without marking a failure. Foreground invocations exit `75` and must be restarted by the caller. |
| `1` | Refused startup, a plugin failure under the `fatal` policy, or a forced exit (a signal during teardown). |

## Reloading

```bash
ze signal reload                  # Re-parse the on-disk config and apply
```

This is the hot-reload path. It re-parses the config, hands the new tree to the config provider, and every subsystem reconfigures in place. Peers get added, removed, or updated without restarting the daemon. If a change forces a session reset (you changed a capability the peer cannot renegotiate, you moved the local IP, you changed authentication), Ze tells you which sessions will bounce before it bounces them.

The same thing works through Unix signals: `SIGHUP` reloads, `SIGTERM` and `SIGINT` shut down gracefully, `SIGUSR1` triggers a status callback logged via the structured logger at Warn level. Use the SSH path from scripts so you get a non-zero exit code on failure. Use the signals when you are already at a shell.

Reload writes the new config as a candidate version, and the active pointer moves only after verification, apply and every subsystem's reload succeed. A failed reload clears the candidate and keeps the previous active config.

### Signals during startup and during a commit

The daemon takes SIGHUP, SIGTERM and SIGINT before it parses the config, so a reload or a stop sent while plugins are still starting waits and runs once startup finishes, rather than killing the process with no log line. Stop and reload arrive on separate channels, so a queued SIGHUP can no longer swallow the SIGTERM that follows it. A SIGHUP that finds another config transaction in progress (a commit from the editor, for example) prints `transaction in progress, queuing SIGHUP...` and runs when that transaction ends.

A SIGHUP and a commit never undo each other. The reload stages its candidate from the config source in one step, under the config lock every commit also takes. When a commit has already staged its candidate, the SIGHUP is refused with `candidate config already staged`, and a commit that starts while the reload's candidate is staged is refused the same way. Send the refused SIGHUP, or retry the refused commit, once the other has reported. A commit that finished first is already in the source the reload applies.

A reload whose filter chain names a plugin filter the plugin does not declare, or whose declared reads or sets the attachment refuses, is refused before anything is applied, and the running configuration stays in force.

### Moving a management listener

A reload moves the web server, the looking glass, the MCP server, the REST and gRPC listeners of `api-server`, and the SSH server's `server` entries to a new address or port with no restart. Change the `ip` or `port` of a `server` entry under `environment { web }`, `environment { looking-glass }`, `environment { mcp }`, `environment { api-server }` or `environment { ssh }`, then commit or reload.

| Case | What Ze does |
|---|---|
| New address | Binds and serves on it before it closes the old one. |
| Old address | Stops accepting new connections. A connection already accepted is served to its end. |
| Address already in use | The bind fails, the reload fails, and the service keeps every listener it had. |
| One service fails after another moved | The services that moved go back to their old addresses, and the whole reload fails. |
| One service takes an address another gives up | Those two move last, with the log line `sequenced listener migration (brief gap expected)`. |
| A web, MCP, REST, gRPC, gNMI, or authenticating looking-glass server | The reload is refused if it would move an unprotected listener off loopback, or if it tries to change `auth-mode`/`secret` on a running looking glass or `auth-mode`/`secret`/TLS/`enabled` on a running gNMI server (which require a restart). Only a looking glass in `auth-mode open` serves unauthenticated off loopback. |

Other SSH settings are read when the server is built, so a reload moves only its listeners.

One window remains that ze cannot close: the first few hundred milliseconds after exec, while Go initializes packages and before any handler exists. A SIGHUP there is fatal by default. The fix belongs to the supervisor: start ze with SIGHUP ignored, and Go keeps that disposition until ze registers its own handler. `ze install systemd` writes this into the unit it generates.

### A second Ctrl+C stops the wait

A graceful shutdown stops the plugins, gNMI, the API servers and the reactor, each with its own grace period, so one wedged component CAN hold the process longer than an operator wants to wait. The daemon prints `Shutting down (Ctrl+C again to force)...` and a second SIGINT or SIGTERM exits immediately with status 1.

The watchdog listens on its own channel, and only for SIGINT and SIGTERM. It shared the main signal channel for a short period in August 2026, which carries SIGHUP as well, and `request shutdown` injects a SIGTERM of its own. A config-reload SIGHUP arriving during a shutdown therefore killed the daemon with exit 1, and so did a repeated `request shutdown`. Only a signal an operator means as "stop waiting" reaches the watchdog now.

### Every participant is applied

A reload can be carried out two ways: as a set of decomposed operations (add this peer, remove that one), or as a plain apply of each participant's config diff. The operation path is now taken only when it covers *every* participant that would otherwise be applied, using the same predicate that selects participants for verification, so a participant cannot be verified by one path and skipped by the other.

Before that, one participant yielding operations put the whole transaction on the operation path, and a participant with real diffs but no decomposer was verified and then never applied. Its change was dropped while the reload reported success. A reload that both added a BGP peer and changed a WireGuard interface did exactly this: the interface participant logged nothing at all between `received SIGHUP` and `sighup reload complete`.

The trade-off is deliberate. Falling back all-or-nothing costs that transaction's cross-participant operation ordering, which is what reloads had before the operation path existed. Losing ordering is recoverable; losing the change is not.

A plugin whose config root is a *nested* path (`ddos/local`, `anomaly/detect`, `traffic/usage`) is now driven by reload too. Changed keys were previously grouped under their top-level root only, so a lookup for the plugin's declared nested root found nothing and the plugin was skipped for both verify and apply while the daemon reported the reload complete. Startup was unaffected, because it reads the declared roots directly, which is why only reload was dead. Eight plugins were affected.

## Under systemd

On a standard Linux host, let Ze write the unit:

```bash
sudo ze init
sudo ze install systemd --start
```

This writes `/etc/systemd/system/ze.service`, creates the `ze` user and group if missing, and transfers the whole store directory and its ownership lock to that account before enabling the service. It refuses while a daemon owns the store. `ze install systemd --dry-run --config /etc/ze` prints the unit without writing anything. The generated unit looks like this:

```ini
[Unit]
Description=Ze Network OS
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=ze
Group=ze
ExecStart=/bin/sh -c 'trap "" HUP; exec /usr/local/bin/ze start'
ExecReload=/bin/sh -c 'kill -HUP $MAINPID'
Restart=on-failure
SuccessExitStatus=75
RestartForceExitStatus=75
RestartSec=5
TimeoutStopSec=90
KillMode=mixed
LimitNOFILE=65536
LimitCORE=infinity
LimitMEMLOCK=infinity
WorkingDirectory=/etc/ze
Environment=ZE_CONFIG_DIR=/etc/ze
Environment=XDG_RUNTIME_DIR=/run/ze
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE CAP_BPF
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_RAW CAP_NET_BIND_SERVICE CAP_BPF
# Host tuning may need CAP_SYS_NICE. Future VRF/netns support may need CAP_SYS_ADMIN.
# Add those capabilities only when the configured feature requires them.
NoNewPrivileges=true
ProtectSystem=true
ReadWritePaths=/usr/local/lib/ze
ProtectHome=true
RuntimeDirectory=ze

[Install]
WantedBy=multi-user.target
```

For `.deb` and `.rpm` packages, `/usr/lib/systemd/system/ze.service` runs `/usr/bin/ze`, omits `ReadWritePaths=` (because `/usr/lib/ze` is root-owned), and adds `ExecStartPre=+/usr/bin/ze kernel module load` and matching `ExecReload` so required kernel modules load on vendor kernels while the long-lived daemon stays unprivileged. Standalone `/usr/local` units omit that root pre-step because `/usr/local/lib/ze` is `ze`-writable for self-update.

The `sh -c 'trap "" HUP; exec ...'` wrapper is there because systemd has no directive that starts a process with a signal ignored, and a SIGHUP in the first moments after exec would otherwise kill ze (see above). If you write your own unit, keep the wrapper, or never send SIGHUP before ze is ready.

`CAP_BPF` is granted for the eBPF programs of the IPsec ESP form fast path, the IPsec application override guard and traffic-usage, which the kernel refuses to load without it.

`LimitNOFILE` matters: Ze can hold a lot of file descriptors under load. Letting the systemd default cap you at 1024 is a common reason a large deployment drops sessions.

The CLI reaches the daemon over SSH. To use the stored credentials for a local connection, run it as the service account:

```bash
sudo -u ze env ZE_CONFIG_DIR=/etc/ze XDG_RUNTIME_DIR=/run/ze ze cli
```

Offline maintenance (`ze data backup`, `ze data restore <file> config`) needs the daemon stopped: stop `ze.service` as root, then run the storage command with `sudo -u ze`, or use the live forms `request data backup`, `request data restore ... config`, and `request data restore ... full` instead. While the daemon runs, local `ze data restore <file> full` routes through the running daemon and triggers an exit-`75` restart after clean teardown. `ze data check` and `ze data repair` run beside the daemon, and `ze data rm`, `ze data write`, `ze data import` and `ze config import` send their work to it; see [Backup and restore](backup-and-restore#changing-the-store-on-a-running-router). `ze doctor` checks that the unit's `ExecStart` binary exists, that its `User` and `Group` exist, and (`doctor-service-restart`) that the effective systemd policy preserves `Restart=on-failure`, `SuccessExitStatus=75`, `RestartForceExitStatus=75`, and no restart-prevention override.

## Health checks

```bash
ze status                         # Is the SSH port reachable?
```

`ze status` dials the SSH port without completing the handshake. It exits 0 when the port accepted the connection, 1 when the connection failed or Ze refused the command line, and 2 when Ze could not read the stored address. Exit 1 does not prove that Ze stopped: check the service on the host first. Pass both `--host` and `--port` to skip the stored address. For a deeper check, go through the CLI.

```bash
ze cli -c "show bgp peer"         # Peers with state, uptime and prefix counts
ze show doctor                    # Problems the running daemon reports, with a fix for each
```

If you want a dedicated service healthcheck that drives route announcement and withdrawal from a shell command, that is a different feature. See [healthcheck](healthcheck).

## See also

- [Upgrade and restart](upgrade-and-restart) for binary upgrades without dropping sessions.
- [Command reference](command-reference) for every flag and every exit code.
- [Logging](logging) for how to turn the noise up or down.
- [Backup and restore](backup-and-restore) for the configuration store, `ze init --from`, and `ze data backup`.

> Adapted from [main/docs/guide/operations.md](https://github.com/ze-software/ze/blob/main/docs/guide/operations.md).
