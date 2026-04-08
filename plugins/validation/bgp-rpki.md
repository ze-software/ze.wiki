> **Pre-Alpha.** This page describes behavior that may change.

RPKI origin validation via the RTR protocol (RFC 6811, RFC 8210). Connects to RTR cache servers, downloads Validated ROA Payloads, and applies the RFC 6811 validation algorithm to received routes.

## Category

Validation.

## Configuration

```text
plugin {
    external rpki       { run "ze plugin bgp-rpki";       encoder json; }
    external adj-rib-in { run "ze plugin bgp-adj-rib-in"; encoder json; }
}

bgp {
    rpki {
        cache-server 192.0.2.1 { port 323; }
        policy { invalid-action reject; }
    }

    peer upstream {
        process rpki       { receive [ update ] }
        process adj-rib-in { receive [ update state ] }
    }
}
```

Full reference on the [RPKI configuration page](../../configuration/rpki.md).

## Behaviour

For every received UPDATE, the plugin extracts the origin AS (the rightmost AS in the final AS_SEQUENCE segment), looks up covering VRPs for each NLRI prefix, and computes one of three states per RFC 6811: Valid, Invalid, or NotFound. Invalid routes are rejected by default. NotFound and Valid routes are accepted.

The plugin holds routes in the `bgp-adj-rib-in` validation gate while it computes the state. If the plugin does not respond within `validation-timeout` seconds (default 30), pending routes are fail-open promoted to installed. When every RTR cache server disconnects, the existing VRP cache is retained until a connection comes back.

The plugin emits `rpki` events that other plugins can subscribe to. `bgp-rpki-decorator` consumes those events and produces merged `update-rpki` events that combine the UPDATE and the validation state in one envelope.

## Interactions

- `bgp-adj-rib-in` provides the validation gate.
- `bgp-rpki-decorator` merges RPKI events with UPDATE events.
- RTR cache servers provide the VRP data over TCP port 323.

## Source

`main/internal/component/bgp/plugins/rpki/`
