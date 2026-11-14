> **Pre-Alpha.** This page describes behavior that may change.

Graceful Restart (RFC 4724) and Long-Lived Graceful Restart (RFC 9494) state machine.

## Category

Resilience.

## Configuration

```text
plugin {
    internal gr  { use bgp-gr }
    internal rib { use bgp-rib }
}

bgp {
    peer upstream {
        session {
            capability {
                graceful-restart {
                    restart-time          120;
                    long-lived-stale-time 3600;
                    family { name [ ipv4/unicast ipv6/unicast ]; }   # optional: default is every session family
                }
            }
        }
        attach process gr {
            receive [ open state eor ]
            send    [ update ]
        }
        attach process rib {
            receive [ update state refresh ]
            send    [ update ]
        }
    }
}
```

The `attach process` block is authoritative since 2026-08-15. A peer that attaches neither program feeds neither one any peer-scoped event, so neither one acts on that peer's session.

`receive [ open ... ]` feeds both the received and the sent OPEN: LLGR compares the peer's declaration with the families in Ze's own sent OPEN.

The plugin may run `internal` or as a child process (`external gr { run "ze plugin bgp-gr"; }`); both behave the same. The RFC 9494 decisions run in the plugin as filter-list members, and its retention verdict reaches `bgp-rr` and `bgp-rs` over the bus.

Full reference on the [Graceful Restart configuration page](graceful-restart).

## Behaviour

The capability names every address family the session negotiates, or only those listed under `family { name [ ... ]; }`. The Restart State and Forwarding State bits are set at OPEN time inside a restart window only, and the Forwarding State bit only when the forwarding plane reports preserved state. See [Graceful Restart](graceful-restart#which-families-the-capability-names).


When a peer session drops, the plugin sends `retain-routes` to the RIB for the families it retains, which marks the routes stale. A session that ended by a NOTIFICATION, sent or received, retains nothing (RFC 4724 Section 4). It starts a restart timer of the peer's received `restart-time`. When the peer reconnects, a family whose Forwarding State bit is clear or that the new OPEN omits is purged at once; fresh routes replace the stale ones and `purge-stale` removes what did not come back. If the timer expires without a reconnect, every stale route is released.

On every DOWN the plugin emits a `bgp-gr/retention` event naming the families it retains, before `bgp-rr` and `bgp-rs` handle that DOWN, so the reflector and the route server withdraw only the families not retained.

When `long-lived-stale-time` is configured, Ze advertises LLGR for every family of the session with that one value, and the LLGR flow starts after the GR window expires for each family both OPENs list. Stale routes get the LLGR_STALE community and stale level 2 (deprioritised in best-path selection). Routes with NO_LLGR are deleted on entry. The LLST timer is per family and uses the stale time the peer advertised. A route received carrying LLGR_STALE from a neighbour Ze sent the LLGR capability is least preferred too.

A stale route that Ze forwards on is governed by RFC 9494 sections 4.3 and 4.6. A destination that sent the LLGR Capability gets the route unchanged, an internal destination that did not gets it with `NO_EXPORT` and `LOCAL_PREF` 0, and an external destination that did not has the route withdrawn. Both decisions are filter-list members the plugin inserts itself: `bgp-gr:llgr-ingress` on import and `bgp-gr:llgr-egress` on export. A chain that names, moves or deactivates either is refused at commit.

## Interactions

- Depends on `bgp-rib` for the stale route handling, and on `policy`, which holds the filter instances its chains name. The engine starts both first.
- The RIB retains eligible sent history in process memory for peer reconnects, not across a daemon or RIB plugin restart. GR does not turn that history into durable storage.
- The RIB has its own timeout as a fail-safe: for a nonzero Restart Time, stale routes are expired at `restart-time + 5s` even if the plugin never issues `purge-stale`.

## Source

`main/internal/component/bgp/plugins/gr/`
