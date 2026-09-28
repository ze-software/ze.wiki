> **Pre-Alpha.** This page describes behavior that may change.

DHCP client for managed interfaces. Supports DHCPv4 (RFC 2131, full DORA) and DHCPv6 (IA_NA addresses, with an IA_PD prefix installed when the server offers one) concurrently on the same unit.

## Category

Infrastructure.

## Configuration

Enabled per unit inside the per-family containers under `ipv4` and `ipv6`.

```text
interface {
    ethernet uplink {
        mac { address 00:1a:2b:3c:4d:5e; }
        unit main {
            ipv4 {
                dhcp {
                    enabled true;
                    client-id "ze-uplink";
                    hostname "my-router";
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

The `dhcpv6 { pd { length <48-64>; } }` leaf is accepted but does nothing yet: the client never asks the server for a delegated prefix, so the length is not sent.

## Behaviour

For DHCPv4, the plugin runs the full DORA (Discover, Offer, Request, Ack) exchange, installs the leased address directly via netlink, and tracks the lease through its renewal and expiry lifecycle. For DHCPv6, it sends a Solicit with Rapid Commit and accepts either an immediate Reply or, when the server does not do Rapid Commit, the full Solicit, Advertise, Request, Reply exchange. The Solicit carries an IA_NA (identity association for non-temporary addresses) and no IA_PD. When a Reply nevertheless carries an IA_PD (prefix delegation), each delegated prefix is installed and published as a lease.

Bus events are published for every lease lifecycle change: `interface/dhcp/lease-acquired`, `interface/dhcp/lease-renewed`, `interface/dhcp/lease-expired`. Each event carries the name, unit, address, prefix length, router, DNS servers, and lease time.

A `disable` on the interface or on the unit stops the client, and the address and default route its lease installed are removed. See [Disabling an interface or a unit](configuration-interfaces#disabling-an-interface-or-a-unit).

Concurrent v4 and v6 on the same unit is supported.

DHCPv6 has no Renew or Rebind. This is a known issue. At T1 the client sends a fresh Solicit instead of a Renew, and tries once more at T2 if that fails. It makes no further attempt after that, so when the valid lifetime runs out it removes the addresses, publishes `lease-expired`, and starts again with a new Solicit.

## Interactions

- Uses `iface-netlink` (the backend) for address installation.
- The BGP reactor subscribes to lease events and starts or stops listeners when addresses change.

A default route from a lease is installed at the unit's `route-priority` metric,
which defaults to 254, and is stamped `rtm_protocol` 253 (`ze-iface`). A lease
expiry removes only a route carrying that protocol, so it cannot delete an
operator static default that shares the rest of the kernel key. See
[Route priority](configuration-interfaces#route-priority).

## Source

`main/internal/plugins/iface/dhcp/`
