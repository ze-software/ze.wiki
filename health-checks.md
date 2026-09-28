> **Pre-Alpha.** This page describes behavior that may change.

Ze provides two complementary systems for monitoring operational health: **offline doctor checks** (pre-start readiness) and **runtime health monitoring** (continuous anomaly detection during operation).

## Offline: `ze doctor`

Run `ze doctor` before starting the daemon to verify the environment is ready. Add `--json` for machine-readable output with stable diagnostic codes.

```bash
ze doctor
ze doctor --json
ze doctor --json /path/to/config.conf
```

`ze doctor` is platform-aware: it detects the runtime platform (gokrazy, systemd, container, plain-linux, darwin) and probes its capabilities (read-only root, /perm writability, systemd availability, gokrazy update socket, reboot, persistent storage), then runs coherence checks for that platform. It is also config-driven: it reads the config to verify the runtime dependencies it declares, including BGP MD5 support, the VPP API socket path, the IPsec path, NTP/RPKI/BMP reachability, writable destinations, random-seed persistence, and (on Linux) machine-id presence.

Each check produces a diagnostic with a code (e.g., `doctor-config-reference`), severity (`error` or `warning`), and message. Use `ze explain <code>` for remediation guidance.

### Checks

| Code | What it checks |
|------|----------------|
| `doctor-store-integrity` | `database/` store corruption. |
| `doctor-config-missing` | Config file resolution. |
| `doctor-config-parse` | Config syntax. |
| `doctor-config-reference` | Dangling policy/filter references. |
| `doctor-tls-*` | TLS cert existence, expiry, validity, and (`doctor-tls-invalid`) a stored certificate and key that do not load as a matching pair. |
| `doctor-plugin-missing` | Plugin binary on PATH. |
| `doctor-service-executable` | Installed systemd unit `ExecStart` points to an executable ze binary. |
| `doctor-service-user` / `doctor-service-group` | User/group referenced by the installed `ze.service` exists. |
| `doctor-ssh-hostkey-missing` | SSH host key. |
| `doctor-listen-unavailable` | Port binding. |
| `doctor-iface-missing` / `doctor-iface-down` | Interface existence and state. |
| `doctor-iface-selector-unmatched` | An ethernet interface binds to hardware by `mac`/`match`, and no device on the system carries that address. |
| `doctor-iface-selector-ambiguous` | An ethernet interface's `mac`/`match` selector matches more than one device. The config apply refuses rather than guessing which port; the count excludes stacked devices and aggregators so a bridge or VLAN built on the selected port does not make its own doctor check fire. |
| `doctor-disk-space` | Partition free space (<5%). |
| `doctor-dns-resolver` | Name server reachability. |
| `doctor-clock-skew` | System clock vs NTP (>5 min). |
| `doctor-vpp-unreachable` | VPP API socket (Linux). |
| `doctor-mpls-unavailable` / `doctor-mpls-unknown` | The kernel's AF_MPLS forwarding table. `unavailable` (error) when the config asks the kernel FIB to forward MPLS and the table is absent: ze refuses to start. `unknown` (warning) when the probe could not be read. A table sized zero is no longer reported: ze sizes it itself before the first label. See [MPLS](mpls). |
| `doctor-static-no-fib-writer` | The config selects a data plane no FIB plugin programs, so main-table static routes stop at the system RIB. Error. |
| `doctor-ospf-graceful-restart-nvs` | OSPF Graceful Restart's non-volatile restart state. |
| `doctor-vrrp-config-invalid` | A VRRP cross-leaf rule is broken, such as `accept-mode` with `version 2`, or `track` on the address-owner group. |
| `doctor-vpp-version` | VPP version compatibility (Linux). |
| `doctor-module-missing` | Kernel modules (Linux). |
| `doctor-platform-detect` | Platform detection failure. |
| `doctor-platform-unknown` | Unrecognized runtime platform. |
| `doctor-platform-perm` | Gokrazy /perm not writable. |
| `doctor-platform-container-ro` | Container with read-only root. |
| `doctor-config-root-unclaimed` | A config subtree is stored and delivered to nobody. |
| `doctor-config-claims-unavailable` | The delivery check could not build its own subject list. |
| `doctor-tls-reference` | A listener names a PKI certificate that cannot serve TLS. |
| `doctor-bgp-capture-directory` | A peer sets `capture { enabled true }` and the directory is not writable. |
| `doctor-iface-ra-forwarding` | A unit sends Router Advertisements while IPv6 forwarding is off. |
| `doctor-ipsec-iface` | The `vpn ipsec` section cannot be parsed, or its interface leaf is empty, invalid, or absent from the host. |

Three of those are worth reading in full, because each names a failure that is otherwise silent.

**`doctor-config-root-unclaimed`.** Ze picks the plugins for a config change by matching the changed path against the config roots each plugin declares. A path that matches nothing is stored, logged at info level, and delivered to no one, so the config commits and the feature does nothing. The usual cause is a plugin that is not in this binary or did not start; check `ze plugin list`.

**`doctor-tls-reference`.** A listener that names a certificate the PKI store cannot serve does not start, and Ze never substitutes a self-signed certificate for a name the operator configured. The entry may not exist, may have no private key, or its stored intermediate may not build a chain to a configured CA.

**`doctor-ipsec-iface`.** This check used to return nothing when the `vpn ipsec` config failed to parse, and no other layer reported that either: the IPsec validator hangs off a callback the config system deliberately does not run for a live plugin. A config with an unparseable `esp-group` and a nonexistent interface reported `"ready": true` and exit 0. It is now an error, because that parse fails from exactly one cause, a malformed `esp-group` or `ike-group`. An **empty** interface leaf is also an error, since it passes `ze config validate` and resolves to nothing at runtime; an **absent** leaf stays silent.

Plugins can register their own doctor checks via the `DoctorChecks` field on the plugin `Registration` struct. This makes the health check system extensible: a plugin that knows about its own runtime dependencies (e.g., an external service, a kernel module, a file path) can declare checks that run alongside the built-in ones.

Exit code 0 means ready; exit code 1 means at least one error-severity issue.

### The listener inventory is derived, not listed

`doctor-listen-unavailable` used to probe a hand-maintained list of services, and its own test folded its total from the same map it compared against, so it could never see a service nobody listed. The inventory now comes from the YANG schema, and enabling that check found six services it had never probed: gnmi, bmp, l2tp, geodns, and both as112 anycast listeners.

Two things changed with it, and both alter what a passing probe means.

- **The transport is registered per service.** A listener declares its protocols rather than being assumed TCP, and a service can declare both. The l2tp daemon binds UDP, so a TCP probe of port 1701 succeeded whatever held it. The as112 and geodns listeners bind a UDP `PacketConn` **and** a TCP `Listener` per endpoint, so probing TCP/53 alone passed while UDP/53, the transport nearly every resolver uses, was held by something else.
- **An entry with an ip and no port is registered separately.** Such an entry fell through the collector while the daemon bound the default port anyway, so doctor probed nothing for a listener that was listening. Registering it plainly would have been wrong in the other direction: doctor would then probe 1701 for an empty list the daemon never binds.

## Offline: `ze support`

`ze support` generates an offline tech-support bundle for sharing with operators or developers. It runs 20 pure-Go collection modules (no shell-outs, gokrazy-safe), each writing one JSON file into the archive.

```bash
ze support
ze support --module config,routes,interfaces
ze support --exclude crashes
ze support --since 1h
ze support --sensitive --reason "ticket-1234"
ze support --json
```

| Flag | Effect |
|------|--------|
| `--module` | Collect only the named modules. |
| `--exclude` | Collect everything except the named modules. |
| `--since` | Scope time-based modules (e.g. dmesg) to a window. |
| `--sensitive` | Include secrets (privacy-by-default keeps them out). |
| `--reason` | Record a reason in the archive manifest. |
| `--json` | Emit a JSON manifest. |

The archive is named `ze-support-<hostname>-<timestamp>.tar.gz`.

## Runtime: `show health`

The health registry aggregates component status from the running daemon.

```bash
show health
show health | json
```

The `/health` HTTP endpoint returns the same data as JSON, with HTTP 503 when any component is `down`.

### Registered components

| Component | What it monitors |
|-----------|-----------------|
| `bgp` | Session stuck, flap, EOR timeout warnings. |
| `fib` | Sync failure, orphan routes, programming lag. |
| `firewall` | Stale ze_* tables, chain drift vs config. |
| `iface` | RX/TX error counter increases. |
| `plugins` | Plugin crashes and disabled-by-respawn-limit. |
| `vpp` | VPP API socket reachability (when present). |
| `ipsec` | IPsec SA state. |
| `pki` | Certificate expiry. |
| `l2tp` | L2TP subsystem availability. |

Each check completes within 1 second. Components report `healthy`, `degraded`, or `down`. The overall status is the worst of all components.

## Report bus: `show warnings` / `show errors`

The report bus surfaces individual anomalies:

- **Warnings** are state-based (raised when a condition exists, cleared when it resolves). Example: `session-stuck` clears when the peer reaches Established.
- **Errors** are event-based (recorded when something happens). Example: `fib-sync-failure` fires once per failed route install.

```bash
show warnings
show warnings | json
show errors
show errors | json
show warnings source bgp
```

### Report bus codes

| Code | Source | Type | Trigger |
|------|--------|------|---------|
| `session-stuck` | bgp | warning | Peer non-Established >5 min. |
| `session-flap` | bgp | warning | >3 transitions in 5 min. |
| `eor-timeout` | bgp | warning | EOR incomplete after GR restart-time. |
| `route-count-anomaly` | bgp | error | >50% prefix drop (min 100 prefixes). |
| `prefix-threshold` | bgp | warning | Prefix count at warning level. |
| `prefix-stale` | bgp | warning | Prefix data >180 days old. |
| `fib-sync-failure` | fib | error | Backend add/replace/delete failed. |
| `fib-orphan` | fib | warning | Orphan routes swept at startup. |
| `fib-programming-lag` | fib | warning | Routes pending >30s. |
| `firewall-stale-table` | firewall | warning | ze_* table in kernel not in config. |
| `firewall-drift` | firewall | warning | Chain count mismatch vs config. |
| `plugin-crash` | plugin | error | Plugin process exited unexpectedly. |
| `plugin-down` | plugin | warning | Plugin disabled (respawn limit). |
| `iface-errors` | iface | warning | RX/TX error counters increasing. |

## See also

- [Monitoring](monitoring) for live event streams and Prometheus.
- [Production Diagnostics](production-diagnostics) for symptom-based troubleshooting.
- [Command Reference](command-reference) for `ze doctor` flags.

> Adapted from [main/docs/guide/health-checks.md](https://github.com/ze-software/ze/blob/main/docs/guide/health-checks.md).
