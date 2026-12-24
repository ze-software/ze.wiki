> **Pre-Alpha.** This page describes behavior that may change.

Correlates UPDATE events and RPKI validation events into merged `update-rpki` events for consumer plugins that want both in one envelope.

## Category

Validation.

## Configuration

```text
bus {
    endpoint rpki-decorator {
        internal bgp-rpki-decorator;
    }
    endpoint my-consumer {
        external { run "/usr/local/bin/my-consumer"; }
        encoding json;
        receive { allow [ bgp:update-rpki ]; }
    }
}
```

Add a cache under `bgp { rpki { } }` as the [RPKI page](rpki) shows. Ze loads `bgp-rpki` and `bgp-adj-rib-in` by itself, so the decorator and your consumer are the only endpoints you declare. The consumer receives `bgp:update-rpki` and gets the combined envelope.

## Behaviour

The decorator subscribes to both the UPDATE event stream and the RPKI validation event stream for the same peer. For each UPDATE, it waits up to 2 seconds for the matching RPKI validation result, then emits a merged `update-rpki` event containing the full UPDATE JSON with an `rpki` section injected.

If the RPKI validation does not arrive within the 2-second window, the decorator emits the event without the `rpki` section (graceful degradation). Consumers that rely on the RPKI state need to handle the missing-section case.

The merged event shape is the same UPDATE envelope with an extra `rpki` field:

```json
{
  "type": "bgp",
  "bgp": {
    "peer":    {"address": "10.0.0.1", "remote": {"as": 65001}},
    "message": {"id": 42, "type": "update-rpki"},
    "update":  {"...": "..."},
    "rpki":    {"ipv4/unicast": {"10.0.1.0/24": "valid"}}
  }
}
```

## Interactions

- Consumes `update` and `rpki` events from the bus.
- Emits `bgp:update-rpki` events.
- Requires `bgp-rpki` for the RPKI side.

## Source

`main/internal/component/bgp/plugins/rpki_decorator/`

## See also

- [RPKI](rpki) for the cache and the validation settings.
- [bgp-rpki](bgp-rpki) for the validator that emits the `rpki` events.
- [External plugins](external-plugins) for writing a consumer.

> Adapted from [main/docs/guide/rpki.md](https://github.com/ze-software/ze/blob/main/docs/guide/rpki.md).
