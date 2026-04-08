> **Pre-Alpha.** This section describes behavior that may change.

This is the configuration section. Read [Overview](overview.md) first if you have not edited a Ze config before. Everything else here can be reached out of order.

## Pages

- [Overview](overview.md). How config works in Ze: YANG-modeled, atomic commits, draft sessions per user, hot reload.
- [YANG Model](yang-model.md). Where the schemas live, how paths map, and what the validators enforce.
- [Editor Workflow](editor-workflow.md). Edit, diff, commit, rollback, and commit confirmed.
- [Archive and Rollback](archive-and-rollback.md). Revisions, archive destinations, manual and scheduled archives.
- [System](system.md). Host identity, users, SSH, listeners, logging, DNS.
- [Interfaces](interfaces.md). Netlink-driven interface management, addressing, DHCP, bridges, mirroring.
- [FIB](fib.md). The `bgp-rib` -> `sysrib` -> `fib-kernel` pipeline and best-path selection.
- [RPKI](rpki.md). RTR cache servers, VRP validation, fail-open timeouts.
- [Fleet](fleet.md). Multi-instance management over TLS.
- [Telemetry](telemetry.md). Prometheus metrics endpoint.
- [Authorization](authorization.md). Profile-based command authorization.
- [BGP](bgp/index.md). Peers, families, capabilities, and the rest of the BGP subtree.
