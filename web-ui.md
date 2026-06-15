> **Pre-Alpha.** This page describes behavior that may change.

The web UI is the same engine as the CLI with a different surface. It reads and writes the same config tree, runs the same YANG validators, and uses the same user database. This is the long version of the [Web UI tour](web-ui-tour).

![Ze Web UI](images/web-ui.png)

## Starting the server

The web server is part of the Ze daemon. You enable it from the command line or in the config.

```bash
ze start --web 3443
```

```text
environment {
    web {
        enabled true;
        server main {
            ip   0.0.0.0;
            port 3443;
        }
    }
}
```

When no certificate is configured, Ze generates an ECDSA P-256 self-signed certificate on first start, with SANs for localhost, `127.0.0.1`, `::1`, and the listen address. Put a real certificate in front of the port before you expose it.

The `--insecure-web` flag turns off authentication and forces the listener back to `127.0.0.1`. It exists for development. Do not use it on a public interface.

## Authentication

The web server uses the same user database as the SSH CLI. You can log in two ways.

Browser sessions go through `/login`. On success, Ze sets a `ze-session` cookie that is `Secure`, `HttpOnly`, and `SameSite=Strict`. Each user has at most one active session: logging in from a second browser invalidates the first.

API clients use HTTP Basic. Send `Accept: application/json` (or append `?format=json` to the URL) and Ze authenticates the request without creating a session.

```bash
curl -k -u admin:password https://localhost:3443/show/bgp/?format=json
```

Every authenticated response carries the security headers you would expect: HSTS (`max-age=63072000`), `Content-Security-Policy: default-src 'self'`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, and `Cache-Control: no-store`.

## URL scheme

The URL pattern is verb-first and three-tier.

| Tier | Pattern | Method | Description |
|---|---|---|---|
| View | `/show/<yang-path>` | GET | Read-only config tree view. |
| View | `/monitor/<yang-path>` | GET | Same as `/show` with auto-polling. |
| Config | `/config/edit/<path>` | GET | Editable config tree. |
| Config | `/config/set/<path>` | POST | Set a leaf value. |
| Config | `/config/add/<path>` | POST | Create a list entry. |
| Config | `/config/delete/<path>` | POST | Delete a leaf value. |
| Config | `/config/add-form/` | GET | Add new entry overlay form. |
| Config | `/config/changes` | GET | Commit bar HTML with pending change count. |
| Config | `/config/commit/` | GET/POST | Diff and commit. |
| Config | `/config/discard/` | POST | Discard pending changes. |
| Config | `/config/compare/` | GET | Compare pending against committed. |
| Config | `/config/diff` | GET | Diff modal with content. |
| Config | `/config/diff-close` | GET | Closed diff modal (empty state). |
| Fragment | `/fragment/detail` | GET | HTMX fragment for detail panel. |
| SSE | `/events` | GET | SSE endpoint for real-time config change notifications. |
| Admin | `/admin/<yang-path>` | GET/POST | Administrative commands. |
| Auth | `/login` | POST | Login (no auth). |
| Static | `/assets/` | GET | CSS, JS, images (no auth). |

`/` redirects to `/show/`.

## Navigation

The left panel is a Finder-style column browser, the kind macOS users will recognise. You click into a container, a new column slides in to the right, and you keep going until you hit a leaf or a list. Three columns are visible at a time, scrolling horizontally as you go deeper.

Named containers (lists with YANG keys, like `peer` and `group`) appear above unnamed ones (`local`, `timer`), separated by a horizontal rule. Lists with `unique` constraints render as a table in the detail panel, with the key and unique fields as columns. You rename, edit, and delete entries inline. The `+ new` button under every list opens a server-rendered form, with YANG types validated before the entry is created.

When you are inside a list entry, the detail panel shows a context heading at the top (`PEER upstream`) so you do not need the breadcrumb to know where you are.

## Editing, diffing, committing

Each authenticated user gets an independent draft session. Your edits are tracked per user and never affect other users until you commit.

Text and number fields auto-save one second after you stop typing, in addition to saving on blur and Enter. The commit bar at the bottom of the page tracks the count of pending changes. Click "Review and Commit" to see a diff and either commit or discard.

Conflicts with another user are detected at commit time. The conflict report names the paths and shows both your value and the other user's value. You resolve them and try again.

If a colleague commits while you have the page open, a Server-Sent Events stream pushes a notification banner with their username and a Refresh button. The SSE broker supports up to 100 concurrent clients.

The editor manager allows up to 50 concurrent draft sessions. Idle sessions (no activity for one hour) are evicted when capacity is reached.

## The CLI bar

Every page has a CLI bar at the bottom that takes the same grammar as the SSH shell. The bar carries the current URL path as context, so a `set` or `delete` runs against whatever you are looking at. Tab completion is context-aware: at `/show/bgp/peer/upstream/`, typing `set ` and Tab offers the children of that peer entry, not root-level items.

| Command | Effect |
|---|---|
| `edit <path>` | Navigate to a config path. |
| `set <leaf> <value>` | Set a value at the current context. |
| `delete <leaf>` | Delete a value at the current context. |
| `show [path]` | Display config text at the current or given path. |
| `top` / `up` | Navigate to root or up one level. |
| `commit` / `discard` | Apply or abandon pending changes. |
| `who` | List active web editing sessions. |
| `help` | List available commands. |

There is also a terminal mode for when you want a scrollback shell in the browser.

## Admin command tree

The `/admin/` tree exposes administrative RPCs through the same finder-style column navigation as the config tree. GET renders the navigation and command forms; POST executes the command. The tree is derived from the `ze-bgp-api` YANG RPCs.

| Group | Subcommands |
|---|---|
| `peer` | `list`, `show`, `summary`, `capabilities`, `statistics`, `add`, `remove`, `teardown`, `clear-soft`, `flush` |
| `route` | `update`, `borr`, `eorr`, `raw` |
| `cache` | `list`, `retain`, `release`, `expire`, `forward` |
| `system` | `commit`, `subscribe`, `unsubscribe`, `events` |

Leaf commands (those with no sub-commands) render a parameter form in the detail panel. POST to `/admin/<group>/<command>` executes the command and returns the result.

## Workbench V2 (default)

The Workbench is now the default web UI. It provides:

- **Two-level navigation**: top bar for domains (Dashboard, BGP, Config, System, Specs), sidebar for sub-pages.
- **Dashboard**: hostname, uptime, version, memory usage at a glance. Live BGP summary data and SSE log stream.
- **Domain pages**: per-peer detail with capabilities, statistics, flush, and teardown controls. Configured interfaces with canonical kernel types.
- **Integrated CLI page**: full terminal-mode CLI in the browser.
- **Structured log viewer**: parses and displays JSON log output with filtering.
- **Theme**: unified CSS custom properties, switchable at runtime.

The previous Finder-style UI is still accessible by setting `ZE_WEB_UI=finder`. The `--web-only` flag on `ze cli` launches the daemon with only the web UI (no interactive CLI session).

## See also

- [Web UI tour](web-ui-tour) for the five-minute version.
- [CLI](cli) for the same operations through SSH.
- [Configuration overview](overview) for the model both surfaces share.

> Adapted from [main/docs/features/web-interface.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/features/web-interface.md) and [main/docs/guide/web-interface.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/web-interface.md).
