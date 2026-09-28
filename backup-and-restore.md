> **Pre-Alpha.** This page describes behavior that may change.

Ze keeps its credentials, keys and every committed configuration in one store: a `database/` directory in the configuration folder (`/etc/ze` on a packaged install, `/perm/ze` on the appliance). This page covers how that store is laid out, how to back it up and restore it, offline and on a running router, and how to check and repair it.

For rollback between versions and for copying each committed config to a remote destination, see [Archive and rollback](archive-and-rollback).

## The store

| Path | What it is |
|---|---|
| `database/` | The live store: a directory of framed files, one per key. |
| `database.lock` | The ownership lock. It sits outside the directory so a restore can replace the tree without losing writer exclusion. Do not delete it. |
| `database.replaced-<stamp>` | The previous store, kept aside by `ze init --force` or `ze data restore <file> full`. |
| `database.zefs` | A single-file blob artifact. Backups, appliance seeds and stores written by older releases use this form. The daemon refuses one found where the live store belongs, and the error names `ze init --from`. |

The directory and every directory below it must be mode 0700, each file 0600, and all of it must belong to the user running the command. Symlinks are refused, and root gets no ownership exception. Each error names the path and the fix.

Only one process owns the store for writing, and it holds `database.lock` until it closes. Reading (credential lookup, `ze data list`, `ze data cat`) works while the daemon runs. Offline writers (`ze data import`, `ze data backup`, `ze data restore`, `ze connect add`) are refused until the owner has stopped.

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
| `ze data restore <file> config [name <source-name>]` | Commits the artifact's config as a new active version of this device's config. Without `name`, the artifact's only config, or the one named like this device, is taken; an ambiguous artifact is refused before anything is written. |
| `ze data restore <file> full` | Replaces the whole store with the artifact's keys. The previous store is kept as `database.replaced-<stamp>` and the artifact is left unchanged. `name` is refused here, because a full restore takes every key. |

Both need the daemon stopped. A file named `database.zefs` in the configuration folder is refused as a restore source, because the live store refuses that name; the error tells you to import it with `ze init --from` or to rename it first.

### On a running router

```
request data restore path /var/backups/router-1.zefs config
request data restore path /var/backups/router-1.zefs config name edge-01.conf
```

A live restore is config only. The artifact's config is staged as the candidate and the daemon runs the same reload a SIGHUP runs. The config becomes active only if the reload accepts it. A refused config leaves the active config and its pointers untouched, and the error says so. Nothing else in the store changes. There is no live full restore: stop the daemon and use `ze data restore <file> full`.

### Restoring a managed client from its hub

```
request data restore path /var/backups/edge-01.zefs config client edge-01
```

On a [fleet](fleet) hub, `client <name>` restores the config the hub serves to that managed client (`client-<name>.conf`) as a new version, and pushes `config-changed` to the client. The hub does not reload its own config. The command is refused on a daemon that is not a hub, when the hub has no client entry of that name under `plugin hub server`, and when a change to that client is already staged.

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

`ze data check` verifies every frame (CRC32c), then walks the configuration history. It exits 0 when clean, 1 when it found corruption, and 2 when the store could not be read. Each history finding is one row whose first field is its kind, so `| match dangling` selects them:

| Kind | Severity | Meaning |
|---|---|---|
| `orphan-object` | warning | A stored version no history entry references. Harmless. |
| `dangling-entry` | error | A history entry whose version object is missing. |
| `malformed-entry` | error | A history entry whose value is not a valid hash reference. |
| `wrong-hash-object` | error | A version object whose bytes do not hash to its name. |
| `dangling-pointer` | error | An `active`, `candidate`, `rollback` or `recovery` pointer that names a missing entry or holds no version stamp. |

`ze data repair --output <path>` copies every recoverable key into a new store. It drops dangling and malformed entries and wrong-hash objects, keeps orphans, and never retargets a pointer. Run `ze data check` on the result to see what repair left behind. A key that cannot be read at all stops the walk with an error naming it; it is never reported, or repaired, as absent.

`ze doctor` runs the same frame and history checks and reports each finding.

## See also

- [Archive and rollback](archive-and-rollback) for config history, rollback, and remote archive destinations.
- [Starting and stopping](starting-and-stopping) for `ze init` and the systemd unit.
- [Fleet](fleet) for hubs and managed clients.
- [Editor workflow](editor-workflow) for the config editor.

> Adapted from [main/docs/guide/operations.md](https://github.com/ze-software/ze/blob/main/docs/guide/operations.md), [main/docs/guide/config-editor.md](https://github.com/ze-software/ze/blob/main/docs/guide/config-editor.md) and [main/docs/architecture/storage-backends.md](https://github.com/ze-software/ze/blob/main/docs/architecture/storage-backends.md).
