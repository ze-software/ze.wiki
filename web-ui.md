> **Pre-Alpha.** This page describes behavior that may change.

The web UI is the same engine as the CLI with a different surface. It reads and writes the same config tree, runs the same YANG validators, and uses the same user database. This is the long version of the [Web UI tour](web-ui-tour).

![Ze Web UI](images/web-ui.png)

## Starting the server

The web server is part of the Ze daemon. You enable it from the command line or in the config.

```bash
ze start --web 3443
ze start --web-only
ze start --web 3443 --insecure-web
```

```text
environment {
    web {
        enabled true;
        ui-mode finder;
        server main {
            ip   0.0.0.0;
            port 3443;
        }
    }
}
```

`ze start --web-only` launches only the web UI with no daemon (configuration editing and the offline backup workspace, default port `3443`). The `--insecure-web` flag turns off authentication and forces the listener back to `127.0.0.1` (requires `--web` or `--web-only`). Do not use it on a public interface.

Set `certificate <name>` under `web` (or `ze.web.certificate=<name>`) to serve a `pki { certificate <name> }` entry (leaf and intermediates). The entry must exist: Ze refuses a commit that names an undefined one. When no certificate is configured, Ze generates an ECDSA P-256 self-signed certificate on first start, with SANs for localhost, `127.0.0.1`, `::1`, and the listen address.

### When the web server cannot start

Ze starts even when the web configuration cannot be served, so you can still reach the router to fix it. Only the web server or the breaching address stays down, while Ze logs an error with the fix and reports it in `ze doctor`:

| Startup problem | What `ze start` does | Reported under |
|---|---|---|
| `ze.web.listen` does not parse | The web server does not start, even when `environment web` names addresses | `doctor-service-not-started` |
| `environment web certificate` is not defined in `pki` | `ze start` drops the `environment web` block in memory without rewriting the stored file, and the web server does not start | `doctor-service-not-started` (and `doctor-tls-reference` offline) |
| Named `certificate` cannot be presented (missing `private-key` or unresolved `ze.web.certificate`) | The web server does not start. Ze never falls back to a self-signed certificate | `doctor-tls-reference` |
| An insecure web listener binds a non-loopback address | Only the breaching address stays down while loopback addresses keep running | `doctor-service-not-started` |

A reload carrying any of these problems is refused as a whole, and the running web server keeps its current configuration. `ze config validate` and commit also refuse an undefined `certificate` name.

## Authentication

The web server uses the same operator user database as the [REST/gRPC API](rest-api) and the SSH CLI: one accepted generation of users and authorization policy, published at boot and republished atomically on a successful config reload. SSH is an optional component (build tag `ze_ssh`), and the shared user database does not depend on it: a build with SSH compiled out, or a running config with no `environment { ssh { ... } }` block, still authenticates web logins against the same users. You can log in two ways.

Browser sessions go through `/login`. On success, Ze sets a `ze-session` cookie that is `Secure`, `HttpOnly`, and `SameSite=Strict`. Each user has at most one active session: logging in from a second browser invalidates the first.

API clients use HTTP Basic. Send `Accept: application/json` (or append `?format=json` to the URL) and Ze authenticates the request without creating a session.

After 10 refused logins in a minute from one client, Ze answers HTTP `429` with `Retry-After`, even when the password is right. An open session keeps working. The clients of a reverse proxy on another host share one limit, so set a limit for each client on the proxy.

Both login paths run through the same AAA chain as the SSH CLI, so RADIUS and TACACS+ administrators can sign in to the web UI. Local users remain the fallback, used when the remote servers are unreachable or do not recognise the account.

```bash
curl -k -u admin:password https://localhost:3443/show/bgp/?format=json
```

Every response carries the security headers you would expect: HSTS (`max-age=63072000; includeSubDomains`), `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'`, `X-Frame-Options: DENY`, and `X-Content-Type-Options: nosniff`. An authenticated response adds `Cache-Control: no-store` and `X-Ze-Version`. `X-Ze-Version` carries the release, the git commit, the Go version and the OS. `environment { hide-version true; }` keeps it off every response of the web UI and the looking glass together; the default is `false`. Ze sends no `Server` header at all.

`script-src 'self'` is load-bearing, not decoration. It refuses an inline script and it refuses `Function()`, so no page carries an inline event handler and no htmx attribute uses a bracketed trigger filter. Tests refuse both in any template source, after a filter that the CSP silently dropped turned an Enter-only trigger into a bare keyup and sent one POST per keystroke.

A session lasts 24 hours, and ends earlier if a reload stops declaring the user or changes that user's own password, authorization profiles, or SSH keys. Remove a user or change their password, profiles, or SSH keys and reload, and their open browser tab is refused on its next request with no daemon restart. A reload that changes only other users leaves the session intact. A user authenticated by RADIUS or TACACS+ keeps their session, because the local user list did not grant it and does not end it.

### Restricting client addresses

Add `allow-from` and `deny-from` under `environment web` to choose which client addresses may reach the web UI. Ze closes a refused connection before TLS and counts it in `ze_web_source_refused_total`. A plain commit from the web UI that would exclude your own address is refused: use `commit confirmed`, which rolls back by itself if you lose access. See [source access lists](source-access-lists).

## Role-based access control

A session's authorization profile decides what it can reach. A read-only session (a profile that denies the edit section) is blocked from every configuration-editing surface: the config edit form and the `/admin/` console return `403 Forbidden`, and the edit controls are hidden from the navigation so they are never offered in the first place.

The same authorizer enforces both layers. The route gate that returns the 403 and the handler that would apply a mutation consult one authorizer, so page visibility and mutation enforcement never diverge. Read paths are unaffected: a read-only user still browses the config tree, runs `show` and `monitor`, and downloads the running config.

Deployments with a single admin and no authorization assignments are unaffected: with nothing to enforce, the gate allows edits.

## URL scheme

The URL pattern is verb-first and three-tier.

| Tier | Pattern | Method | Description |
|---|---|---|---|
| View | `/show/<yang-path>` | GET | Editable config tree view using the authenticated user's candidate configuration and active UI mode. |
| View | `/monitor/<yang-path>` | GET | Same as `/show` with auto-polling. |
| Config | `/config/edit/<path>` | GET | Editable config tree preserving the active UI mode (Finder or Workbench) and the authenticated user's candidate configuration. |
| Config | `/config/set/<path>` | POST | Set a leaf value. |
| Config | `/config/add/<path>` | POST | Create a list entry. |
| Config | `/config/rename/<path>` | POST | Rename a keyed list entry. |
| Config | `/config/delete/<path>` | POST | Delete the node named by the `leaf` form field: a leaf, a leaf-list member, a container, a whole list, or one list entry. |
| Config | `/config/add-form/` | GET | Add new entry overlay form. |
| Config | `/config/changes` | GET | Commit bar HTML with pending change count. |
| Config | `/config/commit/` | GET/POST | Diff and commit. |
| Config | `/config/discard/` | POST | Discard pending changes. |
| Config | `/config/compare/` | GET | Compare pending against committed. |
| Config | `/config/diff` | GET | Diff modal with content. |
| Config | `/config/diff-close` | GET | Closed diff modal (empty state). |
| Config | `/config/download` | GET | Download the committed config as a text attachment. |
| Config | `/config/upload` | POST | Replace the whole config from an uploaded file. |
| Config | `/config/recover` | GET/POST | Inspect and discard a corrupt per-user pending change file. |
| CLI | `/cli` | GET/POST | Browser CLI terminal with command streaming, history, and downloads. |
| Backup | `/backups/` | GET/POST | Offline `.zefs` backup workspace, system backup download, and salvage tool. |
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

Text and number fields auto-save one second after you stop typing, in addition to saving on blur and Enter. Enter commits inside the debounce, so three keystrokes and an Enter send one POST, not four. The commit bar at the bottom of the page tracks the count of pending changes. Click "Review and Commit" to see a diff and either commit or discard.

Deleting works on whatever the delete control names, not on leaves alone. The delete button on a list row removes that entry, and the same endpoint takes a leaf, a leaf-list member, a container or a whole list. It dispatches by schema, which is what the list-row button needed: list entries do not live where a leaf lives, so the old leaf-scoped path answered "path not found" and the browser threw the answer away.

Conflicts with another user are detected at commit time. The conflict report names the paths and shows both your value and the other user's value. You resolve them and try again.

If a colleague commits while you have the page open, a Server-Sent Events stream pushes a notification banner with their username and a Refresh button. The SSE broker supports up to 100 concurrent clients.

A refused action raises a toast carrying the status and the message the daemon wrote, and the same message lands in the field or panel the action came from. A request that gets no answer at all raises a different toast: the daemon is unreachable, and nothing was changed. The two cases are told apart on the response, because htmx 4 requests with `fetch` and merges both into one error event.

### Refused values

Every value set from the web (a form field, the add form, the CLI bar and the terminal `set`) is judged when it is set, not at commit, with the checks a config file gets: the YANG enumeration, range, length and pattern, a union's members, and each leaf-list member. The refusal names the setting path and the value, lists the accepted values (each with its one-line help) or the accepted bounds or format, and ends with the command that fixes it:

```text
bgp peer peer1 session capability route-refresh: "requre" is not an accepted value (did you mean require?)
route-refresh accepts only these values:
  enable   Advertise the capability; no enforcement
  disable  Do not advertise the capability; no enforcement
  require  Advertise the capability; refuse the session when the peer does not offer it
  refuse   Do not advertise the capability; refuse the session when the peer offers it
fix: set bgp peer peer1 session capability route-refresh require
```

The same refusal reads the same on the SSH CLI, REST, gRPC and gNMI. A form or the commit modal has no editor position, so its fix is the `set` from the root; the terminal and the CLI bar frame the fix for the position the line was typed at (`top set <full path> ...` for a commit refusal inside a context). The add form judges every field before it creates the entry, so a refused field never leaves a partial entry. A key refused by `rename`, `copy`, `insert`, `activate` or `deactivate` gets that same command, corrected, as its fix. Fix commands quote keys and values that hold spaces or quotes, and mask a secret that follows a refused key.

The editor manager allows up to 50 concurrent draft sessions. Idle sessions (no activity for one hour) are evicted when capacity is reached.

### Graphical editor controls

The graphical YANG editor supports structured editing and inspection beyond single-leaf forms:

- **Collections and blocks.** Multi-word settings and leaf-lists display editable rows with Add, Remove, Move up, Move down, Save, and Clear controls. Leaf-lists support per-member activation, while multi-word settings activate or deactivate as a whole. Freeform blocks render entry-name and value rows, and inline lists show keyed entry links with an add form.
- **Configuration actions and Commit options.** Copy or rename a selected keyed entry, toggle activation, validate the candidate, save drafts, and restore saved revisions into the candidate. **Commit options** applies changes with automatic rollback (`commit confirmed`), and lets the owner confirm or revert from the same panel.
- **Inspect.** View the candidate, running configuration, or saved draft as a tree or `set` commands. Inspect candidate authorship, active or inactive settings, pending changes, and validation issues, or compare the candidate against the running config, saved draft, a saved revision, or another user's changes.
- **Inspect supplied configuration.** Upload or paste configuration text (up to 195,840 bytes, including paired Before/After comparisons) to dump, validate, format, graph, or compare without touching your candidate. Secrets are masked.
- **Import into candidate.** Merge or replace configuration text (up to 4 MiB) from a file or paste into either the configuration root or the selected item. Changes apply only to your candidate until you commit.
- **Editing sessions and Display preferences.** View active sessions and pending change counts (an edit-authorized account can press **Discard session**, which drops only that session's pending changes), and adjust shared editor column and diagnostic display preferences for your account.

## Config download and upload

You can move the whole configuration through the browser. `GET /config/download` streams the committed config as a `ze.conf` text attachment. Any authenticated session may download it, and the download is audit-logged.

`POST /config/upload` replaces the entire configuration from an uploaded file. The upload is validated exactly like a commit: an invalid config is rejected with the validation error (HTTP 400) and nothing is applied. A valid config is applied, the reload fires, and the action is audit-logged. Upload is an edit action, so read-only sessions are refused. The body is capped to reject oversized uploads.

## Secrets never render

No render path prints a value the schema marks `ze:sensitive` or `ze:bcrypt`. One predicate answers "does this leaf hold a secret", and both the display mask and the write guard read it, so the two halves cannot drift apart.

| Surface | What you see |
|---|---|
| The config tree, the diff, the compare view, the download | A secret that holds a value reads as a placeholder. An unset secret stays empty, so the field still reads as unconfigured. |
| The commit diff | A rotated secret is named as a changed path. Neither the old value nor the new one is printed. |
| The CLI bar and the browser CLI | `show` masks secret leaves for authenticated users. The browser CLI acknowledgement of `set` prints `set <leaf> /* SECRET-DATA */` so secret values never return in the response body. |
| Commit, load, upload | A tree carrying the placeholder in a secret leaf is refused, rather than silently resolved. Restore the real value from the edit-authorized raw download, or set it through `plaintext-<name>` or `ze passwd`. |

That last row is the reason the guard reads the same predicate as the mask: a guard narrower than the mask beside it turns the mask into a way to destroy what it protects. A dump-then-upload round trip used to overwrite the stored config with the placeholder.

## The CLI bar

Every page has a CLI bar at the bottom that takes the same grammar as the SSH shell. The bar carries the current URL path as context, so a `set` or `delete` runs against whatever you are looking at. Tab completion is context-aware: at `/show/bgp/peer/upstream/`, typing `set ` and Tab offers the children of that peer entry, not root-level items.

| Command | Effect |
|---|---|
| `edit <path>` | Navigate to a config path. |
| `set [path] <leaf> <value>` | Set a value under the current context. The last token is the value and the one before it the leaf, as in the SSH CLI; quote a value that holds spaces. |
| `delete <path> [member]` | Delete the schema node at the path relative to the current view, or only the named leaf-list member. The rest of the leaf-list and its section stay. |
| `show [path]` | Display config text at the current or given path. |
| `top` / `up` | Navigate to root or up one level. |
| `top <command>` | Run one command as if at the root, whatever it is (`top set ospf router-id 192.0.2.9`, `top show`), and stay where you were unless the command moves you (`top edit ospf`). `top` is read before a pipe is split, so `top show \| format config` shows the root. |
| `commit now` / `discard` | Apply or abandon pending changes. `commit` takes the same subcommands as the SSH editor (`now`, `now force`, `confirmed <N>`, `accept`, `abort`, `verify`). |
| `discard [all \| <path>]` | Drop every pending change, or only those at or under a path (the command a conflict's `fix:` line prints). A path holding none of your changes is refused. Each discard writes a `config-discard` audit record listing what it dropped. |
| `who` | List active web editing sessions. |
| `help` | List available commands. |

### Browser CLI (`/cli`)

The **CLI** link opens `/cli`, a dedicated terminal surface sharing the SSH CLI's configuration editor and command dispatcher.

- **Streaming and downloads.** Registered live monitors stream successive daemon answers into the page (raw streams cap at 4 MiB, interactive views cap at 64 KiB per frame). Interactive monitors such as `run monitor bgp` expose buttons for sorting, row selection, peer detail, and help. **Stop** or Ctrl+C ends a stream. **Download** saves a completed finite or streamed result (up to 4 MiB) using bytes already received without re-running the command. Interactive monitors offer **Current frame snapshot**. Remote `| save <path>` is refused.
- **Persistent masked history.** Command history persists per user and per mode (`config` or `operational`), survives page reloads, masks secrets, and is served via `GET /cli?history=1&mode=config` (or `mode=operational`). Uploaded or pasted configuration payloads never enter history.
- **Secret masking on `set`.** Setting a secret leaf replies with `set <leaf> /* SECRET-DATA */`.

A refused commit answers with the SSH editor's text, listing each error and warning, and names the forced form when only warnings block it. The SSE stream (`/events`) carries to each user alone what the SSH editor's status line would show: the countdown of a `commit confirmed` window or whose window is pending, how a window ended, and that another user's forced commit discarded one of your changes.

### Corrupt pending change file recovery (`/config/recover`)

If a stored per-user change file fails to parse, opening the editor or normal discard stops and names the file without modifying it. Open `/config/recover` with an account authorized to discard configuration changes, review the warning, select the confirmation checkbox, and press **Discard unreadable pending change file**. This discards only that account's corrupt change file (including browser, SSH, and console entries in it) while preserving the separate saved draft file, other accounts, and the running configuration. If the file changes after the form opens, recovery refuses so you can review it again.

## Offline backup workspace (`/backups/`)

Open **Services → Backup workspace** or `/backups/` (requires configuration edit permission) to inspect and edit `.zefs` backups offline without touching the running configuration. The workspace also runs under `ze start --web-only`.

- **Create backup of this system.** Downloads a complete `system-backup.zefs` snapshot (configurations, history, drafts, credentials, and keys) without committing pending edits. Run `chmod 600 system-backup.zefs` before opening it with the Ze CLI on Unix.
- **Workspace editing.** Upload a `.zefs` file (up to 64 MiB; config text up to 4 MiB), open a committed configuration, validate, review changes, save into the backup, and download the updated artifact. The server retains up to 32 workspaces (8 per account, 256 MiB shared allowance) and expires idle workspaces after 1 hour.
- **Backup working directory.** Private working copies default to `/var/lib/ze/backups` on Linux (`/perm/var/lib/ze/backups` on the appliance). Override with `environment { backup { directory "/srv/ze-backups"; } }` (applied live on commit) or `ze.backup.directory`.
- **Check or repair a data file.** Upload a file or paste base64 data (up to 64 MiB decoded) even if the ZeFS container is damaged. Run **Check source** for integrity findings, **Create separate salvage** for an independent salvaged artifact, or **Download original source**. Sources expire after 2 minutes without use.
- **Command surface.** Manage private artifacts programmatically with `show config artifact config list|source|diff|history|key list|check` and `request config artifact set|activate|deactivate|replace|rollback|key read|key write|key delete|repair|session ...|restore full`.

## Admin command tree

The `/admin/` tree offers administrative commands through the same finder-style column navigation as the config tree. GET renders the navigation and command forms. POST executes the command.

Leaf commands (those with no sub-commands) render a parameter form in the detail panel. The form opens with the command's one-line summary and its longer explanation, and each parameter carries its own, all read from the YANG `ze:help` and `description` statements. The **Execute** button runs the command and shows the result as a card.

## Choosing an interface

The **Graphical YANG editor** (`finder`) is the default web UI. It uses Finder columns to browse and edit schema-backed configuration, with **CLI** (`/cli`) one click away in the top bar.

**Workbench** (`workbench`) is an unfinished experimental alternative providing domain pages, dashboard widgets, and a structured log viewer over the same authentication and candidate configuration. Select it explicitly in one of three ways:

- Config file: `environment { web { ui-mode workbench; } }`
- Environment variable: `ze.web.ui-mode=workbench`
- Top-bar switch: writes the `ze-ui-mode` cookie for that browser

Use `ze start --web-only` to run only the web UI without starting the routing daemon.

## How the pages are built

Every page, panel, fragment, and out-of-band swap is written in a `.templ` source and compiled to Go by [templ](https://templ.guide). No Go file in the web package builds markup. The exemption table is empty, and a test holds it at zero. A renamed view-model field is a compile error, where the old engine rendered a blank panel and answered 200.

htmx 4.0.0 is embedded. The same library serves the [Looking Glass](looking-glass) and the [chaos dashboard](dashboard), which also load `hx-sse.min.js`, htmx 4's SSE extension. The web UI does not, because its live-update stream is a plain `EventSource` listening for named `config-change` events.

Each page loads only the assets its component graph reaches, and the sets are generated rather than written down.

Contributors editing a `.templ` source regenerate that file with a scoped `templ generate` run (retaining `-path "$PWD/internal"` so generated runtime filenames match the checker) and verify with `./le doc check templ-output`. `./le repo update` has no templ stage and syncs vendored browser assets from `third_party/web/`.

```bash
./le job run label templ-gen command go run -mod=vendor github.com/a-h/templ/cmd/templ generate -keep-orphaned-files -path "$PWD/internal" -f internal/component/web/<file>.templ
```

| Command | What it does |
|---|---|
| Scoped `templ generate` | Regenerate the selected `*_templ.go` from its `.templ` source using `vendor/`. |
| `./le doc check templ-output` | Refuse stale generated output, orphaned `*_templ.go` files, and `.templ` sources outside the generator walk. |
| `./le repo update` | Sync vendored browser assets from `third_party/web/` to every consumer. |
| `./le web vendor check` | Refuse a vendored asset copy that differs from its source. |
| `./le web htmx check` | Run htmx's upgrade scanner and refuse an unexplained issue. |

## Localization and small screens

The UI ships an English base catalog and a French locale. The locale is chosen from the browser's `Accept-Language` header, and any key missing from a non-English catalog falls back to English, so a partial translation never renders a blank label.

The stylesheet carries a small-screen layout down to 390px (iPhone-class portrait), with a horizontal-scroll guard so the page body never scrolls sideways. Wide content scrolls inside its own container instead.

## Display decorators

Some leaves are annotated at render time with a friendlier form beside the raw value:

| Value | Annotation |
|---|---|
| An IP address | Its reverse-DNS (PTR) hostname. |
| A standard community in `ASN:value` form | Its well-known RFC name (for example `65535:65281` shows as `no-export`). |

Decoration is best-effort: a failed DNS lookup, or a community with no well-known name, simply shows the raw value with no annotation. These join the existing ASN-name decorator, which annotates an AS number with its organization name.

## Looking Glass pagination

The Looking Glass route-list API accepts `limit` and `offset` query parameters to page through large tables (for example `?limit=50&offset=100`). Without them a request returns the full list unchanged. `limit=0` means unlimited, an `offset` past the end returns an empty list, and a non-numeric or negative value is rejected with HTTP 400.

## See also

- [Web UI tour](web-ui-tour) for the five-minute version.
- [CLI](cli) for the same operations through SSH.
- [Configuration overview](overview) for the model both surfaces share.

> Adapted from [main/docs/features/web-interface.md](https://github.com/ze-software/ze/blob/main/docs/features/web-interface.md) and [main/docs/guide/web-interface.md](https://github.com/ze-software/ze/blob/main/docs/guide/web-interface.md).
