> **Pre-Alpha.** This page describes behavior that may change.

Ze supports static routes with ECMP, weighted load balancing, BFD-tracked failover, blackhole, and reject. A route in the main table is ranked against every other protocol offering the same prefix, and the winner is programmed by the FIB plugin. A route in a named table is programmed directly into the active data plane (`kernel` or `vpp`), because a named table has one writer and nothing to rank.

## Configuration

Main-table routes live under `static { table default { ... } }`, which is the kernel main routing table. Routes for any other table live with that table, under `routing { table <name> { static { ... } } }` (see [Routing tables](#routing-tables)).

```text
static {
    table default {
        route 0.0.0.0/0 {
            next { hop 10.0.0.1 { } }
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
            next {
                hop 192.168.1.1 { }
                hop 192.168.1.2 { }
                hop 192.168.1.3 { }
            }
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
            next {
                hop 10.0.0.1 { weight 3; }
                hop 10.0.0.2 { weight 1; }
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
        desired-min-tx 100000;     # microseconds
        required-min-rx 100000;
    }
}

static {
    table default {
        route 0.0.0.0/0 {
            next {
                hop 10.0.0.1 {
                    weight 3;
                    bfd-profile wan-fast;
                }
                hop 10.0.0.2 {
                    weight 1;
                    bfd-profile wan-fast;
                }
            }
        }
    }
}
```

If all BFD-tracked next-hops go down, the route is withdrawn entirely.

The session to a next-hop is single-hop. The daemon at startup, a commit, a SIGHUP reload and `ze config validate` each refuse:

- a `bfd-profile` while the `bfd` section is absent or sets `enabled false`, so BFD cannot be removed from under a monitored route (remove the `bfd-profile` lines first);
- a `bfd-profile` that names no profile under `bfd { profile ... }` (the error names the profiles that exist, and the editor completes those names);
- a profile that sets `passive`, because RFC 5881 Section 3 requires both ends of a single-hop session to be Active. This error names the route and the next-hop.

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
            next { hop 2001:db8::1 { } }
        }
        route 2001:db8:1::/48 {
            next {
                hop fe80::1 { interface eth0; }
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
            next { interface pppoe0 { } }
        }
    }
}
```

Interface-only next-hops take a `weight` for ECMP, and can be mixed with gateway next-hops in the same group:

```text
static {
    table default {
        route 0.0.0.0/0 {
            next {
                hop 10.0.0.1 { weight 3; }
                interface pppoe0 { weight 1; }
            }
        }
    }
}
```

BFD profiles are not supported on interface-only next-hops (there is no peer address to probe).

**PPPoE next-hops follow the session.** When the interface is a `pppoe-client` the configuration declares, the route waits for the session rather than failing. It is committed while the session is down (at boot, before the access concentrator answers, or in the same commit that adds the client), and `show rib static` lists it with the next-hop inactive and not skipped. Once the session's device is up, the route is installed through it; when the session drops it is removed, and when it comes back it is installed again, with no reload. This holds in the main table and in a named table. In a mixed group like the one above, the route goes through `10.0.0.1` alone while the session is down and through both once it is up: it is never withdrawn while one member is active.

An interface the configuration does not declare is resolved at commit: if no such device exists, the route is skipped with its reason and retried on the next commit.

### Routing tables

Named tables are for policy-based routing. Declare each one under `routing { table <name> { ... } }`, with its kernel table ID and its own `static` block. `static` at the top level accepts `table default` only: the former `routing-table { }` block and a named table under `static` are refused.

`static filter import` and `rib filter import` apply only to main-table routes. A named-table route bypasses the Loc-RIB and goes straight to its configured backend, so neither import chain filters it. Use a main-table route when it must take part in Loc-RIB policy or compete with another protocol.

```text
static {
    table default {
        route 0.0.0.0/0 {
            next { hop 10.0.0.1 { } }
        }
    }
}

routing {
    table custom {
        id 100;
        static {
            route 192.168.0.0/16 {
                next { hop 10.0.1.1 { } }
            }
        }
    }
}
```

| Path | Type | Description |
|---|---|---|
| `routing/table/<name>/id` | uint32 | Kernel table ID: 1-252, 256-999, or 4000 and above. IDs 0, 253-255 and 1000-3999 are reserved. |

Non-default table routes skip BGP redistribution (they are for policy routing only, not for advertisement).

A `routing { rule <name> { ... } }` entry sends marked packets to a named table. `priority` (1 to 32765), `family`, `mark` and `table` are mandatory; `mark-mask` and `input-interface` narrow the match. Rules work on the kernel data plane only:

```text
routing {
    rule marked-web {
        priority 100;
        family ipv4;
        mark 0x1;
        table custom;
    }
}
```

A route in a named table can also use the action `local { interface lo; }`, which delivers the matching packets to a program on the router itself, as a transparent proxy needs. It works on the kernel data plane only and is never redistributed. To steer traffic by its addresses, ports or protocol, use [Policy Routing](policy-routing).

### Route attributes

```text
static {
    table default {
        route 172.16.0.0/12 {
            description "internal networks";
            metric 100;
            tag 42;
            next { hop 10.0.0.1 { } }
        }
    }
}
```

- `description`: operator note (not programmed to kernel).
- `metric`: kernel route priority (lower is preferred).
- `tag`: not programmed to the kernel (Linux has no route tag). It is matched by route policy, in three places:
  - **Redistribution.** A `redistribute { destination <proto> { import static { filters [ T ]; final accept; } } }` rule imports only the routes carrying `N` when `T` is a policy statement that accepts them and denies the rest: `policy { statement T { rule tagged { when { tag [ N ]; } action accept; } default deny; } }`.
  - **OSPF.** A tagged route reaching OSPF writes its tag into the External Route Tag of the AS-external LSA (RFC 2328 Appendix A.4.5), unless a statement rule on the `ospf filter export` chain sets another tag with `set { tag ...; }`.
  - **Loc-RIB.** The tag rides on the path the route installs in the Loc-RIB, so a `static filter import` or `rib filter import` chain can match it: a rule with `when { tag [ 4242 ]; }` and `action deny;` hides every static route tagged 4242 and leaves the others selected. See [Policies](policies).

  A route with no `tag` leaf carries no tag, so it never meets a `tag` condition; `tag 0` is a real tag.

## CLI

```
ze> show rib static
ze> show rib static | limit table custom
ze> show rib static | skipped
```

`show rib static` lists every configured static route, the routes of named tables and the skipped ones included. Each row carries the columns every `show rib` row has, and the static fields (`weight`, `bfd-profile`, `active`, `tag`, `description`, `table-id`, `skip-reason`) under `attributes`. A bare `show rib` leaves out the named-table and the skipped routes, and `show rib | best` gives the winner per prefix. There is no `show static` command.

## Route programming

A main-table route is programmed by the FIB plugin with `RTPROT_ZE` (protocol 250). A named-table route is programmed by the static plugin itself with protocol 251. On config reload, the plugin computes the diff between old and new routes and applies only the changes.

A pending change is scoped to the transaction that produced it. If another plugin fails verification and the coordinator aborts the reload, a deletion the static plugin had staged does not carry over: the next reload that touches only `interface { }`, and not `static { }`, applies nothing and does not withdraw routes the running configuration still declares.

Kernel ECMP uses `RTA_MULTIPATH` with per-next-hop weight mapped from the `weight` field (kernel weight = weight - 1). The kernel carries the share in one octet, so a `weight` above 255 is capped at 255.

**A main-table route needs a FIB plugin, and Ze loads one for you.** With no `fib { ... }` block, Ze loads the writer for the data plane `interface { backend }` selects: `fib-kernel` for `kernel` (the default) and `fib-vpp` for `vpp`. A `fib { kernel { } }`, `fib { vpp { } }`, or `fib { dummy { } }` block you write always wins, but it must agree with the data plane: `fib vpp` alone with the `kernel` backend, or `fib kernel` alone with the `vpp` backend, is refused, and `ze doctor` reports it as `doctor-dataplane-mismatch`. VPP works, but it is not supported in the first release.

A configuration whose static routes are all in named tables needs no FIB plugin. Named-table static routes program the active data plane selected by `interface backend` (`kernel` or `vpp`) directly and never fall back to the kernel when `vpp` is selected. Because named-table static routes bypass `sysrib`, they also stay outside the scope of `fib dummy` and continue programming the active data plane when `fib dummy` is configured (see [fib-dummy](fib-dummy) and [Features by Data Plane](dataplane-features)).

When the config selects a data plane no plugin programs, or one this build was compiled without, Ze refuses to start or reload it, and `ze doctor` reports `doctor-plugin-no-dataplane-writer` at error severity beforehand, in the same words and with the same fix. The same check covers every route producer that needs a writer (static, `bgp-epe`). An explicit `fib { ... }` block is never reported: its plugin is the writer.

### Administrative distance

`rib { distance { static N } }` decides which route the kernel forwards on when a static route and a dynamic protocol offer the same prefix. Lower wins; the default 10 beats eBGP (20) and every IGP. At `static 250` an eBGP route at 20 takes the prefix. The RIB looks the number up each time it ranks, so a commit or reload that changes only the distance re-ranks the routes already installed, and the kernel moves to the new winner. The number applies only to main-table routes: a named-table route has nothing to be ranked against. `show rib | best` reports the winner per prefix.

One route can carry its own distance, which wins over `static N` for that route alone, and a reload that changes `rib { distance { static } }` leaves it at its own number:

```text
static {
    table default {
        route 10.0.0.0/8 {
            distance 3;
            next { hop 192.0.2.1 { } }
        }
    }
}
```

### One bad route does not take down the section

A route the backend cannot program, typically because its next-hop does not resolve, is isolated rather than fatal. Everything else in `static { }` is applied, the failed route is recorded and logged at WARN, and configuration proceeds. The skipped route stays out of the diff baseline, so it is retried on the next apply and picked up as soon as its next-hop appears.

When the skipped route was replacing an existing one, the old route is withdrawn rather than left behind, both from the FIB and from redistribution. Leaving the stale entry programmed would blackhole traffic against a route the operator has already replaced.

The isolation is visible, not silent. `show rib static | skipped` lists the skipped routes, each with its `skip-reason`, and `ze doctor` reports them under `doctor-static-route-skipped`.

```bash
ze cli -c "show rib static | skipped"   # the routes held back, with skip-reason
ze doctor                               # doctor-static-route-skipped when any are held back
ze show diagnostic doctor-static-route-skipped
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

Every route in the default table is redistributed, `blackhole` and `reject` routes included, as FRR and BIRD do. A discard route is the usual way to originate an aggregate: install `blackhole { }` for the covering prefix and import it into BGP or OSPF, and the more specific routes keep forwarding.

## See also

- [FIB](fib) for how routes reach the forwarding table.
- [fib-dummy](fib-dummy) for main-table versus named-table scope under `fib dummy`.
- [Features by Data Plane](dataplane-features) for `kernel` versus `vpp` forwarding rules.
- [BFD](bfd) for the BFD profiles referenced in failover config.
- [Policy Routing](policy-routing) for L3/L4-based traffic steering.

> Adapted from [main/docs/guide/static-routes.md](https://github.com/ze-software/ze/blob/main/docs/guide/static-routes.md).
