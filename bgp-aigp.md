> **Pre-Alpha.** This page describes behavior that may change.

Accumulated IGP metric (RFC 7311). Ze decodes and encodes the AIGP attribute, uses it in best-path selection, and readvertises it with the interior distance added when it becomes the next hop.

## Category

Path attributes and best-path selection.

## Configuration

AIGP is a per-session policy under `session aigp`. RFC 7311 defines no capability, so there is no `capability aigp`.

```text
bgp {
    peer core-1 {
        session {
            asn { remote 65000; }
            aigp {
                enabled true;        # iBGP defaults to on, eBGP to off
                originate true;      # default false
                link-metric 10;      # distance to this peer when no IGP supplies one
            }
        }
    }
    peer sibling-as {
        session {
            asn { remote 65010; }
            aigp {
                enabled true;
                domain-as [ 65010 65020 ];
            }
        }
    }
}
```

| Leaf | Type | Default | Meaning |
|---|---|---|---|
| `session/aigp/enabled` | boolean | iBGP true, eBGP false | Accept and send AIGP on this session. Enable it on an external session only inside one AIGP administrative domain. |
| `session/aigp/originate` | boolean | false | Permit an explicitly supplied AIGP metric only on domain-local routes advertised with this speaker as next hop. Checked after export policy. |
| `session/aigp/link-metric` | uint64, 1 or more | none | Distance to this peer when no IGP provides one, in units comparable to the domain's IGP metrics. |
| `session/aigp/domain-as` | leaf-list of ASN | empty | External ASes inside the AIGP administrative domain. A newly originated attribute cannot accompany a path that contains any other external AS. Accepts any RFC 5396 notation. |

The leaves can also be set on a group. The `bgp-aigp` plugin supplies the attribute codec and loads automatically.

## Behaviour

**Receive.** A malformed AIGP attribute, or AIGP received on a session where it is disabled, is treated as an unrecognised non-transitive attribute and discarded before the UPDATE reaches the RIB or any forwarding consumer.

**Best path.** RFC 7311 Section 4.1 places AIGP after LOCAL_PREF and before AS_PATH length. A path that carries AIGP beats one that does not. Between two paths that both carry it, the lowest received AIGP plus the resolved interior distance to the next hop wins. Sums saturate rather than wrap, so a very large metric never looks like the shortest. The step is reported as `aigp` in the best-path reason. The later IGP-cost step uses the received AIGP of a recursive BGP next hop rather than its MED, and an unavailable distance is distinct from zero.

**Readvertise.** Forwarding with an unchanged next hop preserves the received attribute. With next-hop-self, Ze adds the resolved interior distance, or the configured `link-metric`, to the first metric TLV. When no non-zero distance is available, or a recursive BGP next hop carries no AIGP, the forwarded attribute is removed. A session with AIGP disabled strips it at the final writer, including raw forwarding and replay. When the interior distance to a next hop changes, Ze readvertises only to the peers that received the affected route.

**Policy.** A modify filter can set `aigp` (1 to 4294967295) only on a route that already carries an AIGP TLV; it never creates one, because RFC 7311 Section 3.4.1 forbids adding the attribute to a path that leaves the AIGP domain. Text and JSON output carry the metric separately from MED.

## Interactions

- `bgp-rib` compares AIGP in best-path. AIGP delivery to the RIB is derived for every peer, and an explicit binding that omits it is refused. Adding or removing that derived delivery on reload does not restart running sessions.
- Recursive static routes follow their next hop without adding the static route's preference; terminal IGP or directly attached static routes contribute their interior metric once.

## Source

`main/internal/component/bgp/plugins/aigp/` (codec), `main/internal/component/bgp/plugins/rib/bestpath.go` (selection), `main/internal/component/bgp/reactor/aigp_readvertise.go` and `forward_aigp.go` (readvertisement).

## See also

- [BGP RIB](bgp-rib) for the full best-path order.
- [Policies](policies) for attribute modification.
- [Peers](peers) for session configuration.

> Adapted from [main/docs/architecture/route-selection.md](https://github.com/ze-software/ze/blob/main/docs/architecture/route-selection.md).
