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

If the environment variable is empty or unset, the literal string is kept. When `host` is not configured, it defaults to `os.Hostname()`.

On the appliance build, Ze also sets the kernel host name (what `uname -n`, syslog and the shell prompt show) from `system host`, at start and on every reload that changes it, after checking it is an RFC 1123 host name. A refused `sethostname` logs one warning and `ze doctor` reports `doctor-system-host-not-applied`; the commit is not refused. With `system host` unset the kernel keeps the image's name. After expansion, `host` must be a valid RFC 1123 host name, or the commit is refused. A distro build never calls `sethostname`: the operating system owns the name there.

## Users and SSH

The user database and the SSH host key live in the live store directory (`database/`) and are created by `ze init`. (`database.zefs` is used for backup artifacts and appliance seeds.) `ze init` is interactive by default and prompts for a username, a password, an SSH host, and an SSH port. Defaults are `127.0.0.1:2222` and an auto-generated ECDSA P-384 host key (`ssh_host_ecdsa_key`; existing `ssh_host_ed25519_key` files continue to load unchanged).

The same `database/` store also holds **runtime state** that must survive a restart: BFD authentication sequence numbers, DDoS baselines, the NTP last-sync time, and traffic-control qdisc snapshots. That store is opened whenever a config directory is pinned, including when the config itself is read from a file rather than from stored versions. Which backend holds the *config* does not decide whether runtime state survives a restart.

When no config directory is pinned, runtime-state persistence stays a best-effort no-op, so a read-only or ephemeral deployment still starts.

Re-initialization is blocked unless you pass `--force`. Force moves the old `database/` tree to `database.replaced-<stamp>` (and an existing blob to `database.zefs.replaced-<stamp>`) as a backup and creates a new one, and it only works interactively unless `--yes` is given.

The SSH server shares the same user database as the web UI and the REST API. There is one list of users, and every surface reads from it.

Two forms of password are accepted in the config: `password "$2a$10$..."` (pre-hashed bcrypt) and `plaintext-password "secret"` (auto-hashed to bcrypt at commit time and removed from the persisted config). The password is never stored in plaintext.

A weak password is named, never refused. Ze judges the plaintext before hashing it and warns when it is shorter than 8 characters or is one of `password`, `123456`, `12345678`, `qwerty`, `admin`, `letmein`, `root` or `changeme` (compared case-insensitively, whole value only). The password is still set and the commit succeeds with exit code 0. The warning names the leaf and the rule, never the password, and appears where you are looking: on stderr for `ze config set` and `ze passwd`, in the commit status line of the CLI editor, and in the daemon log for a loaded file or a REST, gRPC or gNMI commit. Every command that echoes a sensitive value back, such as the `set ... plaintext-password` acknowledgement, prints `/* SECRET-DATA */` in its place.

Every credential surface reads the user list of the RUNNING config, not a snapshot taken at boot. A user you delete and reload stops authenticating at once on the web password, on the web session cookie the browser still holds, on the SSH password, on the SSH public key, and on `Bearer <user>:<pass>` over REST and gRPC. The daemon does not restart, and the 24-hour web session TTL is a ceiling rather than the only test. A connection that is already open outlives the removal until it closes. A session a remote backend granted (RADIUS, TACACS+) is not revoked by the local list, because the local list never authenticated it.

### SSH public key authentication

Users can authenticate with SSH public keys instead of (or in addition to) passwords. Supported key types: `ecdsa-sha2-nistp384`, `ecdsa-sha2-nistp521`, `ecdsa-sha2-nistp256`, `ssh-ed25519`, `ssh-rsa`, `ssh-mldsa-44`, `ssh-mldsa-65`, and `ssh-mldsa-87`. Multiple keys per user are supported. The SSH server prefers `mlkem768x25519-sha256` first, orders P-384 and P-521 ahead of 256-bit key exchange, and drops SHA-1 key exchange and `ssh-rsa` server algorithms.

### Static DNS nameservers

`system { name-server [ ... ] }` lists static DNS servers for Ze's own resolver. They are the `configured` source of the router's resolver list; `system { dns-source { ... } }` decides how they combine with servers learned by DHCP, PPPoE and Router Advertisements. See [DNS](dns#where-the-routers-servers-come-from).

```text
system {
    name-server [ 8.8.8.8 8.8.4.4 ];
}
```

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

When no TLS certificate is configured, Ze generates an ECDSA P-384 self-signed certificate on first start with SANs for `localhost`, `127.0.0.1`, `::1`, and the listen address (existing stored P-256 certificates continue to load unchanged). Management and bus TLS listeners enforce TLS 1.2 minimum and prefer `X25519MLKEM768`, P-384, P-521, X25519, and P-256 key-exchange groups.

To serve your own chain instead, name a `pki { }` store entry with the `certificate` leaf. Here the store holds an entry called `lan`:

```text
environment {
    web {
        enabled true;
        certificate lan;
        server main {
            ip   0.0.0.0;
            port 3443;
        }
    }
}
```

The listener sends the leaf certificate and every intermediate certificate the store entry holds, so a client can build the full chain. The reference is fail-closed: a name the store does not hold, or an entry with no private key, stops the web server and rejects the reload. Ze never falls back to a self-signed certificate for a configured name.

```
error: environment.web.certificate: pki: certificate no-such-cert not found (available: lan)
```

A reload that changes the certificate rotates the served material through a per-handshake lookup, so the listener does not rebind and open connections survive. Bad material is refused and the previous certificate stays in place. `ze.web.certificate` sets the same name from the environment and takes precedence over the config file. The name accepts 1 to 255 characters from `[A-Za-z0-9._-]`.

The `certificate` leaf applies whenever the `environment { web { } }` block exists, whatever started the server. It is not gated on `enabled true`, so `--web`, `ze.web.listen`, and `ze.web.enabled` all serve the chain the block names.

The `--insecure-web` command-line flag turns off authentication and forces the listener back to `127.0.0.1`. It exists for development. Do not use it on a public interface. The `insecure` leaf in the config block is the one setting a dormant block does NOT supply, because it removes authentication: the block decides web authentication only when the block also starts the server and names the listen address. In every other case the daemon keeps authentication on and logs a WARN naming `environment.web.insecure`. Set `ze.web.insecure=1` to remove web authentication from the environment.

## Looking Glass listener

```text
environment {
    looking-glass {
        enabled   true;
        auth-mode open;
        server main {
            ip   0.0.0.0;
            port 8443;
        }
    }
}
```

The Looking Glass runs on its own port, separate from the web UI, and is always read-only. Enabling it requires an explicit `auth-mode` (`open`, `secret`, or `user`; there is no default).

**TLS is on by default.** Each `server` entry serves `https://` unless it specifies `tls false`. In `auth-mode open`, you may set `tls false` to serve plaintext behind a TLS-terminating proxy (and a box without a store falls back to HTTP with a warning unless `tls true` is explicit). In `auth-mode secret` or `auth-mode user`, every non-loopback endpoint requires TLS; plaintext and storeless HTTP fallback are refused off loopback.

Configure `secret` (`ze.looking-glass.secret`) for `auth-mode secret`, or authenticate named AAA accounts in `auth-mode user`. `ze.looking-glass.enabled`, `ze.looking-glass.listen`, `ze.looking-glass.auth-mode`, `ze.looking-glass.secret`, and `ze.looking-glass.certificate` override from the environment. Changing `auth-mode` or `secret` on a running looking glass requires a restart.

See [looking-glass](looking-glass) for the deeper reference.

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

The MCP server defaults to `127.0.0.1:8080`. That is deliberate: MCP is local-only unless you explicitly override it. Shared-secret authentication uses `ze.mcp.secret` or `secret` (`auth-mode secret`), per-identity secrets use `auth-mode secret-list`, and OAuth uses `auth-mode oauth`. A secret written beside an explicit `auth-mode none` does not authenticate: the server builds its accept-all authenticator, and the guard below reads the mode the server will actually use.

**MCP and gNMI serve TLS or nothing once a TLS file is named.** Naming either `tls cert` or `tls key` asks for TLS. A half-named pair, a file that cannot be read, or a certificate and key that do not match disables that listener, which never falls back to plain text. The error names the file, why, and the fix, and the rest of the daemon keeps running. Correct the file or the leaf, then run `ze signal restart`. For gNMI the error carries `doctor-gnmi-tls-material`, which `ze doctor` also reports before the daemon starts: see [gNMI: TLS](gnmi#tls).

## Management listener guard

Ze isolates any management listener bound to a non-loopback address without authentication, or without TLS where the service requires it (gNMI, MCP, gRPC, and looking glass in `secret` or `user` mode). At `ze start`, the guard filters each listener per address so safe addresses (loopback or protected) start normally and Ze itself keeps running. Each breaching address or service stays down and is reported under `doctor-service-not-started` in logs, `show errors`, and `show doctor`, naming the service, address, and fix.

Offline `ze config validate`, offline `ze doctor`, and live configuration reloads refuse breaching listeners.

| Service | Authentication and transport that permit a remote listener |
|---|---|
| Web in insecure mode | Drop `insecure` and configure users |
| MCP | `ze.mcp.secret` or an `environment.mcp auth-mode` that gates every request (`secret`, `secret-list`, `oauth`), plus TLS (`tls cert` and `tls key`) |
| gNMI | `auth-mode user` (default) or `auth-mode secret` (`ze.gnmi.secret` / `environment.gnmi secret`), plus TLS |
| Looking Glass | `auth-mode open` (public HTTP or HTTPS), or `auth-mode secret` / `auth-mode user` plus TLS |
| REST API | Plain HTTP is restricted to loopback. Place a TLS terminator in front for remote access |
| gRPC API | `ze.api-server.token` (or initialized users) plus `environment.api-server.grpc` `tls-cert` and `tls-key` |

Literal addresses in `127.0.0.0/8` and `::1` count as loopback. Wildcard addresses (`0.0.0.0`, `::`, `:port`), empty addresses, DNS names, and the name `localhost` all count as non-loopback, because the guard fails closed when it cannot prove an address is local. A surface whose feature gate is compiled out of the binary never declares, because it cannot bind.

`ze doctor` and `ze config validate` report the same exposure offline: `config-gnmi-invalid` for an invalid or unprotected gNMI listener, `config-lg-invalid` for a missing `auth-mode` or plaintext non-loopback `secret`/`user` looking glass, and `config-mcp-invalid` for an MCP block that asks for a remote bind without authentication or TLS. Neither command can read another process's environment, so a listener published only by an environment variable is isolated at boot under `doctor-service-not-started`.

### A dormant block still names the listener it authenticates

`enabled` answers "start a listener". It never answers "how does this service authenticate". A block without `enabled true` still supplies the authentication settings (`auth-mode`, `secret`, or API `token`), the TLS material, and the address of a service that `ze.web.enabled`, `ze.gnmi.enabled`, `ze.looking-glass.enabled`, `ze.api-server.rest.enabled`, or `ze.api-server.grpc.enabled` starts.

Two upgrade consequences follow. A service you reached from off-box through the `0.0.0.0` default now answers only where its block says, so name the address you want in its `server` entry to publish it off-box again. The REST API is the exception: it answers on loopback only, whatever its block names. And a boot that used to be refused for a missing credential now finds the credential the operator had already written in the dormant block.

## Logging

```text
environment {
    log {
        level        warn;
        backend      stderr;
        bgp.reactor  debug;
        bgp.routes   info;
        relay        warn;
        syslog {
            facility daemon;
            bgp      local7;
        }
    }
}
```

`level` is the base level for every subsystem. The per-subsystem leaves override it. Backends are `stderr` (default), `stdout`, `syslog` (with optional `destination` and `syslog { facility ... }` per-subsystem facility routing), and `kmsg` (Linux `/dev/kmsg` with stderr fallback). Full coverage in [logging](logging).

## DNS resolver

Ze has a built-in cached DNS resolver. Every component uses it, so there is one cache and one set of settings instead of one per subsystem. Its upstreams come from `system name-server` and the learned records (see above).

```text
system {
    name-server [ 8.8.8.8 1.1.1.1 ];
    dns {
        timeout    5;
        cache-size 10000;
        cache-ttl  86400;
    }
}
```

| Field | Default | Description |
|---|---|---|
| `resolv-conf-path` | (empty) | Off the appliance, a `resolv.conf` file Ze writes the selected servers to for other programs on the host. Empty writes none. Ze itself never reads `resolv.conf`. |
| `timeout` | `5` | Query timeout in seconds for each server asked (1 to 60). |
| `cache-size` | `10000` | Maximum cache entries. `0` disables caching. |
| `cache-ttl` | `86400` | Maximum cache TTL in seconds. `0` uses only the response TTL. |
| `dnssec-validation` | `off` | `permissive` and `strict` set the EDNS0 DO bit and rely on a validating upstream (CD=0) to answer SERVFAIL on a broken chain: `strict` rejects such an answer as an error, `permissive` logs it and returns the empty result. Unsigned and insecure zones are always accepted (RFC 4035 stub model). |

The `dns` settings apply at startup, so changing them needs a restart. The cache respects DNS response TTLs: entries expire at `min(response TTL, cache-ttl)`. Records with TTL 0 are never cached (RFC 1035).

## Reactor settings

```text
environment {
    reactor {
        update-groups true;
    }
}
```

`reactor/update-groups` toggles the cross-peer UPDATE grouping optimisation: when enabled (the default), peers that share the same encoding context share a single UPDATE build, and the wire bytes are fanned out to every group member. Disable it for ExaBGP-compatibility or when debugging per-peer encoding issues.

## PeeringDB integration

```text
system {
    peeringdb {
        url    "https://www.peeringdb.com";
        margin 10;
    }
}
```

Used by `ze resolve peeringdb max-prefix <ASN>`, which queries PeeringDB for each peer's ASN and updates the prefix maximums automatically with the configured margin. The URL is configurable for private mirrors. The `irr` plugin also uses `url` to discover the AS-SET of a peer that names none.

## IRR data

```text
system {
    irr {
        server           whois.radb.net;   # hostname or host:port, port 43 by default
        source-address   192.0.2.1;        # optional; the kernel picks one when absent
        refresh-interval 3600;             # seconds; 0 = manual only, else 60..86400
    }
}
```

The `irr` plugin fetches, schedules and stores the IRR prefix lists every consumer enforces (the BGP import filter and the firewall), so an AS-SET both name is fetched once and stored once. A stored list is loaded at start and fetched again only when its refresh is due. See [bgp-filter-irr](bgp-filter-irr#configuration).

## RIR delegation sources

Override where Ze reads any Regional Internet Registry delegation file from (`ripencc`, `arin`, `apnic`, `afrinic`, or `lacnic`) under `system { rir { } }`:

```text
system {
    rir {
        delegation-source ripencc {
            url "https://mirror.example.com/rir/delegated-ripencc-extended-latest";
        }
        delegation-source arin {
            file "delegated-arin-extended-latest";
            verify-md5 false;
        }
    }
}
```

`url` takes HTTPS, or plain HTTP to loopback only. `file` names one file inside `<config-dir>/rir-import/` for a router with no way out, and an entry takes `url` or `file`, not both. `verify-md5` (default `true`) checks the companion `.md5` file. `file` and `verify-md5` come with the `address-group` plugin. Any registry without a `delegation-source` block uses its official upstream URL. Inspect stored RIR delegations with `show resolve rir` and refresh them with `update resolve rir`.

## SSH server

The SSH server is configured under `environment { ssh { } }`. It is disabled by default and must be explicitly enabled. The host key and user database are created by `ze init`.

```text
environment {
    ssh {
        enabled true;
        host-key /etc/ze/ssh_host_ecdsa_key;
        idle-timeout 600;
        max-sessions 16;
        server main {
            ip   0.0.0.0;
            port 2222;
        }
    }
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `enabled` | boolean | `false` | Enable the SSH server. |
| `host-key` | string | config dir + `ssh_host_ecdsa_key` | Path to the host key file. Generates ECDSA P-384 if missing; existing `ssh_host_ed25519_key` files continue to load unchanged. |
| `host-certificate` | string | -- | Path to an SSH host certificate signed by a CA, so a client that trusts the CA verifies the host on its first connection. |
| `idle-timeout` | uint32 | `600` | Seconds without traffic before a session is closed. `ze.ssh.idle-timeout=0` in the environment disables it. |
| `max-sessions` | uint16 | `8` | Maximum concurrent SSH sessions. |
| `login-mode` | enum | `operational` | Where a plain `ssh` login opens: `operational` or `configuration`. |
| `allow-from`, `deny-from` | leaf-list | -- | Clients admitted or refused. See [Source access lists](source-access-lists). |

The `server` list works the same as the web and looking-glass listeners: each entry has a `name`, an `ip` (default `0.0.0.0`), and a `port` (default `2222`). You can define more than one listener if you need to bind to multiple addresses.

## Who can reach a service

Every service Ze runs for clients, from SSH and the web UI to the DNS servers and the plugin hub, accepts `allow-from` and `deny-from` in its own block. Ze checks the source address before the login, and an edit applies to the running listener. See [Source access lists](source-access-lists).

SSH, the web UI, gRPC, MCP, gNMI, the looking glass and Prometheus also limit refused logins to 10 a minute for each client. See [Authorization](authorization#refused-login-limits).

## Message bus and plugin configuration

Built-in plugins load automatically when their configuration roots appear. Declare entries under `bus { }` to run a compiled-in plugin under a chosen name or in a separate process, to run an external program, to set per-participant bus filters, or to configure hub listeners and outbound client connections.

```text
bus {
    endpoint rib {
        internal bgp-rib;
        process  in-daemon;
    }

    endpoint my-filter {
        external {
            run     "/usr/local/bin/my-filter --json";
            respawn true;
            timeout 10s;
            on-exit withdraw;
        }
        encoding           json;
        delivery-queue-max 65536;
        receive {
            allow [ bgp:update bgp:state ];
        }
        send {
            to [ /bus/endpoint/rib ];
        }
    }

    participant /bus/endpoint/my-filter {
        receive {
            from [ /bgp/peer/transit-a ];
        }
    }

    hub {
        server local {
            ip     127.0.0.1;
            port   9000;
            secret "change-me-to-at-least-32-characters";
        }
    }
}
```

| Node | Type | Description |
|---|---|---|
| `endpoint <name>` | list (key `name`, 1..64 chars) | Program endpoint on the message bus (`/bus/endpoint/<name>`). |
| `endpoint/internal` | string | Registered name of a compiled-in plugin. Mutually exclusive with `external`. |
| `endpoint/process` | enum: `in-daemon`, `separate` | Execution mode for an `internal` endpoint (default `in-daemon`). `separate` forks the `ze` binary over TLS connect-back. |
| `endpoint/external/run` | string | Shell command line executed via `/bin/sh -c` for an external program. |
| `endpoint/external/respawn` | boolean | Restart the external process on exit (bounded at 5 in 60s and 20 per daemon lifetime). |
| `endpoint/external/timeout` | string | Startup handshake stall timeout (for example `10s`, `1m`; defaults to `ze.plugin.stage.timeout`). |
| `endpoint/external/on-exit` | enum: `withdraw`, `keep` | Disposition of routes originated by the external endpoint on exit (default `withdraw`; `keep` is for ExaBGP compatibility). |
| `endpoint/encoding` | enum: `json`, `text` | Event wire encoding format (default `json`). |
| `endpoint/delivery-queue-max` | uint32 (`64..1048576`) | Bounded lossless FIFO queue size before producer backpressure. |
| `endpoint/receive`, `endpoint/send` | containers | Inbound (`allow`, `from`, `message`) and outbound (`allow`, `to`, `message`) bus delivery filters. |
| `participant <path>` | list (key `path`) | Central bus delivery filters applied to any participant or subtree by short-form path. |
| `hub` | container | Hub TLS `server` listeners, managed `client` connections, and fleet `history`, `alarms`, and `audit` settings (Fleet management is Experimental). |

The endpoint key is a label you choose, and `internal` names the compiled-in plugin. Dependency resolution keys on the registered name, not on the endpoint label, so `endpoint rs { internal bgp-rs; }` pulls in the dependencies `bgp-rs` declares.

A config whose only top-level blocks are `bus { }` and interfaces boots the same daemon as any other config. There is one runtime and one parser, so `ze config validate` and `ze start` cannot reach different verdicts on the same bytes. A top-level `env { }` block is refused because its settings live under `environment { }`.

See [External plugins](external-plugins) for the full development guide covering the protocol, event types, and worked examples.

## Environment tuning

The `environment { }` block contains several sub-containers that control process management, profiling, fault injection and protocol-level knobs. All leaves have sensible defaults; you only need to set them when tuning or troubleshooting.

### daemon

Process management. Controls the PID file, privilege dropping, and vendor-kernel module loading. Ze has no leaf that sends it to the background: run it under a service manager.

```text
environment {
    daemon {
        pid                 /run/ze/ze.pid;
        user                zeuser;
        load-kernel-modules true;
    }
}
```

| Leaf | Type | Default | Description |
|---|---|---|---|
| `pid` | string | -- | PID file path (must live in a daemon-writable directory such as `/run/ze/ze.pid` when dropping privileges). |
| `user` | string | `zeuser` | System user for privilege drop (`ze.user` / `ZE_USER`). |
| `load-kernel-modules` | boolean | `true` | Automatically load missing kernel modules via `modprobe` on vendor Linux kernels (`ze.daemon.load-kernel-modules`). No-op on Ze's `-ze` kernel. |

When `ze start <file>` or `ze -` starts as root on Linux with `ze.user` configured, Ze drops root privileges **early** -- before crashlog initialization, store open or creation, external plugin forks, engine startup, and PID file creation -- while retaining the retainable subset of four Linux daemon capabilities (`CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_NET_BIND_SERVICE`, `CAP_BPF`) across every OS thread and forked external plugin. Bare `ze start` as root without `ZE_USER` refuses to switch users under an already-open root-owned database. See [Starting and stopping](starting-and-stopping#privilege-drop-and-linux-capabilities-zeuser) for privilege drop details and opt-in `drain-on-shutdown` routing protocol drains (`bgp`, `ospf`, `isis`, bounded at 60 seconds).

### Process-wide leaves

These leaves sit directly under `environment { }`.

| Leaf | Type | Default | Description |
|---|---|---|---|
| `pprof` | string | -- | Address of the Go pprof HTTP server, for example `127.0.0.1:6060`. It must be a loopback address: Ze stops at start on any other, `:6060` included. |
| `hide-version` | boolean | `false` | Leave the `X-Ze-Version` header out of the web UI and looking-glass responses. |

### chaos

Fault injection for testing. Disabled unless `seed` is set to a non-zero value.

| Leaf | Type | Default | Description |
|---|---|---|---|
| `seed` | int64 | -- | PRNG seed. `0` disables fault injection. |
| `rate` | string | `0.1` | Fault probability per operation (`0.0`-`1.0`). |

### bgp

Protocol-level BGP environment knobs.

| Leaf | Type | Default | Description |
|---|---|---|---|
| `openwait` | int32 | `120` | Seconds to wait for OPEN after TCP connect (1 to 3600). |
| `announce-delay` | string | `0s` | Time to wait between the daemon being ready and its first UPDATE. |

## Serial console

For headless CPE devices, Ze can configure serial console ports. Works on both gokrazy (no systemd) and standard Linux via termios. On systemd hosts, detects active serial-getty and skips the device with a warning.

```text
system {
    console {
        device ttyS0 {
            speed 115200;
        }
    }
}
```

| Field | Type | Default | Description |
|---|---|---|---|
| `device/<name>` | list key | -- | Serial device name (bare name, e.g. `ttyS0`, `ttyUSB0`). |
| `device/<name>/speed` | enum | `115200` | Baud rate: `9600`, `19200`, `38400`, `57600`, `115200`. |

## Connection tracking

Declarative connection tracking management under `system { conntrack { } }`. Controls helper module loading, table sizing, per-protocol timeouts, and TCP behavior flags.

```text
system {
    conntrack {
        module [ ftp sip ];
        table-size 262144;
        hash-size  65536;
        accounting;
        timeout {
            generic 600;
            tcp {
                established 432000;
            }
        }
        tcp {
            be-liberal false;
            loose true;
        }
    }
}
```

### Helper modules

Each `module` names a conntrack helper (an ALG) that Ze assigns to new connections. The list is empty by default, so no helper runs unless you list it (RFC 4787 Section 7 REQ-10). `nfs` and `sqlnet` are not accepted: no kernel module provides them.

Since Linux 6.0 the kernel never assigns a helper on its own, so loading a module is not enough. For each listed helper Ze installs a ze-owned nft table with one `ct helper` object per kernel helper and transport, and one rule per port that assigns it, in the `prerouting` and `output` hooks at priority -5, before your own chains at priority 0. A helper the kernel registers for IPv4 and IPv6 is assigned from the `inet` table `ze_conntrack_helpers`; one registered for IPv4 only from the `ip` table `ze_conntrack_helpers_ip`. Removing a module removes its assignment on the next commit.

| Module | Kernel helper | Assigned on | Families |
|---|---|---|---|
| `amanda` | `amanda` | udp 10080 | IPv4, IPv6 |
| `ftp` | `ftp` | tcp 21 | IPv4, IPv6 |
| `h323` | `RAS`, `Q.931` | udp 1719, tcp 1720 | IPv4, IPv6 |
| `irc` | `irc` | tcp 6667 | IPv4 |
| `netbios-ns` | `netbios-ns` | udp 137 | IPv4 |
| `pptp` | `pptp` | tcp 1723 | IPv4 |
| `sane` | `sane` | tcp 6566 | IPv4, IPv6 |
| `sip` | `sip` | udp and tcp 5060, 5061 | IPv4, IPv6 |
| `snmp` | `snmp` | udp 161 | IPv4 |
| `tftp` | `tftp` | udp 69 | IPv4, IPv6 |

The helper tables belong to the firewall's config transaction, with or without a `firewall {}` block: validate and commit refuse a helper the firewall backend cannot hold (the VPP backend holds none), a failed commit or rollback puts the previous helpers back, and a clean stop removes them unless `firewall { flush-on-shutdown false; }` is set. When the kernel refuses a helper, the commit error names the `modprobe` command that loads it. Ze's own kernel builds in every helper; on a distribution kernel the `nf_conntrack_<name>` module must be loaded.

### Table sizing

| Field | Type | Range | Description |
|---|---|---|---|
| `table-size` | uint32 | 1..2097152 | Maximum conntrack table entries (`nf_conntrack_max`). |
| `hash-size` | uint32 | 1..2097152 | Hash table buckets (`nf_conntrack_buckets`). |
| `expect-max` | uint16 | 1..65535 | Maximum expected connections (`nf_conntrack_expect_max`). |

### Global flags

| Field | Effect |
|---|---|
| `accounting` | Enable per-connection byte/packet counters. |
| `timestamp` | Enable per-connection timestamps. |

Sysctl values are routed through the sysctl plugin via EventBus. Keys managed by conntrack are rejected if also set in `sysctl { }` (dual-setting prevention).

### CLI

```bash
show system conntrack       # Live state from /proc/sys
```

## Storage SMART management

YANG-modeled disk health monitoring under `storage { }`. It is off by default: set `enabled true`. Ze then turns SMART on for every detected ATA and NVMe device and polls health periodically. Temperature alerting is three-tier: an informational warning, a rate-of-change warning, and a critical error, all raised on the report bus. Scheduled self-tests run short daily and extended weekly (with a day-of-week constraint), and an in-progress test is detected so duplicate tests are skipped. It is pure ioctl, with no `smartctl` binary, so it is gokrazy-safe. `ze doctor` verifies SMART accessibility when enabled.

```bash
show storage smart
```

Per-device output covers health, temperature, power-on hours, error count, NVMe percent-used and available-spare, and the self-test schedule.

## PKI certificate store

The `pki { }` block holds CA certificates and device certificates with private keys, shared by the IPsec and TLS consumers. Certificates are parsed from PEM or base64-DER, private keys are detected as PKCS8/SEC1/PKCS1 (including ECDSA, RSA, Ed25519, Ed448, and ML-DSA-44/65/87), and key material uses `$9$` sensitive encoding. Newly generated local CA roots, issued leaves, and self-signed HTTPS certificates default to ECDSA P-384 (existing stored P-256 material continues to load unchanged). The store validates chains, checks expiry (health degraded at 30 days, down when expired), and raises report-bus warnings as expiry approaches.

```bash
show pki certificates
show pki certificate | limit name <name>
show pki certificate pem | limit name <name>
show pki certificate bundle pem confirm | limit name <name>
show pki certificate fingerprint | limit name <name>
show pki local-ca pem
```

`show pki certificate pem | limit name <name>` exports the public certificate, `show pki certificate bundle pem confirm | limit name <name>` exports the certificate and private key (requires an explicit RBAC grant in `edit` and `confirm`; see [Authorization](authorization#explicit-grant-commands-pki-private-key-export)), `fingerprint` prints the certificate fingerprint, and `show pki local-ca pem` exports the active local CA's public certificate.

### Local certificate authority (`pki local-ca`)

By default, Ze keeps its local CA (used for plugin bus and managed listeners without a named `certificate`) in its live store. To keep or migrate an existing CA outside the store, configure `pki { local-ca { ... } }` with either a private `0700` directory (`type location`, containing `ca-cert.pem` and `ca-key.pem` at `0600`, owned by the daemon startup user) or an inline PEM pair (`type blob`, stored with `$9$` sensitive encoding):

```text
pki {
    local-ca {
        type     location;
        location "/etc/ze/local-ca";
    }
}
```

Ze keeps the selected CA for the life of the daemon. Automatic downgrade recovery accepts a historical configuration only when the daemon can preserve its trust anchor, and `ze doctor` names the missing half when a CA pair is incomplete.

A TLS listener names a store entry rather than a file path, and `ServerTLSMaterial` gives it the leaf certificate plus every stored intermediate. Five listeners read the PKI store:

| Listener | Leaf |
|---|---|
| Web UI | `environment { web { certificate <name>; } }` |
| Looking Glass | `environment { looking-glass { certificate <name>; } }` |
| Bus hub managed-client listener (Fleet, Experimental) | `bus { hub { server <name> { certificate <name>; } } }` |
| as112 DoT and DoH | `tls { certificate <name>; }` inside the as112 block |
| geodns DoT and DoH | `tls { certificate <name>; }` inside the geodns block |

The REST API serves plain HTTP on loopback only (place a TLS terminator in front for off-box access). The gRPC API reads PEM file paths from `environment { api-server { grpc { tls-cert <file>; tls-key <file>; } } }` rather than `environment { web { certificate } }`.

On as112 and geodns the `certificate` leaf and the `cert-file` / `key-file` pair are mutually exclusive. Setting both is a configuration error. The PKI store lives in the hub process, so a geodns or as112 plugin started as an external process cannot resolve a store name: its secure listeners then do not start and the error is logged. Cleartext DNS is unaffected.

`ze doctor` carries the `web-tls-certificate` check for the web listener, reporting `doctor-tls-reference` for a name the store cannot resolve and `doctor-tls-expired` for material past its validity.

## Self-update

Ze can periodically check for updates, and optionally download, verify, and install them automatically. The full feature covers fleet-scale rollout with spread scheduling, maintenance windows, and server-side pause.

### Check-only (default)

```text
system {
    update-check {
        url         "https://updates.example.com/ze/version.json";
        trusted-key "ecdsa-sha2-nistp384 AAAAE2VjZHNhLXNoYTItbmlzdHAzODQ... ops@example.com";
        interval    86400;
    }
}
```

| Field | Type | Default | Description |
|---|---|---|---|
| `url` | string | -- | HTTPS URL serving the version manifest. |
| `interval` | uint32 | `86400` | Check interval in seconds (range 60..604800, default daily). |

Configure at least one `trusted-key`, the public key your update server signs with. Current builds contain no Ze release key, so without one Ze refuses every update. In the examples, replace the whole quoted value with your own key line.

### Automated updates

```text
system {
    update-check {
        url https://update.example.com/version.json;
        trusted-key "ecdsa-sha2-nistp384 AAAAE2VjZHNhLXNoYTItbmlzdHAzODQ... ops@example.com";
        interval 3600;
        auto-apply true;
        spread 1800;
        maintenance-window {
            start 02:00;
            end 06:00;
        }
        restart {
            time 03:00;
        }
    }
}
```

| Field | Type | Default | Description |
|---|---|---|---|
| `trusted-key` | leaf-list | -- | Up to 16 `ecdsa-sha2-nistp384` or `ssh-mldsa-87` OpenSSH public key lines. |
| `auto-apply` | boolean | `false` | Enable automated signed download, verify, and version-directory staging (direct `/usr/local` installs only). |
| `spread` | uint32 | `3600` | Maximum random delay before download (deterministic per device+version). |
| `maintenance-window/start` | string | -- | Start of version-directory staging window (HH:MM). |
| `maintenance-window/end` | string | -- | End of version-directory staging window (HH:MM). |
| `restart/time` | string | -- | Restart time (HH:MM). Use `restart { immediate; }` for immediate restart. |

Every update path verifies OpenSSH SSHSIG signatures (`ecdsa-sha2-nistp384` or `ssh-mldsa-87`) and SHA-256 digests, unpacks into `<prefix>/lib/ze/<release>/` beside the running release, and rolls back via `ze uninstall version <release>`. Manual CLI commands: `update system firmware {check,download,apply,restart,rollback}`. See [Self-Update](self-update) for the full guide.

### ze update serve

Standalone update server for build infrastructure:

```bash
ze appliance sign binary /path/to/ze_26.12.03_linux_amd64.tar.gz version 26.12.03
ze update serve --archive /path/to/ze_26.12.03_linux_amd64.tar.gz --listen :8080
```

Serves a signed manifest envelope at `/version.json`, release archives at `/<goos>/<goarch>`, and SHA-256 digests. Refuses to start without valid `.statement` and `.statement.sig` sidecars. Supports file-based and SIGUSR1 pause toggling.

## System readiness: ze doctor

Offline pre-start checks to verify the environment is ready.

```bash
ze doctor
ze doctor config config.conf
ze doctor '|' json
ze show diagnostic <code>
```

`ze doctor` detects the runtime platform (gokrazy, systemd, container, plain-linux, darwin) and probes its capabilities, then runs platform-aware coherence checks (gokrazy `/perm` writability, container read-only root, machine-id presence). It is config-driven: it verifies the runtime dependencies the config declares, including BGP MD5 support, the IPsec path, NTP/RPKI/BMP reachability, writable destinations, random-seed persistence, and (post-release) VPP API sockets.

Checks: config syntax, YANG validation, TLS certs, kernel modules, interfaces, SSH host key, listener conflicts, plugins, storage integrity, dangling config references, disk space, DNS resolver, clock skew, and VPP socket and version (post-release). `| json` emits stable diagnostic codes. `ze show diagnostic <code>` gives remediation guidance. Exit code 0 means ready. See [Health Checks](health-checks) for the full check list.

**Config nobody receives.** `doctor-config-root-unclaimed` reports a configured subtree that Ze stores and delivers to no plugin and no hub handler, so it has no effect. It fires when the owning plugin is not built into this binary, when it did not load, or when its config root is missing. The check fails closed: when no plugin in the build declares a config root at all, it reports `doctor-config-claims-unavailable` rather than flagging every root in the tree.

**The listener inventory probes the transport the daemon binds.** A DNS service (as112, geodns) binds UDP and TCP on every endpoint, so both are probed. Previously only TCP was probed and the check passed while UDP was held by something else. A service whose YANG carries no listen default now registers its default from its own package, so `ze doctor` probes the address the daemon binds rather than nothing at all.

## Tech-support bundle: ze request support archive

`ze request support archive` generates a tech-support archive with 20 static pure-Go collection modules plus 10 live runtime modules (`log-ring`, `report`, `health`, `watchdog`, `bad-packets`, `drift`, `goroutines`, `event-ring`, `plugins`, and `reload-history`), with no shell-outs and gokrazy safety. Each module writes one JSON file into the archive.

```bash
ze request support archive
ze request support archive --module config,routes,log-ring,watchdog
ze request support archive --exclude crashes
ze request support archive --since 1h
ze request support archive --sensitive --reason "ticket-1234"
ze request support archive '|' json
```

Privacy-by-default keeps secrets out unless `--sensitive` is given. Local runs write `ze-support-<hostname>-<timestamp>.tar.gz` and return `archive-path`. Remote callers over SSH, MCP, REST, or gRPC receive an `archive-key` stored in the daemon database and read it with `show data cat | limit key <key>`. See [Health Checks](health-checks) for the module list.

## Runtime health

```bash
show health
```

The health registry aggregates status from running components (`bgp`, `fib`, `firewall`, `iface`, `plugins`, `ipsec`, `pki`, `l2tp`, `flow-export`, `report-bus`, and `vpp` which is post-release). Reports `healthy`, `degraded`, or `down`. The `/health` HTTP endpoint returns HTTP 503 when any component is down. See [Health Checks](health-checks).

## Crash capture

Automatic stderr redirect captures panic stack traces from any goroutine. Forwarded to syslog and persisted to crash files on disk. Crash reports are enriched with build and runtime metadata (version, build date, uptime) and ring buffer context (last 64 log entries before the panic). Panics caught by the bubbletea TUI produce a full crash report rather than a bare stack trace.

Recovered panics at network-input boundaries (`taskguard`) end only the affected unit while Ze keeps running, write a crash record, capture a flight-recorder trace snapshot, store any attached wire frame in `show system bad-packets`, and raise `doctor-internal-defect` on the report bus so `show errors`, `show doctor` and `show system diagnostics` surface them.

```bash
show crashes
show crashes | latest
```

Crash directory: `/perm/ze/crash/` on gokrazy, fallback chain for other platforms. Configurable via `ze.crash.dir` and `ze.crash.keep` environment variables.

## Debug flags

Ze keeps per-subsystem debug state in named profiles in `debug.zefs`. Hierarchical prefixes work, so enabling `bgp` covers all `bgp.*` subsystems. Each command sets one option. After a restart, load the profile you want with `set debug active name`.

```bash
ze set debug module bgp                      # enable
ze set debug module bgp.reactor level info   # set one subsystem's level
ze delete debug module bgp.reactor           # disable
ze set debug timeout 30m                     # turn debug off by itself
ze set debug profile name deep-trace         # save the current state
ze set debug active name deep-trace          # load it
ze show debug profile                        # stored profiles
ze cli -c "show debug"                       # what the daemon runs now
ze clear debug                               # clear the default profile
```

## Config schema stamp

Config files carry a schema version stamp. On load, Ze checks the stamp against its current schema version. When loading a config from a newer version, downgrade recovery kicks in: incompatible fields are pruned and a warning is logged.

## Graceful listener migration

When a config reload changes listener endpoints (web UI, Looking Glass, REST, gRPC, MCP), Ze migrates gracefully: the new listener starts before the old one stops. In-flight connections on the old listener are drained before close.

A reload rebuilds the credentials of the running REST and gRPC servers. Add a token, rotate it, remove it, or edit the user list, and the change takes effect on the next reload with no restart and no rebind.

The web, MCP, gNMI, and looking-glass servers choose their authentication once when they start (and gNMI also binds its TLS files and config-driven `enabled` state at start). A reload that tries to change those settings on a running server is refused pre-apply before anything is applied:

```
<service> cannot change its authentication while running: it is serving
<mode> and the config asks for <mode>; restart ze to apply it
```

The management listener guard runs again over the pair each service holds once the reload applies, and it reads the rebuilt authentication rather than the mode the server started with. A reload that removes the API credentials and moves the same listener off loopback is refused for that reason, and the refusal restores the credentials the reload had already installed.

## See also

- [Overview](overview) for the surrounding config model.
- [Editor workflow](editor-workflow) for the commit workflow.
- [Logging](logging) for the log surface.
- [Source access lists](source-access-lists) for who can reach each service.
- [Looking Glass](looking-glass), [Web UI](web-ui), [MCP](mcp) for the operator surfaces these blocks configure.
- [Health Checks](health-checks) for the health registry and report bus.
- [Self-Update](self-update) for the full self-update guide.
- [Production Diagnostics](production-diagnostics) for the diagnostic commands.

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
