> **Pre-Alpha.** This page describes behavior that may change.

Ze supports static routes with ECMP, weighted load balancing, BFD-tracked failover, blackhole, and reject. A route in the main table is ranked against every other protocol offering the same prefix, and the winner is programmed by the FIB plugin. A route in a named table is programmed directly, through netlink or VPP, because a named table has one writer and nothing to rank.

## Configuration

Routes live under named tables. The `default` table maps to the kernel main routing table.

```text
static {
    table default {
        route 0.0.0.0/0 {
            next-hop 10.0.0.1 { }
        }
    }
}
```

### Multiple next-hops (ECMP)

All next-hops are installed simultaneously as a multipath route:

```text
static {
    table default {
        route 10.0.0.0/8 {
            next-hop 192.168.1.1 { }
            next-hop 192.168.1.2 { }
            next-hop 192.168.1.3 { }
        }
    }
}
```

### Weighted ECMP

The `weight` field controls traffic distribution. Higher weight means more traffic. Default is 1 (equal distribution).

```text
static {
    table default {
        route 0.0.0.0/0 {
            next-hop 10.0.0.1 {
                weight 3;
            }
            next-hop 10.0.0.2 {
                weight 1;
            }
        }
    }
}
```

This sends 75% of traffic via 10.0.0.1 and 25% via 10.0.0.2.

### BFD failover

Reference a BFD profile on each next-hop. When the BFD session goes down, that next-hop is removed from the ECMP group and the route is reprogrammed with the remaining active next-hops. When the session recovers, the next-hop is re-added.

```text
bfd {
    profile wan-fast {
        detect-multiplier 3;
        desired-min-tx-us 100000;
        required-min-rx-us 100000;
    }
}

static {
    table default {
        route 0.0.0.0/0 {
            next-hop 10.0.0.1 {
                weight 3;
                bfd-profile wan-fast;
            }
            next-hop 10.0.0.2 {
                weight 1;
                bfd-profile wan-fast;
            }
        }
    }
}
```

If all BFD-tracked next-hops go down, the route is withdrawn entirely.

The session to a next-hop is single-hop. The daemon at startup, a commit, a SIGHUP reload and `ze config validate` each refuse a `bfd-profile` that names no profile under `bfd { profile ... }`, or whose profile sets `passive` (RFC 5881 Section 3 requires both ends of a single-hop session to be Active). The error names the route and the next-hop.

### Blackhole and reject

Blackhole silently discards matching packets. Reject discards and sends an ICMP unreachable reply.

```text
static {
    table default {
        route 192.0.2.0/24 {
            blackhole { }
        }
        route 198.51.100.0/24 {
            reject { }
        }
    }
}
```

### IPv6

IPv6 routes work the same way. For link-local next-hops, specify the outgoing interface:

```text
static {
    table default {
        route 2001:db8::/32 {
            next-hop 2001:db8::1 { }
        }
        route 2001:db8:1::/48 {
            next-hop fe80::1 {
                interface eth0;
            }
        }
    }
}
```

### Interface-only next-hops

For point-to-point links (PPPoE, GRE) where no gateway address is available, specify only the outgoing interface:

```text
static {
    table default {
        route 0.0.0.0/0 {
            next-hop {
                interface pppoe0;
            }
        }
    }
}
```

Interface-only and gateway next-hops can be mixed in the same ECMP group. BFD profiles are not supported on interface-only next-hops (there is no peer address to probe).

### Routing tables

Routes are grouped under named tables for policy-based routing. The `default` table maps to the kernel main table. Non-default tables require a routing-table registry entry mapping names to kernel table IDs.

```text
routing-table {
    table custom {
        id 100;
    }
}

static {
    table default {
        route 0.0.0.0/0 {
            next-hop 10.0.0.1 { }
        }
    }
    table custom {
        route 192.168.0.0/16 {
            next-hop 10.0.1.1 { }
        }
    }
}
```

| Path | Type | Description |
|---|---|---|
| `routing-table/table/<name>/id` | uint32 | Kernel table ID. Range: 1-252, 256+. IDs 0, 253-255 are reserved. |

Non-default table routes skip BGP redistribution (they are for policy routing only, not for advertisement).

### Route attributes

```text
static {
    table default {
        route 172.16.0.0/12 {
            description "internal networks";
            metric 100;
            tag 42;
            next-hop 10.0.0.1 { }
        }
    }
}
```

- `description`: operator note (not programmed to kernel).
- `metric`: kernel route priority (lower is preferred).
- `tag`: not programmed to the kernel (Linux has no route tag). It travels into redistribution: `redistribute { destination <proto> { import static { tag N } } }` imports only routes carrying `N`, and a tagged route reaching OSPF writes its tag into the External Route Tag of the AS-external LSA (RFC 2328 Appendix A.4.5), ahead of the per-source `tag` under `ospf { redistribute { static { ... } } }`.

## CLI

```
ze> show static
```

Shows all configured static routes with their prefixes, next-hops, weights, and BFD status in JSON format.

## Route programming

A main-table route is programmed by the FIB plugin with `RTPROT_ZE` (protocol 250). A named-table route is programmed by the static plugin itself with protocol 251. On config reload, the plugin computes the diff between old and new routes and applies only the changes.

A pending change is scoped to the transaction that produced it. If another plugin fails verification and the coordinator aborts the reload, a deletion the static plugin had staged does not carry over: the next reload that touches only `interface { }`, and not `static { }`, applies nothing and does not withdraw routes the running configuration still declares.

Kernel ECMP uses `RTA_MULTIPATH` with per-next-hop weight mapped from the `weight` field (kernel weight = weight - 1). The kernel carries the share in one octet, so a `weight` above 255 is capped at 255.

**A main-table route needs a FIB plugin, and Ze loads one for you.** With no `fib { ... }` block, Ze loads the writer for the data plane `interface { backend }` selects: `fib-kernel` for `netlink` (the default) and `fib-vpp` for `vpp`. A `fib { kernel { } }` or `fib { vpp { } }` block you write always wins. A config whose static routes are all in named tables needs no FIB plugin. `ze doctor` reports `doctor-static-no-fib-writer` at error severity when the config selects a data plane no plugin programs; the routes then stop at the system RIB.

### Administrative distance

`rib { distance { static N } }` decides which route the kernel forwards on when a static route and a dynamic protocol offer the same prefix. Lower wins; the default 10 beats eBGP (20) and every IGP. At `static 250` an eBGP route at 20 takes the prefix. The value applies on the next config apply, and only to main-table routes. `show rib` reports the winner per prefix.

### One bad route does not take down the section

A route the backend cannot program, typically because its next-hop does not resolve, is isolated rather than fatal. Everything else in `static { }` is applied, the failed route is recorded and logged at WARN, and configuration proceeds. The skipped route stays out of the diff baseline, so it is retried on the next apply and picked up as soon as its next-hop appears.

When the skipped route was replacing an existing one, the old route is withdrawn rather than left behind, both from the FIB and from redistribution. Leaving the stale entry programmed would blackhole traffic against a route the operator has already replaced.

The isolation is visible, not silent. Skipped routes appear in `show static` marked `skipped` with a `skip-reason`, and `ze doctor` reports them under `doctor-static-route-skipped`.

```bash
ze cli -c "show static"        # skipped routes carry skipped + skip-reason
ze doctor --json               # doctor-static-route-skipped when any are held back
ze explain doctor-static-route-skipped
```

Running the static plugin as an external process is a related trap: interface next-hops cannot be resolved from outside the daemon process, and the plugin warns at startup when it detects that.

## Redistribute

Static routes register as protocol "static" in the redistribute framework. BGP redistribute can import static routes:

```text
redistribute {
    destination bgp {
        import static { }
    }
}
```

## See also

- [FIB](fib) for how routes reach the forwarding table.
- [BFD](bfd) for the BFD profiles referenced in failover config.
- [Policy Routing](policy-routing) for L3/L4-based traffic steering.

> Adapted from [main/docs/guide/static-routes.md](https://github.com/ze-software/ze/blob/main/docs/guide/static-routes.md).
