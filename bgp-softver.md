> **Pre-Alpha.** This page describes behavior that may change.

Software version capability. Advertises the Ze version string to peers in the OPEN message.

## Category

Capabilities.

## Configuration

```text
plugin {
    external softver { run "ze plugin bgp-softver"; encoder json; }
}

bgp {
    peer upstream {
        capability {
            softver;
        }
    }
}
```

## Behaviour

During OPEN negotiation, the plugin injects the Software Version capability (code 75, draft) with the build version string. Peers that receive the capability can surface the remote side's software version in their operator tools.

The capability is informational only and draft-status. Not every peer will recognise it, and not every peer will advertise it back. It is useful when you want to know which version of Ze you are peering with without asking the operator on the other side.

## Interactions

- Reads the Ze version string at startup (`YY.MM.DD` format based on build date).

## Source

`main/internal/component/bgp/plugins/softver/`
