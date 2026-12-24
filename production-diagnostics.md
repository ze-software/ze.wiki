> **Pre-Alpha.** This page describes behavior that may change.

Symptom-based troubleshooting using Ze's built-in diagnostic commands. All commands work on gokrazy appliances without external Linux tools: no `ss`, no `dmesg`, no `lsof`, no `dig`, no `tcpdump`, no `mtr`.

## Quick reference

| Symptom | First command |
|---------|--------------|
| Full incident snapshot | `show system diagnostics` |
| BGP session will not establish | `show tcp-check <peer-ip> 179` |
| Path or routing issue | `show traceroute <dest>` or `monitor traceroute <dest>` |
| BGP established but no routes | `show policy chain import \| limit peer <name> \| json` |
| Peer missing our routes | `show policy chain export \| limit peer <name> \| json` |
| Route missing from the kernel | `show route lookup <destination-ip>` |
| BGP session flapping | `show system kernel-log \| limit level warning \| first 50` |
| High CPU | `show system profile cpu duration 10s \| summary` |
| Lock or channel contention | `show system profile mutex \| summary` or `show system profile block \| summary` |
| Memory leak | `show system profile heap \| summary` |
| FD exhaustion | `show system file-descriptors \| summary` |
| Goroutine leak | `show system goroutines \| limit mode summary` |
| Daemon stall or hung command | `show system watchdog` |
| Execution trace window | `show system trace` |
| Reload history and correlation | `show system reload \| history` |
| Dataplane drift | `show system drift` |
| Firewall packet decision | `show firewall trace table <name> ...` |
| Malformed wire frames | `show system bad-packets` |
| DNS failure | `show dns lookup <name> type A` |
| Latency or reachability | `monitor ping <target>` |
| Process killed | `show system kernel-log \| limit level err` |
| Route, link, or address changes | `monitor system netlink all` |
| Packet-level debugging | `show capture interface eth0 format text tcp port 179 \| first 10` |
| Config commits and nothing happens | `ze doctor '\|' json`, look for `doctor-config-root-unclaimed` |
| IPsec peers never establish | `show vpn ipsec`, then `ze doctor '\|' json` and look for `doctor-ipsec-iface` |
| VRRP keeps changing state | `show vrrp` |
| Login refused after connecting | `show audit \| limit action auth-fail \| last 20` in another session |
| Upgrade failed | `show system update history` |

Commands that start with `ze` run in a host shell, where the pipe is quoted (`'|'`) so the shell passes it to Ze. The others run at the Ze prompt.

## Diagnostic commands

### TCP connectivity probe

```text
show tcp-check <peer-ip> 179
```

If "refused": peer is not listening. If "timeout": firewall or routing issue.

### Path tracing

```text
show traceroute <peer-ip>
monitor traceroute <target>
monitor traceroute <target> | log | origin
```

`show traceroute` runs a single trace. `monitor traceroute` is an mtr-style continuous trace with per-hop loss and latency statistics. `| log | origin` annotates each hop with ASN names. `| log | resolve` adds reverse DNS hostnames.

### Continuous ping

```text
monitor ping <target>
monitor ping <target> interval 500ms
```

Shows live stats: Sent, Recv, Loss%, Last, Min, Avg, Max, StDev. Use `| log` for scrollback output suitable for correlation with other events.

### BGP routes not received or not advertised

```text
show policy chain import | limit peer <name> | json
show rib bgp | limit peer <name> | received | first 20
show policy chain export | limit peer <name> | json
show rib bgp | limit peer <name> | advertised | first 20
```

`final-source: rfc8212` means the external peer has no explicit policy in that direction: configure one for the prefixes you intend to exchange. An export `final-source` of `learned-export-policy` also asks for an explicit export policy. To check one prefix, add `| limit exact <prefix>` before the view.

### Kernel log inspection

```text
show system kernel-log | limit level warning | first 50
show system kernel-log | limit level err
```

Replaces `dmesg`. Reads from `/dev/kmsg` on Linux.

### CPU, memory, and contention profiling

```text
show system profile cpu duration 10s
show system profile cpu duration 10s | summary
show system profile heap
show system profile heap | summary
show system profile goroutine | summary
show system profile allocs | summary
show system profile mutex | summary
show system profile block | summary
```

Supported profile types are `cpu`, `heap`, `goroutine`, `allocs`, `mutex`, and `block`. By default, `show system profile` returns base64-encoded pprof data for `go tool pprof`. Append `| summary` to return top functions directly as JSON. `mutex` and `block` profiles include their active `sampling-rate` metadata.

### Goroutine inspection

```text
show system goroutines | limit mode summary
show system goroutines | limit mode blocked
show system goroutines | limit mode full
```

A steadily increasing count indicates a leak. Large numbers stuck in "chan receive" or "select" with the same stack suggest leaked goroutines.

### File descriptor usage

```text
show system file-descriptors | summary
show system file-descriptors | recursive
```

If total is close to soft-limit, the process is near exhaustion.

### Socket state

```text
show system sockets tcp state ESTABLISHED port 179
show system sockets
```

Replaces `ss`. Shows TCP/UDP socket state.

### DNS resolution and cache

```text
show dns lookup <hostname> type A
show dns cache list | statistics
show dns cache list
show dns cache record | limit name <hostname>
clear dns cache all
```

Cache listing shows all entries with remaining TTL. Selective delete and full flush are available.

### Live packet capture

```text
show capture interface eth0 format text tcp port 179 | first 10
show capture interface eth0 duration 10s format pcap tcp port 179
```

Replaces `tcpdump`. Uses AF_PACKET with BPF filters. Output in text or pcap format. The filter (`tcp port 179`) goes last.

### Raw protocol capture

```text
show capture raw action start protocol bgp
show capture raw action dump protocol bgp format pcap
show capture raw action stop protocol bgp
show capture raw action start protocol bfd
show capture raw action dump protocol bfd format json
show capture raw action stop protocol bfd
```

Captures raw control-plane bytes for `bgp`, `bfd`, or `l2tp` in `json` or base64 `pcap` format.

### Netlink monitoring

```text
monitor system netlink all
monitor system netlink link
monitor system netlink route
```

Streams live kernel events as JSON. Replaces `ip monitor`. Useful for observing route, link, and address changes in real time.

### Process memory

```text
show system memory
show runtime memory
```

`show system memory` reads `/proc/self/status` on Linux. Compare `VmRSS` with Go heap-in-use from `show runtime memory`.

### Live system diagnostics

```text
show system diagnostics
```

Returns one bounded JSON snapshot combining `version`, `health`, `doctor`, `errors` (cap 32), `warnings` (cap 64), `crashes` (cap 16), `plugins`, `reload` (with `last-operation-id`), `recent-logs` (`warn` and `error` only, cap 32), and `runtime` (`watchdog-running`, `stall-count`, `hung-handler-count`, `bad-packet-count`). Unavailable sections report `available: false`, and capped lists report `total-count` and `truncated`. The handler takes leaf locks only, so it still responds during a reload wedge.

### Flight recorder

```text
show system trace
show system trace | limit id <id>
request system trace snapshot
```

Ze runs Go's flight recorder by default, with a 10-second, 4 MiB rolling window and a 4-snapshot ring. To avoid the tracing overhead, set `environment { flight-recorder false; }` (or `ze.flight-recorder=false`) and restart Ze. Automatic captures fire with a 30-second cooldown on recovered task panics, slow plugin deliveries, hung command handlers, and watchdog stalls. `show system trace | limit id <id>` returns base64 trace bytes (`go-trace-base64`) for `go tool trace`. `request system trace snapshot` captures on demand without waiting for the cooldown.

### Plugin runtime inspection

Five commands accept `| limit plugin <name>` to inspect a running plugin process instead of the daemon:

```text
show system goroutines | limit mode summary | limit plugin bgp-rib
show system profile type heap | limit plugin bgp-rib | summary
show runtime memory | limit plugin bgp-rib
show system memory | limit plugin bgp-rib
show log recent | limit plugin bgp-rib
```

Inspection runs on an independent SDK worker inside the plugin. If an external plugin RPC fails or times out, Ze never sends `SIGQUIT`. Instead, it returns a non-lethal host snapshot with `fallback: true`, `fallback-reason` (`timeout`, `unsupported`, or `transport-error`), Linux `/proc/<pid>` host statistics, and up to 32 `stderr-tail` lines.

### Daemon watchdog and hung handlers

```text
show system watchdog
```

The always-on liveness watchdog ticks every 2 seconds. It monitors scheduler wake-up drift (5-second threshold), the configuration transaction lock (`txLock`, 45-second threshold), and active hung command handlers. Under a 30-second cooldown, a detected stall captures up to 256 KiB of goroutine stacks into an 8-record ring, triggers an automatic flight-recorder snapshot, and raises `doctor-daemon-stall-detected`. Built-in operator command handlers time out after 60 seconds and raise `doctor-command-handler-hung`.

### Reload history and operation correlation

```text
show system reload | status
show system reload | history | first 10
show log recent | limit operation <id>
show log recent | limit plugin <name> | limit operation <id>
show event recent | limit operation <id>
show errors | limit operation <id>
show audit | limit operation <id>
show system reload | history | limit operation <id>
```

`show system reload | status` includes `last-operation-id`. `show system reload | history` lists up to 32 recent reload transactions, newest first. Use `| limit operation <id>` across all five surfaces to trace one transaction end to end.

### Dataplane drift

```text
show system drift
show system drift | limit subsystem firewall
show system drift | limit subsystem fib-kernel
show system drift | limit subsystem interface
```

Runs read-only intent-versus-actual checks across `firewall`, `fib-kernel`, and `interface`, capped at 64 findings per subsystem with a 5-second per-check timeout. Drift also surfaces as `doctor-dataplane-drift` in `show doctor`. The `fib-kernel` check compares every route table: a finding names a route of the main table by its prefix alone, and any other route by its prefix and table, such as `10.0.0.0/8 table 1001`.

### Firewall decision trace

```text
show firewall trace table <name> protocol tcp source-address 192.0.2.10 destination-address 198.51.100.20 destination-port 443
```

Evaluates a synthetic packet against applied firewall tables (`firewall.LastApplied()`). Accepts `table` (required), `chain`, `protocol`, `source-address`, `destination-address`, `source-port`, `destination-port`, `input-interface`, `output-interface`, and `connection-state`. Kernel-only predicates are flagged with `unevaluated: true` on the step and `incomplete: true` on the result. The kernel dataplane ships in the first release. VPP dataplane support is post-release.

### Bad-packet reproducers

```text
show system bad-packets
show system bad-packets | first 10
show system bad-packets | limit protocol bgp
```

Reads a 16-entry circular ring (up to 4 KiB per frame, stored as hex) of offending wire frames: BGP RFC 7606 malformed UPDATEs, BGP header and length errors, and frames attached to recovered `taskguard` panics.

### Support archive

```text
ze request support archive --list-modules
ze request support archive
ze request support archive --module config,routes,log-ring,watchdog
```

Runs 20 static collection modules plus 10 live runtime modules (`log-ring`, `report`, `health`, `watchdog`, `bad-packets`, `drift`, `goroutines`, `event-ring`, `plugins`, and `reload-history`). Remote callers (SSH, MCP, REST, gRPC) receive an `archive-key` in the daemon store and retrieve the archive with `show data cat | limit key <key>`. Keep the archive private: even with secrets redacted, it can hold configuration, addresses, logs and packet data.

### System metrics

```text
show system cpu
show system conntrack
```

### Vendor-kernel automatic module loading

On standard Linux distribution kernels (any kernel release not ending in `-ze`), Ze automatically loads missing kernel modules declared by configured features via the host's configured `modprobe` binary before the kernel-capability start gate checks them. On Ze's own `-ze` kernel, networking features are built in and Ze runs no external binaries.

```bash
sudo ze kernel module load
sudo ze kernel module load '|' json
ze doctor '|' json
```

- **Toggle automatic loading:** set `environment { daemon { load-kernel-modules false; } }` (or `ze.daemon.load-kernel-modules=false`) on hosts that manage modules externally.
- **Packaged vs standalone units:** `.deb` and `.rpm` packages (root-owned `/usr/lib/ze`) run `ExecStartPre=+/usr/bin/ze kernel module load` and matching `ExecReload` so the long-lived daemon stays unprivileged without `CAP_SYS_MODULE`; standalone `/usr/local` installs omit the root pre-step and print exact `sudo modprobe -- <module>` remedies when a module is missing.
- **Per-module readiness in `ze doctor`:** `doctor-kernel-module-status` reports kernel identity, distribution family, `modprobe` path, and per-module state (`loaded`, `built-in`, `loadable`, or `not-shipped`). Failures or host limits surface under `doctor-kernel-module-not-shipped`, `doctor-kernel-module-loader-missing`, `doctor-kernel-modules-disabled`, and `doctor-kernel-unrecognised-distribution`.

### A plugin stopped, or a reload was refused

```text
ze doctor
ze request plugin restart <name>
```

When a plugin exits with no successor while Ze runs, Ze retires its dead slot, commands, address families, pipe aliases, and answer shapes (so its commands answer unknown command rather than failing on a dead connection) and records `doctor-plugin-stopped` with the reason, exit status (including immediate pre-connect-back exits), and timestamp. If the stopped plugin owns per-peer BGP OPEN policy (such as `bgp-role`), Ze keeps its capability declarations injected and fails closed on incoming OPENs (Role Mismatch, NOTIFICATION 2/11), noting affected peers in `ze doctor` until the plugin runs again. Config reloads automatically restart configured down plugins in dependency order unless disabled by the respawn limit; `ze request plugin restart <name>` restarts any plugin (and lifts a respawn-limit disable) without restarting Ze. A refused reload is reported as `doctor-config-reload-refused`, with the refusal's own fix or `ze show errors`. See [Plugin development](plugin-development#restarting-a-plugin).

### Config accepted, feature does nothing

A config block that commits cleanly and changes no behavior usually reaches nobody. Ze picks the plugins for a config change by matching the changed path against the config roots each plugin declares, and a path that matches nothing is stored and delivered to no one.

```text
ze doctor '|' json
ze show diagnostic doctor-config-root-unclaimed
```

The diagnostic names the subtree. The usual cause is a plugin that is not compiled into this binary or did not start; check with `ze show plugin list`.

### IPsec peers never establish

```text
ze config validate
ze doctor '|' json
ze show diagnostic doctor-ipsec-iface
```

Look first at `show vpn ipsec` and `show log recent | limit level warn | match ike`. `AUTHENTICATION_FAILED` means the secret, certificate or identities differ. `NO_PROPOSAL_CHOSEN` means the IKE group, ESP group or traffic selectors differ.

`ze config validate` parses the `vpn ipsec` section and refuses a malformed one. `doctor-ipsec-iface` then reports an `interface` leaf that is empty, a name the host cannot accept, or a device it cannot find. Omit the leaf if you do not use it. Peers that take their local address from the interface wait for its IPv4 address, and peers with an explicit `local-address` start without it.

### Crash reports

Ze captures a Go panic's stack trace, with the last 64 log entries before it, and forwards it to syslog at `LOG_CRIT`. Recovered panics at network-input boundaries (`taskguard`) end only the affected unit while Ze keeps running, write a crash record, capture a flight-recorder trace snapshot, store any attached wire frame in the bad-packet ring, and raise `doctor-internal-defect` on the report bus (`show errors`, `show doctor`, and `show system diagnostics`). After a restart, `show crashes` lists the saved reports and `show crashes | latest` prints the newest. `ze show crashes` reads them even with no daemon running. `ze.crash.dir` overrides the directory and `ze.crash.keep` (default 5) bounds how many are kept. On an appliance a kernel panic is captured too: see [Appliance](appliance#kernel-crash-capture).

### What `ze doctor` checks

`ze doctor` runs readiness checks before and after reading the config, and every finding carries a code that `ze show diagnostic <code>` describes. Each check is registered by the package that owns what it reads, so a new subsystem brings its own. Checks added since August 2026 include:

| Code | What it catches |
|---|---|
| `doctor-store-integrity` | A corrupt frame in the `database/` store, or a history finding (dangling entry, wrong-hash object, dangling pointer). See [Backup and restore](backup-and-restore#checking-and-repairing). |
| `doctor-aaa-no-local-fallback` | TACACS+ or RADIUS is configured and no local user exists, so an unreachable server or a backend that will not build leaves no way in. |
| `doctor-tacacs-weak-secret` | A TACACS+ shared secret shorter than 16 characters. |
| `doctor-gtsm-kernel-state` | A GTSM peer (`connection ttl`) whose host route with hop limit 255, or whose `ze_gtsm` nftables table, did not install. |
| `doctor-redistribute-unknown-source`, `doctor-redistribute-unknown-destination` | A redistribution rule that loads but can produce nothing, because no component registers its source or no protocol consumes its destination. |
| `doctor-crash-capture-unarmed`, `doctor-crash-capture-pstore` | Appliance kernel crash capture configured but not armed on this boot, or its record store unreadable. |
| `doctor-plugin-stopped` and the other `doctor-plugin-*` codes | A configured plugin that is down (with retired slot/commands, exit status, and fail-closed OPEN-policy note when applicable), a command or subscription a plugin lost, events not delivered, a commit a plugin was never told about. Most are fixed by `ze request plugin restart <name>`. |
| `doctor-kernel-module-status` and `doctor-kernel-module-*` | Vendor-kernel identity, distribution family, `modprobe` path, and per-module readiness (`loaded`, `built-in`, `loadable`, `not-shipped`), plus missing `modprobe`, `modules_disabled=1`, not-shipped modules, and unrecognized distributions. |
| `doctor-config-reload-refused` | A reload ze refused; ze keeps the configuration it was running. |
| `doctor-env-invalid-value` | An environment value ze could not parse or that was out of range, so ze used the default or clamped it. |
| `doctor-mpls-ttl-propagate-off` | `net.mpls.ip_ttl_propagate` set to 0 outside ze, so pushed labels do not carry the IP TTL (RFC 3032). |
| `doctor-gnmi-tls-material` | gNMI TLS files that cannot load; gNMI refuses to start rather than serve in clear text. |
| `doctor-ddos-detect-blind`, `doctor-ddos-flowspec-orphan-announcement` | A DDoS detector that sees no traffic, or a FlowSpec rule left at the peers with no responder. See [DDoS](ddos). |

Each finding prints a `fix:` line under its message with the command that clears it. Checks that read live daemon state run only inside the daemon, so `ze doctor` asks the running daemon first and, when none answers, says so with a `doctor-runtime-not-checked` warning. See [Health Checks](health-checks).

A config that uses a subsystem the running kernel cannot carry (IPsec without XFRM, MPLS without the label modules) is refused at start, naming the subsystem and the missing kernel feature. A capability that could not be determined is a doctor warning, never a refusal.

## Platform detection

`show host | platform` reports the runtime platform type and capability flags.

```text
show host | platform
show host | platform | json
```

Detected platforms: **gokrazy**, **systemd**, **container**, **plain-linux**, **darwin**.

Capability flags: `read-only-root`, `perm-available`, `systemd-available`, `gokrazy-update-socket`, `gokrazy-ui-available`, `reboot-allowed`, `persistent-storage-writable`, `fd-limit-soft-current`, `fd-limit-hard-max`, `fd-limit-raisable`.

The same platform information feeds `ze doctor` checks (for example, gokrazy `/perm` writability) and is included in `request support archive` bundles as the `platform` module.

## Platform notes

Commands that read `/proc` (`sockets`, `kernel-log`, `file-descriptors`, `memory`) are Linux-only. On other platforms they return "not available on this platform". The remaining commands (`tcp-check`, `traceroute`, `goroutines`, `dns`, `profile`, `diagnostics`, `trace`, `watchdog`, `bad-packets`, `drift`, `firewall trace`) work on all platforms, though `traceroute` requires `CAP_NET_RAW` and Linux dataplane drift checkers require Linux.

## See also

- [Health Checks](health-checks) for the health registry and report bus.
- [Monitoring](monitoring) for live event streams and Prometheus.
- [Command Reference](command-reference) for the full command list.

> Adapted from [main/docs/guide/production-diagnostics.md](https://github.com/ze-software/ze/blob/main/docs/guide/production-diagnostics.md).
