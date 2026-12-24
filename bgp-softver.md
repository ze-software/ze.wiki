> **Pre-Alpha.** This page describes behavior that may change.

Software version capability. Advertises the Ze version string to peers in the OPEN message.

## Category

Capabilities.

## Configuration

The plugin loads with the `bgp` section, so there is nothing to declare. The peers below show the capability only.

```text
bgp {
    peer upstream {
        session {
            capability {
                software-version;                        # draft framing (default)
            }
        }
    }
    peer frr-or-exabgp {
        session {
            capability {
                software-version { encoding legacy; }   # length-prefixed, as FRR and ExaBGP expect
            }
        }
    }
}
```

## Behaviour

During OPEN negotiation, the plugin injects the Software Version capability (code 75, draft) with the build version string. Peers that receive the capability can surface the remote side's software version in their operator tools.

The capability is informational only and draft-status. Not every peer will recognise it, and not every peer will advertise it back. It is useful when you want to know which version of Ze you are peering with without asking the operator on the other side.

### Encoding

| Leaf | Values | Default | Meaning |
|---|---|---|---|
| `software-version/mode` | `enable`, `disable` (`require` reads as enable, `refuse` as disable) | `enable` | Whether Ze sends code 75. The plugin holds the peer to nothing. |
| `software-version/encoding` | `draft`, `legacy` | `draft` | `draft` sends the version string alone, as draft-abraitis-bgp-version-capability Section 3 defines. `legacy` puts one length octet before the string. |

FRR and ExaBGP send and expect the older length-prefixed form. FRR 10.3.1 reads the first octet of the value as a length, finds it longer than what follows, and closes the session with a NOTIFICATION, so set `encoding legacy` on a peer running FRR or ExaBGP. `ze exabgp migrate` writes `encoding legacy` for you. Ze reads either form it receives, whatever the leaf says, and a received capability it cannot parse is ignored rather than shown.

The version string sent is fixed at `Ze/0.1.0`. A `software-version` container on a peer replaces the one on its group rather than merging with it.

## Interactions

None.

## Source

`main/internal/component/bgp/plugins/softver/`

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
