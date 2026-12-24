> **Pre-Alpha.** This page describes behavior that may change.

Ze has not shipped a stable release, so there is no deprecation lifecycle for its config syntax. When the syntax changes, the configurations in the repository are converted in the same change. A file of your own written in an older form is yours to edit.

The machinery that converts an older format is in place: `ze config migrate` and the daemon's start run every conversion Ze carries. A conversion is written only once Ze has a stable release, so there is none today. What `ze config migrate` does today is form conversion. It reads a current config in either form and writes it in the set or hierarchical form, with plaintext passwords hashed.

A config file records the schema stamp of the release that wrote it, and recovery after a downgrade chooses the newest rollback file that the running binary can parse.

## Compatibility rules

| Case | What Ze does |
|---|---|
| Current config | `ze config validate <file>` checks it directly. |
| Older pre-release Ze syntax (`neighbor`, root-level peer globs, `template { neighbor }`, and the rest) | An unknown keyword fails the parse, naming the line and the keyword. A value that was renamed parses, and the commit check refuses it, naming the setting and the line to write. Edit the file to the current syntax. |
| A retired keyword | The parse error names the replacement, for example `plugin`, `attach`, `process`, and `exabgp` now live under `bus { }`. See [Retired keywords](#retired-keywords) below and [Configuration reference](configuration-reference#retired-keywords). |
| ExaBGP syntax | `ze exabgp migrate` converts the shapes it supports and warns about the extensions it does not translate. See [ExaBGP migration](exabgp-migration). |
| Newer schema stamp after downgrade | Startup tries rollback files newest-first and writes back the first one this binary can parse. |

## Unsupported ExaBGP extensions

`ze exabgp migrate` translates the capability keywords Ze has a session setting for (`route-refresh`, `extended-message`, `link-local-nexthop`, `asn4`, `graceful-restart`, `software-version`, `add-path`), and warns about every other keyword the block holds. The warning goes to stderr, names the peer and names each keyword in one line. The migrated session negotiates less than the ExaBGP config asked for, so read the warnings before you deploy the output.

| Syntax | Result |
|---|---|
| `capability { multi-session; }` | Warns: the capability block asks for "multi-session", which `ze exabgp migrate` does not translate, so the migrated config does not ask for it. |
| `capability { aigp enable; }` | Same warning, naming `aigp`. Ze's AIGP codec is always on and has no per-peer switch. |
| Several in one peer | One warning names them all, in the order the block declares them. |
| `operational { ... }` under an ExaBGP neighbor | `ze exabgp migrate` stops at the parser: `line N: unknown field in neighbor: operational`. |
| `capability { multi-session; }` in Ze syntax | The parser refuses it: `line N: unknown field in capability: multi-session`. |
| `operational { ... }` under a peer, in Ze syntax | The parser refuses it: `line N: unknown field in peer: operational`. |

The capability block is the only place a warning replaces a refusal. Two of the keywords come from IETF drafts that expired without becoming an RFC: `multi-session` (draft-ietf-idr-bgp-multisession-07, capability code 68) and `operational` (draft-ietf-idr-operational-message-00, which never had a capability code or message type allocated). ExaBGP fills the second with private values of its own, and Ze does not copy a private codepoint.

## Retired keywords

These keywords are refused at parse with an error naming the replacement:

| Retired keyword | Write instead |
|---|---|
| `plugin`, `attach`, `process`, `exabgp` | `bus { endpoint <name>; participant <path>; hub; }` at the root, and `bus { send; receive; }` on participants |
| `bgp-epe` (top-level root) | `bgp { epe { ... } }` |
| `bgp-ls-export` (top-level root) | `bgp { ls-export { ... } }` |
| `admin-distance` | `rib { distance { ... } }` |
| `certificate-fingerprint` | `ca <pki-ca-name>` |

## Top-level `env { }` block removed

A top-level `env { }` block is refused with a parse error, because `env` is not a top-level keyword. `ze config validate` has always rejected it. The daemon used to accept it on one code path, read it once, and discard it. Both keys the block carried have homes under `environment { }`.

## Bare command forms and RIB argument forms removed

Every command starts with its verb. The bare spellings that once worked without one were removed from the command tree, and the dispatcher answers `unknown command` for them.

| Removed | Write instead |
|---|---|
| `daemon reload` | `request reload` |
| `daemon status` | `show status` |
| `daemon quit` | `request halt` |
| `daemon shutdown` | `request shutdown` |
| `bgp summary`, `bgp health`, `bgp monitor` | `show bgp peer` (or `show bgp \| summary`), `show bgp \| status`, `monitor bgp` |
| `show bgp peer list` | `show bgp peer` |
| `show bgp family <afi> <safi>` | `show bgp peer \| limit family ipv4/unicast` |
| `show bgp peer <sel> detail`, `capabilities`, `statistics` | `show bgp peer <name>`, whose row is already full, or `show bgp peer \| limit name <name> \| capabilities` (or `\| statistics`, `\| session-facts`) |
| `show bgp peer <sel> history` / `show bgp peer <sel> rib` | `show bgp peer \| limit name <name> \| history` / `show rib bgp \| limit peer <sel>` |
| `show bgp rib ...` | `show rib bgp`, with `\| limit peer <sel>` and the other filters before the view (`\| received`, `\| advertised`, `\| best`) |
| `show bgp adj-rib-in`, `show bgp adj-rib-in pre-policy` | `show rib bgp \| adj-rib-in`, `show rib bgp \| pre-policy` |
| `show rib candidates` | `show rib`, or `show rib \| hidden` |
| `show static`, `show ospf route`, `show isis route` | `show rib static`, `show rib ospf`, `show rib isis` |
| `show nexthop-table`, `show ecmp-groups` | `show rib nexthop`, `show rib \| ecmp` |
| `show policy chain peer <sel>` / `show policy test peer <sel>` | `show policy chain [import\|export] \| limit peer <sel>` / `show policy test ... \| limit peer <sel>` |
| `show interface brief`, `show interface name <n> detail`, `show interface name <n> counters`, `show interface type <t>` | `show interface \| summary`, `show interface \| limit name <n> \| extensive`, `show interface \| limit name <n> \| counters`, `show interface \| limit type <t>` |
| `request interface migrate\|up\|down\|mtu\|mac` (and `ze interface migrate`) | Removed with no replacement. Interface admin state, MTU, MAC address, and migration are declarative through configuration editing and `commit`. |
| `show fleet alarm \| limit <N>` / `show fleet alarm history device <n> \| limit <N>` | `show fleet alarm \| first <N>` / `show fleet alarm history \| limit name <n> \| first <N>` |
| `system memory`, `system sockets tcp`, `system profile heap`, `system goroutines`, `system file-descriptors`, `system update` | the same words after `show` |
| `system platform`, `show system triage` | `show host \| platform`, `show system diagnostics` |
| `interface rate`, `capture interface`, `runtime memory` | `show interface rate`, `show capture interface`, `show runtime memory` |
| `\| display <field>...` | `\| select <field>...` |

The SSH server also takes the bare words `stop`, `restart`, and `reboot`. Each runs the matching command, `request shutdown`, `request restart` or `request reboot`, with the same authorization.

`ze signal` is unaffected as an operator command.

## `show interface` subcommand keywords

`show interface` is answered in-process, and one word after it is an interface NAME or one of its views. `ze show interface`, `ze show interface <name>` and the views read the local kernel with no daemon. Four subcommands go to the daemon: `scan`, `rate`, `pppoe-client`, and `delegated-prefix`.

Display narrowing and detail selection move through the pipe layer (`| limit name <name>`, `| limit type <type>`, and the views `| summary`, `| errors`, `| counters` and `| extensive`):

```bash
ze show interface '|' limit name eth0 '|' extensive
ze show interface '|' limit name eth0 '|' counters
ze show interface '|' limit type ethernet
```

## Commands

```bash
ze config validate config.conf                      # Check a file against the current binary
ze exabgp migrate exabgp.conf                       # Convert an ExaBGP config to Ze syntax
ze config migrate --list                            # List format conversions this binary carries
ze config migrate config.conf                       # Rewrite a current Ze config in set form (stdout)
ze config migrate format hierarchical config.conf   # Rewrite it in hierarchical form
ze config migrate -o new.conf config.conf           # Write to a file
cat config.conf | ze config migrate -               # Read from stdin
```

## See also

- [ExaBGP migration](exabgp-migration) for the wider migration story, including the script bridge.
- [Configuration reference](configuration-reference) for the retired keywords.
- [Command reference](command-reference) for every `ze config` command.
- [In-tree configuration syntax changes](https://github.com/ze-software/ze/blob/main/docs/architecture/config/deprecated-options.md) for the authoritative version.

> Adapted from [main/docs/architecture/config/deprecated-options.md](https://github.com/ze-software/ze/blob/main/docs/architecture/config/deprecated-options.md).
