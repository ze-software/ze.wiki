> **Pre-Alpha.** This page describes behavior that may change.

This is the first page to read if you already run ExaBGP. Ze ships two tools that get most existing setups running with little manual work: a config converter (`ze exabgp migrate`) and an external compatibility wrapper (`ze exabgp plugin`) that runs your existing process scripts unchanged as Ze bus endpoints. Convert the config first, then run your scripts through the wrapper while you decide which ones to port to native Ze plugins.

## Convert the config

```bash
ze exabgp migrate exabgp.conf > ze.conf       # Convert an ExaBGP config
ze exabgp migrate --env exabgp.env            # Convert an ExaBGP INI environment file
ze config validate ze.conf                    # Verify against the YANG schema
```

The same conversions also run read-only through the daemon on every command surface (CLI, SSH, REST, gRPC, MCP, and the web browser):

```text
show exabgp migration config content <base64> [name <file>] [dry-run]
show exabgp migration environment content <base64> [name <file>] [dry-run]
```

Both commands accept padded base64 input up to 195,840 decoded bytes and return the converted configuration text as a blob up to 8 MiB alongside warnings and process diagnostics. The optional `name` is a diagnostic label and never opens a file on the daemon. For `config`, `dry-run` returns diagnostics without converted bytes. For `environment`, `dry-run` reports that the option is unsupported (matching `ze exabgp migrate --env`) and still returns the conversion. Neither command opens a candidate, rewrites files, installs environment values, or starts migrated processes.

Older Ze syntax is upgraded by a separate tool, `ze config migrate`, a chain of named transformations you can list with `ze config migrate --list`. Each one renames one piece of legacy syntax into its current Ze form. The most visible ones rename `neighbor` blocks to `peer`, lift root-level globs into `template { match }`, and rename `template { neighbor }` to `template { group }`. You can read the full list in the in-tree migration guide linked at the bottom.

One automatic change is worth knowing about. The converter adds `prefix { maximum 10000; }` to every address family it touches. ExaBGP has no per-family prefix limit, and Ze refuses a family that has none. That requirement is Ze's own: RFC 4486 defines only the Cease subcode, Maximum Number of Prefixes Reached, that a speaker sends when it ends a session over a limit. 10,000 is a conservative starting point. Edit the value before you go anywhere near a full table peer.

## What the converter writes for you

A neighbor that sends the Software Version capability gets `software-version { encoding legacy; }`, because ExaBGP (and FRR) expect the older length-prefixed framing. Each ExaBGP `process` block becomes an ordinary external bus endpoint under `bus { endpoint <name> { external { run "ze exabgp plugin --family <afi>/<safi> [options] <cmd> [args...]"; } } }`. There is no `exabgp` config root and no per-peer `attach process` block. Instead, the endpoint's `bus` filter (`send { to [...]; }`, `receive { from [...]; allow [...]; }`, and per-message `receive { message <name> { ... } }`) carries its neighbor and event scope, and the wrapper's `run` line always carries explicit `--family` flags for every effective neighbor family alongside `--route-refresh`, `--add-path`, `--encoder`, `--form`, and `--api-endpoint` where applicable. Internal plugins required by the migrated config (`bgp-rib` and `bgp-watchdog`) are declared under `bus { endpoint <name> { internal <name>; } }`.

To preserve ExaBGP's direct per-neighbor route behavior (grouped multi-NLRI batches, attribute-bearing non-unicast withdrawals, repeat announcements, and exit-kept routes) without RIB election or cross-peer re-advertisement, `ze exabgp migrate` writes `rib { to disable; from enable; }` on each migrated script endpoint and on a central `bus { participant /bgp/group/<group>/peer/<name> { rib { to disable; from enable; } } }` entry for every converted peer. Both `to` and `from` default to `enable` when omitted. Peers with `rib { from disable; }` receive nothing from `bgp-rib` or `bgp-adj-rib-in` and have their route refreshes answered directly by the BGP engine from their configured and standing direct routes; direct routes and RIB-selected routes arbitrate shared outbound slots cleanly. Reloads refuse a live `rib to` flip on a running endpoint and re-establish peers whose `rib` settings change.

A static route with `watchdog <name>` becomes `update { watchdog { name <name>; } }`, and one that also says `withdraw` gets `withdraw true`, so it starts withdrawn until the script sends `announce watchdog <name>`, as in ExaBGP.

**Every migrated peer gets an explicit route-exchange policy.** Ze rejects eBGP import and export when the effective direction has no explicit policy (RFC 8212); ExaBGP has no such rule. The converter therefore writes, on every migrated peer (iBGP neighbors and neighbors expanded from templates included):

```text
filter {
    import { final accept; }
    export { final accept; }
}
```

Each peer's warning names RFC 8212. The policies are never placed on the BGP root or a group, so a peer added later does not inherit acceptance because its group holds a migrated peer. This does not exempt the bridge from policy: a hand-written Ze config that runs ExaBGP scripts must state its own policies wherever routes should flow. Review the emitted accepts and narrow them where appropriate. A config that validates has not yet proved that its scripts exchange routes: run it with its scripts against a peer.

A few more values are rewritten rather than copied:

| ExaBGP | What the converter writes |
|---|---|
| `family { all; }` | Every registered family, each with `prefix { maximum 10000; }`, as an omitted `family` block gets. |
| `add-path { ipv4 unicast limit N; }` | `limit { receive N; }` on the add-path family: ExaBGP's limit is the PATHS-LIMIT receive request its OPEN advertises, and it has no send-side limit. A family named without a limit gets no `limit`. |
| A FlowSpec `traffic-class` above 63 (ExaBGP 4.2 and 5.0 accept up to 0xFFFF) | Its six least significant bits as the DSCP, which is how RFC 8955 Section 4.2.2.11 reads the field and how ExaBGP 6.0 decodes it. Ze refuses a DSCP above 63. |

When a documented-difference feature appears (`capability { multi-session; }`, `capability { operational; }`, or a neighbor-level `operational { ... }` block), the converter emits a warning pointing to `docs/exabgp/exabgp-differences.md` and converts the rest of the neighbor: Ze supports neither BGP multi-session nor the OPERATIONAL message.

Any other ExaBGP configuration node that `ze exabgp migrate` does not translate is **refused** rather than dropped silently. A runtime consumption ledger tracks every consumed node in the parsed input tree and fails with the untranslated ExaBGP path, why it was not translated, and how to fix it.

Inherited template `capability`, `family`, and `nexthop` blocks merge keyword by keyword with the neighbor winning on conflict (matching ExaBGP 6.0), and nameless VPLS blocks and repeated FlowSpec route names migrate without loss.

The neighbor qualifiers (`neighbor <ip> local-as <asn> peer-as <asn> announce ...`), which pick one of several sessions to the same address, are read by the bridge and ignored, apart from `family-allowed`. Ze does not support BGP multi-session, so an address names one session and the command goes to it.

### ExaBGP 6.0 receive policy: `as-set`, `tunnel-encapsulation` and `enforce-first-as`

ExaBGP 6.0 added three neighbor leaves that decide what happens to a received route. The converter writes nothing for a value whose effect is Ze's default, writes Ze's own leaf where one gives the same effect, and refuses the config, naming the leaf, for a value it cannot reproduce.

ExaBGP 4.2 and 5.0 have no `enforce-first-as`. If such a config peers with a route server that does not put its own AS first in the path, add `session { enforce-first-as false; }` to that peer by hand.

| ExaBGP line | Migration | Why |
|---|---|---|
| `enforce-first-as true` (the default) | Nothing written. | Ze checks the first AS of the path by default. |
| `enforce-first-as false` | `session { enforce-first-as false; }` on the peer. | The peer accepts a path that does not start with the neighbor's AS. |
| `as-set withdraw` (the default) | Nothing written. | Ze treats every received route whose AS_PATH or AS4_PATH holds an AS_SET or AS_CONFED_SET as withdrawn (RFC 9774 Section 3). |
| `as-set accept` | `session { as-set accept; }` on the peer. | The peer keeps such a route, as the ExaBGP neighbor did. RFC 9774 Section 3 allows it when explicitly configured by the operator; any Ze peer may set the leaf, and a peer without it keeps the RFC's behaviour. Structure and AS 0 checks still apply. |
| `tunnel-encapsulation accept` | Nothing written. | Ze keeps a received Tunnel Encapsulation attribute on every session. |
| `tunnel-encapsulation auto` (the default) | Nothing written. | On an external neighbor ExaBGP drops the attribute and Ze does not yet: a known RFC 9012 Section 11 gap. |
| `tunnel-encapsulation filter` | Refused. | Ze cannot yet drop the attribute from one peer. |

Removing a refused line migrates the peer with Ze's behaviour, which the refusal names.

### ExaBGP 6 behaviours the converter keeps

| ExaBGP | What the converter writes |
|---|---|
| `on-exit keep` or `on-exit withdraw` in a process block | `external { on-exit keep; }` or `external { on-exit withdraw; }` is copied as written. When `on-exit` is omitted, Ze defaults to `withdraw` (or `keep` when `respawn false` is set, and API 4 scripts state `keep` at run time). |
| `shutdown true` on a neighbor | The peer `shutdown {}` container, so the peer stays held down. `request peer <selector> enable` releases it. |
| No `hold-time` | `timer { receive-hold-time 180 }`, the hold time ExaBGP offers by default. Ze's own default is 90. |
| `graceful-restart;` or `graceful-restart 0;` | `graceful-restart { short-lived { restart-time <hold time>; } }`, capped at 4095, which is the Restart Time ExaBGP advertises. Ze's own default is 120. A stated time is written the same way. |
| No `router-id` | `session { router-id <local-address>; }` when `local-address` is IPv4, the identifier ExaBGP sends. With an IPv6, `auto` or absent `local-address` nothing is written, and you must set one: every Ze peer needs it. |
| `md5-ip` that differs from `local-address` | `connection { local { ip <md5-ip>; } }`, because ExaBGP connects from `md5-ip`, with a warning: the peer no longer accepts a connection to `local-address`. A passive neighbor keeps `local-address`. One IPv4 and one IPv6 address is refused unless the neighbor is passive. |
| `next-hop self` on an IPv4 route of an IPv6 neighbor | The `router-id` as the next hop, as ExaBGP sends it. A script is not rewritten: have it announce `next-hop <router-id>`. |
| An IPv4 route with an IPv6 next hop | The Extended Next Hop capability for that family, with one warning per family. RFC 8950 Section 4 forbids sending such a route to a peer that has not agreed to the capability. A config that writes `capability { nexthop disable; }` is refused, as ExaBGP 6.0 refuses it. |
| An IPv6 route with an IPv4 next hop | The next hop written IPv4-mapped, `::ffff:<ipv4>`, as ExaBGP 6.0 sends it. |
| FlowSpec `0x0800` redirect/copy route or API process on a FlowSpec family | `session { flowspec-redirect-next-hop true; }` on the peer. RFC 8955 Section 4 sets FlowSpec `MP_REACH_NLRI` next-hop length to `0` by default (`flowspec-redirect-next-hop false`). Setting it `true` lets Ze carry the 4- or 16-octet redirect target per `draft-simpson-idr-flowspec-redirect-02` Section 3. |
| `auto-flush` | Nothing. ExaBGP has ignored it since 4.0.4, and the migrated peer also sends every route at once. |

The API version a script speaks is set by `environment { exabgp { api { version auto|4|6; } } }`, which is ExaBGP's `exabgp.api.version`. `ze exabgp migrate --env` carries it from an ExaBGP environment file. With `auto`, the default, each wrapper endpoint holds its script to the API of the first command that tells: `neighbor`, `announce`, `withdraw` and the other API 4 words mean API 4, and `peer`, `daemon`, `session`, `system` and `rib` mean API 6. A JSON script reads ExaBGP 6.0 JSON until its version is known, 5.x JSON once held to API 4, and 6.0 JSON once held to API 6. A script can ask with `api version`, and `api version <value>` changes the setting for that wrapper endpoint alone.

## Run your existing scripts through the wrapper

You do not need to rewrite scripts to migrate. The converter writes one external bus endpoint per script. A hand-written config defines a `bus { endpoint <name> }` block that runs `ze exabgp plugin` and scopes its `send` and `receive` filters:

```text
bus {
    endpoint my-script {
        external {
            run "ze exabgp plugin --family ipv4/unicast --encoder json /opt/scripts/my-plugin.py";
        }
        receive {
            from [ /bgp/peer/upstream ];
            allow [ bgp:connected bgp:state bgp:update ];
            message bgp:update {
                tag direction {
                    value [ received ];
                }
            }
        }
        send {
            to [ /bgp/peer/upstream ];
        }
    }
}

bgp {
    peer upstream {
        connection {
            local {
                ip 10.0.0.100;
            }
            remote {
                ip 10.0.0.1;
            }
        }
        session {
            router-id 10.0.0.100;
            asn {
                local 65000;
                remote 65001;
            }
            family {
                ipv4/unicast {
                    prefix {
                        maximum 10000;
                    }
                }
            }
        }
        filter {
            import {
                final accept;
            }
            export {
                final accept;
            }
        }
    }
}
```

`ze exabgp plugin --family <afi>/<safi> <command>` also runs one script standalone on stdin and stdout for hand testing, outside a daemon config. At least one `--family` flag is required: `ze exabgp plugin` refuses to start when `--family` is omitted rather than silently defaulting to `ipv4/unicast`.

In `ze_bgp` builds, live `ze exabgp plugin` endpoints automatically negotiate `base64` wire event transport (`bgp plugin format base64`) whenever the script receives UPDATEs. BGP UPDATEs travel as positional space-delimited `upd` lines carrying the base64 wire body directly, while lower-frequency session events (`state`, `negotiated`, `open`, `notification`, `keepalive`, `refresh`) stay JSON. Non-`ze_bgp` builds and standalone mode continue using JSON/full format. Unencodable subscribed events log a once-per-type warning under `doctor-exabgp-unencodable-event`.

### Several processes, text output, endpoint names, and per-peer filters

A converted configuration carries every ExaBGP `process` block as its own `bus { endpoint <name> }` entry, and Ze's process manager starts one wrapper endpoint per block. A process block with no `run` is refused.

Every endpoint name must satisfy `^[a-zA-Z0-9][a-zA-Z0-9-]{0,63}$`. Valid names stay unchanged. Any other name is sanitized deterministically: characters outside `[a-zA-Z0-9-]` (including `_` and `.`) become `-`, leading hyphens are stripped (falling back to `p` if nothing remains), and the result is truncated to 64 characters. If two names collide, Ze appends `-2`, `-3`, and so on while keeping the total length within 64 characters, and prints a warning naming both the original ExaBGP process name and the new endpoint name.

```text
bus {
    endpoint public {
        external {
            run "ze exabgp plugin --family ipv4/unicast ./run/public.py";
        }
        rib {
            to disable;
            from enable;
        }
        receive {
            from [ /bgp/group/default/peer/peer-1 ];
            allow [ bgp:update ];
        }
        send {
            to [ /bgp/group/default/peer/peer-1 ];
        }
    }
    endpoint private {
        external {
            run "ze exabgp plugin --family ipv4/unicast ./run/private.py";
            respawn false;
            on-exit keep;
        }
        rib {
            to disable;
            from enable;
        }
        receive {
            from [ none ];
        }
        send {
            to [ /bgp/group/default/peer/peer-2 ];
        }
    }
}
```

| Setting | Effect |
|---|---|
| `--family <afi>/<safi>` (required, repeatable) | Declares the address families the wrapper negotiates and translates; omitting `--family` is refused at startup. |
| `--encoder json` (or omitted for text) | Selects JSON output or ExaBGP's line format (`neighbor 127.0.0.1 receive update announced ...`). |
| `rib { to enable\|disable; from enable\|disable; }` | Controls whether routes flow to or from `bgp-rib` (both default to `enable`). `to disable` delivers script routes directly to peers without RIB election; `from disable` on a peer isolates it from `bgp-rib` and `bgp-adj-rib-in`. |
| `receive` omitted | The endpoint receives events from all matching peers. |
| `receive { from [...]; allow [...]; message ... }` | Restricts which peers, bus message types (`bgp:update`, `bgp:state`, `bgp:open`, `bgp:negotiated`, `bgp:fsm`, `bgp:signal`, and so on), and directions reach the script. |
| `receive { from [ none ]; }` | Delivers no events to the script. |
| `send { to [...]; }` | Restricts which peers the script can send route commands to (and scopes `status`, `show neighbor`, and `peer show`). |
| `external { respawn false; }` | Keeps a script stopped after it exits. By default, Ze's process manager restarts it (up to 5 restarts in 60 seconds and 20 per daemon lifetime). |
| `external { on-exit keep\|withdraw; }` | Sets whether routes originated by the endpoint stay advertised (`keep`) or are withdrawn (`withdraw`) on exit. Defaults to `withdraw` (or `keep` when `respawn false` is set and `on-exit` is omitted). |

Each script gets its own `done` for every command it writes, and `disable-ack` silences that script alone. A line with no `neighbor <ip>` in front of it goes to every peer in the endpoint's `send` scope.

### Commands the bridge answers

Route commands (`announce`, `withdraw`) are translated and acknowledged only after the route is flushed to the wire. They may name their peers in the API 4 form, `neighbor <ip> announce ...`, or the API 6 form, `peer <selector> announce ...`. An announce carrying an attribute Ze cannot encode is refused by name rather than sent without it; `atomic-aggregate`, `aggregator`, `originator-id`, `cluster-list` and `aigp` are carried. Migrated ExaBGP scripts running through a verified `ze exabgp plugin` endpoint can also originate `AS_SET` segments (`as-path ( ... )`, `as-path [ ... ] ( ... )`) under the RFC 9774 Section 3 operator transition exemption via a daemon-side process grant, while Ze's own CLI, API, config, relayed routes, and arbitrary external plugins remain refused naming RFC 9774 Section 3.

An `announce eor` becomes `update text nlri eor` or `mp <family> eor`. One that arrives during Ze's initial sync is held in the peer's forward queue and written after the routes already queued, never dropped, and with `manual-eor true` it is the only marker that peer receives, as in ExaBGP. Explicit `announce eor` also sends a marker after initial sync.

These other commands are answered, each in its API 4 spelling and, where ExaBGP 6.0 has one, its API 6 spelling:

| API 4 | API 6 | What Ze does |
|---|---|---|
| `show neighbor [<ip>] [summary\|extensive\|configuration] [json]` | `peer [<selector>] show [summary\|extensive\|configuration]` | Inspects peers admitted by the endpoint's bus grant (`send { to [ ... ]; }`). API 4 uses the ExaBGP 5.0.15 profile; API 6 returns the ExaBGP 6.0 JSON array (including `DISABLED` vs `IDLE`, message and validated prefix counts, and authorized configured-only static peers). `configuration` omits authentication secrets. Standalone stdin/stdout mode refuses it with the bus-endpoint fix. |
| `clear adj-rib in`, `clear adj-rib out`, `flush adj-rib out` | `rib clear in`, `rib clear out`, `rib flush out` | `clear bgp rib in`, `clear bgp rib advertised`, `clear bgp rib out` for the script's peers |
| `announce watchdog <name>`, `withdraw watchdog <name>` | | `request bgp watchdog announce <name>`, `request bgp watchdog withdraw <name>` |
| `neighbor <ip> teardown [<code>] [<subcode>] [<text>]` | `peer <ip> teardown ...` | `request peer <ip> notify <code> <subcode> hex <data>`, with the Data field ExaBGP would send, octet for octet. No number is Cease, Administrative Shutdown. |
| `neighbor <ip> disable [<text>]`, `neighbor <ip> enable` | `peer <ip> disable ...`, `peer <ip> enable` | `request peer <ip> disable [<text>]`, `request peer <ip> enable` |
| `create neighbor ...`, `delete neighbor ...` | `peer create ...`, `peer delete ...` | A peer that lives in the running daemon only, as in ExaBGP; grants send access to the creating endpoint and any endpoints named via `--api-endpoint` |
| `shutdown` | `daemon shutdown` | `request shutdown` |
| `status` | `daemon status` | Answered by the wrapper endpoint, reporting its own PID, uptime, and authorized peers (scoped by `send { to [ ... ]; }`). `ze exabgp plugin` run standalone refuses it |
| `ping [text]` | `session ping` | Answered by the bridge |
| `enable-ack`, `disable-ack`, `silence-ack` | `session ack enable`, `session ack disable`, `session ack silence` | Answered by the bridge, for that script only |
| `api version [<value>]` | | Answered by the bridge |
| `group start`, `group end`, `group <command> ; <command>` | | The routes between start and end are held, then sent as one set |
| `help` | `system help` | Passed to Ze |

The bridge refuses any other line by name, `operational` included, and sends nothing for it.

Events use ExaBGP's own JSON spelling: attribute 9 is `originator-id`, an AS path can be read as a set or a sequence, an IPv4 route with an IPv6 next hop carries the right address, and events name the local end of the session.

The bridge is tested against ExaBGP's own suite: the upstream `qa/api` scripts and encoding cases run against Ze.

The bridge translates Ze events into ExaBGP JSON in one direction, and ExaBGP text commands into Ze commands in the other. Your script does not know it is talking to Ze. After each batch of route commands, the bridge sends `request peer <selector> flush` once for each selector the batch reached, and answers `done` only when the flush is complete, so a script never reads `done` for a route that is still queued.

## A practical workflow

The shortest path that works is six steps.

1. `ze exabgp migrate exabgp.conf > new.conf` to write the converted file, and read the stderr for any capability word it could not carry.
2. `ze config validate new.conf` to check the result.
3. Read every `prefix { maximum }` line and adjust to your real route counts.
4. `ze config validate new.conf`.
5. Read each `bus { endpoint <name> }` block: its `external { run ... }` command, `respawn` and `on-exit` settings, and the `receive` and `send` filters that control which peers and events reach the script.
6. Start Ze, watch the sessions come up, and only then start porting plugins.

Port plugins to native Ze when you actually need something the bridge does not give you: RPKI events, the cache commands, the commit workflow, or the lower-latency in-process Go SDK. The bridge has measurable overhead and an extra translation surface, but it is honest about what it does and it is the cheapest way to keep production moving while you migrate.

## See also

- [Quick start](quick-start) for the rest of the first-peer-up flow.
- [BGP peers](peers) for the configuration reference once you are off ExaBGP syntax.
- [ExaBGP Migration Walkthrough](exabgp-migration-walkthrough) for a complete worked example.

> Adapted from [main/docs/exabgp/exabgp-migration.md](https://github.com/ze-software/ze/blob/main/docs/exabgp/exabgp-migration.md), [main/docs/config-migration.md](https://github.com/ze-software/ze/blob/main/docs/config-migration.md), and [main/docs/exabgp/exabgp-differences.md](https://github.com/ze-software/ze/blob/main/docs/exabgp/exabgp-differences.md).
