> **Pre-Alpha.** This page describes behavior that may change. Not for production use.

A complete worked migration of a non-trivial ExaBGP setup to Ze. The scenario: an existing ExaBGP deployment with two eBGP sessions, a Python process script for programmatic route injection, and a watchdog setup for deferred announcements. The goal: run the same workload on Ze without rewriting the Python script.

The migration goes in three passes. Convert the config, run the existing script through the bridge, and only then port the script to a native Ze plugin once the rest is stable.

## Starting point: the ExaBGP config

```text
# exabgp.conf (ExaBGP 4 and later syntax)
process inject-routes {
    run /opt/scripts/inject.py;
    encoder json;
}

neighbor 10.0.0.1 {
    router-id 10.0.0.100;
    local-address 10.0.0.100;
    local-as 65000;
    peer-as 65001;
    hold-time 90;

    family {
        ipv4 unicast;
    }

    api {
        processes [ inject-routes ];
        receive {
            parsed;
            update;
        }
    }

    static {
        route 192.0.2.0/24 next-hop self;
    }
}

neighbor 10.0.0.2 {
    router-id 10.0.0.100;
    local-address 10.0.0.100;
    local-as 65000;
    peer-as 65002;
    hold-time 90;

    family {
        ipv4 unicast;
    }

    api {
        processes [ inject-routes ];
        receive {
            parsed;
            update;
        }
    }
}
```

A standard ExaBGP setup: two peers, one process script bound to both, one static route. The `receive { parsed; update; }` block sits in each neighbor's `api` block, where ExaBGP 4 and later read it; ExaBGP 3 put it inside `process`. The script reads JSON events from stdin and writes text commands to stdout.

## Pass 1: convert the config

```bash
ze exabgp migrate exabgp.conf > ze.conf
ze config validate ze.conf
```

The converter renames `neighbor` to `peer`, converts the `api` blocks and the static routes, and writes the result to stdout. It reports on stderr:

```text
warning: peer peer-1: added explicit import and export final accept policies to preserve ExaBGP route-exchange intent under RFC 8212
warning: peer peer-2: added explicit import and export final accept policies to preserve ExaBGP route-exchange intent under RFC 8212
info: RIB plugin injected (required for GR, route-refresh, and a process's routes kept across sessions)
process:inject-routes:/opt/scripts/inject.py
```

Documented-difference settings (`multi-session` and `operational`, including neighbor-level `operational` blocks) emit a warning pointing to `docs/exabgp/exabgp-differences.md` while converting the rest. Any other untranslated ExaBGP setting is refused by the migration consumption ledger with its ExaBGP path, reason, and fix.

This is the whole of `ze.conf`, as the migrator prints it:

```text
bus {
    endpoint bgp-rib {
        internal bgp-rib;
    }
    endpoint bgp-watchdog {
        internal bgp-watchdog;
    }
    endpoint inject-routes {
        external {
            run "ze exabgp plugin --family ipv4/unicast --encoder json --form receive-parsed /opt/scripts/inject.py";
        }
        rib {
            to disable;
            from enable;
        }
        receive {
            from [ /bgp/group/default/peer/peer-1 /bgp/group/default/peer/peer-2 ];
            allow [ bgp:update ];
            message bgp:update {
                tag direction {
                    value [ received ];
                }
            }
        }
        send {
            to [ /bgp/group/default/peer/peer-1 /bgp/group/default/peer/peer-2 ];
        }
    }
    participant /bgp/group/default/peer/peer-1 {
        rib {
            to disable;
            from enable;
        }
    }
    participant /bgp/group/default/peer/peer-2 {
        rib {
            to disable;
            from enable;
        }
    }
}
bgp {
    group default {
        peer peer-1 {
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
                capability {
                    extended-message enable;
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
            timer {
                receive-hold-time 90;
            }
            update {
                attribute {
                    next-hop self;
                    origin igp;
                }
                nlri {
                    ipv4/unicast add 192.0.2.0/24;
                }
            }
        }
        peer peer-2 {
            connection {
                local {
                    ip 10.0.0.100;
                }
                remote {
                    ip 10.0.0.2;
                }
            }
            session {
                router-id 10.0.0.100;
                asn {
                    local 65000;
                    remote 65002;
                }
                capability {
                    extended-message enable;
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
            timer {
                receive-hold-time 90;
            }
        }
    }
}
```

What changed:

- The ExaBGP process moved to an external bus endpoint under `bus { endpoint inject-routes { external { run "ze exabgp plugin ..."; } } }`. The wrapper `run` line carries explicit `--family ipv4/unicast` (required by `ze exabgp plugin`), `--encoder json`, and `--form receive-parsed`. Each neighbor that bound the process was compiled into the endpoint's `receive` and `send` bus filters, so the script receives only incoming `bgp:update` events from `peer-1` and `peer-2` and can send commands (and inspect neighbors via `show neighbor` / `peer show`) only for those two peers.
- Both the migrated script endpoint and each converted peer's central `bus { participant }` entry carry `rib { to disable; from enable; }` so migrated script routes go directly to peers without RIB election or cross-peer re-advertisement, preserving ExaBGP grouping, attribute-bearing withdrawals, and `on-exit keep|withdraw` behavior.
- The migrator added two internal bus endpoints: `bgp-rib` and `bgp-watchdog` (which serves `announce watchdog` and `withdraw watchdog` commands). Neither requires a per-peer attachment block.
- Every peer sits in `group default` and is named `peer-1`, `peer-2`, in the order of the `neighbor` blocks. The address and the AS numbers moved under `connection { remote { ip ... } }` and `session { asn { ... } }`.
- `router-id` sits under each peer's `session`.
- The static route became an `update { }` block under `peer-1`.
- Every family got `prefix { maximum 10000; }` (the migrator's default), and every peer got `capability { extended-message enable }`, because ExaBGP always offers Extended Message.
- Every peer got `filter { import { final accept } export { final accept } }`. Ze exchanges no routes with an eBGP peer whose direction has no explicit policy (RFC 8212), while ExaBGP sends and accepts everything, so the migrator states ExaBGP's intent on each peer (iBGP ones too), with one warning per peer. The policies sit on the peer, never on the group, so a peer you add to `group default` later does not inherit them. Replace them with narrower policies where you want filtering.
- `hold-time 90` became `timer { receive-hold-time 90 }`. A neighbor that states no `hold-time` gets 180, the value ExaBGP offers by default.

`ze config validate ze.conf` accepts the file, with the warnings it gives for any config that sets no global `local-as` and no RFC 9234 role.

**The prefix limit needs attention.** 10,000 is a conservative default. If `peer-1` is a full-table peer, raise it to 1,000,000 or more. If it is a single-route customer, lower it to what you expect.

## Pass 2: run the script through the wrapper

The `ze exabgp plugin` external bus endpoint translates between Ze bus events (delivered automatically in `base64` wire format on `ze_bgp` builds) and ExaBGP JSON in one direction, and between ExaBGP text commands and Ze commands in the other. The Python script does not know it is talking to Ze.

Start the daemon:

```bash
ze init
ze start ze.conf
```

Watch the peers come up:

```bash
ze show bgp peer
ze monitor bgp
```

If both peers are `established`, the session side is working. `ze show bgp peer peer-1` shows one peer, and the views `'|' capabilities` and `'|' statistics` give its negotiated capabilities and its message counters. The quotes stop the shell from taking the pipe.

Watch the events Ze produces for a peer:

```bash
ze monitor event '|' limit peer peer-1 '|' limit event update
```

This is Ze's own event stream, before the wrapper translates it. The script reads the same events in ExaBGP's JSON envelope, with ExaBGP's field names.

If the script writes route commands to stdout, check that they reached the peer:

```bash
ze show rib bgp '|' limit peer peer-1 '|' advertised
```

## Known divergences

A few things you will meet on the way. Most are documented on the [ExaBGP migration](exabgp-migration) page and in the in-tree [exabgp-differences.md](https://github.com/ze-software/ze/blob/main/docs/exabgp/exabgp-differences.md).

- **Neighbor qualifiers.** ExaBGP accepts `neighbor <ip> local-as <asn> peer-as <asn> announce ...` to pick one of several sessions to the same address. The bridge reads the qualifiers and, apart from `family-allowed`, ignores them: an address names one session in Ze, so the command goes to that session.
- **Multi-session and operational.** Ze supports neither BGP multi-session nor the OPERATIONAL message. The migrator drops `multi-session` and `operational` from a capability block with one warning per peer, and converts the rest.

None of these block migration in practice.

## Pass 3: port the script to native Ze

Once the setup is stable with the bridge, you can port the script to a native Ze plugin when you actually need the reasons to do so. The reasons:

- **Performance.** The bridge translates between two JSON dialects on every event. A native plugin skips the translation.
- **Access to RPKI events.** If the script should react to RPKI validation results, the bridge does not expose them. Native plugins subscribe to `rpki` and `update-rpki` events.
- **The commit workflow.** If the script wants atomic multi-route updates, the commit window commands are not in the ExaBGP text protocol. Native plugins use them through the SDK.
- **The cache commands.** `show cache`, `send bgp cached`, `request cache retain` and `request cache release` are Ze-specific.

For Go, `pkg/plugin/sdk` is the SDK. The [plugin development](plugin-development) section covers the protocol a plugin in any language speaks.

The nice property of Ze's model is that you can do this porting one script at a time. The bridge keeps the unported scripts running. There is no flag day.

## Verification checklist

Before you call the migration done:

1. `ze config validate ze.conf` passes.
2. Every peer reaches `established`.
3. The route counts under `ze monitor bgp`, and the routes under `ze show rib bgp '|' limit peer <name> '|' received`, match what you saw under ExaBGP.
4. The existing script's expected behaviour (route announcements, withdrawals, event reactions) still works through the wrapper.
5. `ze show warnings` is clean.
6. `ze show bgp peer <name> '|' capabilities` shows the capabilities you expect for every peer.

If all six are true, you are running on Ze.

## What could go wrong

**Default prefix limit too low.** The migrator fills in 10,000. Forgetting to bump it for full-table peers trips the prefix-limit teardown the moment the peer starts sending routes. Fix it before you start the daemon, not after.

**One script, several peers.** If the ExaBGP config bound the same script to several peers, the migrator lists those peer paths under `receive { from [...] }` and `send { to [...] }` in the script's `bus { endpoint <name> }` block. Ze runs one wrapper endpoint per process, not one per peer, so the script receives the events of every matching peer in one JSON stream. Make sure the script can tell which peer each event came from (the ExaBGP JSON envelope carries the neighbor address).

**Scripts that parse ExaBGP syntax.** A script that reads the ExaBGP config file directly (to discover neighbours, for example) will not find a matching file after migration. Either migrate the file-reading logic to talk to Ze's introspection surface (`ze schema`, `ze env list`) or leave the old file in place as a read-only reference.

**Capability differences.** Graceful Restart is off by default in Ze: `graceful-restart` is a presence container, and Ze sends the capability only to a peer whose config writes it. The migrator writes it for a neighbor that enabled Graceful Restart in ExaBGP, with the restart time stated explicitly, so a peer sees the capability it saw before. Compare `ze show bgp peer <name> '|' capabilities` with what ExaBGP negotiated.

## See also

- [ExaBGP migration](exabgp-migration) for the quick version.
- [In-tree exabgp-differences](https://github.com/ze-software/ze/blob/main/docs/exabgp/exabgp-differences.md) for the full divergence list.
- [Plugin development](plugin-development) for porting the script.

> Adapted from [main/docs/exabgp/exabgp-migration.md](https://github.com/ze-software/ze/blob/main/docs/exabgp/exabgp-migration.md).
