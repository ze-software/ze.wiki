> **Pre-Alpha.** This page describes behavior that may change.

Ze implements RFC 7854 BMP in both directions: as a **receiver** (accepting feeds from routers) and as a **sender** (streaming state to collectors). Adj-RIB-Out support per RFC 8671 and Loc-RIB monitoring per RFC 9069 are included. BMP is supported in the first release alongside BGP.

## Configuration

### Receiver

The receiver listens for TCP connections from BMP-enabled routers:

```text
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

The BMP receiver binds `::` dual-stack, so `::` alone already accepts IPv4 collectors on its port. `::` beside `0.0.0.0` (or any IPv4 address) on one port is refused, because the IPv4 bind could never succeed.

| Field | Default | Description |
|-------|---------|-------------|
| `enabled` | false | Enable BMP receiver. |
| `server` | - | Named listener endpoints (same pattern as SSH/web). |
| `port` | 11019 | Listen TCP port (IANA assigned for BMP). |
| `max-sessions` | 100 | Maximum concurrent BMP sessions (1-1000). |
| `route-action` | monitor | `monitor` is the only value: routes go to the BMP RIB for visibility, never to best-path selection or the FIB. Any other value, such as `redistribute`, is refused at load or reload, naming the leaf and the accepted value. |

Multiple listeners are supported. Port conflicts with other ze listeners are detected at config commit time.

BMP is unauthenticated, unencrypted TCP. Limit which routers may connect with the `allow-from` and `deny-from` source access lists in the `bmp` block (addresses, prefixes, or `@<address-group>`). Ze closes a refused connection at once and counts it in `ze_bmp_source_refused_total`.

### Sender

The sender connects to external BMP collectors:

```text
bgp {
    router-id 192.0.2.1;
    session { asn { local 65000; } }
    bmp {
        sender {
            collector monitoring-station {
                address 10.0.0.100;
                port 11019;
            }
            route-monitoring-policy pre-policy;
            loc-rib true;
            statistics-timeout 0;
        }
    }
}
```

| Field | Default | Description |
|-------|---------|-------------|
| `collector` | - | Named collector endpoints. |
| `route-monitoring-policy` | all | `pre-policy` (Adj-RIB-In), `post-policy` (Adj-RIB-Out, RFC 8671), or `all`. |
| `adj-rib-out-pre-policy` | false | Stream pre-policy Adj-RIB-Out candidate UPDATEs with flags O=1 and L=0 before outbound policy runs (RFC 8671 Section 5.2). |
| `route-mirroring` | false | Stream verbatim copies of every BGP message (OPEN, UPDATE, NOTIFICATION, KEEPALIVE, ROUTE-REFRESH) as Route Mirroring (RFC 7854 Section 4.7). |
| `loc-rib` | false | Stream local RIB best-path changes as Loc-RIB Route Monitoring (RFC 9069, Peer Type 3). |
| `statistics-timeout` | 0 | Seconds between Statistics Reports (0 = disabled). Each tick sends one report per established BGP peer to every collector. |

The sender reconnects automatically with exponential backoff (30s to 720s).

### What a configuration change does

A change to the monitoring configuration bounces each affected PEER, not the
transport. RFC 8671 Section 7.2 requires the session to be "bounced with a Peer
Down/Peer Up sequence" when the monitoring configuration changes. The BMP
session stays up, so the collector keeps its connection, and the peer's
monitoring state is reset.

The Peer Down carries reason 5, PeerDownDeconfigured. RFC 7854 Section 4.9
defines it as "Information for this peer will no longer be sent to the
monitoring station for configuration reasons", and adds that it "does not,
strictly speaking, indicate that the peer has gone down". That is correct here,
because the BGP session is untouched. Reason 2, which reports that the local
system closed the session, would tell the collector something false about the
peer.

A change is compared against the configuration in force, so it reaches only the
collectors it affects. Adding one neighbor no longer ends the session of a
collector the operator never touched. A Peer Down implicitly withdraws every
route the collector holds for that peer.

#### Routes follow the bounce

Each Peer Up, including the Peer Up a configuration change sends, is followed by a snapshot of that peer's Adj-RIB and an End-of-RIB marker, so the collector's view of a monitored peer is rebuilt at once rather than staying empty until the peer's next UPDATE. A receiver-side reload that adds, moves, or disables a listener rebinds it without disturbing the other listeners.

Receiver listeners change atomically. Startup installs every requested listener or returns a configuration error without leaving a partial set. A commit that changes the listeners binds every added address before closing any removed one; if one bind fails, the commit is refused and the previous listeners and session limits stay in force. A reload keeps unchanged listener sockets and their sessions, and closing a removed listener stops new connections while the sessions it already accepted continue. When the kernel cannot bind a replacement while the old listener is active, such as an incompatible specific-address and wildcard pair on one port, the replacement is refused and the old listener stays; the refusal names the endpoint and prints the exact repair command. An explicit external BMP process follows its plugin failure policy, so its failure does not always stop the daemon.

## CLI commands

| Command | Description |
|---------|-------------|
| `show bmp \| sessions` | Active BMP receiver sessions (router address, sysName, uptime). |
| `show bmp \| peers` | Monitored BGP peers (AS, BGP ID, up/down status), OPEN address families, ordered information strings, each peer's `rib-peer` (the key its pre-policy Adj-RIB-In routes are stored under), and `rib-feeds`: each stream the router has sent for the peer since its Peer Up, with the key of that stream's routes. |
| `show bmp \| collectors` | Sender collector connection status. |
| `show rib bmp` | All BMP-monitored routes. `show rib bmp \| limit peer <key>` shows one stream of one peer. |

In a shell, quote the pipe (`ze show bmp '|' peers`) or pass the command to `ze cli -c "..."`.

## Protocol details

Ze handles all 7 BMP message types:

| Type | Receiver | Sender |
|------|----------|--------|
| Initiation | Parses sysName/sysDescr | Sends the system identity on connect |
| Termination | Closes session cleanly | Sends before disconnect |
| Peer Up | Tracks monitored peer | Sends on BGP Established: connected local address, both ports, remote BGP ID (IPv4 zero-padded), then an Adj-RIB snapshot and End-of-RIB |
| Peer Down | Marks peer down | Sends on BGP session close or detach, only for a peer whose Peer Up was sent (RFC 7854 Section 3.3), with the Data the reason promises: reason 1 or 3 with the NOTIFICATION PDU Ze sent or received; 5 for a peer removed from the config; 4 with no Data when the transport ended with no NOTIFICATION; otherwise 2 with the two-octet RFC 4271 FSM event code (Event 8, AutomaticStop, is `0008`). A Graceful Restart peer Ze drops because its forwarding is congested is reason 2 with Event 18 (`0012`) |
| Route Monitoring | Decodes inner BGP UPDATE | Wraps received/sent UPDATEs |
| Statistics Report | Stores per-peer counters | Every `statistics-timeout` seconds, one report per established peer, carrying Stat Type 13 (duplicate UPDATEs received) |
| Route Mirroring | Logs raw BGP PDUs | Wraps every BGP PDU when `route-mirroring true` (RFC 7854 Section 4.7) |

### Adj-RIB-Out (RFC 8671)

The sender wraps sent BGP UPDATEs as Route Monitoring with O+L flags (post-policy). The `route-monitoring-policy` controls which direction(s) are streamed. With `adj-rib-out-pre-policy true`, the sender also streams pre-policy Adj-RIB-Out candidate UPDATEs with flags O=1 and L=0 before outbound policy runs (RFC 8671 Section 5.2).

A Peer Up for a monitored BGP peer carries that peer's real sent and received
OPEN messages, so the collector sees the capabilities the session negotiated.
Ze caches both at session establishment, and it sends no Peer Up until it holds
them.

### Loc-RIB monitoring (RFC 9069)

Setting `loc-rib true` on the sender streams the router's own best paths (post best-path selection) to collectors, in addition to the Adj-RIB-In/Adj-RIB-Out feeds. Ze subscribes to the RIB's best-change events and reconstructs a Route Monitoring UPDATE for each change, carrying a Loc-RIB per-peer header (Peer Type 3):

- The Peer Address is 0 (not applicable to a Loc-RIB). RFC 9069 Section 5.1 requires the Peer AS to be "set to the primary router BGP autonomous system number", so Ze sends the local AS there, and the Peer BGP ID is the local router-id. Both come from the configured `bgp router-id` and local ASN, so a collector sees the right identity even before any BGP peer comes up.
- Exactly one Loc-RIB Peer Up is sent per RIB instance, before the first Route Monitoring. RFC 9069 Section 5.2 requires a fabricated sent OPEN whose capabilities "MUST include the 4-octet ASN", so Ze builds one carrying the 4-octet ASN capability, one Multiprotocol capability per family the dump covers, and the Extended Next Hop capability (RFC 8950) for IPv4 unicast with an IPv6 next hop, because an IPv4 best path learned with an IPv6 next hop travels in MP_REACH_NLRI with AFI 1, which a collector decodes only under that capability. The OPEN advertises the same family list the dump closes with an End-of-RIB marker.
- Enabling monitoring triggers a full-table replay, so a collector that connects later still receives the current Loc-RIB, not just changes from that point on.
- A Loc-RIB Peer Down is sent on shutdown to signal the end of monitoring.
- Each Route Monitoring carries the best path's own stored attributes (ORIGIN, LOCAL_PREF, MED, communities and the rest). AS_PATH keeps its stored segment types and four-octet ASNs, including an explicitly empty path for a locally sourced route; the flattened display path never replaces it. The next hop is the resolved one. A best change that lacks its next hop, its attribute set, ORIGIN or AS_PATH is refused and logged with the prefix and the cause, rather than sent with invented values. A stored attribute change is sent even when the selected peer, next hop and metrics stay the same.
- If a Loc-RIB update cannot be queued for a collector, Ze logs a warning naming the collector and the error and keeps sending to the other collectors. The failure is also kept as an error event, so `show errors` and the daemon's `show doctor` show it even after the collector reconnects. `ze show bmp collectors` shows the collector sessions.

`loc-rib true` needs the internal BMP plugin. Startup and reload refuse the mode, before any BMP session starts, when the live BGP RIB event feed is not available, which is the case for an external BMP process: that process has no transport for the feed. Replace it with `bus { endpoint bmp { internal bgp-bmp; } }`. Offline config parsing checks only the syntax.

#### Every connection is a fresh session, and the dump always closes

A BMP session carries no state across TCP connections, so a collector that connects, or reconnects after a drop, is told everything again in RFC 7854 Section 5 order: Initiation, a Peer Up for every established BGP peer (with its Adj-RIB snapshot and per-family End-of-RIB), and then (with `loc-rib true`) the Loc-RIB Peer Up, every dumped Loc-RIB Route Monitoring message bound strictly to the requesting collector connection, and only then the IPv4 unicast and IPv6 unicast End-of-RIB markers once `bgp-rib` signals `bgp-rib/replay-complete` after the final batch.

A family the dump carried no route for still gets its marker, so a table with IPv6 populated and IPv4 empty closes both, and a wholly empty Loc-RIB closes both as well. RFC 4724 section 4 requires the marker "including the case when there is no update to send" for an address family, and RFC 7854 section 5 imports that definition for the BMP dump. Without it a collector cannot tell an empty table from a dump still in flight.

Each Loc-RIB dump carries a correlation token (`replay-id`) bound to the requesting collector connection, and that token survives JSON encoding alongside `replay` so forked `bgp-rib` chunks stay scoped to the requesting collector and precede the End-of-RIB markers. `bgp-rib` serializes replay emission against concurrent incremental withdrawals so a withdrawn route is never revived on a collector, and withholds completion if any batch fails to emit. A replay another subsystem asks for still fans out to every collector as Route Monitoring, because those routes are real, but it closes no family.

If `bgp-rib` stops answering for 30 seconds without sending a batch or `bgp-rib/replay-complete`, Ze logs a warning and resets the waiting collector session without sending End-of-RIB or Termination so its reconnect requests a fresh dump.

Reconnection is not immediate: after a connection ends Ze waits out its reconnect interval before redialing, so a flapping collector cannot drive a dump loop.

### A slow collector cannot stall BGP

Nothing that produces a BMP message writes to the collector socket. Each message is copied into that collector's transmit queue, and the session's own goroutine drains it, so an unresponsive collector costs the BGP RIB a memory copy rather than a blocking write.

The queue is bounded in bytes, 256 MiB per collector, sized to absorb a full Loc-RIB dump. The bound is not what catches a collector that stops reading outright: the drain's per-write deadline catches that one in seconds, long before 256 MiB accumulates. The bound bites for the other shape, a collector that keeps reading but steadily slower than Ze produces, where every write succeeds and it is the backlog that grows. In either case Ze logs `bmp: collector connection stalled, resetting session` and resets the session with a plain TCP close, with no Termination message, because the session is abandoned rather than shut down. The collector's next connection gets a complete fresh session. A message is never silently dropped: either it is delivered, or the session that owed it is reset.

Stopping a collector session is different. It sends a Termination message (RFC 7854 section 4.5) and then closes the TCP connection. When a socket write is already in flight to a collector that is not reading, Ze gives it one second and closes anyway rather than delaying the shutdown of the other collectors.

## Looking glass integration

When the BMP receiver is enabled, monitored routes are stored in the RIB under a separate "bmp" protocol namespace. These routes are visible through dedicated looking glass endpoints and CLI commands but never enter best-path selection or the FIB.

A BMP receiver is a monitoring station: RFC 7854 defines no use of the routes it is told about, and a Route Monitoring message carries another router's unprocessed Adj-RIB-In over a session with no authentication. That is why `route-action` accepts only `monitor`, and why Ze never feeds those routes to best-path selection.

### API endpoints

| Endpoint | Description |
|----------|-------------|
| `GET /api/looking-glass/protocols/bmp` | List BMP-monitored peers. |
| `GET /api/looking-glass/routes/bmp/{name}` | Routes from a specific BMP peer. |

The `{name}` parameter is the composite peer key in `<router>:<peer-address>` format (e.g., `10.0.0.1:12345:192.168.1.1`, or `[2001:db8::8]:4000:2001:db8::1` for an IPv6 router). Responses follow the birdwatcher format for compatibility with Alice-LG.

A router can send up to four streams of routes for one peer, and Ze keeps them apart so one never overwrites another:

| Stream | Key |
|---|---|
| Adj-RIB-In, pre-policy | `<router>:<peer-address>` |
| Adj-RIB-In, post-policy | the same key, then `:adj-rib-in-post-policy` |
| Adj-RIB-Out, pre-policy | the same key, then `:adj-rib-out-pre-policy` |
| Adj-RIB-Out, post-policy | the same key, then `:adj-rib-out-post-policy` |

### Route lifecycle

- **Injection**: Route Monitoring messages inject BGP UPDATE routes under a BMP-specific ProtocolID, under the key of their stream. A peer the router reports with the A flag set carries a two-octet AS_PATH, and Ze reconciles it to four octets as a BGP session would (RFC 6793). A malformed inner UPDATE is treated as RFC 7606 says and reported as `doctor-bgp-injected-update-malformed`.
- **Peer Down**: All routes for the monitored peer are withdrawn, from every stream.
- **Internal error**: a Ze defect one router's message reaches ends only that router's session. The connection closes with nothing sent back (RFC 7854 Section 3.2: no BMP message is ever sent from the station to the router), its routes are withdrawn as at any session end, and the other routers' sessions continue. Ze logs it at ERROR with the router, the message type and the stack, counts it in `ze_task_panics_total{component="bmp",task="receive"}`, and writes a crash record that `ze show crashes` lists.
- **Session disconnect**: All routes for all peers of that router are withdrawn.
- **Best-path isolation**: BMP routes are stored under a separate ProtocolID. The best-path algorithm only iterates BGP peers, so BMP routes are automatically excluded with zero filter code.

BMP routes are separate from BGP routes: `show rib bgp` excludes BMP-monitored routes, and `show rib bmp` excludes real BGP routes.

## Limitations

- Statistics Reports carry only Stat Type 13. The other thirteen RFC 7854 counters describe state the BMP plugin does not hold, and RFC 7854 Section 4.8 forbids an empty report.

## See also

- [Looking Glass](looking-glass) for the web UI and API that displays BMP routes.
- [Plugins](plugins) for the plugin list.

> Adapted from [main/docs/guide/bmp.md](https://github.com/ze-software/ze/blob/main/docs/guide/bmp.md).
