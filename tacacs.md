> **Pre-Alpha.** This page describes behavior that may change.

Ze authenticates SSH and web logins, and `auth-mode user` logins on gNMI and the looking glass, against TACACS+ servers (RFC 8907) when the `system.authentication.tacacs` block is present. Local bcrypt users are the fallback when no server answers. That fallback is [slow while the servers are silent](#when-the-servers-are-silent).

## What it does

TACACS+ is experimental.

| Function | Turned on by | Notes |
|----------|--------------|-------|
| Authentication | a `server` | PAP, then a shell-session authorization that gives the privilege level. |
| Accounting | `accounting true` | START + STOP records around every dispatched CLI command. |
| Authorization | `authorization true` | The server judges each command. |

## Configuration

```
system {
    authentication {
        tacacs {
            server 10.0.0.1 { port 49; key "unique-secret-for-the-first-server"; }
            server 10.0.0.2 { port 49; key "unique-secret-for-the-backup-server"; }
            timeout 5;
        }
        tacacs-profile 15 { profile [ admin ]; }
        tacacs-profile 1  { profile [ read-only ]; }
    }
    authorization {
        profile admin     { run { default-action allow; } edit { default-action allow; } }
        profile read-only { run { default-action allow; } edit { default-action deny;  } }
    }
}
```

`admin` and `read-only` are [built in](authorization#built-in-profiles), so the `authorization` block is only needed to change them or to add profiles of your own.

| Leaf | Type | Default | Notes |
|------|------|---------|-------|
| `tacacs.server <ip>` | list | - | An IPv4 or IPv6 address, not a host name. Tried in declaration order on failure. |
| `tacacs.server <ip>.port` | uint16 | 49 | TCP port. |
| `tacacs.server <ip>.key` | string | required | Shared secret. The configuration is refused without it. |
| `tacacs.timeout` | uint16 | 5 | Per-server connection timeout in seconds. |
| `tacacs.source-address` | ip-address | none | Local source IP for outbound connections. |
| `tacacs.authorization` | boolean | false | Enable per-command authorization. |
| `tacacs.strict-fallback` | boolean | false | Deny authorization when TACACS+ is unavailable instead of falling back to local RBAC. |
| `tacacs.accounting` | boolean | false | Enable START/STOP accounting records. |
| `tacacs-profile <N>.profile` | leaf-list | required | Maps priv-lvl N (0-15) to local authz profiles. |
| `tacacs-profile <N>.login-service` | leafref | none | Optional `system authorization login-service` set restricting which doors this privilege level can use. |

## Authentication flow

1. An SSH client, or a web login (form or HTTP Basic auth), supplies a username and password.
2. AAA chain calls TACACS+ authenticator first (priority 100; local bcrypt is priority 200).
3. Client opens TCP to the first configured server, sends a PAP AUTHEN START. Its `port` field names the access channel: `ssh` for an SSH login, `web` for a web login. A login whose caller names no channel reports `ssh`. The session authorization of step 4 carries the same port.
4. **PASS**: Ze requests a shell-session authorization, and the priv-lvl in that reply maps to `tacacs-profile`. A reply with no level uses level 1. Unmapped levels reject the login.
5. **FAIL**: explicit rejection. Local bcrypt is NOT tried.
6. **Connection error / ERROR**: next server tried. When all servers fail, chain falls through to local bcrypt.

### When the servers are silent

A server that does not answer costs each login the whole `timeout`, 5 seconds by default. A server that refuses the connection costs no wait. Ze always asks the servers in the configured order and does not remember which one was silent, so put the server that answers first, or lower `timeout`.

Ze sends one request at a time to each server, so logins sent together wait for each other. Ten waiting logins from one address use up its [refused-login limit](authorization#refused-login-limits), and Ze then refuses a correct local password from there. An SSH public key of a local user, SSH or the web UI over loopback, and a login from another address still work.

### When a server cannot be used

A shared secret that differs from the server's is not a denial. The reply's lengths do not add up once de-obfuscated, which RFC 8907 Section 4.5 makes an ERROR, so Ze treats that server as unreachable: the next server is tried, then the local accounts. The log line `TACACS+ server unreachable` names the cause as `bad secret: body length mismatch after decryption`.

When every server fails, the error names each server in the order tried, with its cause, and the fix for the first server's cause:

| Cause | The error says | Fix line |
|-------|----------------|----------|
| Nothing listens on the port | `<address> refused the connection` | `set system authentication tacacs server <ip> port <the port the server listens on>` |
| No answer within `timeout` | `<address> did not answer in time` | `show ping <ip>` |
| Wrong shared secret | `<address> sent a reply that does not decode with the configured key` | `set system authentication tacacs server <ip> key <the server's shared secret>` |
| Any other error | `<address> failed (<the error>)` | `ze doctor` |

The error never shows either secret. With one server whose key differs from the server's:

```text
no TACACS+ server answered the authentication request
Ze tried each configured server in order, and each one failed: 192.0.2.1:49 sent a reply that does not decode with the configured key
fix: set system authentication tacacs server 192.0.2.1 key <the server's shared secret>
```

### Username normalization and wire encoding

Usernames are width-mapped and NFC-normalized without case folding under the RFC 8265 `UsernameCasePreserved` profile. PAP passwords and other text fields require printable US-ASCII, and invalid fields are refused without being sent.

Internal plugin, RPC, and shared-token API callers keep their trusted local identities and use printable wire usernames of the form `~ze~r:<base64url identity bytes>` without padding. Human usernames that begin with `~ze~` after normalization use the separate form `~ze~u:<base64url username bytes>` in authentication, authorization, and accounting so a human account cannot match an internal identity. Because the TACACS+ wire username limit is 255 bytes, either encoded form accepts at most 186 input bytes and longer names are refused.

### Interop

`TestTacPlusNGInterop` (build tag `docker`, run by `./le test integration docker-peers`) checks these outcomes against tac_plus-ng: a PAP login and its priv-lvl mapping, a wrong password, a wrong shared secret, command authorization in both directions, and an accounting START.

## Privilege level mapping

TACACS+ servers send a numeric priv-lvl (0-15). Ze's internal authorization model is name-based, so each level must be mapped to profiles: your own `system.authorization.profile` entries, or the built-in `admin` and `read-only`.

| priv-lvl | Common convention | Example |
|----------|-------------------|---------|
| 15 | Full administrator | `profile [ admin ]` |
| 5 | Site operator | `profile [ operator ]` |
| 1 | Read-only / NOC | `profile [ read-only ]` |

Unmapped levels reject the login. Check the daemon log for `TACACS+ unmapped privilege level`.

## What the mapped profiles govern

The mapped profiles decide every command the session may run, not just whether the login succeeds. Ze resolves them once at authentication and authorizes each command against them, so `tacacs-profile 1 { profile [ read-only ]; }` gives that session exactly what the local `read-only` profile allows and refuses the rest with `command restricted by access control`.

Only the profile *names* are fixed at login. Each command is evaluated against the profile as it is defined at that moment, so editing `read-only` and committing applies to sessions already open, without a reconnect.

Authorization is fail-closed. A login that resolves to no usable authorization profile is denied rather than admitted with no privileges, and commit refuses a `tacacs-profile` naming a profile that is neither defined nor built in. An authenticated session always carries at least one resolvable profile.

A local `system.authentication.user` block with the same username takes precedence over the mapped profiles: an explicit local assignment is a stated intent for that name, so it is not widened or narrowed by how the user logged in.

Setting `authorization true` moves the per-command decision to the TACACS+ server itself: Ze sends an AUTHOR REQUEST per command, and the profiles above apply only as the fallback when the server is unreachable, unless `strict-fallback true` makes that case deny.

### Restricting login doors per privilege level

Each `tacacs-profile` entry accepts an optional `login-service` leafref pointing to a `system authorization login-service` set. This restricts remote TACACS+ sessions by login door without local shadow accounts:

```text
system {
    authorization {
        login-service ssh-only {
            service [ ssh ];
        }
    }
    authentication {
        tacacs-profile 15 {
            profile [ admin ];
            login-service ssh-only;
        }
    }
}
```

Omitting `login-service` admits all doors. Referencing a set with no `service` entries denies every checked door. Ze checks the door locally after the TACACS+ reply arrives and changes no TACACS+ wire packet. A refusal returns terminal `ErrAuthRejected` with no fallback to local accounts. See [Authorization](authorization#login-service-authorization).

## Accounting

When `accounting true` is set, every CLI command emits START and STOP records to the TACACS+ server, including denied and unknown commands, with the command's arguments. Records are queued to a background worker. A server that fails is logged and never makes Ze refuse the command. When the queue is full, the next command waits for room, and no record is dropped.

A STOP always goes to the server that took its START (RFC 8907 Section 8.3). A reload that replaces the TACACS+ client keeps the old one open until its last outstanding STOP has been sent.

Use `ze show aaa accounting` to inspect accounting queue state, including `dropped-records` (records refused after shutdown):

```bash
ze show aaa accounting
```

## A server with no shared secret

RFC 8907 requires a shared secret, and a client with none has no conformant packet to send. `key` is therefore mandatory: `ze config validate`, a commit and a reload refuse a `server` without it, and Ze does not start on a file that holds one. The error names the missing field. Run `ze config validate` before a reboot when you edited the file by hand.

`ze doctor` warns with `doctor-aaa-no-local-fallback` when TACACS+ or RADIUS is configured and no local user exists to fall back to, and warns when a shared key has fewer than sixteen characters.

## Operational notes

- Ze writes the shared secret in its `$9$` form when it saves or commits. A key you write in clear in a file stays in clear until Ze next rewrites that file. `$9$` is reversible obfuscation, not encryption, so protect the configuration files as credentials. Logs, diagnostics and JSON config output redact the key.
- TACACS+ has no VRF setting and does not follow the VRF of the SSH server. `source-address` sets the source IP address only.
- Single-connect mode (RFC 8907 Section 4.3) is implemented for TCP connection reuse across exchanges.
- Run `ze tacacs show <config>` to probe reachability of every TACACS+ server in a configuration file without a running daemon (supports `| json`). Run `ze show aaa accounting` on a running daemon to inspect local accounting queue drops.
- A changed server address, port, shared secret, or timeout takes effect on the next config reload. The daemon does not restart, and every surface that authenticates or authorizes through TACACS+ reads the rebuilt client rather than the one built at boot.

## See also

- [In-tree TACACS+ guide](https://github.com/ze-software/ze/blob/main/docs/guide/tacacs.md) for the full reference.
- [System](system) for user management and authorization profiles.

> Adapted from [main/docs/guide/tacacs.md](https://github.com/ze-software/ze/blob/main/docs/guide/tacacs.md).
