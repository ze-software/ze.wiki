> **Pre-Alpha.** This page describes behavior that may change.

Ze manages Linux network interfaces through the `iface` component, backed by pure netlink. No `iproute2` shell-outs. The model is two-layer JunOS-style: physical interfaces at the top level, logical units underneath. Interfaces carry a logical name chosen by the operator, are bound to a kernel device through a shared resolver, and are discovered automatically when you run `ze init`.

The logical name is decoupled from the kernel device. Every subsystem that takes an interface (IS-IS, routing, DHCP, the `iface` CLI ops) refers to the logical name and goes through one central resolver in the `iface` component. Consumers never resolve a kernel device directly, so the binding selectors (`os-name`, `mac { match }`) are honored uniformly everywhere.

This page covers the configuration surface. The in-tree [features list](https://github.com/ze-software/ze/blob/main/docs/features/interfaces.md) is the authoritative capability map and the ground truth for which features exist today.

## The type list

```text
interface {
    ethernet uplink {
        mac {
            address 00:1a:2b:3c:4d:5e;
        }
    }
    ethernet mgmt {
        mac {
            address 00:1a:2b:3c:4d:5f;
        }
        mtu 1500;
    }
    bridge fabric {
        mac {
            address 00:1a:2b:3c:4d:60;
        }
        stp true;
    }
    dummy blackhole {
    }
    loopback {
    }
}
```

| Type | Notes |
|---|---|
| `ethernet` | Physical Ethernet interface. |
| `veth` | Virtual Ethernet pair. |
| `bridge` | Bridge interface. STP optional. |
| `bond` | Link aggregation (`802.3ad` LACP or static modes). Both `kernel` and post-release `vpp`. |
| `dummy` | Virtual dummy interface. |
| `loopback` | Container, no key. |
| `tunnel` | GRE, IPIP, SIT, IP6TNL and VXLAN. |
| `wireguard` | WireGuard encrypted tunnel with peer reconciliation. |
| `pppoe-client` | PPPoE client (RFC 2516). Dials AC over a physical Ethernet interface. |
| `xfrm` | XFRM interface for route-based IPsec. See [IPsec VPN](ipsec). |

No type requires a MAC address. The `mac` container carries two independent leaves. `mac { address }` overrides the operational MAC and is the binding shown above. `mac { match }` selects which kernel device a logical name resolves to by hardware MAC (see [Binding by hardware MAC](#binding-by-hardware-mac)). They are independent: a NIC can be matched by its permanent MAC and have its operational MAC overridden at once.

## Logical name and the resolver

The name under `interface { ethernet <name> { } }` is a logical, human-readable handle you choose. It is not necessarily the OS interface name.

By default the logical name is also used as the kernel device name, so every interface whose name already matches its kernel device resolves unchanged. A shared resolver in the `iface` component maps each logical name to its kernel device and serves the ifindex, MAC, MTU, and addresses. Every operator-facing operation that takes an interface goes through this one resolver: the config apply path, the `iface` create/delete ops, the DHCP client socket binding, and the routing and protocol consumers all act on the bound kernel device. Interface administrative state (`disable`), MTU, MAC address, and interface/IP address migration are declarative through configuration editing and `commit`; no `request interface` mutation command (`migrate`, `up`, `down`, `mtu`, `mac`) exists.

No consumer resolves a kernel device on its own. A checks gate, `./le arch iface-resolution check`, scans the tree and fails the build for any new direct kernel resolution (`netlink.LinkByName`, `net.InterfaceByName`, the `SIOCGIFINDEX` ioctl) outside a small justified allowlist. New consumers must call `iface.Resolve` / `iface.Addresses` / `iface.Subscribe` or the dispatch ops, so the binding selectors below are honored everywhere instead of forcing the logical name to equal the kernel device.

### The `os-name` selector

To alias a logical name to a *different* kernel device, set the `os-name` selector on an ethernet interface:

```text
interface {
    ethernet uplink {
        os-name eth0;   # logical "uplink" binds to kernel device eth0
    }
}
```

Now `isis { interface uplink { } }`, an address add on `uplink`, and every other reference resolve to kernel device `eth0`. The `os-name` selector applies to **ethernet** interfaces, the kind Ze matches against pre-existing kernel devices. Created kinds (dummy, veth, bridge, tunnels, wireguard, xfrm) are made by Ze under their logical name, so `os-name` is ignored on them and the logical name is always the kernel device name.

## Binding by hardware MAC

Names and OS device names can change between boots (NIC reordering, slot moves). To pin a logical interface to a physical NIC regardless of the name the kernel gives it, select the device by its hardware MAC with `mac { match }`:

```text
interface {
    ethernet uplink {
        mac {
            match a0:36:9f:12:34:56;   # bind "uplink" to the NIC with this MAC
        }
    }
}
```

The resolver scans every interface and binds `uplink` to the one carrying that MAC. It matches the device's **permanent (factory) address** (`IFLA_PERM_ADDRESS`) when the NIC reports one, so the binding **survives an operational MAC override** (`mac { address }`) on the very same interface. For virtual devices that report no permanent address it matches the current address instead. When no device carries the MAC the binding **defers** until the device appears; the resolver fires a link event then and attaches. So a logical name follows the NIC across kernel renames.

`mac { match }` **takes precedence over `os-name`** and, like `os-name`, applies to **ethernet** only. For ethernet, veth, and bridge interfaces, `mac { address }` is optional to override the operational MAC and must be unique within each type; `mac { match }` is optional and independent.

A VLAN unit of an `ethernet` entry carrying `mac { match }` or `os-name` resolves through its parent selector as `<parent device>.<vlan-id>`. If the parent selector matches no device, the VLAN unit stays unbound and never falls back to the literal `<entry>.<vlan-id>` name.

## Declared-interface reference rules

Six configuration leaves configure an interface Ze owns and therefore must name an interface declared in the `interface` configuration (an entry of any interface kind, a veth peer, or a VLAN unit written `<interface>.<vlan-id>`):

1. Mirror destination (`unit mirror ingress` and `egress`)
2. Bridge member (`bridge member`)
3. Tunnel local interface (`tunnel encapsulation <kind> local interface`)
4. PPPoE client source interface (`pppoe-client source-interface`)
5. PPPoE server interface (`pppoe interface`)
6. Unnumbered IPv4 donor (`ipv4 unnumbered`, which also accepts `loopback`)

Committing an undeclared name, or deleting an interface entry while a mirror target or another required reference still names it, is refused at validation, commit, and reload with the `set` command that declares it.

To declare an existing device created by a lab, container, or host tool without touching its addresses, MTU, or offloads, write a bare `ethernet` entry:

```text
interface {
    ethernet eth0 { }
}
```

With no `unit`, `mtu`, or `offload` leaves, Ze claims only the device's administrative state, and makes no kernel write at all if the device is already administratively up.

## Discovery during `ze init`

`ze init` discovers every OS network interface via netlink (Linux) or stdlib (other platforms) and writes initial configuration entries, each named after its OS name at discovery time. Loopback appears as an empty `loopback { }` container.

By default `ze init` claims every discovered device, including devices owned by another program (such as `docker0`, `br-*`, or container veths). Run `ze init --confirm` to prompt per discovered device, showing its kind, name, MAC address, bridge or bond membership, and kernel alias. Each prompt requires an explicit `yes`, `y`, `no`, or `n` answer with no default. `--confirm` is refused with `--seed`, `--managed`, and `--from`.

A discovered ethernet binds by its factory address, `mac { match <permanent MAC> }`, and carries no `mac { address }` override. The factory address survives a kernel rename and an operational override, while an override written onto an entry bound by name would be imposed on whichever NIC the kernel next gave that name. An ethernet whose driver reports no permanent address, or whose permanent address another NIC also reports, falls back to the `os-name` selector, because a commit whose selector names two devices is refused. Bridge, veth and dummy entries keep `mac { address }`, which pins the kernel's random choice across a recreate.

A bond or a tunnel is discovered but gets no generated entry: write that one yourself.

The generated config is a starting point. Rename the entries to something descriptive: the selector keeps mapping the renamed entry back to the device.

## Logical units

A physical interface can carry multiple logical units, in the JunOS sense. Units are named (lowercase alphanumeric and hyphens). A default unit is implicit and does not need to be declared. Units with a VLAN tag are declared explicitly.

```text
interface {
    ethernet uplink {
        mac {
            address 00:1a:2b:3c:4d:5e;
        }
        unit main {
            ipv4 {
                address [ 10.0.0.1/24 ];
            }
            ipv6 {
                address [ fd00::1/64 ];
            }
        }
        unit vlan100 {
            vlan-id 100;
            ipv4 {
                address [ 172.16.0.1/24 ];
            }
        }
    }
}
```

Creating a unit with a VLAN tag creates a VLAN subinterface. Removing the unit removes the subinterface.

### Disabling an interface or a unit

`disable` stops every service, not only the addresses. The config block stays in place.

| Where | Effect |
|---|---|
| `interface <kind> <name> { disable; }` | Ze skips the interface at every apply step: no device is created, no address installed, no DHCP client started, no router advertisement sent. A running DHCP client stops and removes the address and default route its lease installed. A device Ze created earlier is deleted. |
| `unit <name> { disable; }` | The same for one unit: none of its addresses, no mirror, no DHCP client, no router advertisement. A VLAN subinterface Ze created for the unit is deleted. |

### VLAN 802.1p QoS maps

VLAN units support ingress and egress QoS maps that translate between 802.1p PCP values and internal Linux priority levels. Configure them under the unit:

```text
unit vlan100 {
    vlan-id 100;
    ingress-qos-map 6 {     # a frame received with PCP 6
        priority 6;         # gets internal priority 6
    }
    egress-qos-map 6 {      # a packet with internal priority 6
        pcp 6;              # leaves with PCP 6
    }
}
```

`ingress-qos-map` is keyed by the received PCP and `egress-qos-map` by the internal priority, one entry for each value. Every value is 0 to 7, and a value with no entry maps to 0. The maps need a `vlan-id`, and a reload that changes them reprograms the VLAN in place. Named class-of-service profiles can be assigned at the interface or unit level via the `cos` plugin. See [Class of Service](class-of-service) for the full profile and RADIUS integration.

## Addressing

IPv4 and IPv6 addresses live under per-family containers inside units. Use bracket syntax for the address list.

```text
unit main {
    ipv4 {
        address [ 10.0.0.1/24 10.0.0.2/24 ];
    }
    ipv6 {
        address [ fd00::1/64 ];
    }
}
```

Multiple addresses per family per unit are supported. The monitor subscribes to netlink multicast and emits bus events on address added, address removed, and DAD completion. IPv6 addresses with `IFA_F_TENTATIVE` are held until DAD completes.

The monitor seeds its link index-to-name cache when it starts. Netlink link subscription delivers only *changes*, so without seeding every interface that predated the monitor was unknown and its address events were dropped. Since the monitor starts after boot-time config has created the configured interfaces, the dropped set was exactly the operator's own, and because a config transaction waits on the address-added event to settle, every reload that changed an address timed out and rolled back.

### Which addresses the config owns

Every commit, VPP connect and owned-address change reconciles each enabled unit: it adds the addresses the config and the owned-address registry name, and removes every other address on the unit, such as one an operator added by hand or one a dropped config line left behind. Four kinds stay: the kernel's own `127.0.0.1/8` and `::1/128` on the loopback, a DHCPv4 or DHCPv6 lease (its client registers it while it holds it), an address with a finite valid lifetime (SLAAC), and an IPv6 link-local the config never named (the kernel makes one on every IPv6 link).

The first configured address is the primary. A unit's `address` list is installed in the order written, IPv4 before IPv6, so the first address is added first and the kernel lists it first: the DHCP server takes the segment's home subnet from it, and source-address selection prefers it. Reordering the list of a live interface does not move an address already installed.

A VLAN unit carries its parent's MTU: every commit sets each VLAN sub-interface of an ethernet entry that has an `mtu` to that MTU, and a failed commit restores the parent first, then each VLAN. An entry that never had an `mtu` leaves the device's MTU alone, so a device Ze creates keeps the kernel's value (1500 for dummy, veth or bridge, 1420 for wireguard, the underlay less the encapsulation for a tunnel).

**Deleting `mtu` or `mac { address }` puts the old value back.** Before its first MTU write to a device, Ze saves the MTU the device and its configured VLANs had, and restores it when the `mtu` leaf, or the entry that carries it, is deleted. Deleting `mac { address }` restores the permanent hardware address, or, on a device that reports none (a veth or a bridge, for instance), the address Ze saved before it changed it. The saved values last until the next boot of the machine. Without a persistent store Ze saves nothing, and the MTU then stays as it is.

Whether a device exists is read before it is created, from the link alone. A link read that fails fails the commit, naming the device, rather than reading as absent. A device that already existed is kept by the undo of a failed apply, and the undo deletes only the devices the apply created.

### Writing only what differs and drift checking

Before writing a link setting (bridge STP, MTU, MAC address, administrative state, bridge membership, VLAN QoS maps, `dhcp-auto` admin up) or the keys and peers of an existing WireGuard device, Ze reads the device's current state and skips any setting that already matches. Skipped settings add no step to the apply journal, so an unprivileged Ze can apply a config over matching devices without requiring `CAP_NET_ADMIN` for no-op writes, and a failed commit does not undo settings it did not change.

If a state read fails before apply, Ze still writes the configured value, logs a warning, and raises `doctor-iface-state-unread` on the report bus naming the device (or `<device> wireguard` for a WireGuard read), the backend error, and `ze show interface | limit name <device> | extensive`. A later apply whose read succeeds clears the warning.

The `interface` plugin also answers read-only drift checks (`OnDriftCheck`, subsystem `interface`) by comparing the last applied desired state, configured non-zero MTUs, and desired addresses against `Backend.ListInterfaces()` without mutating links, addresses, or warnings.

### Unnumbered IPv4 units

A unit can borrow the IPv4 address of another interface instead of holding a subnet of its own (Cisco `ip unnumbered`, Junos `unnumbered-address`):

```text
interface {
    loopback { unit 0 { ipv4 { address [ 192.0.2.1/32 ]; } } }
    ethernet eth0 { unit 0 { ipv4 { unnumbered loopback; } } }
}
```

The value names the donor, any interface in the config, or `loopback`. Ze installs the donor's address on the unit as a /32, as FRR and the Linux kernel do for an unnumbered point-to-point link. When the donor holds several IPv4 addresses, `unnumbered-source <a.b.c.d>` picks one; without it Ze takes the donor's first address, in unit name order and then address order.

The commit is refused when the unit also sets `address` or enables `dhcp`, when the donor is not in the config, is disabled, is itself unnumbered or holds no IPv4 address, and when `unnumbered-source` names an address the donor does not hold or is set without `unnumbered`.

Ze keeps the /32 only while the donor holds that address on a device that is up. When the donor goes down or loses the address the /32 is removed, and it returns when the donor recovers; every link or address event and every apply re-checks this. OSPF on the unit takes the link out of service until the address returns.

### Reverse-path check

Each apply builds the complete set of reverse-path checks, one per unit and family, and hands it to the backend whole, so a check whose leaf left the config is removed, and a later failed step restores the previous set.

| Family | `kernel` backend | `vpp` backend |
|---|---|---|
| IPv4 | `net.ipv4.conf.<dev>.rp_filter` | VPP uRPF on the interface's receive path (strict or loose), read back so a check no longer configured is turned off. DHCP from 0.0.0.0 and multicast still pass |
| IPv6 | nftables table `ip6 ze_iface_rpf` | refused at commit: VPP's link-local entry carries an empty uRPF list, so strict and loose would both drop neighbor discovery, DHCPv6 and link-local BGP |

The table name is reserved for the reverse-path check: a firewall table named `iface_rpf` (kernel name `ze_iface_rpf`) is refused at verify, naming the owner `iface-rpf`, because the firewall backend and the reverse-path check would each delete and recreate the shared table. An unprivileged ze with no IPv6 check configured still applies its interfaces: the refusal to remove `ip6 ze_iface_rpf` without `CAP_NET_ADMIN` is logged as a warning. An external VPP without `urpf_plugin.so` refuses an IPv4 `rpf-check` and names the plugin; the startup.conf Ze writes always enables it.

### Renumbering inside one subnet

Address changes are make-before-break: the new address is added, then the old one removed. Inside a single subnet (`10.0.0.1/24` to `10.0.0.2/24`) that briefly makes the newcomer a Linux IPv4 **secondary** of the old address, and Linux deletes every secondary of a subnet along with its primary.

Before such a removal the netlink backend enables `net.ipv4.conf.<device>.promote_secondaries`, so the kernel promotes a secondary instead of flushing the subnet, logging `enabled promote_secondaries` when it changes the knob. If the knob cannot be set, the removal fails and names the addresses that would have been destroyed rather than silently emptying the interface.

The knob is left enabled afterwards: restoring it would re-arm the same hazard on the next removal. IPv6 has no primary/secondary distinction and is untouched, as is the VPP backend, which deletes exactly the requested address.

## DHCP

DHCPv4 and DHCPv6 are handled by the `iface-dhcp` plugin. Enable per-unit inside the per-family containers.

```text
interface {
    ethernet uplink {
        mac {
            address 00:1a:2b:3c:4d:5e;
        }
        unit main {
            ipv4 {
                dhcp {
                    enabled true;
                }
            }
            ipv6 {
                dhcpv6 {
                    enabled true;
                }
            }
        }
    }
}
```

On a unit with a `vlan-id`, the client, the leased address and the default route are on the VLAN (`uplink.100`), not on its parent.

Both address families can run concurrently. Leases are installed directly via netlink and the bus emits `interface/dhcp-acquired`, `interface/dhcp-renewed`, and `interface/dhcp-expired` events with the address, prefix, router, DNS servers, and lease time.

## Bridges

Bridges carry member ports in their sub-container.

```text
interface {
    bridge fabric {
        mac {
            address 00:1a:2b:3c:4d:60;
        }
        stp true;
        member [ port1 port2 ];
    }
    ethernet port1 {
        mac {
            address 00:11:22:33:44:55;
        }
    }
    ethernet port2 {
        mac {
            address 00:11:22:33:44:56;
        }
    }
}
```

Member ports are listed on the bridge itself, referring to ethernet interfaces by their Ze name, not by the OS name. If a member's entry carries a `mac { match }` or `os-name` selector, ze enslaves the kernel device that selector resolves to, not whatever device happens to carry the member's logical name.

## Bonding and LACP

Aggregate ethernet ports under `interface bond <name>` with IEEE 802.3ad LACP or static modes. Both the Linux `kernel` backend (proven on `7.3.0-ze` in QEMU) and the post-release `vpp` backend (`BondEthernet` + `lacp_plugin.so`, proven on VPP v26.06) support `interface bond`.

```text
interface {
    bond bond0 {
        mode 802.3ad;
        hash-policy layer3+4;
        min-links 2;
        lacp {
            rate fast;
            mode active;
        }
        member [ eth1 eth2 ];
        unit 0 {
            ipv4 {
                address [ 192.0.2.1/30 ];
            }
        }
    }
    ethernet eth1 {
    }
    ethernet eth2 {
    }
}
```

| Leaf | Values / Range | Default | Backend | Notes |
|---|---|---|---|---|
| `mode` | `802.3ad`, `active-backup`, `balance-xor`, `broadcast`, `balance-rr` | `802.3ad` | `kernel`, `vpp` | `lacp` applies only to `802.3ad`; `primary`/`primary-reselect` apply only to `active-backup`; `hash-policy` applies only to `802.3ad` or `balance-xor`. |
| `hash-policy` | `layer2`, `layer2+3`, `layer3+4`, `encap2+3`, `encap3+4`, `vlan+srcmac` | `layer2+3` | `kernel` (all 6), `vpp` (`layer2`, `layer2+3`, `layer3+4`) | VPP refuses `encap2+3`, `encap3+4`, and `vlan+srcmac` at verify. |
| `member` | bracket list of declared ethernet names | none | `kernel`, `vpp` | Must be unique across all bonds and bridges. |
| `lacp rate` | `slow`, `fast` | `slow` | `kernel`, `vpp` | `slow` sends every 30 s (90 s timeout); `fast` sends every 1 s (3 s timeout). |
| `lacp mode` | `active`, `passive` | `active` | `kernel`, `vpp` | Uses `IFLA_BOND_AD_LACP_ACTIVE` on Linux; refused under exact-or-reject if the host kernel rejects it. |
| `lacp system-priority` | `1..65535` | `65535` | `kernel` | Maps to `IFLA_BOND_AD_ACTOR_SYS_PRIO`. |
| `lacp select` | `stable`, `bandwidth`, `count` | `stable` | `kernel` | Maps to `IFLA_BOND_AD_SELECT`. |
| `min-links` | `0..65535` | `0` | `kernel` | Bond stays carrier-down below N active (collecting/distributing in `802.3ad`) members, including when a partner stays carrier-up without LACP sync. Must not exceed `len(member)` when members are listed. |
| `primary` | declared member name | none | `kernel` | Must appear in this bond's `member` list (`active-backup` only). |
| `primary-reselect` | `always`, `better`, `failure` | `always` | `kernel` | `active-backup` only. |
| `fail-over-mac` | `none`, `active`, `follow` | `none` | `kernel` | Controls failover MAC handling in kernel bonding. |
| `miimon` | uint32 (ms) | `100` | `kernel` | MII link monitoring interval. |
| `up-delay`, `down-delay` | uint32 (ms) | `0` | `kernel` | Must be multiples of `miimon` when `miimon > 0`. |

Key rules and behavior:

- **Member hygiene:** Addresses, units, MTU, MAC overrides, and DHCP live on the bond. Verify refuses those options on an enslaved member using CLI spelling (for example `unit 10 vlan-id`), refuses `mac { match }` on a bond, and refuses a port listed in two aggregators. Enslaved members stay admin-down without active IPv6 link-local addresses on Linux.
- **Cross-aggregator moves:** Moving a member between bonds or between a bridge and a bond in one commit releases all removed members before enslaving any new member, avoiding `EBUSY`.
- **Reload behavior:** Parameter edits never silently do nothing. On Linux, `hash-policy`, `min-links`, `lacp system-priority`, `primary`, `primary-reselect`, `miimon`, `up-delay`, and `down-delay` update live in place; `lacp rate`, `lacp mode`, and `lacp select` bounce the bond admin-down/up keeping members enslaved (`BOND_OPTFLAG_IFDOWN`); `mode` and `fail-over-mac` perform a journaled member release, update, and re-enslave (`BOND_OPTFLAG_NOSLAVES`). On VPP, `lacp rate`/`mode` detach and re-add affected members, and `mode`/`hash-policy` perform a journaled delete and recreate.
- **Composition:** Bonds support VLAN units (`qos-maps` and CoS augments), bridge membership, VRRP groups (macvlan parent), and DHCP clients.
- **Observability:** `show interface <bond>` returns a `bond` object (lowercase kebab-case) with mode, hash policy, aggregator ID, and per-member LACP actor/partner IDs, keys, and state flags read over raw rtnetlink (no `/proc/net/bonding/` scraping; optional LACPDU packet counters are omitted on kernel). `ze doctor` reports `doctor-bond-unavailable`, `doctor-bond-unknown`, `doctor-iface-bond-degraded`, and `doctor-vpp-lacp`. Prometheus exports `ze_interface_bond_members_active` and `ze_interface_bond_members_configured`.

## Per-interface tuning

A handful of per-interface sysctls are exposed as config leaves inside the per-family containers on each unit.

| Leaf | Covers |
|---|---|
| `ipv4 { forwarding }` | IPv4 forwarding. |
| `ipv4 { arp-filter }`, `arp-accept`, `arp-announce`, `arp-ignore` | ARP behaviour. |
| `ipv4 { proxy-arp }` | Proxy ARP. |
| `ipv4 { rpf-check }` | Reverse path filtering: `strict`, `loose`, or `disable`. See [Reverse-path check](#reverse-path-check). |
| `ipv6 { autoconf }` | SLAAC on the interface. `kernel` backend only: the kernel learns an address only when a Router Advertisement reaches the device it owns, and no advertisement reaches the Linux Control Plane tap on the VPP backend. A `backend vpp` tree with this leaf set is rejected at config verify. |
| `ipv6 { accept-ra }` | 0, 1, or 2. `kernel` backend only, for the same reason as `autoconf`. |
| `ipv6 { forwarding }` | IPv6 forwarding. |
| `ipv6 { rpf-check }` | Reverse path filtering, by an nftables FIB lookup. `kernel` backend only: refused on `backend vpp`. |

Ze writes these directly to `/proc/sys/net/ipv4/...` or `/proc/sys/net/ipv6/...` via procfs.

## Offload and packet steering

Per-interface offload settings live in an `offload` container on L2 interface kinds (ethernet, veth, bridge, bond, dummy). Each feature is a boolean: `true` to enable, `false` to disable, absent to leave at OS default.

```text
interface {
    ethernet uplink {
        mac {
            address 00:1a:2b:3c:4d:5e;
        }
        offload {
            gro true;
            tso false;
            rps true;
        }
    }
}
```

| Leaf | Description |
|---|---|
| `gro` | Generic Receive Offload. Software-based receive aggregation. |
| `gso` | Generic Segmentation Offload. Delayed send segmentation. |
| `sg` | Scatter-Gather I/O. Required by TSO/GSO on most drivers. |
| `tso` | TCP Segmentation Offload. Hardware-based send segmentation. Disable for VPP. |
| `lro` | Large Receive Offload. Hardware receive coalescing. Disable on routers/bridges. |
| `hw-tc-offload` | Hardware TC offload (flower/u32 filter rules in NIC firmware). |
| `rps` | Receive Packet Steering. Software multi-CPU receive distribution. |
| `rfs` | Receive Flow Steering. Steer to the CPU running the consuming application. |

Applied directly via kernel ioctl (SIOCETHTOOL) or sysfs. No `ethtool` binary required. Unsupported features are logged as warnings and do not block config commit.

## Traffic mirroring

Ingress and egress mirroring via `tc mirred` is supported and idempotent. The `mirror` container under a unit names the source and the destination, and Ze manages the `tc` setup and cleanup.

A mirror's `ingress` or `egress` must name an interface the config declares (an entry, a veth peer, or a VLAN unit written `<interface>.<vlan-id>`): the commit refuses any other name, and names the set command that declares it. A VLAN unit target is the VLAN on the device its parent entry selects, so a mirror toward `capture.100` of a `mac match` entry copies to `<selected device>.100`, and waits, with a warning, while the parent selects no device.

**A mirror the config drops is torn down.** Ze compares the mirrors the new config
asks for against the mirrors the previous config installed, and removes every one
that was dropped or changed before it installs the new set. A changed destination
is a remove followed by an install, because tc filters are additive: installing
the new destination alone would leave the old one duplicating traffic.

**A second pass reads the dataplane, so a restart retires a stranded mirror too.**
This pass compares the mirrors the dataplane actually carries against the mirrors
the current configuration asks for, so it needs no previous config to work from. A
mirror the operator deleted from the config file while ze was down is removed on
the next boot, and so is a mirror an earlier apply failed to remove. A backend
that cannot read its live mirrors removes nothing, because "the read failed" is
not "no mirror is installed". The pass acts only on an interface the current or
previous configuration names: a priority-1 matchall mirred filter is a shape, not
a mark of ownership, and another tool can install the same one. One case stays out
of reach: an interface whose whole stanza was deleted while ze was down keeps its
mirror, because nothing then tells it apart from a filter ze never installed. To
retire that mirror, delete the interface from the configuration while ze runs, or
clear the mirror leaves first.

**The mirror owns its filters, not the qdisc it shares.** Mirroring attaches a tc
mirred filter at priority 1 to the qdisc at handle `ffff:` on the source
interface. That qdisc is a shared attachment point: flow-export sampling attaches
its own filter at priority 100 to the same object, and both hooks, ingress and
egress, hang off it. So mirror setup accepts a qdisc another subsystem created,
and mirror teardown deletes its own filters and leaves the qdisc standing, empty.
A teardown cannot know who created a shared qdisc. An empty qdisc carries no
filter and classifies no packet, and the next mirror or sampling setup adopts it.
Only the rollback of a failed setup deletes a qdisc, because it created that qdisc
moments earlier and knows so.

Ze always creates `clsact`, never the older `ingress` qdisc, because clsact carries
both hooks and can therefore serve a mirror with a different destination per
direction. `tc qdisc show` on an interface that once mirrored reports a clsact
qdisc with no filter on it, which is expected.

## BGP integration

The BGP reactor subscribes to the interface bus. When an address is added or removed on a unit that a BGP listener is bound to, the reactor starts or stops the listener automatically. When an address is migrated make-before-break (see below), the reactor signals `bgp/listener/ready` once the new listener is up, and the old listener is torn down only after that.

## Make-before-break migration

Interface administrative state (`disable`), MTU, MAC address, and moving an IP address from one interface or unit to another are declarative through configuration editing and `commit`. There is no imperative `request interface` mutation command (`migrate`, `up`, `down`, `mtu`, `mac`) or `ze interface migrate` command.

When a committed configuration moves an address from one interface or unit to another, Ze coordinates address installation make-before-break:

1. Add the new address.
2. Wait for DAD on the new address.
3. Signal BGP readiness on the new address.
4. Update the local state.
5. Remove the old address.

Each step is journaled with a rollback path so a failed commit restores the previous interface state.

## Tunnel interfaces

Ze supports GRE, IPIP, SIT, and IP6TNL tunnel families via netlink.

```text
interface {
    tunnel gre-to-dc2 {
        encapsulation {
            gretap {
                local  { ip 192.0.2.1; }
                remote { ip 198.51.100.1; }
                mac {
                    address 00:1a:2b:3c:4d:70;
                }
            }
        }
        unit main {
            ipv4 {
                address [ 10.255.0.1/30 ];
            }
        }
    }
    tunnel sit-v6over4 {
        encapsulation {
            sit {
                local  { ip 192.0.2.1; }
                remote { ip 198.51.100.2; }
            }
        }
        unit main {
            ipv6 {
                address [ fd00::1/64 ];
            }
        }
    }
}
```

The `remote` is mandatory and must be a specific address on every tunnel kind. Config verify refuses `0.0.0.0` and `::` (and a remote that is not an address), so `ze config validate` and a commit refuse it on either backend, naming the `set interface tunnel <name> encapsulation <kind> remote ip <address>` command that fixes it. The decapsulator matches the outer source address against the remote, and an unspecified remote would accept packets from any source (RFC 4213 Section 3.6 requires the decapsulator to verify the tunnel source). The netlink and VPP backends run the same check again before they program a tunnel.

| Type | Description |
|------|-------------|
| `gre` | GRE point-to-point tunnel. |
| `gretap` | GRE L2 tunnel (carries Ethernet frames). `mac { address }` is optional. |
| `ipip` | IPv4-in-IPv4 tunnel. |
| `sit` | IPv6-in-IPv4 tunnel. |
| `ip6gre` | GRE over IPv6. |
| `ip6gretap` | GRE L2 over IPv6. `mac { address }` is optional. |
| `ip6tnl` | IPv6-in-IPv6 tunnel. |
| `ipip6` | IPv4-in-IPv6 tunnel. Same kernel driver as `ip6tnl`, different inner protocol. |
| `vxlan` | VXLAN overlay over a UDP/IPv4 underlay. Mandatory `vni` (1..16777215), optional `port` (default 4789). |

The IPv4-underlay kinds (`gre`, `gretap`, `ipip`, `sit`) take a `ttl` leaf for the outer header, default 64, matching the `hoplimit` default of the IPv6-underlay kinds. `ttl 0` makes the kernel copy the inner packet's TTL, which drops traffic early when the underlay is more than one hop, so it is no longer the default. Only the kernel backend implements `ttl`: the VPP tunnel API carries no outer TTL, and a commit that sets one on the VPP backend is refused.

**Key.** The GRE kinds take a `key`, any 32-bit value, 0 included. A `gre` or `gretap` tunnel with `key 0` refuses a packet that carries no key. `ip6gre` and `ip6gretap` treat a packet with no key as key 0.

**Fragmentation.** The outer IPv4 header carries the Don't Fragment bit, and `no-pmtu-discovery` clears it. Linux cannot do that for every `ttl`, so Ze refuses the pairs that would not work: on `sit` any `ttl` other than 64 or 0, and on `ipip` any `ttl` other than 0. An `ipip` tunnel with `no-pmtu-discovery` therefore needs `ttl 0` written out, because its default is 64.

A reload that changes the encapsulation of a tunnel deletes the device and creates it again, so traffic on that tunnel stops for a moment.

All nine kinds are available on the gokrazy appliance image. The appliance kernel
builds `NET_IPGRE_DEMUX`, `NET_IPGRE`, `IPV6_GRE`, `NET_IPIP`, `IPV6_TUNNEL`,
`IPV6_SIT`, and `VXLAN` in, and the image build fails when any of the seven
answers as a module instead. Earlier images could create only two of the nine
kinds, so a config Ze accepted produced a device that never appeared.

### A tunnel that already exists

Ze compares the tunnel config against the config this process applied before, and
a netdev outlives the process that made it. So at every daemon start, and at every
plugin start, a tunnel has no previous spec and the create meets a device that is
already there. What holds the name decides the result:

| What holds the name | Result |
|---|---|
| Nothing | The create runs. |
| A tunnel of the configured kind | Ze keeps it and logs a warning. The device is not deleted and not rebuilt, so traffic crossing it is not interrupted. Its encapsulation parameters are not compared: the read-back carries the link type and no encapsulation field. |
| Any other device: a dummy, a bridge, a physical NIC, or a tunnel of a different kind | The apply fails. Ze does not delete a device it did not create. |

The last row is also what you meet after editing `encapsulation` while the daemon
is down. There is no previous spec to compare against, so the edit does not reach
the delete-and-recreate path. Ze refuses the config instead of running the old
encapsulation under the new addresses. Delete the tunnel, or give the new
encapsulation a new interface name.

## WireGuard interfaces

WireGuard interfaces are configured under `interface { wireguard <name> { ... } }`. Ze manages the interface via `wgctrl` and reconciles peers on config reload.

```text
interface {
    wireguard wg0 {
        private-key "<base64 key>";
        listen-port 51820;
        peer remote-site {
            public-key "<base64 key>";
            endpoint { ip 198.51.100.1; port 51820; }
            allowed-ips [ 10.0.0.0/24 fd00::/64 ];
            persistent-keepalive 25;
        }
        unit main {
            ipv4 {
                address [ 10.10.0.1/24 ];
            }
            ipv6 {
                address [ fd00::1/64 ];
            }
        }
    }
}
```

`allowed-ips` takes prefixes, host addresses, and `@<name>` for a `policy address-group`. `none` clears the list. A prefix with host bits set is refused, and so is a prefix that two peers of one interface both hold.

Peers are reconciled on `commit`: added peers are created, removed peers are deleted, changed peers are updated in place. Interface deletion during reconciliation is also handled.

## Route priority

The `route-priority` leaf on a unit controls the metric applied to default routes
learned from DHCP, from a router advertisement, or from another dynamic source on
that interface. Lower values mean higher priority. The `pppoe-client` list carries
the same leaf with the same meaning, for the route a PPPoE session installs when
IPCP completes.

```text
unit main {
    ipv4 {
        dhcp { enabled true; }
    }
    route-priority 100;
}
```

**The leaf defaults to 254.** A learned default route therefore ranks below a
static route and below every route a routing protocol produces. The number matches
the order `rib admin-distance` uses for protocols: connected 0, static 10, ebgp 20,
ospf 110, isis 115, ibgp 200. On link-down the metric is increased by 1024 to
deprioritize the interface, and restored when the link returns.

The metric decides ownership, not only preference. Ze installs a learned default
route in replace mode, and the kernel matches such a route on destination, metric,
and table. It does not match on the protocol that installed it. Two default routes
at different metrics are two kernel routes, and the lower metric forwards. Two
default routes at the same metric are one kernel route, owned by whoever wrote it
last.

### Upgrading from a release that installed learned routes at metric 0

Before this release Ze installed a learned default at metric 0, where a plain
static default route also lands, so the learned route replaced the operator's
static default and took its gateway. Read the routes with `show route | limit prefix default`: a
learned default that read `metric 0` yesterday reads `metric 254` today. Any policy
that matches on that metric (an `ip rule`, a firewall mark, a monitoring check)
must name 254. To keep the old metric, write `route-priority 0`. An explicit 0 is
not the same as an absent leaf: it puts learned routes back on metric 0, with the
takeover that metric carries.

A unit that writes no `route-priority` still leaves the IPv6 router advertisement
default routes to the kernel. Writing the leaf above 0 is what makes Ze set
`accept_ra_defrtr=0` and install `::/0` itself when NDP neighbor events report a
router.

### Routes carry a protocol stamp

Every route the interface layer installs is stamped with `rtm_protocol` 253, which
`show route` renders as `ze-iface`. This covers the DHCPv4 client, the IPv6 RA
default-route manager, the PPPoE client, and the PPP NCPs. A removal matches on
that protocol as well as on the destination, gateway, link, and metric, so a DHCP
lease expiry or a link bounce can no longer delete an operator static route that
happened to share the rest of the key. A route that survives the delete under
another protocol is logged as a warning that names that protocol.

| Value | Name | Producer |
|---|---|---|
| 250 | `ze-fib` | The BGP/sysrib FIB kernel plugin |
| 251 | `ze-static` | The static route plugin |
| 252 | `ze-policy-route` | Policy routing auto-tables |
| 253 | `ze-iface` | The interface layer: DHCP, RA, PPPoE, PPP |

## Data-plane backend (`kernel` and `vpp`)

The primary data-plane selector is `interface { backend }`. The Linux backend was renamed from `netlink` to `kernel` (the default) with no alias. VPP works behind `ze_vpp` (`backend vpp`), but is post-release and not supported in the first release:

```text
interface {
    backend kernel;
}
```

See [Features by Data Plane](dataplane-features) for the full `kernel` versus `vpp` interface compatibility matrix and [VPP](vpp) for VPP lifecycle details.

## IPv6 Router Advertisements

Ze both receives and sends Router Advertisements, and the two are separate
features.

**Receiving.** Ze manages IPv6 default routes from advertisements another router
sends. When a unit writes `route-priority` above 0, Ze sets `accept_ra_defrtr=0`,
takes the default route over from the kernel, and installs `::/0` at the configured
metric as NDP neighbor events report routers. See [Route priority](#route-priority).

**Sending.** Ze advertises prefixes, flags, and resolvers on a LAN unit, which is
the job radvd does on other systems. Hosts on the link build addresses by stateless
address autoconfiguration (SLAAC), learn a default router, and learn DNS resolvers.
The `iface-ra` plugin owns the socket, the timers, and the answers to Router
Solicitations (RFC 4861).

The `router-advertisement` container sits inside the per-unit `ipv6` container. It
is Linux only and `kernel` backend only: a tree with `backend vpp` is rejected at config
verify.

```text
interface {
    backend kernel;
    ethernet eth0 {
        unit 0 {
            ipv6 {
                address [ 2001:db8:1::1/64 ];
                forwarding true;
                router-advertisement {
                    enabled true;
                    maximum-interval 900;
                    minimum-interval 300;
                    router-lifetime 1800;
                    hop-limit 64;
                    prefix 2001:db8:1::/64 {
                        on-link true;
                        autonomous true;
                        valid-lifetime 86400;
                        preferred-lifetime 43200;
                    }
                    rdnss {
                        server [ 2001:db8:1::53 2001:db8:1::54 ];
                        lifetime 3600;
                    }
                }
            }
        }
    }
}
```

### Send and accept are separate

An advertising interface tells hosts to send it their off-link traffic. Set
`ipv6 { forwarding true; }` on that unit, or the kernel drops that traffic and
every host on the link loses connectivity. Leave `accept-ra` at 0 unless the same
interface also learns from another router.

Config verify cannot catch this, because forwarding can arrive from a sysctl
profile after verify runs. Ze reports the state instead: `ze doctor` emits
`doctor-iface-ra-forwarding` for each advertising interface whose
`net.ipv6.conf.<device>.forwarding` is 0, and for each whose kernel forwards no IPv6 at all.

Linux forwards IPv6 only while `net.ipv6.conf.all.forwarding` is 1 (or the device's `force_forwarding` is), so while any unit forwards, Ze holds that global switch at 1 and writes back each unit's own `forwarding` leaf, which the kernel overwrites when the switch changes.

### Container leaves

| Leaf | Range | Unit | Default | Meaning |
|---|---|---|---|---|
| `enabled` | | | `false` | Send advertisements on this unit. RFC 4861 Section 6.2.1 requires the default `false`, so a node never becomes a router by accident. |
| `maximum-interval` | 4..1800 | seconds | 600 | Longest wait between unsolicited advertisements (MaxRtrAdvInterval). |
| `minimum-interval` | 3..1350 | seconds | 200 | Shortest wait between unsolicited advertisements (MinRtrAdvInterval). |
| `router-lifetime` | 0..9000 | seconds | 1800 | How long hosts keep Ze in their default router list (AdvDefaultLifetime). |
| `hop-limit` | 0..255 | | 64 | Value hosts put in the Hop Limit field of their outgoing packets. 0 states no value. |
| `managed` | | | `false` | The M flag: hosts get their addresses from DHCPv6. |
| `other-config` | | | `false` | The O flag: hosts get other configuration, such as DNS, from DHCPv6. |
| `reachable-time` | 0..3600000 | milliseconds | 0 | How long a host treats a neighbor as reachable after a confirmation. 0 states no value. |
| `retransmit-timer` | | milliseconds | 0 | Time between retransmitted Neighbor Solicitations on this link. 0 states no value. |

Each `prefix` entry becomes one Prefix Information option. The list key is the
prefix in CIDR notation, and SLAAC needs a 64-bit prefix.

| Prefix leaf | Unit | Default | Meaning |
|---|---|---|---|
| `on-link` | | `true` | The L flag: hosts treat addresses in this prefix as on-link. |
| `autonomous` | | `true` | The A flag: hosts build addresses from this prefix by SLAAC. |
| `valid-lifetime` | seconds | 2592000 | How long the prefix stays valid. 30 days. 4294967295 never expires. |
| `preferred-lifetime` | seconds | 604800 | How long addresses from the prefix stay preferred. 7 days. |

### Resolvers (RDNSS)

The `rdnss` container points a link at a resolver without a DHCPv6 server
(RFC 8106). `server` is a leaf-list of up to 8 IPv6 addresses, and all of them
share one `lifetime`. That leaf has no default, which is what keeps the two
zero-like cases apart:

| You write | Ze advertises | Hosts do |
|---|---|---|
| No `lifetime` leaf | 3 x `maximum-interval` | Use the resolvers, and refresh them on each advertisement. |
| `lifetime 0` | 0 | Stop using these resolvers. |
| `lifetime 4294967295` | 4294967295 | Use the resolvers, and never expire them. |

`rdnss { dns-source { ... } }` chooses where the advertised resolvers come from, with the same `source`, `mode` and `received-interface` as the router's list (see [DNS](dns#where-the-routers-servers-come-from)). `configured` is `server`, `received` is every IPv6 resolver Ze learned from DHCPv6 or an accepted RA (never the host's resolv.conf), and `self` is the unit's own global or unique-local address. `radius` is refused. With no `dns-source` the list is `source [ configured received ]`, `mode first-usable`: a unit with `server` set advertises exactly that, and a unit with none advertises the learned resolvers instead of no RDNSS option.

| Case | What the RDNSS option carries |
|---|---|
| a learned resolver | a lifetime no longer than what remains of the lease that supplied it, recomputed at every send |
| a resolver the unit stops advertising | one advertisement, sent at once, with an extra RDNSS option of lifetime 0 for it (up to 8 per advertisement, at most 24 queued while the link is down) |
| a loopback, a zone-less link-local, or a link-local learned on another link | never advertised; each drop is logged at WARN |
| more than 8 selected | the first 8 in list order; the rest are logged |

### Validation

The YANG ranges bound each leaf on its own. Config verify applies the cross-leaf
rules of RFC 4861 that no single range can express, and each one rejects the
commit.

| Rule | Rejected input |
|---|---|
| `minimum-interval` is at most 0.75 x `maximum-interval` | `minimum-interval 500` with `maximum-interval 600` |
| `router-lifetime` is 0, or at least `maximum-interval` | `router-lifetime 300` with `maximum-interval 600` |
| `preferred-lifetime` is at most `valid-lifetime` | `valid-lifetime 3600` alone, because `preferred-lifetime` defaults to 604800 |
| The prefix carries no host bits | `prefix 2001:db8:1::1/64` |
| The prefix is not link-local | `prefix fe80::/64` |

`router-lifetime 0` is valid input: Ze then advertises its prefixes and its
resolvers while it is not a default router. Ze rejects a prefix with host bits
rather than masking them, because a masked prefix advertises something the operator
did not write.

### Send loop

One goroutine owns the socket and every timer of one sender. It joins `ff02::2` to
receive Router Solicitations, and it sends to `ff02::1`. Every advertisement leaves
with Hop Limit 255, which a receiver checks.

Each unsolicited interval is picked at random between `minimum-interval` and
`maximum-interval`, which keeps two routers on one link from synchronizing. The
first three advertisements after a start wait 16 seconds at most, so a new router
is found quickly. A solicitation draws an answer after a random wait of 500
milliseconds at most, and consecutive multicast advertisements stay 3 seconds
apart, so a flood of solicitations cannot become a flood of advertisements. A
sender that stops sends up to three advertisements with a Router Lifetime of 0, so
each host drops Ze from its default router list at once. Nothing leaves a link that
is down, and the next link-up event restarts the initial burst.

### CE role: a delegated prefix on a LAN

A unit with `ipv6 { delegated-prefix <wan> { subnet-id ...; interface-identifier ...; } }` numbers a /64 from the DHCPv6 prefix a `pppoe-client` WAN was delegated (RFC 7084 L-2), and is in the CE role. Each advertisement carries that /64 in a Prefix Information option with L and A set, and one Route Information option (RFC 4191) for the whole delegated prefix, both with the lifetimes that remain of the delegation at the moment of the send (RFC 9915 Section 6.3).

Its Router Lifetime is the configured value only while the main table holds an IPv6 default route through the WAN device and the unit advertises a prefix; otherwise it is 0 (RFC 7084 G-4, L-4). When that changes in either direction, an advertisement leaves at once rather than at the next interval, still within the 3 second spacing (G-5). A /64 whose delegation ended is advertised once with zero lifetimes, then dropped. A unit without `delegated-prefix` keeps its configured Router Lifetime whatever the WAN does.

### Counters

| Metric | Labels | Counts |
|---|---|---|
| `ze_iface_ra_sent_total` | `interface` | Every advertisement put on the wire, unsolicited and solicited together. |
| `ze_iface_ra_solicited_total` | `interface` | The advertisements that answered a Router Solicitation. |

A solicited advertisement increments both counters, so `ze_iface_ra_sent_total`
stays the total.

## Showing an interface

`show interface | limit name <name> | extensive` renders a detail block keyed by the logical name. The resolver translates the logical name to its kernel device first, so the output reports the actual bound device and its hardware identity, including the permanent (factory) MAC the `mac { match }` selector binds against.

```text
Name:       uplink
OS Name:    eth0
Index:      3
Type:       ethernet
State:      up
MTU:        1500
MAC:        02:11:22:33:44:55
Perm MAC:   a0:36:9f:12:34:56
Addresses:
  10.0.0.1/24 (inet)
```

| Field | Meaning |
|---|---|
| `Name` | The logical name from config. |
| `OS Name` | The kernel device the logical name resolved to. Shown when it differs from, or aliases, the logical name. |
| `MAC` | The operational (current) MAC, including any `mac { address }` override. |
| `Perm MAC` | The permanent (factory) MAC (`IFLA_PERM_ADDRESS`). Omitted for virtual devices that report none. This is the address `mac { match }` binds to, so it stays stable across an operational override. |

### The subcommands

| Command | Returns |
|---|---|
| `show interface` | Every interface (summary; add `\| extensive` for full detail). Narrow by type with `show interface \| limit type bond`. For bonds, the JSON payload includes a `bond` object with mode, hash policy, aggregator ID, and per-member LACP state. |
| `show interface \| summary` | One line per interface. |
| `show interface \| limit type <type>` | Only the interfaces of that type. An invalid type lists the valid ones. |
| `show interface \| errors` | Only the interfaces with a non-zero Rx/Tx error or drop counter. |
| `show interface rate` | Per-second rates. `\| limit name <name>` selects one interface. |
| `show interface \| limit name <name> \| extensive` | One interface, full detail. |
| `show interface \| limit name <name> \| counters` | One interface, counters. |
| `show interface scan` | Every interface the host has: name, Ze type and MAC address. |

Operational display commands stop at their subject and narrow server-side through `| limit <key> <value>` (with optional `| extensive` for full detail). Retired spellings such as `show interface brief`, `show interface errors`, `show interface name <name> detail`, and `show interface type <type>` are refused.

## Interface scanning

The `ze interface scan` command discovers all OS interfaces via netlink and reports them, useful for initial setup and troubleshooting.

## PPPoE client interfaces

Ze supports PPPoE client interfaces for CPE/subscriber use. The `pppoe-client` kind dials an access concentrator over a physical Ethernet interface, negotiates LCP/auth/IPCP, and presents the resulting PPP session as a routable interface with server-assigned addresses.

```text
interface {
    pppoe-client pppoe0 {
        source-interface eth2;
        authentication {
            username "user@isp.example";
            password "secret";
        }
    }
}
```

| Leaf | Description |
|---|---|
| `source-interface` | Physical Ethernet interface for PPPoE discovery (required). |
| `authentication / username` | Authentication username sent to the AC (required). |
| `authentication / password` | Authentication password, stored $9$-encoded on disk (required). |
| `service-name` | Desired PPPoE service name. Empty means accept any. |
| `ac-name` | Desired access concentrator name. Empty means accept any. |
| `no-default-route` | Do not install a default route via the PPP interface. |

The PPP device is created under the list key on every session and every reconnect, so `pppoe-client pppoe0` is the kernel device `pppoe0`, never a `pppN`. A static route `next { interface pppoe0 }`, a firewall `output-interface "pppoe0"` match and a masquerade rule therefore reach the session. The device exists only while a session is up; a static route through it waits for the device and follows it across a reconnect. The key is 1 to 15 octets (IFNAMSIZ), starts with a letter, holds only letters, digits, `_`, `.` and `-`, and may not repeat any other interface's key. See [PPPoE](pppoe) for the client's IPv6 and DHCPv6 prefix delegation.

## XFRM interfaces

XFRM interfaces provide route-based IPsec. Traffic routed through the XFRM interface is encrypted by the kernel's XFRM subsystem; traffic arriving on it is decrypted. Ze manages XFRM interface creation and deletion via netlink.

```text
interface {
    xfrm ipsec0 {
        if-id 42;
        unit main {
            ipv4 {
                address [ 10.255.0.1/30 ];
            }
        }
    }
}
```

| Field | Type | Description |
|---|---|---|
| `if-id` | uint32 | XFRM interface ID, must match the IPsec SA's `if-id`. |

XFRM interfaces are typically paired with IPsec tunnel configuration. See [IPsec VPN](ipsec) for the IKE and SA setup.

## Per-interface rate tracking

Ze samples interface counters every second and computes per-interface rates for rx/tx bytes, packets, errors, and drops.

```bash
show interface rate              # All interfaces
monitor interface rate           # Live streaming
```

Twelve Prometheus gauges under `ze_interface_*` expose the rates. Bond interfaces also export `ze_interface_bond_members_active` and `ze_interface_bond_members_configured`. The web UI includes rate columns in the interface table.

## Network instances (VRF)

Ze cannot run a named network instance yet. The configuration grammar exists, `network { instance <name> { table <id>; interface [ ... ]; } }` with a table ID from 1000 to 1999, but Ze refuses every config that declares an instance. Every interface belongs to the one instance that runs, `default`, which uses the kernel main table. `show network instance` lists it, and answers the same `default` row on every router.

To give some traffic its own routes today, use a [named routing table](static-routes#routing-tables) with [Policy Routing](policy-routing).

## What is not implemented

A few things you would expect on a more mature network OS are not in Ze. The honest list: VRF route isolation (see [Network instances](#network-instances-vrf)), ERSPAN, MACsec, Geneve, physical-layer tuning (speed, duplex, autoneg), and 802.1X. VXLAN, VRRP, and bonding/LACP were on this list and are no longer: VXLAN is a tunnel encapsulation on both backends, VRRP has its own [page](vrrp), and bonding/LACP is configured under `interface bond <name>` on both `kernel` and post-release `vpp`. The capability table in the [in-tree interfaces features page](https://github.com/ze-software/ze/blob/main/docs/features/interfaces.md) has the full list.

## See also

- [Features by Data Plane](dataplane-features) for the `kernel` versus `vpp` interface support matrix.
- [In-tree interfaces feature page](https://github.com/ze-software/ze/blob/main/docs/features/interfaces.md) for the capability matrix.
- [Operation: command reference](command-reference) for `ze interface` and `ze show interface`.
- [FIB](fib) for how routes reach the kernel forwarding table after interfaces are configured.
- [VPP](vpp) for the VPP data plane integration.

> Adapted from [main/docs/features/interfaces.md](https://github.com/ze-software/ze/blob/main/docs/features/interfaces.md) and [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
