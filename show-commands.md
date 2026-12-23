> **Pre-Alpha.** This page describes behavior that may change.

This is the day-2 operator's quick reference for the `ze show` family. The full command list is in [reference/command-reference.md](command-reference). What follows is the ten you will type the most.

`ze show` is the read-only path. It cannot mutate state, which makes it the right thing to put in monitoring scripts and dashboards. The same commands work inside the interactive shell after `ze cli`, just without the `ze ` prefix.

## The most-used

```bash
ze show bgp peer                                            # Brief peer list with state
ze show bgp                                                 # The BGP peer table, plus router-id, uptime, and peer counts
ze cli -c "show bgp peer | limit peer <name> | extensive"   # Everything about one peer
ze cli -c "show bgp peer | limit peer <name> | capabilities" # Negotiated capabilities for one peer
ze show bgp family ipv4 unicast                             # Per-family BGP overview
ze show bgp rib | received                                  # Received BGP routes (pipe-only filters)
ze show bgp rib | advertised                                # Advertised BGP routes (pipe-only filters)
ze show interface brief                                     # One-line-per-interface summary
ze show interface rate                                      # Per-interface rate tracking
ze show uptime                                              # Daemon start time and running duration
ze show bgp rpki status                                     # RTR sessions and VRP counts
ze show health                                              # Component health registry
ze show warnings                                            # Active operational warnings
ze show errors                                              # Recent error events
ze show version                                             # Version, build, plugin list
ze show debug                                               # Live debug module state
```

Every one of these is verb-first. Operational display commands stop at their subject and narrow server-side through `| limit <key> <value>` (with Tab autocompletion for each command's registered YANG keys) plus optional view pipes such as `| extensive`, `| capabilities`, `| statistics`, or `| session-facts`. The bare spellings an older page or an older habit may suggest (`peer list`, `bgp summary`, `rpki status`, `rib routes`, `daemon status`), as well as retired display forms (`show bgp peer list`, `show bgp peer <sel> detail`, `show interface name <n> detail`), are not in the command tree and are refused. `show bgp summary` itself was removed in 2026-08: it was a second spelling of `show bgp`, not a distinct command.

## show bgp peer

Brief table for "is anything down right now". Narrow server-side with `| limit peer <selector>`.

```text
$ ze show bgp peer
NAME       REMOTE          AS       STATE
upstream   10.0.0.1        65001    ESTABLISHED
ixp        192.0.2.42      65010    ESTABLISHED
backup     10.0.0.2        65001    CONNECT
```

## show bgp

`show bgp` answers the router-id, local AS, uptime, and peer counts alongside the peer table, as siblings in one answer. Add a registered family with `show bgp family <afi> <safi>` (for example `show bgp family ipv4 unicast`) for a per-family table. Single-token spellings such as `show bgp ipv4` and `show bgp ipv4/unicast` are retired and report the replacement form.

```text
$ ze show bgp
NEIGHBOR        AS       UP        STATE          PFXRCVD
10.0.0.1     65001    2h13m     ESTABLISHED      947213
192.0.2.42   65010    18d4h     ESTABLISHED       12047
10.0.0.2     65001    -         CONNECT               -
```

Two aliases cut the answer to one half of itself. Type one after `|`, like an operator.

| Alias | Expands to |
|---|---|
| `\| summary` | `display router-id local-as uptime peers-configured peers-established` |
| `\| peers` | `display peers` |

```bash
ze show bgp | summary                      # aggregate fields and compact session summary
ze show bgp | peers                        # peer rows, without the aggregate fields
ze show bgp family ipv4 unicast | summary  # per-family summary
```

`show bgp | peers` renders as a table in declared column order: `address`, `name`, `description` (the peer's own `description` leaf, not the group name), `group` (the peer's group name), `remote-as`, `peer-type`, `state`, `uptime`, then the session counters.

The summary and family views include expanded counters: `peers-in-family` (on family views), `table-version`, `rib-entries`, `up-down`, `established-at`, `accepted-prefixes`, `sent-prefixes`, lifetime `messages-received` and `messages-sent`, current-connection `session-messages-received` and `session-messages-sent`, `rib-record-bytes`, `peer-record-bytes`, and `peer-outgoing-buffer-bytes`.

`show bgp summary` was removed in 2026-08 and is not aliased. The dispatcher answers `unknown command` for it. Key any authorization rule on `show bgp`.

## uptime

`ze show uptime` reports when the daemon started and how long it has been running. Two fields: `start-time` (RFC 3339) and `uptime` (duration string). Useful after a graceful restart or reload to confirm the process came up when you expected.

For per-peer uptime, use `show bgp peer` or `show bgp`, which both show the per-session uptime in their tables.

## show bgp peer | limit peer <name> | extensive

Everything Ze knows about one session, including capability negotiation, families, prefix counters, and timer state. Omit `| limit peer <name>` (`show bgp peer | extensive`) to inspect every peer in full, or replace `| extensive` with `| capabilities`, `| statistics`, or `| session-facts` for a focused view. Use it the moment a peer behaves oddly.

It reports `connect-retry-counter`, the RFC 4271 Section 8.1.1 session attribute counting how many times the peer has tried to establish a session. Only an operator start or stop resets it to zero, so a high value on an ESTABLISHED session says the session flapped to get there. The same value is exported as the `ze_bgp_connect_retry_counter` gauge.

## show bgp rib and pre-policy Adj-RIB-In

`show bgp rib` streams Adj-RIB-In and Adj-RIB-Out routes using pipe-only filter syntax. Chain scope and filter operators after `|`, then finish with `| count`, `| totals`, `| json`, or `| no-more`.

```bash
ze cli -c "show bgp rib | received | family ipv4/unicast | count"
ze cli -c "show bgp rib | received | community 65000:100"
ze cli -c "show bgp rib | received | prefix 192.0.2.0/24 | no-more"
ze cli -c "show bgp rib | received | covering 192.0.2.10"
ze cli -c "show bgp rib | received | exact 192.0.2.0/24"
ze cli -c "show bgp rib | candidates | family ipv4/unicast"
ze cli -c "show bgp rib | family ipv4/unicast | detail 192.0.2.0/24"
ze cli -c "show bgp rib | received | regexp _65001$"
ze cli -c "show bgp rib | received | cidr-only"
ze cli -c "show bgp rib | community-list MY-COMMUNITIES"
ze cli -c "show bgp rib | as-path-list MY-AS-PATHS"
ze cli -c "show bgp rib | family ipv4/unicast | totals"
ze cli -c "show bgp rib | advertised | count"
ze show bgp adj-rib-in pre-policy
```

`show bgp rib` answers flat rows, one route per row, streamed. The columns include `peer`, `direction`, `family`, `prefix`, `next-hop`, `path-id`, `as-path`, `origin`, `local-pref`, `med`, and `communities`. Received rows also carry `age`, the whole seconds since stored attributes last changed. Its address fields are `peer` and `next-hop`, so `| resolve` and `| origin` apply.

`ze show bgp adj-rib-in pre-policy` inspects original routes retained before import policy when `bgp { pre-policy-rib }` is configured. Narrow it with `| peer <sel>`, `| family <afi/safi>`, or `| exact <prefix>`.

## show interface

Display narrowing on `show interface` flows through `| limit name <name>`, `| limit type <type>`, and `| extensive`. The retired positional spellings (`show interface detail <name>`, `show interface name <name> detail`, `show interface counters <name>`, `show interface name <name> counters`, and `show interface type <type>`) were removed.

```bash
ze show interface                                           # every interface, summary
ze show interface brief                                     # one line each: name, state, IP, MTU
ze show interface scan                                      # discover and classify every OS interface
ze cli -c "show interface | limit type ethernet"            # only interfaces of that type
ze cli -c "show interface | limit type bond"                # only bond/LACP interfaces
ze show interface errors                                    # only interfaces with a non-zero error or drop counter
ze show interface rate [<name>]                             # per-second rx/tx rates
ze cli -c "show interface | limit name eth0 | extensive"    # full detail for one interface
ze cli -c "show interface counters | limit name eth0"       # counters for one interface
ze show interface pppoe-client                              # each PPPoE client: state, session, addresses, DNS, delegated prefixes
ze show interface delegated-prefix                          # each LAN unit's DHCPv6 delegated-prefix entry and its state
```

For bond interfaces, `show interface` includes a `bond` block with mode, hash policy, aggregator ID, and per-member LACP actor/partner IDs, keys, and state flags (optional LACPDU packet counters are omitted on kernel).

Bare `ze show interface` and `ze show interface <name>` are served in-process, so they read the local kernel with no daemon. The other forms go to the daemon. The long forms return structured JSON; pipe through `| table` or `| json` as needed.

## Connectivity tests: resolve ping, resolve traceroute

`ze resolve ping` and `ze resolve traceroute` use an internal ICMP engine (no OS shell-out) and are available inside the shell and over the API without needing a separate shell account on the router.

```bash
ze resolve ping 10.0.0.1
ze resolve ping --source 192.0.2.1 --count 5 --size 1500 10.0.0.1
ze resolve traceroute 10.0.0.1
ze resolve traceroute --source 192.0.2.1 10.0.0.1
```

| Flag | Subcommand | Purpose |
|---|---|---|
| `--source <addr>` | both | Bind to a specific local address. |
| `--count <N>` | `ping` | Number of probes. |
| `--size <bytes>` | `ping` | Payload size. |

`ping` has a 15-second wall-clock timeout, `traceroute` has 30 seconds. Both use the internal ICMP engine (no OS shell-out) with context-based cancellation so they cannot stall the dispatcher. Tab-completion walks YANG and suggests the known interfaces for the source address.

## show bgp rib rpf

Reverse Path Forwarding lookup on the sharded Loc-RIB. Returns the best-path entry for the longest matching prefix. Useful for external multicast daemons (PIM-SM) that need to resolve upstream next-hops. CIDR families only (IPv4/IPv6 unicast/multicast).

```bash
ze show bgp rib rpf ipv4/unicast 10.0.1.5
```

## show bgp rpki status, warnings, errors

`show bgp rpki status` shows your RTR session count, the cache server, and the VRP totals. The rest of the family reads the same way: `show bgp rpki cache`, `show bgp rpki roa [<prefix>]`, `show bgp rpki summary`, `show bgp rpki aspa`, and `request bgp rpki validate <prefix> <origin-asn>`. `warnings` and `errors` query the operational report bus that the BGP reactor and the rest of the subsystems publish to. Warnings are state-based (something is wrong right now). Errors are events (something happened, with a timestamp). Both return JSON by default.

```bash
ze show warnings | json
ze show warnings source bgp            # only warnings from one subsystem
ze show errors  | json
ze show errors source l2tp count 5     # the last 5 errors from one subsystem
```

The login banner reads from the same bus and surfaces the active warnings when you connect.

## show l2tp config, sessions, pools, and subscribers

`ze show l2tp config` reports effective configured `mru` and `authentication-allow`, with `shared-secret` redacted. `ze show l2tp sessions` lists sessions and `ze cli -c "show l2tp session | limit id <id>"` selects one local session ID. Both session responses include `birth`, original bound `listener`, actual negotiated `mru` (the peer's receive MRU), and `auth-method`. Single-session reads (`show l2tp session | limit id <id>`, `show l2tp session history | limit id <id>`, `show l2tp session traffic | limit id <id>`, and `show l2tp observer | limit id <id>`) accept optional `tunnel-id`, `listener`, and `expected-id` qualifiers before the pipe to disambiguate reused session IDs. `show l2tp observer all` summarizes active session event rings with `subscriber-id` and `tunnel-id`.

`ze show l2tp pool` reports default and named IPv4 and IPv6 subscriber pool allocations. `ze cli -c "show subscriber | limit id <id> | extensive"` prints per-family subscriber registry fields for one subscriber. See [L2TP](l2tp#ppp-negotiation) for request-versus-receive MRU and authentication-policy semantics.

## Diagnostics

Production debugging commands, all available from the CLI shell.

```bash
ze show health                    # Component health (bgp, fib, firewall, iface, ...)
ze show system triage             # Bounded 10-section live triage snapshot
ze show system trace [id <id>]    # Flight-recorder status or one go-trace-base64 snapshot
ze show system watchdog           # Daemon liveness watchdog, probes, hung handlers, recent stalls
ze show system reload status      # Reload generation fence, last outcome, last-operation-id
ze show system reload history [count <1..32>]  # Bounded reload transaction journal
ze show system drift [| subsystem <name>]      # Read-only dataplane drift check
ze show system bad-packets [count <1..16>] [| protocol <name>]  # Recent malformed wire frames
ze show firewall trace table <name> ...        # Read-only synthetic packet trace against applied rules
ze show host trend                # Resource growth trend monitor (e.g. kernel-memory)
ze show tcp-check <ip> <port>     # TCP connectivity probe
ze show traceroute <target>       # ICMP path trace
ze show capture interface <iface> tcp port 179 count 10 format text
ze show capture raw action start|dump|stop protocol bfd [format pcap|json]
ze show dns lookup <name> type A  # DNS resolution
ze show dns cache stats           # Cache hit/miss statistics
ze show system sockets tcp        # Socket state (replaces ss)
ze show system kernel-log level warning count 50
ze show system goroutines summary # Goroutine distribution (supports | plugin <name>)
ze show system file-descriptors summary
ze show system profile cpu duration 10s
ze cli -c "show system profile type heap | summary"   # Top 32 functions (also mutex, block, | plugin <name>)
ze show crashes                   # Panic crash reports
ze show mtu [host <address>] [exhaustive] [detail]  # Path MTU to IPsec peers and 10 non-IPsec tunnel kinds
ze show ping <target> do-not-fragment honor-cache|bypass-cache
ze show log levels                # Subsystem log levels
ze show log recent                # Recent entries from the in-memory log ring (| plugin <name>, | operation <id>)
ze show plugin list               # Plugins in this binary and their setup outcome
ze show plugin declarations       # What each plugin declares
ze show doctor                    # Readiness, runtime and plugin checks, each finding with its fix
ze show data check                # Store integrity verdict, from the daemon
ze show resolve rir <asn>         # Which Regional Internet Registry holds an ASN
ze show thanks list               # Third-party works compiled into this binary
ze show thanks licence [| name <work>]  # Carried licence texts, optionally for one work
```

Five inspection commands accept `| plugin <name>` to inspect an internal or forked plugin process: `show system goroutines`, `show runtime memory`, `show system memory`, `show system profile`, and `show log recent`. Five commands accept `| operation <id>` to correlate one reload or command: `show log recent`, `show event recent`, `show errors`, `show audit`, and `show system reload history`.

`show doctor` runs the offline checks together with the daemon's runtime and plugin checks, and lists recent errors and active warnings from the report bus as `doctor-recent-events` rows, each with its fix. The local `ze doctor` asks the daemon for the same answer first. A stopped plugin (`doctor-plugin-stopped`) comes back with `ze request plugin restart <name>`. See [Health checks](health-checks).

`show plugin list` replaces `show plugins`. `show mtu` measures the path to every IPsec peer, 10 non-IPsec tunnel kinds (GRE, GRETap, IP6GRE, IP6GRETap, VXLAN, WireGuard, IPIP, SIT, IP6Tnl, and IPIP6), and a reference address. See [Path MTU](path-mtu). `traceroute` takes the same `do-not-fragment` option as `ping`.

`show crashes` and `show host` fall back to in-process reading when the daemon is not running, so you can inspect a crash or the hardware inventory after the process has died.

See [Production Diagnostics](production-diagnostics) for the full symptom-based guide.

## Routing and forwarding

```bash
ze show rib                       # Protocol RIB as the system RIB plugin (`rib`) holds it
ze show nexthop-table             # Resolved next-hops with recursion depth
ze show ecmp-groups               # ECMP nexthop groups (max 128 members)
ze show fib dummy                 # Routes held in memory by fib-dummy (programmed: no)
ze show fib dummy counters        # Change and label counters for fib-dummy
ze show fib vpp                   # Routes tracked by fib-vpp (VPP is post-release)
ze show mpls forwarding [limit <N>] # MPLS label table (push/swap/pop): kernel AF_MPLS, or VPP under backend vpp
ze show ospf neighbor             # OSPF adjacencies (also: interface, database, route, spf, border-routers)
ze show ospf route fast-reroute   # LFA / TI-LFA backups (computed and shown, not programmed into the kernel)
ze show isis neighbor             # IS-IS adjacencies (also: database, route, interface, hostname, spf-log)
ze show isis database [detail]    # LSDB; every row carries own
ze show vrrp                      # VRRP groups, with effective-priority and tracked-down
ze cli -c "show vrrp interface | limit name <iface>"  # VRRP groups on one interface
ze show vrrp statistics           # Per-group counters, including the owner, owner-conflict and address-list reasons
ze show bgp adj-rib-in            # Routes each peer sent that passed the import chain
ze show bgp adj-rib-in pre-policy # Original received routes before import policy (opt-in)
ze show bgp adj-rib-in status     # Adj-RIB-In summary
ze show bgp healthcheck [<name>]  # Healthcheck probes: name, group, state (one probe in full)
ze show bfd sessions              # BFD sessions
ze show bfd session address <peer>  # One BFD session
ze cli -c "show bfd profile | limit name <name>"      # One BFD profile
ze show bgp update-delay          # Startup update-delay hold state
ze show bgp reject-asn            # Every reject-asn list (narrow with | limit name <name>)
ze show bgp reject-asn known transit-free
ze show rsvp-te fast-reroute      # RSVP-TE FRR protection state (PLR, bypass LSPs)
ze show policy routes             # Policy-based routing rules (PBR)
ze cli -c "show policy test export update <HEX> | limit peer <peer>"  # Dry-run a policy against routes, no apply
ze cli -c "show policy chain [import|export] | limit peer <peer>"     # Effective filters and final per direction
ze show rib candidates [prefix <prefix>]  # Every Loc-RIB path offered, selected, standing by or hidden
```

`show rib` reports `route-type` for a discard route: `blackhole`, `unreachable`, or `prohibit`. The key is omitted for an ordinary route, so its presence is the signal. `show isis database` reports `own`, true for an LSP this node originated, on every row. `show rib candidates` names, on a hidden path, the import chain that hid it (`hidden-by`, `chain`), so a route missing from `show rib` can be traced to its policy.

## Subsystem status

```bash
ze show flow export [name <collector>] # sFlow/NetFlow/IPFIX exporter stats
ze show flow recent [dst <prefix>]     # Recent conntrack flows from the bounded ring
ze show traffic control [<interface>]  # TC qdisc, class, and queue statistics
ze show traffic usage [name <interface>] # Per-interface eBPF byte accounting
ze show storage smart             # Per-device SMART health and self-tests
ze show gnmi                      # gNMI server status and subscriptions
ze show audit                     # Local audit log (action/actor/surface/time filters, | operation <id>)
ze show aaa accounting            # TACACS+ accounting queue drops
ze tacacs show [<config>]         # Probe configured TACACS+ server reachability
ze show pki certificates          # Certificate store
ze cli -c "show pki certificate pem | limit name <name>"                # Export a certificate as PEM
ze cli -c "show pki certificate bundle pem confirm | limit name <name>" # Export certificate + private key (RBAC edit + confirm)
ze cli -c "show pki certificate fingerprint | limit name <name>"
ze show pki local-ca pem          # The local CA certificate for hub and plugin TLS
ze show firewall domain-group [<name>]  # DNS-sourced firewall address groups
ze show system ntp                # NTP synchronization state, from the running NTP process
ze show system ntp peers          # NTP servers: offset, round-trip time, stratum, reachability
ze show system date               # Time; an enabled NTP client adds ntp-synced, ntp-source, ntp-offset
```

## Config, DNS, and discovery

```bash
ze show config running [| implied]     # The configuration the daemon applied, secrets masked
ze show config source file <file> [| implied]  # Read-authorized masked source view of a host file
ze show config dump <file> [| implied] # Parse a config file and print it
ze show config list               # Configs in the configuration directories
ze show exabgp migration config content <base64> [name <file>] [dry-run]
ze show exabgp migration environment content <base64> [name <file>] [dry-run]
ze show diagnostic <code>         # Explain a diagnostic code and the command that fixes it
ze show skills                    # Bundled agent skills
ze show system dns                # Learned resolver records and each dns-source consumer's selection
ze show dns resolver              # LAN DNS resolver: config, listeners, cache, hit rate, upstream results
ze show as112                     # AS112 node status
ze show geodns                    # GeoDNS server status
ze show resolve rir <asn>         # Which Regional Internet Registry holds an ASN
```

## Fleet (Experimental / post-release)

Hub and managed-device fleet inspection commands (Experimental, not supported in the first release):

```bash
ze show fleet status                                    # Managed flag, hub declaration, baseline/active hashes, chain state
ze show fleet devices [| label <k>=<v>]                 # Declared and remembered managed devices on a hub
ze cli -c "show fleet device | limit name <name>"       # Connection, config, fetch, and acknowledgement history
ze cli -c "show fleet device inventory | limit name <name>" # Latest reported hardware and software inventory
ze cli -c "show fleet device health | limit name <name>"    # Latest reported per-component health
ze show fleet health                                    # Aggregated healthy, degraded, down, and unreported counts
ze show fleet divergence list                           # Managed clients whose held config the hub keeps
ze cli -c "show fleet divergence | limit name <client>" # Diff between hub-served config and held client config
ze show fleet sample latest                             # Latest metric observations across authorized devices
ze show fleet sample series                             # Dual-resolution metric history series
ze show fleet sample storage                            # Metric history budgets, retention, and byte usage
ze cli -c "show fleet alarm [| first <N>]"              # Open hub-derived fleet alarms with hidden-behind causes
ze cli -c "show fleet alarm history | limit name <name> [| first <N>]" # Retained alarm openings and clearings for one device
ze show fleet audit                                     # Centralized hub fleet audit log entries
```

To give a coding agent the bundled `ze` skill, see [Use Ze with an AI agent](ai-agent).

`show config running` answers what the daemon applied, so after a refused reload it still shows the config in force, where `ze config dump` parses a file. `show dns resolver` answers `running false` while the resolver plugin is not running.

## IPsec

```bash
ze show vpn ipsec status                  # Engine status
ze show vpn ipsec sa                      # Active IKE and Child SA detail
ze cli -c "show vpn ipsec peer | limit name <name>" # One peer, full detail
ze show vpn ipsec dataplane sa [spi <spi>]  # Kernel SAD read back
ze show vpn ipsec dataplane policy        # Kernel SPD read back
ze show vpn ipsec dataplane drift         # Child SAs the kernel does not hold
ze clear vpn ipsec sa all                 # Terminate every SA (the bare form is refused)
ze clear vpn ipsec sa peer <name>         # Terminate one peer's SAs
ze monitor vpn ipsec
```

`show vpn ipsec sa` and `show vpn ipsec peer | limit name <name>` report `bytes-in`, `packets-in`, `bytes-out`, `packets-out`, and `counters-known` inside `child-sa`, plus `peer-window-size`. A counter is null, never zero, when the SAD could not be read, so a null says "unknown" and a zero says "no traffic".

The three `dataplane` commands read the kernel rather than the engine's own belief about what it installed. `dataplane sa` refuses SPI 0, which RFC 4303 Section 2.1 reserves. `dataplane sa` rows also carry `df-bit`, `dscp-map` and `icmp-error-check`, read back from the kernel's state flags, with `options-known` false when the backend could not read them; `dataplane policy` rows carry `icmp-error-return`. See [IPsec](ipsec). `dataplane drift` exits non-zero when it finds a Child SA the engine counts as installed whose SPI the kernel SAD does not hold, so a script can test it. A rekey window holds two SPIs and is not drift.

## Traffic, anomaly, and DDoS

All read-only and safe in scripts. The feature, anomaly, and DDoS views report facts and status; they do not act.

```bash
ze show traffic stat              # Aggregated snapshot: rates, top talkers, top ports, protocol mix
ze show traffic usage             # Per-interface eBPF byte accounting
ze show traffic feature           # Neutral per-source traffic feature signals (facts, not verdicts)
ze show anomaly detect            # Recent behavioral anomaly incidents (report-only)
ze show anomaly observe           # Anomaly incident lifecycle store
ze show anomaly shape             # Anomaly responder mode and armed sources
ze show ddos status               # DDoS observation status
ze show ddos incidents            # Recent DDoS incident ring (newest first)
ze show metrics pool              # Per-attribute-pool occupancy and dedup rates
```

`monitor traffic stat` opens the same data as a full-screen live monitor (top talkers, ports with amplification labels, protocol mix, severity, sparkline history); Esc or q quits.

## Debug, Class of Service, and IRR

```bash
ze show debug                             # Live daemon debug state (not stored profile)
ze show class-of-service                  # CoS profiles and assignments
ze show bgp irr                           # IRR filter status, one row per AS-SET in use
ze cli -c 'show bgp irr | prefixes | limit peer <peer>'  # IRR-resolved prefixes for a peer
ze show bgp irr check <peer> <prefix>    # Test prefix against IRR filter
ze show irr                               # Stored IRR datasets, their schedule and consumers
ze show firewall irr                      # IRR lists the firewall enforces, per reference
```

## Live monitoring

```bash
show ping <target>                # Bounded ICMP batch, prints a summary (5 probes, 5s timeout)
show ping <target> count 10 size 1400   # count 1-100, size = ICMP payload bytes (1-65507)
monitor ping <target>             # Continuous ICMP with live stats, until Ctrl-C
monitor ping <target> interval 500ms count 5   # send cadence 100ms-30s, stop after 5
monitor traceroute <target>       # mtr-style continuous traceroute
monitor system netlink all        # Kernel route/link/address changes
monitor interface rate            # Live interface rate tracking
monitor traffic stat              # Full-screen live traffic monitor (top talkers, ports)
```

`show ping` and `monitor ping` share `count` (1-100) and `size` (1-65507); `monitor ping` also takes `interval`. `size` is the ICMP payload, so `size 1400` sends 1400 payload bytes on top of the 8-byte ICMP and 20-byte IPv4 headers. `monitor traceroute` supports pipe enrichment: `| log | origin` annotates hops with ASN names, `| log | resolve` adds reverse DNS.

## Pipes

The shell understands a set of pipe operators borrowed from network OS shells. These are the ones an operator types most. The complete catalog, with the class and the argument of each operator, is on the [CLI](cli) page.

| Pipe | Effect |
|---|---|
| `\| json` | Render the structured response as JSON. |
| `\| ndjson` | One compact JSON object per line. |
| `\| yaml` | Render as YAML. |
| `\| table` | Render as a table. |
| `\| text` | Space-aligned columns, no box-drawing. |
| `\| raw` | The dispatcher's JSON, byte for byte. |
| `\| match <text>` | Keep the rows holding this text. |
| `\| count` | Just the row count. |
| `\| no-more` | Disable paging for long output. |
| `\| log` | Scrollback output for streaming commands. |
| `\| first N` | Keep only the first N items. Server-side early termination when supported. |
| `\| last N` | Keep only the last N items (trailing window). |
| `\| display <field>...` | Answer with these fields, in this order. |
| `\| fill [alpha] [reverse]` | Bring the remaining columns back, in the command's own order or alphabetically. |
| `\| origin` | Annotate IPs with ASN names (Team Cymru). |
| `\| resolve` | Annotate IPs with reverse DNS hostnames. |
| `\| save <path>` | Write the answer to a file (0600) and pass it through. |
| `\| limit <key> <value>` | Narrow a display command server-side by a registered YANG key (press Tab after `\| limit ` to complete keys). |
| `\| extensive` | Full server-side detail on commands that support it (`show bgp peer`, `show interface`, `show subscriber`). `show bgp peer` also accepts `\| capabilities`, `\| statistics`, and `\| session-facts`. |

A command declares whether its answer is one document or rows; the CLI refuses an operator that declaration cannot support before the command runs. `show command help <path>` and `ze help command "<path>" --json` list the exact operators, registered `limit` keys, and any declared operational failures (`message`, optional `why`, `fix`) for a command.

## See also

- [Monitoring](monitoring) for live event streams and the auto-refreshing dashboard.
- [Production Diagnostics](production-diagnostics) for symptom-based troubleshooting.
- [Health Checks](health-checks) for the health registry and report bus.
- [Command reference](command-reference) for every command and every flag.
- [CLI reference](cli) for the interactive shell, history, and tab completion.

> Adapted from [main/docs/guide/command-reference.md](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md) and [main/docs/features/cli-commands.md](https://github.com/ze-software/ze/blob/main/docs/features/cli-commands.md).
