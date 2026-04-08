> **Pre-Alpha.** This section describes behavior that may change.

This is the configuration section. Read [Overview](configuration/overview) first if you have not edited a Ze config before. Everything else here can be reached out of order.

## Pages

- [Overview](configuration/overview). How config works in Ze: YANG-modeled, atomic commits, draft sessions per user, hot reload.
- [YANG Model](configuration/yang-model). Where the schemas live, how paths map, and what the validators enforce.
- [Editor Workflow](configuration/editor-workflow). Edit, diff, commit, rollback, and commit confirmed.
- [Archive and Rollback](configuration/archive-and-rollback). Revisions, archive destinations, manual and scheduled archives.
- [System](configuration/system). Host identity, users, SSH, listeners, logging, DNS.
- [Interfaces](configuration/interfaces). Netlink-driven interface management, addressing, DHCP, bridges, mirroring.
- [FIB](configuration/fib). The `bgp-rib` -> `sysrib` -> `fib-kernel` pipeline and best-path selection.
- [RPKI](configuration/rpki). RTR cache servers, VRP validation, fail-open timeouts.
- [Fleet](configuration/fleet). Multi-instance management over TLS.
- [Telemetry](configuration/telemetry). Prometheus metrics endpoint.
- [Authorization](configuration/authorization). Profile-based command authorization.
- [BGP](configuration/bgp/index). Peers, families, capabilities, and the rest of the BGP subtree.
