> **Pre-Alpha.** This page describes behavior that may change. Experimental.

Experimental P4 dataplane backend. Installs routes into a P4 target instead of the Linux kernel.

## Category

Infrastructure.

## Configuration

```text
plugin {
    external fibp4 { run "ze plugin fibp4"; encoder json; }
}
```

## Behaviour

`fibp4` is an alternative FIB programming backend to `fibkernel`. It consumes the same `sysrib` selection events but writes to a P4 target rather than the Linux kernel forwarding table. The target-specific details (which P4 target, which compiled pipeline, which tables) are configured outside Ze today.

The plugin exists as a proof of concept. It is not production-ready and the API is expected to change.

**Do not deploy this in production.** Use `fibkernel` for any real deployment.

## Interactions

- Consumes `sysrib` selection events (same interface as `fibkernel`).
- Alternative to `fibkernel`. Loading both at the same time is not supported.

## Source

`main/internal/plugins/fibp4/`
