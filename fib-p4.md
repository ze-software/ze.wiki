> **Pre-Alpha.** This page describes behavior that may change. Experimental.

Experimental P4 dataplane backend. It holds the routes it would program into a P4 switch, and programs no switch today.

## Category

Infrastructure.

## Configuration

```text
fib {
    p4 { }
}
```

The block loads the plugin. Its leaves (`target`, `device-id`, `flush-on-stop`) are accepted, and none of them reaches a switch yet: see [FIB](fib#p4-fib-configuration-fib--p4----experimental).

## Behaviour

`fib-p4` consumes the same `sysrib` selection events as `fib-kernel`. It has no connection to a P4 switch: it keeps each route in memory and writes it to the log. **No traffic is forwarded by it.** A node that must forward needs `fib-kernel`.

It takes routes of the main table only. It refuses a route of any other table with a log error, and `show doctor` reports it.

The plugin exists as a proof of concept, and it is expected to change.

## Commands

`show fib p4` lists the routes the plugin holds, each with its prefix and next hop.

## Interactions

- Consumes `sysrib` selection events (same interface as `fib-kernel`).
- Honours `rib { fib-withhold [ ... ] }`: a winner from a withheld protocol never reaches it, the same as for the kernel and VPP.

## See also

- [FIB](fib) for the pipeline and the writers that do forward.
- [fib-kernel](fib-kernel) for the Linux kernel writer.
- [fib-dummy](fib-dummy) for a writer meant to hold routes without forwarding.

## Source

`main/internal/plugins/fib/p4/`

> Adapted from [main/docs/guide/command-reference.md](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md).
