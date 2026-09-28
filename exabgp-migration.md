> **Pre-Alpha.** This page describes behavior that may change.

This is the first page to read if you already run ExaBGP. Ze ships two tools that, between them, get most existing setups running with very little manual work: a config converter (`ze exabgp migrate`) and a bridge plugin (`ze exabgp plugin`) that runs your existing process scripts unchanged. The order matters: convert the config first, then keep your scripts running through the bridge while you decide which ones to port to native Ze plugins.

## Convert the config

```bash
ze exabgp migrate exabgp.conf > ze.conf       # Convert an ExaBGP config
ze exabgp migrate --env exabgp.env            # Convert an ExaBGP INI environment file
ze config validate ze.conf                    # Verify against the YANG schema
```

Older Ze syntax is upgraded by a separate tool, `ze config migrate`, a chain of named transformations you can list with `ze config migrate --list`. Each one renames one piece of legacy syntax into its current Ze form. The most visible ones rename `neighbor` blocks to `peer`, lift root-level globs into `template { match }`, and rename `template { neighbor }` to `template { group }`. You can read the full list in the in-tree migration guide linked at the bottom.

One automatic change is worth knowing about. The converter adds `prefix { maximum 10000; }` to every address family it touches. ExaBGP does not have per-family prefix limits and Ze requires them (RFC 4486). 10,000 is a conservative starting point. Edit the value before you go anywhere near a full table peer.

## What the converter cannot do

The converter writes a few Ze-specific settings for you. A neighbor that sends the Software Version capability gets `software-version { encoding legacy; }`, because ExaBGP (and FRR) expect the older length-prefixed framing. Process attachments are written as `attach process <name> { ... }`, and the ExaBGP processes themselves land under `exabgp { bridge { process <name> { ... } } }`.

When one capability word does not carry over, the converter converts the rest of the neighbor and names the word on stderr. It used to refuse the whole neighbor.

A few ExaBGP features are detected and warned about, but not converted. The non-standard `multi-session` capability and the ExaBGP-specific `operational` block are the main ones. Watchdog groups and some split configurations may need manual edits. None of these block migration. They produce warnings, the rest of the file converts, and you decide what to do with the gaps.

The neighbor qualifier syntax (`neighbor <ip> local-as <asn> announce ...`) for targeting one of several sessions to the same peer does not exist in Ze. Ze commands apply to every session matching the peer IP. If you depend on multi-session targeting, raise an issue.

## Run your existing scripts through the bridge

You do not need to rewrite plugins to migrate. Wrap any existing ExaBGP process script with `ze exabgp plugin` and Ze will run it as if it were ExaBGP itself.

```text
plugin {
    external my-script {
        run "ze exabgp plugin --family ipv4/unicast /opt/scripts/my-plugin.py"
        encoder json
    }
}

bgp {
    peer upstream {
        connection { remote { ip 10.0.0.1; } }
        session    { asn { remote 65001; } }
        attach process my-script {
            receive [ update state ];
        }
    }
}
```

### Several processes, text output, and per-peer feeds

A converted configuration carries every ExaBGP process under the `exabgp` root, and the bridge starts one child per block. A block with no `run` is refused.

```text
exabgp {
    bridge {
        process public {
            run "./run/public.py"
            encoder text
            feed 127.0.0.1 {
                event [ receive-update send-update ]
            }
        }
        process private {
            run "./run/private.py"
            respawn disable
            feed 192.168.0.1 {
                event [ ]
            }
        }
    }
}
```

| Setting | Effect |
|---|---|
| `encoder text` | The script reads ExaBGP's own line format (`neighbor 127.0.0.1 receive update announced ...`) instead of JSON. `encoder json` is the other value. |
| no `feed` block | The script is fed every event of every peer. |
| `feed <peer> { event [ ... ]; }` | The script is fed only that peer, and only the listed ExaBGP api keys (`receive-update`, `send-open`, `neighbor-changes`, `negotiated`, `fsm`, `signal`, ...). |
| `feed <peer> { event [ ]; }` | Nothing from that peer. |
| `respawn disable` | A script that exits stays stopped. By default it is restarted, at most five times in a 64-second window, as ExaBGP does. |

Each script gets its own `done` for every command it writes, and `disable-ack` silences that script alone. A line with no `neighbor <ip>` in front of it goes to every peer that feeds the script.

### Commands the bridge answers

Route commands (`announce`, `withdraw`) are translated and acknowledged only after the route is flushed to the wire. An announce carrying an attribute Ze cannot encode is refused by name rather than sent without it; `atomic-aggregate`, `aggregator`, `originator-id`, `cluster-list` and `aigp` are carried. These non-route commands are answered too: `clear adj-rib`, `flush adj-rib`, `announce watchdog`, `withdraw watchdog`, `shutdown`, `enable-ack`, `disable-ack`, `silence-ack`, `neighbor <ip> teardown <subcode>`, `create neighbor` and `delete neighbor`. A peer created this way lives in the running daemon only, as in ExaBGP.

Events use ExaBGP's own JSON spelling: attribute 9 is `originator-id`, an AS path can be read as a set or a sequence, an IPv4 route with an IPv6 next hop carries the right address, and events name the local end of the session.

The bridge is tested against ExaBGP's own suite: the upstream `qa/api` scripts and encoding cases run against Ze.

The bridge translates Ze JSON events into ExaBGP JSON in one direction, and ExaBGP text commands into Ze commands in the other. Your script does not know it is talking to Ze. The bridge also injects a `peer <addr> flush` after each route command, so you do not see ExaBGP-style "I sent that update an instant ago" races.

## A practical workflow

The shortest path that works is six steps.

1. `ze exabgp migrate exabgp.conf > new.conf` to write the converted file, and read the stderr for any capability word it could not carry.
2. `ze config validate new.conf` to check the result.
3. Read every `prefix { maximum }` line and adjust to your real route counts.
4. `ze config validate new.conf`.
5. Update `run` directives so any script lines start with `ze exabgp plugin`.
6. Start Ze, watch the sessions come up, and only then start porting plugins.

Port plugins to native Ze when you actually need something the bridge does not give you: RPKI events, the cache commands, the commit workflow, or the lower-latency in-process Go SDK. The bridge has measurable overhead and an extra translation surface, but it is honest about what it does and it is the cheapest way to keep production moving while you migrate.

## See also

- [Quick start](quick-start) for the rest of the first-peer-up flow.
- [BGP peers](peers) for the configuration reference once you are off ExaBGP syntax.
- [ExaBGP Migration Walkthrough](exabgp-migration-walkthrough) for a complete worked example.

> Adapted from [main/docs/guide/exabgp-migration.md](https://github.com/ze-software/ze/blob/main/docs/guide/exabgp-migration.md), [main/docs/config-migration.md](https://github.com/ze-software/ze/blob/main/docs/config-migration.md), and [main/docs/exabgp/exabgp-differences.md](https://github.com/ze-software/ze/blob/main/docs/exabgp/exabgp-differences.md).
