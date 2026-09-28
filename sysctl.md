> **Pre-Alpha.** This page describes behavior that may change.

Ze includes a sysctl plugin that manages kernel parameters with named profiles. Profiles group co-dependent tunables so operators can apply a coherent set of sysctls per interface unit.

## Built-in profiles

| Profile | Use case |
|---------|----------|
| `dsr` | Direct Server Return: disable RP filter, enable ARP announce/ignore. |
| `router` | IP forwarding enabled, proxy ARP, standard RP filter. |
| `hardened` | Strict RP filter, SYN cookies, no IP forwarding. |
| `multihomed` | Multiple uplinks: loose RP filter, ARP filtering. |
| `proxy` | Proxy ARP enabled, forwarding enabled. |

## Configuration

```
sysctl {
    profile router;
}
```

Profiles can also be applied per interface unit:

```
interface {
    ethernet uplink {
        mac { address 00:1a:2b:3c:4d:5e; }
        unit 0 {
            sysctl {
                profile router;
            }
        }
    }
}
```

## Three-layer precedence

1. **Global defaults** from the built-in profile definitions.
2. **Interface-level profiles** override globals for that interface.
3. **Explicit per-interface sysctl leaves** (e.g., `ipv4 { forwarding }`) override profile values.

## CLI commands

The `ze sysctl` command reads the registered keys and profiles without a running daemon:

```
ze sysctl list                       # List every known key with its description
ze sysctl describe <key>             # Detail for one key
ze sysctl list-profiles              # List every registered profile
ze sysctl describe-profile <name>    # Detail for one profile, as JSON
```

Active values need the daemon. `ze sysctl show` and `ze sysctl set` only print a hint and exit with an error; use the daemon CLI instead (`ze cli -c "..."` or SSH):

| Command | Description |
|---------|-------------|
| `show sysctl` | All active keys, with their source and whether they persist |
| `show sysctl keys` | Every known key with its description |
| `show sysctl key <key>` | Detail for one key |
| `show sysctl profiles` | Every registered profile |
| `show sysctl profile <name>` | Detail for one profile |
| `set sysctl <key> <value>` | Set a transient value |

## See also

- [Interfaces](configuration-interfaces) for per-interface tuning leaves.
- [System](system) for system-level configuration.
- [Plugins](plugins) for the plugin list.
