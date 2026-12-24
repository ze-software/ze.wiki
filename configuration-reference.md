> **Pre-Alpha.** This page describes behavior that may change.

The exact shape of every configuration field in Ze lives in the YANG schemas themselves, not in a separately-maintained reference. The schemas are the code, and `ze schema show` prints them verbatim. This page is the index of the sources you read when you need the exact answer.

## Where the answers live

**The YANG schemas.** Each component and plugin keeps its schema in a `yang/` directory beside its code: `main/internal/component/bgp/yang/`, `main/internal/component/bgp/plugins/*/yang/`, `main/internal/component/iface/yang/`, and so on. Read them directly for the exact type, default, and validation rule for a leaf.

**`ze schema show`.** Runtime introspection reads from the same schemas the daemon uses. `ze schema list` gives you every registered module; `ze schema show <module>` prints the full YANG content of one.

```bash
ze schema list
ze schema show ze-bgp-conf
ze schema methods ze-bgp-conf        # All RPCs with parameters
```

See [Introspection](introspection) for the full set of schema discovery commands.

**The in-tree guide.** `main/docs/guide/configuration.md` is the hand-written version of the same material. It covers the common cases well. It is not exhaustive, but it is the fastest path to an answer for the common questions.

## Retired keywords

Ze accepts one spelling for each field and rewrites no file for you. A keyword Ze used to accept is refused as an unknown field, and the parse error names what to write instead: `unknown field in <block>: plugin (plugin is retired: write ... instead) (line N)`. The retired keywords today:

| Retired | Write instead |
|---------|---------------|
| `plugin { ... }` | `bus { endpoint <name> { internal <plugin>; } }` or `bus { endpoint <name> { external { run "..."; } } }` |
| `attach { ... }` on a peer or group | Participant `bus { send { to [ ... ]; } receive { from [ ... ]; } }` (or `bus { participant <path> { ... } }`) |
| `process <name> { ... }` inside a peer or group | `bus { endpoint <name> { ... } }` and a participant `bus { send { ... } receive { ... } }` block |
| `exabgp { ... }` | `bus { endpoint <name> { external { run "ze exabgp plugin ..."; } } }` |
| `bgp-epe { ... }` | `bgp { epe { ... } }` |
| `bgp-ls-export { ... }` | `bgp { ls-export { ... } }` |
| `admin-distance` | `distance`, inside `rib { distance { ... } }`, which declares every protocol |
| `certificate-fingerprint` | `ca <pki-ca-name>` on `bus { hub { client ... } }`, naming the certificate authority root exported from the hub |

`session { next-hop }` is also removed. Rewrite BGP next hops with a policy statement that the export filter chain names: `policy { statement <name> { rule <rule> { set { next-hop self; } action continue; } } }`. The values are `self`, `unchanged`, `auto` or an IP address.

`ze config migrate` does not convert old syntax either. It rewrites a current config between the set form (the default) and the hierarchical form (`ze config migrate format hierarchical <file>`), hashing plaintext passwords. ExaBGP configs go through `ze exabgp migrate`.

## Unified bus configuration

Plugins, external programs, and hub transport live under top-level `bus { }`. Every configured participant automatically sends and receives the messages it registered for. Write a participant `bus { send; receive; }` block only to override defaults.

```text
bus {
    endpoint rib {
        internal bgp-rib;
        process in-daemon;
    }
    endpoint my-plugin {
        external {
            run "/path/to/binary";
            respawn true;
            timeout 30s;
            on-exit withdraw;
        }
        encoding json;
        delivery-queue-max 4096;
        receive {
            allow [ bgp:update bgp:state ];
            message bgp:update {
                tag direction { value [ received ]; }
            }
        }
        send {
            allow [ bgp:update ];
        }
    }
    participant /bgp/peer/transit-a {
        send {
            to [ /bus/endpoint/rib /bus/endpoint/my-plugin ];
        }
    }
    hub {
        history {
            interval 60;
            retention-days 7;
        }
        alarms {
            offline-delay 300;
            resource-cpu-percent 90;
        }
        audit {
            max-entries 10000;
        }
    }
}
```

`internal <plugin>` runs a compiled-in plugin in-process by default (`process in-daemon;`), or forked over TLS connect-back (`process separate;`). `internal` and `external` are mutually exclusive. Message names have no direction in them: `bgp:update-received` is refused, and the `direction` tag above keeps only the UPDATEs a peer sent. Fleet hub `history`, `alarms`, and `audit` blocks are Experimental and post-release.

Run `show | implied` in the config editor or `show config running | implied` to display registered bus defaults and auto-inserted filters beside written configuration.

## Policy, routing tables, containers and instances

| Block | What it holds |
|-------|---------------|
| `policy { address-group \| port-group \| interface-group \| mark-group \| mac-group <name> { ... } }` | Named lists, written `@<name>` where a firewall term, a policy route or a service access list accepts one. See [Address Groups](address-groups) |
| `policy { statement <name> { rule <rule> { when { ... } set { ... } action accept; } default continue; } }` | A route filter that a `filter` chain names. Every rule needs an `action`: `accept`, `deny`, `next` or `continue`. See [Route Policy](route-policy) |
| `routing { table <name> { id <n>; static { ... } } }` | A named kernel routing table and its static routes. `id` is mandatory. See [Static Routes](static-routes) |
| `routing { rule <name> { priority; family; mark; table; } }` | A rule that sends packets with a firewall mark to a named table. The four leaves are mandatory. Kernel data plane only |
| `container { instance <name> { image <ref>; } network <name> { ... } }` | OCI containers that Ze runs, and their bridge networks. Linux only, and Ze must run as root. See [Containers](containers) |
| `network { instance <name> { ... } }` | Network instances (VRFs). The schema has the block, but this version refuses every entry: only the built-in `default` instance runs |

## Data-plane backend selectors

Subsystems that program the data plane select `kernel` (the default on Linux) or `vpp`:

```text
interface {
    backend kernel;
}
firewall {
    backend kernel;
}
traffic {
    control {
        backend kernel;
    }
}
```

The kernel data plane ships in the first release. VPP works in the codebase but is not supported in the first release.

## Shapes worth knowing

A few BGP and subsystem leaves whose shape is easy to get wrong. The BGP YANG source is `main/internal/component/bgp/yang/ze-bgp-conf.yang`.

| Path | Shape | Notes |
|------|-------|-------|
| `timer { delay-open N; }` | 0 to 240 seconds, default 0 | RFC 4271 DelayOpen. A peer OPEN ends the wait early. 0 sends OPEN at once |
| `behavior { op-queue-size N; }` | 1 to 2000000 operations | Maximum queued operations per peer. Defaults to max(10000, largest family prefix maximum) |
| `capability { route-refresh <mode>; }` | `enable`, `disable`, `require`, `refuse` | Absent means not advertised. `require` refuses a session whose peer does not offer it, `refuse` one whose peer does |
| `capability { extended-message <mode>; }` | same four modes | RFC 8654 |
| `capability { graceful-restart { short-lived { restart-time 120; family { ... } } long-lived { family { <afi/safi> <stale-time>; } } } }` | `restart-time` 0..4095s, `stale-time` 0..16777215s | RFC 4724 (code 64) and RFC 9494 (code 71) split into `short-lived` and `long-lived` |
| `add-path { ... limit { receive N; } }` | 1 to 65535 | PATHS-LIMIT for received paths |
| `session { accept-origin-validation-state; send-origin-validation-state; }` | boolean, default `false` | RFC 8097 Origin Validation State extended community (0x43/0x00) on EBGP peers. Always active on IBGP |
| `srv6-sid-resolvability { ignore; family <afi/safi> { ignore; } }` | boolean, default strict (`false`) | RFC 9252 SRv6 Service SID reachability check before best-path selection at `bgp`, `group`, or `peer` level |
| `bgp { pre-policy-rib { maximum-paths; maximum-wire-bytes; peer <name> { family [ ... ]; } } }` | defaults 32768 paths, 33554432 bytes | Opt-in pre-import Adj-RIB-In retention inspected by `show rib bgp \| pre-policy` |
| `bgp { epe { ... } }` and `bgp { ls-export { ... } }` | containers under `bgp` | Replace retired top-level `bgp-epe` and `bgp-ls-export` blocks |
| `policy { statement <name> { rule <rule> { set { next-hop self\|unchanged\|auto\|<ip>; } action <action>; } } }` | IPv4/IPv6 address or export-only `self`, `unchanged`, `auto` | Replaces `session { next-hop }`. On import chains, active `set { as-path-prepend }` is refused for `rs-client` peers (RFC 7947) and peers with `session { asn { local-options } }` `no-prepend` |
| `filter { import { filters [ ... ]; final accept; } }` | per direction, at bgp, group or peer level | Each configured direction needs its own `final accept` or `final deny`. Filters live in top-level `policy { }`. An EBGP peer with no policy in a direction rejects announcements (RFC 8212) |
| `fib { dummy { } }` | presence container | Holds selected system RIB routes in memory and programs no forwarding table (`show fib dummy`) |
| `system { authorization { login-service <name> { service [ ... ]; } } }` | named set of login doors | Restricts which login surfaces (SSH, web, REST, gRPC, MCP) a user account or RADIUS user may access |
| `vpn { ipsec { esp-group <name> { life-bytes; life-packets; } } }` | `life-bytes` 0 or >=65536, `life-packets` 0 or >=100 | Child SA volume rekey and expiry ceilings per direction (kernel dataplane only) |
| `traffic { usage { enabled; interfaces { interface <name> { track-ip; } } } }` | boolean + interface list | Per-interface eBPF TCX byte accounting (`show traffic usage`) |
| `flow-export { conntrack { recent-flow-ring N; } }` | 64 to 65536, default 4096 | Bounded ring feeding `show flow recent` and on-box DDoS characterization |
| `environment { web { ui-mode finder\|workbench; certificate <pki-name>; } backup { directory <abs-path>; } }` | `ui-mode` default `finder`, absolute backup path | Web UI mode, PKI store certificate for HTTPS, and private backup workspace folder |

In the editor, a bare `commit` is refused: write `commit now`, `commit now force`, `commit confirmed <N> [force]`, `commit accept`, `commit abort`, or `commit verify` ([Editor Workflow](editor-workflow)).

## See also

- [Configuration overview](overview) for the model and the commit workflow.
- [YANG model](yang-model) for how the schemas drive every surface.
- [BGP peers](peers) for the per-peer reference.
- [Introspection](introspection) for the schema discovery commands.
- [In-tree configuration guide](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md) for the hand-written long form.

> Adapted from [main/docs/config-reference.md](https://github.com/ze-software/ze/blob/main/docs/config-reference.md) and [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
