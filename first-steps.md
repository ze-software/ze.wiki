> **Pre-Alpha.** This page describes behavior that may change.

This section takes you from an empty Linux box to a Ze daemon with its first BGP peer up. Follow the pages in order if you are new. If you already run ExaBGP, jump straight to the migration page.

## Pages

- [Install](install). Download a nightly Linux build or build Ze from source, check the binary works, understand the prerequisites.
- [Quick Start](quick-start). Set up credentials, write a minimal config, start the daemon, verify the peer.
- [ExaBGP Migration](exabgp-migration). Convert an existing ExaBGP config with `ze exabgp migrate` and run unconverted process scripts through the bridge.
- [CLI Tour](cli-tour). Five minutes with the interactive config editor: edit, diff, commit, rollback.
- [Web UI Tour](web-ui-tour). Five minutes with the browser editor: login, navigate the column view, commit a change.

## What you should know before you start

Ze is a network OS that you can program in any language. It runs as a single daemon on Linux, or as an immutable [appliance](appliance). You can use it as a programmable BGP controller, or as a router that runs its own routing protocols and configures its interfaces and forwarding table. One configuration is shared by the SSH CLI, the web editor and the APIs. Everything BGP-related (RIB storage, policy, address families, graceful restart, RPKI) is a plugin. The engine itself knows nothing about BGP.

Ze is pre-alpha. The core BGP engine works and a long list of advanced features do too, but some corners are incomplete and both the config syntax and the APIs can still change. Do not put this in production.

If you are evaluating Ze against ExaBGP, the short version is: configs convert with one command, unconverted plugins still run through a bridge, and the wire differences are documented. See [ExaBGP Migration](exabgp-migration).

## See also

- [About Ze](about) for the what and why.
- [Configuration](configuration) once you want more than a single peer.
- [Operation](operation) for day-2 commands.

> Adapted from [main/README.md](https://github.com/ze-software/ze/blob/main/README.md).
