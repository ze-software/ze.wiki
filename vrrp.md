> **Pre-Alpha.** This page describes behavior that may change.

VRRP gives a LAN a gateway address that survives the loss of the router holding it. Two or more routers share a virtual IP; one is Active (Master) and answers for it, the others wait. If the Active router dies, a Backup takes the address over, and the hosts on the segment never change their default gateway.

Ze implements [RFC 9568](https://www.rfc-editor.org/rfc/rfc9568.html) (VRRPv3, IPv4 and IPv6) by default, and [RFC 3768](https://www.rfc-editor.org/rfc/rfc3768.html) (VRRPv2, IPv4 only) as a per-group opt-in for talking to older equipment.

> **Status: Experimental.** Wire-format tests and the keepalived scenarios below cover particular election, node-death, graceful-stop, and virtual-MAC ownership paths; they do not establish a complete implementation or production readiness. Tracked-priority handover and recovery have passed live ownership and reachability checks against keepalived 2.4.3, including peer loss at reduced priority and restoration of the tracked uplink.

The Docker interop lab runs `vrrp-mastership-keepalived` (`./le test integration interop`).
Ze at priority 200 and keepalived 2.4.3 at 100 contend for one virtual IP on a
shared segment, VRID 10, VRRPv3 pinned on both sides. Every assertion reads which
container owns the address with `ip -o -f inet addr` inside that container, never
from Ze's own output. The three phases are: Ze holds the address alone and
continuously for longer than keepalived's Active_Down_Interval; keepalived takes it
over inside its own Active_Down_Interval when Ze is sent SIGTERM, which only Ze's
RFC 9568 Section 6.4.3 Priority 0 shutdown advertisement makes possible; and Ze
returns, preempts, and keepalived releases. Split brain is asserted separately: two
owners is what a scenario watching only its own side would call a pass.

A second scenario, `vrrp-v2-owner-keepalived`, runs Ze as a VRRPv2 address owner while keepalived claims the same address at priority 255 from a greater source address. Ze keeps the address and counts each discarded advertisement as `owner` under `packet-errors` in `show vrrp | statistics`.

VRRP is a compile-time feature (`ze_vrrp` build tag) and a plugin: remove the plugin and every VRRP feature (config surface, `show vrrp`, metrics, doctor checks) vanishes with it.

## Configuration

A VRRP group lives under the interface unit's address family, next to the addresses it backs:

```
interface {
    backend kernel;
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
| `accept-mode` | false | VRRPv3 only. Whether a non-owner Active accepts packets addressed to the virtual IP. False is the RFC default: a ping to the virtual IP gets no reply from a non-owner. Forwarding, ARP and Neighbor Discovery are unaffected. |
| `advertise-interval-milliseconds` | 1000 | How often the Active router advertises. |
| `version` | 3 | `2` opts this group into VRRPv2. |
| `checksum` | rfc9568 | IPv4 VRRPv3 only. `rfc5798-compatible` computes the checksum over the IPv4 pseudo-header as RFC 5798 did, which keepalived requires. See [Running beside keepalived](#running-beside-keepalived). |
| `track` | absent | Interfaces whose loss lowers the priority this group advertises. See below. |

### Tracking an interface

A group can watch other interfaces and lower the priority it advertises while one of them is down, so the gateway moves when an uplink fails and not only when VRRP itself stops.

```
vrrp {
    group uplink {
        vrid 10;
        virtual-address [ 192.0.2.1 ];
        priority 200;
        track {
            interface eth1 {
                priority-decrement 150;
            }
        }
    }
}
```

While `eth1` is down this router advertises 50 instead of 200, so a Backup at 100 takes the gateway. When `eth1` returns it advertises 200 again and takes it back (subject to `preempt`).

The decrement changes preference, not eligibility. Ze stays Active until it receives a winning advertisement; it does not resign because an uplink went down, so the higher-priority Backup needs preemption enabled to take over. If that peer then disappears while the tracked interface is still down, Ze takes the gateway at priority 50. A returning peer at 100 takes it back, and restoring the tracked interface lets Ze preempt at 200.

| Leaf | Default | Meaning |
|------|---------|---------|
| `interface <name>` | none | Interface to watch, up to 16 per group. A name from the interface tree or a kernel device name. |
| `priority-decrement` | none (mandatory) | 1..254, subtracted while that interface is down. |

- Decrements add up across tracked interfaces that are down.
- The result never falls below 1 (RFC 9568 Section 5.2.4).
- A name Ze cannot resolve counts as down, and the resolver error is logged.
- Tracking is refused on the address owner, which always advertises 255.

Ze reads only the tracked interface's operational state. `show vrrp` reports `effective-priority` beside `priority`, and lists the tracked interfaces that are down under `tracked-down`.

### Choosing a version

Both routers must use the same version. If the versions differ, each router ignores the other's advertisements and both claim the virtual address.

VRRPv3 is Ze's default. VyOS and keepalived use version 2 for IPv4 unless you set them to version 3. Beside such a router, set version 3 on it, or set `version 2` on Ze's group (this block, like the ones below, goes under the unit's `ipv4` or `ipv6`):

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

### Running beside keepalived

RFC 9568 computes the IPv4 VRRPv3 checksum over the VRRP message alone, and Ze does the same by default. keepalived, and other routers written to RFC 5798, also cover an IPv4 pseudo-header and drop an advertisement in the other form, so the two routers never hear each other and both take the virtual IP. Set `checksum rfc5798-compatible` on a group that shares its segment with them:

```
vrrp {
    group gateway {
        vrid 10;
        checksum rfc5798-compatible;
        virtual-address [ 192.0.2.1 ];
    }
}
```

A group accepts only the form it is configured for, so every router in the group needs the same choice. A mismatch shows as a rising `checksum` count in `show vrrp | statistics` and in `ze_vrrp_packet_errors_total`, and `ze doctor` reports `doctor-vrrp-checksum-mismatch`. The leaf exists only for IPv4, since IPv6 covers a pseudo-header in both RFCs. Version 2 always sums the message alone and refuses `rfc5798-compatible`.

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

IPv4 and IPv6 groups are independent state machines even when they share a `vrid`, so a group of each on one unit is normal and correct. Ze disables Duplicate Address Detection on the group's macvlan (`accept_dad=0`): a virtual IP lives on one router at a time, so DAD would only add a tentative window during which the address is unreachable right after a promotion. The macvlan is also a router on the link (`forwarding=1` on the macvlan only), so its Neighbor Advertisements for the virtual IP carry the Router flag RFC 9568 Section 6.4.3 requires. It derives no IPv6 link-local from the virtual MAC (`addr_gen_mode` none, RFC 9568 Section 7.4): its only link-local is the group's first virtual address, present while the group is Active, which is also the source of its ICMPv6 redirects.

### The address owner

If a group's virtual address equals an address configured on the unit, that router owns the address and ze assigns it priority 255 automatically (RFC 9568 Section 5.2.4). Do not set `priority 255` yourself; ze rejects it, because the owner is derived from the addresses, and a hand-set 255 on a non-owner would claim an authority the router does not have.

A `version 2` owner discards every advertisement it receives (RFC 3768 Section 7.1) and counts each under the `owner` packet-error reason, so a second box claiming the same address cannot demote it. A `version 3` owner follows RFC 9568 erratum 8298 instead: it processes the advertisement, so two owners of one address resolve by election, counts it under `owner-conflict`, and logs a warning naming the sender at most once a minute per group. The exception is a `version 3` group configured `checksum rfc5798-compatible`: it keeps RFC 5798 as published, so its owner discards every advertisement it receives and counts each under `owner`.

A `version 2` backup receiving an advertisement whose address list differs from its own counts it under `address-list` and drops it, unless the sender advertised priority 255.

### Equal-priority tie-break

When two routers advertise the same priority, the higher source address wins (RFC 3768 and RFC 9568 Section 6.4.3). Ze compares against the address its own advertisements leave from: the parent's primary IPv4, or the pinned IPv6 link-local. It no longer compares against the first virtual address, which could leave both routers believing they won. While Ze knows no source address it sends no advertisement and yields every tie-break; an IPv4 group whose parent has no primary IPv4 therefore sends nothing.

## Proxy ARP is refused

RFC 9568 Section 8.1.3 requires a VRRP router using Proxy ARP to advertise the virtual MAC in the reply. Linux answers proxy ARP with the receiving device's own MAC, so hosts would keep a MAC that does not move on failover. `ze config validate` and commit therefore refuse proxy ARP on any unit that carries an IPv4 VRRP group, whatever turns it on:

- `ipv4 proxy-arp true` on the unit
- a `sysctl-profile` on the unit that sets `proxy_arp` (the builtin `proxy` profile or one of your own)
- a `sysctl setting` of `net.ipv4.conf.<device>.proxy_arp`, `net.ipv4.conf.all.proxy_arp` or `net.ipv4.conf.default.proxy_arp` (the last counts because the virtual-MAC macvlan takes the `default` value)
- the same keys ending in `proxy_arp_pvlan`, which uses the same reply path

The device matches under the configured interface name and under the kernel device it resolves to, and a VLAN unit matches as `eth0.100` or sysctl's `eth0/100`. A runtime `set sysctl <key> <value>` that turns proxy ARP on for such a device, or for `all` or `default`, is refused the same way.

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
- **Two namespace-wide settings stay changed while IPv4 groups exist.** `net.ipv4.conf.all.rp_filter=0` lets the macvlan disable reverse-path filtering, and `net.ipv4.icmp_errors_use_inbound_ifaddr=1` makes ICMP errors (including redirects) leave from the inbound virtual router's address. Normal teardown restores both saved values; a failed restore is logged and retried on the next apply. SIGKILL skips cleanup and leaves them set.
- **If a required sysctl cannot be read or set, the group does not start.** Ze attempts to restore the shared settings that setup changed and reports both errors.
- **IPv4 forwarding is yours to enable.** Set `net.ipv4.ip_forward=1` before groups are created so the virtual-MAC devices forward too.
- **The address owner answers with the virtual MAC too.** The owner's address also lives on the parent, so the kernel would answer ARP and Neighbor Solicitations from the parent with its real MAC. Ze drops those answers with two firewall tables, `ze_vrrp_owner_arp` and `ze_vrrp_owner_nd` (visible in `show firewall ruleset`), so hosts learn only the virtual MAC. The ARP table needs a kernel with `CONFIG_NF_TABLES_ARP`, which the appliance kernel has. An IPv6 group's macvlan also sets `arp_ignore`, so the IPv6 virtual MAC is never offered for an IPv4 address.
- **A Backup drops traffic sent to the virtual MAC.** The virtual-MAC interface exists in every state, and the kernel would forward what it receives even with no virtual IP on it. While a group is not Active, Ze drops host-type unicast received on it with the firewall table `ze_vrrp_backup` (listed by `show firewall ruleset`). VRRP advertisements and IPv6 ND are still received.
- **First-resolution race (IPv4 only).** The very first host to ARP for the virtual IP right as a router becomes Active can, for one resolution, cache the parent's real MAC before the macvlan takes over; it converges to the virtual MAC on its next resolution. keepalived's `use_vmac` behaves identically. IPv6 has no such race.

## Operating

| Command | Shows |
|---------|-------|
| `show vrrp` | Every group: state, priority, vrid, virtual addresses. |
| `show vrrp \| limit name eth0` | Only the groups on one interface. `show vrrp eth0` is the same command. An interface that hosts no group is refused, and the refusal lists the interfaces that do. |
| `show vrrp \| statistics` | Per-group counters, including rejected packets and why. |
| `clear vrrp statistics all` | Resets every group's counters. `clear vrrp statistics` alone is refused. |

State changes are logged as `vrrp: state change` with `from`, `to`, and a `reason`, so a failover leaves a record of what triggered it.

`show vrrp` lists `filters-waiting` for a group when the firewall did not take the last change of one of its filters: `backup-discard`, `accept-mode` or `address-owner`. The group stays in the election, Ze tries again at least every 30 seconds, and `ze doctor` says what the group does wrong until then.

For Prometheus:

| Metric | Meaning |
|--------|---------|
| `ze_vrrp_state{device,group,vrid,family}` | Current state of each group. |
| `ze_vrrp_transitions_total` | State transitions, for spotting a flapping group. |

## Requirements and limits

**A ping to the virtual IP gets no reply unless you ask for one.** RFC 9568 Section 6.4.3 says a non-owner Active must not accept packets addressed to the virtual IP, and `accept-mode` defaults to false, so ze installs a drop rule for the virtual addresses while the group is Active. Forwarding, ARP and Neighbor Discovery are unaffected. Set `accept-mode true` if you monitor the gateway by pinging its virtual IP. The address owner accepts whatever the leaf says. The rules appear in `show firewall ruleset` under the `vrrp` table.

**Tracking watches an interface, not a route or a script.** `track interface` lowers the advertised priority. VyOS differs: there, a tracked interface that goes down puts the group in the FAULT state and the router leaves the election. Route tracking and health-check-script tracking are not implemented. Apart from tracking, failover is driven by VRRP's own triggers: loss of the Active router's adverts, carrier loss on the VRRP interface, or a graceful stop.

**Kernel backend only.** VRRP needs macvlan devices and raw sockets, which the VPP backend does not provide. A VPP-backed config carrying a VRRP group is rejected at validation rather than started in a degraded state.

**Default network instance only.** Ze refuses a VRRP group on an interface that a named network instance lists. `track interface` can name such an interface.

**Raw socket privileges.** Ze needs `CAP_NET_RAW` and `CAP_NET_ADMIN` to send adverts (IP protocol 112) and to manage the macvlan.

**Multicast must reach the segment.** Adverts go to `224.0.0.18` (IPv4) or `ff02::12` (IPv6) with TTL/hop-limit 255, and RFC 9568 requires receivers to discard anything arriving with a lower TTL. A device that rewrites the TTL or filters link-local multicast will break the election.

## Diagnostics

`ze doctor` runs the same verifier a commit runs, so the two can never disagree.

| Code | Meaning |
|------|---------|
| `doctor-vrrp-config-invalid` | A cross-leaf rule was broken (for example `accept-mode` with `version 2`, or `track` on the address-owner group). |
| `doctor-dataplane-mismatch` | The tree configures VRRP under a data-plane backend (`vpp`) that cannot run it. |
| `doctor-vrrp-checksum-mismatch` | A group discarded advertisements whose checksum is right under the other `checksum` form, for instance from keepalived or VyOS. |
| `doctor-vrrp-filter-waiting` | The firewall did not add or remove one of a group's filters. The message gives the effect and the firewall's answer. |
| `doctor-vrrp-raw-socket` | The raw socket VRRP needs cannot be opened, usually missing `CAP_NET_RAW`. On a host that is not Linux the transport cannot run at all, and the message names the host's OS. |

Run `ze show diagnostic <code>` for the remediation.

## See also

- [Interfaces](configuration-interfaces) for the interface unit and address-family model VRRP groups live under.
- [RFC Implementation](rfc-implementation) for how RFC 9568/3768 compliance is tracked and enforced.
- [Status](status) for the honest ledger of what works.
- [Plugins](plugins) for the plugin list.

> Adapted from [main/docs/guide/vrrp.md](https://github.com/ze-software/ze/blob/main/docs/guide/vrrp.md).
