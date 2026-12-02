> **Pre-Alpha.** This page describes behavior that may change.

Ze keeps its credentials, keys and every committed configuration in one store: a `database/` directory in the configuration folder (`/etc/ze` on a packaged install, `/perm/ze` on the appliance). This page covers how that store is laid out, how to back it up and restore it, how to change its keys, offline and on a running router, and how to check and repair it.

For rollback between versions and for copying each committed config to a remote destination, see [Archive and rollback](archive-and-rollback).

## The store

| Path | What it is |
|---|---|
| `database/` | The live store: a directory of framed files, one per key. |
| `database.lock` | The ownership lock. It sits outside the directory so a restore can replace the tree without losing writer exclusion. Do not delete it. |
| `database.replaced-<stamp>` | The previous store, kept aside by `ze init --force` or `ze data restore <file> full`. |
| `database.zefs` | A single-file blob artifact. Backups, appliance seeds and stores written by older releases use this form. The daemon refuses one found where the live store belongs, and the error names `ze init --from`. |

The directory and every directory below it must be mode 0700, each file 0600, and all of it must belong to the user running the command. Symlinks are refused, and root gets no ownership exception. Each error names the path and the fix.

Only one process owns the store for writing, and it holds `database.lock` until it closes. Reading (credential lookup, `ze data list`, `ze data cat`) works while the daemon runs, and so do `ze data check` and `ze data repair`, which never open the live store as its writer. Offline writers (`ze data backup`, `ze data restore <file> config`, `ze connect add`) are refused until the owner has stopped. `ze data rm`, `ze data write`, `ze data import`, `ze config import`, and `ze data restore <file> full` are the exception: while the daemon runs they send their work to it (see [Restoring on a running router](#on-a-running-router) and [Changing the store on a running router](#changing-the-store-on-a-running-router)).

### Content-addressed history

Each committed configuration version is stored once, under `object/<sha256>`, the SHA-256 of its bytes. The dated history entry points at the object by hash rather than holding a copy, so committing the same config twice costs one object. Every read of a historical version checks the hash, and a mismatch is an error naming the key and both hashes, never a silent wrong config.

The daemon never falls back quietly. If the active pointer names a version that no longer reads (in a store that `ze data repair` salvaged, for example), bare `ze start` exits 1 and names `meta/config/<name>/active` and the stamp. `ze start <file>` rebuilds the active version from that file instead, and logs the stamp that would not resolve.

A store created before content-addressed history has to be initialised again.

## Backing up

### Offline

```bash
ze data backup /var/backups/router-1.zefs
ze data backup /var/backups/router-1.zefs spare 10
```

`ze data backup <file>` copies every key of the store into one blob artifact, written mode 0600 because it holds credentials and private keys. It takes the store lock, so a commit is in the backup whole or not at all. The artifact is exact-fit by default; `spare <n>` gives each slot `n` percent headroom (0 to 100) if you plan to edit it. While a daemon owns the store the command refuses and points at the live form below.

### On a running router

```
request data backup path /var/backups/router-1.zefs
request data backup path /var/backups/router-1.zefs spare 10 force
```

`request data backup` does the same through the daemon, from the CLI or any other command surface. The file is written on the daemon's host, under the daemon's own store lock.

| Keyword | Meaning |
|---|---|
| `path <file>` | Absolute path of the artifact. Required. A relative path, a `..` element, a symlink, and every name the store owns in its folder are refused, each naming the rule it broke. |
| `spare <n>` | Spare capacity per slot in percent, 0 to 100. Default 0. |
| `force` | Replace an existing file at `path`. It never lifts a refusal of a name the store owns. |

## Restoring

There are two restore modes. `config` adds the backup's configuration as a new version and leaves everything else alone. `full` replaces the whole store, credentials and keys included.

### Offline

```bash
ze data restore /var/backups/router-1.zefs config
ze data restore /var/backups/router-1.zefs config name edge-01.conf
ze data restore /var/backups/router-1.zefs full
```

| Command | Effect |
|---|---|
| `ze data restore <file> config [name <source-name>]` | Commits the artifact's config as a new active version of this device's config, together with any saved IRR prefix lists and firewall DNS answers the config requires. Without `name`, the artifact's only config, or the one named like this device, is taken. An ambiguous artifact or a missing/invalid required filter input is refused before anything is written. |
| `ze data restore <file> full` | Offline, replaces the whole store with the artifact's keys. The previous store is kept as `database.replaced-<stamp>` and the artifact is left unchanged. While a daemon owns the store, routes the request through that daemon (see below). `name` is refused here, because a full restore takes every key. |

`ze data restore <file> config` needs the daemon stopped. A file named `database.zefs` in the configuration folder is refused as a restore source, because the live store refuses that name; the error tells you to import it with `ze init --from` or to rename it first. A staged candidate refuses a config restore. So does a `commit confirmed` window that a stopped daemon left open on this device's config: that daemon's next start reverts the commit and would undo the restore, so the refusal names `ze start <config>` to settle the window first.

### On a running router

```
request data restore path /var/backups/router-1.zefs config
request data restore path /var/backups/router-1.zefs config name edge-01.conf
request data restore path /var/backups/router-1.zefs full
```

**Single-config restore (`config`).** The artifact's config and any required saved IRR prefix lists and firewall DNS answers are staged as the candidate, and the daemon runs the same reload a SIGHUP runs. On a running router, Ze holds affected BGP route evaluations while the firewall performs an atomic rules-and-sets swap, even when the configuration text matches the running version. If the backup lacks a valid saved IRR or firewall DNS answer required by the configuration, Ze names the configuration and reference and refuses before staging. The config becomes active only if the reload accepts it. A refused config leaves the active config and its pointers untouched, and nothing else in the store changes.

**Live full restore (`full`).** Both `request data restore path <absolute-file> full` and local `ze data restore <file> full` (when a daemon owns the store) perform a verified live full restore. The daemon stages an independent verified copy of the artifact and returns an acceptance receipt containing `state: accepted`, `bytes`, `digest`, and `restart-exit-status: 75`. After delivering the response, the daemon drains cleanly, waits for all runtime borrowers to return, and closes its store writer. Only after a clean close does it swap the live tree (keeping the previous tree as `database.replaced-<stamp>`), and then exits with status `75` so the service supervisor (systemd) restarts Ze on the restored store. An unclean teardown prevents replacement and keeps the live store intact. A foreground invocation exits `75` and must be started again by the caller. `full` cannot be combined with `config`, `name`, or `client`.

### Restoring a managed client from its hub (Fleet, Experimental)

```
request data restore path /var/backups/edge-01.zefs config client edge-01
```

On a [fleet](fleet) hub (Experimental), `client <name>` restores the config the hub serves to that managed client (`client-<name>.conf`) as a new version, and pushes `config-changed` to the client. The hub does not reload its own config. The command is refused on a daemon that is not a hub, when the hub has no client entry of that name under `bus hub server`, and when a change to that client is already staged. Because managed delivery carries configuration text only, the hub also refuses before staging if the selected configuration requires saved IRR prefix lists or firewall DNS answers. To restore those filter inputs on a managed client, run `ze request fleet disable` on the client, stop Ze there, and run `ze data restore <file> config` directly on the client.

## Changing the store

### Offline

```bash
ze data write meta/instance/name ./name.txt
ze data write meta/instance/name -          # read the bytes from stdin
ze data import ./edge-01.conf ./edge-02.conf
ze data rm meta/example/key meta/example/other
```

| Command | Effect |
|---|---|
| `ze data write <key> <file>` | Creates or replaces one key with the file's bytes (`-` reads stdin), and prints `wrote <key> (<n> bytes) into <store>`. |
| `ze data import <file>...` | Imports each file as the config named by its file name, under `file/active/<basename>`. A config the store already holds gets a new active version, and the previous one is kept as rollback, so a daemon started afterwards runs the imported config. Stdin (`-`) is refused, while the daemon runs and with it stopped, because it has no file name to name the config: import it with `ze config import --name <name> -`. |
| `ze data rm <key>...` | Removes each key, printing `removed <key>` and then a count. A key the store does not hold is an error line, and the next key is still removed. |

`rm` and `import` exit `0` when at least one key or file was handled and `2` when none was. With ze stopped, these commands reach any key, of any size. An import into a config whose `commit confirmed` window a stopped daemon left open is refused, naming `ze start <config>`, as an offline restore is.

### Changing the store on a running router

While a daemon owns the store, the store refuses a second writer, so `ze data rm`, `ze data write`, `ze data import` and `ze config import` send their work to that daemon and print the same lines with the same exit codes. They reach it the way `ze doctor` does: with the address and login of the selected store (the `ze.ssh.*` settings, then what `ze init` recorded), with no password prompt. When no daemon answers, the command keeps the store's refusal, says why the daemon did not answer (no listener at its address, no credentials to log in, or no answer), names the command that fixes it, and exits `2`.

The daemon commands behind them run on every command surface (SSH, REST, gRPC, MCP, the web):

```
delete data key <key>
update data key <key> content <base64>
update data config name <name> content <base64>
```

| Command | Effect |
|---|---|
| `delete data key <key>` | Removes one runtime-state key and answers `key`. `ze data rm` sends one per key. |
| `update data key <key> content <base64>` | Creates or replaces one runtime-state key with the decoded bytes, and answers `key` and `bytes`. `ze data write` sends it. |
| `update data config name <name> content <base64>` | Imports one config as a new version, and answers `name`, `version` and `bytes`. `ze data import` and `ze config import` send one per file. |

Runtime state is every key under `meta/` outside `meta/config/`. A configuration key (under `file/` or `meta/config/`, or outside `meta/`) is refused before the store is touched, because a raw write or removal bypasses its versions, pointers and history; the refusal names `update data config`. Protected fleet audit state (the fleet audit manifest, journal pages, cursors under `meta/fleet/audit`, and device receipt keys under `meta/managed/audit-receipts`) is also refused by both `delete data key` and `update data key` while the daemon runs so the audit trail stays append-only and consistent. A key granted to a plugin is refused while that plugin runs, naming the plugin and `ze request plugin restart <name>`, and until the daemon has started its plugins. A key granted to a plugin that does not run, and a key no plugin is granted, are changed. Removing an absent key is an error, as it is offline.

Runtime state holds the login and HTTPS credentials, so a removal can lock you out: `meta/auth/local/...` holds the local administrator's name, password hash and SSH public keys, `meta/ssh/...` the SSH login the CLI uses, and `meta/web/cert` and `meta/web/key` the HTTPS certificate and key. `update data key` can put a copy of one of them back without stopping ze.

`content` is padded base64, 4 to 261,120 characters, which decodes to 1 to 195,840 bytes: the most one SSH packet carries with the command around it. The bound is the same on every surface. A longer, empty or non-base64 content is refused before the command runs, naming the bound or the encoding and never the value, and `ze data write`, `ze data import` and `ze config import` refuse a larger file before connecting. Write a larger key with ze stopped, and restore a larger config with `request data restore path <file> config`. The audit log, the accounting record, the SSH exec log and the session transcript record these commands with `<redacted>` in place of the content, and a mistyped command line that matches no command is logged through the same redaction. The built-in read-only profile is denied all three.

`update data config` treats the daemon's own config the way a live restore does: the content is staged as the candidate and the reload a SIGHUP runs promotes it, so it becomes active only when the reload accepts it. A refused config leaves the active config, its pointers and the daemon unchanged, with the reload's reason in the refusal. The import is refused while a `commit confirmed` window is open, with the window's own refusal, and while another change is staged, naming commit or discard. Any other name is committed as a new active version, the previous one kept as rollback, and nothing reloads. The name is a file name: a path, `.` and `..` are refused. On a [fleet](fleet) hub, `client-<name>.conf` is the config the hub serves to that managed client, and the hub pushes `config-changed` to it; that name is refused when the hub has no client entry of that name or serves no managed client, because no client would fetch it. The audit log records the import under `data-config-import`.

A file the daemon refuses is an error line, and the next file is still sent, so a refusal of the third file leaves the first two imported.

## Creating a store from a backup

```bash
ze init --from /var/backups/router-1.zefs
ze init --from https://provision.example.net/install/database.zefs --sha256 <64 hex digits>
```

`ze init --from <source>` creates the live `database/` store from a blob artifact instead of prompting for credentials. The source is a local path or an `http` or `https` URL. With `--sha256`, the bytes are checked against the hash before a single key is written, which is how to pin a fetched artifact. A local blob is retired as `.replaced-<date>` after the import; a fetched copy is removed. A username and password in the URL are redacted from every message that names the source.

This is also how a store written by an older release is brought forward, and how the appliance imports its seed on first boot.

## Editing a backup with no daemon

```bash
ze config edit --backup /var/backups/router-1.zefs
ze config show --backup /var/backups/router-1.zefs
```

`--backup <artifact>` points `ze config edit`, `show`, `diff`, `set` and `list` at the configs inside a backup instead of the live store. No credentials are read and no daemon is contacted. A commit in the editor publishes into the artifact as a new version, exactly as it would on a router, and `ze data restore <artifact> config` then applies it to a device. The editor holds `<artifact>.lock` for the whole session, so a second `--backup` command on the same file is refused. `--backup` cannot be combined with `-f`, `--web` or `--insecure-web`, and `set --backup` refuses `--reload`. See [Editor workflow](editor-workflow).

## Checking and repairing

```bash
ze data check
ze data repair --output /var/backups/salvaged
```

`ze data check` verifies every frame (CRC32c), then walks the configuration history. It exits 0 when clean, 1 when it found corruption, and 2 when the store could not be read. A corrupt frame exits 1 before the history walk: run `repair`, then `check` the output. Each history finding is one row whose first field is its kind, so `| match dangling` selects them:

| Kind | Severity | Meaning |
|---|---|---|
| `orphan-object` | warning | A stored version no history entry references. Harmless. |
| `dangling-entry` | error | A history entry whose version object is missing. |
| `malformed-entry` | error | A history entry whose value is not a valid hash reference. |
| `wrong-hash-object` | error | A version object whose bytes do not hash to its name. |
| `dangling-pointer` | error | An `active`, `candidate`, `rollback` or `recovery` pointer that names a missing entry or holds no version stamp. |
| `removed-during-check` | warning | The daemon removed the key after the walk listed it, so it was not read. |

Both commands run while ze runs. The daemon can remove a key after the walk lists it and before the walk reads it. That key is no error and is not skipped in silence: `check` names it on one line, `removed while the check ran, not read (<n>): <key>, ...`, and its closing line counts it apart, `ok: <n> entries read, <n> removed during the check not read, magic ok, container ok`. An entry whose object was removed, or a pointer whose entry was removed, is not judged dangling.

`ze data repair --output <path>` copies every recoverable key into a new store. It drops dangling and malformed entries and wrong-hash objects, keeps orphans, and never retargets a pointer. Run `ze data check` on the result to see what repair left behind. A key that cannot be read at all stops the walk with an error naming it; it is never reported, or repaired, as absent.

`repair` preserves the source and refuses an existing output. A key the daemon removed from the source during the walk is not in the output: it gets one `removed: <key>` line, and the summary counts it, `<n> recovered, <n> skipped, <n> removed while the repair ran -> <output>`. Exits are `0` for success, `1` for corruption, skipped or dropped keys, or a history error, and `2` for an I/O failure or an unsafe path. A removed key does not change the exit code. Installing a repaired store in place of the live one needs ze stopped.

### Through the daemon

```
show data check
request data repair path /var/backups/salvaged
```

`show data check` answers the store's integrity verdict on every command surface: `entries`, `corrupt-entries`, `vanished-entries`, `history-checked`, and one `findings` row (`severity`, `check`, `kind`, `key`, `detail`) per corrupt entry, per key removed during the check, and per history finding. Any error row makes the answer an error. `| json` and `| table` render the same rows. In `ze cli -c` it runs in your own process over the selected store; every other surface asks the daemon, which checks its own store with its writes held for the walk.

`request data repair path <absolute-output>` writes the salvage `ze data repair --output` writes, on the daemon's host, from the store the daemon owns. The daemon holds its own writes for the walk, so the copy is one moment of the store, and its history is then repaired as `ze data repair` repairs it. It answers `path`, `recovered`, `skipped`, `vanished`, a row per skipped entry and per history finding, and a warning when an entry did not read or a history key was dropped. A relative path, a `..` element, a symlink, an existing path, a name the store owns in its folder and a path inside the live tree are refused, each naming the rule. The live store is not changed; check the copy with `ze data --path <output> check`. The built-in read-only profile is denied it.

`ze doctor` runs the same frame and history checks and reports each finding.

## See also

- [Archive and rollback](archive-and-rollback) for config history, rollback, and remote archive destinations.
- [Starting and stopping](starting-and-stopping) for `ze init` and the systemd unit.
- [Fleet](fleet) for hubs and managed clients.
- [Editor workflow](editor-workflow) for the config editor.

> Adapted from [main/docs/guide/operations.md](https://github.com/ze-software/ze/blob/main/docs/guide/operations.md), [main/docs/guide/config-editor.md](https://github.com/ze-software/ze/blob/main/docs/guide/config-editor.md) and [main/docs/architecture/storage-backends.md](https://github.com/ze-software/ze/blob/main/docs/architecture/storage-backends.md).
