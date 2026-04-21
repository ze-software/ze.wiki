> **Pre-Alpha.** This page describes behavior that may change.

Ze implements RFC 7854 BMP in both directions: as a **receiver** (accepting feeds from routers) and as a **sender** (streaming state to collectors). Adj-RIB-Out support per RFC 8671 is included.

## Configuration

### Receiver

The receiver listens for TCP connections from BMP-enabled routers:

```
environment {
    bmp {
        enabled true;
        server default {
            ip 0.0.0.0;
            port 11019;
        }
        max-sessions 100;
    }
}
```

| Field | Default | Description |
|-------|---------|-------------|
| `enabled` | false | Enable BMP receiver. |
| `server` | - | Named listener endpoints (same pattern as SSH/web). |
| `port` | 11019 | Listen TCP port (IANA assigned for BMP). |
| `max-sessions` | 100 | Maximum concurrent BMP sessions (1-1000). |

Multiple listeners are supported. Port conflicts with other ze listeners are detected at config commit time.

### Sender

The sender connects to external BMP collectors:

```
bgp {
    bmp {
        sender {
            collector monitoring-station {
                address 10.0.0.100;
                port 11019;
            }
            route-monitoring-policy pre-policy;
            statistics-timeout 0;
        }
    }
}
```

| Field | Default | Description |
|-------|---------|-------------|
| `collector` | - | Named collector endpoints. |
| `route-monitoring-policy` | all | `pre-policy` (Adj-RIB-In), `post-policy` (Adj-RIB-Out, RFC 8671), or `all`. |
| `statistics-timeout` | 0 | Seconds between statistics reports (0 = disabled). |

The sender reconnects automatically with exponential backoff (30s to 720s).

## CLI commands

| Command | Description |
|---------|-------------|
| `ze bmp sessions` | Active BMP receiver sessions (router address, sysName, uptime). |
| `ze bmp peers` | Monitored BGP peers (AS, BGP ID, up/down status). |
| `ze bmp collectors` | Sender collector connection status. |

## Protocol details

Ze handles all 7 BMP message types:

| Type | Receiver | Sender |
|------|----------|--------|
| Initiation | Parses sysName/sysDescr | Sends ze identity on connect |
| Termination | Closes session cleanly | Sends before disconnect |
| Peer Up | Tracks monitored peer | Sends on BGP Established |
| Peer Down | Marks peer down | Sends on BGP session close |
| Route Monitoring | Decodes inner BGP UPDATE | Wraps received/sent UPDATEs |
| Statistics Report | Stores per-peer counters | Periodic (if configured) |
| Route Mirroring | Logs raw BGP PDUs | Not implemented (follow-up) |

### Adj-RIB-Out (RFC 8671)

The sender wraps sent BGP UPDATEs as Route Monitoring with O+L flags (post-policy). The `route-monitoring-policy` controls which direction(s) are streamed.

## Limitations

- Peer Up messages contain minimal synthetic OPENs built from AS metadata. Capabilities are not reflected.
- Per-NLRI ribout dedup is not yet implemented; all UPDATEs are forwarded as-is.
- Loc-RIB monitoring (RFC 9069) is not yet wired.
- Route Mirroring encoding on the sender side is not implemented.

## See also

- [In-tree BMP guide](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/bmp.md) for the full reference.
- [Plugins](plugins) for the plugin list.

> Adapted from [main/docs/guide/bmp.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/bmp.md).
