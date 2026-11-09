> **Pre-Alpha.** This page describes behavior that may change.

Ze keeps a local structured audit log for operator actions that change state or fail authentication. The log is append-only from the operator's point of view: there is a query command, but no command to delete or truncate records.

## What is recorded

The audit trail covers config commit, discard, download and upload, daemon reload, and failed authentication across SSH, web, REST, gRPC, MCP, CLI, and system surfaces.

| Action | Surfaces |
|--------|----------|
| `config-commit` | SSH/CLI config editor, web config editor, REST config sessions, gRPC config sessions |
| `config-discard` | SSH/CLI config editor, web config editor (the Discard button, the web terminal and the CLI bar, `discard <path>` included), REST config sessions, gRPC config sessions. A `rollback` in the SSH editor or the web terminal also writes one |
| `config-download` | web `GET /config/download` |
| `config-upload` | web `POST /config/upload`, once the uploaded config is applied |
| `daemon-reload` | SIGHUP and `daemon reload` command dispatch |
| `auth-fail` | SSH, web, REST, gRPC, MCP |

Each entry carries `timestamp`, `actor`, `remote-addr`, `surface`, `action`, `detail`, and `outcome` fields. The `detail` field carries the config diff for commit and discard records when Ze has one.

A discard record's `detail` lists only the changes that discard dropped. `discard <path>` keeps your changes outside that path, so they are not in its record; they appear in the commit record that later applies them. One exception: the SSH editor's diff lines carry no path, so when two places hold the same pending line and `discard <path>` drops one of them, the SSH record can also name the line you kept. The web records are exact.

A discard with nothing pending still writes a record, with an empty `detail`, on every surface, so the trail shows every discard an operator ran. A rollback record's `detail` is the rollback itself (the command in the web terminal, `rollback <backup>` in the SSH editor), a download record's is the file name, and an upload record's is `uploaded configuration`.

Secrets never reach a record. A command that assigns a leaf the schema marks as secret is masked before it is written to an audit record, to command accounting, to the dispatcher's refusal message, or to the CLI session transcript on disk: the whole value becomes `/* SECRET-DATA */`, quoted words included. A `set` whose path the schema cannot resolve is masked in full after `set`, so an unknown path cannot leak a value either. Only the recorded copy changes; the command itself runs with the original arguments.

## Storage

When Ze starts from a real config file, the audit log is disk-backed and stored next to that file as `<config-base>.audit.jsonl`, one JSON object per line. The records survive a restart, so the evidence stays available.

For stdin configs (`ze -`) and web-only test mode, Ze uses memory-only storage. The in-memory query cache keeps the newest records up to a retention limit set in code. The default is 10,000 entries, with accepted bounds from 100 to 100,000.

## Querying

Use `show audit` from the daemon CLI, or `ze show audit` from the shell. The response is structured data with `entries` and `count`. Filters can be combined.

| Filter | Argument | Meaning |
|--------|----------|---------|
| `action` | action name | Restrict to one action, for example `config-commit`. |
| `actor` | username | Restrict to one actor. |
| `surface` | surface name | Restrict to one surface, for example `web`. |
| `since` | RFC 3339 timestamp | Only entries at or after this time. |
| `until` | RFC 3339 timestamp | Only entries before this time. |
| `count` | number | Limit the number of returned entries. |

```text
ze show audit
ze show audit action config-commit
ze show audit actor alice
ze show audit surface web count 20
ze show audit since 2026-05-24T10:00:00Z until 2026-05-24T11:00:00Z
```

Time filters use RFC 3339 timestamps.

## See also

- [Authorization](authorization)
- [Health Checks](health-checks)
- [Production Diagnostics](production-diagnostics)

> Adapted from [main/docs/guide/audit.md](https://github.com/ze-software/ze/blob/main/docs/guide/audit.md).
