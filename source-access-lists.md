> **Pre-Alpha.** This page describes behavior that may change.

Every client-facing service Ze runs accepts two optional lists, `allow-from` and `deny-from`, that say which client addresses it answers. You need no firewall rule: Ze checks each connection or datagram itself. WireGuard is the exception, because the kernel holds its socket, so Ze writes that check into a firewall table of its own.

A source access list is an extra gate, not a replacement for authentication or TLS.

## Example

One group names the operations network, and two services use it:

```text
policy {
    address-group noc {
        cidr [ 198.51.100.0/24 2001:db8:100::/48 ];
    }
}
environment {
    ssh {
        enabled true;
        allow-from [ @noc 192.0.2.0/24 ];
        deny-from [ 192.0.2.66 ];
        server main { ip 0.0.0.0; port 22; }
    }
}
telemetry {
    prometheus {
        enabled true;
        allow-from [ @noc ];
        server main { ip 192.0.2.1; port 9273; }
    }
}
```

SSH answers `198.51.100.7` and `192.0.2.10`. It closes the connection of `192.0.2.66` (denied) and `203.0.113.5` (not allowed) before it sends its banner.

## Services

| Service | Configuration | What a refused client sees |
|---|---|---|
| SSH | `environment ssh` | Connection closed |
| Web UI | `environment web` | Connection closed, before TLS |
| REST API | `environment api-server rest` | Connection closed |
| gRPC API | `environment api-server grpc` | Connection closed |
| gNMI | `environment gnmi` | Connection closed |
| MCP | `environment mcp` | Connection closed |
| Looking glass | `environment looking-glass` | Connection closed, before TLS |
| Prometheus exporter | `telemetry prometheus` | Connection closed |
| Plugin hub | `bus hub` | Connection closed, before TLS. Ze's own plugins on the box are always admitted |
| BMP collector | `environment bmp` | Connection closed |
| Image server | `service image-server` | Connection closed |
| DNS resolver | `service dns-resolver` | `REFUSED`. An enabled resolver needs at least one allowed address |
| GeoDNS | `service geodns` | `REFUSED` |
| AS112 | `service as112` | No answer, or HTTP `403` over DoH. Loopback and the node's own anycast addresses are always admitted |
| L2TP | `environment l2tp` | No answer to a new tunnel. An established tunnel is not affected |
| TFTP server | `service tftp-server` | TFTP error 2, access violation |
| RADIUS CoA and Disconnect | `l2tp auth radius` | No answer. The lists can only narrow the configured RADIUS servers, never add a source |
| WireGuard | `interface wireguard <name>` | Packet dropped and counted, see [WireGuard](#wireguard) |

Routing protocols, the DHCP server and the NTP client do not have these lists.

## How a source is judged

1. The longest matching prefix wins, across both lists. A host in `allow-from` inside a denied `/24` is admitted, and a host in `deny-from` inside an allowed `/24` is refused.
2. When the same prefix is in both lists, `deny-from` wins.
3. A source that matches neither list is admitted only when `allow-from` is not written.

So `deny-from` alone means everyone except these, and `allow-from` means only these. `allow-from [ none ]` admits nobody.

An IPv4 client that reaches an IPv6 `::` listener is judged as IPv4.

## What you can write

- Hosts (`192.0.2.7`) and prefixes with their network address (`192.0.2.0/24`). `192.0.2.9/24` is refused, with the command that corrects it.
- `@<name>` of an [address group](address-groups) with static `cidr` members. Groups fed by `url`, `dns`, `country`, packets or another program are refused.
- `none`, alone.

An empty group can stand beside other members as a placeholder. A list that holds only empty groups is refused, and so is deleting a group that a list still names.

## Changing a list

A commit that changes a list, or a group it names, takes effect at once. No socket is reopened, and connections already established stay up.

**Ze protects your own session.** A plain `commit` over SSH, web, REST, gRPC, gNMI or MCP is refused when the new lists would refuse the address you commit from on that service. Use `commit confirmed <seconds>` from SSH or the web interface to try such a change: Ze rolls it back unless you confirm it. The local console is exempt.

## At startup

A commit refuses an invalid list. If a configuration file edited by hand holds one, the daemon starts without that service rather than open to everyone, and `ze doctor` reports `doctor-service-not-started` with the cause and the fix. The other services start normally. WireGuard is stricter: an invalid list on a WireGuard interface refuses `ze start`.

## WireGuard

```text
policy {
    address-group noc {
        cidr [ 198.51.100.0/24 ];
    }
}
interface {
    backend kernel;
    wireguard wg0 {
        listen-port 51820;
        private-key "<base64-key>";
        allow-from [ @noc 192.0.2.0/24 ];
        deny-from [ 192.0.2.66 ];
    }
}
```

- `listen-port` must be written, because the rules match that UDP port.
- The rules are in the firewall table `ze_wireguard_source_access`. `show firewall ruleset | limit name wireguard_source_access` shows them with their drop counters.
- `firewall backend` and `interface backend` must name the same data plane.
- An `allow-from` pins the peers to those addresses, so a roaming peer is dropped when its address changes to one outside the list.
- `ze doctor` reports `doctor-wireguard-access-missing` when the kernel does not hold part of the table.

## Limits

- A UDP source address can be forged. For DNS, L2TP, TFTP, RADIUS and WireGuard the lists limit who gets an answer, and do not prove who sent the packet.
- Ze reads the address of the socket only, never an `X-Forwarded-For` header. Behind a reverse proxy or NAT, every client has the address of the proxy or gateway.
- Refusals are counted in `ze_<service>_source_refused_total`, with the reason `denied` or `not-allowed`. They are not logged above debug level.

## See also

- [Address Groups](address-groups) for the groups these lists name.
- [Firewall](firewall) for filtering everything else.
- [Authorization](authorization) for what a user can do once connected.
- [Monitoring](monitoring) for the metrics.

> Adapted from [main/docs/guide/source-access-lists.md](https://github.com/ze-software/ze/blob/main/docs/guide/source-access-lists.md).
