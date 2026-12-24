> **Pre-Alpha.** This page describes behavior that may change.

Ze provides two complementary systems for monitoring operational health: **offline doctor checks** (pre-start readiness) and **runtime health monitoring** (continuous anomaly detection during operation).

## Offline: `ze doctor`

Run `ze doctor` before starting the daemon to verify the environment is ready. Add `'|' json` after the command for machine-readable output with stable diagnostic codes.

```bash
ze doctor
ze doctor '|' json
ze doctor config /path/to/config.conf '|' json
ze doctor kernel-capabilities '|' json
```

With no argument, `ze doctor` checks the active config in the store. `config <file>` names a config file to check instead, and `config -` reads it from stdin. The file is always the value of the `config` keyword: a bare path such as `ze doctor router.conf` is refused with an error that names `ze doctor config <file>`.

`ze doctor kernel-capabilities` asks a different question: it probes every kernel feature Ze enrolls, whatever the configuration uses, prints one row per feature (subsystem, `CONFIG_` symbol, state, reason) and exits 0 only when every row is `present`. It is how a host is checked before it runs Ze's Docker labs. On standard Linux distribution kernels (releases not ending in `-ze`), `ze doctor` also inspects per-module readiness (`loaded`, `built-in`, `loadable`, or `not-shipped`) for configured features, kernel identity, distribution family, and `modprobe` path; load missing modules explicitly with `sudo ze kernel module load` (`| json`, `| yaml`, `| table`) or disable automatic loading with `environment { daemon { load-kernel-modules false; } }` (`ze.daemon.load-kernel-modules=false`).

`ze doctor` is platform-aware: it detects the runtime platform (gokrazy, systemd, container, plain-linux, darwin) and probes its capabilities (read-only root, /perm writability, systemd availability, gokrazy update socket, reboot, persistent storage), then runs coherence checks for that platform. It is also config-driven: it reads the config to verify the runtime dependencies it declares, including BGP MD5 support, the VPP API socket path, the IPsec path, NTP/RPKI/BMP reachability, writable destinations, random-seed persistence, and (on Linux) machine-id presence.

Each check produces a diagnostic with a code (e.g., `doctor-config-reference`), severity (`error` or `warning`), and message. When a command clears the problem, the finding also names it as its fix, on a line of its own under the message (JSON carries it under `fix`):

```
ERROR [doctor-fixture-down] fixture is down
      fix: ze start
```

Use `ze show diagnostic <code>` for remediation guidance. Packages register their own diagnostic codes at initialization, so an unknown code in `ze show diagnostic` may belong to an optional feature not compiled into this binary.

### The local `ze doctor` asks the running daemon first

Some checks read live daemon state (plugins running, event delivery, the report bus). They are in the `runtime` phase and only the daemon runs them, as `show doctor`. Inside the daemon, `show doctor` runs plugin checks concurrently across plugins while executing each plugin's own checks serially in declared order (5-second per-check timeout). Each live plugin generation has a worker queue of 16 requests with a 5-second queue-wait limit, and all findings are sorted deterministically. A failed, timed-out, or queue-expired check emits `doctor-plugin-unreachable`.

Local `ze doctor` first asks the running daemon over SSH under a 22-second cap, with the credentials `ze init` stored (it never prompts), and draws the daemon's answer, runtime and plugin rows included. `'|' json` still works, and the exit code is computed locally.

When no daemon answers, `ze doctor` runs its own checks and adds one `doctor-runtime-not-checked` warning, whose fix says how to get the full answer:

| Why no daemon answered | Fix |
|------------------------|-----|
| Nothing listens at the daemon's SSH address | `ze start` |
| A daemon listens, but this account has no stored credentials, or the login failed | `ze cli --user <name> -c "show doctor"` |
| The daemon's answer is not a doctor result this `ze` reads | `ze show doctor` |
| The daemon's SSH address could not be read from the store | `ze status` |
| `config <file>` names stdin or a file outside the daemon's config directories | `ze doctor` |

```
WARN  [doctor-runtime-not-checked] runtime checks did not run: they need the running daemon, and none answered: no daemon listens at 127.0.0.1:2222 (...); this answer holds only the checks ze doctor runs in its own process
      fix: ze start
```

The warning never makes a box not ready on its own.

### Checks

| Code | What it checks |
|------|----------------|
| `doctor-store-integrity` | `database/` store corruption. |
| `doctor-config-missing` | Config file resolution. |
| `doctor-config-parse` | The config parses, then passes the same load validation the daemon applies at startup. A syntax error or a load refusal is reported here, and no post-config check runs after it. |
| `doctor-config-reference` | A BGP filter chain names an undefined filter, or a filter that the plugin it names does not serve in that direction. Reported before load validation can refuse the config. |
| `doctor-tls-*` | TLS cert existence, expiry, validity, and (`doctor-tls-invalid`) a stored certificate and key that do not load as a matching pair or an incomplete/unsafe `pki local-ca` pair. |
| `doctor-pki-ca-root-missing` / `status` / `legacy` / `recovery` | Selected `pki local-ca` readiness: absent eligible root pair, unverified remote host readiness, legacy loose CA files under `<cwd>/meta/ca`, or downgrade recovery blocked because the trust anchor would change. |
| `doctor-plugin-missing` | Plugin binary on PATH. |
| `doctor-plugin-shell-missing` | The shell an external plugin is started with. Ze runs the `run` string as `/bin/sh -c <run>`, so a host with no shell, such as a gokrazy image, starts none of them. |
| `doctor-plugin-setup-failed` | A plugin's setup step recorded a failure: an error when it stops ze starting, a warning when the plugin runs degraded. |
| `doctor-plugin-fatal-stop` | The last stop of ze was a plugin whose failure policy is `fatal`, or a boot ze refused: the plugin, what happened and when. |
| `doctor-plugin-schema-refused`, `doctor-plugin-schema-undeclared`, `doctor-plugin-schema-changed` | An external plugin declared a YANG module Ze refused at start, provided no config schema for a configured section, or changed its YANG modules on restart. |
| `doctor-build-registration-unheld` | The last start of Ze was refused because a compiled-in YANG module names a validator or reference source no package in this binary registers. |
| `doctor-plugin-stop-cleanup-late` | Warning: the last stop went on before a plugin finished its cleanup, so state it installed may remain. |
| `doctor-plugin-stop-unfinished` | An external plugin stopped during boot did not finish stopping within its 2-second bound, so its process or relay may remain. |
| `doctor-hub-managed-collision` | A `bus hub server` block declares managed clients on the address the bus acceptor binds, so the managed listener cannot bind. |
| `doctor-managed-chain-unreadable` | Fleet (Experimental). A persisted managed configuration hash chain key failed storage read, write, or strict JSON decode. |
| `doctor-service-restart` | Effective systemd restart policy preserves clean stop, intentional restart, and failure recovery (`Restart=on-failure`, `SuccessExitStatus=75`, `RestartForceExitStatus=75`). |
| `doctor-storage-not-grown` | On an appliance, persistent storage is smaller than its disk (or sizes could not be read). Fix: `ze request system storage grow`. |
| `doctor-bgp-peer-incomplete` | A BGP peer lacks a required address or AS, or uses a dynamic address in a static peer definition. |
| `doctor-bgp-md5` | This platform cannot install a peer's configured TCP MD5 key (requires Linux). |
| `doctor-bgp-bfd-strict-without-engine` | Peers wait for strict BFD, but no BFD engine is enabled. Fix: `set bfd enabled true` and commit. |
| `doctor-bgp-neighbor-table` | BGP cannot read the IPv6 neighbor table to resolve a next hop's link-local address. |
| `doctor-bgp-learned-export-no-policy` | An internal BGP peer has a selecting owner and no explicit export policy, so Ze withholds learned routes while allowing local announcements. |
| `doctor-bgp-router-id-shared` | Two neighbors in one AS use the same router-id, and Ze accepted both. When both are one router, run `set bgp session allow-shared-router-id true` and commit. When they are two routers, change the router-id of one. |
| `doctor-bgp-gr-marker` | BGP could not reserve, prepare, or consume its local Graceful Restart marker. |
| `doctor-srv6-forward-frag-unavailable` / `doctor-srv6-forward-frag-unknown` | Warning: the kernel FIB does not fragment oversized DF-clear IPv4 packets before SRv6 seg6 encapsulation (`CONFIG_IPV6_SEG6_FORWARD_FRAG`), or the probe could not determine support. |
| `doctor-plugin-autoload-unresolved` | A plugin the config loads needs a plugin this build does not carry, so ze would refuse to start; the row carries the refusal. |
| `doctor-plugin-no-dataplane-writer` | The config loads a plugin whose routes need a data-plane writer (static, bgp-epe) and nothing programs the selected data plane, or the build lacks it. An explicit `fib { ... }` block is never reported. |
| `doctor-plugin-removal-unrecovered` | A plugin a refused reload removed could not be restored; `ze request reload` retries it. |
| `doctor-plugin-capabilities-not-restored` | A refused reload could not restore the plugins' capability declarations, so a BGP OPEN may carry what it declared. |
| `doctor-audit-record-failed` | The audit log's last write failed (file, error, time, count). |
| `doctor-env-invalid-value` | Daemon only: an environment variable holds a value its type cannot parse (int, duration, bool), so ze used the default, or a value outside its range, so ze used the default or clamped it. Names key, value, type and what ze used; the fix is the corrected export. A secret's value is never echoed, and the row clears once the variable is corrected. |
| `doctor-mpls-ttl-propagate-off` / `doctor-mpls-ttl-propagate-unknown` | The kernel FIB pushes MPLS labels and `net.mpls.ip_ttl_propagate` is 0 (error: RFC 3032 Section 2.4.3 needs the IP TTL copied; fix `sysctl -w net.mpls.ip_ttl_propagate=1`), or it could not be read or holds an unexpected value (warning). |
| `doctor-gnmi-tls-material` | gNMI is set to start and its TLS settings name material it cannot serve: one file of the pair only, an unreadable file, a pair that does not load, or an expired or near-expiry certificate. gNMI then refuses to start rather than serve in clear text, and the daemon logs the refusal under the same code. |
| `doctor-ddos-detect-blind` / `doctor-ddos-flowspec-orphan-announcement` | The DDoS detector sees no traffic, or a FlowSpec rule may still be at the peers with no responder to withdraw it. See [DDoS Mitigation](ddos). |
| `doctor-service-executable` | Installed systemd unit `ExecStartPre`, `ExecStart`, and `ExecReload` programs exist and are executable. |
| `doctor-service-query` | Failed bounded `systemctl show` query while inspecting the effective vendor unit and drop-ins. |
| `doctor-service-stop` | The stop settings systemd applies to `ze.service` (drop-ins included) give ze its whole stop: a timeout of at least 90 s (60 s drain plus 30 s teardown) and `KillMode=mixed`. |
| `doctor-install-method` / `doctor-install-method-unknown` | Reports the detected install method (`deb`, `rpm`, `homebrew`, or `direct`), or fails closed when `<prefix>/share/ze/install-method` is unreadable or unknown. |
| `doctor-ze-home-not-writable` / `doctor-launcher-outdated` | Direct `/usr/local` installs: checks `<prefix>/lib/ze` writability for unattended self-update and warns when `<prefix>/bin/ze` lags behind the running release's launcher. |
| `doctor-update-package-managed` | Warning: `system { update-check { auto-apply true; } }` is set on a package-managed host where `apt`/`dnf`/`brew` owns upgrades. |
| `doctor-update-no-trusted-key` / `doctor-update-signature-invalid` | Missing trusted update signing keys or a failed `ecdsa-sha2-nistp384`/`ssh-mldsa-87` SSHSIG manifest signature. |
| `doctor-archive-invalid` / `doctor-archive-redirected` | Invalid `system archive` entry (for example URL userinfo or remote plain `http://`) or an HTTP(S) archive destination answering a 3xx redirect. |
| `doctor-listener-set-unknown` | The listen addresses cannot be derived because the YANG schema built into ze failed to load, so no listener was checked. An error: the binary is incomplete. |
| `doctor-service-user` / `doctor-service-group` | User/group referenced by the installed `ze.service` exists. |
| `doctor-ssh-hostkey-missing` | SSH host key. |
| `doctor-listen-unavailable` | Port binding. |
| `doctor-wireguard-access-missing` | A WireGuard interface sets `allow-from` or `deny-from`, and the firewall table that enforces it is missing from the kernel. |
| `doctor-gtsm-kernel-state` | A BGP peer or dynamic group with `connection ttl` (GTSM, RFC 5082) whose host route or `ze_gtsm` firewall terms are missing from the kernel. The finding names what is missing and the fix. |
| `doctor-iface-missing` / `doctor-iface-down` | Interface existence and state. |
| `doctor-iface-selector-unmatched` | An ethernet interface binds to hardware by `mac`/`match`, and no device on the system carries that address. |
| `doctor-iface-selector-ambiguous` | An ethernet interface's `mac`/`match` selector matches more than one device. The config apply refuses rather than guessing which port; the count excludes stacked devices and aggregators so a bridge or VLAN built on the selected port does not make its own doctor check fire. |
| `doctor-disk-space` | Partition free space (<5%). |
| `doctor-dns-resolver` | Name server reachability. |
| `doctor-clock-skew` | System clock vs `pool.ntp.org` (>5 min). No answer gives no finding. |
| `doctor-vpp-unreachable` | VPP API socket (Linux, post-release). |
| `doctor-mpls-unavailable` / `doctor-mpls-unknown` | The kernel's AF_MPLS forwarding table. `unavailable` (error) when the config asks the kernel FIB to forward MPLS and the table is absent: ze refuses to start. `unknown` (warning) when the probe could not be read. A table sized zero is no longer reported: ze sizes it itself before the first label. See [MPLS](mpls). |
| `doctor-ospf-graceful-restart-nvs` | OSPF Graceful Restart's non-volatile restart state. |
| `doctor-vrrp-config-invalid` | A VRRP cross-leaf rule is broken, such as `accept-mode` with `version 2`, or `track` on the address-owner group. |
| `doctor-vpp-version` | VPP version compatibility (Linux, post-release). |
| `doctor-module-missing` | Kernel modules (Linux). |
| `doctor-kernel-module-status` | Informational vendor-kernel readiness summary: kernel identity, distribution family, `modprobe` path, and per-module state (`loaded`, `built-in`, `loadable`) for configured features. Fix: `sudo ze kernel module load`. |
| `doctor-kernel-module-not-shipped` | A required vendor-kernel module is `not-shipped` or `modprobe` failed/timed out. |
| `doctor-kernel-module-loader-missing` | The `modprobe` binary in `/proc/sys/kernel/modprobe` is missing or not executable. |
| `doctor-kernel-modules-disabled` | `/proc/sys/kernel/modules_disabled` is `1`, blocking runtime module loads until reboot. |
| `doctor-kernel-unrecognised-distribution` | Warning: `/etc/os-release` did not match Debian, Ubuntu, RHEL, Fedora, Arch, or Alpine; Ze still attempts `modprobe` with family-neutral remedies. |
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

These run only inside the daemon (`show doctor`, or `ze doctor` when a daemon answers):

| Code | What it checks |
|------|----------------|
| `doctor-plugin-stopped` | Each configured plugin that is not running, with why (failure policy after an exit, respawn limit, failed restart, failed startup handshake or immediate pre-connect-back exit), the exit status, since when, and whether peers wait fail-closed on its OPEN-policy check. Ended generations with no successor retire their dead slot and registrations while keeping this record. Fix: `ze request plugin restart <name>`. |
| `doctor-plugin-command-not-registered` | A command a plugin declared was refused because another plugin, or a builtin, owns the name. |
| `doctor-plugin-subscription-dropped` | A plugin's event subscriptions were dropped (unknown namespace, no default namespace, ready parameters that did not parse). |
| `doctor-plugin-delivery-disagreement` | A participant's `bus` delivery filter and the messages a plugin declared do not meet, so the event is never delivered. |
| `doctor-plugin-claim-unbacked` | An exclusive role is claimed and no claimant runs, so nobody performs it. |
| `doctor-plugin-poststartup-undelivered` | A plugin's post-startup callback failed, so the work it starts after startup never ran. Fix: `ze request plugin restart <name>`. |
| `doctor-plugin-panic` | A plugin failed to apply an event, or an engine event handler panicked and was recovered. Reported for five minutes. |
| `doctor-plugin-delivery-failed` | In the last five minutes, event batches failed with no caller waiting, took over 500 ms, or caused producer backpressure waits at the queue ceiling. |
| `doctor-plugin-unreachable` | A running plugin's doctor check callback failed, timed out after 5 seconds, or expired after waiting 5 seconds in the 16-slot worker queue. Fix: `ze request plugin restart <name>`. |
| `doctor-plugin-enricher-unavailable` | A plugin's `show` enricher failed to register or its last call failed, so the command answers without its field. |
| `doctor-plugin-config-unapplied` | A plugin was not told its last transaction committed. Fix: `ze request plugin restart <name>`. A reload of an unchanged config tells no plugin anything. |
| `doctor-dataplane-drift` | A registered dataplane drift checker (`firewall`, `fib-kernel`, or `interface`) detected intent-versus-actual divergence or could not read live dataplane state. Fix: `ze show system drift`. |
| `doctor-command-handler-hung` | A built-in operator command handler exceeded its 60-second execution deadline without returning. Fix: `ze show system goroutines \| limit mode blocked`. |
| `doctor-service-not-started` | A service, or a named definition, that Ze left out at start, with why and the fix. Ze and its other services keep running. |
| `doctor-monitor-session-failed` | A monitor started from an interactive session failed after its operator could no longer see it, for example because its `\| save` file could not be written. |
| `doctor-daemon-stall-detected` | The always-on liveness watchdog detected scheduler drift past 5 seconds or a stalled subsystem probe (`config-tx-lock` held past 45 seconds or active hung handlers). Fix: `ze show system watchdog`. |
| `doctor-internal-defect` | A network-input task boundary (`taskguard`) recovered a panic, or an internal BGP buffer or encoder defect occurred. The affected unit ends while Ze keeps running. |
| `doctor-managed-chain-drift` | Fleet (Experimental). A managed client and its hub disagreed on their SHA-1 configuration hash chain and both diff resync and full replay failed to converge. |
| `doctor-bgp-peers-not-started` | Named BGP peers are waiting because a configured address family has no loaded decoder. |
| `doctor-bgp-peer-awaits-filter-data` | An import filter without its data, such as an IRR prefix list, has kept a peer from starting for more than one minute. The finding carries the reason and the command that repairs it. |
| `doctor-fib-p4-route-refused` | `fib-p4` refused a route of a network instance, because it has one forwarding table, or a route that names no table. |
| `doctor-fib-vpp-route-refused` | `fib-vpp` refused a route whose table, or whose next hop's table, it cannot name (post-release). |
| `doctor-bgp-op-queue-full` | A peer's route operation queue filled and dropped an operation. The fix names the live-reloadable `behavior { op-queue-size }` leaf. |
| `doctor-bgp-atomic-aggregate-policy` | A BGP import or export policy changed a marked route's destinations or stripped `ATOMIC_AGGREGATE`. |
| `doctor-bgp-srv6-sid-unresolvable` | BGP routes in Adj-RIB-In carry an SRv6 Service SID with no covering IPv6 locator route in the Loc-RIB, so Ze excludes them from best-path selection (RFC 9252). |
| `doctor-bgp-mup-locator-mismatch` / `doctor-bgp-mup-locator-unresolved` | A BGP-MUP DSD or ISD route was treated as withdrawn on IS-IS locator originator mismatch, or kept unverified when the locator originator could not be resolved. |
| `doctor-recent-events` | The report bus's recent errors and active warnings, one row per code and subject, with count, last time and the fix the event carried. Always a warning, because the component may have recovered. |

Three of those are worth reading in full, because each names a failure that is otherwise silent.

**`doctor-config-root-unclaimed`.** Ze picks the plugins for a config change by matching the changed path against the config roots each plugin declares. A path that matches nothing is stored, logged at info level, and delivered to no one, so the config commits and the feature does nothing. The usual cause is a plugin that is not in this binary or did not start; check `ze show plugin list`.

**`doctor-tls-reference`.** A listener that names a certificate the PKI store cannot serve does not start, and Ze never substitutes a self-signed certificate for a name the operator configured. The entry may not exist, may have no private key, or its stored intermediate may not build a chain to a configured CA.

**`doctor-ipsec-iface`.** This check used to return nothing when the `vpn ipsec` config failed to parse, and no other layer reported that either: the IPsec validator hangs off a callback the config system deliberately does not run for a live plugin. A config with an unparseable `esp-group` and a nonexistent interface reported `"ready": true` and exit 0. It is now an error, because that parse fails from exactly one cause, a malformed `esp-group` or `ike-group`. An **empty** interface leaf is also an error, since it passes `ze config validate` and resolves to nothing at runtime; an **absent** leaf stays silent.

Plugins can register their own doctor checks via the `DoctorChecks` field on the plugin `Registration` struct. A plugin check that reads live state declares the `runtime` phase and answers through the SDK's `OnDoctorCheck` callback, and each finding sets `Fix` to the command that clears it. See [Plugin Development](plugin-development). This makes the health check system extensible: a plugin that knows about its own runtime dependencies (e.g., an external service, a kernel module, a file path) can declare checks that run alongside the built-in ones.

Exit code 0 means ready; exit code 1 means at least one error-severity issue.

### The listener inventory is derived, not listed

`doctor-listen-unavailable` used to probe a hand-maintained list of services, and its own test folded its total from the same map it compared against, so it could never see a service nobody listed. The inventory now comes from the YANG schema, and enabling that check found six services it had never probed: gnmi, bmp, l2tp, geodns, and both as112 anycast listeners.

Two things changed with it, and both alter what a passing probe means.

- **The transport is registered per service.** A listener declares its protocols rather than being assumed TCP, and a service can declare both. The l2tp daemon binds UDP, so a TCP probe of port 1701 succeeded whatever held it. The as112 and geodns listeners bind a UDP `PacketConn` **and** a TCP `Listener` per endpoint, so probing TCP/53 alone passed while UDP/53, the transport nearly every resolver uses, was held by something else.
- **An entry with an ip and no port is registered separately.** Such an entry fell through the collector while the daemon bound the default port anyway, so doctor probed nothing for a listener that was listening. Registering it plainly would have been wrong in the other direction: doctor would then probe 1701 for an empty list the daemon never binds.

## Support archive: `ze request support archive`

`ze request support archive` generates a tech-support bundle for sharing with operators or developers. It runs 20 static pure-Go collection modules plus 10 live runtime modules (`log-ring`, `report`, `health`, `watchdog`, `bad-packets`, `drift`, `goroutines`, `event-ring`, `plugins`, and `reload-history`), with no shell-outs and gokrazy safety. Each module writes one JSON file into the archive.

```bash
ze request support archive --list-modules
ze request support archive
ze request support archive --module config,routes,interfaces,log-ring,watchdog
ze request support archive --exclude crashes
ze request support archive --since 1h
ze request support archive --sensitive --reason "ticket-1234"
ze request support archive '|' json
```

| Flag | Effect |
|------|--------|
| `--module` | Collect only the named modules. |
| `--exclude` | Collect everything except the named modules. |
| `--since` | Scope time-based modules (such as `dmesg`, `log-ring`, `event-ring`, and `reload-history`) to a window. |
| `--sensitive` | Include secrets (privacy-by-default keeps them out). |
| `--reason` | Record a reason in the archive manifest. |
| `--list-modules` | List the modules this build has, and exit. |

Local runs write `ze-support-<hostname>-<timestamp>.tar.gz` to disk and report `archive-path`. Remote callers over SSH, MCP, REST, or gRPC receive an `archive-key` stored in the daemon database and read it with `show data cat | limit key <key>`.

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
| `firewall` | Stale `ze_*` tables, chain drift vs config, lost `ze_*` tables, and kernel audit failures. |
| `iface` | RX/TX error counter increases. |
| `plugins` | Reads down while a configured plugin is down on any path (failure policy, respawn limit, failed restart, failed startup). |
| `vpp` | Post-release (not supported in the first release). Present only while `interface { backend vpp; }` is the loaded backend. Down, naming the socket path, when the vpp component is not running or the configured `vpp { api-socket }` is missing or refuses connections. |
| `ipsec` | IPsec SA state. |
| `pki` | Certificate expiry. |
| `l2tp` | L2TP subsystem running, and every listener programming sessions into the kernel data plane. Degraded, with the reason, when the l2tp generic netlink family could not be resolved, `ze.l2tp.disable-kernel-dataplane` is set, or the platform is not Linux. |
| `flow-export` | Exporter state and collector send errors. |
| `report-bus` | Report bus registration. |

Each check completes within 1 second. Components report `healthy`, `degraded`, or `down`. The overall status is the worst of all components. A component with nothing to measure on this host, such as `vpp` when another interface backend is loaded, has no row at all rather than a `healthy` row nobody measured.

## Report bus: `show warnings` / `show errors`

The report bus surfaces individual anomalies:

- **Warnings** are state-based (raised when a condition exists, cleared when it resolves). Example: `doctor-bgp-session-stuck` clears when the peer reaches Established.
- **Errors** are event-based (recorded when something happens). Example: `fib-sync-failure` fires once per failed route install.

```bash
show warnings
show warnings | json
show errors
show errors | json
show warnings | limit source bgp
```

### Report bus codes

| Code | Source | Type | Trigger |
|------|--------|------|---------|
| `doctor-bgp-session-stuck` | bgp | warning | Peer non-Established >5 min. |
| `doctor-bgp-session-flap` | bgp | warning | >3 transitions in 5 min. |
| `doctor-bgp-eor-timeout` | bgp | warning | EOR incomplete after GR restart-time. |
| `doctor-bgp-route-count-anomaly` | bgp | error | >50% prefix drop (min 100 prefixes). |
| `doctor-bgp-prefix-threshold` | bgp | warning | Prefix count at warning level. |
| `doctor-bgp-prefix-stale` | bgp | warning | Prefix data >180 days old. |
| `doctor-bgp-router-id-shared` | bgp | warning | A peer opened with a router-id that another peer of the same AS already used. |
| `doctor-bgp-op-queue-full` | bgp | warning | Peer operation queue filled and dropped an operation. Fix names live-reloadable `behavior { op-queue-size }`. |
| `doctor-bgp-atomic-aggregate-policy` | bgp | error | Import or export policy altered a marked route's destinations or stripped `ATOMIC_AGGREGATE`. |
| `doctor-bgp-mup-locator-unresolved` | bgp-nlri-mup | warning | Received BGP-MUP DSD or ISD route kept unverified because its Prefix-SID locator originator could not be resolved from IGP. |
| `doctor-bgp-mup-locator-mismatch` | bgp-nlri-mup | error | Received BGP-MUP DSD or ISD route treated as withdrawn because its next hop or ISD address did not match the proven IS-IS locator originator. |
| `fib-sync-failure` | fib | error | Backend add/replace/delete failed, or `fib-kernel` refused a route change that names no table. |
| `doctor-fib-dummy-invalid-change` | runtime | warning | `fib-dummy` refused a route change with an invalid prefix, or one that names no table. |
| `doctor-bfd-client-behind` | bfd | error | A protocol that follows a BFD session read its state changes too slowly, so Ze discarded the oldest one. The client still gets the newest state. |
| `fib-orphan` | fib | warning | Orphan routes swept at startup. |
| `fib-programming-lag` | fib | warning | Routes pending >30s. |
| `firewall-stale-table` | firewall | warning | `ze_*` table in kernel not in config. |
| `firewall-drift` | firewall | warning | Chain count mismatch vs config, or a `ze_*` table the kernel lost. |
| `doctor-plugin-crashed` | plugin | error | Plugin process exited unexpectedly, carries the exit status and the failure policy applied, and clears every warning the plugin raised itself. |
| `doctor-plugin-stopped` | plugin | warning | A configured plugin is down on any path; ended generations with no successor retire their dead slot and registrations while keeping per-peer OPEN-policy checks fail-closed and reporting affected peers. Fix: `ze request plugin restart <name>`. Cleared when the plugin runs again or leaves the config. |
| `doctor-plugin-stderr-relay-stopped` | plugin | error | The relay copying a plugin's stderr into Ze's log stopped while the plugin runs. Fix: `ze request plugin restart <name>`. |
| `doctor-plugin-restart-overlap` | plugin | error | A plugin was restarted before Ze finished stopping its previous process (2 s for a forked plugin, 1 s in the daemon). The message says what was left, and the fix shows it (`ze show system goroutines \| limit mode full`, or `ze show log recent \| limit component plugin.relay`). |
| `doctor-plugin-stop-unfinished` | plugin | error | An external plugin stopped at boot did not finish stopping within its 2-second bound. |
| `doctor-config-reload-refused` | plugin-server | error | A config reload was refused (a plugin refused or did not answer, or the plugins the new config needs could not start). Ze keeps the config it was running. The fix is the refusal's own command when it names one, else `ze show errors`. |
| `doctor-plugin-schema-changed` | plugin-server | warning | An external plugin restarted with different YANG modules than at boot. Ze refuses the plugin and keeps existing modules. Fix: restart Ze. |
| `doctor-plugin-schema-undeclared` | plugin-server | warning | An external plugin provided no YANG config schema at boot. |
| `doctor-plugin-schema-refused` | plugin-server | error | An external plugin declared a YANG module Ze refused at boot. |
| `doctor-build-registration-unheld` | plugin-server | error | A compiled-in YANG module names a validator or reference source no package in this binary registers. |
| `doctor-managed-chain-drift` | managed | warning | Fleet (Experimental). A managed client's SHA-1 configuration hash chain disagreed with its hub and failed to converge. |
| `doctor-daemon-stall-detected` | watchdog | error | The liveness watchdog detected scheduler drift past 5 seconds or a stalled subsystem probe (`config-tx-lock` past 45 seconds or active hung handlers). Fix: `ze show system watchdog`. |
| `doctor-command-handler-hung` | command | error | A built-in operator command handler exceeded its 60-second execution deadline without returning. Fix: `ze show system goroutines \| limit mode blocked`. |
| `doctor-internal-defect` | `<component>` | error | A network-input task boundary (`taskguard`) recovered a panic, or an internal BGP buffer or encoder defect occurred. Fix names `ze show crashes \| limit name <record>` or `ze show log recent \| limit level err`. |
| `iface-errors` | iface | warning | RX/TX error counters increasing. |

The bus holds at most `ze.report.warnings.max` active warnings (default 1024) and `ze.report.errors.max` error events (default 256), both clamped to 10000. Past the cap the oldest entry is lost, `ze doctor` reports `doctor-report-bus-full` with the cap, the loss count and the export that raises it, and a health row whose code may have been dropped reads degraded "report bus full" rather than healthy.

A producer can attach a fix command to a raise; `show errors`, `show warnings` and `doctor-recent-events` show it.

## See also

- [Monitoring](monitoring) for live event streams and Prometheus.
- [Production Diagnostics](production-diagnostics) for symptom-based troubleshooting.
- [Command Reference](command-reference) for `ze doctor` flags.

> Adapted from [main/docs/guide/health-checks.md](https://github.com/ze-software/ze/blob/main/docs/guide/health-checks.md).
