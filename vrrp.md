> **Pre-Alpha.** This page describes behavior that may change.

VRRP gives a LAN a gateway address that survives the loss of the router holding it. Two or more routers share a virtual IP; one is Active (Master) and answers for it, the others wait. If the Active router dies, a Backup takes the address over, and the hosts on the segment never change their default gateway.

Ze implements [RFC 9568](https://www.rfc-editor.org/rfc/rfc9568.html) (VRRPv3, IPv4 and IPv6) by default, and [RFC 3768](https://www.rfc-editor.org/rfc/rfc3768.html) (VRRPv2, IPv4 only) as a per-group opt-in for talking to older equipment.

> **Status: Experimental.** The implementation is complete, its wire format is asserted against golden frames under QEMU, and it interoperates with keepalived 2.3.1 across election, node-death failover, and graceful-stop scenarios (including virtual-MAC ownership of the virtual IP), but it has not yet been proven in production.

The Docker interop lab runs `vrrp-mastership-keepalived` (`./le integration interop`).
Ze at priority 200 and keepalived 2.3.1 at 100 contend for one virtual IP on a
shared segment, VRID 10, VRRPv3 pinned on both sides. Every assertion reads which
container owns the address with `ip -o -f inet addr` inside that container, never
from Ze's own output. The three phases are: Ze holds the address alone and
continuously for longer than keepalived's Active_Down_Interval; keepalived takes it
over inside its own Active_Down_Interval when Ze is sent SIGTERM, which only Ze's
RFC 9568 Section 6.4.3 Priority 0 shutdown advertisement makes possible; and Ze
returns, preempts, and keepalived releases. Split brain is asserted separately: two
owners is what a scenario watching only its own side would call a pass.

VRRP is a compile-time feature (`ze_vrrp` build tag) and a plugin: remove the plugin and every VRRP feature (config surface, `show vrrp`, metrics, doctor checks) vanishes with it.

## Configuration

A VRRP group lives under the interface unit's address family, next to the addresses it backs:

```
interface {
    backend netlink;
    ethernet eth0 {
        unit 0 {
            ipv4 {
                address [ 192.0.2.251/24 ];
                vrrp {
                    group uplink {
                        vrid 10;
                        virtual-address [ 192.0.2.1 ];
                        priority 200;
                    }
                }
            }
        }
    }
}
```

`group uplink` is a name you choose, for your own readability: it names the group in `show vrrp` output, in log lines, and in the `group` metric label. It carries no protocol meaning. The protocol identity is `vrid`, which is mandatory, must be 1..255, and must match on every router in the group.

The two routers in a group differ only in `priority`. Give the router you want to win the higher number.

| Leaf | Default | Meaning |
|------|---------|---------|
| `vrid` | none (mandatory) | Virtual Router ID, 1..255. The same value on every router in the group. |
| `virtual-address` | none (at least one) | The address(es) the group backs. A leaf-list: `[ 192.0.2.1 192.0.2.2 ]`. |
| `priority` | 100 | 1..254. Highest wins. 255 is reserved for the address owner and is assigned by ze, never by you. |
| `preempt` | true | Whether a higher-priority router takes mastership back when it returns. |
| `preempt-delay-seconds` | 0 | 0..3600. How long a returning higher-priority router waits before preempting. Useful when a router's uplinks converge more slowly than it boots. |
| `accept-mode` | false | VRRPv3 only. Records whether a non-owner Active should accept packets addressed to the virtual IP. Not enforced on the dataplane yet (see the limits below). |
| `advertise-interval-milliseconds` | 1000 | How often the Active router advertises. |
| `version` | 3 | `2` opts this group into VRRPv2. |

### Choosing a version

VRRPv3 is the default and is what you want unless something else on the segment cannot speak it. Set `version 2` per group for legacy peers:

```
vrrp {
    group legacy {
        vrid 20;
        version 2;
        virtual-address [ 192.0.2.5 ];
        advertise-interval-milliseconds 2000;
    }
}
```

VRRPv2 is IPv4-only and has no `accept-mode`; ze rejects a config that combines them rather than ignoring the leaf. The two versions also encode the advertise interval differently, which constrains what you can ask for:

| Version | Interval encoding | Valid `advertise-interval-milliseconds` |
|---------|-------------------|------------------------------------------|
| 3 | centiseconds | any multiple of 10 |
| 2 | whole seconds | any multiple of 1000 |

Ze refuses an interval it cannot put on the wire instead of silently rounding it, because a rounded interval is a timing mismatch you would only discover as a flapping election.

RFC 3768's authentication types are deliberately not implemented: RFC 9568 Section 9 removed them, as they protect against no real attack.

### IPv6

An IPv6 group's first virtual address must be the link-local one, because RFC 9568 Section 5.2.9 makes the first address the advert's source identity:

```
ipv6 {
    vrrp {
        group uplink-v6 {
            vrid 10;
            virtual-address [ fe80::1 2001:db8::1 ];
            priority 200;
        }
    }
}
```

IPv4 and IPv6 groups are independent state machines even when they share a `vrid`, so a group of each on one unit is normal and correct. Ze disables Duplicate Address Detection on the group's macvlan (`accept_dad=0`): a virtual IP lives on one router at a time, so DAD would only add a tentative window during which the address is unreachable right after a promotion.

### The address owner

If a group's virtual address equals an address configured on the unit, that router owns the address and ze assigns it priority 255 automatically (RFC 9568 Section 5.2.4). The owner always wins. Do not set `priority 255` yourself; ze rejects it, because the owner is derived from the addresses, and a hand-set 255 on a non-owner would claim an authority the router does not have.

## The virtual MAC

Each group gets its own macvlan device carrying the RFC virtual MAC:

| Family | Virtual MAC |
|--------|-------------|
| IPv4 | `00:00:5e:00:01:{vrid}` |
| IPv6 | `00:00:5e:00:02:{vrid}` |

This is why failover works without the hosts noticing. The virtual MAC moves with the virtual IP, so a host's ARP or neighbour entry for the gateway stays valid: the address it points at simply arrives from a different router. Ze additionally sends gratuitous ARP (IPv4) or unsolicited Neighbor Advertisements (IPv6) on promotion so switches relearn the port immediately.

The macvlan is created and destroyed with the group. It belongs to the plugin, not to your config, and you do not declare it. It hangs off the device the interface's hardware selector names: if you pin an interface to a NIC with `mac { match }`, or alias it with `os-name`, the virtual router lives on that NIC, whatever kernel name it currently wears. Move the card to another slot, let the kernel rename it, and the group follows on the next commit. The `device` label on VRRP's metrics and state-change events names that same resolved device, so on a selected interface the label carries the NIC's kernel name rather than the name you chose.

A selector that names no present device, or that more than one device answers, runs no virtual router at all: ze does not fall back to a device that merely shares the interface's name. A group that is already running is never stopped by a transient resolution failure (a busy backend, a listing that could not be read this instant); it keeps the device it is on and stands down only if the NIC genuinely goes away, coming back by itself when it returns.

On Linux, ze arranges for the macvlan to be the sole ARP responder for the virtual IP automatically: the device is created in macvlan *private* mode, the virtual IP is installed with the parent's subnet prefix, and a small set of `arp_ignore`, `arp_filter`, and `rp_filter` sysctls stop the parent answering for the virtual IP while letting the macvlan answer with the virtual MAC. This mirrors what keepalived's `use_vmac` does, and ze restores the sysctls it changed when the last group on an interface goes away.

A few consequences of this mechanism are worth knowing:

- **Ze owns the parent's `arp_ignore`, `arp_filter`, and `rp_filter` while a group is active.** It re-asserts them on every config apply, so if you also set those knobs on the same interface unit, ze's values win for as long as VRRP runs there.
- **`net.ipv4.conf.all.rp_filter` is set to 0** (host-wide) while any IPv4 group is active, because a per-device `rp_filter` cannot go below the `all` value. Ze restores the previous value when the last group is removed, but a hard kill (SIGKILL, power loss) skips that cleanup and leaves it at 0. This matches keepalived, which never restores it.
- **The address owner is a special case.** When the virtual IP equals a real address on the unit, that address already lives on the parent, so it keeps answering with the parent's real MAC. Virtual-MAC ownership does not apply to the owner, which never fails the address over anyway.
- **First-resolution race (IPv4 only).** The very first host to ARP for the virtual IP right as a router becomes Active can, for one resolution, cache the parent's real MAC before the macvlan takes over; it converges to the virtual MAC on its next resolution. keepalived's `use_vmac` behaves identically. IPv6 has no such race.

## Operating

| Command | Shows |
|---------|-------|
| `show vrrp` | Every group: state, priority, vrid, virtual addresses. |
| `show vrrp interface name eth0` | Only the groups on one interface. |
| `show vrrp statistics` | Per-group counters, including rejected packets and why. |
| `clear vrrp statistics` | Resets those counters. |

State changes are logged as `vrrp: state change` with `from`, `to`, and a `reason`, so a failover leaves a record of what triggered it.

For Prometheus:

| Metric | Meaning |
|--------|---------|
| `ze_vrrp_state{device,group,vrid,family}` | Current state of each group. |
| `ze_vrrp_transitions_total` | State transitions, for spotting a flapping group. |

## Requirements and limits

**`accept-mode` is not enforced on the dataplane.** RFC 9568 Section 6.4.3 says a non-owner Active with `Accept_Mode` false must not accept packets addressed to the virtual IP, other than the adverts themselves. Ze records the leaf, validates it (rejecting it under `version 2`), and reports it in `show vrrp`, but does not yet install the filtering. In practice an Active ze router answers on the virtual IP, which is what `accept-mode true` asks for and what most deployments want; if you rely on `accept-mode false` to make the virtual IP unreachable except as a forwarding next hop, it will not do that today.

**No priority tracking.** A group's `priority` is fixed at the value you configure. Ze does not decrement it in response to an uplink going down, a route disappearing, or a health check failing. Failover is driven only by VRRP's own triggers: loss of the Active router's adverts, carrier loss on the VRRP interface, or a graceful stop.

**Netlink backend only.** VRRP needs macvlan devices and raw sockets, which the VPP backend does not provide. A VPP-backed config carrying a VRRP group is rejected at validation rather than started in a degraded state.

**Raw socket privileges.** Ze needs `CAP_NET_RAW` and `CAP_NET_ADMIN` to send adverts (IP protocol 112) and to manage the macvlan.

**Multicast must reach the segment.** Adverts go to `224.0.0.18` (IPv4) or `ff02::12` (IPv6) with TTL/hop-limit 255, and RFC 9568 requires receivers to discard anything arriving with a lower TTL. A device that rewrites the TTL or filters link-local multicast will break the election.

## Diagnostics

`ze doctor` runs the same verifier a commit runs, so the two can never disagree.

| Code | Meaning |
|------|---------|
| `doctor-vrrp-config-invalid` | A cross-leaf rule was broken (for example `accept-mode` with `version 2`). |
| `doctor-vrrp-backend-unusable` | The tree configures VRRP on a backend that cannot run it. |
| `doctor-vrrp-raw-socket` | The raw socket VRRP needs cannot be opened, usually missing `CAP_NET_RAW`. |

Run `ze explain <code>` for the remediation.

## See also

- [Interfaces](configuration-interfaces) for the interface unit and address-family model VRRP groups live under.
- [RFC Implementation](rfc-implementation) for how RFC 9568/3768 compliance is tracked and enforced.
- [Status](status) for the honest ledger of what works.
- [Plugins](plugins) for the plugin list.

> Adapted from [main/docs/guide/vrrp.md](https://github.com/ze-software/ze/blob/main/docs/guide/vrrp.md).
