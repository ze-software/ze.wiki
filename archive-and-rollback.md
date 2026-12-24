> **Pre-Alpha.** This page describes behavior that may change.

Every committed configuration in Ze is kept. Rollback is not a best-effort undo against the last edit: it is a restore from a structured archive that retains every committed revision indefinitely. In addition, Ze can copy each committed config to external destinations (local filesystem, HTTPS endpoint) on a trigger, so your config history survives a daemon restart or a disk failure.

## Listing and diffing revisions

```bash
ze config history config.conf           # List revisions
ze config diff 3 config.conf            # Diff revision 3 against the current file
ze config diff old.conf new.conf        # Diff two files
ze config rollback 3 config.conf        # Restore revision 3
```

Inside the editor, `show | history` lists the revisions and `rollback <N>` takes a number from that list. In an editing session it loads that revision into your draft: check it with `show | compare`, then `commit now`. The first entry can be the configuration that already runs, so read the list before you pick a number.

## Transaction pointers

Each commit is transactional. Ze stores every committed config as an immutable, timestamped version in the `database/` store and tracks the current state with named pointers rather than overwriting a single file. A version's bytes are kept once, under their SHA-256, and every read of a version checks that hash, so a corrupted history entry is reported rather than served. The store layout, backups and integrity checks are on [Backup and restore](backup-and-restore).

| Pointer | Meaning |
|---|---|
| `active` | The config version that boot and the running daemon consider live. |
| `candidate` | The version staged for the current commit attempt (transient). |
| `rollback` | The previous active version, set after a successful promotion. |
| `recovery` | Operator-selected known-good version for recovery commands. Ze also records the last configuration that really ran on this router for startup rescue. |

A commit stages the proposed config as `candidate`, runs the verify and apply phases across the subsystems, and promotes `candidate` to `active` only after the runtime reload succeeds. On success, the old `active` becomes `rollback`. On failure, `candidate` is cleared and `active` is left unchanged, so the running config never reflects a partially applied change. The transaction is gated on the store: if the versioned config cannot be persisted, the commit does not proceed. On boot, a stale `candidate` left by a crash is ignored and cleaned up, and the daemon loads `active`.

When `ze start` refuses the startup configuration text and runs an earlier configuration instead (`doctor-config-rescue`), commits stay refused and the refused text is left untouched until a corrected configuration is accepted by `ze signal reload`, stored `ze config import`, `ze config rollback`, restore, or fleet hub push. See [Starting and stopping](starting-and-stopping#starting-from-an-earlier-configuration).

Shutting the daemon down while a transaction runs cancels the transaction first and waits for it to unwind, up to 3 seconds, before any plugin connection closes. A closed connection is indistinguishable from a crashed plugin, so closing first made the orchestrator elect a rollback and restart plugins the same shutdown was about to kill. That path emitted a burst of WARN lines saying plugins had crashed when none had. A transaction cancelled for shutdown emits no abort and no rollback, because there is no running system left to restore. Every other cancellation still rolls back, including a reload that exceeds its own 30-second deadline.

A version's timestamp is its storage key, and that key has millisecond resolution, so two backups taken inside the same millisecond used to be two writes to one key: the second silently replaced the first and the operator lost a rollback point with nothing logged. The editor now tracks the last stamp it issued and forces the next one strictly later. The uniquing is done by the caller rather than by the storage layer on purpose, because pointers are written naming an exact stamp, and a storage layer that silently moved a stamp would leave those pointers dangling.

## Schema evolution

Committed config versions carry a stamp that names the Ze release that wrote them. After a downgrade, the active config can hold settings the older binary does not know, and it then fails to load. Ze never drops the unknown fields. When a stored config stamped by a newer release fails to load at boot, Ze recovers an older version instead:

1. It walks the stored history from the newest version and skips every version a newer release wrote.
2. It takes the first version that parses and keeps the router's current local certificate authority.
3. It backs up the config that failed, then makes the accepted version the active one. If you started Ze with an explicit configuration file, it updates that file too.

So a router that comes up after a downgrade runs an older configuration, without the changes you committed on the newer release. Check it with `show config running`. When Ze cannot confirm that the certificate authority is preserved, it reports the cause, leaves the active config in place and does not start: restore the matching CA pair, use the newer binary, or start Ze with a compatible configuration file. A config refused because a value breaks a validation rule is reported, never recovered.

## Archive destinations

Named blocks, written `system { archive <name> { } }`, copy every committed config to an external destination. Each block has its own trigger, filename format, and timeout.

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
| `location` | required | Destination URL: `file://`, `https://`, or loopback `http://` (`127.0.0.1`, `::1`, `localhost`). URL userinfo (`user:pass@`) is refused. |
| `username` | (none) | Optional HTTP Basic username (1..255 chars; no `:` or control chars, RFC 7617 Section 2). Stored, shown, and archived in clear; put a single secret in `password` instead. Ignored on `file://`. |
| `password` | (none) | Optional HTTP Basic password (`ze:sensitive`, 1..4096 chars; no control chars, colons allowed). Stored `$9$`-encoded on disk, in `ze config fmt`, gNMI Get, and archived copies; masked as `/* SECRET-DATA */` in `ze config show`, `show config running`, and the web UI. Ignored on `file://`. |
| `trigger` | `manual` | When to archive: `commit`, `manual`, `daily`, `hourly`. |
| `filename` | `{name}-{host}-{date}-{time}` | Filename format with token substitution. |
| `timeout` | `30s` | HTTP upload timeout, a positive Go duration such as `30s` or `2m`. |
| `on-change` | `false` | Time-based triggers only: skip the upload if the config is unchanged since the last archive. |

`ze config validate`, commit, reload, and the uploader check each archive entry strictly:

- `location` is refused if its scheme is not `file`, `https`, or loopback `http` (`127.0.0.1`, `::1`, `localhost`), if it has no host for HTTP(S), or if it carries any URL userinfo (`user:pass@`, `secret@`, etc.; the refusal redacts userinfo and directs you to `username` and `password`).
- `username` and `password` enforce RFC 7617 Section 2 (no control characters; no `:` in `username`). Refusals never echo `password`.
- An invalid `timeout` is refused rather than replaced by `30s`.

At daemon startup (`ze start`), `system/archive[*]` is registered as a start-time service block so a legacy invalid archive entry already on disk never blocks boot. Ze isolates only that entry under `doctor-service-not-started`, keeps healthy sibling archive destinations backing up the accepted running configuration (omitting the excluded block and reporting its name), and leaves the original file on disk untouched for repair. `ze doctor` reports invalid entries individually under `doctor-archive-invalid` without probing them.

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

**`file:///path`** writes to the local filesystem atomically. Parent directories are created as needed. Files are written with `0600` permissions. Use absolute paths: Go's URL parser does not handle `file://./relative` correctly.

**`https://host/path`** (required for all remote HTTP uploads) and loopback **`http://127.0.0.1/path`** (`127.0.0.1`, `::1`, or `localhost` only) POST the config as `text/plain` with the filename in `X-Archive-Filename` and, when `username` or `password` is set, `Authorization: Basic` on the non-redirecting archive client. Any HTTP 2xx response is treated as success. Remote plain `http://` uploads are refused.

Every archived copy (local `file://`, HTTP(S) POST body, and `config:archive` bus events) serializes every `ze:sensitive` leaf in `$9$` form so cleartext passwords never reach disk or archive bodies.

An HTTP or HTTPS upload follows no redirect, to the same host included. The upload carries the whole config with its reversible `$9$` secrets, so it goes only to the location the config names, never to one a server answers with. When the server answers a 3xx with a `Location`, the upload fails with an error that names the status and that `Location` (any userinfo redacted), and ends with the command that configures it:

```text
archive offsite: the archive server at https://archive.example.com/configs answered HTTP 308, a redirect to https://backup.example.com/configs, and Ze did not follow it
the upload carries the whole config with its reversible $9$ secrets, so Ze sends it only to the location you configured, never to one a server names
fix: set system archive offsite location https://backup.example.com/configs
```

Run that command only when you trust the server the redirect names. `ze doctor` probes each valid HTTP or HTTPS location with an unauthenticated `HEAD` request and reports one that redirects as `doctor-archive-redirected`, with the same fix.

### When a scheduled archive fails

A scheduled archive has no command to answer, so its failure is reported in two places: a warning in the log, and an error event in `ze show errors` that the recent-events row of `ze show doctor` also lists. Both carry the code `doctor-archive-scheduled-failed`, the archive block (or `config` when the config file could not be read), the error, and the command that fixes it: `ze config validate <file>` for a config that could not be read or parsed, and `ze config archive <name>` for a copy that could not be written or old copies that could not be removed. The next scheduled run tries again.

## Triggers

`commit` fires after every editor commit. The archive is unconditional: the `on-change` flag is ignored for commit triggers.

`manual` fires only when you run `ze config archive <name>` from the CLI.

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
ze config archive <name>
```

The `<name>` must match a named block under `system { archive { } }` in the running daemon's active configuration. The CLI sends `request config archive <name>` over SSH, and the daemon selects the backup source itself (the active stored configuration, the explicit `-f <file>` path, or the accepted running snapshot if a legacy invalid archive block was excluded at boot; stdin starts are refused).

```bash
ze config archive local-backup
ze config archive offsite
```

The command takes the destination name alone. A config file named after it is refused with exit code 2.

If the named block does not exist, the command prints the available valid archive names and exits with code 2. If the named block is invalid or was excluded at startup, it reports its redacted validation error.

## Editor integration

When the editor starts, it reads the archive blocks from the config. Blocks with `trigger commit` are wired into the editor's commit path. After every successful commit, the editor archives the config content to every `trigger commit` destination in parallel.

Archive errors during commit are non-fatal. The commit succeeds and the editor reports the number of archive failures in the status line. Other trigger types (`manual`, `daily`, `hourly`) are not fired by the editor: the daemon's background scheduler fires them.

Adding a new archive block during an editing session requires restarting the editor for the block to take effect.

## Change detection

For time-based triggers with `on-change true`, Ze tracks config changes with SHA-256 hashes in memory. Each named archive block has its own hash. The first check after daemon start always reports "changed" (no baseline yet), so the boot archive fires unconditionally. Subsequent checks compare the current config hash against the last successfully archived hash and skip the archive when unchanged. A failed delivery does not update the baseline, so the next scheduled tick retries.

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

## Example: local backup on every commit plus authenticated hourly central

```text
system {
    host edge-01;
    archive local {
        location file:///var/backups/ze;
        trigger  commit;
    }
    archive central {
        location  https://hub.example.com/configs;
        username  "backup";
        password  "s3cret";
        trigger   hourly;
        on-change true;
    }
}
```

The local backup fires on every commit, unconditionally. The central server receives an hourly copy over HTTPS with HTTP Basic authentication (`password` is stored `$9$`-encoded on disk and in archived copies, and masked in `show` output), skipped when nothing has changed. Manual archives to either destination work too: `ze config archive local` or `ze config archive central`.

## See also

- [Editor workflow](editor-workflow) for the `rollback` command and `commit confirmed`.
- [Overview](overview) for the surrounding commit model.
- [Backup and restore](backup-and-restore) for backing up and restoring the whole store (including restoring saved IRR prefix lists and firewall DNS answers on single-config restores), offline or on a running router.
- [In-tree archive guide](https://github.com/ze-software/ze/blob/main/docs/guide/config-archive.md) for the full reference.

> Adapted from [main/docs/guide/config-archive.md](https://github.com/ze-software/ze/blob/main/docs/guide/config-archive.md).
