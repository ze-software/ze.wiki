> **Pre-Alpha.** This page describes behavior that may change.

Fleet mode is Ze's answer to "I have 20 boxes and I want to manage their config from one place". A central hub process holds per-client configurations. Remote Ze instances connect to the hub over TLS, authenticate with a per-client token, and fetch their own configuration. If the hub is unreachable, clients fall back to their last cached config and continue running.

This is not the plugin transport layer (that is also TLS and also uses `plugin { hub { } }`, but for plugin RPCs). The fleet layer is built on top, and the same `plugin { hub { } }` block carries both.

## The shape of it

```text
    Central hub                        Remote nodes
    ┌──────────┐                  ┌──────────┐
    │ ze hub   │ <-- TLS -------  │ ze edge-01│
    │          │                  └──────────┘
    │ configs/ │ <-- TLS -------  ┌──────────┐
    │ edge-01  │                  │ ze edge-02│
    │ edge-02  │                  └──────────┘
    └──────────┘
```

The hub stores per-client configurations under its data directory. Each remote node connects, authenticates with its unique token, and receives the configuration the hub has stored for it. The config is applied through the normal commit workflow, which means rollback still works at the remote, and the archive still keeps a copy locally.

## Bootstrap

On a new remote node:

```bash
ze init --managed
```

`ze init --managed` creates a managed client database. It prompts for the SSH username and password (for local CLI access), the host and port for the SSH server, and the instance name used to identify the client to the hub.

Non-interactive bootstrap:

```bash
echo -e "admin\nsecret\n10.0.0.1\n2222\nedge-01" | ze init --managed
```

`--force` replaces an existing store, keeping the old `database/` directory as `database.replaced-<stamp>`. It asks for confirmation on a terminal unless `--yes` is given. A node can also be seeded from a backup artifact with `ze init --from <path or URL> [--sha256 <hex>]`; see [Backup and restore](backup-and-restore).

## Hub configuration

The hub declares which clients can connect. Each client has its own token.

```text
plugin {
    hub {
        server local {
            ip     127.0.0.1;
            port   1790;
            secret "local-plugin-secret-minimum-32-chars!!";
        }

        server central {
            ip     0.0.0.0;
            port   1791;
            secret "remote-plugin-secret-minimum-32-chars!";

            client edge-01 { secret "client-1-token-minimum-32-chars!!!!"; }
            client edge-02 { secret "client-2-token-minimum-32-chars!!!!"; }
        }
    }
}
```

Every server block is a TLS listener with its own secret (for the plugin RPC layer) and a list of clients (for the fleet layer). A client authenticates with its own per-client token, not the server secret. Secrets must be at least 32 characters.

## Client configuration

A managed client declares one outbound `client` block naming the hub it connects to.

```text
plugin {
    hub {
        server local {
            ip     127.0.0.1;
            port   1790;
            secret "local-plugin-secret-minimum-32-chars!!";
        }

        client edge-01 {
            host   10.0.0.1;
            port   1791;
            secret "client-1-token-minimum-32-chars!!!!";
            ca     central-hub-root;
        }
    }
}
```

`ca` names a `pki ca` entry holding the root of the certificate authority that issued the hub's certificate. The client validates the hub's chain against that root and refuses any other, so it never sends its token to a hub it did not authenticate. Each Ze runs its own local certificate authority, generated at first start, and issues short-lived certificates to its own components from it. On the hub, `show pki local-ca pem` prints that root; paste the output as it stands into `pki { ca central-hub-root { certificate "..."; } }` on the client. Leave `ca` unset when a public CA issued the hub certificate, and the system CA pool is used. Because the anchor is the issuer, a hub that presents a new certificate after a restart still validates.

The older `certificate-fingerprint` leaf is retired. A config that still sets it is refused, and the error names `ca <pki-ca-name>` as the replacement. An empty fingerprint used to turn certificate verification off.

`source-address <ip>` binds the outbound hub connection to a local address, for a hub that accepts one management address only or a route that leaves through an interface the hub does not expect. The address must exist on the host; without it the kernel picks the source of the outgoing route.

The `server local` block is still required: every Ze instance needs at least one local server for its own plugins and SSH. The `client edge-01` block is the outbound managed connection to the central hub.

## Managing the fleet

From the hub, every client configuration is a config in the hub's store, named `client-<name>.conf` so it cannot collide with the hub's own config file. You edit them with the normal editor, with history, archive, and rollback. Stop the hub daemon first: each of these commands opens the store in its own process, and a running hub answers every read from the tree it loaded at startup, so an edit made behind it changes nothing the hub serves.

```bash
ze config edit client-edge-01.conf
ze config history client-edge-01.conf
ze config archive backup client-edge-01.conf
```

A running hub can restore one client's config from a backup artifact on its own host, with no stop:

```
request data restore path /var/backups/edge-01.zefs config client edge-01
request data restore path /var/backups/fleet.zefs config name edge-01.conf client edge-01
```

The config becomes a new version of `client-edge-01.conf`, the hub pushes `config-changed` to that client, and the client fetches and applies it. The hub's own config does not change and the hub does not reload. `client <name>` is refused when the hub has no `client <name>` entry under `plugin hub server`. See [Backup and restore](backup-and-restore).

A running hub also takes a client config straight from a file, through the daemon. `ze data import client-edge-01.conf` on the hub's host, or `update data config name client-edge-01.conf content <base64>` on any command surface, commits it as a new version of that client's config and pushes `config-changed` to the client, with no hub reload. The name is refused when the hub has no `client edge-01` entry or serves no managed client, because no client would fetch it. See [Backup and restore](backup-and-restore#changing-the-store-on-a-running-router).

When you commit an edit, the hub notifies the connected client. The client fetches the new config, runs the same validators the editor ran, and applies it through its local commit workflow. If validation fails on the client, the change is rejected there and the client keeps the previous config.

## Resilience

**Partition tolerance.** Every client caches its last known good config locally. A client can start up, run, and reconfigure from its cache without ever reaching the hub.

**Fallback.** If the hub is unreachable at startup, the client starts with the cached config. If the hub becomes unreachable mid-operation, the client keeps running with its current config until the hub comes back.

**Reconnect.** Clients detect connection loss, back off, and reconnect automatically. When the connection is re-established, they fetch any updated config.

**Doctor on the hub.** The hub admits only the names it has a `client` entry for, each with its own secret. A client that connects under any other name is refused whatever token it sends, and so is a configured name with the wrong secret. `show doctor` on the hub lists each refusal under `doctor-managed-client-rejected` with the name the client claimed and the fix, never the token. The same check reports a second ze connecting under a name already connected, and a client that refused to apply the config the hub serves it. `doctor-managed-listener-unbound` reports a managed listen address the hub could not bind, and `doctor-managed-client-notify-dropped` a `config-changed` the hub could not deliver: that client runs its previous config until it fetches again, which it does each time it connects.

**Doctor.** On a managed client, `ze doctor` reports `doctor-hub-unreachable` (warning) when a bounded TCP dial to the configured hub fails. The probe uses the same `source-address` as the daemon, so its verdict matches what the daemon sees. TLS and authentication are not part of the probe.

## CLI overrides

A few flags override the in-config hub settings. Useful for operational edge cases.

```bash
ze --server 10.0.0.1:1791 --name edge-01 --token <secret> start
```

| Flag | Purpose |
|---|---|
| `--server <addr>` | Override the hub address. |
| `--name <name>` | Override the client name. |
| `--token <secret>` | Override the auth token. |

These are for ad-hoc starts. The config file is the normal path.

## The hub as a process

The hub is just Ze running in hub mode. There is no separate binary. `ze hub` starts the hub component alongside the normal daemon, and the `plugin { hub { server } }` blocks declare which listeners to bring up. You can run a standalone hub (no BGP) by giving it a minimal config with just the hub block, and you can run a hub on the same box as a BGP speaker if you prefer.

## See also

- [Starting and stopping](starting-and-stopping) for `ze init --managed`.
- [Archive and rollback](archive-and-rollback) for the per-client archive story.
- [Backup and restore](backup-and-restore) for backing up the hub's store and restoring a client's config.
- [In-tree fleet guide](https://github.com/ze-software/ze/blob/main/docs/guide/fleet-config.md) for the full reference.

> Adapted from [main/docs/guide/fleet-config.md](https://github.com/ze-software/ze/blob/main/docs/guide/fleet-config.md).
