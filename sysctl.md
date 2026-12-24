> **Pre-Alpha.** This page describes behavior that may change.

Ze manages kernel tunables (sysctls) from config. A `setting` writes one key for the host; a named profile groups co-dependent per-interface tunables that an interface unit applies by name. Ze records each key's value before it first writes it, restores that value when the key leaves the config, and restores every saved value on a clean stop.

## Built-in profiles

Ze ships five profiles. Every key carries an `<iface>` placeholder that Ze replaces with the name of the unit the profile is applied to.

| Profile | Purpose | Keys set |
|---------|---------|----------|
| `dsr` | Direct Server Return: ARP tuning for a loopback VIP | `arp_announce 2`, `arp_ignore 1` |
| `router` | IPv4 and IPv6 forwarding | `net.ipv4.conf.<iface>.forwarding 1`, `net.ipv6.conf.<iface>.forwarding 1` |
| `hardened` | Anti-spoofing | `rp_filter 1` (strict), `log_martians 1`, `arp_filter 1` |
| `multihomed` | Prevent ARP flux on multi-NIC hosts | `arp_filter 1` |
| `proxy` | Answer ARP for non-local IPs | `proxy_arp 1`, `arp_accept 1` |

The IPv4 keys are `net.ipv4.conf.<iface>.<name>`. `ze sysctl describe-profile <name>` prints the exact set.

## Configuration

Host-wide keys use kernel-native names:

```
sysctl {
    setting net.core.somaxconn {
        value 4096;
    }
}
```

A known key is checked against its type and range at commit (a bool key takes 0 or 1). An unknown key is accepted, and the kernel then refuses a value it cannot take. Ze turns each dot into a path separator under `/proc/sys`, except inside an interface name under `net.ipv4.conf` or `net.ipv6.conf`, so `eth0.100` reaches `net/ipv4/conf/eth0.100`.

A few known keys also refuse a value Ze cannot run with. `net.mpls.ip_ttl_propagate 0` is refused: with it, Linux writes `net.mpls.default_ttl` into every MPLS label Ze pushes instead of the packet's IP TTL, which RFC 3032 Section 2.4.3 forbids. Leave the key unset (the kernel default is 1) or set it to 1. `net.ipv4.route.mtu_expires` and `net.ipv6.route.mtu_expires`, the aging period of a learned path MTU (IPsec tunnels included, see [IPsec: Path MTU of a tunnel](ipsec#path-mtu-of-a-tunnel)), are known keys taking 1 to 2147483 seconds.

A unit applies up to ten profiles with `sysctl-profile`. They apply in order, and the last one wins on a key two profiles both set:

```
interface {
    ethernet uplink {
        unit 0 {
            sysctl-profile [ router hardened ];
        }
    }
}
```

A user-defined profile (at most 50, each with at most 50 settings) is declared under `sysctl { profile <name> { setting <key> { value ...; } } }`. One with the name of a built-in profile replaces it for every unit. A profile key with no `<iface>` placeholder is written once, for the host.

The per-unit `ipv4` and `ipv6` leaves (for example `ipv4 { forwarding }`) are also sysctl writes, which the interface component hands to the sysctl component to perform. While any unit forwards IPv6, Ze also holds `net.ipv6.conf.all.forwarding` at 1, because Linux forwards IPv6 only while that switch is on.

## Value precedence

Each key has three layers, and the highest one set is written:

1. **Config.** `sysctl` settings and values derived from interface config. Persistent and authoritative.
2. **Transient.** `set sysctl <key> <value>` from the CLI. Lost at restart.
3. **Default.** A value a plugin needs (for example forwarding for the kernel FIB plugin). When two plugins claim the same key, removing one promotes the other's claim instead of dropping the key back to its original value.

`show sysctl` names the layer each active value comes from.

`ze doctor` reports `doctor-sysctl-procfs` when the process cannot write the `/proc/sys` tree it needs.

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
| `show sysctl keys \| limit key <key>` | Detail for one key |
| `show sysctl profiles` | Every registered profile |
| `show sysctl profiles \| limit profile <name>` | Detail for one profile |
| `set sysctl <key> <value>` | Set a transient value |

## See also

- [Interfaces](configuration-interfaces) for per-interface tuning leaves.
- [System](system) for system-level configuration.
- [Plugins](plugins) for the plugin list.

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
