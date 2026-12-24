> **Pre-Alpha.** This page describes behavior that may change.

Ze commands fall into two categories. **Shell commands** run locally from the terminal. **Runtime commands** are sent to the running daemon over SSH. A few `ze show` subcommands run locally without touching the daemon (`version`, `bgp decode`, `bgp encode`, `env`, `schema`, `yang`, `data` (list, registered), `config` (dump, history, list), `completion`); the rest go through the SSH server built into the daemon. A local answer runs through the same pipe layer a daemon answer does, so `ze show env list '|' json` and `ze show schema list '|' count` work with no daemon running.

This page is the wiki view of the command set. The canonical, full reference (every command, every flag, every exit code) is the in-tree [command reference](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md). When this page and that one disagree, the in-tree page wins.

## Conventions

**Quote the pipe in a shell.** Ze's pipe operators are part of the Ze command. An unquoted `|` at a shell prompt belongs to the shell, which looks for a program of that name. Quote the character, or quote the whole command:

```bash
ze show bgp '|' summary
ze cli -c "show bgp | summary"
```

Inside `ze cli`, type the pipe as it is. The answer is `text` by default, so a script asks for `'|' json`.

Every command that takes a **filename argument** accepts `-` as an alias for **stdin** when reading and **stdout** when writing, so configs and data stream through pipes without temp files:

```bash
generate | ze config show -                 # read a config from stdin
ssh host cat rib.mrt | ze analyze show -     # analyse an MRT streamed in
ze config show - | ze config set - bgp session asn local 65001 | ze config validate -
ze config migrate -o - router.conf           # write the set form to stdout
```

stdin can be consumed once: a second `-` in a single command fails with a clear error rather than reading empty. A file literally named `-` is addressed as `./-`. Interactive or history-dependent editor commands (`ze config edit`, `ze config rollback`, `ze config history`) reject `-`, because they need a TTY or on-disk revision history a pipe does not have.

## ze

Start the daemon or dispatch to a subcommand.

```bash
ze                         # No args in a terminal: interactive hierarchical TUI command launcher
ze start                   # Start from the database
ze start <config-file>     # Start the daemon with a config file
ze -                       # Start the daemon with a config read from stdin
```

With no arguments in an interactive terminal, `ze` opens a filterable command menu grouped by section (Up/Down navigate, Enter select or descend, Left/Backspace go back, Esc clears the filter then quits). Piped or non-interactive invocation prints static help and exits non-zero.

Position 1 takes a command, not a path. A bare `ze <config-file>` is rejected: a config file named after a command (`bgp`, `signal`) would have been dispatched as that command and never loaded, so the free-form path moved behind the `start` keyword. `-` stays as a position-1 sentinel because it cannot collide with a command name.

| Flag | Purpose |
|---|---|
| `-d`, `--debug` | Enable debug logging (`ze.log=debug`). |
| `-f <file>` | Start from an explicit config file. |
| `--plugin <name>` | Load a plugin before starting (repeatable). |
| `--pprof <addr:port>` | Start a pprof HTTP server. |
| `-V`, `--version` | Show the version. Same as `ze show version`. |
| `--chaos-seed <N>` | Chaos PRNG seed (`0` off, `-1` time-based). |
| `--chaos-rate <0-1>` | Chaos fault probability per operation. |
| `--server <host:port>` | Override the hub address for managed mode. |
| `--name <name>` | Override the client name for managed mode. |
| `--token <token>` | Override the auth token for managed mode. |
| `--connect-timeout <duration>` | Time allowed for dial, TLS handshake, and first-start authentication to the hub in managed mode. Default `5s`. Configuration fetches use a separate 30-second bound. |
| `--no-color` / `--color` | Disable or force coloured output. |

## ze start

Start the daemon. With no path it starts from the blob database, which requires `ze init` to have run. With a path it starts from that config file, falling back to filesystem storage when the path is not a blob key.

```bash
ze start                            # From the database
ze start /etc/ze/router.conf        # From a config file
ze start --cli                      # Start and attach an interactive CLI
ze start --web 3443                 # Start with the web UI on port 3443
ze start --web 3443 --insecure-web  # Web UI without auth, bound to localhost
ze start --web-only --web 3443      # Web UI only, no daemon (config editing)
```

| Flag | Purpose |
|---|---|
| `--cli` | Attach an interactive CLI after startup. |
| `--web <port>` | Enable the web UI on the given port. |
| `--web-only` | Web UI only, no daemon. Cannot be combined with a config path. |
| `--insecure-web` | Disable web auth. Binds to localhost only. |
| `--mcp <port>` | Start the MCP server on `127.0.0.1:<port>`. It needs a credential, or Ze does not open it. |
| `--mcp-token <token>` | Bearer token for MCP authentication. It is visible in the process arguments; `ZE_MCP_SECRET` or the config keeps it out of them. |

Global flags such as `-d` go before the keyword: `ze -d start router.conf`.

## ze config

Configuration management. Editing, validation, formatting, history, migration, dependency analysis.

```bash
ze config edit [file]
ze config import <file>...
ze config rename <old> <new>
ze config list
ze config cat <key>

ze config validate <file>
ze config dump <file>
ze config dump --strip-private <file>   # Same, with every secret masked
ze config diff <f1> <f2>
ze config diff <N> <file>          # Diff against rollback revision N
ze config fmt <file>
ze config history <file>
ze config rollback <N> <file>
ze config graph <file>             # Config dependency analysis

ze config set [options] <file> <path...> <value>
ze config activate [options] <file> <path...>
ze config deactivate [options] <file> <path...>

ze config migrate <file>                        # Rewrite in the set form
ze config migrate format hierarchical <file>    # Rewrite as nested blocks

ze config edit --backup <artifact> [name]              # Edit a config inside a backup, no daemon
ze config show --backup <artifact> <name> [path...]    # Read a config inside a backup
ze config diff --backup <artifact> <N> <name>          # Diff inside a backup
ze config set --backup <artifact> <name> <path> <value>
ze config list --backup <artifact>                     # List the configs inside a backup
```

`ze config migrate` converts a current config between the set form and the hierarchical form; it does not rewrite an older pre-release syntax. An ExaBGP config goes through `ze exabgp migrate` instead (see [ze exabgp](#ze-exabgp)). `--backup` points `edit`, `show`, `diff`, `set` and `list` at a backup artifact. See [Backup and restore](backup-and-restore).

`ze config validate` exits 0 for valid, 1 for invalid, 2 for file not found. `-q` prints nothing (exit code only). `-v` adds a summary of a valid config, with one line per BGP peer as the daemon builds it. `ze config fmt --check` exits 1 if reformatting is needed and is the right thing for CI.

`ze config set`, `ze config activate`, and `ze config deactivate` edit a stored config without contacting the daemon. Pass `--reload` when you also want a running daemon told to re-read it:

```bash
ze config set router.conf bgp session asn local 65001            # Edit only
ze config set --reload router.conf bgp session asn local 65001   # Edit and reload
```

Options go before the positional arguments, so `--reload` follows the verb, not the value.

There is no `--no-reload`: it is rejected as an unknown flag (exit 2). `ze config edit` reloads when a daemon is reachable.

`ze config dump`, `ze config history`, and `ze config list` answer with structured data and run through the pipe layer, so `ze config dump router.conf '|' json` and `ze config history router.conf '|' count` work with no daemon. `ze config cat`, `ze config fmt`, and `ze config diff` do not: their answer is the configuration text itself, or a diff, not a set of rows a pipe operator can act on.

`ze config diff` compares every part of two configurations: `bgp` as resolved values after inheritance, every other root as written, and the order of every `ordered-by user` list. Changed secrets appear masked as `/* SECRET-DATA */` on both sides.

To inspect registered bus defaults and auto-inserted filters beside written configuration, pipe `show config running`, `show config source file <path>`, or `show config dump <path>` through `| implied`.

To inspect or transform configuration bytes on another host without naming a daemon-host file, use `show config supplied <op> content <base64>` (`dump`, `validation`, `fmt`, `graph`, `migrate`, `fix-plan`, `source`, `diff`, `set`, `activate`, `deactivate`, `replace`). Caller-owned backup artifacts use `show config artifact ...` and `request config artifact ...` with private transfer tokens for inspection, editing, key operations, import, and restore.

## ze signal

Send commands to the running daemon over SSH.

| Command | Effect |
|---|---|
| `ze signal reload` | Reload the configuration. |
| `ze signal stop` | Graceful shutdown: the stop drain, then a Cease. No GR marker. |
| `ze signal restart` | Graceful restart in place. Writes the GR marker and drops the BGP sessions silently. |
| `ze signal reboot` | The same silent drop and GR marker, then an OS reboot. Needs root on Linux. |
| `ze signal status` | Dump daemon status. |
| `ze signal quit` | Goroutine dump to stderr, then graceful shutdown. |

`--host`, `--port` and `--user` go before or after the command. Any other extra word is refused, and nothing is sent.

Exit codes: `0` ok, `1` the command line was refused, `2` no SSH credentials (run `ze init`), `4` the command failed, including no daemon listening.

Each subcommand runs a daemon command: `request reload`, `request shutdown`, `request restart`, `request reboot`, `show status` and `request halt`. The `daemon reload`, `daemon status` and `daemon quit` spellings do not exist; the dispatcher answers `unknown command` for each. The SSH server also takes the bare words `stop`, `restart` and `reboot`, and runs the matching `request` command with the same authorization.

The Unix signals do the same: `SIGHUP` reloads, `SIGTERM` and `SIGINT` shut down gracefully, `SIGUSR1` dumps status to stderr.

## ze status

```bash
ze status
```

Exits 0 if the daemon is running, 1 if it is not or the command line was refused, and 2 if the stored daemon address could not be read (pass `--host` and `--port`). Suitable for systemd watchdog and load-balancer TCP probes.

## ze cli and ze show

```bash
ze cli                          # Interactive shell
ze cli -c "show bgp peer"       # One-shot command, exits after
ze show bgp peer                # Read-only query, safe in scripts
```

The interactive shell lives in [Interfaces: CLI](cli). The day-2 operator quick reference for `ze show` lives in [Operation: show commands](show-commands).

## Runtime commands (inside the shell)

Inside `ze cli` or after `ze cli -c "..."`, the command grammar is the same. Every command is verb-first: it starts with one of thirteen canonical verbs, and the words after the verb are the YANG path.

| Role | Verbs |
|---|---|
| Read | `show`, `monitor`, `resolve` |
| Config-tree mutation | `set`, `delete` |
| Runtime action | `clear`, `request`, `send`, `commit`, `update`, `cache`, `create`, `debug` |

`send` puts bytes the operator supplies on the wire toward a destination the operator names, so it is not a `request`. `commit` and `cache` are declared verbs that no command uses at the root: route-update windows live under `request commit`, and the config editor's `commit` is an editor command (below).

A few roots outside the thirteen also carry commands: `help`, `doctor`, `thanks`, `system` (such as `system command list`) and `plugin`, the words of the plugin protocol. The ExaBGP bridge translates the ExaBGP `announce`, `withdraw` and `peer` lines into `send bgp <selector> <form>`, so those words are not roots.

In the config editor, `commit` always takes a subcommand: `commit now`, `commit now force`, `commit confirmed <seconds> [force]`, `commit accept`, `commit abort`, `commit verify`. A bare `commit`, a bare `force` or an unknown word is refused with the list, so a typo never applies a configuration. See [Interfaces: CLI](cli).

Everything else is in the command tree under a verb. The old bare forms (`bgp summary`, `daemon reload`, `rpki status`, `cache list`, `route-refresh`, and the rest) are not, and the dispatcher answers `unknown command` for each. The most-used groups:

| Group | Command examples |
|---|---|
| Peers | `show bgp` (router and RIB figures, and the peer rows), `show bgp \| summary` (a header and one compact row per peer), `show bgp \| status`, `show bgp peer`, `show bgp peer \| limit name\|ip\|asn\|family <value>`, `show bgp peer \| limit name <name> \| capabilities` (or `\| statistics`, `\| history`, `\| session-facts`), `create bgp peer <address> asn <asn> [...]`, `request peer <sel> teardown <code> [message]`, `request peer <sel> notify <code> <subcode> [hex <octets>\|<text>]`, `request peer <sel> enable`, `request peer <sel> pause`, `request peer <sel> resume`, `request peer <sel> flush`, `request peer <sel> clear soft`, `request peer <sel> refresh <family>`, `request peer <sel> borr <family>`, `request peer <sel> eorr <family>`, `request peer <sel> disable [<message>]`, `request bgp reset all`, `request bgp reset external <afi> <safi>`, `request bgp reset peer-group hard <group> <afi> <safi>`, `request bgp reset peer-group soft in\|out\|both <group> <afi> <safi>`, `send bgp <sel> raw <hex\|b64> <data> [type <type>]`, `delete bgp peer <sel>`, `update bgp peer <sel> prefix`, `update bgp config` (write the running peer set to the config file), `show bgp update-delay`, `show bgp reject-asn [\| limit name <name>]`, `show bgp reject-asn known transit-free` |
| Interfaces | `show interface`, `show interface \| summary`, `show interface \| errors`, `show interface \| counters`, `show interface \| limit type <type>`, `show interface \| limit name <name> \| extensive`, `show interface \| limit name <name> \| counters`, `show interface delegated-prefix`, `show interface scan`, `show interface rate [\| limit name <name>]`, `clear interface counters all`, `clear interface name <name> counters`, `create interface dummy\|bridge name <name>`, `delete interface name <name>` |
| Connectivity tests | `resolve ping <target> [source <addr>] [count <N>] [size <bytes>]`, `resolve traceroute <target> [source <addr>] [max-hops <N>] [probes <N>]`. Both also take `do-not-fragment honor-cache\|bypass-cache`. |
| Routes | `send bgp <sel> update text <attrs> nlri <family> <op> <prefix>`, `send bgp <sel> update hex <hex>`, `send bgp <sel> update b64 <b64>`, `show rib` (every path offered: selected, standing by or hidden), `show rib <address-or-prefix>`, `show rib \| best`, `show rib \| hidden`, `show rib \| ecmp`, `show rib \| limit protocol\|family\|prefix\|exact\|covering\|longer\|next-hop\|table <value>`, `show rib nexthop`, `show rib bgp [\| limit peer\|asn\|family\|prefix\|exact\|covering\|path\|regexp\|community\|community-list\|as-path-list\|origin\|rpki <value>] [\| received \| advertised \| sent-received \| candidates \| best \| cidr-only \| reason \| totals \| histogram \| graph \| status \| summary]`, `show rib bgp \| adj-rib-in`, `show rib bgp \| adj-rib-in \| status`, `show rib bgp \| pre-policy`, `show route [\| limit prefix <prefix>]`, `show route lookup <ip>`, `clear bgp rib in <selector>`, `clear bgp rib out <selector> [family <afi/safi>]`, `clear bgp rib advertised <selector> [family <afi/safi>]`, `request bgp rib inject <peer> <family> <prefix> [attrs...]`, `request bgp rib withdraw peer <peer> <family> <prefix>` |
| FIB | `show fib kernel`, `show fib p4`, `show fib dummy`, `show fib dummy \| counters`, `show fib vpp` (VPP is not supported in the first release) |
| Cache | `show cache`, `request cache retain <id>`, `request cache release <id>`, `request cache expire <id>`, `send bgp <sel> cached <id>` |
| Commit windows | `request commit start <name>`, `request commit end <name>`, `request commit eor <name>`, `request commit rollback <name>`, `request commit show <name>`, `request commit announce <name> peer <sel> text <update text>`, `request commit withdraw <name> route <prefix>`, `request commit list` |
| RPKI | `show bgp rpki`, `show bgp rpki \| summary`, `show bgp rpki \| status`, `show bgp rpki \| cache`, `show bgp rpki \| limit prefix <prefix> \| roas`, `show bgp rpki \| limit asn <asn> \| aspas`, `request bgp rpki validate <prefix> <origin-asn>` |
| Metrics | `show metrics values`, `show metrics list`, `show metrics \| limit name <name>`, `show metrics pool` |
| Events | `request subscribe event <type> [namespace <namespace>] [peer <sel>] [direction received\|sent\|both]` (the namespace is required unless a peer is given), `request unsubscribe event <type> [...]`, `show event recent [\| limit namespace\|operation <value>]`, `show event list`, `show event namespaces`, `show event delivery` |
| Monitor | `monitor bgp`, `monitor bgp \| limit peer <addr> \| limit event <type> \| limit direction <dir>`, `monitor event` |
| System | `show status`, `show system diagnostics`, `show system trace [\| limit id <id>]`, `request system trace snapshot`, `show system watchdog`, `show system reload \| status`, `show system reload \| history`, `show system drift [\| limit subsystem <name>]`, `show system bad-packets [\| limit protocol <name>] [\| first <N>]`, `show system conntrack`, `show system update`, `show system sockets`, `show system kernel-log [\| limit level <level>] [\| first <N>]`, `show system dns`, `show system goroutines [\| limit mode blocked] [\| limit plugin <name>]`, `show system file-descriptors`, `set system file-descriptors <n\|max>`, `show system profile cpu\|heap\|goroutine\|allocs\|mutex\|block [\| limit plugin <name>] [\| summary]`, `show system subsystem list`, `request system storage grow` (extend an appliance's persistent storage to the end of its disk), `show runtime memory [\| limit plugin <name>]` (Go allocator), `show system memory [\| limit plugin <name>]` (OS process), `show health`, `show crashes [\| latest]`, `show debug`, `show plugin list`, `show plugin declarations [config <path>]`, `show log levels`, `show log recent [\| limit level\|component\|plugin\|operation <value>] [\| first <N>]`, `request log level <subsystem> <level>`, `show thanks list`, `show thanks licence [\| limit name <work>]` |
| Data store | `request data backup path <absolute-file> [spare <n>] [force]`, `request data restore path <absolute-file> config [name <name>] [client <name>]`, `request data restore path <absolute-file> full`. See [Backup and restore](backup-and-restore). |
| Class of Service | `show class-of-service`, `request class-of-service cleanup` |
| Traffic and Flow | `show traffic control [\| limit name <interface>]`, `show traffic usage [\| limit name <interface>]`, `show flow export [\| limit name <collector>]`, `show flow recent [\| limit dst <prefix>]` |
| AAA | `show aaa accounting`, `show audit [\| limit action\|actor\|surface\|since\|until\|operation <value>]` |
| IRR Filters | `show bgp irr`, `show bgp irr \| prefixes \| limit peer <peer>`, `show bgp irr check <peer> <prefix>` |
| IRR data | `show irr`, `update irr all`, `update irr asn <asn>`, `update irr as-set <as-set>`, `clear irr asn <asn>`, `clear irr as-set <as-set>` (the `irr` plugin, for BGP and the firewall alike; AS-SET names complete on Tab) |
| Diagnostics | `show tcp-check <ip> <port>`, `show traceroute <target>`, `show capture interface <iface>`, `show capture raw action start\|dump\|stop protocol bfd [format pcap\|json]`, `show firewall trace table <name> ...`, `show host`, `show host trend`, `show dns lookup <name>`, `show mtu [host <address>] [exhaustive] [\| recursive]`, `show resolve rir <asn>`, `update resolve rir` |
| Live monitoring | `monitor ping <target>`, `monitor traceroute <target>`, `monitor system netlink`, `monitor interface rate [\| limit name <name>]` |
| IPsec | `show vpn ipsec` (IKE and Child SAs), `show vpn ipsec \| status`, `show vpn ipsec \| limit peer <name>`, `show vpn ipsec dataplane sa [\| limit spi <spi>]`, `show vpn ipsec dataplane policy`, `show vpn ipsec dataplane drift`, `clear vpn ipsec sa all`, `clear vpn ipsec sa peer <name>`, `monitor vpn ipsec` |
| PKI | `show pki certificates`, `show pki certificate \| limit name <name>`, `show pki certificate pem \| limit name <name>`, `show pki certificate bundle pem confirm \| limit name <name>`, `show pki certificate fingerprint \| limit name <name>`, `show pki local-ca pem` |
| MPLS | `show mpls forwarding [\| first <N>]`, `show ldp neighbor`, `show ldp binding` |
| L2TP | `show l2tp`, `show l2tp \| statistics`, `show l2tp tunnel`, `show l2tp session [\| limit id <sid>]`, `clear l2tp session id <sid> [tunnel-id <tid>] [listener <name-or-endpoint>] [expected-id <birth>]`, `clear l2tp session user <name>`, `clear l2tp session address <ipv4>` |
| DNS cache | `show dns cache list`, `show dns cache list \| statistics`, `show dns cache record \| limit name <name>`, `clear dns cache all\|stats\|record <name> [type <type>]` |
| LAN DNS resolver | `show dns resolver`, `clear dns resolver cache all` |
| Lookup caches | `clear peeringdb cache all`, `clear peeringdb cache asn <asn>`, `clear irr cache all`, `clear irr cache as-set <name>`, `clear cymru cache all`, `clear cymru cache address <ip>` |
| Firmware | `update system firmware {check,download,apply,restart,rollback}` |
| Config archive | `request config archive <name>` (write one copy of the running config to the location of that `system archive` block) |
| Announcements | `send bgp <sel> unicast <prefix> [next-hop <addr>] [community <val>] [tag <k> <v>] [for <dur>]`, `send bgp <sel> blackhole <prefix> [tag <k> <v>] [for <dur>]`, `send bgp <sel> flowspec <components...> (community <val> \| rate-limit <bytes-per-second> \| discard) [tag <k> <v>] [for <dur>]`, `send bgp <sel> withdraw tag <k> [value <v>]`, `send bgp <sel> withdraw id <id>`, `send bgp <sel> withdraw all`, `show announcements` |
| Static routes | `show rib static`, `show rib static \| skipped` (the routes Ze could not program, with the reason) |
| Healthcheck and watchdog | `show bgp healthcheck [\| limit name <name>]`, `clear bgp healthcheck <name>`, `request bgp watchdog announce <name>`, `request bgp watchdog withdraw <name>` (the ExaBGP wrapper also uses `request bgp watchdog give` and `forget`) |
| BFD | `show bfd`, `show bfd \| limit address <peer>`, `show bfd profile [\| limit name <name>]` |
| VRRP | `show vrrp`, `show vrrp \| limit name <iface>`, `show vrrp \| statistics`, `clear vrrp statistics all` |
| AS112 | `show as112`, `request as112 healthcheck [target <ip>]` |
| Policy | `show policy list`, `show policy chain [import\|export] \| limit peer <sel>`, `show policy test import\|export [route-kind learned\|local] [filter <name>] update <HEX> \| limit peer <sel>`, `show policy routes` |
| Network instances and rules | `show network instance [\| limit name\|table <value>]`, `show routing rule [\| limit name\|family <value>]` (standalone fwmark rules) |
| OSPF | `show ospf`, `show ospf neighbor`, `show ospf interface`, `show ospf database [\| limit type router\|network\|summary\|asbr-summary\|external\|nssa-external]`, `show rib ospf` (the routes), `show rib ospf \| fast-reroute`, `show ospf spf`, `show ospf border-routers`, `show ospf ipv6 {neighbor,interface,database,spf,graceful-restart,segment-routing} [\| limit address-family <af>]` (OSPFv3, one row set per running address family), `show ospf ipv6 instance`, `clear ospf process all`, `clear ospf neighbor all`, `clear ospf counters` |
| IS-IS | `show isis neighbor`, `show isis database [\| recursive]` (every row carries `own`, true for an LSP this node originated), `show rib isis` (the routes), `show isis interface`, `show isis hostname`, `show isis spf-log`, `clear isis adjacency all`, `clear isis counters` |
| RSVP-TE | `show rsvp-te lsp`, `show rsvp-te tunnel`, `show rsvp-te interface`, `show rsvp-te fast-reroute` |
| Firewall | `show firewall ruleset [\| limit name <table>]`, `show firewall group [\| limit name <name>]` |
| Policy address groups | `show policy address-group [\| limit name <name>]`, `update policy address-group <name>`, `clear policy address-group <name>` (address lists from DNS or a URL, for the firewall) |
| Firewall IRR | `show firewall irr`, `show firewall irr prefix \| limit name <asn-or-as-set>` (fetching is `update irr`, above) |
| BMP | `show bmp`, `show bmp \| sessions`, `show bmp \| peers`, `show bmp \| collectors`, `show rib bmp` |
| Route reflection | `show rr`, `show rr \| status`, `show rr peers`, `show bgp rs [\| limit peer <peer>]` |
| RPF | `show rib rpf family <family> address <source-addr>` (reverse-path forwarding LPM lookup on sharded Loc-RIB; CIDR families only) |
| Fleet (Experimental / post-release) | `show fleet \| status`, `request fleet disable`, `request fleet enable`, `show fleet devices [\| limit label <k>=<v>]`, `show fleet device [inventory\|health] \| limit name <name>`, `show fleet health`, `show fleet divergence list`, `show fleet divergence \| limit name <client>`, `update fleet divergence name <client> adopt version <hash>`, `request fleet divergence name <client> revert version <hash> hub-version <hash>`, `show fleet sample latest\|series\|storage`, `show fleet alarm [\| first <N>]`, `show fleet alarm history \| limit name <name> [\| first <N>]`, `show fleet audit` |
| Containers | `show container list [\| limit name <name> \| extensive]`, `show container log [lines <N>] \| limit name <name>`, `monitor container log \| limit name <name>`, `request container restart name <name>`, `request container shell name <name> [command "<cmd>"]`, `create container image reference <ref>`, `show container image list`, `update container image name <name>`, `update container image rollback name <name>`, `delete container image digest <digest>`, `show container volume list`, `delete container volume name <volume> instance <name>`, `show container network list`. See [Containers](containers) and [Container shell](container-shell). |
| Daemon | `request reload`, `request restart`, `request shutdown`, `request halt`, `request quiesce`, `request reboot`, `show status`, `show uptime`, `show version`, `help`, `show command catalog [filter <text>]`, `show command help <path>` |

One word typed after a command that has a default selector is that selector: `show bgp peer edge1` runs as `show bgp peer | limit name edge1`, and `show rib bgp` as `show rib | limit protocol bgp`. A view name typed alone runs as that view, so `show bgp summary` is `show bgp | summary`. For the peers of one address family, use `show bgp peer | limit family ipv4/unicast`.

Put `| limit` before a view, and both before a formatting operator such as `| table`. A `| limit` typed after the table is refused, and the refusal prints the reordered line.

A `clear` that empties every member of a set takes the word `all`: the bare `clear ospf process`, `clear ospf neighbor`, `clear isis adjacency`, `clear vrrp statistics`, `clear vpn ipsec sa`, `clear dns cache` and `clear dns resolver cache` are refused and name the `all` form, so a typed prefix never empties the set.

Every announce and withdraw form answers at one path, `send bgp <sel>`. Sending a route is announcing it, so there is no `announce` keyword: the token after the selector names what goes on the wire. A form with no selector is refused, and `send bgp *` reaches every peer. `flowspec` takes its match components from the FlowSpec plugin, which contributes its own grammar through a YANG augment, and exactly one action: `community`, `rate-limit` or `discard`.

```text
send bgp <sel> unicast <prefix> [next-hop <addr>] [community <val>] [tag <k> <v>] [for <dur>]
send bgp <sel> blackhole <prefix> [tag <k> <v>] [for <dur>]
send bgp <sel> flowspec <components...> (community <val> | rate-limit <bytes-per-second> | discard) [tag <k> <v>] [for <dur>]
send bgp <sel> withdraw tag <k> [value <v>]
send bgp <sel> withdraw id <id>
send bgp <sel> withdraw all
```

The selector is the only way to scope a withdraw. `withdraw all` carries no selector of its own.

The peer selector takes `*`, an exact IP, a peer name, an ASN (`as65001`), a prefix, an exclusion (`!edge1`), or a comma-separated list.

**Peer-scoped destructive commands take one peer and refuse anything else.** `request peer <sel> teardown`, `pause`, `resume`, `flush`, `clear soft`, `send bgp <sel> raw`, and `delete bgp peer <sel>` share one resolver. It accepts a name, an address, an ASN (`as65001`), or a prefix. It refuses `*` and an empty selector (the command needs one specific peer), every exclusion form (`!edge1`, `!as65001`, `!10.0.0.0/24`), and any selector that matches more than one peer. An exclusion names a set, so in a two-peer topology it would resolve to one peer and tear down the other, then start failing the day a third peer is configured. A selector that resolves to nothing is an error, not a silent success.

## Pipes

| Pipe | Effect |
|---|---|
| `\| json` | Render the structured response as JSON. |
| `\| ndjson` | One compact JSON object per line. |
| `\| yaml` | Render as YAML. |
| `\| table` | Render as a table. |
| `\| text` | Space-aligned columns, no box-drawing. |
| `\| raw` | The dispatcher's JSON, byte for byte. |
| `\| match <text>` | Keep the rows that hold this text, whatever its case. |
| `\| exclude <text>` | Drop the rows that hold this text. |
| `\| where <field> <op> <value>` | Keep the rows whose field compares true, as in `\| where state != established`. |
| `\| sort <field> [desc]` | Order the rows by a field. |
| `\| count` | Just the row count. |
| `\| no-more` | Disable paging on long output. |
| `\| log` | Scrollback output for streaming commands. |
| `\| first N` | Keep only the first N items. Server-side early termination when supported. |
| `\| last N` | Keep only the last N items (trailing window). |
| `\| select <field>...` | Answer with these fields, in this order. |
| `\| hide <field>...` | Leave these fields out. |
| `\| get <path>` | Make one branch of the answer the new root. |
| `\| depth <n>`, `\| recursive` | Expand nested detail to a depth, or in full. |
| `\| transpose`, `\| vertical`, `\| wide` | Force one table layout, whatever the terminal width. |
| `\| fill [alpha] [reverse]` | Bring the remaining columns back, in the command's own order or alphabetically. |
| `\| origin` | Annotate IPs with ASN names (Team Cymru). |
| `\| resolve` | Annotate IPs with reverse DNS hostnames. |
| `\| save <path>` | Write the answer to a file (0600) and pass it through. |
| `\| limit <key> <value>` | Server-side keyed narrowing on display commands (for example `\| limit peer <sel>`, `\| limit name <n>`, `\| limit id <id>`, `\| limit type <t>`, `\| limit key <k>`). Pressing Tab after `\| limit ` autocompletes the command's registered YANG key names. |
| `\| extensive` | Server-side full detail view on commands that support it (`show interface`, `show subscriber`, `show container list`, `show version`). `show bgp peer` prints full rows without it, and takes `\| capabilities`, `\| statistics`, `\| history` and `\| session-facts`. |

A command declares whether it answers one document or rows, and the CLI refuses an operator that declaration cannot support before the command runs. Operational display commands stop at their subject and narrow through `| limit <key> <value>`, while state-changing action commands (`request`, `create`, `delete`, `update`, `clear`, `send`) keep mandatory positional selectors in the path. `ze help command "<path>" '|' json` and `show command help <path>` publish each command's exact operators, registered `limit` keys, and declared operational failures. A chain takes one format operator at most. Some commands also have views or aliases of their own, such as `show bgp | summary` and `show host | cpu`. `| save` works only where your own process runs the chain (an interactive session, the monitors, `ze pipe`). It is refused by name over `ze cli -c`, SSH, and the web, where the daemon expands the chain.

Pipe chains are honored across every command surface: interactive CLI, SSH, web, REST, gRPC, MCP, plugin `dispatch-command`, and streams. Double-quoted pipe values keep spaces and literal pipe characters, such as `| match "error|warn"`.

## ze bgp

Offline BGP protocol tools. No daemon required.

```bash
ze bgp decode <hex>              # Decode a BGP message hex to JSON
ze bgp encode <route-command>    # Encode a route command to BGP hex
ze bgp plugin cli                # Plugin debug shell
```

The same operations are available through the verb dispatcher: `ze show bgp decode`, `ze show bgp encode`.

## le test replay

The replay tool is development tooling in `le`, not part of `ze`; the old `ze-test` program is gone. Replay a captured BGP session through the real read path with a deterministic clock. A capture is the bounded JSONL file a peer writes when `bgp peer <name> capture enabled true` is set, and it holds the bytes the peer sent, the malformed UPDATE included.

```bash
./le test replay [--json] [--local-as N] [--peer-as N] [--router-id N] <capture-file|->
```

| Flag | Purpose |
|---|---|
| `--json` | Emit the replay report as JSON. |
| `--local-as <N>` | Local AS override. `0` reads it from the capture header. |
| `--peer-as <N>` | Peer AS override. `0` reads it from the capture header. |
| `--router-id <N>` | Router-ID override. `0` reads it from the capture header. |

The report gives the steps applied, the config operations replayed alongside them, the FSM states walked, what the session sent, and the dropped-event count. Exit code 2 is a usage error, 1 is a replay failure.

For multi-seed in-process BGP swarm fuzzing, `le` also provides `./le chaos fuzz` (for example `./le chaos fuzz --seeds 20 --workers 4 --duration 15s --shrink`).

## ze exabgp

ExaBGP compatibility tools.

```bash
ze exabgp plugin <cmd> [args]    # Run an ExaBGP plugin as an external bus endpoint wrapper
ze exabgp migrate <file>         # Convert an ExaBGP config
ze exabgp migrate --env <file>   # Convert an ExaBGP env file
show exabgp migration config content <base64> [name <file>] [dry-run]
show exabgp migration environment content <base64> [name <file>] [dry-run]
```

`ze exabgp plugin` runs an ExaBGP process script as an external `bus { endpoint }` wrapper. On `ze_bgp` builds, it automatically selects `base64` wire transport whenever a script receives UPDATE messages.

`ze exabgp migrate` is the ExaBGP converter. The daemon also exposes the same converters as `show exabgp migration config` and `show exabgp migration environment` for caller-supplied base64 bytes. `ze config migrate` only converts a current Ze config between set and hierarchical forms.

## ze interface

OS network interface management (standalone offline tooling). Show uses the verb syntax (`ze show interface`). Runtime interface admin state, MTU, MAC address, and interface/IP migration are declarative through configuration editing and `commit`; `request interface migrate|up|down|mtu|mac` and `ze interface migrate` were removed.

```bash
ze show interface                                       # Every interface, summary
ze show interface <name>                                # One interface (served in-process)
ze show interface '|' summary                           # One line per interface: name, state, IP, MTU
ze show interface scan                                  # Discover and classify every OS interface
ze show interface '|' limit type <type>                 # Only interfaces of that type
ze show interface '|' errors                            # Only interfaces with a non-zero error or drop counter
ze show interface rate '|' limit name <name>            # Per-second rx/tx rates for one interface
ze show interface '|' limit name <name> '|' extensive   # Full detail for one interface
ze show interface '|' limit name <name> '|' counters    # Counters for one interface
ze interface create dummy <name>
ze interface create veth <a> <b>
ze interface delete <name>
ze interface unit add <name> <id> [vlan-id <vid>]
ze interface unit del <name> <id>
ze interface addr add <name> unit <id> <cidr>
ze interface addr del <name> unit <id> <cidr>
```

Four subcommands of `show interface` go to the daemon: `scan`, `rate`, `pppoe-client` and `delegated-prefix`. Bare `ze show interface`, its views and `ze show interface <name>` are served in-process, so they read the local kernel with no daemon. The spellings `show interface brief`, `show interface detail <name>`, `show interface name <name> detail`, `show interface counters <name>` and `show interface type <type>` are refused. Use `| summary`, `| limit name <name>`, `| limit type <type>`, `| counters` and `| extensive`. Inside the daemon grammar the create verb reads `create interface veth name <name> <peer>`.

## ze schema

Schema discovery.

```bash
ze schema list                   # List registered schemas
ze schema show <module>          # Show a YANG module
ze schema handlers               # Handler-to-module mapping
ze schema methods [module]       # RPCs from YANG
ze schema events [module]        # List notifications from YANG
ze schema protocol               # Show protocol version and format info
```

`list`, `handlers`, `methods`, and `events` answer with structured data and pipe (`ze schema list '|' count`, `ze schema methods '|' match bgp '|' json`). `protocol` answers one document, so a row operator such as `| count` is refused on it by name.

## ze data

Manage ZeFS blob stores.

```bash
ze data [--path <store>] import <file>...   # Import as the config <basename>, a new version when it exists
ze data [--path <store>] write <key> <file> # Write one key; a file of "-" reads stdin
ze data [--path <store>] rm <key>...        # Remove entries from the store
ze data [--path <store>] list [prefix]      # List entries in the blob store
ze data [--path <store>] cat <key>          # Print entry content to stdout
ze data [--path <store>] registered [key]   # List registered key patterns (or show one)
ze data check                               # Verify every frame and the config history
ze data repair --output <new-path>
ze data backup <file> [spare <n>]           # Copy every key to one blob artifact
ze data restore <file> config [name <source-name>]  # Commit the artifact's config
ze data restore <file> full                 # Replace the whole tree with the artifact's keys
ze init --confirm                           # Ask before writing each discovered interface
ze init --from <path|URL> [--sha256 <hex>]  # Seed a store from a local file or http(s) URL
```

A running daemon owns its store, so the offline `ze data backup` and `ze data restore` give way to `request data backup` and `request data restore` inside the CLI. See [Backup and restore](backup-and-restore).

`ze data rm`, `ze data write`, `ze data import` and `ze config import` work beside a running daemon: the store refuses a second writer, so each sends its work to the daemon, as `ze doctor` reaches it, and prints the same lines and exit codes. The daemon commands behind them run on every command surface:

```bash
delete data key <key>                             # Remove one runtime-state key
update data key <key> content <base64>            # Create or replace one runtime-state key
update data config name <name> content <base64>   # Import one config as a new version
show data check                                   # The store's integrity verdict, from the daemon
request data repair path <absolute-output>        # Write a salvage copy on the daemon's host
```

A configuration key is refused by the two `data key` commands, which name `update data config`. `ze data check` reports a key a writer removed during the walk as `removed-during-check`, a warning, never an error. See [Backup and restore](backup-and-restore#changing-the-store-on-a-running-router) and [Through the daemon](backup-and-restore#through-the-daemon).

| Flag | Purpose |
|---|---|
| `--path <store>` | The exact store tree directory or `.zefs` artifact (default: `database/` under the configured directory). |

`ze data list` and `ze data registered` answer with structured data and run through the pipe layer (`ze data list '|' json`, `ze data registered '|' count`). `ze data cat` answers the raw bytes of one stored entry, which may not be JSON at all, so it keeps its plain handler and reaches no pipe layer.

## ze resolve

Offline lookups: DNS, Team Cymru, PeeringDB, IRR and the Regional Internet Registry of an AS number.

```bash
ze resolve dns --server <host> <op> <name>           # DNS queries (a, aaaa, txt, ptr)
ze resolve dns --server <host> --dnssec <mode> <op> <name>  # DNSSEC validation: off (default), permissive, strict
ze resolve cymru --dns-server <host> asn-name <asn>  # Team Cymru ASN-to-name
ze resolve peeringdb [--url <url>] max-prefix <asn>  # PeeringDB IPv4/IPv6 prefix counts
ze resolve peeringdb [--url <url>] as-set <asn>      # PeeringDB registered AS-SET names
ze resolve irr [--server <host>] as-set <name>       # IRR AS-SET expansion to member ASNs
ze resolve irr [--server <host>] prefix <name>       # IRR prefix lookup for AS-SET
ze resolve rir <asn>                                 # Which registry holds an AS number
```

| Flag | Subcommand | Purpose |
|---|---|---|
| `--server <host>` | `dns` | DNS server to ask. Required. |
| `--dnssec <mode>` | `dns` | DNSSEC validation of upstream answers: `off` (default), `permissive` (log a bogus chain, still answer), `strict` (reject a bogus chain). |
| `--dns-server <host>` | `cymru` | DNS server for TXT queries. Required. |
| `--url <url>` | `peeringdb` | PeeringDB API base URL (default: `https://www.peeringdb.com`). |
| `--server <host>` | `irr` | IRR whois server (default: `whois.radb.net:43`). |

Ping and traceroute run in the daemon, on the router, and take keywords rather than flags:

```bash
ze cli -c "resolve ping <target> source <addr> count <N> size <bytes>"
ze cli -c "resolve traceroute <target> source <addr>"
```

Both use Ze's own ICMP engine (no OS shell-out), and both are bounded in time.

## ze completion

Generate shell completion scripts.

```bash
ze completion bash      # Bash completion script
ze completion zsh       # Zsh completion script
ze completion fish      # Fish completion script
ze completion nushell   # Nushell completion script (alias: nu)
```

Typical installation:

```bash
eval "$(ze completion bash)"
ze completion zsh > ~/.zsh/completions/_ze
ze completion fish > ~/.config/fish/completions/ze.fish
```

## ze yang

YANG tree visualization and documentation.

```bash
ze yang tree [--commands] [--config]     # Print unified config + command tree
ze yang completion [--min-prefix N]      # Detect prefix collisions in trees
ze yang doc --list                       # List all commands
ze yang doc "<command>"                  # Show documentation for a command
```

Neither `tree` nor `completion` takes a rendering flag. Read either tree as JSON through the pipe layer inside the CLI, where each flag is a keyword without the dashes:

```bash
ze cli -c "show yang tree config | json"
ze cli -c "show yang completion | json"
```

| Flag | Subcommand | Purpose |
|---|---|---|
| `--commands` | `tree` | Show command nodes only (mutually exclusive with `--config`). |
| `--config` | `tree` | Show config nodes only (mutually exclusive with `--commands`). |
| `--min-prefix N` | `completion` | Minimum disambiguation depth to report (1--10). |
| `--list` | `doc` | List all commands. |

`ze yang tree` and `ze yang completion` answer with structured data too, and pipe (`ze yang tree '|' count`, `ze yang completion '|' match bgp '|' count`). `ze yang doc` renders documentation prose for a reader and reaches no pipe layer; the same facts are available machine-readably through `ze help command '|' json`.

## ze plugin

Plugin execution and testing.

```bash
ze plugin <name> [args]                                  # Run a registered plugin's CLI handler
ze plugin test --plugin <name> --schema <config-file>    # Test plugin YANG schema and config delivery
ze plugin test --plugin <name> --tree <config-file>      # Show plugin config tree
ze plugin test --plugin <name> --json <config-file>      # Show plugin config as JSON
```

Registered plugins are listed dynamically; the set depends on the plugins compiled into the binary. The `test` subcommand is a debugging tool for plugin authors.

## ze debug

Granular debug is edited as persistent state in `debug.zefs` using the same verb-first grammar as any other setting: `set` to enable, `delete` to disable, `show` to inspect, `clear` to reset. This matches VyOS syslog-level configuration, and replaces the earlier one-off toggle command.

```bash
ze set debug module <name>                          # Enable debug for a subsystem
ze set debug module <name> level <level>            # Set level (debug/info/warn/error)
ze set debug module <name> flag <flag>              # Add a debug flag
ze set debug module <name> scope <kind> <value>     # Add a scope filter (e.g. scope direction receive)
ze delete debug module <name>                       # Disable debug for a subsystem
ze delete debug module <name> flag <flag>           # Remove a flag
ze delete debug module <name> scope <kind> <value>  # Remove a scope filter
ze show debug profile                               # List stored profiles
ze show debug profile '|' limit name <name>         # Show a stored profile (offline)
ze set debug profile name <name>                    # Save current state as a named profile
ze set debug active name <name>                     # Load and apply a named profile
ze delete debug profile name <name>                 # Delete a named profile
ze clear debug                                      # Clear the default profile
ze set debug timeout <duration>                     # Auto-disable timer (e.g. 30m, 1h, 90s; 0=off)
```

Hierarchical prefixes work: `ze set debug module bgp` covers all `bgp.*` subsystems. Each plugin declares its valid flags via the debug YANG registry; invalid flags are rejected. Profiles are not auto-applied on reboot (safety); use `ze set debug active name <name>` after a restart.

`show debug profile | limit name <name>` reads a stored profile (offline), and `| limit module <prefix>` after it keeps one subsystem. To see the daemon's actual live state, use `show debug` inside the CLI (a YANG-dispatched RPC that needs a running daemon).

## ze pipe

Offline pipe formatting. Reads JSON from stdin and applies the same pipe operators available inside the CLI, without a running daemon. (Formerly `ze format`.)

```bash
<command> | ze pipe json [compact]     # Format as JSON (pretty or compact)
<command> | ze pipe yaml               # YAML output
<command> | ze pipe table              # Box-drawing table
<command> | ze pipe text               # Space-aligned columns
<command> | ze pipe ndjson             # One compact JSON object per line
<command> | ze pipe match <pattern>    # Grep lines (case-insensitive)
<command> | ze pipe count              # Count items (JSON-aware)
<command> | ze pipe first <n>          # Take first N items
<command> | ze pipe last <n>           # Take last N items
<command> | ze pipe select <field>...  # Answer with these fields, in this order
<command> | ze pipe fill [alpha] [reverse]  # Bring the remaining columns back
<command> | ze pipe resolve            # Add reverse DNS for IP values
<command> | ze pipe origin             # Add ASN and network for IP values
<command> | ze pipe raw                # The dispatcher's JSON, byte for byte
<command> | ze pipe save <path>        # Write the answer to a file (0600), and pass it through
```

`ze pipe help` lists the full set from the same catalog the parser reads; `ze pipe help --json` publishes it machine-readably.

## show host

Hardware inventory and tuning. Available as `show host` inside the CLI, or `ze show host` from the shell. Like `show crashes`, it is served by the daemon when it is running and falls back to the same in-process detection when it is not, so it works whether or not the daemon is up.

```bash
ze show host                     # Overview: host, platform, kernel, CPU, memory
ze show host '|' recursive       # Every section in full
ze show host '|' cpu             # CPU details
ze show host '|' nics            # Network interface hardware
ze show host '|' memory          # DIMM layout, ECC status
ze show host '|' dmi             # DMI/SMBIOS data
ze show host '|' thermal         # Temperature sensors
ze show host '|' storage         # Disks, and an appliance's persistent storage sizes
ze show host '|' kernel          # Kernel version, modules
ze show host '|' platform        # Platform
ze show host trend               # Resource growth trend monitor (daemon only)
```

On an appliance whose persistent storage is smaller than its disk, `ze request system storage grow` extends the partition and its filesystem to the end of the disk, online. On any other system it refuses and changes nothing.

## ze thanks

Third-party credits and license texts compiled into the binary.

```bash
ze thanks                                     # One row per carried third-party work
ze thanks licence                             # Every carried licence text
show thanks list                              # Same list over daemon surfaces
show thanks licence [| limit name <work>]     # Licence texts over daemon surfaces, optionally one work
```

## ze traffic control and ze tacacs show

Standalone operational checks for traffic control and TACACS+ reachability.

```bash
ze traffic control show interface <name>      # Local human-readable QoS and stats view
ze tacacs show [<config>]                     # Probe configured TACACS+ server reachability
```

## ze appliance

Appliance fleet management (see [appliance](appliance) for details).

```bash
ze appliance init <name>
ze appliance build <name>
ze appliance run <name>
ze appliance push <name>
ze appliance config-push <name>
ze appliance config-push --all --parallel <N>
ze appliance list
ze appliance show <name>
ze appliance export <name>
ze appliance import <archive>

ze appliance kernel [options] [<name>]              # Download or build a Ze kernel
ze appliance kernel --target runtime --arch amd64   # installer (default) or runtime
ze appliance kernel --print-cache-dir               # Print the cache path and exit
ze appliance kernel --evict-cache                   # Bound the cache namespace and exit
```

| `ze appliance kernel` flag | Purpose |
|---|---|
| `--target <target>` | `installer` (default, monolithic PXE Image) or `runtime` (modules plus vmlinuz tree for the gokrazy appliance). |
| `--arch <arch>` | `amd64` or `arm64`. Default comes from the appliance config, then the host. |
| `--profile <profile>` | Kernel profile token. Default is the target default: `qemu` for installer, `runtime` for runtime. |
| `--builder <backend>` | `docker` or `qemu`. Default is docker when available. |
| `--version <ver>` | Linux kernel version. |
| `--print-cache-dir` | Print the durable cache path for this kernel and exit. Downloads nothing, builds nothing. |
| `--evict-cache` | Bound this kernel's cache namespace to the most recent entries and exit. Evicts, does not build. |

These run on the build host, from a host binary: `./le build host-driver` makes `./bin/ze-host`, and the commands above are typed `./bin/ze-host appliance ...`. The ordinary `./ze` launcher does not carry `appliance`. A kernel is built only on a host of the same architecture.

## ze update serve

Update server for build infrastructure, not for a router in production. The old `ze update-serve` spelling is gone.

```bash
ze update serve --listen :8080           # Foreground server in this process (SIGUSR1 toggles pause)
ze cli -c "update serve"                 # The daemon's server status: running, listen address, paused
ze update serve start listen :8080       # The daemon starts its server and answers the listen address
ze update serve pause                    # Toggle the daemon's server pause
ze update serve stop                     # Stop the daemon's server; answers once it has ended
```

Both forms serve `GET /version.json`, the running binary at `GET /<goos>/<goarch>` and its digest at `GET /<goos>/<goarch>/sha256`. The daemon runs one server: a second `start` is refused until `stop`, and `pause` replaces `SIGUSR1` there. An `update-paused` file beside the binary pauses either form. See [Self-update](self-update).

## ze l2tp

L2TP offline tools and daemon commands.

```bash
ze l2tp show ...                 # Forward to daemon (same as show l2tp)
ze l2tp tunnel id <id>           # Tear down one tunnel, or "all" (same as clear l2tp tunnel)
ze l2tp session id <id>          # Tear down one session, or "all" (same as clear l2tp session)
ze l2tp decode --pretty          # Offline L2TP wire decode (stdin hex)
```

Inside the shell, `request l2tp outgoing-call remote <name> called <number>` places an LNS-side outgoing call toward a configured remote (which must have `outgoing-calls` enabled). It sends an OCRQ and blocks until the session establishes or the call fails.

To disconnect sessions selectively inside the shell, use:

```bash
clear l2tp session user <name>
clear l2tp session address <ipv4>
clear l2tp session id <sid> [tunnel-id <tid>] [listener <name-or-endpoint>] [expected-id <birth>]
```

## ze help, ze env, ze show warnings, ze show errors

The introspection surface for AI assistants and operator scripts.

```bash
ze help ai                       # Agent reference built from this binary
ze help ai '|' json > ze-commands.json   # The same, machine-readable
ze help command                  # Self-documenting command catalog
ze help command --verbose        # Detailed catalog including arguments, pipes, and declared failures
ze help command '|' json         # Machine-readable command catalog
ze env list                      # All registered env vars
ze env list -v                   # Include current values
ze env get ze.log                # Local lookup (daemon form: show env get | limit name ze.log)
ze show warnings                 # Active warnings (state-based)
ze show warnings '|' limit source bgp    # Only warnings from one subsystem
ze show errors                   # Recent errors (event-based)
ze show errors '|' limit source l2tp '|' first 5   # Last 5 errors from one subsystem
```

Commands and plugins (compiled-in or external over Stage 1) can optionally declare their operational failure modes, each carrying `message` (what the operator sees), an optional `why`, and `fix` (the exact corrective command or action). Every help surface derives them from that single declaration: `show command help <path>` emits a `failures` list for the exact command path without parent inheritance, `ze <verb> ... --help` renders a `Failures:` section, and `ze help command '|' json`, `ze help command --verbose`, and the generated command catalog publish the same entries.

Both `show warnings` and `show errors` query the in-process report bus. The login banner reads from the same source.

`ze help` refuses the flags `--ai` and `--json`. The word is `ze help ai`, and the pipe picks the format.

## ze doctor

System readiness checks. Run before starting the daemon.

```bash
ze doctor                        # Human-readable output
ze doctor '|' json               # Machine-readable with diagnostic codes
ze doctor config /path/to/config.conf   # Check against a specific config file
ze doctor kernel-capabilities    # Probe every kernel capability Ze can use
ze show diagnostic <code>        # Remediation guidance for a diagnostic code
```

With no argument, `ze doctor` checks the active config in the store. A file takes the `config` keyword: `ze doctor router.conf` is refused with an error that names `ze doctor config <file>`. Inside the daemon, `show doctor [config <file>] [kernel-capabilities]` runs the same checks together with the daemon's plugin checks.

The local `ze doctor` asks the running daemon first, over SSH with the credentials `ze init` stored, and prints the daemon's answer, runtime and plugin rows included. When no daemon answers it runs its own checks and adds one `doctor-runtime-not-checked` warning whose fix says how to get the full answer. A finding with a known fix prints it on a `fix:` line under the message (`fix` in JSON). See [Health checks](health-checks#the-local-ze-doctor-asks-the-running-daemon-first).

Exit code 0 means ready; exit code 1 means at least one error-severity issue. See [Health Checks](health-checks) for the full check list.

A selection of the diagnostic codes, each with `ze show diagnostic <code>` guidance:

| Code | Reports |
|---|---|
| `doctor-config-root-unclaimed` | A configured subtree that commits and reaches no plugin and no hub handler. |
| `doctor-config-claims-unavailable` | The claim set could not be read, so the check above cannot run. |
| `doctor-tls-reference` | An `environment.web` or DNS `tls { certificate }` name the PKI store does not hold. |
| `doctor-bgp-capture-directory` | The BGP capture directory is missing or not writable. |
| `doctor-iface-ra-forwarding` | An interface advertises Router Advertisements while `net.ipv6.conf.<dev>.forwarding` is 0. |
| `doctor-vpp-lcp-plugin` | `vpp.lcp` is on but the running VPP does not load `linux_cp_plugin.so`. A failed probe degrades to WARNING. |
| `doctor-mpls-transit-mtu-unenforced` | The kernel refuses a path MTU on an AF_MPLS route, so an RSVP-TE transit LSP forwards without the downstream path MTU. Ze's own kernel carries the patch that lifts this. |
| `doctor-mpls-transit-mtu-unknown` | Ze could not tell whether the kernel accepts a path MTU on an AF_MPLS route (unprivileged run, or MPLS label space not yet enabled). |
| `doctor-ospf-unnumbered-donor-absent` | An unnumbered OSPFv2 interface borrows its address from an interface OSPF does not run on, so no router advertises that address. |
| `doctor-policy-igp-import-hides-nexthop` | An IGP import filter hides the route a BGP next hop resolves through. |
| `doctor-bgp-peer-no-role` | Peers and dynamic groups declare no RFC 9234 role. |
| `doctor-radius-unsigned-response` | A RADIUS server answers without Message-Authenticator (BlastRADIUS exposure). |
| `doctor-radius-admin-unsigned-response` | A RADIUS admin server answers without Message-Authenticator. |
| `doctor-radius-invalid` | A RADIUS server row holds an invalid value. |
| `doctor-ipsec-override-guard` | The IPsec application-override guard is not attached. |
| `doctor-ipsec-socket-policy` | A per-socket IPsec policy overrides the SPD. |
| `doctor-ipsec-spd-writer` | Other processes can write the IPsec SPD. |
| `doctor-dns-source-empty` | A `dns-source` list selected no resolver. |
| `doctor-dns-source-interface-silent` | A received-interface holds no learned resolver. |
| `doctor-dns-source-self-unserved` | A `self` DNS server is not served. |
| `doctor-dns-resolver-port-unavailable` | The LAN DNS resolver listener cannot be bound. |
| `doctor-dns-resolver-upstream-unreachable` | No DNS resolver upstream answers. |
| `doctor-dhcp-segment-address` | A DHCP server listen interface holds no address in a configured subnet. |
| `doctor-system-host-not-applied` | The kernel host name differs from `system host`. |
| `doctor-service-stop` | Systemd stop settings cut the daemon's stop drain short. |
| `doctor-service-executable` | The systemd service executable is invalid. |
| `doctor-bgp-router-id-shared` | Two neighbors in one AS use the same router-id, and Ze accepted both. |
| `doctor-bgp-peer-awaits-filter-data` | A peer waits for the data an import filter needs, such as its IRR list. |
| `doctor-address-group-stale`, `doctor-address-group-fetch-failed` and the other `doctor-address-group-*` codes | The health of a policy address group fed from DNS or a URL. See [Firewall](firewall). |
| `doctor-container-image-absent`, `doctor-container-restarting` | A container waits for its image, or restarted 3 or more times since its last stable run. See [Containers](containers). |
| `doctor-storage-not-grown` | An appliance's persistent storage is smaller than its disk. Fix: `ze request system storage grow`. |
| `doctor-listener-set-unknown` | The listener set cannot be derived. |
| `doctor-as112-redistribute-not-imported` | The AS112 redistribute knob is set but BGP does not import it. |
| `doctor-sysctl-procfs` | Sysctl procfs is unavailable. |
| `doctor-hub-unreachable` | The management hub is unreachable. |
| `doctor-iface-macvlan` | Kernel macvlan support is unavailable on the netlink interface backend. |
| `doctor-runtime-not-checked` | The local `ze doctor` reached no daemon, so the runtime checks did not run. |
| `doctor-plugin-crashed`, `doctor-plugin-stopped` | A plugin crashed, or is stopped and needs `request plugin restart <name>` (these replace `plugin-crash` and `plugin-down`). |
| `doctor-plugin-delivery-failed`, `doctor-plugin-subscription-dropped`, `doctor-plugin-claim-unbacked`, `doctor-plugin-panic`, `doctor-plugin-enricher-unavailable`, `doctor-plugin-restart-overlap` and the other `doctor-plugin-*` codes | Plugin infrastructure: delivery, subscriptions, claims, panics, enrichers, restart overlap. See [Health checks](health-checks). |
| `doctor-config-reload-refused` | A config reload was refused; ze keeps the config it was running. |
| `doctor-env-invalid-value` | An environment value refused by its type or range. |
| `doctor-recent-events`, `doctor-report-bus-full` | Recent errors and active warnings from the report bus, each with its fix; a full report bus. See [Operational reports](operational-reports). |
| `doctor-plugin-no-dataplane-writer` | A loaded plugin whose routes need a data-plane writer (static, bgp-epe) and nothing programs the selected data plane (replaces `doctor-static-no-fib-writer`). |
| `doctor-fib-vpp-stale-route` | A stale route fib-vpp could not remove from VPP. |
| `doctor-fib-sweep-incomplete`, `doctor-fib-flush-incomplete` | fib-kernel could not sweep or flush every table. |
| `doctor-fib-backup-not-programmed` | Installed routes hold a fast-reroute backup the kernel does not program. |
| `doctor-fib-mpls-no-writer` | An OSPF Segment Routing label entry no writer carried out (check `ospf-sr-label-entries`). |
| `doctor-mpls-ttl-propagate-off`, `doctor-mpls-ttl-propagate-unknown` | `net.mpls.ip_ttl_propagate` is 0, or could not be read, while MPLS is in use. |
| `doctor-bgp-peer-not-reading`, `doctor-bgp-write-path-held` | Ze closed a session whose peer stopped reading, or whose write path another writer held. |
| `doctor-isis-interface-level-mismatch` | An enabled IS-IS interface shares no level with its instance. |
| `doctor-gnmi-tls-material` | The gNMI certificate and key do not load, or are expired or near expiry. |
| `doctor-radius-coa-apply` | A RADIUS CoA change the shaper or class-of-service owner failed to apply or restore. |
| `doctor-iface-address-unattributed` | An address the kernel announced before its link, whose link lookup failed. |
| `doctor-ddos-detect-blind`, `doctor-ddos-flowspec-orphan-announcement` | The DDoS detector cannot see traffic; a recorded FlowSpec rule no running responder holds. |
| `doctor-managed-client-rejected`, `doctor-managed-listener-unbound`, `doctor-managed-client-notify-dropped` | On a hub: a refused client, an unbound listener, an undelivered `config-changed`. |
| `doctor-audit-record-failed` | An audit record could not be written to its file. |
| `doctor-local-admin-credentials` | The stored local recovery account cannot be read. |

## ze secret

Passwords are stored in the reversible `$9$` form and every display path masks them. `ze secret` converts between the two forms locally.

```bash
ze secret decode '$9$...'        # Print the plaintext behind a $9$ value
ze secret decode -               # Read the $9$ value from stdin
ze secret encode '<plaintext>'   # Print a $9$ value for a plaintext
ze secret encode -               # Read the plaintext from stdin
```

`ze secret decode` refuses a hashed password and names `ze config set` to set a new one. `ze secret encode` refuses a value that already starts with `$9$`.

## Config, policy and support commands (runtime)

These run inside the CLI shell or via `ze cli -c "..."`. Each is a node in the YANG command tree, so `ze help` and completion offer it, and each answers structured data, so pipes such as `| json` apply.

```bash
show config running [| implied]           # The configuration the daemon applied, secrets masked (| implied adds bus defaults and inserted filters)
show config list                          # Configs in the configuration directories
show config source file <file> [| implied] # Read-authorized masked source view of a host file
show config dump [strip-private] <file> [| implied]  # Parse a config file and print it
show config validation <file>             # The `ze config validate` verdict
show config graph <file>                  # Config dependency analysis
show config fmt diff <file>               # What `ze config fmt` would change
show config supplied <op> content <base64> [name <file>] # Inspect or transform caller-supplied config bytes
show config artifact ... / request config artifact ...   # Inspect, edit, import, or restore caller-owned backup artifacts
show diagnostic <code>                    # Explain a diagnostic code and the command that fixes it
show skills                               # List the bundled agent skills
show skill | limit name <name> [| recursive]  # Load one skill's version-matched content, or its expanded form
show config cat | limit id <id>           # Print one stored config snapshot by ID
show data cat | limit key <key>           # Print one stored database key
request support archive                   # Tech-support bundle (20 static + 10 live runtime modules; remote manifest returns archive-key)
request wireguard keypair                 # Print a new WireGuard key pair, made in process (no wg binary needed)
request plugin restart <name>             # Start a stopped plugin, or stop and start a running one
show policy chain [import|export] | limit peer <selector>          # Effective filters and final per direction
show policy test import update <HEX> | limit peer <selector>       # Dry-run the import chain against an UPDATE
show policy test export [route-kind learned|local] [filter <name>] update <HEX> | limit peer <selector>
show rib [| limit prefix <prefix>]        # Every path each protocol offered: selected, standing by, or hidden with its reason
clear bgp rib in <selector>               # Clear Adj-RIB-In (`*` for all; the bare form is refused)
clear bgp rib out <selector> [family <f>] # Regenerate and re-advertise Adj-RIB-Out
clear bgp rib advertised <selector> [family <f>] # Withdraw every route in Adj-RIB-Out
show system dns                           # Learned resolver records and each dns-source consumer's selection
show dns resolver                         # LAN resolver config, listeners, cache, hit rate, upstream results
clear dns resolver cache all              # Empty the answer and negative caches; counters kept
show resolve rir <asn>                    # Which Regional Internet Registry holds an ASN
```

`request support archive` collects 20 static host and configuration modules plus 10 bounded live runtime modules (`log-ring`, `report`, `health`, `watchdog`, `bad-packets`, `drift`, `goroutines`, `event-ring`, `plugins`, and `reload-history`). Over daemon surfaces, it stores the bundle under `support/archive/<name>` and returns its `archive-key` in the manifest.

`request wireguard keypair` generates the private key and derives its public key inside Ze, so it works on the appliance, which ships no `wg` tool. `request plugin restart <name>` (also `request plugin restart name <name>`) is the fix `ze doctor` names for `doctor-plugin-stopped`. It refuses a name no configuration started, a restart a plugin asks for itself, a restart during a config transaction, and a plugin whose removal is pending, and it waits at most 3 seconds for the old process's cleanup. Tab offers every configured plugin, marked running or not running. See [Plugin development](plugin-development#restarting-a-plugin).

On a daemon surface, `show config dump`, `validation`, `diff`, `history`, `graph` and `fmt` read only a file inside the directories `show config list` searches, never standard input, and never rewrite a file; the refusal names the local `ze` command to run. `show config running` differs from `ze config dump`: it answers what the daemon applied, so after a refused reload it still shows the config in force. The old `generate` verb is gone: `request` produces artifacts.

## ze install

Zero-touch provisioning.

```bash
ze install remote \
  --interface eth0 \
  --network 192.168.1.0/24 \
  --image /path/to/gokrazy.img \
  --ssh-username admin \
  --ssh-password changeme
```

Starts DHCP (with PXE extensions), TFTP, and HTTP image servers. See [Zero-Touch Provisioning](ze-install).

## AI assistant commands (runtime)

These two need an interactive `ze cli` SSH session and a profile in `~/.config/ze/ai.conf` on your laptop. See [AI agent](ai-agent).

```bash
request ai prompt <text>         # One prompt; every word after "prompt" is part of it
request ai chat                  # A conversation that remembers earlier turns
```

## Diagnostics and monitoring commands (runtime)

These commands run inside the CLI shell or via `ze cli -c "..."`.

```bash
show health                      # Component health registry
show system diagnostics          # Bounded 10-section live triage snapshot
show system trace [| limit id <id>] # Flight-recorder status or one go-trace-base64 snapshot
request system trace snapshot    # Freeze the rolling Go execution trace into the 4-slot ring
show system watchdog             # Liveness watchdog status, probes, hung handlers, recent stalls
show system reload | status      # Reload generation counter, last outcome, and last-operation-id
show system reload | history     # Bounded reload transaction journal
show system drift [| limit subsystem <name>] # Read-only dataplane drift check across subsystems
show system bad-packets [| limit protocol <name>] [| first <N>] # Recent malformed or panic wire frames
show firewall trace table <name> ... # Read-only synthetic packet trace against applied rules
show tcp-check <ip> <port>       # TCP connectivity probe
show traceroute <target>         # ICMP path trace
show capture interface <iface> tcp port <N> | first <N>
show capture raw action start|dump|stop protocol bfd [format pcap|json]
show system sockets tcp          # Socket state (replaces ss)
show system kernel-log | limit level warning | first 50
show system goroutines [| limit plugin <name>] # Count per state (daemon or plugin process)
show system goroutines | limit mode blocked    # The waiting goroutines (| recursive dumps every stack)
show system file-descriptors
show system profile cpu duration 10s
show system profile heap|goroutine|allocs|mutex|block [| limit plugin <name>] [| summary]
show runtime memory [| limit plugin <name>] # Go allocator: alloc, heap, GC (runtime.MemStats)
show system memory [| limit plugin <name>]  # OS process memory (VmRSS/VmSize) from /proc/self/status
show log recent [| limit plugin <name>] [| limit operation <id>] # In-memory log ring
show event recent [| limit operation <id>]  # Global event ring filtered by operation-id
show errors [| limit operation <id>]        # Recent errors filtered by operation-id
show audit [| limit operation <id>]         # Local audit log filtered by operation-id
show crashes [| latest]          # Panic and kernel crash reports, or the newest one

show ping <target>                       # Bounded batch (5 probes, 5s timeout), prints a summary
show ping <target> count 10 timeout 3s   # count 1-100, timeout 1s-30s
show ping <target> size 1400             # ICMP payload bytes (1-65507), not total packet
show ping <target> do-not-fragment honor-cache   # DF set; refuse a probe above the cached path MTU
show ping <target> do-not-fragment bypass-cache  # DF set; ignore the cached path MTU
show mtu [host <address>] [exhaustive] [| recursive]  # Path MTU to every IPsec peer, or one address; recursive adds each probe
monitor ping <target>                    # Continuous ICMP with live stats, until Ctrl-C
monitor ping <target> interval 500ms     # send cadence 100ms-30s
monitor ping <target> count 5 size 1400  # stop after 5 probes carrying a 1400-byte payload
monitor traceroute <target>      # mtr-style continuous traceroute
monitor system netlink all       # Kernel event stream (replaces ip monitor)
monitor interface rate           # Live interface rate tracking
```

`show ping` and `monitor ping` take the same `count` (1-100) and `size` (1-65507) keyword arguments; `monitor ping` additionally takes `interval`. `size` is the ICMP **payload** length (so `size 1400` is 1400 payload bytes plus the 8-byte ICMP and 20-byte IPv4 headers), which differs from `ping(8)` counting the whole ICMP message. `show ping` runs a bounded batch and prints a summary; `monitor ping` streams live statistics, and omitting `count` streams until Ctrl-C.

## DNS cache management (runtime)

```bash
show dns lookup <hostname> type A
show dns cache list              # All cached entries with TTL
show dns cache list | statistics # Hit/miss statistics
show dns cache record | limit name <hostname> # Specific cached name
clear dns cache all              # Flush all entries and reset all counters
clear dns cache stats            # Zero counters without removing entries
clear dns cache record <name>    # Delete all entries matching a name (all types)
clear dns cache record <name> type <type>  # Delete a single entry by name and type
```

Inspect and clear are split into separate per-action commands: `show dns cache list|record` for inspection, `clear dns cache all`, `clear dns cache stats`, and `clear dns cache record` for removal. The bare `clear dns cache` is refused and lists these forms.

## Traffic, anomaly, and DDoS visibility (runtime)

All read-only, safe in scripts. The `show traffic feature`, `show anomaly detect`, and `show anomaly shape` views report facts and status only; they do not act.

```bash
show traffic control             # TC qdisc, class, and queue statistics
show traffic stat                # Aggregated snapshot: per-interface rates, top talkers, top ports, protocol mix
show traffic stat | limit name <iface>   # One interface by name (control and usage take it too)
monitor traffic stat             # Full-screen live traffic monitor (Esc/q to quit)
show traffic usage               # Per-interface eBPF byte accounting (traffic-usage plugin)
show flow export [| limit name <collector>] # sFlow, NetFlow v9, and IPFIX collector stats
show flow recent [| limit dst <prefix>]  # Recent conntrack flow records from the bounded ring
show traffic feature             # Neutral per-source traffic feature signals (fan-out, ratios, entropy)
show traffic feature | limit name <addr> # One source entity by address
show anomaly detect              # Recent behavioral anomaly incidents (report-only)
show anomaly shape               # Anomaly responder mode and armed sources
show ddos | status               # DDoS observation status (running, active attacks, ring size)
show ddos | incidents            # Recent DDoS incident ring (newest first)
show ddos flowspec               # FlowSpec mitigation view (ddos-flowspec plugin)
show ddos local                  # Local mitigation view (ddos-local plugin)
show metrics pool                # Per-attribute-pool occupancy and dedup rates
```

The `traffic`, `anomaly`, and `ddos` command nodes are namespaces shared by their plugins: `show traffic usage` comes from `traffic-usage`, `show anomaly detect` from `anomaly-detect` and `show anomaly shape` from `anomaly-shape`, and `show ddos` with its `| status` and `| incidents` views from `ddos-observe` while `show ddos flowspec` / `show ddos local` come from their own plugins.

## Firmware update commands (runtime)

```bash
show system update               # Current update status
show system update history       # Last 20 update events

update system firmware check     # Trigger immediate version check
update system firmware download  # Download now (bypass spread, window)
update system firmware apply     # Full cycle: download+verify+stage+restart
update system firmware restart   # Restart into staged version
update system firmware rollback  # Print how to return to the previous release; changes nothing
```

## See also

- [Operation: show commands](show-commands) for the operator's day-2 cheat sheet.
- [Interfaces: CLI](cli) for the long version of the interactive shell.
- [Production Diagnostics](production-diagnostics) for symptom-based troubleshooting.
- [Health Checks](health-checks) for the health registry and `ze doctor`.
- [In-tree command reference](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md) for the canonical, full version.

> Adapted from [main/docs/guide/command-reference.md](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md).
