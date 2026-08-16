> **Pre-Alpha.** This page describes behavior that may change.

Netlink backend for the `iface` component. Default on Linux. Handles interface lifecycle, address management, bridges, VLANs, sysctl tuning, and traffic mirroring through pure netlink (no `iproute2` shell-outs).

## Category

Infrastructure.

## Configuration

Selected implicitly as the default backend on Linux. No explicit configuration is needed unless you want to override the backend selection.

```text
interface {
    backend netlink;           # Default
}
```

## Behaviour

The plugin implements the 34-method `Backend` interface that `iface` uses to manipulate interfaces: create, delete, bring up, bring down, add address, remove address, configure a sysctl, enable STP, add a bridge member, set up traffic mirroring, and so on. Every operation goes through the Go `vishvananda/netlink` library and talks to the kernel directly.

It also runs the netlink multicast monitor that publishes bus events for every interface and address change, which is how the BGP reactor, the DHCP plugin, and the rest of the system react to link and address transitions.

## Interactions

- Loaded by the `iface` component when the `backend` leaf is `netlink` (the default on Linux).
- `iface-dhcp` uses this plugin's address operations to install DHCP leases.
- The BGP reactor subscribes to the monitor's bus events.

## Route ownership

Routes this backend installs carry `rtm_protocol` 253, and a removal matches on
that protocol as well as on the destination, gateway, link, and metric. A DHCP
lease expiry or a link bounce therefore cannot delete an operator static route
that happened to share the rest of the key. A route that survives the delete under
another protocol is logged as a warning naming that protocol.

## Traffic mirroring and the shared qdisc

Mirroring attaches a `tc mirred` filter at priority 1 to the `clsact` qdisc at
handle `ffff:`. That qdisc is a shared attachment point, so setup adopts one
another subsystem created (flow-export sampling attaches at priority 100), and
teardown deletes its own filters and leaves the qdisc standing, empty. Only the
rollback of a failed setup deletes a qdisc, because it created that qdisc moments
earlier.

## Source

`main/internal/plugins/iface/netlink/`
