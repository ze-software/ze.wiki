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

Some declarations require a full daemon restart rather than a live reload. Adding or removing an external `bus { endpoint ... }`, changing its `run`, `encoding`, `respawn`, `timeout`, `on-exit`, or `delivery-queue-max`, or changing a running looking glass's `auth-mode`/`secret` or a running gNMI server's `auth-mode`/`secret`/TLS/`enabled` state is refused pre-apply with a restart remedy. Every reload (with or without a config difference) also automatically restarts configured down plugins not removed by the candidate in dependency order before verifying and applying changes (respawn-limit-disabled plugins still require `ze request plugin restart <name>`).

### Restarting a single plugin

To recover or restart one plugin without dropping BGP sessions or other plugins, run:

```bash
ze request plugin restart <name>
```

Per-plugin restarts are serialized so overlapping restarts cannot race. Ze waits up to a 3-second grace window for the old instance to finish cleanup (a 1M-route chunked batch withdrawal completes in 1.806 s inside that window) before starting the replacement with the running configuration.

## Graceful Restart

Graceful Restart preserves forwarding state across a session restart. When the session goes down, both sides keep using the routes they already have for a configurable window. When the session comes back, the new routes replace the stale ones, End-of-RIB is exchanged, and any leftover stale routes are purged.

`bgp-gr` loads by itself when a `bgp` section is configured, so you declare no endpoint for it. Enable GR under each peer's `session { capability { } }` block:

```text
bgp {
    router-id 10.0.0.2;
    peer upstream {
        connection {
            remote { ip 10.0.0.1; }
            local { ip 10.0.0.2; }
        }
        session {
            asn { local 65000; remote 65001; }
            family {
                ipv4/unicast { prefix { maximum 1300000; } }
            }
            capability {
                graceful-restart {
                    short-lived { restart-time 120; }    # seconds, 0 to 4095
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

This example accepts the peer's routes and announces nothing. An external peer needs the `filter` block: without a policy, RFC 8212 rejects every route and there is nothing to hold.

BGP loads `bgp-rib` automatically too, and starts it before `bgp-gr`. Neither needs a per-peer `attach process` block (those are retired). If the GR plugin crashes mid-restart, the RIB has its own safety net: stale routes are expired automatically `restart-time + 5 seconds` after the session went down.

## Long-Lived Graceful Restart

LLGR (RFC 9494) is the second timer for extended outages. When the GR window expires without the peer reconnecting, instead of dropping every stale route, LLGR keeps them attached with the LLGR_STALE community and a deprioritised position in best-path selection. They lose to any non-stale route, but they keep traffic flowing while the peer is gone.

```text
capability {
    graceful-restart {
        short-lived {
            restart-time 120;
        }
        long-lived {
            family {
                ipv4/unicast 3600;     # LLGR period in seconds, per address family
            }
        }
    }
}
```

LLGR is off for every address family you do not list, and only activates when both peers negotiate it. Routes carrying NO_LLGR (`0xFFFF0007`) are deleted on entry. Routes that survive get LLGR_STALE (`0xFFFF0006`) attached. If you want to skip standard GR entirely and go straight to LLGR, configure `long-lived` and leave `short-lived` out.

## Binary upgrades do not restore a stored RIB

Ze does not persist BGP sent history to disk for a binary upgrade. After a daemon restart, routes must come from the current configuration, peers and other live producers. GR or LLGR helpers can retain stale routes within the negotiated restart window while sessions reconnect; this is not restoration of Ze's old process-memory RIB.

The removed `bgp-persist` plugin is not a configuration option or an alias for `bgp-rib`. Remove its endpoint declaration and rely on `bgp-rib` (which BGP loads automatically) with any required `bus { send; receive; }` filters. See [RIB migration](bgp-rib#migrating-from-bgp-persist).

```bash
ze signal restart                # Stop with GR marker (writes the marker file)
# install the new release under /usr/local/lib/ze/<release>/ (or upgrade the package)
ze start                         # Load config and rebuild routes as peers reconnect
```

`ze signal stop` is the no-marker variant: it tears down with NOTIFICATION Cease and does not arm the GR side. Use it when you want a clean shutdown rather than a restart. When starting `ze start <file>` as root with `ze.user` configured (`ZE_USER` or `environment { daemon { user ...; } }`), Ze drops root privileges early before store open and external plugin forks while retaining Linux capabilities (`CAP_NET_ADMIN`, `CAP_NET_RAW`, `CAP_NET_BIND_SERVICE`, `CAP_BPF`) across all threads and forked plugins; see [Starting and stopping](starting-and-stopping#privilege-drop-and-linux-capabilities-zeuser).

## Stopping and the stop drain

Every stop takes the same path: SIGTERM, Ctrl+C, `ze signal stop`, `request shutdown`, `request halt`, and a plugin failure under the `fatal` policy. Ze first lets a config commit already running finish, then runs the opt-in stop drain bounded by a 60-second ceiling counted from stop start while active SSH PTY sessions stay responsive. Only then does teardown start, and BGP sends Cease (Administrative Shutdown) to every peer. With all `drain-on-shutdown` leaves left at their default `0`, the stop is as fast as before.

Operators opt in per protocol with one uniform leaf (values above `60` seconds are refused at commit):

- `bgp drain-on-shutdown <seconds>`: re-advertises covered eBGP, originated, and eBGP-to-iBGP routes with RFC 8326 `GRACEFUL_SHUTDOWN` (`65535:0`, plus `LOCAL_PREF 0` toward iBGP peers, keeping route-reflected paths and route-server learned routes untagged) before Cease 6/2; stays silent on `request restart`, `ze signal restart`, `request reboot`, and `ze signal reboot` so RFC 4724 Graceful Restart proceeds undisturbed.
- `ospf drain-on-shutdown <seconds>` (replacing the removed `ospf max-metric router-lsa on-shutdown`): advertises RFC 6987 `MaxLinkMetric` (`0xffff`) on Router-LSAs and raises stub (`0xffff`) and Ze-injected external (`0xfffffe` type 2, `0x7fffff` type 1) metrics; on `restart` or `reboot` with the restarter role enabled, originates RFC 3623/5187 Grace-LSAs (reason 1 restart, reason 2 reboot) and waits for neighbour acknowledgements.
- `isis drain-on-shutdown <seconds>`: sets the RFC 3787 overload bit in LSP 0 and raises IP reachability metrics (`0x7f000000` wide, `63` narrow) on both `stop` and `restart`.

`systemctl stop ze` and `systemctl restart ze` both send `SIGTERM` and run the stop drain; use `ze signal restart` or `request restart` when you want BGP graceful restart without draining. Any IGP wait during a restart drain runs while BGP peers hold routes as stale, so BGP's graceful-restart `restart-time` must exceed the drain plus teardown and start. After clean teardown, `ze signal restart`, `request restart`, and an accepted live full store restore exit with status `75`: the generated systemd unit sets `SuccessExitStatus=75` and `RestartForceExitStatus=75` so systemd restarts Ze automatically without counting it as a failure (foreground runs exit `75` and must be started again by the caller). `ze signal quit` dumps the goroutines to stderr, then stops like `ze signal stop`.

Each phase prints what the next Ctrl+C or SIGTERM does:

| Phase | Printed line | Next signal |
|---|---|---|
| Config fence | `Stopping: finishing config changes (Ctrl+C again to skip the drain)...` | skips the drain |
| Drain | `Draining routing protocols for up to N s (Ctrl+C again to stop now)...` | aborts the drain, teardown goes on |
| Teardown | `Shutting down (Ctrl+C again to force)...` | forces exit 1 |

Once a stop signal arrives, crash-triggered and operator plugin respawns are refused immediately, and once the drain begins new reloads are refused. External plugins run in their own process group, and under systemd `ze install systemd` writes `TimeoutStopSec=90` and `KillMode=mixed` so the drain and teardown fit before SIGKILL (`ze doctor` flags weaker units under `doctor-service-stop`; see [Install](install)).

## A practical upgrade

If you are doing a real upgrade in front of customers, the order is this.

1. Confirm GR is negotiated on the peers you care about (`ze cli -c "show bgp peer | limit name <name> | capabilities"`).
2. Take a backup of the store while the daemon runs: `request data backup path /var/backups/pre-upgrade.zefs`.
3. `ze signal restart` to stop with the GR marker armed.
4. Install the new release (`sudo ze install release <tarball>` on direct `/usr/local` installs, or `apt`/`dnf` upgrade on `.deb`/`.rpm` hosts). `ze install release` refuses an unsigned nightly build: extract the newer nightly archive with `tar` instead ([Install](install#upgrading)).
5. Start Ze (or `sudo systemctl start ze.service`), watching `ze cli -c "monitor bgp"` from a second window for sessions to come back.
6. Confirm prefix counts have returned to baseline before walking away.

On a direct `/usr/local` installation, `sudo ze install release <tarball>` unpacks the signed release beside earlier versions under `/usr/local/lib/ze/<release>/` without touching the running binary; restarting the service executes the new latest release through `/usr/local/bin/ze`, and rolling back stops the service, removes the bad version with `sudo ze uninstall version <release>`, and starts it again ([Install](install#upgrading)). On a packaged host, use `apt` or `dnf`; on an appliance, push the new signed image ([Appliance](appliance#updating)).

## See also

- [Configuration overview](overview) for hot reload and the commit workflow.
- [Plugins](plugins) for `bgp-gr` and `bgp-rib`.
- [Monitoring](monitoring) to watch the restart in real time.
- [Backup and Restore](backup-and-restore) to take and restore a backup of the store.

> Adapted from [main/docs/guide/operations.md](https://github.com/ze-software/ze/blob/main/docs/guide/operations.md) and [main/docs/guide/graceful-restart.md](https://github.com/ze-software/ze/blob/main/docs/guide/graceful-restart.md).
