> **Pre-Alpha.** This page describes behavior that may change.

Ze supports profile-based command authorization. Each user can be assigned an authorization profile that controls which operational (`run`) and configuration (`edit`) commands are permitted or denied. Profiles are defined under `system { authorization { profile { } } }` and matched against the commands a user issues.

## A minimal setup

```text
system {
    authorization {
        profile operator {
            run {
                default-action allow;
            }
            edit {
                default-action deny;
            }
        }

        profile admin {
            run {
                default-action allow;
            }
            edit {
                default-action allow;
            }
        }
    }
}
```

This gives `operator` full read access and nothing that changes the router, and gives `admin` unrestricted access to both.

## Built-in profiles

`admin` and `read-only` are built in. You can name them for a user, in a `tacacs-profile`, in the RADIUS `default-profile` or in a RADIUS reply without defining them. If you define a profile with one of these names, as `admin` above, your definition replaces the built-in one.

| Profile | `run` | `edit` |
|---|---|---|
| `admin` | allows everything | allows everything |
| `read-only` | allows everything except `restart`, `kill`, `clear` and `debug` | denies everything, entry into the configuration editor included |

## Configuration reference

| Path | Type | Default | Description |
|---|---|---|---|
| `system/authorization/profile <name>` | list | -- | Named authorization profile, keyed by name. |
| `profile/run/default-action` | enum | -- | Action when no `run` entry matches: `allow` or `deny`. |
| `profile/run/entry <number>` | list | -- | Ordered authorization entry for read commands. |
| `profile/run/entry/action` | enum | -- | `allow` or `deny` this match. |
| `profile/run/entry/match` | string | -- | Command path prefix or regex pattern to match against. |
| `profile/run/entry/regex` | boolean | -- | When `true`, the `match` value is a regular expression. |
| `profile/edit/default-action` | enum | -- | Action when no `edit` entry matches: `allow` or `deny`. |
| `profile/edit/entry <number>` | list | -- | Ordered authorization entry for every other command. |
| `profile/edit/entry/action` | enum | -- | `allow` or `deny` this match. |
| `profile/edit/entry/match` | string | -- | Command path prefix or regex pattern to match against. |
| `profile/edit/entry/regex` | boolean | -- | When `true`, the `match` value is a regular expression. |
| `system/authorization/login-service <name>` | list | -- | Named login-service set restricting which login doors an account can enter. |
| `login-service/service` | leaf-list | -- | Registered login doors admitted by this set (`ssh`, `web`, `rest`, `grpc`, `gnmi`, `looking-glass`, `mcp`). |

## YANG structure

The YANG module `ze-authz-conf` defines the schema:

```yang
container system {
    container authorization {
        list profile {
            key "name";
            leaf name { type string; }

            container run {
                leaf default-action { type enumeration { enum allow; enum deny; } }
                list entry {
                    key "number";
                    leaf number { type uint32; }
                    leaf action { type enumeration { enum allow; enum deny; } }
                    leaf match  { type string; }
                    leaf regex  { type boolean; }
                }
            }

            container edit {
                leaf default-action { type enumeration { enum allow; enum deny; } }
                list entry {
                    key "number";
                    leaf number { type uint32; }
                    leaf action { type enumeration { enum allow; enum deny; } }
                    leaf match  { type string; }
                    leaf regex  { type boolean; }
                }
            }
        }
    }
}
```

## How profiles are assigned to users

Profiles are associated with user accounts in the system user database. User management is covered in [System](system). Once a profile name is defined here, it can be referenced from a user entry so that every session for that user inherits the profile's authorization rules.

A user's `profile` and a `tacacs-profile`'s `profile` are references to `system authorization profile`. The RADIUS `default-profile` is one too. Commit and `ze config validate` refuse a name that is neither defined nor built in, and the error lists the names they accept. Key or password authentication and permission to run a command are separate checks.

## Authorization fails closed

Authorization is in use once the configuration defines a profile or names one, a built-in one included. From that point an unresolved profile is a denial, not a pass.

- A user who authenticates but resolves **no applicable profile** is denied every command. There is no fallback to an implicit admin. Assign every account a profile: `system/authentication/user <name>/profile` for local users, `tacacs-profile` for TACACS+, and the server's Filter-Id or `default-profile` for RADIUS.
- A box that neither defines nor names a profile allows every command to an account with no profile, except the [explicit-grant commands](#explicit-grant-commands-pki-private-key-export). A login that carries profile names, such as a RADIUS Filter-Id, is judged by the built-in profiles even there.
- A profile name Ze does not know, sent by a RADIUS server for example, grants nothing. `show errors` reports it under `doctor-authz-profile-unknown`.

The daemon log names the rule that decided, so a denial by profile reads differently from a denial because nothing applied:

```bash
journalctl -u ze.service -n 100 --no-pager | grep -i authorize
```

An authorizer is installed on the command dispatcher unconditionally, on every startup path, including a daemon whose AAA bundle failed to build at boot. Without one, the dispatcher's fallback answer to "is this authorized" is yes, so a boot that produced no authorizer used to authorize every command until AAA came up. The always-installed authorizer denies while no bundle is in place, and delegates to the configured profiles once one is.

### When a remote backend is broken

A TACACS+ or RADIUS backend that cannot be built (a RADIUS `source-address` this host does not hold, for example) is dropped, and the chain composes from the rest. The local backend then answers the login, and the local profiles decide each command, so a box with local profiles keeps working to its own rules through a broken central server. When every backend fails to build there is no chain: nothing authenticates, SSH is not started, and every command is refused. A box that leaves authorization entirely to TACACS+ or RADIUS and defines no local profiles has nothing to fall back to, which is why `ze doctor` warns with `doctor-aaa-no-local-fallback`.

### Break-glass recovery

A strict default must not be able to lock an operator out of a box whose authorization config is wrong or half-finished. The `ze init` bootstrap admin is therefore carried by a reserved recovery profile that the authorizer honours regardless of the profiles the config defines.

That profile is delivered by login resolution only. It can never be named in configuration, so it cannot quietly flip an operator's RBAC posture. Reserved names live outside the config namespace entirely: they carry a prefix containing a NUL byte, and config lines are tokenized on whitespace, so an operator cannot type one and the validator rejects one defensively.

The bootstrap admin's session keeps its authority until the record of that account itself changes: its password, its profiles, its keys, or its removal. A change to another user, a commit that touches unrelated configuration, or a bare SIGHUP reload does not revoke it.

The same namespace protects two other cases:

- **Untrusted AAA backends cannot claim it.** Profile names arriving from RADIUS (a `Filter-Id`) or a TACACS+ priv-level mapping are filtered on ingress, so a compromised or hostile AAA server cannot name the recovery profile or any reserved identity. If filtering leaves nothing, the caller fails closed.
- **Internal plugin RPC is separated from operator identity.** In-process plugin callers are injected under a reserved internal identity. The descriptor after the prefix is kept for audit and accounting and never affects the decision, and because the prefix is un-typeable no authenticated user can spoof a trusted internal caller.

To take the bootstrap admin out of service entirely, disable it explicitly through `meta/instance/admin-disabled`, accepting that access then depends wholly on your configured accounts.

## The `run` and `edit` sections

Each profile contains two independent sections:

- **`run`** -- governs read commands: every command that starts with `show`, `monitor` or `resolve`, plus `validate`, `help`, `system`, `plugin` and `rib`.
- **`edit`** -- governs everything else: entry into the configuration editor, configuration changes, and every command that acts on the router, such as `clear`, `request`, `set`, `delete`, `update` and `debug`.

Ze picks the section from the command's first word. An entry for `clear` or `request reboot` therefore belongs in `edit`, and decides nothing in `run`.

Both sections work identically. They have a `default-action` and an ordered list of entries. The two sections are evaluated independently: a user can be allowed to run show commands but denied everything that changes the router.

When a user has several profiles, Ze reads them in the order assigned. The first profile with a matching entry decides. If none matches, the first profile's `default-action` applies.

## Entry matching

Entries are evaluated in order by sequence `number` (lowest first). Two entries with the same number, such as `10` and `010`, are refused. The first matching entry wins. If no entry matches, the `default-action` applies.

Each entry has:

| Field | Purpose |
|---|---|
| `action` | `allow` or `deny` -- what happens when this entry matches. |
| `match` | A command prefix (e.g. `show bgp peer`) or a regex pattern. |
| `regex` | When `true`, `match` is treated as a regular expression instead of a literal prefix. |

Prefix matching is the simple case: if the command starts with the words of the `match` string, the entry applies, whatever follows them. `show rib` covers `show rib | status` but not `show ribs`. Regex matching (`regex true`, Go syntax) gives full control, including wildcards and alternation. It matches anywhere in the command unless you anchor it with `^` and `$`.

Both kinds ignore case. To compare one part of a regex with its letters as typed, write it as `(?-i:Edge-A)`.

### Commands that take a peer or a name

Ze compares an entry with the command written in full, with each mandatory value in its place, however the user typed it. `request peer pause 192.0.2.9` is compared as `request peer 192.0.2.9 pause`, so an entry on `request peer pause` never applies.

| Intended for | Entry that applies |
|---|---|
| `request peer pause` with the selector 192.0.2.9 | `match "request peer 192.0.2.9 pause"` |
| deny `request peer pause` on every peer | `regex true`, `match "^request peer .+ pause( \|$)"` |
| allow `request peer pause` on every peer | `regex true`, `match "^request peer [^ \"]+ pause( \|$)"` |

An entry compares the text of the selector and never works out which peers it names. A `deny` on 192.0.2.9 does not stop the same command typed with `*` or with that peer's name. To confine a user to some peers, set `default-action deny` in `edit` and allow each selector.

### Entries Ze cannot compare

An entry whose regex does not compile, whose `match` is empty, or whose prefix is not written as a command line is (a space at the end, quotes around a word that needs none) cannot be compared with any command. A commit, a reload and `ze config validate` refuse it. If Ze starts on a file that holds one, a `deny` entry denies every command that reaches it and an `allow` entry grants nothing, and the log and `ze doctor` name the entry and its fix.

An entry that is well written but begins no command Ze knows is accepted with a warning, and `ze doctor` reports it as `doctor-authz-match-unknown-command`.

## Example: read-only operator profile

An operator who can view everything but change nothing, except they are also denied access to security-sensitive show commands:

```text
system {
    authorization {
        profile read-only-operator {
            run {
                default-action allow;

                entry 10 {
                    action deny;
                    match "show audit";
                }
                entry 20 {
                    action deny;
                    match "^.*password.*$";
                    regex true;
                }
            }
            edit {
                default-action deny;
            }
        }
    }
}
```

Entry 10 blocks `show audit` by prefix. Entry 20 uses a regex to deny any command containing `password`. Everything else under `run` is allowed. All `edit` commands are denied.

## Example: full admin profile

An admin with no restrictions:

```text
system {
    authorization {
        profile full-admin {
            run {
                default-action allow;
            }
            edit {
                default-action allow;
            }
        }
    }
}
```

No entries are needed -- the default action covers everything.

The built-in `admin` profile does the same without a definition.

## Example: BGP operator (read BGP, edit config)

Every operational command begins with its verb, so `run` entries must match the verb-first command string (for example `show bgp`, not bare `bgp`). Interactive configuration edits are authorized against the canonical `config ...` strings listed in [Configuration-mode authorization](#configuration-mode-authorization).

```text
system {
    authorization {
        profile bgp-operator {
            run {
                default-action deny;

                entry 10 {
                    action allow;
                    match "show bgp";
                }
            }
            edit {
                default-action deny;

                entry 10 {
                    action allow;
                    match "config set";
                }
                entry 20 {
                    action allow;
                    match "config delete";
                }
                entry 30 {
                    action allow;
                    match "config commit";
                }
                entry 40 {
                    action allow;
                    match "config discard";
                }
                entry 50 {
                    action allow;
                    match "config enter";
                }
            }
        }
    }
}
```

Without entry 50 this user could not open the editor.

## Configuration-mode authorization

Ze authorizes the interactive editor through canonical permission strings in the `edit` section rather than the raw typed config path. The SSH session editor, web editor, web terminal, REST config sessions, and gRPC config sessions all check the same strings:

| Editor verb | Permission string |
|---|---|
| `configure`, or a login that opens in the editor | `config enter` |
| `set`, `activate`, `resume` | `config set` |
| `delete`, `deactivate` | `config delete` |
| `commit` | `config commit` |
| `discard`, `disconnect` | `config discard` |
| `rollback` | `config rollback` |
| `rename` | `config rename` |
| `copy`, `insert` | `config add` |
| `save`, `load` | `config save` |

`config enter` is checked before the SSH or web terminal opens the editor, so the built-in `read-only` profile keeps a user out of it. Once inside, navigation and display commands (`edit`, `up`, `top`, `show`, `who`, `option`, `help`) are not checked. A profile that denies by default and grants only changes such as `config set` needs `config enter` too. `run <command>` is checked as the operational command it runs, and `top <command>` is checked as that command (`top set ...` requires `config set`).

When an SSH session edits another stored configuration (for example `ze config edit client-edge.conf` on a hub), Ze appends the file name to the string (`config enter client-edge.conf`, `config commit client-edge.conf`). Prefix matching lets `config` or `config commit` cover it, while an entry naming the file restricts that file alone.

## Login-service authorization

Named `login-service` sets under `system authorization` restrict which login doors an account can authenticate through before command authorization runs.

```text
system {
    authorization {
        login-service ops-ssh-web {
            service [ ssh web ];
        }
        login-service api-only {
            service [ rest grpc ];
        }
        login-service no-login {
        }
    }
    authentication {
        user alice {
            password "$2a$10$...";
            profile [ admin ];
            login-service ops-ssh-web;
        }
        tacacs-profile 15 {
            profile [ admin ];
            login-service ops-ssh-web;
        }
        radius {
            server 10.0.0.1 {
                port 1812;
                key "$9$encrypted-key";
            }
            default-profile [ read-only ];
            login-service ops-ssh-web;
        }
    }
}
```

Each login surface registers its name at startup: `ssh` (SSH and `ze cli`), `web` (login form, HTTP Basic Auth, and session cookies), `rest` (per-user credentials), `grpc` (per-user credentials), `gnmi` (`auth-mode user`), `looking-glass` (`auth-mode user`), and `mcp` (named `secret-list` and `oauth` principals matching a local user). Compiling out a surface removes its name from config validation and editor completion.

- **Leafref enforcement:** `login-service` on `system authentication user`, `system authentication tacacs-profile <N>`, and `system authentication radius` is a YANG leafref with `require-instance true`. Undefined sets and unregistered service names are refused at commit and `ze config validate`.
- **Default and empty sets:** Omitting `login-service` admits the account on every door. Referencing a set with an empty `service` list denies every checked door.
- **Refusal behavior:** A refused door returns terminal `ErrAuthRejected` with the surface's normal wrong-credential response and never falls through to local accounts. Each refusal records an audit failure, logs the account and service, and increments `ze_aaa_login_service_refused_total{service}`.
- **Doctor check:** `ze doctor` reports `doctor-aaa-all-accounts-excluded` when every configured account is excluded from every registered door.
- **Live reload:** Editing a `login-service` set or changing an account's reference applies on reload without a restart. Open SSH sessions, gRPC streams, and web SSE streams survive until they close. Web `ze-session` cookies, looking-glass `ze-lg-session` cookies, open gNMI `Subscribe` STREAM subscriptions, open looking-glass `/lg/events` SSE streams, and subsequent MCP POST requests are revoked or refused promptly.
- **Recovery account:** The stored recovery account stays exempt from `login-service` checks while no configured user shares its name. If a configured user uses the recovery username, Ze treats it as an ordinary account and enforces its `login-service` set. The appliance serial console stays open for recovery.

## Refused-login limits

SSH passwords, the web UI, gRPC, MCP, gNMI, the looking glass and Prometheus HTTP Basic each limit refused logins to 10 a minute for each client. An IPv4 client is one address and an IPv6 client is one /64. Once a client reaches the limit, Ze refuses its next logins without checking them, a correct one included, until the minute ends. A successful login does not count.

- Clients behind one NAT address or one reverse proxy share one limit, because Ze sees that address and does not read `X-Forwarded-For`. Limit refused logins on the proxy as well.
- Loopback is not limited on SSH, the web UI, gRPC, MCP and Prometheus. gNMI and the looking glass limit it like any other address. REST listens on loopback only and has no limit.
- A login still being checked holds a place in the limit. While every RADIUS or TACACS+ server is silent, ten slow logins from one address can therefore block that address, even for a correct local password.
- An SSH public key of a local user still works then, as do SSH and the web UI over loopback, and a login from another address.

To decide which addresses can reach a service at all, use [source access lists](source-access-lists).

## Explicit-grant commands (PKI private-key export)

Sensitive commands that expose secret material register `RequireExplicitAuthz` and `NotReadOnly`. Today `show pki certificate bundle pem confirm | limit name <name>` uses this gate to export a device certificate together with its PKCS#8 private key.

An explicit-grant command always defaults to deny. It refuses unconfigured RBAC, `default-action allow` (including the built-in `admin` profile), `read-only`, the recovery account, unauthenticated or shared API callers, broad prefixes (`show`, `show pki`), and wildcard regular expressions (`.*`).

To permit private-key export, add an explicit `allow` entry in the profile's `edit` section matching either all certificates or one named certificate, and pass the mandatory `confirm` keyword when running the command:

```text
system {
    authorization {
        profile pki-exporter {
            run {
                default-action allow;
            }
            edit {
                default-action deny;
                entry 10 {
                    action allow;
                    match "show pki certificate bundle pem";
                }
            }
        }
        profile pki-dev1-only {
            run {
                default-action allow;
            }
            edit {
                default-action deny;
                entry 10 {
                    action allow;
                    match "show pki certificate bundle pem confirm | limit name dev-1";
                }
            }
        }
    }
}
```

Every allowed export and every refused attempt writes a redacted `pki-private-key-export` audit entry (`success`, `denied`, or `error`) with zero private-key bytes. CLI session transcripts redact private-key PEM blocks. Certificate-only `show pki certificate pem | limit name <name>` and `show pki local-ca pem` export only public certificates and require neither an explicit grant nor `confirm`.

## Local CA and cryptographic defaults

Ze issues certificates for its internal plugin bus and managed listeners from a local CA. By default it keeps the root pair in its live store, or you can point `pki { local-ca { ... } }` at a private `0700` directory (`type location`, holding `ca-cert.pem` and `ca-key.pem`) or an inline PEM pair (`type blob`). Export the active issuer's public certificate with `show pki local-ca pem`.

Across PKI, SSH, and TLS, newly generated material defaults to ECDSA P-384 and post-quantum-preferred key exchange while keeping existing stored keys loadable:

| Surface | Default / supported algorithms |
|---|---|
| PKI and self-signed HTTPS | Newly generated local CA roots, issued leaves, and self-signed HTTPS certificates use ECDSA P-384 (existing stored P-256 material continues to load unchanged). The PKI store also supports ML-DSA-44, ML-DSA-65, and ML-DSA-87 certificates and keys. |
| SSH | Fresh installs generate an ECDSA P-384 host key (`ssh_host_ecdsa_key`; existing `ssh_host_ed25519_key` files still load unchanged). User public keys accept `ssh-mldsa-44`, `ssh-mldsa-65`, and `ssh-mldsa-87` alongside ECDSA and Ed25519. Server negotiation prefers `mlkem768x25519-sha256` first, orders P-384/P-521 ahead of 256-bit KEX, and drops SHA-1 KEX and `ssh-rsa`. |
| TLS listeners | Management and bus TLS listeners enforce TLS 1.2 minimum and prefer `X25519MLKEM768`, P-384, P-521, X25519, and P-256 in that order. |

## Web and API enforcement

Authorization profiles apply to command dispatch and to web config mutation, not just to the SSH/CLI editor. They are enforced on every deployment, including an SSH-only appliance whose config has no `bgp {}` block: such a box still evaluates each command against the profiles it defines rather than allowing everything. A command a profile denies is refused with `command restricted by access control`. The web config editor checks the user's profile before `set`, `add`, `delete`, `rename`, `commit`, and `discard`. A read-only user can still open `/show/` pages, but those mutations are denied before the draft changes. Terminal-mode web config commands use the same checks. Configured users authenticate against the same user list across SSH, the web UI, gNMI (`auth-mode user`), the looking glass (`auth-mode user`), and the REST/gRPC API.

REST and gRPC callers without a configured token or per-user authenticator run as the built-in `api` identity in read-only mode. Reads work; write commands and config sessions return 403. Configure a token or per-user credentials when API clients need write access. In `auth-mode user`, gNMI authorizes `Get` and `Subscribe` against `show config running` and `Set` against `config edit`, `config set`, `config delete`, and `config commit`; loopback `auth-mode none` stays read-only. In `auth-mode user`, the looking glass checks every dispatched command against the caller's profile and returns HTTP 403 when denied (except `resolve cymru asn-name`, which degrades to bare AS numbers).

The built-in `read-only` profile denies every `edit` command, and the `edit` section judges every command whose verb is not a read verb, whether or not it touches config. Under that profile the store maintenance commands `delete data key`, `update data key`, `update data config` and `request data repair` are therefore refused before their handler runs, while `show data check` is allowed.

Every surface reads the user list of the running config. Removing a user and reloading revokes that user on the web password, on web and looking-glass session cookies, on open gNMI `Subscribe` STREAM and looking-glass `/lg/events` SSE streams, on the SSH password, on the SSH public key, and on `Bearer <user>:<pass>` over REST and gRPC. A web session records which backend authenticated it, so a session a RADIUS or TACACS+ backend granted is not revoked by the local list. An already-open SSH connection outlives the removal until it closes; removal governs new connections.

### Web pages that a command grants

Some web pages act on the device without running a command. They are judged by the Ze command that does the same thing, in the section that command lands in. The gokrazy management UI at `/gokrazy/` is one: its update handlers need `update system firmware apply` and its reboot handler `request reboot`, both judged in `edit`. The table of every page is in [Appliance](appliance#the-gokrazy-management-ui).

## Audit trail

Config commits and discards, daemon reloads, and failed authentication are recorded in a local audit log across SSH, web, REST, gRPC, MCP, CLI, and system surfaces. See [Audit Trail](audit) for storage and `show audit` query details.

## See also

- [Audit Trail](audit) for the local audit log and `show audit`.
- [System](system) for user management and SSH configuration.
- [Source access lists](source-access-lists) for which addresses can reach each service.
- [TACACS+](tacacs) and [RADIUS](radius) for logins judged by a central server.
- [Overview](overview) for the surrounding config model.
- [Editor workflow](editor-workflow) for how configuration changes are committed.

> Adapted from [main/docs/guide/authorization.md](https://github.com/ze-software/ze/blob/main/docs/guide/authorization.md) and [main/docs/guide/operator-access-rbac.md](https://github.com/ze-software/ze/blob/main/docs/guide/operator-access-rbac.md).
