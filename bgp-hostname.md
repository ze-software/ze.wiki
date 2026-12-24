> **Pre-Alpha.** This page describes behavior that may change.

FQDN capability. Advertises the local hostname and fully-qualified domain name to peers in the OPEN message.

## Category

Capabilities.

## Configuration

```text
bgp {
    peer upstream {
        session {
            capability {
                hostname {
                    host   router1;
                    domain dc1.example.com;
                }
            }
        }
    }
}
```

The capability carries `host` and `domain` as two separate strings, each up to 255 bytes (each is written with a 1-byte length). Ze does not read the box's own hostname or the `system { host; }` leaf for this: an empty `host` sends an empty string, and with both leaves empty no capability is sent. The container is also accepted on a group; a container on the peer replaces the group's rather than adding to it.

## Behaviour

During OPEN negotiation, the plugin injects the FQDN capability (code 73, draft-walton-bgp-hostname) with the configured host and domain. Peers that receive the capability see the operator-chosen hostname and can surface it in their operator tools. Ze shows the received names in the `hostname` and `domain` fields of `show bgp peer | limit name <name>`, and in its `| capabilities` view.

The capability is informational only. It does not affect routing or session behaviour.

A reload that changes the capability restarts a running session whose peer advertised code 73; otherwise the session keeps running and sends the new value in its next OPEN.

## Interactions

- `bgp-role`, `bgp-llnh`, and other capability plugins can be enabled independently and compose cleanly with this one.

## Source

`main/internal/component/bgp/plugins/hostname/`

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
