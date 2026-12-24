> **Pre-Alpha.** This page describes behavior that may change.

Ze is on both sides of DNS. It **asks**, through a built-in caching resolver every component shares, and it **answers**, through two authoritative plugins that sit on one server harness and through a caching LAN resolver for the hosts behind it. The sides share no configuration and no cache.

| Side | Surface | Config root |
|---|---|---|
| Ze asking | Built-in stub resolver with an LRU cache, plus the `\| resolve` and `\| origin` pipes | `system { name-server ... }`, `system { dns-source { ... } }`, `system { dns { ... } }` |
| Ze answering, authoritative | [AS112](as112) node, and GeoDNS per-source-IP answers | `service { as112 { ... } }`, `service { geodns { ... } }` |
| Ze answering, recursive | [LAN DNS resolver](#lan-dns-resolver) for LAN hosts and subscribers | `service { dns-resolver { ... } }` |

## Authoritative answer shape

Both authoritative plugins hand their reply to one harness, which owns the answer shape, the opcode check, the transport size bound, and the single write to the wire. No answer path can change any of it.

| Property | Value | Source |
|---|---|---|
| Recursion available | never set | Ze is authoritative-only |
| Authoritative (AA) | set, except on a Refused reply | RFC 1035 Section 4.1.1 |
| Reserved Z field | zero | RFC 1035 Section 4.1.1 |
| Authenticated data (AD) | zero | RFC 4035 Section 3.1.6: Ze verifies nothing |
| Name compression | off, except on a datagram reply the harness has to shorten | |

A query whose opcode is not a standard query (inverse query, server status request, notify, update) draws **Not Implemented** before any zone lookup runs, so an opcode Ze does not serve costs one header. RFC 1035 Section 6.4 requires that answer of every name server that does not support inverse queries. Ze serves standard queries only, so every other opcode draws the same reply. Without the check they fall through to the answer path, where a name inside a served zone draws a normal answer and a name outside one draws NXDOMAIN, and both claim Ze acted on a request it never implemented.

A reply on a datagram transport is bounded and gets TC when it is shortened. The bound is 512 octets (RFC 1035 Section 2.3.4) or the larger reassembly buffer the requestor advertised in an OPT record (RFC 6891 Section 6.2.3). An advertisement below 512 does not lower the bound, so a requestor cannot shrink a reply below what Section 2.3.4 already allows. A reply on TCP, DoT or DoH is written whole and never carries TC: RFC 1035 Section 4.2.1 bounds UDP only, and Section 4.2.2 puts no length ceiling on a stream.

A query that panics mid-answer is recovered by the harness, logged, and dropped with no reply written. One bad query cannot crash the listener.

A reply the transport refuses to write increments `ze_dns_reply_write_failure_total{transport}` and logs one line at Debug. Both plugins share the counter. Debug is the level because the failure is the transport refusing one reply with nothing to retry: a host that stopped reading would otherwise put a line in the log for every query it sends. The counter is what an operator alerts on instead.

## Answer policy

Both plugins pick from three answers, and the same rule decides which.

| Query | RCODE | Authority section |
|---|---|---|
| Name under no zone this node serves | 5 Refused (RFC 1035 Section 4.1.1), AA clear | empty |
| Name inside a served zone that the zone does not own | 3 Name Error | zone SOA |
| Name the zone owns, asked for a type it holds no record of | 0 No Error, empty Answer | zone SOA |

The two negative answers carry the zone SOA because RFC 2308 Section 3 requires it of an authoritative server "when reporting an NXDOMAIN or indicating that no data of the requested type exists", so a resolver can cache the answer.

**Existence is a property of the zone, never of the client.** GeoDNS chooses a host set by client source prefix, so a host configured in one set and not another has data for one client and none for another. Both get No Error with an empty Answer, not a name error. The name set is built once per config generation from every configured host plus every interior node above one: a config holding only `a.b.example.com.` gives `b.example.com.` existence too, as the node the leaf hangs from (RFC 1035 Section 3.1).

Zone matching runs over DNS labels, never over characters. The name `evilexample.com.` ends with every character of the zone `example.com.` while its label sequence does not nest inside it, so it is refused rather than answered.

## GeoDNS

`service { geodns { ... } }` serves small zones whose answer depends on where the client is. A `source` list maps a client prefix to a named `host-set`, longest prefix wins, and `0.0.0.0/0` or `::/0` is the catch-all.

```text
service {
    geodns {
        enabled true
        listener v4 {
            ip 127.0.0.1
            port 5300
        }
        listener v6 {
            ip ::1
            port 5300
        }
        default-ttl 300
        client-ip-source edns0-then-packet
        zone geodns.example.
        nameserver 82.219.4.22
        soa {
            contact hostmaster
            serial-mode auto-epoch
        }
        host-set internal {
            host proxy.geodns.example. {
                address 10.0.0.1
            }
        }
        host-set external {
            host proxy.geodns.example. {
                address 10.0.0.2
            }
        }
        source 82.219.0.0/16 {
            host-set internal
        }
        source 0.0.0.0/0 {
            host-set external
        }
    }
}
```

| Leaf | Default | Notes |
|---|---|---|
| `enabled` | false | Enable the GeoDNS server. |
| `listener <name>` | 127.0.0.1:5300 and ::1:5300 | UDP and TCP endpoint. Repeat with one entry per family for a dual-stack pair. Port conflicts across services are caught at config time. |
| `zone` | (empty) | Zones served, as FQDNs. A query name must be one of these or a name inside one, compared label by label. |
| `nameserver` | (empty) | Nameserver IPv4 addresses. `ns1..nsN.<zone>` A glue is synthesized, up to 9. |
| `client-ip-source` | `edns0-then-packet` | `edns0` uses only the RFC 7871 client-subnet option and answers nothing without it, `packet` uses the UDP/TCP source IP, `edns0-then-packet` prefers the option and falls back. |
| `default-ttl` | 300 | Record TTL when a host omits its own, 1 to 2147483647 (RFC 2181 Section 8). Zero is not allowed. |
| `soa` | | Synthesized SOA. `serial-mode` is `auto-epoch` (default), `auto-datetime` (YYYYMMDDnn, RFC 1912) or `fixed`. `contact` defaults to `hostmaster`, and `mname` to `ns1.<first-zone>`. GeoDNS serves no AXFR. |
| `host-set <name>` | | Reusable set of host records, each with addresses or SRV fields. |
| `source <prefix>` | | Maps a client prefix, one address, or a `@group` from `policy address-group` to a host set. |
| `allow-from` / `deny-from` | (absent) | Clients answered or refused, judged on the packet source. A refused client gets REFUSED. See [Source access lists](source-access-lists). |
| `tls` / `doh` | off | DNS-over-TLS (RFC 7858) and DNS-over-HTTPS (RFC 8484) listeners, same answer policy as cleartext. |

`show geodns` reports enabled state, bind addresses and port, client-IP source mode, zones, nameserver / host-set / source counts, and the current SOA serial.

The configured TTL reaches the wire as configured. It is **not** floored against the zone SOA MINIMUM: RFC 1035 Section 3.3.13 asked for that floor and RFC 2308 Section 4 withdraws it, calling it deprecated and never used in practice.

## LAN DNS resolver

The `dnsresolver` plugin is a caching recursive resolver for the hosts behind Ze. It answers queries from the prefixes you allow, on the addresses you name, and resolves by forwarding to upstream resolvers. Hosts learn its address from DHCPv4 option 6, the RA RDNSS option or IPCP. It is not the resolver Ze uses for its own lookups; the two share no configuration and no cache.

```text
service {
    dns-resolver {
        enabled true
        listener lan {
            ip 192.168.1.1
        }
        listener loopback {
            ip 127.0.0.1
        }
        allow-from [ 192.168.1.0/24 127.0.0.0/8 ]
        forward {
            server 192.0.2.53
            server 198.51.100.53 {
                port 53
            }
        }
    }
}
```

Each listener binds UDP and TCP. The address need not be up yet: on Linux the resolver binds it before the host holds it, so a listener on an L2TP or PPPoE pool gateway is ready before the first subscriber connects.

| Leaf | Default | Notes |
|---|---|---|
| `enabled` | false | `true` needs a `listener`, an `allow-from` prefix, and a `forward server` or a `forward dns-source` that can take learned servers. |
| `listener <name> ip` / `port` | port 53 | A LAN or loopback address. A wildcard (`0.0.0.0`, `::`, `::ffff:0:0`) is refused: it would answer on the WAN side too. |
| `allow-from` | (none) | Clients answered: hosts, prefixes, or a `@group` from `policy address-group`. Any other source gets REFUSED, so Ze is never an open resolver. |
| `deny-from` | (none) | Clients refused inside what `allow-from` admits. The longest prefix across both lists wins, and a tie denies. See [Source access lists](source-access-lists). |
| `mode` | `forward` | The only mode. Recursion from the root is not implemented. |
| `forward server <ip>` / `port` | port 53 | Up to 8 upstreams, tried in the order written. |
| `forward dns-source` | `source [ configured received ]` | `configured` is `forward server`, `received` is every resolver Ze learned by DHCPv4, DHCPv6, IPCP or RA. `mode` (`first-usable` or `merge`) and `received-interface` work as for the router. `self` and `radius` are refused. With no `forward server` written, the resolver passes through the learned WAN resolvers. |
| `cache size` | 100000 | Entries in the answer cache and in the negative cache. 0 disables caching. |
| `cache max-ttl` / `max-negative-ttl` | 86400 / 3600 | Longest time a positive or negative answer stays cached. |
| `timeout` | 10 | Seconds one resolution may take, every upstream included, 1 to 60. SERVFAIL after. |
| `limit outstanding` | 2048 | Resolutions in progress at once; a query past it is dropped. |
| `limit per-client-rate` | 0 | Queries per second answered per source address; over it, one in ten is answered. 0 is no limit. |

A query from a source the access lists refuse gets REFUSED, a query with RD clear gets REFUSED (cached name included), more or fewer than one question gets FORMERR. More than one OPT RR (FORMERR), an EDNS version other than 0 (BADVERS) and an opcode other than QUERY (Not Implemented) are checked before `allow-from`, and that reply is never larger than the query. Every reply the resolver builds has RA set, AA and AD clear, and copies CD. An upstream that times out, fails, or answers with an RCODE other than NOERROR or NXDOMAIN is passed over for the next; a truncated upstream reply is retried over TCP; a reply that does not match the query is ignored. DNSSEC validation and DNS over TLS or HTTPS are not implemented.

A reload that changes only `allow-from`, `deny-from`, their address groups, `forward`, `cache`, `timeout` or `limit` keeps the listeners bound and the cache warm.

```text
show dns resolver                 # config in force, listener state, cache and counters
clear dns resolver cache all      # empty the answer and the negative cache
```

`ze doctor` reports `doctor-dns-resolver-port-unavailable` (a port below 1024 without `CAP_NET_BIND_SERVICE`) and `doctor-dns-resolver-upstream-unreachable` (no `forward server` answered a probe). The `ze_dns_resolver_*` metrics count queries, refusals, cache hits, upstream exchanges, and `ze_dns_resolver_listener_up` per listener.

## Built-in resolver

The resolver serves every Ze component that needs a name looked up. It is built on `github.com/miekg/dns` and caches with an O(1) LRU.

```text
system {
    name-server [8.8.8.8 1.1.1.1]
    dns {
        timeout 5
        cache-size 10000
        cache-ttl 86400
    }
}
```

| Option | Default | Notes |
|---|---|---|
| `name-server` | (none) | Static upstream servers, the `configured` source. Under the default list, when set, they are the router's servers: the internal resolver asks them in order. Ze ships no public resolver as a default: with no server configured or learned, a query fails with `no DNS server configured`. |
| `resolv-conf-path` | (empty) | A `resolv.conf` file Ze writes the servers to for other programs on the host, `/etc/resolv.conf` for example. Empty writes none. Not available on the appliance. A value must be an absolute path in clean form (no `..`, no repeated `/`); validate and commit refuse it otherwise. |
| `timeout` | 5 | Query timeout in seconds for each server asked, 1 to 60. |
| `cache-size` | 10000 | Maximum cached entries. 0 disables caching. |
| `cache-ttl` | 86400 | Maximum cache TTL in seconds. 0 uses the response TTL only. |
| `dnssec-validation` | `off` | `permissive` and `strict` set the EDNS0 DO bit and rely on a validating upstream (CD=0) to answer SERVFAIL on a broken chain. `strict` rejects such an answer as an error, `permissive` logs it and returns the empty result. Unsigned and insecure zones are always accepted (RFC 4035 stub model). |

### Where the router's servers come from

Ze keeps the static `name-server` list and, beside it, one learned record per source: one per DHCPv4 or DHCPv6 client (per interface and unit), one per PPPoE client session (IPCP, RFC 1877), and one per unit that accepts Router Advertisements (RDNSS, RFC 8106, only where `ipv6 accept-ra` is above 0). Each record lasts as long as its lease, binding or RDNSS Lifetime, and Ze withdraws it the moment that ends. Ze itself never reads `/etc/resolv.conf`, and `ze resolve dns` on the host asks only the server its `--server` option names.

`system { dns-source { ... } }` picks the router's servers from two classes: `configured` (the `name-server` list) and `received` (every learned record: DHCPv4, then DHCPv6, then PPPoE, then RA). With nothing written the default is `source [ configured received ]` with `mode first-usable`: static servers when there are any (a learned server never overrides them, RFC 3646 Section 6), learned ones otherwise.

| `mode` | The router's servers |
|---|---|
| `first-usable` | the first class that holds a usable server, alone; a later class is a backup |
| `merge` | every class in list order, a repeated server dropped; the internal resolver tries the next server when one does not answer or returns a server failure |

```text
system {
    name-server [ 198.51.100.53 ]
    dns-source {
        source [ received configured ]
        mode merge
    }
}
```

`received-interface [ eth1 ]` narrows `received` to the named interfaces, in that order. A unit with a `vlan-id` learns on its VLAN, so name it `eth1.100`. Validate, commit, boot and reload refuse two sources with no `mode`, `received-interface` without `received`, `source self`, `source radius`, a `dns-source` with no `source`, and one class named twice. When every source is withdrawn, queries fail closed, and a `resolv.conf` Ze wrote keeps the ze header with no `nameserver` line.

The same `dns-source` shape feeds the [LAN resolver](#lan-dns-resolver)'s upstreams, the [DHCP server](dhcp-server)'s option 6 and the router advertisement RDNSS option. `show system dns` reports every learned record and every consumer's selection, the router's under `system`. `show doctor` warns on a list that selected no server (`doctor-dns-source-empty`), a `received-interface` that holds no learned record (`doctor-dns-source-interface-silent`), and a `self` server no `dns-resolver` listener answers on (`doctor-dns-source-self-unserved`). Metrics: `ze_dns_source_records{origin}` and `ze_dns_source_selection_changes_total{consumer}`.

A reload that changes `name-server` or `dns-source` re-runs the selection at once. The `dns` settings (`timeout`, `cache-size`, `cache-ttl`) apply at startup, so changing them needs a process restart.

### Cache

```text
show dns cache list | statistics
show dns cache list
show dns cache record | limit name example.com

clear dns cache all
clear dns cache stats
clear dns cache record example.com
clear dns cache record example.com type AAAA
```

Bare `clear dns cache` is refused: type `all` to flush the entries and reset the counters.

Two pipes enrich the JSON output of any command with a DNS lookup per IP address value: `| resolve` adds a `<key>-name` PTR hostname (500ms per lookup), and `| origin` adds `<key>-asn`, `<key>-as-name` and `<key>-prefix` from Team Cymru (2s).

## RIR delegation table

Ze knows which Regional Internet Registry holds each AS number, from a delegation table the binary ships as embedded data, so the lookup needs no network.

```text
show resolve rir 15169          # registry, whois host, and the covering range
update resolve rir              # refresh the table from the five registries
ze resolve rir 15169            # the same lookup on the host, no daemon
```

`show resolve rir` returns `asn`, `registry`, `whois`, `range-start` and `range-end`. An AS number in no delegated range and a table that cannot be read are two different errors, never one answer. `update resolve rir` stores a fresh table under `meta/rir/delegation`, and the lookup prefers that copy while it is newer than the shipped one. The refresh is all or nothing: if one registry does not answer, the previous table stays and the error names the file that failed.

A router behind a mirror, a filtered network or an air gap names where each registry's file is read from, one block per registry. A registry with no block is read from the file it publishes, so mirroring the one registry a network blocks takes one block.

```text
system {
    rir {
        delegation-source ripencc {
            url https://mirror.example.net/ripencc/delegated-ripencc-extended-latest;
        }
        delegation-source arin {
            file delegated-arin-extended-latest;   # in <config-dir>/rir-import/
            verify-md5 false;
        }
    }
}
```

The registry is one of `ripencc`, `arin`, `apnic`, `afrinic` or `lacnic`. The URL is HTTPS, or plain HTTP only when its host is the router itself; the commit refuses anything else. An entry takes `url` or `file`, not both. `verify-md5` (default `true`) checks the companion `.md5` file: set it to `false` only for a trusted copy that has none. `file` and `verify-md5` come with the `address-group` plugin. The sources are read when the command runs, so a change applies to the next `update resolve rir` without a restart.

## See also

- [AS112](as112) for the anycast sink node and its BGP origination.
- [CLI](cli) for the pipe operators the resolver feeds.
- [Plugins](plugins) for `as112`, `geodns` and `dnsresolver` in the plugin catalogue.
- [DHCP server](dhcp-server) for handing the resolver's address to LAN hosts.

> Adapted from [main/docs/features/dns-resolver.md](https://github.com/ze-software/ze/blob/main/docs/features/dns-resolver.md), [main/docs/guide/dns-resolver.md](https://github.com/ze-software/ze/blob/main/docs/guide/dns-resolver.md) and [main/docs/architecture/dns/](https://github.com/ze-software/ze/tree/main/docs/architecture/dns).
