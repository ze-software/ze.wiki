> **Pre-Alpha.** This page describes behavior that may change.

Ze includes a full BFD implementation (RFC 5880/5881/5882/5883) as a plugin. BFD detects forwarding failures in tens to hundreds of milliseconds, one or two orders of magnitude faster than BGP keepalives. BGP peers opt in by adding a `bfd { }` block in their connection config.

## When to use it

| Scenario | BFD value |
|----------|----------|
| eBGP transit session | Sub-second failure detection without waiting for BGP hold time (default 90 s). |
| iBGP over a loopback | Multi-hop BFD can accelerate route reconvergence if the IGP alone is too slow. |
| Static route to a gateway | Withdraw the route when the gateway stops forwarding, even if the physical link is up. |

Do not use BFD between two routers where the IGP already runs fast BFD. The redundant sessions double the packet rate and can amplify instability.

## Configuration

### Profiles

Profiles are named bundles of timer and feature parameters. Sessions reference a profile by name.

```
bfd {
    profile fast-link {
        desired-min-tx-us   50000;    # 50 ms
        required-min-rx-us  50000;
        detect-multiplier   3;        # 150 ms detection time
    }
    profile ibgp-loopback {
        desired-min-tx-us   300000;
        required-min-rx-us  300000;
        detect-multiplier   5;
    }
}
```

All interval fields are in **microseconds** (RFC 5880 convention).

| Leaf | Range | Default | Meaning |
|------|-------|---------|---------|
| `desired-min-tx-us` | 1 - 4294967295 | 300000 | Local target transmit rate. |
| `required-min-rx-us` | 0 - 4294967295 | 300000 | Minimum inter-packet gap the local end can handle. |
| `detect-multiplier` | 1 - 255 | 3 | Consecutive missed packets that trigger Down. |
| `passive` | boolean | false | Wait for the peer's first packet instead of transmitting from creation. A single-hop session using a passive profile is refused (RFC 5881 Section 3 requires both ends to be Active): a configured session at load, a BGP peer or static next-hop naming the profile at commit. |

### Authentication

Profiles can carry an `auth { ... }` block for RFC 5880 S6.7 authentication. Five types are supported: `simple-password`, `keyed-md5`, `meticulous-keyed-md5`, `keyed-sha1`, and `meticulous-keyed-sha1`.

For `simple-password`, RFC 5880 Section 6.7.2 bounds the password at 1 to 16 bytes, and Ze enforces that bound. The Auth Len field is the password length plus 3.

```
bfd {
    persist-dir "/var/lib/ze/bfd";
    profile authenticated-fast {
        desired-min-tx-us   50000;
        required-min-rx-us  50000;
        detect-multiplier   3;
        auth {
            type   meticulous-keyed-sha1;
            key-id 7;
            secret "BFD-SHARED-SECRET-V1";
        }
    }
}
```

A keyed secret is at most 16 bytes for `keyed-md5` and `meticulous-keyed-md5` (RFC 5880 Section 6.7.3) and at most 20 bytes for `keyed-sha1` and `meticulous-keyed-sha1` (Section 6.7.4). A longer secret is refused, never truncated.

A received Sequence Number must lie within 3 x Detect Mult ahead of the last one accepted, and strictly ahead of it for the meticulous types; anything outside that window is discarded as a replay. The first packet of a session sets that floor before its digest is checked, in the order RFC 5880 Section 6.7.3 gives. Ze does not yet clear the floor after two Detection Times of silence (RFC 5880 Section 6.8.1), so a floor stays until the session is recreated.

A non-empty `persist-dir` turns on persistence of the last TX sequence per session. The value is stored under `meta/bfd/auth/<session>` in the daemon's `database/` tree; the path itself is kept only as an opt-in switch and does not select a second directory. A Meticulous session then resumes above its saved sequence floor after a restart. Without it, the session re-synchronises with the peer's replay window.

### Echo mode

Profiles may carry an `echo { desired-min-echo-tx-us N }` block for RFC 5880 S6.4 Echo mode. Echo mode is valid only on single-hop sessions (RFC 5883 Section 3). A configured multi-hop session using an echo profile is refused at load, and a multi-hop BGP peer naming one is refused at commit.

```
bfd {
    profile fast-echo {
        desired-min-tx-us   100000;
        required-min-rx-us  100000;
        echo {
            desired-min-echo-tx-us 50000;
        }
    }
}
```

### Enabling BFD on a BGP peer

Add a `bfd { }` container inside a BGP peer's `connection { }` block:

```
bgp {
    peer peer1 {
        connection {
            local  { ip 192.0.2.1; }
            remote { ip 192.0.2.2; }
            bfd {
                enabled true;
                mode single-hop;
                profile fast-link;
            }
        }
        session {
            asn { local 65001; remote 65002; }
            router-id 192.0.2.1;
            family { ipv4/unicast; }
        }
    }
}
```

On session Established, the reactor opens a BFD session. When BFD reports Down, the reactor tears the BGP session with RFC 9384 Cease NOTIFICATION subcode 10 ("BFD Down") without waiting for the hold timer.

A neighbour taking BFD to AdminDown (for maintenance, say) does NOT tear the BGP session down, in either mode. RFC 5882 Section 4.2 says a client "SHOULD NOT take any control protocol action" on that transition, because AdminDown says nothing about the data path.

OSPF and a BGP peer to the same neighbour over the same link share one BFD session (RFC 5882 Section 4.4), instead of opening two.

### Profile checks

A BGP peer or a static next-hop that names a BFD `profile` is checked against the `bfd` block at startup, at commit and at SIGHUP reload. An undefined profile, a passive profile on a single-hop peer, and an echo profile on a multi-hop peer are each refused, naming the peer. An edit that touches only the `bfd` block is checked too, so deleting a profile a peer still names is refused. At startup the refusal stops the daemon.

`ze config validate` runs the check for a static next-hop's `bfd-profile`, but not for a BGP peer: it reports such a file valid and only the daemon refuses it. In a build that carries no BFD at all, a peer naming a profile stops the daemon from starting.

### Strict mode

Plain BFD is a failure detector: it opens after BGP is up, so a peer whose control plane answers while its forwarding path is broken still establishes. Strict mode (`draft-ietf-idr-bgp-bfd-strict-mode`) holds the BGP session out of Established until the BFD session to that neighbour is Up.

```
bfd {
    enabled   true;
    mode      single-hop;
    profile   fast-link;
    strict    true;
    hold-time 30;
}
```

| Leaf | Default | Meaning |
|------|---------|---------|
| `strict` | false | Advertise BGP capability 74 in every OPEN, open the BFD session before the BGP FSM starts and keep it across retries, and hold the session in OpenSent (KEEPALIVE withheld) until BFD is Up. |
| `hold-down` | 0 ms | How long BFD must stay Up before BGP may establish. Zero establishes on the first Up. A non-zero value damps a flapping link. |
| `hold-time` | 30 s (1..65535) | Maximum wait for BFD after the peer's OPEN, used only when the negotiated BGP hold time is zero. On expiry Ze sends Cease subcode 10 (BFD Down) and returns to Idle. |

Both speakers must advertise capability 74. Against a peer that does not, Ze establishes normally and BFD stays a failure detector. With a non-zero BGP hold time, the ordinary hold timer ends a wait for a BFD session that never comes up. While held, `show bgp peer list` and `show bgp peer detail` carry a `bfd-sub-state` field. A strict peer with no BFD plugin loaded stays down rather than run without the check.

Set the BGP hold time long enough to cover the hold-down (draft Section 10), and authenticate BFD (Section 12): anything that stops BFD coming Up now stops BGP too.

### Multi-hop

For iBGP between loopbacks:

```
bfd {
    enabled true;
    mode multi-hop;
    min-ttl 250;
    profile ibgp-loopback;
}
```

`mode multi-hop` uses UDP port 4784 and skips GTSM. `min-ttl` must be `256 - max-hops`.

### Standalone sessions

Sessions without a protocol client:

```
bfd {
    single-hop-session 192.0.2.254 {
        local     192.0.2.1;
        interface eth0;
        profile   gateway;
    }
    multi-hop-session 198.51.100.7 {
        local   10.0.0.1;
        profile gateway;
        min-ttl 254;
    }
}
```

## Operator commands

| Command | Description |
|---------|-------------|
| `show bfd sessions` | All sessions with state, timers, packet counts. |
| `show bfd session <peer>` | Single session detail with transition history. |
| `show bfd profile` | Resolved profiles. |

## Prometheus metrics

| Metric | Type | Meaning |
|--------|------|---------|
| `ze_bfd_sessions` | gauge | Live session count by state, mode, VRF. |
| `ze_bfd_transitions_total` | counter | State changes by from/to/diag/mode. |
| `ze_bfd_detection_expired_total` | counter | Detection-timer expirations. |
| `ze_bfd_tx_packets_total` | counter | Control packets transmitted. |
| `ze_bfd_rx_packets_total` | counter | Control packets received. |

## Transport hardening

Single-hop BFD enforces GTSM (RFC 5082): packets are sent with TTL=255 and received packets with any other TTL are silently discarded. Multi-hop sessions use `min-ttl` as a weaker replacement. TX jitter per RFC 5880 S6.8.7 is applied automatically.

One socket serves every session of a (VRF, mode) pair. Only a session pinned in the `bfd` block binds that socket to a device (`SO_BINDTODEVICE`); a session a protocol asks for at runtime (every BGP peer and OSPF neighbour) never does. A running loop cannot be rebound: a reload asking for a different device logs a warning naming both devices, and the sessions keep transmitting from the original one until Ze restarts. A session's `interface` leaf still keys the session and still drives the per-session RFC 5881 Section 5 TTL check.

On Linux the socket requests `IP_PKTINFO` and `IPV6_RECVPKTINFO`, which is how a Control packet carrying no discriminator finds its session (RFC 5880 Section 6.8.6).

## What is not yet supported

| Feature | RFC | Status |
|---------|-----|--------|
| Demand mode | 5880 S6.6 | Not implemented. Rarely deployed. |
| Seamless BFD (S-BFD) | 7880, 7881 | Not implemented. |
| Micro-BFD on LAG | 7130 | Not implemented. |
| Multipoint BFD | 8562 | Not implemented. |

## See also

- [In-tree BFD guide](https://github.com/ze-software/ze/blob/main/docs/guide/bfd.md) for the full reference.
- [Plugins](plugins) for the plugin list.

> Adapted from [main/docs/guide/bfd.md](https://github.com/ze-software/ze/blob/main/docs/guide/bfd.md).
