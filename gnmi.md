> **Pre-Alpha.** This page describes behavior that may change.

Ze includes a gNMI (gRPC Network Management Interface) server that exposes the YANG-modeled configuration over the industry-standard gNMI protocol. This lets tools that speak gNMI manage Ze, including gnmic, Ansible, and network controllers.

The server is gated by an environment variable (`ze.gnmi.enabled`), disabled by default, and listens on port 9339 by default. Default daemon builds include the `ze_gnmi` build tag. A custom minimal build that needs gNMI must include `-tags "ze_core ze_gnmi"`.

## Enabling gNMI

Enable via environment variables or YANG config. When `auth-mode` is omitted, gNMI defaults to `auth-mode user` and authenticates each RPC against Ze's live AAA chain (local users, TACACS+, RADIUS) using `username` and `password` gRPC metadata.

### Per-user AAA authentication (default `auth-mode user`)

Environment variables:

```text
ze.gnmi.enabled=true
ze.gnmi.listen=0.0.0.0:9339
ze.gnmi.auth-mode=user
ze.gnmi.tls.cert=/path/to/cert.pem
ze.gnmi.tls.key=/path/to/key.pem
```

YANG config (under `environment`):

```text
environment {
    gnmi {
        enabled true;
        auth-mode user;
        tls {
            cert /path/to/cert.pem;
            key /path/to/key.pem;
        }
        server default {
            ip 0.0.0.0;
            port 9339;
        }
    }
}
```

### Shared-secret authentication (`auth-mode secret`)

For automation that uses a single shared secret instead of named AAA accounts, set `auth-mode secret` and `secret` (no `token` alias exists):

```text
ze.gnmi.enabled=true
ze.gnmi.listen=0.0.0.0:9339
ze.gnmi.auth-mode=secret
ze.gnmi.secret=your-shared-secret
ze.gnmi.tls.cert=/path/to/cert.pem
ze.gnmi.tls.key=/path/to/key.pem
```

```text
environment {
    gnmi {
        enabled true;
        auth-mode secret;
        secret your-shared-secret;
        tls {
            cert /path/to/cert.pem;
            key /path/to/key.pem;
        }
        server default {
            ip 0.0.0.0;
            port 9339;
        }
    }
}
```

### Unauthenticated loopback read-only (`auth-mode none`)

For local read-only tooling on loopback (`127.0.0.1` or `::1`), select `auth-mode none` explicitly:

```text
environment {
    gnmi {
        enabled true;
        auth-mode none;
        server local {
            ip 127.0.0.1;
            port 9339;
        }
    }
}
```

## Supported RPCs

| RPC | Description |
|-----|-------------|
| Capabilities | Returns supported YANG models, encodings (JSON and JSON_IETF), and gNMI version. |
| Get | Reads config state from the running tree by path. |
| Set | Applies config modifications atomically (update, replace, delete). Uses segment-based paths that preserve IP list keys. |
| Subscribe ONCE | Snapshot of current config for the requested paths. |
| Subscribe STREAM | Continuous change notifications from gNMI Set and external commits. |

### Sensitive values

A leaf the YANG model marks `ze:sensitive` (a BGP MD5 password, a TACACS+ or RADIUS shared key, the gNMI shared secret) never reaches a client in clear. Get, Subscribe ONCE and the STREAM notification that echoes a Set all carry it in its reversible `$9$` form, the form `ze config fmt` and the CLI write to the config file. The echo goes to every subscriber, so the key one client sent is never shown to another.

Set accepts a sensitive value either in clear or in the `$9$` form a Get returned. A `$9$` value is decoded to the key the daemon uses, and the config keeps the `$9$` text exactly as written, so a value read with Get and sent back with Set leaves the config file unchanged.

### When Set is refused

An update the session refuses (a path the schema does not hold, a list key outside its type) ends the Set with status `InvalidArgument`, and nothing it carried is applied. The message is the refusal Ze prints on every surface, so its last line is the fix.

A value the schema refuses (outside an enumeration, a range, a length or a format) is refused when the Set commits: the status is `Aborted`, the message starts `commit: config validation failed:`, and each refusal follows as its own block, ending with the `set` command from the root that fixes it.

Over gNMI `Set`, optional `ze-commit-force` metadata (`"true"` or `"1"`) overrides non-lockout plugin `"risk"` warnings while keeping the socket peer address authoritative. `ze-commit-confirmed` is refused with `INVALID_ARGUMENT` because gNMI `Set` does not open an automatic rollback window; use `commit confirmed <seconds>` over SSH or the web editor for confirmed commits and direct ACL/VRF lockout changes.

### When a call meets an internal defect

Every call and every Subscribe stream runs behind a panic boundary. If a Ze defect is reached while one is served, only that call or stream ends, with status `Internal` and a message naming the `ze show crashes` command that finds its crash record. A Set that ends this way discards its uncommitted edits, so nothing it changed is applied. The listener and every other call keep running, and the panic is counted in `ze_task_panics_total{component="gnmi",task="rpc"}` and `ze_gnmi_errors_total{code="Internal"}`.

## Authentication and authorization

gNMI supports three `auth-mode` values (`environment gnmi auth-mode` / `ze.gnmi.auth-mode`):

| Mode | Credentials | Identity and RBAC | Allowed listeners |
|------|-------------|-------------------|-------------------|
| `user` (default) | Single non-empty lowercase `username` and `password` gRPC metadata | Live AAA chain (`Service: "gnmi"`), enforcing `system authorization login-service` sets and the caller's authorization profile per RPC. | Any address with TLS; loopback may omit TLS. |
| `secret` | `authorization: Bearer <secret>` gRPC metadata compared in constant time (SHA-256 + `subtle.ConstantTimeCompare`) against `environment gnmi secret` (`ze.gnmi.secret`) | Shared `api` identity (`ReadOnly=false`), checked against the shared authorizer. | Any address with TLS; loopback may omit TLS. |
| `none` | None | Shared `api` identity (`ReadOnly=true`): `Capabilities`, `Get`, and `Subscribe` succeed; `Set` returns `PermissionDenied`. | Loopback only (`127.0.0.1` or `::1`). |

`secret` must be non-empty when `auth-mode` is `secret`, and unset when `auth-mode` is `user` or `none`. Invalid combinations are refused by `ze config validate`, commit, and reload (`config-gnmi-invalid`), and leave gNMI down at `ze start` (`doctor-service-not-started`) while the rest of Ze runs.

- **Per-RPC RBAC:** `Capabilities` answers any authenticated caller (and loopback `auth-mode none`). `Get` and `Subscribe` require `show config running`. `Set` checks `config edit`, `config set`, `config delete`, and `config commit` before opening a config session and returns `PermissionDenied` on refusal with running config unchanged.
- **Audit trail:** Failed logins write `auth-fail` entries under surface `gnmi` (naming the attempted username in `user` mode and empty in `secret` mode, never logging password or secret bytes). Committed `Set` calls write `config-commit` under `gnmi` with the real authenticated username in `user` mode (or `api` in `secret` mode), never a hardcoded `"gnmi"` actor.
- **STREAM revocation:** Open `Subscribe` STREAM connections for local users are re-checked continuously against live local users and `login-service` sets. Removing a user, rotating credentials/profiles, or excluding `gnmi` from its `login-service` set terminates the stream promptly with `Unauthenticated`.
- **Refused-login rate limiting:** In `user` and `secret` modes, each client (one IPv4 address, or one IPv6 `/64` prefix) may have 10 refused logins a minute, and a login still being checked counts until its check ends. Past the limit, Ze refuses that client before invoking AAA with gRPC `ResourceExhausted` and increments `ze_gnmi_login_refused_total{reason="limit"}`. The log names the client under `doctor-login-limited`, at most once a minute. These refusals have no audit entry.
- **Reload behavior:** Changing `auth-mode`, `secret`, `tls cert`/`key`, or config-driven `enabled` on a running gNMI server is refused pre-apply and requires restarting `ze`. User, profile, `login-service`, and `allow-from`/`deny-from` edits apply live on reload.
- **Source access lists:** `allow-from` and `deny-from` under `environment gnmi` choose which client addresses may connect. Ze closes a refused connection before any HTTP/2 exchange. The lists never relax the authentication or TLS a non-loopback listener needs, and Ze refuses a `Set` that would lock out the client that sent it. See [source access lists](source-access-lists).

## TLS

TLS is required on every non-loopback gNMI listener alongside an authenticating mode (`user` or `secret`). Loopback listeners (`127.0.0.1` or `::1`) can run without TLS. At `ze start`, a non-loopback listener missing TLS or authentication stays down under `doctor-service-not-started` while the rest of Ze keeps running. `ze config validate` and offline `ze doctor` report `config-gnmi-invalid`. gNMI TLS listeners enforce TLS 1.2 minimum and prefer `X25519MLKEM768`, P-384, P-521, X25519, and P-256 key-exchange groups. To enable TLS on the gNMI gRPC transport, set both cert and key.

Environment variables:

```text
ze.gnmi.tls.cert=/path/to/cert.pem
ze.gnmi.tls.key=/path/to/key.pem
```

YANG config:

```text
environment {
    gnmi {
        tls {
            cert /path/to/cert.pem;
            key /path/to/key.pem;
        }
    }
}
```

TLS certificates are loaded once at startup. Certificate rotation requires restarting the gNMI server.

Naming either file asks for TLS, and gNMI then serves TLS or nothing: it never falls back to clear text. When only one of the two files is set, when a file cannot be read, or when the certificate and key are not a valid pair, gNMI does not start. Nothing listens on its port, and Ze logs an error with the code `doctor-gnmi-tls-material` naming the file, why, and the fix. The rest of the daemon keeps running. Restore the file or correct `environment gnmi tls cert` / `key` (or `ze.gnmi.tls.cert` / `ze.gnmi.tls.key`), then restart Ze: run `sudo systemctl restart ze` when Ze runs under `ze.service`, otherwise run `ze signal stop` and start Ze again. A reload does not restart gNMI.

`ze doctor` reports the same cause before the daemon starts. Its `gnmi-tls-material` check loads the pair gNMI would serve, environment overrides included, and also reports a certificate that is expired or not yet valid as an error, and one within 30 days of expiry as a warning. It reports nothing when gNMI does not start or names no TLS file. `ze show diagnostic doctor-gnmi-tls-material` explains the code.

## External config commits

Config commits that originate outside gNMI (the web UI, the CLI, and the managed component) notify Subscribe STREAM subscribers. These external commits send a generic config-changed notification rather than per-path diffs.

## CLI status

Check gNMI server status from the SSH CLI:

```text
show gnmi
```

This returns JSON with: `enabled`, `listen-address`, `auth-mode`, `secret-set`, `tls-configured`, and `subscribers`.

## Prometheus metrics

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `ze_gnmi_requests_total` | counter | rpc | Total gNMI RPC requests. |
| `ze_gnmi_subscribe_active` | gauge | none | Active Subscribe STREAM connections. |
| `ze_gnmi_errors_total` | counter | rpc, code | gNMI RPC errors by gRPC status code. |
| `ze_gnmi_login_refused_total` | counter | reason | Total gNMI login attempts refused (`credential` or `limit`). |
| `ze_gnmi_source_refused_total` | counter | reason | Connections refused by a source access list (`denied` or `not-allowed`). |

Login-service exclusions on gNMI are counted centrally in `ze_aaa_login_service_refused_total{service="gnmi"}`.

## Usage with gnmic

### With `auth-mode user` (default)

Get running config over TLS with username and password:

```bash
gnmic -a 192.0.2.1:9339 --tls-ca /path/to/ca.pem -u alice -p your-password get --path /bgp/router-id
```

Commit a configuration change (requires read-write authorization; audited under `alice`):

```bash
gnmic -a 192.0.2.1:9339 --tls-ca /path/to/ca.pem -u alice -p your-password set --update-path /bgp/router-id --update-value 192.0.2.1
```

Subscribe to config changes:

```bash
gnmic -a 192.0.2.1:9339 --tls-ca /path/to/ca.pem -u alice -p your-password subscribe --path / --mode stream
```

### With `auth-mode secret`

```bash
gnmic -a 192.0.2.1:9339 --tls-ca /path/to/ca.pem --token your-shared-secret get --path /
gnmic -a 192.0.2.1:9339 --tls-ca /path/to/ca.pem --token your-shared-secret subscribe --path / --mode stream
```

## Limitations

- Subscribe POLL mode is not implemented.
- Telemetry SAMPLE mode (periodic counter streaming) is not supported.
- The gNMI path target field (multi-target) is not supported.
- TLS certificates are loaded at startup only; no hot rotation.
- External config commits (web, CLI) send a generic config-changed notification, not per-path diffs.

## See also

- [gRPC API](grpc-api)
- [REST API](rest-api)
- [YANG Model](yang-model)
- [Configuration](configuration)

> Adapted from [main/docs/guide/gnmi.md](https://github.com/ze-software/ze/blob/main/docs/guide/gnmi.md).
