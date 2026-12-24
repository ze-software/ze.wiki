> **Pre-Alpha.** This page describes behavior that may change.

Kernel backend for the `iface` component. Default on Linux. Handles interface lifecycle, addresses, routes, neighbors, bridges, bonds/LACP, VLANs, tunnels, WireGuard, macvlan, XFRM interfaces, reverse-path checks, and traffic mirroring through netlink (no `iproute2` shell-outs).

## Category

Infrastructure.

## Configuration

Selected implicitly as the default backend on Linux. No explicit configuration is needed unless you want to override the backend selection.

```text
interface {
    backend kernel;            # Default
}
```

## Behaviour

The plugin implements the 50-method `Backend` interface that `iface` uses to manipulate interfaces. The methods cover:

| Area | Operations |
|---|---|
| Lifecycle | create dummy, veth, bridge, VLAN, tunnel, WireGuard, macvlan, and XFRM devices; delete; admin up and down; MTU and MAC |
| Addresses | add and remove (also point-to-point), replace with a lifetime, ask whether an address is local |
| Routes and neighbors | add, remove, and list routes; route lookup; list kernel routes; list and watch neighbors |
| Bridges | add and remove a port, set STP |
| Bonds | create, update, delete, enslave and release members (admin-down before `LinkSetMaster` to flush IPv6 link-local addresses), raw rtnetlink decode for `IFLA_BOND_AD_LACP_ACTIVE`, `IFLA_BOND_AD_INFO`, and slave state attributes, `CONFIG_BONDING=y` in the runtime kernel profile, and `bond` kernel capability probe (`doctor-bond-unavailable`, `doctor-bond-unknown`) |
| VLAN QoS | update the 802.1p ingress and egress maps (used by [class-of-service](class-of-service)) |
| Reverse path | install the IPv6 check as an nftables table; the IPv4 check is the `rp_filter` sysctl, so the IPv4 call installs nothing here |
| Mirroring | set up, remove, and list mirrors |
| Inspection | get an interface or link, list interfaces, stats, link speed and duplex, reset counters |
| Monitor | start and stop the netlink monitor |

The VPP Linux Control Plane pair methods (`SetupLCPPair`, `RemoveLCPPair`) belong to the VPP backend. Every operation goes through the Go `vishvananda/netlink` library (and `google/nftables` for the IPv6 reverse-path table) and talks to the kernel directly.

Kernel tunables are not a backend operation: the `iface` component hands per-unit `ipv4` and `ipv6` leaves to the [sysctl](sysctl) component. The one sysctl the backend writes itself is `promote_secondaries`, enabled before it removes a primary IPv4 address that has same-subnet secondaries, so the kernel promotes a secondary instead of flushing them all.

It also runs the netlink multicast monitor that publishes bus events for every interface and address change, which is how the BGP reactor, the DHCP plugin, and the rest of the system react to link and address transitions.

The monitor asks for a 1 MiB receive buffer on each of its netlink sockets (link, address, neighbor, and the counter socket). The kernel drops a multicast notification it cannot queue, before Ze ever sees it, and the default `net.core.rmem_default` lost link transitions during rapid flaps. The request is not forced, so the kernel clamps it to `net.core.rmem_max`.

## Metrics

| Metric | What it counts |
|---|---|
| `ze_iface_link_events_coalesced_total{name}` | Carrier and router events superseded in the link queue before the worker took them |
| `ze_iface_link_worker_blocked_total{name}` | Link events whose worker waited for the lock a config commit holds |
| `ze_iface_link_events_queued_while_blocked_total{name}` | Link events that arrived while the worker was waiting for that lock |
| `ze_iface_carrier_resyncs_total{name}` | Interfaces whose route metric the carrier resync repaired |
| `ze_iface_resolver_events_dropped_total{name}` | Oldest resolver link events discarded to make room on a full subscriber channel |
| `ze_iface_config_apply_started_total` | Config applies that started the DHCP and RA reconcile. There is no completion counter, so a wedged reconcile reads the same as a healthy one |

## Interactions

- Loaded by the `iface` component when the `backend` leaf is `kernel` (the default on Linux).
- `iface-dhcp` uses this plugin's address operations to install DHCP leases.
- The BGP reactor subscribes to the monitor's bus events.

## Route ownership

Every route this backend installs carries the `rtm_protocol` of the subsystem that asked for it, and an install that names no producer is refused. Routes from the interface layer itself (DHCPv4 client, IPv6 RA default route, PPPoE client, PPP NCPs) carry 253; other Ze producers carry their own values (kernel FIB 250, static routes 251, policy routing 252, GTSM 249, IPsec source guard 248). A removal matches on that protocol as well as on the destination, gateway, link, and metric, so a DHCP lease expiry or a link bounce cannot delete an operator static route that happened to share the rest of the key. A route that survives the delete under another protocol is logged as a warning naming that protocol.

`ze doctor` reports `doctor-iface-macvlan` when Ze cannot create a probe macvlan device: a warning without CAP_NET_ADMIN, an error when the kernel lacks bridge-mode macvlan (`CONFIG_MACVLAN` or the `macvlan` module).

## Traffic mirroring and the shared qdisc

Mirroring attaches a `tc mirred` filter at priority 1 to the `clsact` qdisc at
handle `ffff:`. That qdisc is a shared attachment point, so setup adopts one
another subsystem created (flow-export sampling attaches at priority 100), and
teardown deletes its own filters and leaves the qdisc standing, empty. Only the
rollback of a failed setup deletes a qdisc, because it created that qdisc moments
earlier.

## Source

`main/internal/plugins/iface/netlink/`

## See also

- [Interfaces configuration](configuration-interfaces)
- [Interface component](interface)
- [iface-dhcp](iface-dhcp)
- [Features by Data Plane](dataplane-features)
- [Plugin index](plugins)

> Adapted from [main/docs/features/interfaces.md](https://github.com/ze-software/ze/blob/main/docs/features/interfaces.md).
