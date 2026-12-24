> **Pre-Alpha.** This page describes behavior that may change.
>
> **Experimental (post-release).** The first release supports BGP and BMP. Fleet Management ships as an Experimental capability and is not a first-release supported protocol.

Fleet mode is Ze's answer to "I have 20 boxes and I want to manage their config from one place". One Ze, the hub, holds the full configuration of every other Ze, the managed clients. Each client connects to the hub over TLS, fetches its own configuration, and applies it. When you change a client's configuration on the hub, the hub tells that client, and the client fetches and applies the change. A client keeps running from its last configuration when the hub is down.

This is not the plugin transport layer. That layer also uses TLS and the `bus { hub { } }` block, for plugin RPCs. Fleet mode uses the same block, on a `server` entry of its own.

**Fleet web interface (`ze_fleet_ui`).** The fleet web UI (`/fleet/`) is an opt-in build tag outside `feature-gates.txt`. It is omitted from default shipped `ze` builds and built by default only in the fleet manager launchers `./zem` and `./zem-demo` (with the sample estate), or when enabled explicitly with `-tags "... ze_web ze_fleet_ui"`.

```text
        Hub                                Managed clients
    ┌──────────────┐                    ┌─────────────┐
    │ ze           │ ◄──── TLS ──────── │ ze  edge-01 │
    │              │                    └─────────────┘
    │ client-edge-01.conf               ┌─────────────┐
    │ client-edge-02.conf ◄─── TLS ──── │ ze  edge-02 │
    └──────────────┘                    └─────────────┘
```

What you get, and what you do not:

| Fleet configuration does | Fleet configuration does not |
|--------------------------|------------------------------|
| Keep one full configuration for each client, on the hub | Build a configuration from a template. Each client has its own file |
| Push a change to the one client it belongs to | Roll a change out to a group of clients in stages |
| Track each device's connection state, labels, version, configuration state, hardware inventory, component health, up to 7 days of bounded metric history, hub-derived fleet alarms with episode history, and a centralized fleet audit log | Automatically enroll undeclared devices, acknowledge or silence alarms, or replace Prometheus for arbitrary metrics and long-term retention |
| Keep a client running when the hub is down | Run a device without its hub-served or cached configuration |

This guide follows the order of a first deployment:

1. [Set up the hub](#1-set-up-the-hub)
2. [Write each client's configuration](#2-write-each-clients-configuration)
3. [Provision a client](#3-provision-a-client)
4. [Start the client](#4-start-the-client)

Then the daily work: [change a client's configuration](#change-a-clients-configuration),
[what happens when the hub is down](#when-the-hub-is-down),
[leave and rejoin the fleet](#leave-and-rejoin-the-fleet),
[when a client holds](#when-a-client-holds),
[inspect the fleet](#inspect-the-fleet), and
[troubleshooting](#troubleshooting). The [reference](#reference) is at the end.

## 1. Set Up the Hub

The hub is an ordinary Ze. It becomes a hub when one `server` block of its
configuration lists the clients it accepts. You can assign optional labels to
each client and select a `pki` certificate for the managed listener. In this
example `hub-managed` is a `pki certificate` entry of the same configuration.

```
bus {
    hub {
        server local {
            ip 127.0.0.1;
            port 1790;
            secret "local-plugin-secret-of-32-characters";
        }
        server central {
            ip 0.0.0.0;
            port 1791;
            secret "remote-plugin-secret-of-32-character";
            certificate hub-managed;
            client edge-01 {
                secret "edge-01-secret-of-at-least-32-chars";
                label site {
                    value lon;
                }
            }
            client edge-02 {
                secret "edge-02-secret-of-at-least-32-chars";
            }
        }
    }
}
```

Four rules apply to this block:

- **One entry and one secret for each client.** The name is the client's
  identity. The secret belongs to that name only. The hub refuses it under
  another client's name. A secret has 32 characters or more.
- **The clients need their own port.** The first `server` block is the one the
  hub's local plugins use. The block that lists clients is a different block
  with a different port, `1791` here.
- **A client connects to the block that lists it.** With two blocks that list
  clients, the hub refuses a client on the address of the other block. List a
  client under both blocks if it must reach both. Give the client identical
  `label` entries under every block that declares it. Each client accepts up to
  32 `label <key> { value <val>; }` entries.
- **Certificate and scale limits.** Optional `certificate <name>` names a
  `pki { certificate <name> }` entry (`pki-certificate`) for the managed
  listener. Every serving block on a hub shares one certificate. A hub declares
  up to 4,096 distinct clients across its serving blocks, caps concurrent
  unauthenticated handshakes at 32 (releasing each slot as soon as
  authentication finishes), and bounds inbound authenticated wire lines at
  about 1.4 MiB (base64 of the 1 MiB held-config cap plus 64 KiB framing).

### Live Reload and Certificate Switching

Changes to managed listener addresses, `certificate`, client declarations,
secrets, and labels apply on live reload (`commit` or SIGHUP) without
restarting the hub:

- Adding a client lists it immediately and admits it on first connection.
- Changing `bus hub allow-from` or `deny-from` applies to new connections without
  dropping the sessions already open. See [Source access lists](source-access-lists).
- Removing a client closes its active session during the reload and keeps its
  device record marked `removed`, leaving its config file and any held
  divergence record intact.
- Changing a client's secret closes its active session so it reconnects with
  the new secret.
- Changing `certificate <name>` or renewing its material in `pki` installs the
  new certificate for the next TLS handshake without closing open sessions. An
  undefined certificate name refuses the reload and keeps the running config.

Renewing a leaf under the same CA requires no client change. Switching to a
certificate issued by a different CA requires ordering because each client
holds one trust anchor at a time:

1. Add the new CA and certificate to `pki` on the hub, update
   `bus hub server <block> certificate <name>`, and commit. Connected clients
   keep their open sessions while new handshakes receive the new certificate.
2. Update each connected client's config on the hub with the new `pki ca` block
   and `bus hub client <name> ca <new-ca>`. When a client applies the update,
   it closes its old session and reconnects with the new anchor with no restart.
3. Re-provision any device that was offline during the switch with
   `ze init --managed --force --hub-ca <file>`.

Start the hub with `ze start`. A managed listener with no configured `certificate` uses this daemon's local CA (stored in the live store by default, or selected with `pki { local-ca { type location | blob; ... } }`). Print its public root certificate now and save it for step 3:

```bash
ze show pki local-ca pem > hub-root.pem
```

The hub keeps its selected CA for the life of the daemon. The exported root is public and holds no private key. To preserve the same CA when moving a hub to another host, use `pki local-ca type location` pointing at a private `0700` directory with `ca-cert.pem` and `ca-key.pem`.

## 2. Write Each Client's Configuration

The hub stores one full configuration for each client, under the name
`client-<name>.conf`. Write it as you write any Ze configuration, and add the
`client` block that tells the client where its hub is:

```
bus {
    hub {
        server local {
            ip 127.0.0.1;
            port 1790;
            secret "local-secret-of-at-least-32-characters";
        }
        client edge-01 {
            address 10.0.0.1;
            port 1791;
            secret "edge-01-secret-of-at-least-32-chars";
        }
    }
}
```

The `client` block must be there. The name and the secret are the ones in the
hub's `client edge-01` entry. A client that applies a configuration with no
`client` block stops following its hub.

Give the file to a running hub, on the hub's own host:

```bash
ze data import client-edge-01.conf
```

The hub keeps it as a new version of that client's configuration. It refuses a
name that has no `client` entry in step 1, because no client would fetch it.

## 3. Provision a Client

On the new client, `ze init --managed` asks for what the first start needs.
It asks for the usual SSH login, then for three things about the hub:

| Prompt | What to enter |
|--------|---------------|
| `name` | The client's name on the hub, `edge-01` |
| `hub address` | The hub's address and port, `10.0.0.1:1791` |
| `hub token` | The secret of this client's entry on the hub |

You also choose how the client makes sure that it talks to your hub and not
to something else. The client checks the hub before it sends its secret.
Choose one of these:

| Choice | Command | When to use it |
|--------|---------|----------------|
| Give the hub's root | `ze init --managed --hub-ca hub-root.pem` | The safe choice. Copy `hub-root.pem` from step 1 to the client first |
| Trust on first use | `ze init --managed --hub-trust-first-use` | When you cannot copy a file to each device, and you trust the network during provisioning |
| Neither | `ze init --managed` | Only when a public certificate authority issued the hub's certificate |

**Give the hub's root.** The client checks every connection, the first one
included, against that root. It refuses a hub that the root did not issue.

**Trust on first use.** The first start accepts the hub that answers, one
time. It keeps the certificate authority that this hub presents and prints
its SHA-256. It checks every later connection against the authority it kept.
To be sure of what it kept, compare the printed SHA-256 with the hub's root.
First use never happens a second time. To trust a different hub, run
`ze init --managed --force` again.

With either choice, the client keeps the root in its store. Its configuration
then needs no certificate settings at all.

To provision with no prompt, give the seven answers on standard input:

```bash
echo -e "admin\nsecret\n127.0.0.1\n2222\nedge-01\n10.0.0.1:1791\nedge-01-secret-of-at-least-32-chars" \
    | ze init --managed --hub-ca hub-root.pem
```

The seven lines are: SSH user, SSH password, SSH address, SSH port, client
name, hub address, hub token.

## 4. Start the Client

```bash
ze start
```

On this first start the client connects to the hub, checks it, fetches its
configuration, checks the configuration, keeps a copy and starts. Every later
start is the same command.

You can leave the hub address and the token empty at `ze init`. Then give them
at the first start. The flags go before `start`:

```bash
ze --server 10.0.0.1:1791 --token "edge-01-secret-of-at-least-32-chars" start
```

When the first start lacks a value, it stops and names the value and the flag
that gives it.

## Change a Client's Configuration

Edit the client's file and give it to the running hub again:

```bash
ze data import client-edge-01.conf
```

The hub tells `edge-01` at once. The client then does four things:

1. It fetches the new configuration.
2. It checks it with the same checks as `ze config validate`.
3. It applies it.
4. It tells the hub the result.

A client that refuses the configuration keeps the one it runs. The hub shows
the refusal and its reason in `show doctor`.

A change reaches the client it belongs to and no other. To change ten
clients, import ten files. A client that is not connected gets the change the
next time it connects.

### Push Race and Timeout Hardening

- **Active-config CAS check.** Before committing a hub-pushed configuration,
  the client checks that its active configuration still matches the version it
  ran when it fetched. If a local change happened in between, the client
  applies nothing, fetches once more, and holds.
- **Bounded RPC timeouts.** Each `config-fetch` round-trip has a 30-second
  timeout to allow up to 16 MiB configurations on slower links. The hub's
  `config-changed` push waits up to 10 seconds. If a push fails or times out
  while another operation is running, the hub drops the connection so the
  client reconnects and refetches cleanly. `--connect-timeout` (default `5s`)
  bounds TCP connect, TLS handshake, and first-start authentication.

### Hash-Chain Drift Detection and Diff Resync

Both the hub and each client fold every applied configuration change into a
persistent 40-hex SHA-1 configuration hash chain (`meta/managed/chain-state` on
the client, `meta/managed/client/<name>/chain` on the hub). The client compares
its chain head with the hub on every managed reply, including its 30-second
heartbeat (`ping`, with a 10-second reply timeout).

When the client's previous version exists in the hub's versioned history and a
line diff is smaller than the full file, the hub sends a deterministic line
diff (`mode: "diff"`). If a non-holding client detects a chain mismatch, it
requests a diff-based resync and falls back once to full configuration replay
(`mode: "full"`) if the diff fails verification or validation. First boot,
operator revert, missing base history, and oversized diffs always send the full
configuration. A client that holds a local edit never auto-resyncs over its
change.

**To move a client to another hub, or to change its secret,** change the
`client` block in its configuration. The client applies the configuration and
reconnects with the new values. It needs no restart. Change the secret in the
hub's `client` entry at the same time, or the client cannot come back.

**To restore a client's configuration from a backup,** on a running hub:

```
request data restore path /var/backups/edge-01.zefs config client edge-01
```

The hub pushes the restored configuration as it pushes any change. The hub
refuses the restore if the hub does not serve that client, or before staging if
the configuration requires saved IRR records or firewall DNS answers. To
include those saved records, run `ze request fleet disable` on the client, stop
Ze there, and restore the backup directly on the client with
`ze data restore <file> config`.

**To edit with the configuration editor,** run the command on the hub's own
host from the directory holding the hub's store (`ze.config.dir`):

```bash
ze config edit client-edge-01.conf
```

The command opens the store in the folder its path names, so running a bare
name outside `ze.config.dir` finds no store. The editor runs inside the running
hub. When you commit, the hub records a new version of that client's
configuration and pushes it to the client, as it pushes an import. The file
must exist first. Give the hub the first version with `ze data import`. The hub
refuses to open the editor for a client that no hub `server` block declares.

The history of a client's configuration uses the same name:

```bash
ze config history client-edge-01.conf
```

`ze config archive <name>` is not per client. It archives the hub's own
configuration.

## When the Hub Is Down

A client does not need its hub to run.

| Situation | What the client does |
|-----------|----------------------|
| The hub goes down while the client runs | It keeps its configuration and tries the hub again |
| The client starts and the hub is down | It starts from the copy it kept, and tries the hub in the background |
| The hub comes back | The client reconnects and fetches the configuration if it changed |
| The first start, with no copy yet, and the hub is down | It stops with an error. It has no configuration to run |

The client waits 1 second before the first new attempt, then twice as long
each time, up to 60 seconds.

## Leave and Rejoin the Fleet

A managed client freezes local configuration changes while it follows a hub,
both running and stopped. Local commits, SSH uploads, imports, restores, and
stored rollbacks are refused with `fix: request fleet disable`.

To make a local change or disconnect from the hub, leave the fleet on the
client:

```bash
ze request fleet disable
```

This sets `meta/instance/managed` to `false`, closes the hub connection, and
unfreezes local configuration writes without restarting Ze or changing the
running configuration. It works offline and when the client is stopped.

To rejoin the fleet on the client:

```bash
ze request fleet enable
```

This sets `meta/instance/managed` to `true`. A running client that started as
managed reconnects immediately without restart. A client started outside the
fleet connects at its next `ze start`. The command is refused if the client's
configuration has no `bus hub client` block.

Check a client's managed state with:

```bash
ze cli -c "show fleet | status"
```

| Field | Values | Meaning |
|-------|--------|---------|
| `managed` | `true`, `false` | Whether the device is marked as managed |
| `frozen` | `true`, `false` | Whether local configuration writes are frozen |
| `client` | `running`, `stopping`, `stopped`, `not-started`, `no-daemon` | Lifecycle state of the outbound hub client |
| `connection` | `connected`, `not-connected`, `no-daemon` | Whether an authenticated hub session is open |
| `holding` | `holding`, `not-holding`, `no-daemon` | Whether the client refused hub updates at its last fetch |
| `chain-hash` | `<40-hex>`, `none` | Current persisted or runtime SHA-1 chain head (`meta/managed/chain-state`) |
| `chain-state` | `in-sync`, `mismatched`, `uninitialized`, `no-daemon` | Whether the client hash chain matches its hub |
| `last-resync` | `none`, `diff`, `full-replay` | Method used for the latest hub-driven apply in this run |

## When a Client Holds

A client remembers the hash of the last configuration its hub gave it in
`meta/managed/base-version`. When its active configuration differs from that
baseline, the client holds. It keeps running its own configuration, stays
connected, refuses hub pushes, and uploads a copy of its running configuration
(up to 1 MiB) to the hub for operator review.

On the client, `ze doctor` reports `doctor-managed-diverged` and
`show fleet | status` reports `diverged`, `holding`, `held-by-hub`, and
`revert-offered`. On the hub, `show doctor` reports
`doctor-managed-client-diverged` (or `doctor-managed-client-rejected` with a
`holding:` reason if the hub holds no copy).

Inspect held divergences on the hub:

```bash
ze show fleet divergence list
ze cli -c "show fleet divergence | limit name edge-01"
```

Resolve a hold from the hub in one of two ways:

- **Adopt the client's configuration** so it becomes the hub's configuration:

```bash
ze update fleet divergence name edge-01 adopt version <device-version>
```

- **Revert the client** back to the hub's configuration:

```bash
ze request fleet divergence name edge-01 revert version <device-version> hub-version <hub-version>
```

Both commands require a running hub, edit permission, and exact hash matches
from `show fleet divergence | limit name <client>`. If a client's configuration exceeds
the 1 MiB upload cap, export it on the client with
`ze data cat file/active/<name>.conf > client-<name>.conf` and import it on the
hub, or disable fleet mode on the client, roll back to the hub's version with
`ze config rollback <N>`, and re-enable fleet mode.

## Inspect the Fleet

All hub fleet inspection commands work on every command surface (CLI, SSH, MCP,
REST, gRPC, and web CLI) and enforce post-pipe per-device RBAC against
`show fleet device | limit name <device>` before applying pipe filters or
counts. Restricted operators only see devices their authorization profile
permits. Naming an unknown device, or one the operator may not read, is refused
with the same error, which lists devices the operator can read.

### Device Registry

```text
show fleet devices
show fleet devices | limit label site=lon
show fleet device | limit name edge-01
```

`show fleet devices` lists every declared device (plus any removed device with
retained history), its connection state, configuration state (`in-sync`,
`pending`, `rejected`, `diverged`, `never-fetched`), labels, hub and device
versions, fetch timestamps, and remote address. Filter by declared label with
`| limit label <key>=<value>`. `show fleet device | limit name <name>` returns full session,
fetch, and acknowledgement details for one device.

### Inventory and Health

Managed clients push bounded hardware inventory reports on connect and every 24
hours (excluding raw SMART data and block-device serials) and component health
reports on connect and every 5 minutes (matching `/health`). The hub persists
the latest accepted snapshots across disconnects and restarts without marking
components down on disconnect.

```text
show fleet device inventory | limit name edge-01
show fleet device health | limit name edge-01
show fleet health
```

Devices that have not reported yet appear with `reported: false` and
`status: not-reported` (counted under `unreported` in `show fleet health`).

### Metric History

Managed clients push a fixed set of 15 operational figures (`sample-report`) at
the hub's configured interval: `cpu-used`, `memory-used`, `memory-total`,
`storage-used`, `storage-total`, `load-1m`, `uptime`, `interfaces-up`,
`interfaces-configured`, `traffic-in`, `traffic-out`, `bgp-peers-established`,
`bgp-peers-configured`, `routes-held`, and `subscriber-sessions`.

The hub keeps dual-resolution rings per device: 1-minute buckets for 1 day and
15-minute buckets for up to 7 days with aligned per-minute peaks. Configure
sampling and storage budgets under `bus { hub { history { ... } } }`:

```
bus {
    hub {
        history {
            interval 60;
            retention-days 7;
            device-budget-bytes 1048576;
            hub-budget-bytes 2147483648;
        }
    }
}
```

| Leaf | Range | Default | Description |
|------|-------|---------|-------------|
| `interval` | `0..3600` seconds | `60` | Seconds between sample reports (`0` disables sampling) |
| `retention-days` | `1..7` days | `7` | Maximum coarse history retention per device |
| `device-budget-bytes` | `4096..max` bytes | `1048576` (1 MiB) | Per-device persisted byte cap (oldest buckets evict first) |
| `hub-budget-bytes` | `4096..max` bytes | `2147483648` (2 GiB) | Hub-wide persisted byte cap (reserves 4,096 bytes per device) |

Query metric history with:

```
show fleet sample latest
show fleet sample latest | limit rank cpu-used | first 10
show fleet sample latest | limit label site=lon | reduce
show fleet sample series | limit figure cpu-used | limit label site=lon | limit from 2026-11-24T00:00:00Z | limit until 2026-11-25T00:00:00Z | reduce | points 300
show fleet sample storage
```

### Fleet Alarms and Cause Hiding

The hub derives active alarms and bounded closed episode history across nine
alarm kinds: `device-offline`, `component-down`, `component-degraded`,
`config-diverged`, `config-rejected`, `config-resync-failed`, `resource-high`,
`software-behind`, and `history-full`.

While a device is offline, stale `component-down`, `component-degraded`,
`config-resync-failed`, and `resource-high` alarms stay open and carry
`hidden-behind` pointing to the open `device-offline` alarm identifier.
`config-diverged`, `config-rejected`, `software-behind`, and `history-full`
stay visible. Configure thresholds, grace delays, and retention under
`bus { hub { alarms { ... } } }` (all apply live on reload):

```
bus {
    hub {
        alarms {
            offline-delay 300;
            resource-cpu-percent 90;
            resource-memory-percent 90;
            resource-storage-percent 90;
            resource-duration 300;
            software-behind-versions 1;
            retention-days 7;
            max-episodes-per-device 512;
            max-episodes-hub 65536;
        }
    }
}
```

Query open alarms and episode history with (page sizing uses `| first <N>`):

```text
show fleet alarm
show fleet alarm | limit hidden false
show fleet alarm | limit hidden true
show fleet alarm | limit severity critical | first 100
show fleet alarm | limit kind device-offline | limit device edge-01
show fleet alarm history | limit name edge-01
show fleet alarm history | limit name edge-01 | first 50
```

### Centralized Fleet Audit Log

The hub persists fleet lifecycle events in an append-only, bounded audit log
under `meta/fleet/audit`. Tune retention under `bus { hub { audit { ... } } }`:

```
bus {
    hub {
        audit {
            max-entries 10000;
        }
    }
}
```

`max-entries` accepts `100..100000` and defaults to `10000`. The hub records
twelve built-in event types: `device.connect`, `device.disconnect`,
`config.fetch`, `config.push`, `config.ack`, `config.reject`, `config.held`,
`divergence.adopt`, `divergence.revert`, `fleet.disable`, `fleet.enable`, and
`fleet.receipt.gap`.

Offline `request fleet disable` and `request fleet enable` changes on a device
are saved in its local bounded receipt outbox (`meta/managed/audit-receipts`,
1,024-entry cap) and drained to the hub in batches of up to 32 entries on
authenticated reconnect. Overflow evicts the oldest receipts and reports a
`fleet.receipt.gap` event on reconnect.

Query the hub audit log with (requires both `show fleet audit` and `show fleet device | limit name <device>` in the caller's authorization profile):

```text
show fleet audit
show fleet audit | limit device edge-01 | limit type config.fetch
show fleet audit | limit since 2026-11-28T00:00:00Z | limit until 2026-11-29T00:00:00Z
```

## Troubleshooting

Start with `show doctor` on the hub, and `ze doctor` on the client.

| What you see | Cause | Fix |
|--------------|-------|-----|
| The first start stops and names a missing value | `ze init` did not get the hub address, the name, or the token | Give it with `--server`, `--name`, or `--token` |
| The first start fails and names a CA certificate of the hub's chain | That certificate breaks a rule of RFC 5280, such as a CA that may not sign certificates | Follow the `fix:` line, which repairs the certificate. `ze init` does not help |
| `doctor-hub-certificate-unverified` on the client | Client refused the hub certificate (unknown issuer, wrong host, expired, a chain that breaks RFC 5280) or its `pki ca` is undefined | Follow the doctor fix: update `pki ca`, run `ze init --managed --force --hub-ca <file>`, or set `bus hub server <block> certificate` on the hub |
| `doctor-hub-handshake-failed` on the client | TCP succeeded but TLS handshake failed without a certificate verification error | Run `ze show doctor` on the hub (check handshake cap or unbound listener) or verify `address` and `port` |
| `doctor-hub-auth-rejected` on the client | TLS succeeded but the hub refused the client's name or secret | Check `doctor-managed-client-rejected` on the hub and fix the client entry or secret |
| `doctor-managed-certificate-refused` on the hub | A remote device rejected the hub's managed TLS certificate | Run `ze doctor` on the device or update `bus hub server <block> certificate` on the hub |
| `doctor-managed-handshake-saturated` on the hub | All 32 unauthenticated handshake slots were occupied at once | Check `ze show fleet devices` and inspect the remote addresses holding slots |
| `doctor-managed-server-unavailable` on the hub | The hub could not start its managed server | Run `ze show doctor` and `ze show errors` on the hub to see the startup failure |
| `doctor-managed-listener-unbound` on the hub | The hub cannot bind the address of a clients' `server` block | Correct the address or free the port |
| `doctor-hub-managed-collision` on the hub | A clients' `server` block shares the address of the first `server` block | Give the clients' `server` block its own port |
| `doctor-managed-client-rejected` on the hub | Wrong secret, unknown name, duplicate active name, oversize wire line, refused config, or holding client | Read the reason in the row, fix the entry or client config, or resolve the hold |
| `doctor-managed-config-refused` on the client | The configuration the hub sent does not pass the client's checks. The client keeps the one it runs | Read the cause with `show log recent \| limit level warn \| limit component hub.managed` on the client, then correct the client's configuration on the hub |
| `doctor-managed-client-notify-dropped` on the hub | A connected client did not accept a `config-changed` notice | Usually none. The hub drops that connection and the client refetches on reconnect |
| `doctor-managed-config-fetch-undelivered` on the hub | Sending a built `config-fetch` answer failed over the live connection | Check network connectivity. The client retries or refetches on reconnect |
| `doctor-managed-device-record-unwritable` / `unreadable` on the hub | Device registry history could not be written or decoded | Run `ze show data check`. The next device event retries or replaces the record |
| `doctor-hub-unreachable` on the client | The client cannot reach the hub, or `config-fetch` exceeded its 30-second timeout | Check the address, link, and hub load. The client keeps running and retrying |
| `doctor-hub-client-missing` on the client | The client applied a configuration with no `bus hub client` block | Add the `client` block on the hub, then run `ze init --managed --force` on the client |
| `doctor-managed-diverged` (client) / `doctor-managed-client-diverged` (hub) | The client runs a configuration that differs from its last hub baseline | See [When a Client Holds](#when-a-client-holds) |
| `doctor-managed-report-failed` on the client | Periodic `inventory-report` or `health-report` failed, exceeded 64 KiB, timed out, or was refused | Run `ze show doctor` and verify hub connectivity and version. Clears on next accepted report |
| `doctor-managed-history-checkpoint-failed` / `capacity-pressure` / `corrupt` on the hub | Metric history checkpoint failed, hit its byte cap, or skipped a corrupt shard at startup | Run `ze show data check` and `ze show fleet sample storage`. Adjust budgets or retention if under pressure |
| `doctor-managed-alarm-write-failed` / `corrupt` on the hub | Persisting an alarm shard failed or a corrupt shard was skipped at startup | Run `ze show data check` and `ze show fleet alarm`. The next transition replaces a damaged shard |
| `doctor-managed-chain-drift` on the client or hub | Client and hub SHA-1 hash chains disagreed and both diff resync and full replay failed | Run `show fleet \| status` on the client and `ze show fleet alarm` on the hub, fix the cause, and let the client resync |
| `doctor-managed-chain-unreadable` on the client or hub | Persisted chain key (`meta/managed/chain-state` or `meta/managed/client/<name>/chain`) failed read, write, or decode | Run `ze show data check`. The next confirmed full replay overwrites and heals the key |
| `doctor-managed-audit-write-failed` / `dropped` / `corrupt` on the hub | Hub fleet audit persistence failed, queue dropped events or saw a device receipt gap, or startup skipped corrupt keys | Run `ze show data check`, review `ze show warnings`, and inspect `ze show fleet devices` |
| `doctor-managed-audit-receipt-gap` on the client | Device offline mode-change receipt outbox (`meta/managed/audit-receipts`) overflowed 1,024 entries or failed decode | Run `ze show data check` and `show fleet \| status`. Reconnect to drain pending receipts |

## Reference

### `ze init` Options for a Managed Client

| Option | Meaning |
|--------|---------|
| `--managed` | Make this Ze a managed client |
| `--hub-ca <file>` | The hub's root, one PEM certificate of a certificate authority. Needs `--managed` |
| `--hub-trust-first-use` | Keep the certificate authority the hub presents on the first connection. Needs `--managed`, and cannot be given with `--hub-ca` |
| `--force` | Replace an existing store, to provision again |

### `ze start` Flags

The flags go before the command: `ze --server 10.0.0.1:1791 start`.

| Flag | Environment | Meaning |
|------|-------------|---------|
| `--server <host:port>` | `ze.managed.server` | Hub address |
| `--name <name>` | `ze.managed.name` | Client name |
| `--token <secret>` | `ze.managed.token` | Client secret |
| `--connect-timeout <duration>` | `ze.managed.connect.timeout` | Time allowed per attempt to connect, verify TLS, and authenticate at first start. `config-fetch` has its own 30-second bound. Default `5s` |
| (none) | `ze.managed.tls.insecure` | Do not check the hub's certificate. For development only. The client sends its secret to an unchecked hub |

`--server`, `--name`, and `--token` replace what `ze init` stored, and what the
`client` block of the configuration says, for as long as that Ze runs. Use them
for a first start and for troubleshooting.

### The `client` Block of a Client's Configuration

| Leaf | Meaning |
|------|---------|
| `address`, `port` | The hub's IP address or DNS name, and its TCP port |
| `secret` | The client's secret on the hub |
| `ca <name>` | Optional. A `pki ca` entry that holds the hub's root. It replaces the root the client's store keeps |
| `source-address <ip>` | Optional. The local address the client connects from |

A client that was provisioned with `--hub-ca` or `--hub-trust-first-use` needs
no `ca`. Use `ca` to put the hub's root in the configuration instead. Paste
what `ze show pki local-ca pem` prints into a `pki ca` block, and name that
block.

```
pki {
    ca fleet-hub-root {
        certificate "-----BEGIN CERTIFICATE-----
MIIB...
-----END CERTIFICATE-----";
    }
}
```

### What the Client Keeps in Its Store

| Key | Holds | Written by |
|-----|-------|------------|
| `meta/instance/managed` | `true` for a managed client, `false` after leaving the fleet | `ze init --managed`, `request fleet disable`, `request fleet enable` |
| `meta/instance/name` | The client's name | `ze init` |
| `meta/managed/hub/address` | The hub's address, for the first start | `ze init --managed` |
| `meta/managed/hub/token` | The client's secret, for the first start | `ze init --managed` |
| `meta/managed/hub/ca` | The hub's root | `ze init --hub-ca`, or the first start with first use |
| `meta/managed/hub/trust` | `first-use` when first use was chosen | `ze init --hub-trust-first-use` |
| `meta/managed/base-version` | Hash of the last configuration the hub gave this client | Client at first start, after applying a hub config, and when a hold settles |
| `meta/managed/chain-state` | Persisted SHA-1 configuration hash chain state (`version` and `chain`) | Client at first start, after diff or full apply, and on re-anchor |
| `meta/managed/audit-receipts` | Bounded offline outbox (up to 1,024 entries) of local `fleet.disable` and `fleet.enable` receipts | `request fleet disable`, `request fleet enable`, and client drain on reconnect |

Use `request fleet disable` and `request fleet enable` to change
`meta/instance/managed` while Ze runs.

### Prometheus Metrics

| Metric | Side | Type | Description |
|--------|------|------|-------------|
| `ze_managed_clients_declared` | Hub | Gauge | Number of managed clients declared in the running hub config |
| `ze_managed_clients_connected` | Hub | Gauge | Number of managed clients currently connected |
| `ze_managed_handshakes_pending` | Hub | Gauge | Unauthenticated managed handshakes currently in progress |
| `ze_managed_config_fetch_total` | Hub | Counter (`result`) | `config-fetch` requests served (`served`, `current`, `error`) |
| `ze_managed_config_changed_pushed_total` | Hub | Counter | `config-changed` notifications pushed to connected clients |
| `ze_managed_device_records_written_total` | Hub | Counter (`result`) | Managed device history writes (`ok`, `failed`) |
| `ze_managed_config_held_total` | Hub | Counter (`result`) | Held config copies uploaded by clients (`stored`, `refused`) |
| `ze_managed_chain_mismatches_total` | Hub | Counter | SHA-1 hash-chain mismatches observed by the hub |
| `ze_managed_chain_resyncs_total` | Hub | Counter (`method`, `result`) | Hub-observed chain resync outcomes (`diff`, `full`, `reanchor` x `ok`, `failed`) |
| `ze_managed_client_chain_mismatches_total` | Client | Counter | SHA-1 hash-chain mismatches detected by the managed client |
| `ze_managed_client_resyncs_total` | Client | Counter (`method`, `result`) | Resync attempts performed by the managed client |

## See also

- [Starting and stopping](starting-and-stopping) for `ze init` and `ze start`.
- [Archive and rollback](archive-and-rollback) for the history of each client's configuration.
- [Backup and restore](backup-and-restore) for backing up the hub's store and restoring a client's configuration.
- [In-tree fleet guide](https://github.com/ze-software/ze/blob/main/docs/guide/fleet-config.md) and the [design page](https://github.com/ze-software/ze/blob/main/docs/architecture/fleet-config.md) for the protocol and the reasons.

> Adapted from [main/docs/guide/fleet-config.md](https://github.com/ze-software/ze/blob/main/docs/guide/fleet-config.md).
