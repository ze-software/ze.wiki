> **Pre-Alpha.** This page describes behavior that may change.

Every committed configuration in Ze is kept. Rollback is not a best-effort undo against the last edit: it is a restore from a structured archive that retains every committed revision indefinitely. In addition, Ze can copy each committed config to external destinations (local filesystem, HTTPS endpoint) on a trigger, so your config history survives a daemon restart or a disk failure.

## Listing and diffing revisions

```bash
ze config history config.conf           # List revisions
ze config diff 3 config.conf            # Diff revision 3 against the current file
ze config diff 3 7                      # Diff two revisions
ze config rollback 3 config.conf        # Restore revision 3
```

Inside the editor, `rollback 1` is "undo the last commit". `rollback 5` jumps back five commits. `show archive` lists what is available.

## Transaction pointers

Each commit is transactional. Ze stores every committed config as an immutable, timestamped version in the `database/` store and tracks the current state with named pointers rather than overwriting a single file. A version's bytes are kept once, under their SHA-256, and every read of a version checks that hash, so a corrupted history entry is reported rather than served. The store layout, backups and integrity checks are on [Backup and restore](backup-and-restore).

| Pointer | Meaning |
|---|---|
| `active` | The config version that boot and the running daemon consider live. |
| `candidate` | The version staged for the current commit attempt (transient). |
| `rollback` | The previous active version, set after a successful promotion. |
| `recovery` | An operator-selected known-good version for future recovery commands. |

A commit stages the proposed config as `candidate`, runs the verify and apply phases across the subsystems, and promotes `candidate` to `active` only after the runtime reload succeeds. On success, the old `active` becomes `rollback`. On failure, `candidate` is cleared and `active` is left unchanged, so the running config never reflects a partially applied change. The transaction is gated on the store: if the versioned config cannot be persisted, the commit does not proceed. On boot, a stale `candidate` left by a crash is ignored and cleaned up, and the daemon loads `active`.

Shutting the daemon down while a transaction runs cancels the transaction first and waits for it to unwind, up to 3 seconds, before any plugin connection closes. A closed connection is indistinguishable from a crashed plugin, so closing first made the orchestrator elect a rollback and restart plugins the same shutdown was about to kill. That path emitted a burst of WARN lines saying plugins had crashed when none had. A transaction cancelled for shutdown emits no abort and no rollback, because there is no running system left to restore. Every other cancellation still rolls back, including a reload that exceeds its own 30-second deadline.

A version's timestamp is its storage key, and that key has millisecond resolution, so two backups taken inside the same millisecond used to be two writes to one key: the second silently replaced the first and the operator lost a rollback point with nothing logged. The editor now tracks the last stamp it issued and forces the next one strictly later. The uniquing is done by the caller rather than by the storage layer on purpose, because pointers are written naming an exact stamp, and a storage layer that silently moved a stamp would leave those pointers dangling.

## Schema evolution

Committed config versions carry a schema version stamp tied to the Ze release that wrote them. When the daemon loads a config written by a newer release, downgrade recovery prunes fields the running schema does not recognize rather than rejecting the whole file, so an older binary can still come up on a config that a newer binary produced.

## Archive destinations

Named archive blocks under `system { archive { } }` copy every committed config to an external destination. Each block has its own trigger, filename format, and timeout.

```text
system {
    host   router1;
    domain dc1.example.com;

    archive local-backup {
        location file:///var/backups/ze;
        trigger  commit;
    }

    archive offsite {
        location  https://archive.example.com/configs;
        trigger   daily;
        on-change true;
        timeout   10s;
        filename  "{host}-{date}-{time}";
    }
}
```

## The fields

| Field | Default | Description |
|---|---|---|
| `location` | required | Destination URL. `file://`, `http://`, or `https://`. |
| `trigger` | `manual` | When to archive: `commit`, `manual`, `daily`, `hourly`. |
| `filename` | `{name}-{host}-{date}-{time}` | Filename format with token substitution. |
| `timeout` | `30s` | HTTP upload timeout, a positive Go duration such as `30s` or `2m`. |
| `on-change` | `false` | Time-based triggers only: skip the upload if the config is unchanged since the last archive. |

`ze config validate` and every commit check each archive entry: a `location` whose scheme is not `file`, `http` or `https` (or that has none) is refused, and so is a `timeout` that is not a Go duration above zero. Each refusal names the entry and the accepted forms, never echoes a URL's password, and an invalid `timeout` is refused rather than replaced by `30s`.

## Pruning old archives

`system { commit-revisions N; }` caps the number of archive files a `file://` location keeps. It is a `system` leaf, so one value applies to every archive block.

```text
system {
    host router1;
    commit-revisions 20;
    archive local {
        location file:///var/backups/ze;
        trigger commit;
    }
}
```

| Rule | Detail |
|---|---|
| Range | 0 to 1000. The default 0 keeps every file. |
| When | After each successful write by an archive block: an editor commit, `ze config archive <name>`, and each `daily` or `hourly` archive, the boot archive included. |
| What counts | Files in the block's `file://` directory whose whole name matches the block's filename format plus `.conf` (`{date}` as 8 digits, `{time}` as 6, every other token as its value). Subdirectories and files of another name are not counted. |
| What goes | The files with the oldest modification time, until the count is down to the cap; ties go in name order. |
| Failure | An unreadable directory or a file that cannot be removed is reported as an error of the archive block for a commit or `ze config archive`, and, for a scheduled archive, as a log warning and an event in `ze show errors`, both under `doctor-archive-scheduled-failed`. The copy just written stays. |
| HTTP | An `http://` or `https://` location is never pruned; the receiving server decides what to keep. |

Two blocks writing to the same directory with the same filename format share one count. Put `{archive}` in the format to give each block its own.

## Location schemes

**`file:///path`** writes to the local filesystem. Parent directories are created as needed. Files are written with `0600` permissions. Use absolute paths: Go's URL parser does not handle `file://./relative` correctly.

**`http://host/path`** and **`https://host/path`** POST the config as `text/plain`. The filename goes in the `X-Archive-Filename` header. Any HTTP 2xx response is treated as success.

An HTTP or HTTPS upload follows no redirect, to the same host included. The upload carries the whole config with its reversible `$9$` secrets, so it goes only to the location the config names, never to one a server answers with. When the server answers a 3xx with a `Location`, the upload fails with an error that names the status and that `Location` (any password redacted), and ends with the command that configures it:

```text
archive offsite: the archive server at https://archive.example.com/configs answered HTTP 308, a redirect to https://backup.example.com/configs, and Ze did not follow it
the upload carries the whole config with its reversible $9$ secrets, so Ze sends it only to the location you configured, never to one a server names
fix: set system archive offsite location https://backup.example.com/configs
```

Run that command only when you trust the server the redirect names. `ze doctor` probes each HTTP or HTTPS location the same way and reports one that redirects as `doctor-archive-redirected`, with the same fix.

### When a scheduled archive fails

A scheduled archive has no command to answer, so its failure is reported in two places: a warning in the log, and an error event in `ze show errors` that the recent-events row of `ze show doctor` also lists. Both carry the code `doctor-archive-scheduled-failed`, the archive block (or `config` when the config file could not be read), the error, and the command that fixes it: `ze config validate <file>` for a config that could not be read or parsed, and `ze config archive <name>` for a copy that could not be written or old copies that could not be removed. The next scheduled run tries again.

## Triggers

`commit` fires after every editor commit. The archive is unconditional: the `on-change` flag is ignored for commit triggers.

`manual` fires only when you run `ze config archive <name> <file>` from the CLI.

`daily` fires every 24 hours from daemon start. It fires once on daemon boot regardless of `on-change` (to establish a baseline), and every 24 hours thereafter. Subsequent fires respect `on-change` when it is set.

`hourly` works the same way, every hour.

**Shutdown and reload drain.** When the daemon shuts down or reloads its configuration, it cancels future scheduled archive runs and waits for any in-flight configuration read or archive upload to finish (honoring each block's `timeout`) before closing the store or starting the replacement scheduler.

## Filename tokens

```text
{name}     The config file basename without extension (router)
{host}     The system.host value (router1)
{domain}   The system.domain value (dc1.example.com)
{date}     YYYYMMDD (20260329)
{time}     HHMMSS (143045)
{archive}  The archive block name (local-backup)
```

The `.conf` extension is always appended. The default format produces a filename like `router-router1-20260329-143045.conf`.

## Manual archive

```bash
ze config archive <name> <config-file>
```

The `<name>` must match a named block under `system { archive { } }`. The command parses the config, extracts the settings for the block, and uploads. Reading from stdin is supported with `-` as the config file argument.

```bash
ze config archive local-backup router.conf
cat router.conf | ze config archive offsite -
```

If the named block does not exist, the command prints the available archive names and exits with code 1.

## Editor integration

When the editor starts, it reads the archive blocks from the config. Blocks with `trigger commit` are wired into the editor's commit path. After every successful commit, the editor archives the config content to every `trigger commit` destination in parallel.

Archive errors during commit are non-fatal. The commit succeeds and the editor reports the number of archive failures in the status line. Other trigger types (`manual`, `daily`, `hourly`) are not fired by the editor: the daemon's background scheduler fires them.

Adding a new archive block during an editing session requires restarting the editor for the block to take effect.

## Change detection

For time-based triggers with `on-change true`, Ze tracks config changes with SHA-256 hashes in memory. Each named archive block has its own hash. The first check after daemon start always reports "changed" (no baseline yet), so the boot archive fires unconditionally. Subsequent checks compare the current config hash against the last archived hash and skip the archive when unchanged.

The tracker resets on daemon restart because the hashes are in-memory only.

## System identity

The `system { host; domain; }` block provides values used in archive filenames and elsewhere. Both fields support `$ENV` variable expansion.

```text
system {
    host   $HOSTNAME;
    domain $DOMAIN;
}
```

If the environment variable is empty or unset, the literal string is kept (`$HOSTNAME` stays as `$HOSTNAME`). When `host` is not configured, it defaults to the machine's host name (`os.Hostname()`), or `unknown` when that cannot be read.

## Example: local backup on every commit plus hourly central

```text
system {
    host edge-01;
    archive local {
        location file:///var/backups/ze;
        trigger  commit;
    }
    archive central {
        location  https://hub.example.com/configs;
        trigger   hourly;
        on-change true;
    }
}
```

The local backup fires on every commit, unconditionally. The central server receives an hourly copy that is skipped when nothing has changed. Manual archives to either destination work too: `ze config archive local edge-01.conf`.

## See also

- [Editor workflow](editor-workflow) for the `rollback` command and `commit confirmed`.
- [Overview](overview) for the surrounding commit model.
- [Backup and restore](backup-and-restore) for backing up and restoring the whole store (including restoring saved IRR prefix lists and firewall DNS answers on single-config restores), offline or on a running router.
- [In-tree archive guide](https://github.com/ze-software/ze/blob/main/docs/guide/config-archive.md) for the full reference.

> Adapted from [main/docs/guide/config-archive.md](https://github.com/ze-software/ze/blob/main/docs/guide/config-archive.md).
