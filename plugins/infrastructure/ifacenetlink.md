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

The plugin implements the 33-method `Backend` interface that `iface` uses to manipulate interfaces: create, delete, bring up, bring down, add address, remove address, rename, configure a sysctl, enable STP, add a bridge member, set up traffic mirroring, and so on. Every operation goes through the Go `vishvananda/netlink` library and talks to the kernel directly.

It also runs the netlink multicast monitor that publishes bus events for every interface and address change, which is how the BGP reactor, the DHCP plugin, and the rest of the system react to link and address transitions.

## Interactions

- Loaded by the `iface` component when the `backend` leaf is `netlink` (the default on Linux).
- `ifacedhcp` uses this plugin's address operations to install DHCP leases.
- The BGP reactor subscribes to the monitor's bus events.

## Source

`main/internal/plugins/ifacenetlink/`
