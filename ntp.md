> **Pre-Alpha.** This page describes behavior that may change.

Ze includes an NTP client plugin for system clock synchronization. The plugin provides a clock readiness gate that other components (interface management, BFD) can check before making time-sensitive decisions.

## Configuration

The NTP client is configured under `environment { ntp }`. The block alone does not start the client: set `enabled` to `true`.

```
environment {
    ntp {
        enabled true;
        server pool0 { address 0.pool.ntp.org; }
        server pool1 { address 1.pool.ntp.org; }
    }
}
```

Each `server` entry is keyed by a name you choose, and its `address` is an IPv4 address, an IPv6 address, or a hostname.

| Leaf | Default | Meaning |
|------|---------|---------|
| `enabled` | `false` | Ze leaves the system clock alone until this is `true`. |
| `interval` | `3600` | Seconds between synchronizations, 60 to 86400. |
| `max-step` | `3600` | Largest clock step in seconds Ze accepts; a wrong server answer cannot move the clock further. `0` removes the limit. |
| `slew-threshold` | `128` | Offset in milliseconds up to which Ze slews the clock gradually (Adjtimex); a larger offset steps it (Settimeofday). `0` always steps. |
| `server <name> address` | (none) | An NTP server. Configured servers take priority over servers learned by DHCP. |

`max-step` also limits the first synchronization. On a router with no hardware clock, whose time at start can be years off, set `max-step 0`.

Ze saves the time in its own store after each synchronization and when it stops. At the next start it applies that time only when the clock is behind it, so the clock has a sane value before the first NTP answer. There is no path to configure.

Ze also uses the NTP servers a DHCP lease carries (option 42). It does not learn them when the NTP plugin runs as a separate process.

The plugin synchronizes the system clock on startup and every `interval` thereafter. When no server replies, it asks again sooner: a burst of eight queries 2 seconds apart, then 24 rounds 16 seconds apart, then waits that double up to `interval`. A server that answers with the kiss code RATE is asked less often. A server that reports itself unsynchronized (leap indicator 3, stratum 0 on the wire, RFC 5905 Section 11.1) is rejected: the clock is not stepped and the error is recorded. The client is tested against a real chrony server for both outcomes. `show system ntp peers` lists the servers with offset, round-trip time, stratum and reachability.

## Status commands

| Command | Answer |
|---------|--------|
| `show system ntp` | The client's synchronization state. |
| `show system ntp peers` | Each server with offset, round-trip time, stratum and reachability. |
| `show system date` | The time; an enabled client adds `ntp-synced`, `ntp-source` and `ntp-offset`. |

These answers come from the running NTP process, whether it runs inside the daemon or as an external plugin. An active client with no published state yet, a disabled worker that disagrees with the accepted configuration, a failed command connection or a malformed reply is refused rather than answered with empty values. The first unsynchronized state can carry a zero offset before any server exchange; it does not claim a successful synchronization.

`show system date` refuses when the NTP state provider is unavailable, including a build without NTP support: install a build with NTP and retry `ze show system date`. A registered but unconfigured or disabled client still gives the date, without the synchronization keys. An enabled client reports what it published, including `ntp-synced false` and a zero offset.

## Clock readiness gate

The NTP plugin signals clock readiness via the event bus. Components that depend on accurate time (BFD timers, certificate validation) can wait for the clock to be synchronized before proceeding.

## See also

- [System](system) for other system-level configuration.
- [Plugins](plugins) for the plugin list.

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
