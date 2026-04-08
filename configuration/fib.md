> **Pre-Alpha.** This page describes behavior that may change.

The FIB pipeline in Ze takes BGP best-path output and programs the Linux kernel forwarding table. The pipeline is three plugins in a line: `bgp-rib` does per-protocol best-path tracking, `sysrib` does cross-protocol admin-distance selection, and `fibkernel` programs the kernel via netlink with the `RTPROT_ZE=250` protocol identifier.

This page covers the operational and configuration side. The deep architecture lives in [route-selection](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/architecture/route-selection.md) in the main repo.

## The three plugins

**`bgp-rib`.** The BGP RIB plugin runs best-path selection per prefix per family. When the best-path changes, it publishes a change event that the downstream plugins consume. This is also the plugin responsible for the BGP half of Graceful Restart: holding stale routes during a session restart, clearing them when EOR arrives.

**`sysrib`.** The system RIB is a cross-protocol selector. For a given prefix, it receives best-path changes from every source (BGP today, OSPF or IS-IS later) and picks the winner by admin distance. BGP's admin distance is 20 for eBGP and 200 for iBGP, the values every other routing daemon uses.

**`fibkernel`.** The kernel programmer. It consumes sysrib selections and installs, updates, or withdraws routes in the kernel forwarding table via netlink. Routes are tagged with protocol `RTPROT_ZE=250` so Ze's routes are distinguishable from static routes, DHCP routes, and other daemons' routes.

## A minimal FIB setup

```text
plugin {
    external rib {
        run "ze plugin bgp-rib";
        encoder json;
    }
    external sysrib {
        run "ze plugin sysrib";
        encoder json;
    }
    external fibkernel {
        run "ze plugin fibkernel";
        encoder json;
    }
}

bgp {
    peer upstream {
        remote { ip 10.0.0.1; as 65001; }
        family { ipv4/unicast { prefix { maximum 1000000; } } }
        process rib { receive [ update state ]; send [ update ] }
    }
}
```

`bgp-rib` is the only plugin you bind to peers. `sysrib` and `fibkernel` consume events from the bus rather than from peers directly, so they do not appear in the `process` bindings.

## Best-path selection

Ze's best-path implementation follows RFC 4271 section 9.1.2 step by step. The order, and the specific comparisons:

| Step | Comparison | Source |
|---|---|---|
| 1 | Stale deprioritised | GR/LLGR stale level, threshold 2 (RFC 9494). |
| 2 | Highest LOCAL_PREF wins. | Default 100 if absent. |
| 3 | Shortest AS_PATH wins. | AS_SET counts as 1. |
| 4 | Lowest ORIGIN wins. | IGP (0), EGP (1), INCOMPLETE (2). |
| 5 | Lowest MED wins. | Same neighbour AS only. |
| 6 | eBGP over iBGP. | eBGP = peer ASN different from local ASN. |
| 7 | Lowest IGP cost to next-hop. | Not implemented (requires IGP integration). |
| 8 | Lowest router-id or ORIGINATOR_ID wins. | Numeric IP comparison (RFC 4271 / 4456). |
| 9 | Lowest peer address wins. | Final tiebreaker, numeric IP. |

Step 7 (IGP cost) is not implemented. Step 1 (GR/LLGR stale deprioritisation) runs before the rest so stale routes always lose to fresh routes, except when every candidate is stale.

A route that loses at step N gets tagged with the reason (`lost-local-pref`, `lost-as-path-length`, ...) so the operator can see why the route was not selected. `ze show rib routes` exposes the tag.

## ECMP

Ze has partial ECMP support. When multiple best paths with equal cost reach the sysrib, the FIB can install them as a multi-path entry. Full ECMP (load balancing, hash policy tuning, per-flow vs per-packet) is not implemented.

## The `fibkernel` plugin

`fibkernel` is a Linux-only netlink backend that installs, updates, and withdraws routes in the kernel forwarding table. A few operational notes worth knowing:

- Routes are tagged with `RTPROT_ZE=250`. You can see them with `ip route show proto 250`.
- Stale-mark-sweep on startup: `fibkernel` marks every pre-existing `RTPROT_ZE` route as stale when it starts, then sweeps any routes that were not re-programmed within a timeout. This is the crash recovery path: if Ze dies and restarts, the kernel routes that Ze owned and that BGP has not re-computed are cleared.
- External change monitoring: `fibkernel` subscribes to netlink multicast and detects when an external process (another daemon, a human with `ip route`) modifies a Ze-owned route. Depending on the policy, it either re-asserts its own view or logs the external change.

## The `fibp4` plugin (experimental)

`fibp4` is an experimental P4 dataplane backend. It consumes the same sysrib output as `fibkernel` but programs a P4 target instead of the Linux kernel. Experimental means you should not deploy it today.

## CLI and verification

```bash
ze cli -c "rib status"              # bgp-rib state and counters
ze cli -c "rib routes received"     # per-peer Adj-RIB-In
ze cli -c "rib routes sent"         # per-peer Adj-RIB-Out
```

For the kernel side:

```bash
ip route show proto 250             # Routes installed by fibkernel
```

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| Routes in `rib status` but not in the kernel | `fibkernel` not loaded, or not receiving the events. | Check the plugin is in the `plugin { external fibkernel }` block and `ze --plugins` lists it. |
| Routes in the kernel that should not be there | Another daemon is writing to `RTPROT_ZE`. | Check the output of `ip route show proto 250` and correlate with peer state. |
| Route selection unexpected | An earlier best-path step eliminated the route. | `ze show rib routes` to see the per-route reason tag. |

## See also

- [BGP peers](bgp/peers.md) for the peer-level configuration.
- [Plugins](../plugins/index.md) for the `bgp-rib`, `sysrib`, `fibkernel`, `fibp4` reference.
- [In-tree route selection](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/architecture/route-selection.md) for the full best-path detail.

> Adapted from [main/docs/architecture/route-selection.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/architecture/route-selection.md).
