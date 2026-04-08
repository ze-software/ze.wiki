> **Pre-Alpha.** This page describes behavior that may change.

On-disk RIB persistence across daemon restarts. Paired with Graceful Restart for binary upgrades without dropping forwarding state.

## Category

Storage.

## Configuration

```text
plugin {
    external persist { run "ze plugin bgp-persist"; encoder json; }
    external rib     { run "ze plugin bgp-rib";     encoder json; }
}
```

`bgp-persist` is not bound to peers. It subscribes to the RIB event stream and writes snapshots to disk on its own schedule.

## Behaviour

The plugin writes periodic snapshots of the RIB to the Ze blob storage. On daemon start, if a snapshot exists and Ze is restarting rather than starting fresh (the GR marker file is present), the RIB is loaded from the snapshot before any peer session is established. Peers reconnecting with Graceful Restart see the pre-existing forwarding state and do not experience a black-hole window.

The snapshot is a serialised version of the best-path selection output, not the raw per-peer Adj-RIB-Ins. That means a persist-restore cycle preserves the routes you were actually forwarding, not the full multi-path view.

Binary upgrades that combine `bgp-persist` with `bgp-gr` work like this: `ze signal restart` writes the GR marker and tears the daemon down with GR semantics. The peers hold their side of the routes. You replace the binary. `ze start` reads the persist snapshot and the GR marker, restores the RIB from disk, and the peers reconnect into a pre-populated state.

## Interactions

- `bgp-rib` is the source of truth the plugin snapshots.
- `bgp-gr` is what makes the combination useful: without GR on the wire, peers drop their side of the routes during the restart window.
- The Ze blob storage (`database.zefs`) holds the snapshot files.

## Source

`main/internal/component/bgp/plugins/persist/`
