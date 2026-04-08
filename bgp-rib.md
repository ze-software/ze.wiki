> **Pre-Alpha.** This page describes behavior that may change.

The main BGP RIB store and best-path selection engine.

## Category

Storage.

## Configuration

Load the plugin and bind it to peers.

```text
plugin {
    external rib { run "ze plugin bgp-rib"; encoder json; }
}

bgp {
    peer upstream {
        remote { ip 10.0.0.1; as 65001; }
        process rib { receive [ update state ]; send [ update ] }
    }
}
```

`receive [ update state ]` lets the RIB see routes arriving and peer state changes. `send [ update ]` lets it send routes back out after best-path selection (when acting as a router) or forwarding (when paired with `bgp-rs`).

## Behaviour

`bgp-rib` stores routes per prefix per family and runs RFC 4271 section 9.1.2 best-path selection when multiple paths exist for a prefix. The output is a single best path per prefix that gets fed to `sysrib` for cross-protocol admin-distance selection and then to `fib-kernel` for kernel installation. The best-path order is LOCAL_PREF, AS_PATH length, ORIGIN, MED (same neighbour AS only), eBGP over iBGP, IGP cost (not implemented), lowest router-id, lowest peer address.

The plugin also handles the RIB half of Graceful Restart: holding stale routes during a peer restart, clearing them on EOR, and purging any that did not come back.

## Interactions

- `bgp-gr` depends on `bgp-rib` for the stale route handling.
- `bgp-persist` snapshots the RIB to disk.
- `bgp-adj-rib-in` feeds raw received updates into the RIB.
- `sysrib` consumes best-path change events from the RIB.

## Source

`main/internal/component/bgp/plugins/rib/`
