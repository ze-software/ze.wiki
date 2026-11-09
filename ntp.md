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
| `persist-path` | `/perm/ze/timefile` | Ze writes the current time here at shutdown and reads it at startup, so the clock has a sane value before the first NTP answer. |

The plugin synchronizes the system clock on startup and every `interval` thereafter. A server that reports itself unsynchronized (leap indicator 3, stratum 0 on the wire, RFC 5905 Section 11.1) is rejected: the clock is not stepped and the error is recorded. The client is tested against a real chrony server for both outcomes. `show system ntp peers` lists the servers with offset, round-trip time, stratum and reachability.

## Clock readiness gate

The NTP plugin signals clock readiness via the event bus. Components that depend on accurate time (BFD timers, certificate validation) can wait for the clock to be synchronized before proceeding.

## See also

- [System](system) for other system-level configuration.
- [Plugins](plugins) for the plugin list.
