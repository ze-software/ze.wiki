> **Pre-Alpha.** This page describes behavior that may change.

The CLI is a network OS shell, not a Unix wrapper. You connect over SSH, you get tab completion driven by the YANG schema, and the workflow is the one operators of JunOS or Cisco IOS already know: edit, diff, commit, rollback. This is the long version of the [CLI tour](cli-tour).

## The four entry points

```bash
ze cli                                                        # Interactive shell
ze cli -c "show bgp peer"                                     # One-shot command, exits after
ze cli -c "show bgp peer | limit name upstream"               # One peer, narrowed in the daemon
ze show bgp                                                   # Read-only query, safe in scripts
ze start --cli                                                # Start daemon + interactive CLI attached
ze show bgp peer | ze pipe match established                  # The same pipe operators, run in your shell
ze start --web-only                                           # Start daemon with web UI only (no SSH CLI)
```

`ze cli` is the interactive path. `ze cli -c` runs a single command and exits, with a non-zero exit code on error so it composes with shell pipelines. `--format <name>` picks the output format for that one invocation. `ze show` is the read-only subset: it cannot mutate state, which is exactly what you want in a monitoring script. `ze start --cli` starts the daemon and immediately drops into an interactive CLI session attached to it; that console needs no SSH server, and `exit` or Ctrl-D detaches it and leaves the daemon running. `ze pipe` brings the pipe operators of the table below to JSON you already captured: pipe through `ze pipe table` or `ze pipe match <text>`. `ze start --web-only` starts the daemon with the web UI but without the SSH CLI server.

Every command that takes a **filename argument** treats `-` as stdin (reading) or stdout (writing), so configs stream through pipes without temp files: `generate | ze config dump -`, `ze config migrate -o - old.conf`. stdin is consumed once (a second `-` in one command fails cleanly), a file literally named `-` is `./-`, and the TTY-bound editor commands (`ze config edit`, `ze config rollback`, `ze config history`) reject it.

## Verb-first grammar

Operational commands read verb first: the action comes first, then the object, then any filters. One registry holds the whole vocabulary, and it holds thirteen verbs. Both the grammar gate and the plugin registration gate derive their verb set from it, so there is no second list.

| Role | Verbs | What the role means |
|---|---|---|
| Read | `show`, `monitor`, `resolve` | Reads state and changes nothing. |
| Config-tree mutation | `set`, `delete` | The only verbs allowed to target an object in the config YANG tree, in path form. |
| Runtime action | `clear`, `request`, `commit`, `update`, `cache`, `create`, `send`, `debug` | Acts on live state. `create` and `delete` also manipulate live kernel resources such as netlink interfaces. `send` transmits protocol messages to a peer. `debug` perturbs live protocol state for introspection, which is why it is not a read. |

A small, learnable verb set is the point, so adding a verb is a vocabulary decision rather than a convenience.

A few words sit outside the verb-first grammar on purpose. `help` belongs to the text bridge, and `stop`, `restart` and `reboot` are answered by the SSH exec middleware before the dispatcher sees them. `request restart` and `request reboot` are the verb-first forms of the last two.

```bash
show host                                   # read-only query
show crashes                                # read-only query
show event list                             # read-only query
show metrics pool                           # read-only query
monitor traffic stat                        # live stream
request config archive offsite              # runtime action, runs the archive block named offsite
request l2tp outgoing-call remote lns1 called 5551234
send bgp * flowspec destination-ipv4 192.0.2.0/24 discard
```

After the verb comes the object, which is the component or plugin that owns the command (`host`, `crashes`, `ddos`, `anomaly`, `traffic`, `l2tp`, and so on), so the command tree mirrors the plugin tree. Display commands stop at their subject. A pipe then picks the view (`show host | cpu`) or narrows the rows in the daemon (`| limit <key> <value>`). State-changing commands (`request`, `create`, `delete`, `update`, `clear`, `send`) keep their selector in the path, so the target is explicit. Qualifiers that belong to an action are keywords in the grammar (`family ipv4/unicast`), never `--flags`. The `--flag` spelling belongs only to the offline `ze ...` shell tooling, not to the command model.

The grammar is uniform: the last noun-first reads moved under `show` (`event list` became `show event list`), the runtime command list moved under `system command`, enabling debug for a subsystem is `set debug module <name>` and disabling it is `delete debug module <name>`, and the interface counters are cleared with `clear interface counters all` or `clear interface name <name> counters`.

**The old forms are gone, not deprecated.** The dispatcher refuses every spelling in the left column.

| Removed | Type instead |
|---|---|
| `daemon reload` | `request reload` |
| `daemon status` | `show status` |
| `daemon quit` | `request halt` |
| `daemon shutdown` | `request shutdown` |
| `bgp summary`, `show bgp summary` | `show bgp` (or `show bgp \| summary`) |
| `bgp health`, `show bgp health` | `show bgp \| status` |
| `bgp monitor` | `monitor bgp` |
| `bgp metrics values` / `bgp metrics list` | `show metrics values` / `show metrics list` |
| `peer list`, `show bgp peer list` | `show bgp peer` |
| `show bgp peer <sel> detail`, `capabilities`, `statistics`, and `show bgp peer \| limit peer <sel> \| extensive` | `show bgp peer \| limit name <name>` (or `ip`, `asn`, `family`), then `\| capabilities`, `\| statistics`, `\| session-facts` or `\| history`. The row already holds the full detail. |
| `show bgp peer <sel> history`, `show bgp peer history` / `show bgp peer rib` | `show bgp peer \| limit name <name> \| history` / `show rib bgp \| limit peer <sel> \| received` |
| `rib routes received` / `rib routes sent`, and everything under `show bgp rib` | `show rib bgp \| received` / `show rib bgp \| advertised` |
| `show bgp rib best` / `show bgp rib status` / `show bgp rib rpf` | `show rib bgp \| best` / `show rib bgp \| status` / `show rib rpf family <family> address <address>` |
| `show bgp family <afi> <safi>` | `show bgp peer \| limit family <afi>/<safi>` |
| `rib clear-in` / `rib clear-out` | `clear bgp rib in <selector>` / `clear bgp rib out <selector>` |
| `rib inject` / `rib withdraw` | `request bgp rib inject` / `request bgp rib withdraw peer` |
| `cache list` | `show cache` |
| `cache forward <id> <peer>`, `request cache forward` | `send bgp <selector> cached <id>` |
| `cache retain <id>` / `cache release <id>` / `cache expire <id>` | `request cache retain <id>`, `request cache release <id>`, `request cache expire <id>` |
| `commit start <name>` and its siblings | `request commit start <name>` |
| `rpki status` and the rest of the family, `show bgp rpki cache` and its siblings | `show bgp rpki \| status`, `\| cache`, `\| roas`, `\| summary`, `\| aspas` |
| `route-refresh <family>` | `request peer <sel> refresh <family>` |
| `subscribe` / `unsubscribe` | `request subscribe` / `request unsubscribe` |
| `command-list`, `show command list` / `command-help <name>` | `system command list` / `show command help <name>` |
| `del bgp peer <name>` | `delete bgp peer <sel>` |
| `system memory` / `system platform` / `system sockets tcp` / `system update` | `show system memory`, `show host \| platform`, `show system sockets`, `show system update` |
| `show system triage` | `show system diagnostics` |
| `show system reload status` / `history` | `show system reload \| status` / `\| history` |
| `system profile heap` / `system goroutines summary` / `system file-descriptors summary` | `show system profile \| summary`, `show system goroutines \| summary`, `show system file-descriptors \| summary` |
| `system file-descriptors max <n>` | `set system file-descriptors <limit>` (or the word `max`) |
| `system kernel-log count <n>` / `system memory-map` | `show system kernel-log \| first <n>` / `show system memory` |
| `interface rate [<name>]`, `show interface rate <name>` | `show interface rate \| limit name <name>` |
| `show interface detail <name>`, `show interface name <name> detail` | `show interface \| limit name <name> \| extensive` |
| `show interface counters`, `show interface name <name> counters` | `show interface \| counters`, `show interface \| limit name <name> \| counters` |
| `show interface brief` / `show interface errors` | `show interface \| summary` / `show interface \| errors` |
| `clear interface counters [<name>]` | `clear interface counters all` / `clear interface name <name> counters` |
| `show interface type <type>` | `show interface \| limit type <type>` |
| `request interface migrate\|up\|down\|mtu\|mac` | Removed with no replacement. Interface admin state, MTU, MAC, and migration are declarative through config editing and `commit`. |
| `capture interface [<name>]` | `show capture interface <name>` |
| `runtime memory` | `show runtime memory` |
| `traceroute <target>` / `tcp-check <host> <port>` | `show traceroute <target>` / `show tcp-check <host> <port>` |
| `show host cpu` and its siblings | `show host \| cpu` |
| `show static` | `show rib static` |
| `show bmp sessions`, `peers`, `collectors`, `rib` / `show rr status` | `show bmp \| sessions` and the others / `show rr \| status` |
| `show vpn ipsec status`, `sa`, `peer` | `show vpn ipsec`, `show vpn ipsec \| status`, `show vpn ipsec \| limit peer <name>` |
| `show ddos status`, `incidents` | `show ddos \| status`, `show ddos \| incidents` |
| `show dns cache stats` / `clear dns cache` | `show dns cache list \| statistics` / `clear dns cache all` |
| `<command> \| display <field>` | `<command> \| select <field>` |
| `set bgp peer <name> with <config>` / `set bgp peer <name> save` | Removed with no replacement. Peer config goes through the editor, or `create bgp peer` for a peer that lives in the running daemon only. |

Two notes on that table. `cache` stays in the verb vocabulary above while no operator command registers a path under it: the cache commands moved under `show` and `request`, and the command tree carries no top-level `cache` node. The `commit` row is about the BGP commit windows below, which live under `request commit`. It says nothing about the config editor's own `commit`, which always takes a subcommand (`commit now`, `commit confirmed <N>`, `commit accept`, `commit abort`, `commit verify`); see [Editor workflow](editor-workflow#commit).

`show bgp` answers with the router and its peer table. `show bgp | summary` gives the router and table figures with a compact peer table, `show bgp | get peers` gives the peer rows alone, and `show bgp | status` gives the health view. An authorization entry keyed on a removed spelling such as `show bgp summary` or `show bgp rib` matches nothing; key it on `show bgp` or `show rib bgp`.

**One view word alone still works.** A view typed straight after its command, as in `show interface summary`, runs as `show interface | summary`. Inside a longer line the word is refused, and the refusal prints the pipe form to type.

**Hyphen names one thing; a space opens a namespace.** A hyphen inside a token joins words that name a single indivisible thing, so `graceful-restart`, `as-set`, `max-prefix`, and `show class-of-service` keep their hyphens. When the left part is an object with members, it becomes its own token so completion can enumerate the members and the command tree keeps mirroring the plugin tree: `show traffic stat`, `show traffic feature`, `monitor traffic stat`, `show flow export`, `show flow recent`, `show policy routes`, `show runtime memory` (Go allocator), `show system memory` (OS process), and `ze isis decode`. If you have muscle memory for the old hyphenated spellings, retype them with a space.

## Interactive launcher (no arguments)

Run `ze` with no arguments in an interactive terminal and it opens a hierarchical, navigable menu of every command instead of printing static help. The launcher groups commands by section, lets you drill into subcommands, and returns the command you select so you can run it.

```bash
ze                                  # Interactive command menu (TTY only)
```

| Behaviour | Detail |
|---|---|
| TTY detection | The menu opens only when stdin is a terminal. When piped or scripted, `ze` prints static help and exits with status 1. |
| Grouping | Commands are listed under section headers. The Operations section also folds in YANG-dispatched verbs, sorted alphabetically. |
| Drill-down | Entries with subcommands show a `>` arrow; selecting one descends a level. A breadcrumb at the top shows where you are. |
| Type-to-filter | Typing narrows the visible entries by name prefix. The filter is shown at the bottom. |
| Keys | Up/Down navigate, Enter selects (or descends), Left/Backspace go back a level, Esc clears the filter then quits. |

The launcher renders in an alternate screen and uses the semantic color system below (structure magenta for the `ze` title and section headers, identity cyan for command names, blue for the breadcrumb, gray for descriptions and hints).

## Color system

Every terminal surface (the launcher, help output, autocomplete, the config editor, the BGP dashboard, ping and traceroute monitors, and structured logs) shares one semantic palette. The rule is consistency: the same color always means the same thing, so you read meaning, not decoration. Hierarchy comes from weight (normal, dim, bold), not hue.

There are seven foreground roles, the practical ceiling before colors stop carrying meaning. The palette is dark-terminal-first and uses ANSI 256-color codes (not true-color) for maximum compatibility, including SSH sessions over constrained links. It degrades automatically: 16-color terminals get the base ANSI mapping, monochrome terminals get bold and dim only.

| Role | Meaning | Color | Used for |
|---|---|---|---|
| structure | "what kind of thing am I looking at?" | 205 magenta | Headers, section titles, prompt path, mode indicators |
| identity | "what can I type or act on?" | 73 cyan | Commands, keywords, completion entries |
| value | "what is the system telling me?" | 82 green | Data values, counts, addresses, ASNs, route counts |
| caution | "something is off, not broken" | 214 orange | Warnings, flags, non-default or degraded state |
| danger | "something is broken, act now" | 196 red | Errors, down state, validation failures |
| muted | "background info, skip on fast scan" | 241 gray | Descriptions, secondary text, timestamps, hints |
| context | "where am I?" | 33 blue | Navigation breadcrumb, current path, positional info |

Two modifiers layer on top of a role rather than acting as roles: **bold** for emphasis (selected row, active state) and a paired dark **background** for inline validation and selected-row highlight.

SSH sessions render the same TUI as local sessions. The Wish middleware detects terminal capabilities per connection and the 256-color codes degrade automatically, so no separate palette is needed.

The interactive prompt is the one place a color names STATE rather than a fixed category. The next command's destination outranks structure there: the prompt is context blue in operational mode (the next command reaches the daemon), value green in configuration mode (the next edit stages, and reaches nothing until commit), and structure magenta whenever the last command failed, whichever mode you are in. Failure clears on the next command that succeeds. The breadcrumb keeps its context color throughout, because it says where you are and a failure does not change that.

A handful of `ze show` subcommands run locally without touching the daemon at all (`version`, `bgp decode`, `bgp encode`, `env`, `schema`, `yang`, `data` (ls, cat, registered), `config` (dump, diff, history, ls, cat, fmt), `interface`). The rest go through the SSH server built into the Ze process.

## Connecting

The SSH server is part of the daemon. `ze init` walks you through username, password, host, and port the first time. Defaults are `127.0.0.1:2222` with an auto-generated ED25519 host key. Credentials live in the Ze database (`database.zefs`) with bcrypt-hashed passwords.

Override the host or port from the environment when you talk to a remote daemon:

```bash
export ZE_SSH_HOST=10.0.0.1
export ZE_SSH_PORT=2222
ze cli
```

`ze cli --remote <host>:<port> --user <name>` talks to a daemon on another box, with credentials from the environment (`ZE_SSH_PASSWORD`) and no local Ze store needed. Ze verifies the server's host key against the current user's OpenSSH `~/.ssh/known_hosts`; `ZE_SSH_KNOWN_HOSTS` (env `ze.ssh.known.hosts`) names another trust file. An unknown, changed or revoked key is refused, and no key is ever enrolled automatically, so provision the file from a trusted source first. Hashed hosts and `[host]:port` entries work, and an IPv6 address forms a correct endpoint. Loopback keeps its local trust policy.

`environment ssh idle-timeout` sets how many seconds an SSH connection can stay silent before Ze closes it. The default is 600 seconds. Receiving or sending data resets the idle timer, so an active terminal or monitor stays open. `ZE_SSH_IDLE_TIMEOUT`, set before Ze starts, overrides the configured value, and `0` disables the timeout. A value Ze cannot read is ignored and `ze doctor` reports it. When TACACS+ command accounting is enabled, Ze masks secret values marked `ze:sensitive` or `ze:bcrypt` in the YANG schema before sending accounting records.

A plain `ssh` login opens at the operational prompt, `ze>`. `set environment ssh login-mode configuration` opens logins in the configuration editor, `ze#`, instead. The setting is read at each login, so a commit applies to the next one. `ze cli` always asks for the operational prompt. Entering the editor needs the `config enter` permission: a profile that denies it starts at `ze>` whatever the default says. See [authorization](authorization).

At daemon startup, Ze verifies that every built-in command requiring a peer selector declares a `selector` leaf in its YANG input and refuses to start if one does not.

```bash
ZE_SSH_KNOWN_HOSTS="$HOME/.ssh/known_hosts" ZE_SSH_PASSWORD='your-password' \
    ze cli --remote router.example:2222 --user operator -c "show version"
```

## Commands

The full list lives in the [command catalog](command-catalog), and the [command reference](command-reference) explains it. The most-used groups are these.

### Peer commands

```text
show bgp peer                                   # every configured peer
show bgp peer | limit name <name>               # one peer, full detail
show bgp peer | limit asn <asn>                 # by ip, asn or family too
show bgp peer | limit name <name> | capabilities
show bgp peer | limit name <name> | statistics
show bgp peer | limit name <name> | session-facts
show bgp peer | limit name <name> | history
show bgp                    # router identity and the peer table
show bgp | summary          # router and table figures, compact peer table
show bgp | get peers        # peer rows alone
show bgp | status           # health view
request peer <selector> teardown <code> [message]
request peer <selector> pause
request peer <selector> resume
request peer <selector> flush
request peer <selector> clear soft
request peer <selector> refresh <family>
delete bgp peer <selector>
```

On `show bgp peer`, `| limit` takes the keys `name`, `ip`, `asn` and `family`. Each `limit` must match, and a value that starts with `!` excludes.

The peer selector of an action command takes `*` (all peers), an exact IP, a peer name, an ASN (`as65001`), a prefix, an exclusion (`!edge1`), or a comma-separated list.

**A peer-scoped destructive command takes one peer and refuses anything else.** `request peer <sel> teardown`, `pause`, `resume`, `flush`, `clear soft`, `send bgp <sel> raw`, and `delete bgp peer <sel>` share one resolver, which accepts a name, an address, an ASN, or a prefix. It refuses `*` and an empty selector, because the command needs one specific peer. It refuses every exclusion form (`!edge1`, `!as65001`, `!10.0.0.0/24`), because an exclusion names a set: in a two-peer topology it would resolve to one peer and tear down the other, then start failing the day a third peer is configured. It refuses any selector that matches more than one peer. A selector that resolves to nothing is an error, not a silent success reported as done.

### Route and RIB commands

```text
send bgp <sel> update text <attrs> (nlri | mp <family>) <op> <prefix>
send bgp <sel> update hex <hex>
show rib bgp | limit peer <selector> | received
show rib bgp | limit family <family> | advertised
show rib bgp | received | count
show rib bgp | limit prefix <prefix> | best
show rib bgp | best | reason
show rib bgp | status
show rib <prefix>                         # every protocol's routes for a prefix
clear bgp rib in  <selector>
clear bgp rib out <selector> [family <family>]
request bgp rib inject   <peer> <family> <prefix> [attrs...]
request bgp rib withdraw peer <peer> <family> <prefix>
show rib rpf family <family> address <address>   # reverse-path lookup
```

`request bgp rib inject` takes a peer label, not a live session, so you can prime the Adj-RIB-In without anyone connected.

`show rib` holds the routes of every protocol, and `show rib bgp` is the BGP part of it. On `show rib bgp`, everything after the subject is a pipe operation:

- **Filters:** `| limit <key> <value>`, with the keys `peer`, `asn`, `family`, `origin`, `rpki`, `stale`, `prefix`, `covering`, `exact`, `longer`, `longest-match`, `path` (supports `^` start and `$` end anchors), `regexp`, `community`, `community-list` and `as-path-list`. `| cidr-only` and `| match <text>` filter too.
- **Views:** `received`, `advertised`, `sent-received`, `candidates`, `best`, `reason`, `hidden`, `ecmp`, `adj-rib-in`, `pre-policy`, `status`, `summary`, `totals`
- **Reducers:** `count`, `first`, `last`, `histogram`, `graph`

Put the filters first, then the view: `show rib bgp | limit peer edge1 | received | count`. Passing these as bare arguments is refused, and the refusal prints the pipe form to type instead.

### Commit windows

The commit workflow lets you batch multiple route operations into one named transaction.

```text
request commit start <name>
request commit end <name>
request commit eor <name>
request commit rollback <name>
request commit show <name>
request commit announce <name> peer <selector> text <update text>
request commit withdraw <name> route <prefix>
request commit list
```

### Config editor verbs

```text
deactivate <path>               # Mark a node inactive (kept in file, skipped at apply)
activate <path>                 # Clear inactive flag
insert <path> before <ref>      # Insert into an ordered list
rename <old> <new>              # Rename a keyed list entry
copy <src> <dst>                # Copy a keyed list entry
```

`top <command>` runs one editor command from the root and leaves you where you were: inside `edit bgp peer peer1`, `top show | errors` lists every issue in the whole configuration. It works in the SSH editor, `ze config edit` and the web terminal. See [Editor workflow](editor-workflow#running-one-command-from-the-root).

`deactivate` and `activate` work on containers, list entries, leaves and single values of a leaf list. An inactive node is kept in the config file but skipped at apply time.

In edit mode, `show | compare` diffs the candidate against the committed config and prints **only the parts that differ**, not the whole tree with a few changed lines buried in it, so a large config still shows a small, readable change set before you `commit`.

### Host, diagnostics, RPKI, monitor, daemon

```text
show host                                       # Hardware overview
show host | cpu                                 # One section: cpu, nics, memory, storage, thermal, dmi, kernel, platform
show health                     # Component health registry
show policy list                # BGP filter types and named instances
show policy chain import | limit peer <peer>    # Effective BGP filter chain for a peer
show policy routes              # Policy-based routing rules (PBR)
show policy address-group                       # Address groups filled from a URL, DNS or a country list
show rib static                                 # Static routes with BFD status
show rib                                        # Routes of every protocol
show interface                                  # Every interface (add | extensive for full detail)
show interface | summary                        # One line for each interface
show interface scan             # Discover and classify every OS interface
show interface | limit type <type>            # Only interfaces of that type
show interface | errors                         # Only interfaces with a non-zero error or drop counter
show interface rate | limit name <n>            # Per-interface rate tracking
show interface | limit name <n> | extensive   # Full detail for one interface
show interface | limit name <n> | counters      # Counters for one interface
show network instance                           # Network instances (only default runs today)
show container list                             # Containers Ze runs, on a build that has them
show bmp | sessions                             # BMP receiver sessions
show bmp | peers                                # BMP monitored peers
show bmp | collectors                           # BMP sender collector status
show bmp | rib                                  # BMP monitored routes
show rr | status                                # Route reflector running state
show rr peers                   # Route reflector peer states
show vpn ipsec | status                         # IPsec engine status
show vpn ipsec                                  # Peers with their IKE and Child SAs, byte and packet counters
show vpn ipsec | limit peer <name>              # One IPsec peer
show vpn ipsec dataplane sa                     # Kernel SAD read back
show vpn ipsec dataplane policy # Kernel SPD read back
show vpn ipsec dataplane drift  # Child SAs the kernel does not hold; exits non-zero on drift
show pki certificates           # Loaded certificates with expiry
show bgp rpki                                   # Validation counters and one row for each cache server
show bgp rpki | status                          # Health of the validation state
show bgp rpki | cache                           # Cache sessions
show bgp rpki | roas | limit prefix <prefix>    # ROAs for one prefix
show bgp rpki | summary                         # The counters alone
show bgp rpki | aspas | limit asn <asn>         # ASPA records
request bgp rpki validate <prefix> <origin-asn>
show dns lookup <name>          # DNS resolution
show dns cache list             # Cache entries with TTL
show dns cache list | statistics                # Hit and miss statistics
clear dns cache all                             # Flush the DNS cache
show system diagnostics                         # One bounded snapshot of the live system for triage
show system watchdog            # Liveness watchdog status, probes, hung handlers, stalls
show system reload | status                     # Reload generation fence, last outcome, last-operation-id
show system reload | history                    # The most recent reload transactions
show system trace               # Flight-recorder status and snapshot metadata
request system trace snapshot   # Capture a flight-recorder snapshot now
show system drift               # Read-only dataplane drift check across subsystems
show system bad-packets         # Recent malformed or task-panic wire frames
show firewall trace <table> ...                 # Read-only synthetic packet trace against applied rules
show resolve rir <asn>          # Regional Internet Registry and whois host for an ASN
update resolve rir              # Refresh the RIR delegation table
show system sockets             # TCP/UDP socket state (replaces ss)
show system kernel-log          # Kernel log (replaces dmesg)
show system goroutines          # Goroutine dump
show system file-descriptors    # FD counts and limits
show system profile type cpu                    # CPU pprof profile
show system profile type heap | summary         # Heap profile, top functions
show runtime memory             # Go allocator: alloc, heap, GC (runtime.MemStats)
show system memory              # OS process memory (VmRSS/VmSize) from /proc/self/status
show tcp-check <ip> <port>      # TCP connectivity probe
show traceroute <target>        # ICMP path trace
show capture interface <iface>  # Live packet capture (replaces tcpdump)
show capture raw start protocol bfd             # Start raw BFD wire capture (also dump, stop)
show crashes                    # Panic crash reports
show thanks list                # Open-source credits list (same as ze thanks)
show thanks licence                             # Licence texts (one with | limit name "<work>")
show debug                      # Live debug module state (YANG-dispatched)
show class-of-service           # CoS profiles and assignments
show bgp irr                    # IRR filter status per ASN
show irr                        # Stored IRR datasets, schedule and consumers
show traffic stat               # Aggregated traffic snapshot (top talkers, ports)
show traffic usage              # Per-interface eBPF byte accounting
show traffic feature            # Neutral per-source traffic signals (facts, not verdicts)
show anomaly detect             # Behavioral anomaly incidents (report-only)
show anomaly shape              # Anomaly responder mode and armed sources
show ddos | status                              # DDoS observation status
show ddos | incidents                           # Recent DDoS incident ring (newest first)
show metrics pool               # Per-attribute-pool occupancy and dedup rates
monitor ping <target>           # Continuous ping with live stats (count, size, interval)
monitor traceroute <target>     # mtr-style continuous traceroute
monitor system netlink all      # Kernel route/link/address changes
monitor interface rate          # Live interface rate tracking
monitor traffic stat            # Full-screen live traffic monitor
monitor bgp                     # Live event stream (see Monitoring)
monitor bgp | limit peer <addr> | limit event update | limit direction received
monitor vpn ipsec               # Live IPsec event stream
request reload                  # Re-read the configuration
request shutdown                # Graceful shutdown
request halt                    # Goroutine dump and immediate exit
request peer <sel> refresh <family>   # ROUTE-REFRESH toward one peer (RFC 2918)
show status                     # Daemon status dump
help
ze help command '|' json                        # Machine-readable catalog, from your shell
system command list                             # Every command the running daemon answers
show command help <name>
request plugin restart <name>   # Start a stopped plugin, or restart a running one
```

A compact `monitor bgp` line names the peer as `AS unknown` until its AS is known, as it is before the session negotiates. Monitors narrow with `| limit` and accept row pipes such as `monitor event | limit event state | match up`. When you run a monitor through `ze cli -c` with `| save <path>`, pressing Ctrl+C or sending SIGTERM stops the monitor, writes the collected events to the save file, and exits 0.

`ze thanks` and `ze thanks licence` print open-source credits and licence texts locally without a running daemon, matching `show thanks list` and `show thanks licence`. Name one work with `| limit name "<work>"`.

`request plugin restart <name>` starts a plugin its failure policy or respawn limit left stopped, and stops then starts a running one with the running configuration. A name no configuration started, a restart a plugin asks for itself, a restart during a config transaction and a plugin whose removal is pending are refused. The restart waits at most 3 seconds for the old process to finish its cleanup. Tab completion offers every configured plugin, marked running or not running. See [Plugin development](plugin-development#restarting-a-plugin).

`show host` and `show crashes` are served by the daemon when it is running and fall back to the same in-process detection when it is not, so both work whether or not the daemon is up. That matters most for `show crashes`: you inspect a crash exactly when the process has died. The traffic-visibility verbs (`show traffic stat`, `show traffic usage`, `show traffic feature`), the report-only `show anomaly detect` and `show anomaly shape`, and `show ddos` are all read-only and safe in scripts.

On-demand route origination answers at `send bgp <sel>`: `send bgp <sel> flowspec <match> (community <val> | rate-limit <bytes-per-second> | discard) [tag <k> <v>] [for <dur>]` originates a tracked FlowSpec rule (with siblings `unicast` and `blackhole`), `send bgp <sel> withdraw` removes announcements by tag, id, or all, and `show announcements` lists the active set. A form with no selector is refused; `send bgp *` reaches every peer.

## Pipes

The shell understands a set of network OS pipe operators. They are not Unix pipes. One catalog declares the whole set, and every surface that names an operator reads that catalog. `ze pipe help` prints it.

**Any answer**

| Operator | What it does |
|---|---|
| `\| text`, `\| table`, `\| json [compact]`, `\| ndjson`, `\| yaml`, `\| raw` | Pick the format. A chain takes one. `raw` is the dispatcher's own JSON, the stable form for a script. |
| `\| transpose`, `\| vertical`, `\| wide` | Force one layout of `text` or `table`: items across the top, one block for each item, or columns that never flip. |
| `\| no-more` | Disable paging. |
| `\| save <path>` | Write the answer to a file, where your own process runs the chain. |
| `\| log` | On a monitor, append each update instead of replacing it. |

**Structured answers**

| Operator | What it does |
|---|---|
| `\| status`, `\| summary` | Show the health fields, or a compact overview with totals. |
| `\| get <field[.sub]>` | Take one nested object, list or value and make it the new root. |
| `\| depth <n>`, `\| recursive` | Expand nested data to level `n` (1 to 64), or all of it. |

**Rows**

| Operator | What it does |
|---|---|
| `\| where <field> <op> <value>` | Keep the rows that pass a comparison: `=`, `==`, `!=`, `~` (a case-insensitive regular expression), `>`, `<`, `>=`, `<=`. Numbers and durations compare as such. |
| `\| match <text>`, `\| exclude <text>` | Keep, or drop, the rows holding this text. |
| `\| sort <field> [asc\|desc]` | Sort the rows. |
| `\| count`, `\| first <n>`, `\| last <n>` | Count the rows, or take the first or last of them. |
| `\| select <field>...` | Answer with these fields, in this order. |
| `\| hide <field>...` | Drop these fields and keep the rest. |
| `\| fill [alpha] [reverse]` | Bring the remaining columns back, in the command's own order, or by field name with `alpha`. |
| `\| resolve`, `\| origin` | Add reverse DNS, or the ASN and network, to IP addresses. Refused when the command declares no address field. |

```text
show bgp peer | where uptime > 1h | sort uptime desc
show bgp peer | select state name | json
show bgp peer | exclude idle | count
show host | get cpu
```

A row operator is refused by name when the answer holds no rows. Chains compose, and they run a record at a time where they can, so an operator sees the answer as it arrives. `log` is a pipe operator, not a global flag.

`| json` is the one that matters most when you want fields, and it feeds `jq` directly. It unwraps an answer that is a single named list, so a script that must see the exact envelope uses `| raw`. Pipes compose: `monitor traceroute <target> | log | origin` adds one line per round with ASN annotations.

`| select` and `| fill` are independent. `| select` names the fields that lead; `| fill` decides whether the columns it did not name come back, and how they are ordered. `show bgp peer | select state | fill` shows state first, then every other column in the command's own order; `| fill alpha` sorts the rest by field name instead, and `| fill alpha reverse` turns that order around. `| select` and `| hide` reach `| json`, `| ndjson`, and `| yaml` too, because which fields to answer with is a question you asked out loud; `| fill` does not, because JSON key order carries no meaning for a program.

A wide answer adapts to the terminal: `text` and `table` switch to a transposed or stacked layout instead of wrapping. Add `| wide` to keep one row for each line.

`| save <path>` works only where your own process runs the chain: an interactive session, the monitors, and `ze pipe`. It is refused by name over `ze cli -c`, an SSH exec channel, and the web, because the daemon expands the chain there on the caller's behalf and would write to its own filesystem with its own privileges. A shell redirect already does the job on those surfaces.

Pipe chains work identically on every command surface: interactive SSH, web CLI, `ze cli`, `ze cli -c`, REST `execute`, gRPC `Execute` and `Stream`, MCP `ze_execute`, and plugin `dispatch-command`, including format operators such as `| table` and per-event filtering on REST and gRPC streams. REST, gRPC, and MCP also accept an optional structured ordered `pipe` list (`[{"name": "received"}, {"name": "count"}]`, with optional `"args": [...]` per element), so programmatic callers do not need to escape shell characters.

**Quoting inside pipes.** Wrap values that hold spaces or literal `|` characters in double quotes so they remain one argument: `| match "error|warn"` or `| match "link down"`. Inside double quotes, `\"` encodes a literal quote and `\\` encodes a literal backslash. An unclosed double quote is refused before execution, reporting the column where the quote opened.

An argument outside its accepted values is refused on every surface with the accepted values, a closest match, and a `fix:` line restating the whole command. See [REST API](rest-api#refused-commands) and [Editor workflow](editor-workflow#refused-values).

### Pipe aliases

An alias is a name typed after `|` that stands for a fixed operator chain. It takes no argument, and it is resolved once, at registration. You type an alias exactly like an operator: `show host | cpu` expands to `show host | get cpu`. `nics`, `memory`, `storage`, `thermal`, `dmi`, `kernel` and `platform` work the same way on `show host`.

A command can also answer a view itself. `show bgp | summary` gives the router and table aggregates with a compact session table, and `show bgp rpki | summary` gives the validation counters without the cache rows.

A plugin can declare both pipe aliases and custom pipe operations for its own commands.

### What a command supports

`show command help <command>` and `ze help command [<filter>] '|' json` publish a unified `pipe-operations` list for each command. Every entry names its `source` (`generic`, `override`, `command`, or `alias`), its `argument`, its `available` status, its `description`, and any registered `keys` for `| limit <key> <value>`, matching what Tab completion offers. Help also shows ready-made `examples` for the commands that declare them. The quotes around the pipe keep your shell from taking it.

Help comes in two fields. `short-help` carries the one-line summary that listings render. `description` carries the fuller explanation when the command declares one. Neither field is derived from the other.

Built-in commands and plugins (compiled-in or external over Stage 1) can also declare their operational failure modes, each carrying `message` (what the operator sees), an optional `why` explanation, and `fix` (the exact corrective command or action). Every help surface derives them from that single declaration: `show command help <command>` emits a `failures` list for the exact command path (without inheriting parent failures), `ze <verb> ... --help` renders a `Failures:` section, and `ze help command '|' json`, `ze help command --verbose`, and the generated command catalog publish the same entries.

```bash
ze help command 'show bgp' '|' json
```

`ze pipe help --json` is the machine-readable statement of the whole operator language: every entry's class, the answer shapes it applies to, and whether it takes an argument.

### The pipe layer replaced the rendering flags

The commands below lost their `--json` flag. The pipe layer is the replacement, so write `ze show config dump '|' json`. No compatibility spelling stayed behind, so the flag now fails.

`config dump`, `config show`, `config validate`, `config diff`, `config fix`, `config completion`, `config history`, `schema list`, `schema handlers`, `schema methods`, `schema events`, `yang tree`, `yang completion`, `tacacs show`, and `interface scan`, which also lost `--yaml`. `config migrate` keeps its `format set` / `format hierarchical` keyword, which is grammar rather than a rendering flag.

The config, schema, yang and data commands answer with structured data, so every operator in the table above applies to them.

### Default output format

The display format pipes (`| text`, `| table`, `| json`, `| yaml`, `| ndjson`) override the default for one command. You can change the default itself. The config sets it once for all sessions:

```text
environment {
    cli {
        format {
            default text;        # text (default), table, json, yaml, or ndjson
        }
    }
}
```

A session override is `set cli format <value>` in operational mode; `set cli format` with no argument prints the current format. An explicit display pipe on a command always wins over the configured or session default, so `show bgp peer | json` is JSON regardless of the default.

### Command-owned filters and keyed narrowing

Some pipe segments are owned by the command rather than the shell. Operational display commands narrow server-side through one keyed pipe operator, `| limit <key> <value>`, rather than embedding item selectors in the command path. Pressing Tab after `| limit ` autocompletes each command's registered YANG key names across CLI, SSH, and web, and `show command help` and `ze help command '|' json` publish the same keys.

- `show bgp peer` returns every configured peer in full. Narrow it with `| limit name`, `ip`, `asn` or `family`, then pick `| capabilities`, `| statistics`, `| session-facts` or `| history`.
- `show rib bgp | limit peer <selector> | received` runs in the daemon, which streams only the matching rows instead of filtering a full response after the fact.
- Single-item display commands across interfaces, BFD, L2TP, PPPoE, subscriber, PKI, IPsec, firewall, DNS cache, config, data, env, metrics, skills, VRRP, and fleet narrow with `| limit <key> <value>` (and `| extensive` on `show interface` and `show subscriber`).
- State-changing action commands (`request`, `create`, `delete`, `update`, `clear`, `send`) keep mandatory positional selectors in the command path so the target is explicit before the pipe.

Put command-owned segments before the generic ones: `show rib bgp | table | limit peer 10.0.0.1` is refused with the reordered line. In interactive mode the whole pipe chain is validated up front against what the command declares, so an unsupported or misspelled filter or key is rejected before the command runs rather than after it has already produced output.

## Interactive features

In `ze cli`, tab completion works on every position: command verbs, peer names, address families, log levels. Plugin-provided commands are included too: the interactive completer asks the running daemon for the live plugin command set per request, so a command a plugin registers appears in tab-completion, not just when typed blind. (Offline shell completion from `ze completion bash|zsh|fish|nushell` stays YANG-only, since it runs without a daemon.) Tab and `?` reveal a command's two help texts: the summary of the selected candidate on the message line, then its long explanation in a box above the prompt. `?` explains the candidate before you take it, and on a config key in configuration mode it shows that key's whole YANG description. Inside a double-quoted value `?` types a literal `?`, so quote a value that carries one, such as a URL with a query string: `description "https://example.net/a?b=1"`. Ctrl-C cancels a running command or clears the line, and Ctrl-D acts as `exit`. The prompt reflects your current edit context (`ze[bgp peer upstream]#`).

History is kept per user and per mode. With a store, each session saves it in the background; a slow history write does not stop input, timers or delivered command results. Graceful exit waits for queued history writes before releasing storage, so a blocked disk can delay exit. Abrupt process death can lose queued history. History remains best-effort; draft and configuration-commit durability barriers are separate.

Operational command arguments are YANG-typed. The schema that drives completion also declares the type, range, and pattern of each argument, so the same validation that catches a bad value in the config editor catches a bad value typed at an operational command. A port outside `1-65535`, is rejected against the schema before the command is dispatched.

### Show convention

Read-only queries stop at their subject and narrow through pipes: `show bgp peer | limit name <name>`, `show bgp peer | limit family ipv4/unicast`, `show interface | limit name <n> | extensive`, `show bgp`. Retired display spellings that put selectors or `detail`/`list` tokens inside the path are refused, and the refusal prints the pipe form.

## Session transcript

Ze can record a local transcript of `ze cli`, `ze cli -c`, and `ze config edit` sessions, capturing both the commands you type and their output. For `ze cli -c`, recording also covers local commands that need no SSH credentials or running daemon. Transcripts are written to `$XDG_DATA_HOME/ze/transcripts/`, which is useful for recovering what you did after a disconnect. Writes are best-effort and never block the CLI: if the transcript cannot be written, the session continues normally.

Enable it in config or via the environment:

```text
environment {
    cli {
        transcript enabled;
    }
}
```

The equivalent environment variable is `ze.cli.transcript`.

## Signals

`ze signal` is the SSH-based control surface for the daemon process itself, separate from the in-shell commands above.

| Command | Effect |
|---|---|
| `ze signal reload` | Reload the on-disk config. |
| `ze signal stop` | Graceful shutdown without the GR marker. |
| `ze signal restart` | Graceful restart with the GR marker. |
| `ze signal reboot` | Graceful shutdown, then an OS reboot. Needs root on Linux. |
| `ze signal status` | Dump daemon status. |
| `ze signal quit` | Goroutine dump and exit. |

`ze signal reload`, `ze signal status`, and `ze signal quit` send the verb-first daemon commands `request reload`, `show status`, and `request halt`. `ze signal stop`, `ze signal restart`, and `ze signal reboot` send the bare words `stop`, `restart`, and `reboot`, which the SSH exec middleware answers before the dispatcher.

The same actions are available as Unix signals: `SIGHUP` reloads, `SIGTERM` and `SIGINT` shut down gracefully, `SIGUSR1` triggers a status callback logged at Warn level via the structured logger, `SIGQUIT` dumps goroutines (mapped to `ze signal quit`).

## See also

- [CLI tour](cli-tour) for the five-minute version.
- [Show commands](show-commands) for the operator's day-2 quick reference.
- [Command reference](command-reference) for the long list.
- [Web UI](web-ui) for the same operations through a browser.

> Adapted from [main/docs/guide/cli.md](https://github.com/ze-software/ze/blob/main/docs/guide/cli.md), [main/docs/features/api-commands.md](https://github.com/ze-software/ze/blob/main/docs/features/api-commands.md), [main/docs/features/formatting.md](https://github.com/ze-software/ze/blob/main/docs/features/formatting.md), [main/docs/guide/operations.md](https://github.com/ze-software/ze/blob/main/docs/guide/operations.md), [main/docs/guide/command-reference.md](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md), and [main/docs/architecture/cli/color-system.md](https://github.com/ze-software/ze/blob/main/docs/architecture/cli/color-system.md).
