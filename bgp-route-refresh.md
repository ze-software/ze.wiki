> **Pre-Alpha.** This page describes behavior that may change.

Route Refresh (RFC 2918) and Enhanced Route Refresh (RFC 7313).

## Category

Resilience.

## Configuration

The plugin loads with the `bgp` section. Enable the capability on the peer or its group:

```text
peer upstream {
    session {
        capability {
            route-refresh enable;
        }
    }
}
```

`route-refresh` is a capability-mode leaf like `asn4`: `enable`, `disable`, `require` or `refuse`. Leave it out and Ze does not advertise the capability. The old bare `route-refresh;`, block and `true`/`false` spellings are refused, and `ze config validate` prints the line to write instead.

Enhanced Route Refresh is negotiated alongside the standard one when both sides support it.

## Behaviour

Route Refresh lets a peer request a full re-advertisement of a specific address family without tearing down the session. When a REFRESH arrives, Ze sends that peer its current advertised routes again. To ask the peer for its routes, use one of these commands:

| Command | What it sends |
|---|---|
| `request peer <selector> refresh <family>` | A REFRESH for one family, to every peer the selector matches. |
| `request peer <selector> clear soft` | A REFRESH for every negotiated family, to one peer. |
| `request peer <selector> borr <family>`, `request peer <selector> eorr <family>` | The RFC 7313 begin and end markers. |

Enhanced Route Refresh (RFC 7313) adds a Begin-of-RIB and End-of-RIB marker pair around the refreshed routes, so the receiver knows when the refresh is complete and can clean up any routes that were withdrawn during the refresh.

Check that the session negotiated it with `show bgp peer | limit name <name> | capabilities`.

## Interactions

- Operates on the session FSM and wire layer directly.
- A plugin can run the same commands when the peer accepts `bgp:refresh` from it on the [message bus](peers#programs-and-the-message-bus).
- Ze also sends a ROUTE-REFRESH itself when a commit lets another plugin (such as `rpki` or `adj-rib-in`) receive a running session's updates, so that plugin learns the routes already announced.

## Source

`main/internal/component/bgp/plugins/route_refresh/`

> Adapted from [main/docs/guide/bgp-resilience.md](https://github.com/ze-software/ze/blob/main/docs/guide/bgp-resilience.md).
