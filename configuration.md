> **Pre-Alpha.** This section describes behavior that may change.

This is the configuration section. Read [Overview](overview) first if you have not edited a Ze config before. Everything else here can be reached out of order.

A keyword Ze no longer accepts is refused at parse, and the error names its replacement: `plugin`, `attach`, `process`, and `exabgp` are retired in favor of `bus { endpoint <name>; participant <path>; hub; }` at the root and `bus { send; receive; }` on participants, and `certificate-fingerprint` is now `ca <pki-ca-name>`. The full list is in [Deprecated options](deprecated-options) and [Configuration reference](configuration-reference#retired-keywords).

At startup, Ze parses the `bus` and `environment` blocks in a first pass (`ze:first-pass`) so external plugins declared under `bus { endpoint ... }` can load and register their YANG schemas before the rest of the configuration tree is parsed and validated.

Registered defaults run without needing explicit config lines. Use `show config running | implied`, `show config source | implied`, or `show config dump | implied` (and `show | implied` inside the editor) to display auto-loaded endpoints, default bus wiring, and auto-inserted filter chain members alongside what you wrote.

Ze accepts one syntax and converts no old one. `ze config migrate [format set|hierarchical] <file>` only rewrites a current config between the set form (the default) and the hierarchical form, hashing plaintext passwords on the way. A config in an older Ze syntax is refused as a parse error, never rewritten. ExaBGP configs go through `ze exabgp migrate` instead ([ExaBGP migration](exabgp-migration)).

A value the schema does not accept is refused the same way wherever it is written: a config file, `ze start`, a reload, the editor, the web, REST, gRPC and gNMI. The refusal names the setting's full path and the value, lists what the leaf accepts, proposes the closest value when one is close, and ends with the exact line that fixes it. A range gives its bounds and a pattern its format in words, never a regular expression:

```text
line 18: bgp peer peer1 session capability route-refresh: "requre" is not an accepted value (did you mean require?)
route-refresh accepts only these values:
  enable   Advertise the capability; no enforcement
  disable  Do not advertise the capability; no enforcement
  require  Advertise the capability; refuse the session when the peer does not offer it
  refuse   Do not advertise the capability; refuse the session when the peer offers it
fix: route-refresh require;
```

A reload that refuses a config reports `reload error: reload: config validation failed: ...` with the same text, and the daemon keeps the config it runs. The editor's form of the refusal, with a `set` to type, is in [Editor Workflow](editor-workflow#refused-values).

In the editor, `commit` always takes a subcommand: `commit now`, `commit now force`, `commit confirmed <N>` (optionally `force`), `commit accept`, `commit abort`, or `commit verify`. A bare `commit` is refused with that list, so a typo never applies a configuration. See [Editor Workflow](editor-workflow).

Route policy has one shape: filters are defined in the top-level `policy { }` block and attached per direction with `filter { import { filters [ ... ]; final accept; } }` at bgp, group or peer level. An EBGP peer with no policy in a direction rejects announcements in that direction (RFC 8212). See [Route Policy](route-policy).

## Pages

- [Overview](overview). How config works in Ze: YANG-modeled, atomic commits, draft sessions per user, hot reload.
- [YANG Model](yang-model). Where the schemas live, how paths map, and what the validators enforce.
- [Editor Workflow](editor-workflow). Edit, compare, commit, rollback, and commit confirmed.
- [Archive and Rollback](archive-and-rollback). Revisions, archive destinations, manual and scheduled archives.
- [System](system). Host identity, users, SSH, listeners, logging, DNS.
- [Interfaces](configuration-interfaces). Netlink-driven interface management, addressing, DHCP, bridges, mirroring.
- [FIB](fib). The `bgp-rib` -> `sysrib` -> `fib-kernel` pipeline and best-path selection.
- [RPKI](rpki). RTR cache servers, VRP validation, fail-open timeouts.
- [Fleet](fleet). Multi-instance management over TLS.
- [Telemetry](telemetry). Prometheus metrics endpoint.
- [Authorization](authorization). Profile-based command authorization.
- [Address Groups](address-groups). Named lists of addresses, ports and interfaces under `policy`, written `@name` where they are used.
- [Static Routes](static-routes). Static routes, named routing tables and `routing { rule }` entries.
- [Source Access Lists](source-access-lists). Which client addresses each service accepts.
- [Containers](containers). OCI containers that Ze runs under `container { instance }`.
- [BGP](configuration-bgp). Peers, families, capabilities, and the rest of the BGP subtree.

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
