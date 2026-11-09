> **Pre-Alpha.** This page describes behavior that may change.

Route Refresh (RFC 2918) and Enhanced Route Refresh (RFC 7313).

## Category

Resilience.

## Configuration

Load the plugin and enable the capability.

```text
plugin {
    internal route-refresh { use bgp-route-refresh }
}

bgp {
    peer upstream {
        session {
            capability {
                route-refresh enable;
            }
        }
    }
}
```

`route-refresh` is a capability-mode leaf like `asn4`: `enable`, `disable`, `require` or `refuse`. The old bare `route-refresh;`, block and `true`/`false` spellings are refused, and `ze config validate` prints the line to write instead.

Enhanced Route Refresh is negotiated alongside the standard one when both sides support it.

## Behaviour

Route Refresh lets a peer request a full re-advertisement of a specific address family without tearing down the session. The plugin handles the receive side (sending the current adj-rib-out when a REFRESH arrives) and the send side (sending a REFRESH request when the operator runs `request peer <selector> refresh <family>`).

Enhanced Route Refresh (RFC 7313) adds a Begin-of-RIB and End-of-RIB marker pair around the refreshed routes, so the receiver knows when the refresh is complete and can clean up any routes that were withdrawn during the refresh.

## Interactions

- Operates on the session FSM and wire layer directly.
- Triggered by `request peer <selector> refresh <family>`, or the same command from a plugin. `request peer <selector> borr` and `request peer <selector> eorr` send the RFC 7313 markers.
- Ze also sends a ROUTE-REFRESH itself when a commit attaches a receive-only process (such as `rpki` or `adj-rib-in`) to a running session, so the new process learns the routes already announced.

## Source

`main/internal/component/bgp/plugins/route_refresh/`
