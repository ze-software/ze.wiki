> **Pre-Alpha.** This page describes behavior that may change.

Graceful Restart (RFC 4724) and Long-Lived Graceful Restart (RFC 9494) state machine.

## Category

Resilience.

## Configuration

```text
bgp {
    router-id 192.0.2.1;
    session {
        asn {
            local 65000;
        }
    }
    peer upstream {
        connection {
            remote {
                ip 10.0.0.1;
            }
            local {
                ip 10.0.0.254;
            }
        }
        session {
            asn {
                remote 65001;
            }
            family {
                ipv4/unicast {
                    prefix {
                        maximum 1000000;
                    }
                }
                ipv6/unicast {
                    prefix {
                        maximum 250000;
                    }
                }
            }
            capability {
                graceful-restart {
                    short-lived {
                        restart-time 120;
                        family {
                            ipv4/unicast;
                            ipv6/unicast;
                        }
                    }
                    long-lived {
                        family {
                            ipv4/unicast 3600;
                            ipv6/unicast 86400;
                        }
                    }
                }
            }
        }
        filter {
            import { final accept; }
            export { final deny; }
        }
    }
}
```

The plugin and `bgp-rib` load with the `bgp` section, and they register the messages they need: `open`, `state`, and `eor` for `bgp-gr`; `update`, `state`, and `refresh` for `bgp-rib`. `bgp-gr` needs both received and sent OPENs because LLGR compares the peer's declaration with the families in Ze's own sent OPEN.

By default the plugin runs inside the daemon. `bus { endpoint gr { internal bgp-gr; process separate; } }` runs it as a child process. Both behave the same. The RFC 9494 decisions run in the plugin as filter-list members, and its retention verdict reaches `bgp-rr` and `bgp-rs` over the bus.

Full reference on the [Graceful Restart configuration page](graceful-restart).

## Behavior

Under `short-lived`, code 64 names every address family the session negotiates unless `short-lived { family { ... } }` narrows the list. Omitting `short-lived` sends code 64 with Restart Time 0 and no family tuples. The Restart State and Forwarding State bits are set at OPEN time inside a restart window only, and the Forwarding State bit only when the forwarding plane reports preserved state. See [Graceful Restart](graceful-restart#which-families-the-capability-names).

When a peer session drops, the plugin sends `retain-routes` to the RIB for the families it retains, which marks the routes stale. A session that ended by a NOTIFICATION, sent or received, retains nothing (RFC 4724 Section 4). It starts a restart timer of the peer's received `restart-time`. When the peer reconnects, a family whose Forwarding State bit is clear or that the new OPEN omits is purged at once; fresh routes replace the stale ones and `purge-stale` removes what did not come back. If the timer expires without a reconnect, every stale route is released.

On every DOWN the plugin emits a `bgp-gr/retention` event naming the families it retains, before `bgp-rr` and `bgp-rs` handle that DOWN, so the reflector and the route server withdraw only the families not retained. When a commit or a new AS on a dynamic member ends a retention early, a `bgp-gr/retention-ended` event makes every plugin drop its copies. See [When a retention ends early](graceful-restart#when-a-retention-ends-early).

When `long-lived { family { ... } }` is configured, Ze advertises LLGR (code 71) only for the listed families with their per-family `stale-time`, and the LLGR flow starts after the GR window expires for each family both OPENs list. Stale routes get the LLGR_STALE community and stale level 2 (deprioritized in best-path selection). Routes with NO_LLGR are deleted on entry. The LLST timer is per family and uses the stale time the peer advertised. A route received carrying LLGR_STALE from a neighbor Ze sent the LLGR capability is least preferred too.

A stale route that Ze forwards on is governed by RFC 9494 sections 4.3 and 4.6. A destination that sent the LLGR Capability gets the route unchanged, an internal destination that did not gets it with `NO_EXPORT` and `LOCAL_PREF` 0, and an external destination that did not has the route withdrawn. Both decisions are filter-list members the plugin inserts itself: `bgp-gr:llgr-ingress` on import (on peers configuring `graceful-restart { long-lived { family { ... } } }`) and `bgp-gr:llgr-egress` on export (on all peers while any peer configures `graceful-restart { long-lived { family { ... } } }`). A chain that names, moves or deactivates either is refused at commit.

When `bgp { update-delay { max-delay <seconds>; } }` is configured, `bgp-rib` also defers per-family route selection at startup until every non-restarting Graceful Restart peer sends its End-of-RIB marker for that family or `max-delay` expires (RFC 4724 Section 4.1).

## Interactions

- Depends on `bgp-rib` for the stale route handling, and on `policy`, which holds the filter instances its chains name. The engine starts both first.
- The RIB retains eligible sent history in process memory for peer reconnects, not across a daemon or RIB plugin restart. GR does not turn that history into durable storage.
- The RIB has its own timeout as a fail-safe: for a nonzero Restart Time, stale routes are expired at `restart-time + 5s` even if the plugin never issues `purge-stale`, and LLGR-stale routes at the end of their long-lived time.
- `show rib bgp | received` shows the stale routes. `show rib bgp | limit stale gr` and `| limit stale llgr` select one kind.

## Source

`main/internal/component/bgp/plugins/gr/`

## See also

- [Graceful Restart](graceful-restart) for the configuration reference.
- [bgp-rib](bgp-rib) for the plugin that holds the retained routes.

> Adapted from [main/docs/guide/graceful-restart.md](https://github.com/ze-software/ze/blob/main/docs/guide/graceful-restart.md).
