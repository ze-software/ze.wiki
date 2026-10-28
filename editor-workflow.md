> **Pre-Alpha.** This page describes behavior that may change.

The config editor is the piece of Ze that turns "edit a text file and hope" into the network-OS workflow operators actually expect. You edit in a draft session, you run `diff` to see what you are about to change, you `commit` atomically, and you `rollback` if you were wrong. `commit confirmed` is the safety net for changes that might lock you out.

This page covers the operational workflow: the commands, the draft-session model, the five operations, and the rollback story. The underlying YANG model is on [YANG model](yang-model). The archive story (how every committed config is kept) is on [Archive and rollback](archive-and-rollback).

## Starting the editor

```bash
ze config edit                      # Edit the default config
ze config edit myconfig.conf        # Edit a specific file
ze config edit --backup ze-backup.zefs          # Edit a config inside a backup artifact
```

The editor starts an ephemeral Ze instance in the background that serves the schema validators and the completion engine. You do not need a running daemon to edit a file, and the background instance terminates when the editor exits.

Inside the interactive shell (`ze cli`), the editor runs against the live tree instead of a file. The draft lives in the daemon. The console that `ze start --cli` attaches to the daemon it starts opens at the operational prompt, and `configure` enters the same editor there; a `commit` reloads the running daemon, as it does over SSH.

**Backup mode.** `ze config edit --backup <artifact> [config-name]` edits a config inside a backup artifact (the `.zefs` file `ze data backup` or `request data backup` wrote) with no daemon at all. The session has its own identity, draft and history, all kept inside the artifact, and a commit publishes a new version into it; the status line ends in "and published". `ze data restore <artifact> config` then applies the edited config to a device. The editor holds a `<artifact>.lock` sidecar for the whole session, so a second `--backup` command on the same file is refused. `--backup` cannot be combined with `-f`, `--web` or `--insecure-web`. `ze config show`, `diff`, `set` and `list` take the same flag. See [Backup and restore](backup-and-restore).

To inspect a config that is not on disk, pipe it in: `show config dump -` reads the configuration from stdin, for example `ze cli -c "show config dump - | json" < router.conf`.

## The draft-session model

Every user gets their own draft on top of the committed tree. You can disconnect, come back, and pick up where you left off. Other users see their own drafts and the last committed version. They do not see yours.

A draft is cheap. You can abandon it with `discard` if you change your mind. You can edit half a change, leave it open, and come back to it the next day. The editor persists the draft state between sessions.

## The five operations

### `set` and `delete`

```text
ze[bgp peer upstream]# set timer hold-time 180
ze[bgp peer upstream]# delete md5-password
```

`set` writes a leaf value, `delete` removes one. Both validate against the YANG schema at the time of the command. If the value is invalid (wrong type, out of range, pattern mismatch), the command returns an error immediately and the change does not enter the draft.

`set` also creates missing containers and list entries on the way in. `set bgp peer new-peer remote ip 10.0.0.1` creates the peer if it does not exist. `delete` walks back out: removing the last leaf of a container removes the container.

### `show`

```text
ze# show bgp peer upstream
peer upstream {
    connection { remote { ip 10.0.0.1; } }
    session    { asn { local 65000; remote 65001; } }
    timer      { hold-time 180; }
    ...
}
```

`show` without arguments prints the whole tree. `show <path>` prints one subtree. It prints the committed tree plus your draft changes applied, which is usually what you want: you see what the config would look like if you committed right now.

List entries print in the order the configuration records, not alphabetical key
order. `show`, the set view, annotated and blame views, `ze config fmt`, and the
web CLI use the same order. Copying an entry places the copy immediately after
its source; renaming an entry keeps its position.

### `diff`

```text
ze# diff
+ bgp peer upstream timer hold-time 180
- bgp peer upstream timer hold-time 90
```

`diff` shows your draft against the committed tree. Additions are prefixed with `+`, removals with `-`, changes are shown as a remove plus an add. This is the command you run every time before you commit, because it is the one that catches "wait, I did not mean to touch that".

`diff` and `show changes` include the structural operations of the draft: a deleted list entry, a deleted container, a deleted list, a rename, an `insert` at a position, and a `deactivate` or `activate`. These live only in the per-user change file, not in the value tree, and on a blob-backed store they were previously invisible: the diff read empty while the operation still applied at commit. Both surfaces now read the same change file whichever backend holds it.

A leaf the schema marks as holding a secret is masked wherever it is displayed. `diff` reports a rotated credential as changed and shows neither the old value nor the new one. `ze config show`, `ze config dump`, the annotated view, the search results, and the blame view all mask the same set. One predicate answers the question for every surface, so a value one command hides is never published by another.

`show | compare` omits unchanged entries, except for context within a reordered
`ordered-by user` list. A reorder alone is ignored for a plain list. For a list declared
`ordered-by user`, such as firewall terms, moving an entry is a change: compare
shows a removal at its old position and an addition at its new position.
`ze config diff` also reports these ordered-list changes, including in files
without a BGP block. Committing a plain-list reorder still saves the new display
order even though compare is empty.

### `commit`

```text
ze# commit
Commit successful.
```

`commit` runs every validator on the draft, applies the draft atomically to the committed tree, notifies every subsystem of the change, and writes an archive revision. If validation fails, the commit is rejected and the draft stays as it was. If application fails (which is rare, because the validators caught the common cases), the change is rolled back and the commit is rejected.

The whole-config validator (the cross-peer checks, for example) runs on the exact tree the commit is about to write: the committed config plus this session's changes. It does not check the shared draft instead, which can hold another session's saved but uncommitted edits, so the bytes that were checked and the bytes that land are one config. This holds for the web editor too.

A weak password is set, never refused. When a commit sets a `plaintext-password` shorter than 8 characters, or one of the handful of passwords an attacker tries first, the commit succeeds and its status line carries `(warning: ...)` naming the leaf and the rule. The warning never carries the password. See [System: users and SSH](system#users-and-ssh).

Commit is atomic at the tree level. Either the entire draft applies or none of it does. You cannot land a half-applied config.

Under the hood, a commit is a transaction over three named pointers: `active` (the config the running daemon considers live), `candidate` (the version staged for the in-flight commit), and `rollback` (the previous active version). The commit writes the proposed config as an immutable versioned blob, sets the `candidate` pointer, runs the per-plugin verify and apply phases, and only promotes `candidate` to `active` once the full subsystem reload succeeds. If any plugin rejects or the reload fails, the candidate is discarded and `active` is left untouched, so the running config never reflects a partial apply. A stale candidate left by a crash is ignored on the next boot, which loads `active`. See [Archive and rollback](archive-and-rollback) for the persistence side of these pointers.

### `rollback`

```text
ze# rollback 1
Rolled back to revision N-1.
```

`rollback <N>` restores the tree to N commits ago. `rollback 1` is "undo the last commit". `rollback 5` jumps back five commits. The archive keeps every committed version and `show archive` lists what is available. See [Archive and rollback](archive-and-rollback) for the archive model.

## Editing list entries

Beyond `set` and `delete`, the editor has four verbs for manipulating list entries and ordered leaf-lists: `insert`, `rename`, `copy`, and the pair `deactivate` / `activate`.

### `insert` for ordered leaf-lists

```text
ze# insert bgp peer upstream filter import rpki:validate first
ze# insert bgp peer upstream filter import reject-bogons before rpki:validate
ze# insert bgp peer upstream filter import aspath:prepend last
ze# insert bgp peer upstream filter import community:scrub after rpki:validate
```

`insert` places a value into an ordered leaf-list at a specific position. The four position tokens are `first`, `last`, `before <ref>`, and `after <ref>`. Positions that reference a value not in the list are rejected.

**Ambiguity gotcha.** A value literally named `first`, `last`, `before`, or `after` collides with the position keywords. Quote the value if you are inserting one of those.

The canonical use case is the filter chain on a peer (see [route filters](redistribution)), but the verb works on any YANG leaf-list marked as ordered.

### `rename` for list entries

```text
ze# rename bgp peer old-name to new-name
```

`rename` changes the key of an existing list entry in place, keeping every leaf and every child container attached, and preserving the entry's position in the list order. The syntax is JunOS-style: `rename <path> <old-key> to <new-key>` — the `to` keyword is mandatory and fixes ambiguity when a list key is literally `to`.

`rename` rejects attempts to overwrite an existing entry: if `new-key` already exists, the command fails and the draft is unchanged.

Note that `rename` is a config-tree operation. What happens to runtime state (session state, statistics) on a live peer is up to how the reactor reconciles the post-commit config against the running peer set — do not assume the daemon treats the post-rename peer as identical to the pre-rename one. Use `rename` during preparatory config edits, not as a way to rename a session mid-flight.

### `copy` for list entries

```text
ze# copy bgp peer template-peer to new-peer
```

`copy` is the mirror of `rename`: it creates a new list entry at `<dst-key>` that is a deep copy of `<src-key>`, leaving the source intact. Useful for spinning up a new peer off a template without retyping every leaf. Same `to` keyword syntax as `rename`.

### `deactivate` and `activate`

```text
ze# deactivate bgp peer special filter import no-self-as
ze# activate   bgp peer special filter import no-self-as
```

`deactivate` marks a specific value in a leaf-list as inactive, without removing it. The result in the committed config is the value with an `inactive:` prefix. `activate` clears the prefix. Neither verb reorders the list.

The main use is suppressing a default filter on one peer without disturbing its order in the chain — see [route filters — deactivating a default filter](redistribution#deactivating-a-default-filter).

## Commit confirmed

```text
ze# commit confirmed 60
Commit applied. Auto-rollback in 60s if not confirmed.

ze# commit confirm          # Make the change permanent before the timer fires
ze#
```

`commit confirmed <N>` applies the change and starts a rollback timer. If you do not type `commit confirm` within `<N>` seconds, Ze reverts the change automatically. `<N>` accepts values from 1 to 3600.

This is the safety net for changes you suspect might lock you out. Tightening authentication on the peer you are connected through. Restricting the SSH listener to a specific source IP. Rewriting firewall rules. If the change kills your connection, you wait, the timer fires, Ze reverts, and your connection comes back.

`abort` rolls back a pending confirmed commit immediately instead of waiting for the timer.

## The command reference

Full list of editor commands:

| Command | Description |
|---|---|
| `set <path> <value>` | Set a configuration value. |
| `delete <path>` | Delete a value or a subtree. |
| `insert <path> <value> <position>` | Insert into an ordered leaf-list at `first`, `last`, `before <ref>`, or `after <ref>`. |
| `rename <path> <old-key> to <new-key>` | Rename a list entry in place, preserving all children and position. |
| `copy <path> <src-key> to <dst-key>` | Deep-copy a list entry to a new key. |
| `deactivate <path> <value>` | Mark a leaf-list value as inactive (adds `inactive:` prefix). |
| `activate <path> <value>` | Re-activate a deactivated leaf-list value. |
| `show` | Display the current configuration. |
| `show <path>` | Display a specific subtree. |
| `diff` | Show uncommitted changes. |
| `commit` | Apply the draft. |
| `commit confirmed <N>` | Commit with an N-second auto-revert timer. |
| `confirm` | Make a pending confirmed commit permanent. |
| `abort` | Roll back a pending confirmed commit immediately. |
| `rollback <N>` | Restore revision N. |
| `top` | Navigate to the tree root. |
| `up` | Navigate up one level. |
| `edit <path>` | Navigate into a subtree. |
| `discard` | Throw away the draft. |
| `exit` | Exit the editor. |

### Help at the prompt

Every command carries two help texts: a one-line summary shown in the completion menu, and a longer explanation. Tab and `?` reach both.

| Key | What it shows |
|---|---|
| Tab, with more to complete | Completes the command. Two candidates or more open the menu |
| Tab, with nothing left to complete | The command's long explanation, in a box above the prompt |
| `?`, with a candidate highlighted | That candidate's long explanation, in the same box. The menu stays open |
| `?`, on a config key in configuration mode | The key's whole YANG description |
| `?`, with no candidate highlighted | Completes, as Tab does |

A command that declares no explanation says so: `<command>: no explanation is declared`.

A usage line shows a group where you must pick exactly one member as an alternation in round brackets, not as a row of optional square-bracketed words. The flowspec traffic action is the first: `community`, `rate-limit` and `discard` are three spellings of one choice, and the usage line says you supply exactly one.

The prompt reflects the current edit context: `ze[bgp peer upstream]#` means you are inside `bgp/peer[name='upstream']`, and `set` commands operate relative to that context.

## Pasting a block of commands

The config commands of one session run one at a time, in the order you entered them. Paste a block of `set` lines followed by `commit` over SSH and every `set` lands before the `commit` reads the draft. Nothing is dropped and nothing is refused for being too quick: each command waits for its turn instead of racing the one before it.

## Draft conflicts

When two users edit the same leaf in parallel, the second commit detects the conflict and reports it. The conflict report names the path and shows both values. The user resolves the conflict (by accepting one of the two values, or by setting a third) and tries again.

Conflict detection happens at commit time, not at edit time. You can have an active draft on the same leaf as another user for as long as you like. The conflict only matters when you try to apply your draft.

## Web UI equivalence

Everything described above is available in the web UI too. The Finder-style column browser is the `edit`/`up`/`top`/`show` part. The pending-changes bar is `diff`. The Review and Commit button is `commit`. The SSE notification banner is the multi-user awareness. The model is identical because both surfaces drive the same underlying editor.

## See also

- [Overview](overview) for the surrounding model.
- [Archive and rollback](archive-and-rollback) for how revisions are stored and retrieved.
- [YANG model](yang-model) for what drives the validators.
- [CLI tour](cli-tour) for the five-minute introduction.
- [In-tree deactivate guide](https://github.com/ze-software/ze/blob/main/docs/guide/config-deactivate.md) for the full deactivate/activate reference (every YANG node type, edge cases).
- [In-tree config reload guide](https://github.com/ze-software/ze/blob/main/docs/guide/config-reload.md) for what changes take effect live vs. require a restart.
- [In-tree environment variables](https://github.com/ze-software/ze/blob/main/docs/guide/environment-variables.md) for the full `ze.` env var surface.

> Adapted from [main/docs/guide/config-editor.md](https://github.com/ze-software/ze/blob/main/docs/guide/config-editor.md).
