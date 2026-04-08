**[Home](Home.md)**

**[About](about/index.md)**
- [What is Ze](about/what-is-ze.md)
- [Why Ze](about/why-ze.md)
- [Architecture](about/architecture.md)
- [History](about/history.md)
- [Status](about/status.md)

**[First Steps](first-steps/index.md)**
- [Install](first-steps/install.md)
- [Quick Start](first-steps/quick-start.md)
- [ExaBGP Migration](first-steps/exabgp-migration.md)
- [CLI Tour](first-steps/cli-tour.md)
- [Web UI Tour](first-steps/web-ui-tour.md)

**[Configuration](configuration/index.md)**
- [Overview](configuration/overview.md)
- [YANG Model](configuration/yang-model.md)
- [Editor Workflow](configuration/editor-workflow.md)
- [Archive and Rollback](configuration/archive-and-rollback.md)
- [System](configuration/system.md)
- [Interfaces](configuration/interfaces.md)
- [FIB](configuration/fib.md)
- [RPKI](configuration/rpki.md)
- [Fleet](configuration/fleet.md)
- [BGP](configuration/bgp/index.md)
    - [Peers](configuration/bgp/peers.md)
    - [Policies](configuration/bgp/policies.md)
    - [Address Families](configuration/bgp/address-families.md)
    - [ADD-PATH](configuration/bgp/add-path.md)
    - [Graceful Restart](configuration/bgp/graceful-restart.md)
    - [BGP Role](configuration/bgp/bgp-role.md)
    - [Route Reflection](configuration/bgp/route-reflection.md)
    - [Route Injection](configuration/bgp/route-injection.md)
    - [Redistribution](configuration/bgp/redistribution.md)

**[Operation](operation/index.md)**
- [Starting and Stopping](operation/starting-and-stopping.md)
- [Show Commands](operation/show-commands.md)
- [Monitoring](operation/monitoring.md)
- [Logging](operation/logging.md)
- [Operational Reports](operation/operational-reports.md)
- [Healthcheck](operation/healthcheck.md)
- [MRT Analysis](operation/mrt-analysis.md)
- [Upgrade and Restart](operation/upgrade-and-restart.md)

**[Interfaces](interfaces/index.md)**
- [CLI](interfaces/cli.md)
- [Web UI](interfaces/web-ui.md)
- [Looking Glass](interfaces/looking-glass.md)
- [MCP](interfaces/mcp.md)
- [REST API](interfaces/rest-api.md)
- [Introspection](interfaces/introspection.md)

**[Plugins](plugins/index.md)**
- Storage
    - [bgp-rib](plugins/storage/bgp-rib.md)
    - [bgp-adj-rib-in](plugins/storage/bgp-adj-rib-in.md)
    - [bgp-persist](plugins/storage/bgp-persist.md)
- Policy
    - [bgp-rs](plugins/policy/bgp-rs.md)
    - [bgp-filter-community](plugins/policy/bgp-filter-community.md)
    - [bgp-role](plugins/policy/bgp-role.md)
- Core
    - [bgp](plugins/core/bgp.md)
    - [bgp-healthcheck](plugins/core/bgp-healthcheck.md)
    - [interface](plugins/core/interface.md)
    - [loop](plugins/core/loop.md)
- Resilience
    - [bgp-gr](plugins/resilience/bgp-gr.md)
    - [bgp-watchdog](plugins/resilience/bgp-watchdog.md)
    - [bgp-route-refresh](plugins/resilience/bgp-route-refresh.md)
- Validation
    - [bgp-rpki](plugins/validation/bgp-rpki.md)
    - [bgp-rpki-decorator](plugins/validation/bgp-rpki-decorator.md)
- Capabilities
    - [bgp-aigp](plugins/capabilities/bgp-aigp.md)
    - [bgp-hostname](plugins/capabilities/bgp-hostname.md)
    - [bgp-llnh](plugins/capabilities/bgp-llnh.md)
    - [bgp-softver](plugins/capabilities/bgp-softver.md)
- Address Families
    - [bgp-nlri-vpn](plugins/address-families/bgp-nlri-vpn.md)
    - [bgp-nlri-evpn](plugins/address-families/bgp-nlri-evpn.md)
    - [bgp-nlri-flowspec](plugins/address-families/bgp-nlri-flowspec.md)
    - [bgp-nlri-ls](plugins/address-families/bgp-nlri-ls.md)
    - [bgp-nlri-labeled](plugins/address-families/bgp-nlri-labeled.md)
    - [bgp-nlri-vpls](plugins/address-families/bgp-nlri-vpls.md)
    - [bgp-nlri-mvpn](plugins/address-families/bgp-nlri-mvpn.md)
    - [bgp-nlri-rtc](plugins/address-families/bgp-nlri-rtc.md)
    - [bgp-nlri-mup](plugins/address-families/bgp-nlri-mup.md)
- Infrastructure
    - [fib-kernel](plugins/infrastructure/fib-kernel.md)
    - [fib-p4](plugins/infrastructure/fib-p4.md)
    - [iface-dhcp](plugins/infrastructure/iface-dhcp.md)
    - [iface-netlink](plugins/infrastructure/iface-netlink.md)
    - [sysrib](plugins/infrastructure/sysrib.md)

**[Plugin Development](plugin-development/index.md)**
- [Go Plugins](plugin-development/go-plugins.md)
- [External Plugins](plugin-development/external-plugins.md)
- [YANG Schema](plugin-development/yang-schema.md)
- [Handlers](plugin-development/handlers.md)
- [Commands](plugin-development/commands.md)
- [Testing](plugin-development/testing.md)

**[Chaos Testing](chaos-testing/index.md)**
- [Scenarios](chaos-testing/scenarios.md)
- [Dashboard](chaos-testing/dashboard.md)
- [Property Verification](chaos-testing/property-verification.md)

**[Blueprints](blueprints/index.md)**
- [Route Server at an IXP](blueprints/route-server-at-an-ixp.md)
- [Transit Edge with RPKI](blueprints/transit-edge-with-rpki.md)
- [Public Looking Glass](blueprints/public-looking-glass.md)
- [ExaBGP Migration Walkthrough](blueprints/exabgp-migration-walkthrough.md)
- [FlowSpec Injection](blueprints/flowspec-injection.md)
- [Chaos-Tested Peering](blueprints/chaos-tested-peering.md)
- [AS Path Topology](blueprints/as-path-topology.md)

**[Development](development/index.md)**
- [Building](development/building.md)
- [Repo Layout](development/repo-layout.md)
- [Coding Standards](development/coding-standards.md)
- [Testing](development/testing.md)
- [Debugging](development/debugging.md)
- [CI](development/ci.md)
- [RFC Implementation](development/rfc-implementation.md)
- [Contributing](development/contributing.md)
- [Claude Code](development/claude-code.md)
- [Performance](development/performance.md)
- [Mock Servers](development/mock-servers.md)

**[Reference](reference/index.md)**
- [Command Reference](reference/command-reference.md)
- [Feature Inventory](reference/feature-inventory.md)
- [Comparison](reference/comparison.md)
- [Configuration Reference](reference/configuration-reference.md)
- [Deprecated Options](reference/deprecated-options.md)
- [Glossary](reference/glossary.md)
