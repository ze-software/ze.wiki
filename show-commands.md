> **Pre-Alpha.** This page describes behavior that may change.

This is the day-2 operator's quick reference for the `ze show` family. The full command list is in [reference/command-reference.md](command-reference). What follows is the ten you will type the most.

`ze show` is the read-only path. It cannot mutate state, which makes it the right thing to put in monitoring scripts and dashboards. The same commands work inside the interactive shell after `ze cli`, just without the `ze ` prefix.

In a shell, quote the pipe. Ze's pipe operators are part of the Ze command, and an unquoted `|` runs another program instead: type `ze show bgp '|' summary`, or `ze cli -c "show bgp | summary"`. Inside `ze cli`, type the pipe as it is. The answer is `text` by default, so a script asks for `'|' json`.

## The most-used

```bash
ze show bgp '|' summary                                     # Router figures and one compact row per peer
ze show bgp                                                 # Router and RIB figures, counts, and the full peer rows
ze show bgp peer                                            # The peer rows alone
ze show bgp peer <name>                                     # Everything about one peer
ze show bgp peer '|' limit name <name> '|' capabilities     # Negotiated capabilities for one peer
ze show bgp peer '|' limit family ipv4/unicast              # The peers of one address family
ze show rib bgp                                             # Received BGP routes
ze show rib bgp '|' advertised                              # Advertised BGP routes
ze show interface '|' summary                               # One-line-per-interface summary
ze show interface rate                                      # Per-interface rate tracking
ze show uptime                                              # Daemon start time and running duration
ze show bgp rpki '|' status                                 # RPKI health: cache sessions and the actions in force
ze show health                                              # Component health registry
ze show warnings                                            # Active operational warnings
ze show errors                                              # Recent error events
ze show version                                             # Version, build, plugin list
ze show debug                                               # Live debug module state
```

Every one of these is verb-first. Operational display commands stop at their subject and narrow server-side through `| limit <key> <value>` (with Tab autocompletion for each command's registered YANG keys), then through an optional view such as `| summary`, `| capabilities` or `| statistics`. Put the `| limit` before the view.

One word typed after a command that has a default selector is that selector, so `show bgp peer edge1` runs as `show bgp peer | limit name edge1`. A view name typed alone runs as that view, so `show bgp summary` is `show bgp | summary`.

Two kinds of older spelling are refused. Some leave out the verb: `bgp summary` is an unknown command, while `show bgp summary` works. `peer list`, `rpki status`, `rib routes` and `daemon status` are refused for the same reason. Others spell a view or a filter as extra words: `show bgp peer list`, `show bgp peer <sel> detail` and `show interface name <n> detail`. Use the pipe forms on this page instead.

## show bgp

`show bgp` answers the router-id, local AS, uptime, peer counts and RIB figures, with the full peer rows under `peers`. For "is anything down right now", add `| summary`: it keeps the router figures and prints a compact table of every peer.

```bash
ze show bgp '|' summary        # router figures and a compact session table
ze show bgp '|' status         # health check over every configured peer
ze show bgp peer '|' where state != established   # only the sessions that are not up
```

The router figures include `router-id`, `local-as`, `uptime`, `table-version`, `rib-entries`, `peers-configured`, `peers-established`, `peers-down` and `peers-admin-down`. `| status` answers `healthy`, which is true when no configured peer is down for a reason other than an operator shutdown, with the peer counts and one row per peer. `| summary` also gives each peer's `accepted-prefixes` and `sent-prefixes`, its message counters and its queue depths, plus the memory the RIB and peer records use. `show bgp` itself takes no `| limit`. Narrow the peers with `show bgp peer`.

## show bgp peer

One row per peer, with everything Ze knows about the session: `address`, `name`, `description` (the peer's own `description` leaf, not the group name), `group`, the remote AS, the state, the time in that state, the route counts and the session counters. `routes-received` counts routes before policy, `routes-accepted` after it, and `routes-sent` what Ze advertised.

Narrow it with one of four keys, then pick a view:

```bash
ze show bgp peer '|' limit name edge1                     # by configured name
ze show bgp peer '|' limit ip 10.0.0.1                    # by address
ze show bgp peer '|' limit asn 65001                      # by remote AS
ze show bgp peer '|' limit family ipv4/unicast            # by address family
ze show bgp peer '|' limit name edge1 '|' statistics      # counters
ze show bgp peer '|' limit name edge1 '|' history         # the session's past state transitions
ze show bgp peer '|' limit name edge1 '|' session-facts   # what each side sent in its OPEN, ADD-PATH, message and prefix counts
ze show rib bgp '|' limit peer edge1                      # the routes of that peer
```

It reports `connect-retry-counter`, the RFC 4271 Section 8.1.1 session attribute counting how many times the peer has tried to establish a session. Only an operator start or stop resets it to zero, so a high value on an ESTABLISHED session says the session flapped to get there. The same value is exported as the `ze_bgp_connect_retry_counter` gauge.

## uptime

`ze show uptime` reports when the daemon started and how long it has been running. Two fields: `start-time` (RFC 3339) and `uptime` (duration string). Useful after a graceful restart or reload to confirm the process came up when you expected.

For per-peer uptime, use `show bgp peer` or `show bgp | summary`.

## show rib and show rib bgp

`show rib` lists every path each protocol offered to the system RIB: the selected ones, the ones standing by, and the hidden ones with their `hidden-reason`. A route missing from the forwarding table can be traced here to the policy that hid it. An address after the command finds the longest match, and a prefix finds that prefix.

```bash
ze show rib                                       # every path offered
ze show rib 192.0.2.10                            # longest match for an address
ze show rib '|' best                              # the selected paths
ze show rib '|' hidden                            # the paths an import chain hid, with the reason
ze show rib '|' ecmp                              # the multipath groups
ze show rib static                                # one protocol: static, ospf, isis, bgp, connected
ze show rib nexthop                               # resolved next hops
```

`show rib bgp` streams BGP routes, one row per route, received routes by default. Put the `| limit` filters first, then one view, then `| count`, `| json` or `| no-more`.

```bash
ze cli -c "show rib bgp | limit family ipv4/unicast | count"
ze cli -c "show rib bgp | limit community 65000:100"
ze cli -c "show rib bgp | limit prefix 192.0.2.0/24 | no-more"
ze cli -c "show rib bgp | limit covering 192.0.2.10"
ze cli -c "show rib bgp | limit exact 192.0.2.0/24 | recursive"
ze cli -c "show rib bgp | limit family ipv4/unicast | candidates"
ze cli -c "show rib bgp | limit regexp _65001$"
ze cli -c "show rib bgp | cidr-only"
ze cli -c "show rib bgp | limit community-list MY-COMMUNITIES"
ze cli -c "show rib bgp | limit as-path-list MY-AS-PATHS"
ze cli -c "show rib bgp | limit family ipv4/unicast | totals"
ze cli -c "show rib bgp | advertised | count"
ze cli -c "show rib bgp | adj-rib-in"
ze cli -c "show rib bgp | limit peer edge1 | pre-policy"
```

The BGP metadata and path attributes of each row are under `attributes`. Received rows also carry `age`, the whole seconds since the stored attributes last changed.

`| adj-rib-in` shows the raw Adj-RIB-In entries, each with `filtered` and, when the import chain denied it, the `filter-step` that did. `| pre-policy` shows the original routes retained before import policy, when `bgp { pre-policy-rib }` is configured. It takes `| limit peer`, `asn`, `family` or `exact`, before the view.

## show interface

`show interface` narrows through `| limit name <name>` and `| limit type <type>`, and its views are `| summary`, `| status`, `| errors`, `| counters` and `| extensive`. The positional spellings (`show interface brief`, `show interface detail <name>`, `show interface name <name> detail`, `show interface counters <name>`, and `show interface type <type>`) are refused.

```bash
ze show interface                                           # every interface
ze show interface '|' summary                               # one line each: name, state, IP, MTU
ze show interface scan                                      # discover and classify every OS interface
ze show interface '|' limit type ethernet                   # Ethernet interfaces, the physical ports included
ze show interface '|' limit type bond                       # only bond/LACP interfaces
ze show interface '|' errors                                # only interfaces with a non-zero error or drop counter
ze show interface rate '|' limit name eth0                  # per-second rx/tx rates for one interface
ze show interface '|' limit name eth0 '|' extensive         # full detail for one interface
ze show interface '|' limit name eth0 '|' counters          # counters for one interface
ze show interface pppoe-client                              # each PPPoE client: state, session, addresses, DNS, delegated prefixes
ze show interface delegated-prefix                          # each LAN unit's DHCPv6 delegated-prefix entry and its state
```

For bond interfaces, `show interface` includes a `bond` block with mode, hash policy, aggregator ID, and per-member LACP actor/partner IDs, keys, and state flags (optional LACPDU packet counters are omitted on kernel).

`ze show interface`, its views and `ze show interface <name>` are served in-process, so they read the local kernel with no daemon. `scan`, `rate`, `pppoe-client` and `delegated-prefix` go to the daemon.

## Connectivity tests: resolve ping, resolve traceroute

`resolve ping` and `resolve traceroute` run in the daemon, on Ze's own ICMP engine (no OS shell-out). They are available inside the shell and over the API without needing a separate shell account on the router. Their options are keywords after the target.

```bash
ze cli -c "resolve ping 10.0.0.1"
ze cli -c "resolve ping 10.0.0.1 source 192.0.2.1 count 5 size 1500"
ze cli -c "resolve traceroute 10.0.0.1"
ze cli -c "resolve traceroute 10.0.0.1 source 192.0.2.1"
```

| Keyword | Command | Purpose |
|---|---|---|
| `source <addr>` | both | Bind to a specific local address. |
| `count <N>` | `ping` | Number of probes. |
| `size <bytes>` | `ping` | Payload size. |
| `max-hops <N>`, `probes <N>` | `traceroute` | How far to trace, and how many probes. |
| `do-not-fragment honor-cache\|bypass-cache` | both | Set the DF bit, and use or ignore the cached path MTU. |

Both are bounded in time, so they cannot stall the dispatcher.

## show rib rpf

Reverse Path Forwarding lookup on the sharded Loc-RIB. Returns the best-path entry for the longest matching prefix. Useful for external multicast daemons (PIM-SM) that need to resolve upstream next-hops. CIDR families only (IPv4/IPv6 unicast/multicast).

```bash
ze show rib rpf family ipv4/unicast address 10.0.1.5
```

## show bgp rpki, warnings, errors

`show bgp rpki` shows the validation counters and one row for each cache server. The rest of the family are views of it: `| summary` (the counters alone), `| status`, `| cache`, `| roas` and `| aspas`, with `| limit prefix <prefix>` or `| limit asn <asn>` before the view. `request bgp rpki validate <prefix> <origin-asn>` tests one route. `warnings` and `errors` query the operational report bus that the BGP reactor and the rest of the subsystems publish to. Warnings are state-based (something is wrong right now). Errors are events (something happened, with a timestamp).

```bash
ze show warnings '|' json
ze show warnings '|' limit source bgp              # only warnings from one subsystem
ze show errors '|' json
ze show errors '|' limit source l2tp '|' first 5   # the last 5 errors from one subsystem
```

The login banner reads from the same bus and surfaces the active warnings when you connect.

## show l2tp config, sessions, pools, and subscribers

`ze show l2tp config` reports effective configured `mru` and `authentication-allow`, with `shared-secret` redacted. `ze show l2tp session` lists sessions and `ze show l2tp session '|' limit id <id>` selects one local session ID. Both session responses include `birth`, original bound `listener`, actual negotiated `mru` (the peer's receive MRU), and `auth-method`. Single-session reads (`show l2tp session | limit id <id>`, `show l2tp session history | limit id <id>`, `show l2tp session traffic | limit id <id>`, and `show l2tp observer | limit id <id>`) accept optional `tunnel-id`, `listener`, and `expected-id` qualifiers before the pipe to disambiguate reused session IDs. Bare `show l2tp observer` summarizes active session event rings with `subscriber-id` and `tunnel-id`.

`ze show l2tp pool` reports default and named IPv4 and IPv6 subscriber pool allocations. `ze show subscriber '|' limit id <id> '|' extensive` prints per-family subscriber registry fields for one subscriber. See [L2TP](l2tp#ppp-negotiation) for request-versus-receive MRU and authentication-policy semantics.

## Diagnostics

Production debugging commands, as you type them inside the CLI shell.

```bash
show health                       # Component health (bgp, fib, firewall, iface, ...)
show system diagnostics           # Bounded 10-section live triage snapshot
show system trace [| limit id <id>]  # Flight-recorder status or one go-trace-base64 snapshot
show system watchdog              # Daemon liveness watchdog, probes, hung handlers, recent stalls
show system reload | status       # Reload generation fence, last outcome, last-operation-id
show system reload | history      # Bounded reload transaction journal
show system drift [| limit subsystem <name>]    # Read-only dataplane drift check
show system bad-packets [| limit protocol <name>] [| first <N>]  # Recent malformed wire frames
show firewall trace table <name> ...            # Read-only synthetic packet trace against applied rules
show host trend                   # Resource growth trend monitor (e.g. kernel-memory)
show tcp-check <ip> <port>        # TCP connectivity probe
show traceroute <target>          # ICMP path trace
show capture interface <iface> tcp port 179 | first 10
show capture raw action start|dump|stop protocol bfd [format pcap|json]
show dns lookup <name> type A     # DNS resolution
show dns cache list | statistics  # Cache hit/miss statistics
show system sockets tcp           # Socket state (replaces ss)
show system kernel-log | limit level warning | first 50
show system goroutines            # Goroutine count per state
show system goroutines | limit mode blocked   # The waiting goroutines
show system file-descriptors
show system profile cpu duration 10s
show system profile heap | summary   # Top functions (also mutex, block)
show crashes [| latest]           # Panic and kernel crash reports
show mtu [host <address>] [exhaustive] [| recursive]  # Path MTU to IPsec peers and 10 non-IPsec tunnel kinds
show ping <target> do-not-fragment honor-cache|bypass-cache
show log levels                   # Subsystem log levels
show log recent [| limit level|component|plugin|operation <value>]  # Recent entries from the in-memory log ring
show plugin list                  # Plugins in this binary and their setup outcome
show plugin declarations          # What each plugin declares
show doctor                       # Readiness, runtime and plugin checks, each finding with its fix
show data check                   # Store integrity verdict, from the daemon
show resolve rir <asn>            # Which Regional Internet Registry holds an ASN
show thanks list                  # Third-party works compiled into this binary
show thanks licence [| limit name <work>]  # Carried licence texts, optionally for one work
```

Five inspection commands accept `| limit plugin <name>` to inspect an internal or forked plugin process: `show system goroutines`, `show runtime memory`, `show system memory`, `show system profile`, and `show log recent`. Five commands accept `| limit operation <id>` to correlate one reload or command: `show log recent`, `show event recent`, `show errors`, `show audit`, and `show system reload | history`.

`show doctor` runs the offline checks together with the daemon's runtime and plugin checks, and lists recent errors and active warnings from the report bus as `doctor-recent-events` rows, each with its fix. The local `ze doctor` asks the daemon for the same answer first. A stopped plugin (`doctor-plugin-stopped`) comes back with `ze request plugin restart <name>`. See [Health checks](health-checks).

`show mtu` measures the path to every IPsec peer, 10 non-IPsec tunnel kinds (GRE, GRETap, IP6GRE, IP6GRETap, VXLAN, WireGuard, IPIP, SIT, IP6Tnl, and IPIP6), and a reference address. `| recursive` adds each probe. See [Path MTU](path-mtu). `traceroute` takes the same `do-not-fragment` option as `ping`.

`show crashes` and `show host` fall back to in-process reading when the daemon is not running, so you can inspect a crash or the hardware inventory after the process has died. `show host` prints an overview; `| cpu`, `| nics`, `| memory`, `| storage` and the other branches print one section, and `| recursive` prints them all.

See [Production Diagnostics](production-diagnostics) for the full symptom-based guide.

## Routing and forwarding

```bash
show rib                          # Every path offered to the system RIB: selected, standing by or hidden
show rib nexthop                  # Resolved next hops
show rib | ecmp                   # ECMP groups
show route [| limit prefix <prefix>]  # Every route in the kernel table, whoever installed it
show route lookup <ip>            # The route the kernel uses for an address
show fib kernel                   # Only the routes Ze programmed into the kernel
show fib dummy                    # Routes held in memory by fib-dummy (programmed: no)
show fib dummy | counters         # Change and label counters for fib-dummy
show fib vpp                      # Routes tracked by fib-vpp (VPP is not supported in the first release)
show mpls forwarding [| first <N>]  # MPLS label table (push/swap/pop): kernel AF_MPLS, or VPP under backend vpp
show ospf neighbor                # OSPF adjacencies (also: interface, database, spf, border-routers)
show rib ospf | fast-reroute      # LFA / TI-LFA backups (computed and shown, not programmed into the kernel)
show isis neighbor                # IS-IS adjacencies (also: database, interface, hostname, spf-log)
show isis database [| recursive]  # LSDB; every row carries own
show vrrp                         # VRRP groups, with effective-priority and tracked-down
show vrrp | limit name <iface>    # VRRP groups on one interface
show vrrp | statistics            # Per-group counters, including the owner, owner-conflict and address-list reasons
show rib bgp | adj-rib-in         # Raw Adj-RIB-In entries, filtered ones marked
show rib bgp | pre-policy         # Original received routes before import policy (opt-in)
show rib bgp | adj-rib-in | status  # Adj-RIB-In summary
show bgp healthcheck [| limit name <name>]  # Healthcheck probes: name, group, state
show bfd                          # BFD sessions
show bfd | limit address <peer>   # One BFD session
show bfd profile | limit name <name>  # One BFD profile
show bgp update-delay             # Startup update-delay hold state
show bgp reject-asn               # Every reject-asn list (narrow with | limit name <name>)
show bgp reject-asn known transit-free
show rsvp-te fast-reroute         # RSVP-TE FRR protection state (PLR, bypass LSPs)
show network instance [| limit name <name>]  # Network instances: table, state, interfaces
show routing rule                 # Standalone kernel fwmark routing rules
show policy routes                # Policy-based routing rules (PBR)
show policy test export update <HEX> | limit peer <peer>  # Dry-run a policy against routes, no apply
show policy chain [import|export] | limit peer <peer>     # Effective filters and final per direction
```

`show rib` reports `route-type` for a discard route: `blackhole`, `unreachable`, or `prohibit`. The key is omitted for an ordinary route, so its presence is the signal. `show isis database` reports `own`, true for an LSP this node originated, on every row. `show rib static | skipped` lists the static routes Ze could not program, each with its reason.

## Containers

```bash
show container list                                # Every configured container and its state
show container list | limit name <name> | extensive  # One container in full
show container log lines 50 | limit name <name>    # Its recent output
show container image list                          # Images in the store
show container volume list                         # Persistent volumes
show container network list                        # Container networks
```

`monitor container log | limit name <name>` follows the output live, and `request container shell name <name>` opens a shell inside. See [Containers](containers) and [Container shell](container-shell).

## Subsystem status

```bash
show flow export [| limit name <collector>]    # sFlow/NetFlow/IPFIX exporter stats
show flow recent [| limit dst <prefix>]        # Recent conntrack flows from the bounded ring
show traffic control [| limit name <interface>]  # TC qdisc, class, and queue statistics
show traffic usage [| limit name <interface>]  # Per-interface eBPF byte accounting
show storage smart                # Per-device SMART health and self-tests
show gnmi                         # gNMI server status and subscriptions
show audit                        # Local audit log (| limit action, actor, surface, since, until or operation)
show aaa accounting               # TACACS+ accounting queue drops
show pki certificates             # Certificate store
show pki certificate pem | limit name <name>                 # Export a certificate as PEM
show pki certificate bundle pem confirm | limit name <name>  # Export certificate + private key (RBAC edit + confirm)
show pki certificate fingerprint | limit name <name>
show pki local-ca pem             # The local CA certificate for hub and plugin TLS
show policy address-group [| limit name <name>]  # Address groups from DNS or a URL
show system ntp                   # NTP synchronization state, from the running NTP process
show system ntp peers             # NTP servers: offset, round-trip time, stratum, reachability
show system date                  # Time; an enabled NTP client adds ntp-synced, ntp-source, ntp-offset
```

From the shell, `ze tacacs show [<config>]` probes the reachability of the configured TACACS+ servers.

## Config, DNS, and discovery

```bash
show config running [| implied]      # The configuration the daemon applied, secrets masked
show config source file <file> [| implied]  # Read-authorized masked source view of a host file
show config dump <file> [| implied]  # Parse a config file and print it
show config list                  # Configs in the configuration directories
show exabgp migration config content <base64> [name <file>] [dry-run]
show exabgp migration environment content <base64> [name <file>] [dry-run]
show diagnostic <code>            # Explain a diagnostic code and the command that fixes it
show skills                       # Bundled agent skills
show system dns                   # Learned resolver records and each dns-source consumer's selection
show dns resolver                 # LAN DNS resolver: config, listeners, cache, hit rate, upstream results
show as112                        # AS112 node status
show geodns                       # GeoDNS server status
show resolve rir <asn>            # Which Regional Internet Registry holds an ASN
```

`show config running` answers what the daemon applied, so after a refused reload it still shows the config in force, where `ze config dump` parses a file. `show dns resolver` answers `running false` while the resolver plugin is not running.

To give a coding agent the bundled `ze` skill, see [Use Ze with an AI agent](ai-agent).

## Fleet (Experimental / post-release)

Hub and managed-device fleet inspection commands (Experimental, not supported in the first release):

```bash
show fleet | status                              # Managed flag, hub declaration, baseline/active hashes, chain state
show fleet devices [| limit label <k>=<v>]       # Declared and remembered managed devices on a hub
show fleet device | limit name <name>            # Connection, config, fetch, and acknowledgement history
show fleet device inventory | limit name <name>  # Latest reported hardware and software inventory
show fleet device health | limit name <name>     # Latest reported per-component health
show fleet health                                # Aggregated healthy, degraded, down, and unreported counts
show fleet divergence list                       # Managed clients whose held config the hub keeps
show fleet divergence | limit name <client>      # Diff between hub-served config and held client config
show fleet sample latest                         # Latest metric observations across authorized devices
show fleet sample series                         # Dual-resolution metric history series
show fleet sample storage                        # Metric history budgets, retention, and byte usage
show fleet alarm [| first <N>]                   # Open hub-derived fleet alarms with hidden-behind causes
show fleet alarm history | limit name <name> [| first <N>]  # Retained alarm openings and clearings for one device
show fleet audit                                 # Centralized hub fleet audit log entries
```

## IPsec

```bash
show vpn ipsec                         # Active IKE and Child SA detail
show vpn ipsec | status                # Engine status
show vpn ipsec | limit peer <name>     # One peer, full detail
show vpn ipsec dataplane sa [| limit spi <spi>]  # Kernel SAD read back
show vpn ipsec dataplane policy        # Kernel SPD read back
show vpn ipsec dataplane drift         # Child SAs the kernel does not hold
clear vpn ipsec sa all                 # Terminate every SA (the bare form is refused)
clear vpn ipsec sa peer <name>         # Terminate one peer's SAs
monitor vpn ipsec
```

`show vpn ipsec` reports `bytes-in`, `packets-in`, `bytes-out`, `packets-out`, and `counters-known` inside `child-sa`, plus `peer-window-size`. A counter is null, never zero, when the SAD could not be read, so a null says "unknown" and a zero says "no traffic".

The three `dataplane` commands read the kernel rather than the engine's own belief about what it installed. `dataplane sa` refuses SPI 0, which RFC 4303 Section 2.1 reserves. `dataplane sa` rows also carry `df-bit`, `dscp-map` and `icmp-error-check`, read back from the kernel's state flags, with `options-known` false when the backend could not read them; `dataplane policy` rows carry `icmp-error-return`. See [IPsec](ipsec). `dataplane drift` exits non-zero when it finds a Child SA the engine counts as installed whose SPI the kernel SAD does not hold, so a script can test it. A rekey window holds two SPIs and is not drift.

## Traffic, anomaly, and DDoS

All read-only and safe in scripts. The feature, anomaly, and DDoS views report facts and status; they do not act.

```bash
show traffic stat                 # Aggregated snapshot: rates, top talkers, top ports, protocol mix
show traffic usage                # Per-interface eBPF byte accounting
show traffic feature              # Neutral per-source traffic feature signals (facts, not verdicts)
show anomaly detect               # Recent behavioral anomaly incidents (report-only)
show anomaly observe              # Anomaly incident lifecycle store
show anomaly shape                # Anomaly responder mode and armed sources
show ddos | status                # DDoS observation status
show ddos | incidents             # Recent DDoS incident ring (newest first)
show metrics pool                 # Per-attribute-pool occupancy and dedup rates
```

`monitor traffic stat` opens the same data as a full-screen live monitor (top talkers, ports with amplification labels, protocol mix, severity, sparkline history); Esc or q quits.

## Debug, Class of Service, and IRR

```bash
show debug                              # Live daemon debug state (not stored profile)
show class-of-service                   # CoS profiles and assignments
show bgp irr                            # IRR filter status, one row per AS-SET in use
show bgp irr | prefixes | limit peer <peer>  # IRR-resolved prefixes for a peer
show bgp irr check <peer> <prefix>      # Test prefix against IRR filter
show irr                                # Stored IRR datasets, their schedule and consumers
show firewall irr                       # IRR lists the firewall enforces, per reference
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
| `\| exclude <text>` | Drop the rows holding this text. |
| `\| where <field> <op> <value>` | Keep the rows whose field compares true, as in `\| where state != established`. |
| `\| sort <field> [desc]` | Order the rows by a field. |
| `\| count` | Just the row count. |
| `\| no-more` | Disable paging for long output. |
| `\| log` | Scrollback output for streaming commands. |
| `\| first N` | Keep only the first N items. Server-side early termination when supported. |
| `\| last N` | Keep only the last N items (trailing window). |
| `\| select <field>...` | Answer with these fields, in this order. |
| `\| hide <field>...` | Leave these fields out. |
| `\| fill [alpha] [reverse]` | Bring the remaining columns back, in the command's own order or alphabetically. |
| `\| depth <n>`, `\| recursive` | Expand nested detail to a depth, or in full. |
| `\| origin` | Annotate IPs with ASN names (Team Cymru). |
| `\| resolve` | Annotate IPs with reverse DNS hostnames. |
| `\| save <path>` | Write the answer to a file (0600) and pass it through. |
| `\| limit <key> <value>` | Narrow a display command server-side by a registered YANG key (press Tab after `\| limit ` to complete keys). |
| `\| extensive` | Full server-side detail on commands that support it (`show interface`, `show subscriber`, `show container list`, `show version`). |

A command declares whether its answer is one document or rows; the CLI refuses an operator that declaration cannot support before the command runs. `show command help <path>` and `ze help command "<path>" '|' json` list the exact operators, registered `limit` keys, and any declared operational failures (`message`, optional `why`, `fix`) for a command.

## See also

- [Monitoring](monitoring) for live event streams and the auto-refreshing dashboard.
- [Production Diagnostics](production-diagnostics) for symptom-based troubleshooting.
- [Health Checks](health-checks) for the health registry and report bus.
- [Command reference](command-reference) for every command and every flag.
- [CLI reference](cli) for the interactive shell, history, and tab completion.

> Adapted from [main/docs/guide/command-reference.md](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md) and [main/docs/features/cli-commands.md](https://github.com/ze-software/ze/blob/main/docs/features/cli-commands.md).
