> **Pre-Alpha.** This page describes behavior that may change.

RFC 4456 iBGP route reflector. Reflects routes between client peers and non-client peers, appending ORIGINATOR_ID and CLUSTER_LIST for loop detection.

## Category

Policy.

## Configuration

Declare the plugin as an internal bus endpoint, because Ze does not load it by itself, and mark the clients with `route-reflector-client true`. The plugin forwards the routes, and the reactor applies the RFC 4456 attribute rules.

```text
bus {
    endpoint bgp-rr {
        internal bgp-rr;
    }
}

bgp {
    router-id 10.0.0.254;
    session { asn { local 65000; } }

    group clients {
        connection { local { ip 10.0.0.254; } }
        session {
            asn { remote 65000; }
            route-reflector-client true;
            cluster-id 1.2.3.4;
            family { ipv4/unicast { prefix { maximum 1000000; } } }
        }
        peer client1 { connection { remote { ip 10.0.0.1; } } }
        peer client2 { connection { remote { ip 10.0.0.2; } } }
    }
}
```

`cluster-id` belongs on a group or a peer: Ze refuses it directly under `bgp { session { } }`.

By default, `bgp-rr` receives `bgp:state`, and `bgp:update` and `bgp:open` in the received direction, and holds permission to send `bgp:update` across configured BGP peers, with no per-peer attachment block needed. To restrict which peers `bgp-rr` receives from or sends to, add `receive` or `send` blocks inside the endpoint definition (for example `send { message bgp:update { to [ /bgp/group/core ]; } }`). Never grant `bgp-rr` sent UPDATE events alongside received ones: receiving the UPDATEs Ze sends deadlocks the plugin because forwarding an UPDATE raises the sent event that the forward is waiting on.

| Leaf | Type | Default | Description |
|---|---|---|---|
| `route-reflector-client` | boolean | false | Mark this peer as a route reflector client. |
| `cluster-id` | IPv4 address | router-id | Override cluster ID for route reflection (RFC 4456 Section 7). |

Routes from clients are reflected to all other clients and non-clients. Routes from non-clients are reflected only to clients. ORIGINATOR_ID is set on reflection; CLUSTER_LIST is prepended. Loop detection drops routes where the local cluster-id appears in CLUSTER_LIST.

`bgp-rr` runs in process or forked (as an external process): the Graceful Restart retention verdict, the validation gate and the FlowSpec gate all cross the plugin transport.

## Destination election

With `bgp-rib` loaded, a client without ADD-PATH holds the route the `bgp-rib` election picks, on an announcement as on a withdrawal. When another source announces a prefix the client already holds, the election decides, not the newest arrival. When the owner withdraws its route, the client receives the best remaining route from another source, or the withdrawal when none remains: if B announces a prefix, then A announces it, then A withdraws it, the client keeps B's route. Without `bgp-rib` the bare withdrawal is sent and a warning names the missing plugin.

Each destination session remembers which source and path last advertised each route (and each outgoing ADD-PATH identifier). A received withdrawal removes only that owner's route, and a policy-generated withdrawal goes only to a client that was advertised the route (RFC 4271 Section 3.1).

## Departures and Graceful Restart

When a source peer leaves, each client whose route it owned receives the best remaining route or the withdrawal; a client holding another source's route is sent nothing for that prefix. A candidate the reflector may not send to that client (a non-client's route toward a non-client, RFC 4456 Section 6) is stepped past for the next in election order. ADD-PATH destinations keep the surviving paths and withdraw only the departed source's identifiers, under the identifier Ze sent that destination (RFC 7911 Section 2). A labeled or VPN route that carried a label stack is withdrawn with the single Compatibility field 0x800000 (RFC 8277 Section 2.4). If the RIB cannot establish which routes were sent, the affected destination session is reset rather than left with routes that should have been withdrawn.

When `bgp-gr` retains a departed source's address family, the reflector leaves that family's routes in place through the restart (RFC 4724 Section 4.2). They leave when `bgp-rib` purges them, at the restart-time expiry, at the source's End-of-RIB, or on `release-routes`, and that purge is decided like an owner withdrawal.

## Validation

When receive validation (RPKI) is enabled, pending and rejected paths are withheld. An UPDATE whose paths have different verdicts forwards only its eligible NLRIs. A later validation change withdraws an advertised path that became ineligible, and replays a path that became eligible with its received attributes, without waiting for another UPDATE.

## Replay on peer up

A peer that comes up gets the stored routes from `bgp-adj-rib-in`, then the authorized FlowSpec rules from `bgp-rib`, then End-of-RIB; the reflector claims the peer-up replay role, so `bgp-adj-rib-in` does not replay as well. Replayed routes pass the ordinary reflection rules and export policy. The reflector reports the peer ready even when the store's replay returns an error, after attempting the FlowSpec replay.

## CLI

| Command | Description |
|---|---|
| `show rr \| status` | The running state of the reflector. |
| `show rr peers` | The address, remote AS and up/down state of each client peer. |

## Interactions

- Depends on `bgp-adj-rib-in` for route replay on reconnect, and on `bgp-rib` for destination election.
- Works alongside `bgp-rs` for combined reflector + route server deployments.

## Source

`internal/component/bgp/plugins/rr/`

## See also

- [Route reflection](route-reflection) for the reflector and route server guide.
- [Peers](peers#session-policy) for the session leaves.

> Adapted from [main/docs/guide/route-reflection.md](https://github.com/ze-software/ze/blob/main/docs/guide/route-reflection.md).
