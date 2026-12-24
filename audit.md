> **Pre-Alpha.** This page describes behavior that may change.

Ze keeps a local structured audit log for operator actions that change state or fail authentication. The log is append-only from the operator's point of view: there is a query command, but no command to delete or truncate records.

## What is recorded

The audit trail covers config commit, discard, download and upload, daemon reload, PKI private-key export, interactive sessions, and failed authentication across SSH, web, REST, gRPC, gNMI, looking glass, MCP, CLI, and system surfaces.

| Action | Surfaces |
|--------|----------|
| `config-commit` | SSH/CLI config editor, web config editor (including web terminal `commit confirmed` and CLI bar `commit now`), REST config sessions, gRPC config sessions, gNMI Set (audited under the authenticated username in `auth-mode user`, or `api` in `auth-mode secret`, never a hardcoded `"gnmi"` actor) |
| `config-discard` | SSH/CLI config editor, web config editor (the Discard button, the web terminal and the CLI bar, `discard <path>` included), REST config sessions, gRPC config sessions. A `rollback` in the SSH editor or the web terminal also writes one |
| `config-download` | web `GET /config/download` |
| `config-upload` | web `POST /config/upload`, once the uploaded config is applied |
| `daemon-reload` | SIGHUP, and `request reload` through the daemon on any surface |
| `data-key-change` | `delete data key` and `update data key` through the daemon on any surface, which `ze data rm` and `ze data write` also send while ze runs |
| `data-config-import` | `update data config` through the daemon on any surface, which `ze data import` also sends while ze runs. The detail holds the name and the placeholder in place of the content |
| `pki-private-key-export` | `show pki certificate bundle pem confirm \| limit name <name>` through the daemon on any surface. Records `success`, `denied` (authorization refusal or missing `confirm`), and `error` outcomes with redacted command detail and zero private-key bytes. Public-only `show pki certificate pem \| limit name <name>` and `show pki local-ca pem` do not trigger this action |
| `session-start`, `session-end` | An interactive session a command opens through the daemon. The end record holds the exit status, the duration, the byte counts and the reason it ended. Neither holds what was typed or shown |
| `auth-fail` | SSH, web, REST, gRPC, gNMI (`gnmi`), looking glass (`looking-glass`), MCP. Records the attempted username for named-user logins and an empty actor for shared-secret refusals; password and secret bytes are never written to the audit log |

Each entry carries `timestamp`, `actor`, `remote-addr`, `surface`, `action`, `detail`, and `outcome` fields. The `detail` field carries the config diff for commit and discard records when Ze has one.

The web terminal's `commit confirmed` and the CLI bar's `commit now` each record one `config-commit` entry after publication, carrying the path-qualified, secret-masked diff shown before committing. A refused commit keeps the pending changes and writes no commit entry.

An ordinary daemon command records an entry only when it succeeds. Commands that register `RequireExplicitAuthz` (such as `pki-private-key-export`) also record `denied` when authorization or mandatory argument checks refuse the request, and `error` when the handler fails. In every case, `detail` holds only the redacted command line with credential values, `content` payloads, and any private-key PEM blocks replaced by `<redacted>`.

A discard record's `detail` lists only the changes that discard dropped. `discard <path>` keeps your changes outside that path, so they are not in its record; they appear in the commit record that later applies them. One exception: the SSH editor's diff lines carry no path, so when two places hold the same pending line and `discard <path>` drops one of them, the SSH record can also name the line you kept. The web records are exact.

A discard with nothing pending still writes a record, with an empty `detail`, on every surface, so the trail shows every discard an operator ran. A rollback record's `detail` is the rollback itself (the command in the web terminal, `rollback <backup>` in the SSH editor), a download record's is the file name, and an upload record's is `uploaded configuration`.

Secrets never reach a record. A command that assigns a leaf the schema marks as secret is masked before it is written to an audit record, to command accounting, to the dispatcher's refusal message, or to the CLI session transcript on disk: the whole value becomes `/* SECRET-DATA */`, quoted words included. A `set` whose path the schema cannot resolve is masked in full after `set`, so an unknown path cannot leak a value either. Only the recorded copy changes; the command itself runs with the original arguments.

A value refusal does not echo a credential either: when a daemon command refuses the value after a credential keyword (a password, or the base64 `content` of a data command), the refusal quotes the placeholder and its fix line writes the placeholder in place of that token.

## Storage

When Ze starts from a real config file, the audit log is stored next to that file in two files, one JSON object per line. Only the user Ze runs as can read them, and the records survive a restart.

| File | Holds | Keeps |
|------|-------|-------|
| `<config-base>.audit.jsonl` | Every record except refused logins | The newest 10,000 |
| `<config-base>.audit-refused.jsonl` | Refused logins (`auth-fail`) | Up to 1,000 |

`show audit` answers from both, in time order. No setting changes how many records are kept. For stdin configs (`ze -`) and web-only test mode, both are kept in memory only.

A refused login is the one record a client can cause without logging in, so it has limits of its own and never pushes out the record of who changed what. Ze lists at most 20 refused logins a minute for each surface, and counts the rest in the `detail` of the last one listed. When the refused-logins file is full, Ze drops the oldest entry of the surface that has the most. See [Authorization](authorization#refused-login-limits) for the limit on the logins themselves.

If Ze cannot read a line of the first file, it does not start, so that no record of a change is lost without notice. If it cannot read a line of the refused-logins file, it keeps the lines it can read, saves the damaged file as `<config-base>.audit-refused.jsonl.damaged-<time>`, and starts.

The records stay on the router. Ze does not send them to another machine, so an administrator who can write the router's files can also change them. Copy both files elsewhere to keep them longer.

Each record that Ze lists rewrites its file. When a write fails (a full disk, a directory ze cannot write), the action still goes ahead and the record stays in memory. `show doctor` reports `doctor-audit-record-failed` with the file, the error, the time and how many writes failed, whichever surface wrote. The next write that lands rewrites the file with every record still held, and the finding clears.

## Querying

Use `show audit` from the daemon CLI, or `ze show audit` from the shell. The response is structured data with `entries` and `count`. Each filter is a pipe, and filters can be combined.

| Filter | Argument | Meaning |
|--------|----------|---------|
| `limit action` | action name | Restrict to one action, for example `config-commit`. |
| `limit actor` | username | Restrict to one actor. |
| `limit surface` | surface name | Restrict to one surface, for example `web`. |
| `limit since` | RFC 3339 timestamp | Only entries at or after this time. |
| `limit until` | RFC 3339 timestamp | Only entries before this time. |
| `limit operation` | operation ID | Only the entries of one operation. |
| `first` | number | Limit the number of returned entries. |

```text
ze show audit
ze show audit '|' limit action config-commit
ze show audit '|' limit actor alice
ze show audit '|' limit surface web '|' first 20
ze show audit '|' limit since 2026-05-24T10:00:00Z '|' limit until 2026-05-24T11:00:00Z
```

Quote the pipe in a shell. Time filters use RFC 3339 timestamps.

## Fleet audit trail (Experimental)

Fleet management is experimental and post-release. A Ze hub keeps a centralized, append-only fleet audit log in its live ZeFS store recording device connections, configuration delivery, divergence decisions, and offline fleet disable/enable receipts. Inspect it with `show fleet audit` on the hub; per-device authorization checks `show fleet device | limit name <device>` before applying the filters `| limit device`, `| limit type`, `| limit since` and `| limit until`. See [Fleet](fleet) for retention settings, per-device authorization, and doctor codes.

## See also

- [Authorization](authorization)
- [Fleet](fleet)
- [Health Checks](health-checks)
- [Production Diagnostics](production-diagnostics)

> Adapted from [main/docs/guide/audit.md](https://github.com/ze-software/ze/blob/main/docs/guide/audit.md).
