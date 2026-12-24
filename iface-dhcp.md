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

With `dhcpv6 { pd { } }` set, every DHCPv6 message carries an IA_PD (prefix delegation), with a prefix-length hint when `pd { length <48-64>; }` is set. Each delegated prefix is published as a lease on the interface. A LAN unit numbers a /64 from a `pppoe-client` delegation with `ipv6 { delegated-prefix <pppoe-client> { ... } }` and advertises it (see [IPv6 Router Advertisements](configuration-interfaces#ipv6-router-advertisements)).

Every DHCPv6 message carries one stable DUID: the `duid` leaf when set (colon-separated hex octets, the 2-octet type code then 1 to 128 octets, RFC 9915 Section 11.1; a commit refuses any other form), otherwise a DUID-LL built from the device MAC. A DUID-LL is a known deviation from RFC 9915 Section 11.4 advice; set `duid` where that matters. Earlier builds sent a fresh time-stamped DUID per Solicit, so a server hands out one new binding once after the upgrade.

## Behaviour

For DHCPv4, the plugin runs the full DORA (Discover, Offer, Request, Ack) exchange, installs the leased address directly via netlink, and tracks the lease through its renewal and expiry lifecycle. DHCPv4 flags bits 1 to 15 are always sent as zero, even when the server's OFFER or ACK sets them (RFC 2131 Section 2). An infinite DHCPv4 lease (lease time 0xffffffff) is installed with the kernel's infinite lifetime.

The DHCPv6 client follows RFC 9915. It acquires a lease with Solicit, Advertise, Request and Reply, or with a Rapid Commit Reply. It extends the lease with Renew to the leasing server at the earliest T1 of its IAs and with Rebind to any server at the earliest T2, for as long as a server answers. Each exchange retransmits on the RFC 9915 Section 15 schedule, Solicit backing off to SOL_MAX_RT (3600 s, or the server's value between 60 and 86400) and never stopping, at most 20 messages in any 20 s per interface. A valid lifetime of 0 removes the lease; an address with preferred above valid lifetime, or an IA with T1 above T2, is discarded.

The kernel runs duplicate address detection on each leased address. When an address fails DAD while the link is up, the client removes it from the lease, logs a Warn, and sends a Decline for it. On the VPP backend no DAD outcome is readable, so the client declines nothing and logs one Warn saying so. When the device goes down and up, the client may have moved link: with a delegated prefix held it sends a Rebind, otherwise a Confirm (at most once every 30 s), and reinstalls the leased addresses the kernel deleted. A Reply where every answer says NotOnLink drops the lease and solicits again.

On stop the client removes its addresses, then sends a Release and waits at most 3 s. A delegated prefix a LAN unit took a /64 from is left out of the Release (RFC 9915 Section 6.3).

Bus events are published for every lease lifecycle change: `interface/dhcp-acquired`, `interface/dhcp-renewed`, `interface/dhcp-expired`. Each event carries the name, unit, address, prefix length, router, DNS servers, and lease time.

A `disable` on the interface or on the unit stops the client, and the address and default route its lease installed are removed. See [Disabling an interface or a unit](configuration-interfaces#disabling-an-interface-or-a-unit).

Concurrent v4 and v6 on the same unit is supported.

On a unit with a `vlan-id`, both clients, the leased address and the default route are on the VLAN subinterface (`uplink.100`), not on its parent.

When every valid lifetime has run out, the DHCPv6 client removes the addresses, publishes one `interface/dhcp-expired` per lease (a delegated prefix included), and solicits again.

The DNS servers each lease carries become a learned record that the router's resolver selection, the [LAN resolver](dns#lan-dns-resolver), the [DHCP server](dhcp-server) and RA RDNSS can take through their `dns-source` lists (see [DNS](dns#where-the-routers-servers-come-from)).

The address reconcile that runs on every commit keeps a leased address in place, because its client registers it as leased, and never installs or re-times one itself.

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

## See also

- [Interfaces configuration](configuration-interfaces#dhcp)
- [Interface component](interface)
- [iface-netlink](iface-netlink)
- [DNS](dns) for what Ze does with the learned resolvers
- [Plugin index](plugins)

> Adapted from [main/docs/features/interfaces.md](https://github.com/ze-software/ze/blob/main/docs/features/interfaces.md).
