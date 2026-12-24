> **Pre-Alpha.** This page describes behavior that may change.

DHCP server plugin serving leases to LAN clients per RFC 2131/2132. Address pool with bitmap allocation, lease tracking with expiry timers, full DISCOVER/OFFER/REQUEST/ACK/NAK/RELEASE/DECLINE state machine, static MAC-to-IP mappings, subnet matching for multi-handler dispatch, support for multiple named address ranges per subnet, and PXE boot options (RFC 4578) for network provisioning.

## PXE boot

The server can hand PXE clients a bootfile and next-server, which is how [Zero-Touch Provisioning](ze-install) bootstraps bare-metal targets. It detects PXE clients via option 60 (`PXEClient:`), reads option 93 (client architecture) per RFC 4578 to select a BIOS or UEFI bootfile, and serves options 43 (vendor-specific), 66 (next-server), and 67 (bootfile name). The `ze install remote` command wires these up automatically; see [Zero-Touch Provisioning](ze-install) for the full PXE flow.

## Category

Subsystem.

## Configuration

```text
service {
    dhcp-server {
        enabled true;
        listen-interface eth1;

        shared-network lan {
            subnet 192.168.1.0/24 {
                range pool1 {
                    start 192.168.1.100;
                    stop 192.168.1.200;
                }
                lease-time 86400;
                default-router 192.168.1.1;
                dns-server 8.8.8.8;
                dns-server 8.8.4.4;
                domain-name example.com;

                static-mapping printer {
                    mac-address aa:bb:cc:dd:ee:ff;
                    ip-address 192.168.1.10;
                }
            }
        }
    }
}
```

### Multiple named ranges

A subnet can define multiple named address ranges for segmented allocation:

```text
shared-network lan {
    subnet 192.168.1.0/24 {
        range clients {
            start 192.168.1.100;
            stop 192.168.1.199;
        }
        range servers {
            start 192.168.1.200;
            stop 192.168.1.250;
        }
    }
}
```

Each range has an independent bitmap pool. Ranges must not overlap and are allocated in order: the first range fills before the second is used. Up to 10 ranges per subnet are supported.

## Configuration reference

| Path | Type | Default | Description |
|---|---|---|---|
| `dhcp-server/enabled` | boolean | false | Enable the DHCP server. |
| `dhcp-server/listen-interface` | leaf-list | -- | Interfaces to serve DHCP on. |
| `dhcp-server/shared-network/<name>/subnet/<prefix>/range/<name>/start` | IPv4 address | -- | First allocatable address. |
| `dhcp-server/shared-network/<name>/subnet/<prefix>/range/<name>/stop` | IPv4 address | -- | Last allocatable address. |
| `dhcp-server/shared-network/<name>/subnet/<prefix>/lease-time` | uint32 | 86400 | Lease duration in seconds (60-604800). While the subnet's `dns-source` reaches `received` and no learned resolver is usable, replies carry a 60-second lease instead, so a client that leased with the WAN down renews within a minute of it coming up (RFC 5625 Section 5.3). |
| `dhcp-server/shared-network/<name>/subnet/<prefix>/default-router` | IPv4 address | -- | Default gateway (option 3). |
| `dhcp-server/shared-network/<name>/subnet/<prefix>/server-identifier` | IPv4 address | -- | Address used as option 54 in this subnet's replies. Unset: the listen interface's address in the subnet. |
| `dhcp-server/shared-network/<name>/subnet/<prefix>/dns-server` | leaf-list of IPv4 address | -- | DNS servers (option 6): the `configured` class of `dns-source`. |
| `dhcp-server/shared-network/<name>/subnet/<prefix>/dns-source` | container | `source [ configured received ]`, `mode first-usable` | Where option 6 comes from: `configured` (`dns-server`), `received` (IPv4 resolvers Ze learned on its WAN), `self` (Ze's own address in the subnet on the receiving interface; none for a relayed request). `radius` is refused. A loopback address is never handed out. With no `dns-source` and no `dns-server`, the subnet hands out the learned resolvers; write `dns-source { source configured; }` to send no option 6. |
| `dhcp-server/shared-network/<name>/subnet/<prefix>/domain-name` | string | -- | Domain name (option 15). |
| `dhcp-server/shared-network/<name>/subnet/<prefix>/static-mapping/<name>/mac-address` | string | -- | Client MAC address. |
| `dhcp-server/shared-network/<name>/subnet/<prefix>/static-mapping/<name>/ip-address` | IPv4 address | -- | Fixed IP for this client. |

This server speaks DHCPv4 only. The subnet prefix, `default-router`, every `dns-server` and the PXE `tftp-server` must be IPv4, and an IPv6 value, including an IPv4-mapped IPv6 spelling such as `::ffff:192.0.2.1`, is refused when the configuration is validated. Range bounds and static mappings must sit inside the IPv4 prefix. Earlier builds accepted an IPv6 value and the daemon then crashed on the first DHCPDISCOVER.

## Behaviour

`dhcpserver` runs inside the daemon only. It resolves each `listen-interface` to its kernel device through the interface plugin's in-process selector table (`iface.ResolveDevice`, supporting `os-name` and `mac match` selectors), so starting it as an external plugin process is refused.

The server binds to the resolved kernel devices using `SO_BINDTODEVICE` (Linux).

### Hardware-unicast reply delivery (RFC 2131 Section 4.1)

When replying unicast to an unconfigured client (`yiaddr`, broadcast flag clear, non-relayed), Ze installs a Linux neighbor entry mapping `yiaddr` to the client hardware address (`chaddr`) before sending the UDP reply. Ze never overwrites an existing `PERMANENT` or `NOARP` neighbor entry. If a held entry matches `chaddr`, unicast proceeds. If it names another MAC or the neighbor table cannot be read or updated, Ze falls back to broadcast.

Every UDP reply write failure increments `ze_dhcp_reply_write_errors_total{interface}` and raises `doctor-dhcp-reply-write-failed`.

### Several subnets on one interface

A `shared-network` holds the subnets of one physical segment, as in ISC dhcpd and Kea. A LAN bridge addressed 192.168.50.1/24 and 10.99.0.1/24 serves both subnets when they sit in one shared network. A listen interface serves only the shared networks it holds an address in, so a second LAN interface never hands out the first LAN's addresses. An interface with no IPv4 address in any configured subnet answers only relayed clients; the server logs a warning and `ze doctor` reports `doctor-dhcp-segment-address`. A relayed request (non-zero `giaddr`) is served from the shared network holding the relay's address. Option 82 relay information is not read yet, so a relayed request selects its segment by `giaddr` alone.

For each client the server chooses, in this order:

1. A `static-mapping` for the client's MAC in any subnet of the segment, so a reservation in the second subnet wins over the first subnet's pool.
2. The address the server already holds for the client.
3. For a DHCPDISCOVER, the requested address when it is free in a pool of the segment.
4. A new address from the pool of the subnet holding the interface's primary address (relayed: the relay's address), then the other subnets' pools, shared networks by name and subnets by prefix text.

A client renewing or rebooting with an address that differs from its reservation, or that lies in no subnet of the segment, gets a DHCPNAK and starts again, so a reservation added later takes effect at its next renewal.

Option 54 (server identifier) is the subnet's `server-identifier` when the listen interface holds that address (when it does not, the server does not answer and logs the fix), otherwise the interface's own address in the subnet, and for a relay-only subnet the interface's primary address. `default-router` never chooses it. A REQUEST naming any of the server's addresses on the segment is accepted (RFC 2131 Section 4.1). A commit refuses a `server-identifier` that is not a unicast host address, or that is the subnet's network or broadcast address. Set it when the interface holds several addresses in one subnet, such as a VRRP virtual address:

```text
service {
    dhcp-server {
        listen-interface br0;
        shared-network lan {
            subnet 10.99.0.0/24 {
                server-identifier 10.99.0.2;
            }
        }
    }
}
```

Leases are tracked with expiry timers. Expired leases return their address to the pool. The server handles RELEASE and DECLINE messages to free addresses early.

## Robustness

Two operational safeguards keep the server honest about what it is actually doing.

### Guard against zero listeners and strict reload rollback

The server binds one UDP listener per configured interface. At boot, bind failures are logged non-strictly so the remaining interfaces still serve. If zero listeners bind, the server logs an error naming the failed interfaces and serves nothing instead of reporting healthy startup:

```text
ERROR dhcpserver: no interfaces bound; server not serving  interfaces=[eth1]
```

When at least one listener binds, the "started" line reports the count of shared networks, the interface list, and the number of listeners that actually bound, so a partial bind is visible rather than hidden.

On reload, listener binding is strict all-or-rollback: every configured `listen-interface` must resolve and bind. If any listener fails to bind, Ze closes the candidate listeners, rebinds the previous handlers and listeners, and rolls back the transaction (reporting lost running state if restoring the previous listeners also fails). Subnets whose address plan (prefix, ranges, and static mappings) did not change keep their active lease tables across reloads.

### Name the competing server in unanswered-REQUEST logs

A DHCPREQUEST goes unanswered only when it is not addressed to this server: either the client's option 54 (server-id) names a different DHCP server, or the requested address is outside any configured subnet. When the server-id is valid but is not one of our own, the log line names it explicitly:

```text
INFO dhcpserver: no reply to REQUEST (client selected another DHCP server)
     mac=... selected-server-id=192.168.1.250 our-server-ids=[192.168.1.1] requested-ip=...
```

This makes a competing DHCP server on the provisioning segment diagnosable from this log alone. A booted kernel's `ip=dhcp` racing a second server is the classic cause of a target that PXE-boots but then cannot reach us. When the REQUEST is simply outside our subnet (no foreign server-id), the log says so without the extra detail.

## See also

- [Zero-Touch Provisioning](ze-install) for the PXE boot flow this server bootstraps.
- [Plugins](plugins) for the plugin list.
- [DNS](dns) for the `dns-source` list and the LAN resolver option 6 can point at.

## Source

`main/internal/plugins/dhcpserver/`

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md#dhcp-server), [main/docs/plugin-overview.md](https://github.com/ze-software/ze/blob/main/docs/plugin-overview.md) and `main/internal/plugins/dhcpserver/register.go`.
