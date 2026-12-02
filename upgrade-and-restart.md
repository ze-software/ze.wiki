> **Pre-Alpha.** This page describes behavior that may change.

This page explains how to reload configuration, replace the binary, and restart the daemon. A daemon restart ends BGP sessions; negotiated restart support can let peers retain routes for forwarding while sessions reconnect.

Graceful Restart (RFC 4724) and Long-Lived Graceful Restart (RFC 9494) govern that stale-route retention. The mandatory `bgp-rib` has a separate process-memory sent-history replay mechanism for peer reconnects. Its history does not survive a daemon or RIB plugin restart.

## Reload without restart

Most config changes do not need a restart at all. The hot-reload path applies a new tree in place: peers are added or removed, capabilities are renegotiated when they have to be, and the rest of the subtree is patched without touching the running sessions.

```bash
ze signal reload                 # Re-parse the on-disk config and apply
```

`signal reload` goes through SSH. There is also a Unix signal path: `kill -HUP <pid>` does the same thing. Use the SSH path from scripts because it returns a non-zero exit code on failure.

If a commit forces a session reset (you changed a capability the peer cannot renegotiate, you changed the peer's local IP, you tightened authentication), Ze tells you what is going to bounce before it bounces it. You can dry-run with `ze config diff` against the running tree.

Some bus declarations require a full daemon restart rather than a live reload. Adding or removing an external `bus { endpoint ... }`, or changing its `run`, `encoding`, `respawn`, `timeout`, `on-exit`, or `delivery-queue-max`, is refused at reload under `doctor-config-reload-refused` with fix `restart ze`.

### Restarting a single plugin

To recover or restart one plugin without dropping BGP sessions or other plugins, run:

```bash
ze request plugin restart <name>
```

Per-plugin restarts are serialized so overlapping restarts cannot race. Ze waits up to a 3-second grace window for the old instance to finish cleanup (a 1M-route chunked batch withdrawal completes in 1.806 s inside that window) before starting the replacement with the running configuration.

## Graceful Restart

Graceful Restart preserves forwarding state across a session restart. When the session goes down, both sides keep using the routes they already have for a configurable window. When the session comes back, the new routes replace the stale ones, End-of-RIB is exchanged, and any leftover stale routes are purged.

Declare `bgp-gr` as an endpoint under `bus { }` and enable GR under each peer's `session { capability { } }` block:

```text
bus {
    endpoint gr {
        internal bgp-gr;
    }
}

bgp {
    peer upstream {
        connection {
            remote {
                ip 10.0.0.1;
            }
        }
        session {
            asn {
                remote 65001;
            }
            capability {
                graceful-restart {
                    short-lived {
                        restart-time 120;        # seconds, 0 to 4095
                    }
                }
            }
        }
    }
}
```

BGP loads `bgp-rib` automatically, and `bgp-gr` declares its dependency on `bgp-rib` so the engine starts the RIB first. Default bus delivery grants route `bgp-gr` and `bgp-rib` without per-peer `attach process` blocks (which are retired). If the GR plugin crashes mid-restart, the RIB has its own safety net: stale routes are expired automatically `restart-time + 5 seconds` after the session went down.

## Long-Lived Graceful Restart

LLGR (RFC 9494) is the second timer for extended outages. When the GR window expires without the peer reconnecting, instead of dropping every stale route, LLGR keeps them attached with the LLGR_STALE community and a deprioritised position in best-path selection. They lose to any non-stale route, but they keep traffic flowing while the peer is gone.

```text
capability {
    graceful-restart {
        restart-time 120;
        long-lived-stale-time 3600;     # LLGR period in seconds
    }
}
```

LLGR only activates when both peers negotiate it. Routes carrying NO_LLGR (`0xFFFF0007`) are deleted on entry. Routes that survive get LLGR_STALE (`0xFFFF0006`) attached. If you want to skip standard GR entirely and go straight to LLGR, set `restart-time 0` and a non-zero `long-lived-stale-time`.

## Binary upgrades do not restore a stored RIB

Ze does not persist BGP sent history to disk for a binary upgrade. After a daemon restart, routes must come from the current configuration, peers and other live producers. GR or LLGR helpers can retain stale routes within the negotiated restart window while sessions reconnect; this is not restoration of Ze's old process-memory RIB.

The removed `bgp-persist` plugin is not a configuration option or an alias for `bgp-rib`. Remove its endpoint declaration and rely on `bgp-rib` (which BGP loads automatically) with any required `bus { send; receive; }` filters. See [RIB migration](bgp-rib#migrating-from-bgp-persist).

```bash
ze signal restart                # Stop with GR marker (writes the marker file)
# replace /usr/local/bin/ze
ze start                         # Load config and rebuild routes as peers reconnect
```

`ze signal stop` is the no-marker variant: it tears down with NOTIFICATION Cease and does not arm the GR side. Use it when you want a clean shutdown rather than a restart.

## Stopping and the stop drain

Every stop takes the same path: SIGTERM, Ctrl+C, `ze signal stop`, `request shutdown`, `request halt`, and a plugin failure under the `fatal` policy. Ze first lets a config commit already running finish, then runs the stop drain: each plugin that declared a drain budget is asked, in parallel, to make Ze unattractive to its neighbours before the sessions close. The wait ends at the latest 60 s after the stop began. Only then does teardown start, and BGP sends Cease (Administrative Shutdown) to every peer. With no drain-registered plugin the stop is as fast as before.

`ze signal restart`, `request restart`, `ze signal reboot`, and `request reboot` drain with kind `restart`: BGP sessions are dropped without a Cease so peers keep the routes for graceful restart. Any IGP wait during that drain runs while BGP peers hold the routes as stale, so the BGP restart time must exceed the drain plus teardown and start. After clean teardown, `ze signal restart`, `request restart`, and an accepted live full store restore exit with status `75`: the generated systemd unit sets `SuccessExitStatus=75` and `RestartForceExitStatus=75` so systemd restarts Ze automatically without counting it as a failure (foreground runs exit `75` and must be started again by the caller). `ze signal quit` dumps the goroutines to stderr, then stops like `ze signal stop`.

Each phase prints what the next Ctrl+C or SIGTERM does:

| Phase | Printed line | Next signal |
|---|---|---|
| Config fence | `Stopping: finishing config changes (Ctrl+C again to skip the drain)...` | skips the drain |
| Drain | `Draining routing protocols for up to N s (Ctrl+C again to stop now)...` | aborts the drain, teardown goes on |
| Teardown | `Shutting down (Ctrl+C again to force)...` | forces exit 1 |

Once the drain has begun the stop is final: a plugin that exits is not restarted. Under systemd, the unit `ze install systemd` writes sets `TimeoutStopSec=90` and `KillMode=mixed` so the drain and teardown fit before SIGKILL (see [Install](install)).

## A practical upgrade

If you are doing a real upgrade in front of customers, the order is this.

1. Confirm GR is negotiated on the peers you care about (`ze show bgp peer <name> capabilities`).
2. Take a backup of the store while the daemon runs: `request data backup path /var/backups/pre-upgrade.zefs`.
3. `ze signal restart` to stop with the GR marker armed.
4. Replace the binary.
5. `ze start`, watching `ze cli -c "monitor bgp"` from a second window for sessions to come back.
6. Confirm prefix counts have returned to baseline before walking away.

On a native installation made with `ze install`, step 4 is the new build's `sudo ./ze install` with the same prefix: it stops `ze.service`, replaces the binary atomically, puts the previous one back if a step fails, and starts the service again. [Install](install#upgrading) gives the refusals and the checks after it. On an appliance, push the new image instead ([Appliance](appliance#updating)).

## See also

- [Configuration overview](overview) for hot reload and the commit workflow.
- [Plugins](plugins) for `bgp-gr` and `bgp-rib`.
- [Monitoring](monitoring) to watch the restart in real time.
- [Backup and Restore](backup-and-restore) to take and restore a backup of the store.

> Adapted from [main/docs/guide/operations.md](https://github.com/ze-software/ze/blob/main/docs/guide/operations.md) and [main/docs/guide/graceful-restart.md](https://github.com/ze-software/ze/blob/main/docs/guide/graceful-restart.md).
