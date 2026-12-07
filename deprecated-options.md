> **Pre-Alpha.** This page describes behavior that may change.

Ze has not shipped a release, so there is no deprecation lifecycle for its config syntax and no tool that rewrites an older form of it. When the syntax changes, the configurations in the repository are converted in the same change, and no other file written in the old form exists to convert.

`ze config migrate` no longer rewrites old Ze syntax: its built-in transformations, the start-up evolution path and the editor and loader migration hooks were removed. What it keeps is form conversion. It reads a current config in either form and writes it in the set or hierarchical form, with plaintext passwords hashed.

A config file records the schema stamp of the release that wrote it, and recovery after a downgrade chooses the newest rollback file that the running binary can parse.

## Compatibility rules

| Case | What Ze does |
|---|---|
| Current config | `ze config validate <file>` checks it directly. |
| Older pre-release Ze syntax (`neighbor`, root-level peer globs, `template { neighbor }`, and the rest) | The parse fails, naming the line and the unknown keyword. Edit the file to the current syntax. |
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
| `bgp summary`, `show bgp summary`, `bgp health`, `bgp monitor` | `show bgp` (or `show bgp \| summary`), `show bgp health`, `monitor bgp` |
| `show bgp peer list` | `show bgp peer` |
| `show bgp peer <sel> detail`, `capabilities`, `statistics` | `show bgp peer \| limit peer <sel> \| extensive` (or `\| capabilities`, `\| statistics`, `\| session-facts`) |
| `show bgp peer <sel> history` / `show bgp peer <sel> rib` | `show bgp peer history \| limit peer <sel>` / `show bgp peer rib \| limit peer <sel>` |
| `show bgp rib received count`, `show bgp rib \| peer <sel>` | `show bgp rib \| received \| count`, `show bgp rib \| limit peer <sel>` (all RIB scope, filter, and reducer keywords are pipe operations only; argument form is refused with the pipe form as fix) |
| `show policy chain peer <sel>` / `show policy test peer <sel>` | `show policy chain [import\|export] \| limit peer <sel>` / `show policy test ... \| limit peer <sel>` |
| `show interface name <n> detail`, `show interface name <n> counters`, `show interface type <t>` | `show interface \| limit name <n> \| extensive`, `show interface counters \| limit name <n>`, `show interface \| limit type <t>` |
| `request interface migrate\|up\|down\|mtu\|mac` (and `ze interface migrate`) | Removed with no replacement. Interface admin state, MTU, MAC address, and migration are declarative through configuration editing and `commit`. |
| `show fleet alarm \| limit <N>` / `show fleet alarm history device <n> \| limit <N>` | `show fleet alarm \| first <N>` / `show fleet alarm history \| limit name <n> \| first <N>` |
| `system memory`, `system platform`, `system sockets tcp`, `system profile heap`, `system goroutines summary`, `system file-descriptors summary`, `system update` | the same words after `show` |
| `interface rate`, `capture interface`, `runtime memory` | `show interface rate`, `show capture interface`, `show runtime memory` |

`stop`, `restart`, and `reboot` are the exception. The SSH exec middleware intercepts those three lifecycle verbs before the dispatcher, so they stay spelled exactly as they are. Rewriting them verb-first routes them to a dispatcher that holds no such key.

`ze signal` is unaffected as an operator command. Its subcommands now send the verb-first spelling under the hood.

## `show interface` subcommand keywords

`show interface` is a local, in-process handler registered at two words, and its own argument is an interface NAME. Every subcommand below it goes to the daemon: `brief`, `scan`, `counters`, `errors`, `rate`, `pppoe-client`, and `delegated-prefix`. Only the bare `ze show interface` and `ze show interface <name>` are answered in-process. Before this rule existed, subcommands reached the local handler and were read as interface names, so `ze show interface brief` looked for an interface called `brief`.

Display narrowing and detail selection move through the pipe layer (`| limit name <name>`, `| limit type <type>`, and `| extensive`):

```bash
ze cli -c "show interface | limit name eth0 | extensive"
ze cli -c "show interface counters | limit name eth0"
ze cli -c "show interface | limit type ethernet"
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
