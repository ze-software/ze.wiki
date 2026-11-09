> **Pre-Alpha.** This page describes behavior that may change.

Graceful Restart (RFC 4724) and Long-Lived Graceful Restart (RFC 9494) let a helper retain stale routes for forwarding during a peer's restart window. Ze implements both through the `bgp-gr` plugin, which pairs with `bgp-rib` for stale route handling in memory. This is not durable storage of Ze's sent history across a daemon or RIB plugin restart.

The operator story is on the [upgrade and restart](upgrade-and-restart) page. This page is the configuration reference.

## The short version

```text
plugin {
    internal gr  { use bgp-gr; }
    internal rib { use bgp-rib; }
}

bgp {
    peer upstream {
        connection { remote { ip 10.0.0.1; } }
        session {
            asn { remote 65001; }
            capability {
                graceful-restart {
                    restart-time 120;
                }
            }
        }
        attach process gr {
            receive [ open state eor ];
            send    [ update ];
        }
        attach process rib {
            receive [ update state refresh ];
            send    [ update ];
        }
    }
}
```

The `bgp-gr` plugin needs both OPENs (received and sent: LLGR compares the peer's declaration with the families in Ze's own sent OPEN, so `open-received` alone cannot establish that both speakers enabled the procedure), its state changes (to know when the session dropped) and EOR markers (to know when the new session has converged). The `bgp-rib` plugin needs updates, state, refresh, and the update send path. The engine starts `bgp-rib` first because `bgp-gr` declares it as a dependency. Both run in the daemon process through `internal` and need no `plugin { external }` block.

The `attach process` block is authoritative since 2026-08-15. A peer that attaches neither program feeds neither one any peer-scoped event, so neither one acts on that peer's session. See [Attached programs](peers#attached-programs).

### Running bgp-gr in a child process

The examples on this page load the plugin with `internal <name> { use bgp-gr; }`. `external <name> { run "ze plugin bgp-gr"; }` runs the same engine in a child process, and it behaves the same way. The RFC 9494 procedures run in the plugin, beside the peer capability state it records, as members of the peers' filter lists (see [Long-lived stale routes in the filter lists](#long-lived-stale-routes-in-the-filter-lists)). The families it retains for a departed peer reach `bgp-rr` and `bgp-rs` as the `bgp-gr/retention` bus event (see [Retention verdict for the reflector and route server](#retention-verdict-for-the-reflector-and-route-server)). Both work over the plugin connection, so `bgp-gr`, `bgp-rs` and `bgp-rr` may each run in a child process, in any mix. Use internal `bgp-rib` for the coordinated lifecycle.

The earlier `doctor-bgp-gr-out-of-process` doctor check is gone with the restriction it reported.

## Configuration reference

| Path | Type | Default | Description |
|---|---|---|---|
| `graceful-restart/restart-time` | uint16 | 120 | Seconds to hold stale routes during restart. Range 0 to 4095. |
| `graceful-restart/long-lived-stale-time` | uint32 | none | Long-Lived Stale Time Ze advertises for every family of this peer, in seconds. Range 0 to 16777215. Received peer values govern Ze's helper timers. |
| `graceful-restart/family/name` | leaf-list of families | every family the session carries | Address families named in the Graceful Restart capability (code 64). |

The `graceful-restart` container uses YANG `presence`, so to disable GR for a peer, simply omit the `graceful-restart` container.

A typical starting point:

```text
capability {
    graceful-restart {
        restart-time          120;      # 2 minutes for a plain GR
        long-lived-stale-time 3600;     # Plus 1 hour of LLGR
    }
}
```

### Which families the capability names

Without a `family` container, the capability names every address family the session negotiates. That set includes what the peer inherits from its group and leaves out any family written `mode disable`. RFC 4724 Section 4.2 tells the peer to retain Ze's routes only for the families the capability names.

| `family` container | Families in the GR capability |
|---|---|
| absent (default) | every family the session carries |
| `family { name [ ipv4/unicast ]; }` | only the listed families |
| `family { }` (present, empty) | none: Ze is a Receiving Speaker only and preserves nothing of its own (RFC 4724 Section 3) |

A tuple tells the peer that Ze can preserve that family across a restart, and what Ze keeps is the RIB plugin's copy of the routes. So code 64 lists a family only when the RIB plugin can store it, which is when an NLRI splitter frames that family. Every family compiled into Ze has a splitter, so this removes nothing from a stock build. A family an external plugin registers at runtime with no splitter is left out, and Ze logs a warning naming the peer and the family. When no family is left, Ze still sends the capability, with no tuple. The `family` container only narrows: a `name` the RIB plugin cannot store is left out with the same warning, never added.

A name must be a family the peer's own family list carries, or the configuration is refused. The container governs only the GR capability, never the LLGR capability (code 71), so a family in LLGR and absent from GR is how you ask for LLGR with no GR phase (RFC 9494 Section 4.1).

```text
capability {
    graceful-restart {
        restart-time 120;
        family { name [ ipv4/unicast ipv6/unicast ]; }
    }
}
```

Ze sets the Restart State and Forwarding State bits at OPEN time, not from the configuration. Both are set only inside a restart window, because each reports on the previous restart and a cold start had none. Inside the window, the Forwarding State bit is set only when the plugin that owns the forwarding plane (for example `fib-kernel`) reports that it preserved forwarding state.

Before this fix, the capability named `ipv4/unicast` whatever families were configured, and cleared the Forwarding State bit for every family. RFC 4724 Section 4.2 makes a clear bit an instruction to the peer to drop Ze's routes the moment the session comes back, so GR preserved nothing.

## How standard GR flows

The sequence is deterministic.

1. **Normal session.** Session establishes, GR capability negotiated in OPEN, routes flow normally.
2. **Peer goes down.** The `bgp-gr` plugin sends `retain-routes` to the RIB, for the families it retains. A session that ended by a NOTIFICATION, sent or received, retains nothing (RFC 4724 Section 4: "the normal BGP procedures MUST be followed when the TCP session terminates due to the sending or receiving of a BGP NOTIFICATION message"). Ze never advertises the RFC 8538 N bit, so no NOTIFICATION is graceful. A session Ze ended with a Cease (Out of Resources) because its plugins could not take its UPDATEs retains nothing either. A negotiated family with neither a GR period nor an enabled LLGR period is removed and withdrawn at once.
3. **RIB marks routes as stale.** Routes stay in forwarding but are tagged.
4. **Restart timer starts.** Countdown from `restart-time` seconds.
5. **Peer reconnects.** A new session is established, fresh routes are received. A family whose Forwarding State bit is clear in the new OPEN, a family the new capability omits, and every family when the new OPEN carries no Graceful Restart capability at all, are purged at once (RFC 4724 Section 4.2).
6. **Fresh routes replace stale ones.** Each new route implicitly clears the stale flag on its prefix.
7. **End-of-RIB received.** The GR plugin sends `purge-stale` to the RIB.
8. **Any remaining stale routes are removed.** These are prefixes that existed before the restart but did not come back.

Without LLGR, Ze releases the peer's retained routes when the received `restart-time` expires. Expiry runs only after the session-down retention and stale marking finish, and that processing time counts toward the restart deadline. A zero Restart Time therefore releases routes before the DOWN handler returns, rather than leaving an observable retention window.

The operator form `request bgp rib retain-routes <selector>` is peer-wide; adding `[family ...]` restricts it to those families and withdraws the others directly, even while the session is still established. `request bgp rib mark-stale <peer> <restart-time> [level [family]]` is peer-wide when the family is omitted; GR names the family when it raises routes to LLGR level 2, so one family entering LLGR does not raise another.

## The RIB safety net

If the `bgp-gr` plugin crashes or fails to issue `purge-stale`, the RIB has its own timeout: for a nonzero Restart Time, stale routes are expired automatically `restart-time + 5s` after the session dropped. The 5-second margin belongs to this safety timer, not to the GR plugin's restart deadline. A zero Restart Time arms no RIB safety timer, because the GR plugin releases routes immediately or enters LLGR. This is the fail-safe that prevents a stuck GR from keeping routes around forever.

## Long-Lived GR

LLGR extends standard GR with a second, much longer stale window. When the standard GR restart-time expires without the peer reconnecting, instead of purging every stale route, LLGR keeps them attached with the LLGR_STALE community and a deprioritised position in best-path selection. Routes lose to any non-stale route but keep traffic flowing while the peer is away.

```text
capability {
    graceful-restart {
        restart-time          120;
        long-lived-stale-time 3600;
    }
}
```

LLGR is off unless you configure it. Ze advertises the LLGR capability (code 71) only when `long-lived-stale-time` is configured for the peer, and then for every family the session carries, with one stale time for all of them. It is one peer-level leaf, not a per-family list: the `graceful-restart family` container selects code-64 tuples only. Received code-71 tuples can still carry different times, and Ze tracks those timers by family.

LLGR is active for a family only when both OPENs of the session list it in their LLGR capability. A peer that advertises LLGR for a family Ze did not advertise it for gets the base GR treatment for that family: its routes are kept for the Restart Time and no longer (RFC 9494 Section 5). LLGR also requires the GR capability (code 64) in the same OPEN: LLGR without GR is ignored (RFC 9494 Section 4.5).

The LLST expiry uses the time in the remote peer's received OPEN, not the `long-lived-stale-time` Ze advertises. Different peers can therefore expire at different times even when their local configuration is identical. Each family's LLST deadline is the original GR deadline plus that family's received stale time; time spent dispatching the DOWN does not extend either period.

### The LLGR state flow

1. **GR period expires.** The peer has not reconnected within `restart-time` seconds.
2. **LLGR begins.** For each family with `long-lived-stale-time > 0`:
   - Routes carrying the NO_LLGR community (`0xFFFF0007`) are deleted.
   - The LLGR_STALE community (`0xFFFF0006`) is attached to every remaining stale route.
   - Routes are marked as stale level 2 (deprioritised in best-path selection).
   - The per-family LLST timer starts.
3. **During LLGR.** LLGR-stale routes lose to any non-stale route in best-path selection. Between two LLGR-stale routes, normal tiebreaking applies.
4. **LLST timer expires.** Stale routes for that family are purged.
5. **Peer reconnects during LLGR.** Standard RFC 4724 procedures apply. Families with F-bit 0 or missing from the new OPEN are purged. A family whose LLGR period has begun must also pass the new LLGR capability: if that capability clears the family's F bit, omits the family, or is absent, the family's stale routes are purged at once, whatever the GR capability says (RFC 9494 Section 4.2). A family still in its conventional GR period is judged by the GR capability alone.

The NO_LLGR decision uses the imported route, so a `modify` import policy that adds `65535:7` also excludes that route from LLGR retention. A fresh UPDATE replaces the locally decorated attributes as well as clearing the stale level: the LLGR_STALE community Ze attached during retention goes away with it. End-of-RIB and expiry withdraw only the stale received paths they remove, keyed by the received ADD-PATH identifier (zero included).

### Received LLGR_STALE routes

A route a neighbour sends carrying LLGR_STALE is least preferred too, when Ze sent that neighbour the LLGR capability (RFC 9494 Section 4.3). From any other neighbour the route competes normally. The GR plugin decides this as the UPDATE arrives, before the operator's import chain runs, and best path treats the route as level 2. That mark is separate from the retention stale level: `mark-stale` and `purge-stale` act on the stale level alone, so such a route is retained at a TCP loss and survives an EOR like a fresh route. A refresh without the community makes it a normal route again. On advertisement the LLGR egress decision below applies to it as to a route Ze marked itself. The `show bgp rib` stale level shows only the retention mark.

### Long-lived stale routes in the filter lists

Both LLGR decisions are members of the peers' filter lists, which `bgp-gr` inserts itself:

| Member | Where it runs | What it does |
|---|---|---|
| `bgp-gr:llgr-ingress` | import, ahead of every operator member, on each peer whose `long-lived-stale-time` is set | marks a received LLGR_STALE route as level 2 |
| `bgp-gr:llgr-egress` | export, ahead of the operator's members, on every peer while any peer sets `long-lived-stale-time` | applies the RFC 9494 Section 4.3 and 4.6 treatment below |

`bgp-gr:llgr-egress` declares `readvertise`, so the stale readvertise rail runs it too, and `judges-final`, so it runs again over a body the export chain rewrote: that keeps LLGR_STALE, its `NO_EXPORT` and its `LOCAL_PREF` 0 on a route whatever a member behind it did. Both members are required: a chain that names, moves or deactivates one is refused at commit with the RFC 9494 Section 4.3 reason.

### Retention verdict for the reflector and route server

On every DOWN it handles, `bgp-gr` emits a `bgp-gr/retention` event before its DOWN handler returns. It carries the departed peer's address and the families it retains (`<afi>/<safi>`), or an empty list after a NOTIFICATION close, for a peer with no GR capability, or for a removed peer. The engine delivers a DOWN to one plugin at a time in reverse dependency order, so the verdict is queued to `bgp-rr` and `bgp-rs` before their own DOWN. The route server then withdraws only the families not retained, and the reflector makes the same decision before handing the source's routes to departure recovery. Without it a reflector would withdraw every retained route from its other peers during the restart window. When the Restart Time expires without a reconnect, the retained routes are deleted and the reflector's other peers are sent their withdrawal, under the Path Identifier each was sent.

Departures are sent by up to eight workers per plugin, taking sources in the order they went down, so a source whose departure the engine is slow to complete holds back only its own worker.

### Stale levels

Ze uses a graduated stale level system for route prioritisation.

| Level | Meaning | Best-path behaviour |
|---|---|---|
| 0 | Fresh | Normal selection. |
| 1 | GR-stale | Normal selection (not deprioritised). |
| 2+ | LLGR-stale | Loses to any route with level less than 2. |

### Readvertising a stale route to a peer that does not speak LLGR

RFC 9494 sections 4.3 and 4.6 govern what happens when an LLGR-stale route is advertised onward to a neighbour that did not negotiate LLGR.

| Destination | Action |
|---|---|
| LLGR was received from it | Advertise unchanged. |
| Internal, LLGR not received | Advertise with `NO_EXPORT` and `LOCAL_PREF` 0 (section 4.6). |
| External, LLGR not received | Withdraw the route (section 4.3). |

The rule covers a route at the LLGR stale level (2), whether Ze marked it or it arrived with LLGR_STALE. A route in its conventional GR period (level 1) carries no LLGR_STALE, so it is advertised like any other route when the RIB replays it to a re-established neighbour or resends it on a route refresh. The stale level, not the restart state, decides this. A route can become stale without any restart having happened: `request bgp rib mark-stale`, run by an operator or by the GR timer, marks routes stale on a session that never went down. Those routes take the same depreference on readvertisement as ones staled by a peer restart.

The filter fails closed. When it cannot read the peer capability state, it answers "LLGR was not received" for every destination, raises one warning per process, and then withdraws or depreferences. An unread state used to accept, which put a long-lived stale route into a neighbour that never agreed to hold one.

### Skipping GR, going straight to LLGR

If you set `restart-time 0` and a non-zero `long-lived-stale-time`, the standard GR period is skipped entirely. On session drop, LLGR begins immediately.

| `restart-time` | `long-lived-stale-time` | Behaviour |
|---|---|---|
| `0` | non-zero | Skip GR, enter LLGR immediately. |
| non-zero | `0` | GR only, no LLGR. |
| `0` | `0` | Neither. |
| non-zero | non-zero | GR, then LLGR. |

## The well-known communities

| Community | Value | Purpose |
|---|---|---|
| `LLGR_STALE` | `0xFFFF0006` | Attached to stale routes during the LLGR period. |
| `NO_LLGR` | `0xFFFF0007` | Routes with this community are deleted on LLGR entry. |

## Verifying the capability is negotiated

```text
ze# peer upstream capabilities
capabilities {
    four-octet-asn    yes
    graceful-restart  yes
    long-lived-gr     yes
    families [ ipv4/unicast ipv6/unicast ]
}
```

`ze cli -c "rib routes received"` shows routes with the stale flag when applicable.

Decode an LLGR capability blob from hex:

```bash
ze plugin bgp-gr --capa 00010180000e10
```

This prints per-family LLST values and F-bit flags.

## Without Graceful Restart

When GR is not configured, or when the peer does not advertise the capability, routes are withdrawn immediately on session drop. No stale state, no restart timer. If you do not configure `graceful-restart`, nothing in this page applies.

## See also

- [Upgrade and restart](upgrade-and-restart) for the operator workflow around GR and LLGR.
- [Plugins: resilience](plugins#resilience) for `bgp-gr` and `bgp-route-refresh`.
- [In-tree GR guide](https://github.com/ze-software/ze/blob/main/docs/guide/graceful-restart.md) for the authoritative reference.

> Adapted from [main/docs/guide/graceful-restart.md](https://github.com/ze-software/ze/blob/main/docs/guide/graceful-restart.md).
