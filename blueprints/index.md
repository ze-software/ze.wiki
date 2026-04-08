> **Pre-Alpha.** This page describes behavior that may change.

Blueprints are end-to-end worked examples. Each one covers a real deployment scenario with a topology, the full Ze configuration, the verification steps, and a list of the things to expect to go wrong the first time. They are not reference documentation; they are the page you read when you have decided what you want to build and you want a starting point that already works.

## Pages

- [Route server at an IXP](blueprints/route-server-at-an-ixp). Run Ze as an IXP route server. Topology, peer config, route server policy, Looking Glass exposure, RPKI integration.
- [Transit edge with RPKI](blueprints/transit-edge-with-rpki). A transit-customer edge router with RPKI validation, BGP Role enforcement, and prefix limits.
- [Public Looking Glass](blueprints/public-looking-glass). Stand up a public Looking Glass for your AS, with TLS, a reverse proxy, and Alice-LG integration.
- [ExaBGP Migration Walkthrough](blueprints/exabgp-migration-walkthrough). A complete worked migration of a non-trivial ExaBGP setup, end to end.
- [FlowSpec Injection](blueprints/flowspec-injection). Inject BGP FlowSpec rules from a script for DDoS mitigation.
- [Chaos-Tested Peering](blueprints/chaos-tested-peering). Set up a peering session and verify it survives a battery of chaos scenarios.
- [AS Path Topology](blueprints/as-path-topology). Use the Looking Glass topology graph to visualise a real network's AS paths.

## See also

- [First Steps](first-steps/index) for the shortest path from a fresh install to a working first peer.
- [Configuration overview](configuration/overview) for the underlying model every blueprint builds on.
- [Operation](operation/index) for the day-2 surface.
