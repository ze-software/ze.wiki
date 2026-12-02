> **Pre-Alpha.** This page describes behavior that may change.

The web UI is the same engine as the CLI with a different surface on top. It reads and writes the same config tree, validates against the same YANG schemas, and uses the same user database for authentication. If you can do something at the CLI, you can do it in the browser. This page is the five-minute tour. The full reference lives at [interfaces/web-ui.md](web-ui).

![Ze Web UI](images/web-ui.png)

## Starting it

The web server is part of the Ze daemon. You start it with the `--web` flag, `--web-only` (config editing and backup workspace without starting the routing daemon), or by enabling it in the config.

```bash
ze start --web 3443
ze start --web-only
```

By default Ze generates a self-signed ECDSA P-256 certificate on first start. Set `environment { web { certificate <name>; } }` (or `ze.web.certificate`) to serve a real `pki` certificate before you expose the port. The `--insecure-web` flag skips authentication for local development, and forces the listener back to `127.0.0.1` so you cannot accidentally publish an unauthenticated UI.

## Logging in

Open `https://<host>:3443/`. Unauthenticated requests get a login form. You log in with the same username and password you would use over SSH, because the web server uses the same user database. On success Ze sets a session cookie that is `Secure`, `HttpOnly`, and `SameSite=Strict`, and one user has one session at a time. Logging in from a second browser invalidates the first.

For automation that prefers raw HTTP over MCP or SSH, every URL accepts `?format=json` or an `Accept: application/json` header, and API clients authenticate with HTTP Basic.

## Navigating the config tree

The default interface is the **Graphical YANG editor** (`finder`). The left panel is a Finder-style column browser, the kind macOS users will recognize. You click into a container, a new column slides in to the right, and you keep going until you hit a leaf or a list. Three columns are visible at a time, and they scroll horizontally as you go deeper. An unfinished experimental **Workbench** (`workbench`) is also available from the top bar or via `environment { web { ui-mode workbench; } }`.

Named containers (peers, groups, anything with a YANG key) appear above the unnamed ones, with a separator between them. Lists with `unique` constraints render as a table in the detail panel, with the key and unique fields as columns. You rename, edit, and delete entries inline. There is a `+ new` button under every list that opens a small server-rendered form, with the YANG types validated before the entry is created.

A breadcrumb at the top mirrors the YANG path, and every segment is a link.

## Edit, diff, commit

Each authenticated user gets an independent draft session. Your edits are tracked per user and never affect anyone else until you commit.

The flow is a four-step loop. You navigate to the leaf or list you want to change. You edit it in place: text and number fields auto-save one second after you stop typing, and they also save on blur and Enter. Enter commits inside the debounce, so typing a value and pressing Enter sends one save, not one per keystroke. The commit bar at the bottom of the page tracks the count of pending changes. You click "Review and Commit", read the diff, and either commit or discard.

Deleting works on whatever the delete control names, not on leaves alone: the button on a list row removes that entry, and the same path handles a leaf, a leaf-list member, a container or a whole list.

Values the schema marks as secrets never render. You see a placeholder, and a rotated secret shows in the diff as a changed path with neither value printed.

Conflicts with another user are detected at commit time, not at edit time, and the conflict report names the paths and shows both values. You resolve them and try again.

If a colleague commits while you have the page open, a Server-Sent Events stream pushes a notification banner with their username and a Refresh button.

## Browser CLI (`/cli`)

Every graphical page has a CLI bar at the bottom, and the **CLI** link in the top bar opens the dedicated `/cli` terminal page. It shares the SSH CLI's configuration editor and command dispatcher, with context-aware Tab completion, interactive live monitors, streaming output (up to 4 MiB) with **Download**, and persistent per-user, per-mode command history with secret masking.

## Offline backup workspace (`/backups/`)

Open `/backups/` (or **Services → Backup workspace**) to download a complete `system-backup.zefs` snapshot, upload and edit `.zefs` backups offline without touching the running configuration, or check and salvage a damaged data file. It also works under `ze start --web-only`.

## Where to go next

- The [CLI tour](cli-tour) shows the same operations through SSH.
- [Configuration overview](overview) explains the model both surfaces share.
- The [web UI reference](web-ui) is the long version of this page.

> Adapted from [main/docs/features/web-interface.md](https://github.com/ze-software/ze/blob/main/docs/features/web-interface.md) and [main/docs/guide/web-interface.md](https://github.com/ze-software/ze/blob/main/docs/guide/web-interface.md).
