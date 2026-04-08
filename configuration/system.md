> **Pre-Alpha.** This page describes behavior that may change.

The `system { }` block carries the identity of the Ze instance and the global settings that do not belong to a specific subsystem. Hostname and domain for archive filenames and log tags, user management for the SSH server, TLS listeners for the web UI and the Looking Glass, logging targets, and a few smaller knobs. The `environment { }` block sits alongside it and carries the cross-cutting runtime options.

This page covers the operator-facing pieces. The in-tree configuration guide carries the deeper material on any single block.

## System identity

```text
system {
    host   router1;
    domain dc1.example.com;
}
```

`host` and `domain` appear in archive filenames, in the SSH banner, and in log lines. Both support `$ENV` expansion: a value that starts with `$` is looked up as an environment variable.

```text
system {
    host   $HOSTNAME;
    domain $DOMAIN;
}
```

If the environment variable is empty or unset, the literal string is kept. When `host` is not configured, it defaults to `unknown`. Ze does not fall back to `os.Hostname()` automatically: the operator decides.

## Users and SSH

The user database and the SSH host key live in the Ze blob storage (`database.zefs`) and are created by `ze init`. `ze init` is interactive by default and prompts for a username, a password, an SSH host, and an SSH port. Defaults are `127.0.0.1:2222` and an auto-generated ED25519 host key.

Re-initialisation is blocked unless you pass `--force`. Force moves the old database to `database.zefs.replaced-<date>` as a backup and creates a new one, and it only works interactively so a piped stdin cannot accidentally wipe your credentials.

The SSH server shares the same user database as the web UI and the REST API. There is one list of users, and every surface reads from it.

## Web UI listener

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

When no TLS certificate is configured, Ze generates an ECDSA P-256 self-signed certificate on first start with SANs for `localhost`, `127.0.0.1`, `::1`, and the listen address. Real production deployments should put a real certificate in front of the port.

The `--insecure-web` command-line flag turns off authentication and forces the listener back to `127.0.0.1`. It exists for development. Do not use it on a public interface.

## Looking Glass listener

```text
environment {
    looking-glass {
        enabled true;
        server main {
            ip   0.0.0.0;
            port 3443;
        }
    }
}
```

The Looking Glass runs on its own port, separate from the web UI. It is read-only and unauthenticated by design. TLS is optional (`tls true`).

See [looking-glass](../interfaces/looking-glass.md) for the deeper reference.

## MCP listener

```text
environment {
    mcp {
        enabled true;
        server main {
            ip   127.0.0.1;
            port 8080;
        }
    }
}
```

The MCP server defaults to `127.0.0.1:8080`. That is deliberate: MCP is local-only unless you explicitly override it. Bearer-token authentication is available through `ze.mcp.token` or the `token` leaf.

## Logging

```text
environment {
    log {
        level        warn;
        backend      stderr;
        bgp.reactor  debug;
        bgp.routes   info;
        plugin.relay warn;
    }
}
```

`level` is the base level for every subsystem. The per-subsystem leaves override it. Backends are `stderr` (default), `stdout`, or `syslog` (with a `destination`). Full coverage in [logging](../operation/logging.md).

## DNS resolver

Ze has a built-in cached DNS resolver. Every component uses it, so there is one cache and one set of settings instead of one per subsystem.

```text
environment {
    dns {
        server     8.8.8.8:53;
        timeout    5;
        cache-size 10000;
        cache-ttl  86400;
    }
}
```

| Field | Default | Description |
|---|---|---|
| `server` | `""` | Upstream DNS server. Empty uses `/etc/resolv.conf`. |
| `timeout` | `5` | Query timeout in seconds (1 to 60). |
| `cache-size` | `10000` | Maximum cache entries. `0` disables caching. |
| `cache-ttl` | `86400` | Maximum cache TTL in seconds. `0` uses only the response TTL. |

The cache respects DNS response TTLs: entries expire at `min(response TTL, cache-ttl)`. Records with TTL 0 are never cached (RFC 1035).

## TCP and reactor settings

```text
environment {
    tcp {
        attempts 3;
    }

    reactor {
        update-groups true;
    }
}
```

`tcp/attempts` controls the connection retry count. `reactor/update-groups` toggles the cross-peer UPDATE grouping optimisation: when enabled (the default), peers that share the same encoding context share a single UPDATE build, and the wire bytes are fanned out to every group member. Disable it for ExaBGP-compatibility or when debugging per-peer encoding issues.

## PeeringDB integration

```text
system {
    peeringdb {
        url    "https://www.peeringdb.com";
        margin 10;
    }
}
```

Used by `ze resolve peeringdb max-prefix <ASN>`, which queries PeeringDB for each peer's ASN and updates the prefix maximums automatically with the configured margin. The URL is configurable for private mirrors.

## See also

- [Overview](overview.md) for the surrounding config model.
- [Editor workflow](editor-workflow.md) for the commit workflow.
- [Logging](../operation/logging.md) for the log surface.
- [Looking Glass](../interfaces/looking-glass.md), [Web UI](../interfaces/web-ui.md), [MCP](../interfaces/mcp.md) for the operator surfaces these blocks configure.

> Adapted from [main/docs/guide/configuration.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/configuration.md).
