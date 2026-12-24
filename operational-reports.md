> **Pre-Alpha.** This page describes behavior that may change.

Ze has a single bus for operator-visible issues, backed by two CLI commands: `ze show warnings` and `ze show errors`. Every subsystem (BGP, config, interfaces, plugins) pushes into the same bus, the CLI login banner reads from the same bus, and scripts get the same JSON as the humans. One source of truth.

## Warnings or errors

Two severities, different meanings.

| You want to know... | Command | Severity |
|---|---|---|
| "Is anything approaching a problem state right now?" | `ze show warnings` | `warning` (state) |
| "What just broke?" or "What went wrong recently?" | `ze show errors` | `error` (event) |

Warnings are state-based. They reflect a condition that currently holds. When the condition resolves, the warning disappears from the list automatically. Nobody has to acknowledge it.

Errors are event-based. Each occurrence is a distinct entry with a timestamp. Errors do not resolve. They age out of a bounded ring buffer, newest first. Operators typically read them chronologically.

## Using them

```bash
ze show warnings                    # Active warnings, newest-updated first
ze show errors                      # Recent error events, newest first
ze show errors '|' limit operation <id>   # Filter recent errors to one operation ID
```

Both print text by default. Add `'|' json` for a script. The quotes keep the pipe for Ze, because your shell would run `json` as a program. Both take `| limit source <name>` (`ze show warnings '|' limit source bgp`). `ze show errors` also takes `| first <N>` to keep only the newest N events and `| limit operation <id>` to correlate errors with a specific reload or command operation. `ze show warnings '|' json` answers:

```json
{
  "warnings": [
    {
      "source": "bgp",
      "code": "doctor-bgp-prefix-threshold",
      "severity": "warning",
      "subject": "10.0.0.1/ipv4/unicast",
      "message": "ipv4/unicast prefix count 8500 at or above warning threshold 8000 (max 10000)",
      "detail": {
        "family": "ipv4/unicast",
        "count": 8500,
        "warning": 8000,
        "maximum": 10000
      },
      "raised":  "2026-04-07T14:22:11Z",
      "updated": "2026-04-07T14:58:03Z"
    }
  ],
  "count": 1
}
```

## The fields

Every entry, regardless of severity or source, has the same shape.

| Field | What it tells you |
|---|---|
| `source` | Which subsystem raised it (`bgp`, `config`, `iface`, ...). Use this to filter. |
| `code` | Stable kebab-case identifier of the condition or event. Scripts should match on `code`, not `message`. |
| `severity` | `"warning"` or `"error"`. Same as the verb used to query. |
| `subject` | What the issue is about: peer address, file path, transaction id. |
| `message` | One-line human-readable description. Safe for banners and dashboards. |
| `operation-id` | Optional: the reload or command operation the entry belongs to. `\| limit operation <id>` on `show errors` matches it. Absent when there is none. |
| `detail` | Optional structured context. Producer-dependent. Absent when empty. |
| `fix` | Optional: the command that fixes the subject, when the producer knows one. Absent when empty. `show doctor` shows it as the fix line of the event's row; an entry with no `fix` is listed there with `show errors` or `show warnings` as its fix. |
| `raised` | RFC 3339 UTC timestamp of the first observation. |
| `updated` | For warnings, the most recent re-raise. For errors, equals `raised`. |

## BGP vocabulary

The tables below hold the BGP codes. Other subsystems push their own (`fib-sync-failure`, `firewall-drift`, `doctor-plugin-crashed`, `iface-errors`, and more). The full list is in [Health checks](health-checks). Any subsystem can add its own by calling the push API documented in the architecture reference. All BGP codes use `source: "bgp"` and the canonical `doctor-bgp-*` prefix.

### Warnings

| Code | Raised when | Cleared when |
|---|---|---|
| `doctor-bgp-prefix-threshold` | Per-family received prefix count crosses the configured warning threshold upward. | Count drops back below the threshold. |
| `doctor-bgp-prefix-stale` | The peer config's `prefix { updated ... }` date is older than 180 days (checked at peer-add time). | Peer is removed, or peer is re-added with a fresher date. |
| `doctor-bgp-prefix-hold` | A prefix limit stopped the session and the family asks for no reconnect, so the peer is held down until an operator acts. The message names the family. | The peer stops or is recreated. |
| `doctor-bgp-session-stuck` | The peer has not reached Established for 5 minutes. | The peer reaches Established, stops, or is held down. |
| `doctor-bgp-session-flap` | The session left Established 3 times within 5 minutes. | A later transition finds the last 3 older than 5 minutes, or the peer stops. |
| `doctor-bgp-eor-timeout` | Not every negotiated family sent End-of-RIB within the Graceful Restart restart-time after Established. | The last End-of-RIB arrives, the session leaves Established, or the peer stops. |
| `doctor-bgp-router-id-shared` | The peer opened with a router-id that another peer of the same AS already used, and `bgp { session { allow-shared-router-id } }` is absent. | The peer's session ends, or a reload sets the leaf to `true`. |
| `doctor-bgp-op-queue-full` | The peer's route operation queue reached its cap and Ze dropped an operation. The fix names live-reloadable `behavior { op-queue-size }`. | The reactor holds no clear for this code today. |

### Errors

| Code | Raised when |
|---|---|
| `doctor-bgp-prefix-threshold` | A received UPDATE took the prefix count above the maximum. Repeated refusals for one peer and family emit once per minute. |
| `doctor-bgp-notification-sent` | Ze sends any BGP NOTIFICATION to a peer. Includes operator teardown, hold-timer expiry, protocol error, and prefix-max exceeded. |
| `doctor-bgp-notification-received` | A peer sends a NOTIFICATION to Ze. |
| `doctor-bgp-session-dropped` | An Established session ends without a NOTIFICATION exchange (TCP loss, peer FIN, internal teardown without wire notification). `detail.reason` is `tcp-failure` when the transport ended, `local-close` when Ze closed the session and no NOTIFICATION reached the peer, or `adj-rib-in-invalid` when Ze could not publish an UPDATE the peer sent. |
| `doctor-bgp-send-hold-expired` | The RFC 9687 Send Hold Timer expired because Ze could send nothing to the peer for the whole duration. |
| `doctor-bgp-peer-not-reading` | Ze closed a session because the peer accepted no data for a whole write budget while it kept the TCP connection open. `detail.budget` is the budget that passed (such as `30s`). The event carries its fix and is raised in place of `doctor-bgp-session-dropped`. See [Debugging](debugging). |
| `doctor-bgp-write-path-held` | Ze closed a session while another writer still held its write path (a route write blocked on a peer that stopped reading, or a writer waiting on a plugin). `detail.notification` is `not-sent` when a NOTIFICATION was due and could not go out, otherwise `detail.waited` says how long the close waited. |
| `doctor-bgp-route-count-anomaly` | A peer's prefix count drops by more than half in a single UPDATE. |
| `doctor-bgp-path-id-release` | Ze could not read the paths an ADD-PATH peer withdrew, so some path identifiers may stay allocated. Removing that peer from the configuration releases them. |
| `doctor-bgp-forward-write-refused` | A forwarding worker could not start a write to the named peer. A later batch can succeed on the same connection. |

`doctor-bgp-session-dropped` is suppressed when `doctor-bgp-notification-sent` or `doctor-bgp-notification-received` was already raised in the same session, when the close was raised as `doctor-bgp-peer-not-reading` or `doctor-bgp-write-path-held`, or when Ze refused the session as it reached Established, which is raised under the code of that refusal. One close gives one event.

## Cross-subsystem runtime faults

Core runtime guards also raise structured errors and warnings on the report bus:

| Code | Source | Severity | Trigger |
|---|---|---|---|
| `doctor-internal-defect` | `<component>` | error | A network-input task boundary (`taskguard`) recovered a panic, or an internal BGP buffer or encoder defect occurred. The affected unit ends while Ze keeps running. Fix names `ze show crashes '|' limit name <record>` or `ze show log recent '|' limit level err`. |
| `doctor-daemon-stall-detected` | watchdog | error | The liveness watchdog detected scheduler drift past 5 seconds or a stalled subsystem probe (`config-tx-lock` held past 45 seconds or active hung handlers). Fix: `ze show system watchdog`. |
| `doctor-command-handler-hung` | command | error | A built-in operator command handler exceeded its 60-second execution deadline without returning. Fix: `ze show system goroutines '|' limit mode blocked`. |

A plugin that sends a malformed forwarding request raises the error `doctor-plugin-request-refused`, which names the plugin. Inspect it with `ze show system subsystem list`. Repeats from one plugin are limited to one event per minute.

Two warning behaviors stay aligned across `show warnings` and `show doctor`:

- **Stopped plugins owing cleanup.** When a stopped plugin still owes runtime cleanup from its predecessor, `doctor-plugin-stopped` in `show warnings` and `show doctor` share the same cleanup-owed refusal wording and daemon-restart last resort while keeping `ze request plugin restart <name>` as the `fix` field.
- **PPPoE and L2TP counter-read failures.** When a RADIUS accounting record for a PPPoE or L2TP session is sent without traffic counters because counter reads failed, `show warnings` surfaces the warning under the session subject (`pppoe:<iface>-<sid> <acct-id>` or `l2tp:<tunnel>-<session> <acct-id>`) and clears it when a later accounting record carries counters again.

`show doctor` turns the recent errors and active warnings into `doctor-recent-events` rows, one per code and subject, with the count, the last time and the fix (see [Health checks](health-checks)).

## Operator workflows

### "Is anything wrong right now?"

```bash
ze show warnings
```

If `count` is `0`, there are no active operational concerns. If not, look at each entry's `source`, `code`, and `subject`. The `message` field is enough context to act on without looking up the producer.

### "What happened to peer 10.0.0.1 in the last few minutes?"

```bash
ze show errors '|' json | jq '.errors[] | select(.subject == "10.0.0.1")'
```

The ring buffer keeps the most recent 256 events by default. For a specific peer's event history, filter by subject.

### "What triggered my alert?"

If your alerting reads `ze_peer_notifications_received_total` or the login banner count, both sources come from this bus. Correlate with:

```bash
ze show errors '|' json | jq '.errors[] | select(.code == "doctor-bgp-notification-received")'
```

### "Clear a warning I already fixed"

You do not. Warnings clear automatically when their condition resolves. For `doctor-bgp-prefix-threshold`, withdraw routes until the count drops below threshold. For `doctor-bgp-prefix-stale`, update the peer config with a fresh `updated` date and reload. The bus is state-driven, not operator-driven, and that is the point.

## The login banner

The Ze CLI login banner reads from the same bus, filtered by source `bgp`.

| Warning count | Banner |
|---|---|
| 0 | Silent. |
| 1 | Shows the detail line. |
| 2+ | Shows "N warnings" and points at `ze show warnings`. |

This is the same code path as `ze show warnings`. The banner just applies a source filter and a formatting rule. One source of truth, one answer.

## Capacity limits

The bus is bounded so that a producer bug (infinite raise loop, runaway string) cannot exhaust memory.

| Env var | Default | Maximum |
|---|---|---|
| `ze.report.warnings.max` | 1024 active warnings | 10000 |
| `ze.report.errors.max`   | 256 retained events  | 10000 |

At cap, new warnings evict the oldest-by-`updated`, and each eviction is logged at `warn` level under the code `doctor-report-bus-full`. New errors overwrite the oldest event in the ring buffer. Both losses are counted: `show doctor` reports `doctor-report-bus-full` with the cap, how many entries were lost and the export that raises the cap, and a health row whose warning may have been evicted reads degraded "report bus full" instead of healthy.

Per-field length limits (source 64, code 64, subject 256, message 1024, detail 16 keys, fix 256) prevent multi-megabyte entries from reaching the bus at all.

## See also

- [Show commands](show-commands) for the rest of the day-2 read-only surface.
- [Monitoring](monitoring) for the live event stream and the Prometheus endpoint.
- [Logging](logging) for log levels, which are separate from the report bus.

> Adapted from [main/docs/guide/operational-reports.md](https://github.com/ze-software/ze/blob/main/docs/guide/operational-reports.md).
