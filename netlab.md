> **Pre-Alpha.** This page describes behavior that may change.

[netlab](https://netlab.tools) builds a lab from a short YAML topology and starts each node under containerlab. Ze runs as one of those nodes. You write the topology, netlab renders a configuration for every node and starts the containers, and `netlab validate` reads each node back through its CLI. The ze side of the integration lives in `contrib/netlab/` in the main repository.

## Two integration tiers

netlab integrates a network operating system at one of two tiers. Ze uses the second one.

| Tier | What it needs | Runs under |
|------|---------------|-----------|
| Device | Ansible task lists, one per module, and a Vagrant box | containerlab or Vagrant |
| Daemon | One YAML file (`netsim/daemons/<name>.yml`) and one directory of Jinja2 templates | containerlab only |

BIRD, dnsmasq, VPP, and netscaler are daemons. Ze is a daemon too. The tier costs less to write and to keep current, and it removes the Vagrant box from the list of artifacts to publish.

## What you need

The manual steps below run on a Linux Docker host with netlab, containerlab and Ansible installed, each started from a Ze source checkout. The automated live check runs the same tools in a tool container instead.

| Component | Why |
|-----------|-----|
| netlab 26.10 | Renders the topology and calls containerlab |
| containerlab 0.83.0 and Docker on a Linux host | Start the nodes |
| Ansible Core 2.22.0 with Python 3.13 or later | Configures the nodes |
| `netlab/ze:latest` | The lab image, built from the ze tree |

## Build the lab image

netlab daemons usually build their own image. Ze does not: `contrib/netlab/ze.yml` sets `clab.build: False` and `image: netlab/ze:latest`, so netlab starts an image you build first.

```bash
docker build -f docker/Dockerfile.lab -t netlab/ze:latest .
```

This is a **second** image, not a replacement for the deployment image. `docker/Dockerfile` stays a static binary on a scratch base. The lab image adds a shell and `iproute2`, because containerlab and netlab drive a node from the outside: they run `sh` and `ip` inside the container to assign the addresses the topology declares. Both images derive their feature tags from `feature-gates.txt`, so a defect cannot reproduce in a lab and disappear in production. See [Docker](docker) for the two images.

Change the `-t` argument to give the image another name or tag, and change `image:` in `ze.yml` to match. No image is published, so there is nothing to pull.

## Give netlab the daemon definition

There are two routes. The main route leaves the netlab install alone and exports a complete working directory: `topology.yml`, a `topology-defaults.yml` carrying the contents of `ze.yml` under a `daemons: ze:` key, and a `templates/ze/` directory. This is the route `./le test netlab check` uses.

```bash
./le test netlab package directory /tmp/ze-lab
```

The destination must be new. Once the lab image is in the target Docker daemon, the directory can be copied to another host and used without the Ze source checkout.

The other route copies the daemon definition and the templates into the netlab package. It creates no lab directory, so make one and copy the reference topology into it:

```bash
cp contrib/netlab/ze.yml  <netlab>/netsim/daemons/ze.yml
cp -R contrib/netlab/ze   <netlab>/netsim/daemons/ze
mkdir /tmp/ze-lab
cp contrib/netlab/topology.yml /tmp/ze-lab/topology.yml
```

Either route leaves `topology.yml` in `/tmp/ze-lab`. Build or load `netlab/ze:latest` into that host's Docker daemon first.

## Run the reference topology

```bash
cd /tmp/ze-lab
netlab up topology.yml
```

`contrib/netlab/topology.yml` has three ze nodes:

```
r1 ---- internal ---- r2      AS 65001, iBGP + OSPF + IS-IS + BFD
 \
  ---- external ---- r3       AS 65002, eBGP only
```

netlab runs an IGP on internal links only, so the eBGP peer sits on its own link. r1 carries two static routes, one with a next hop and one discard. r3 covers what the template renders for a node whose modules are a subset of the declared set.

## Check the lab you started

`./le test netlab run` is the full success check (see [Automated live check](#automated-live-check)). To look at a lab you started by hand, open a shell on a node and ask Ze for its BGP peers:

```bash
netlab connect r1
ze cli -c "show bgp peer list"
```

The CLI inside the node uses the [lab login](#the-lab-login) that `ze.yml` puts in the container environment. On r1, expect the iBGP session to r2 and the eBGP session to r3.

## Update the lab after a rebuild

A running node keeps the image it started from. To run a new build, stop the lab, rebuild the image, and start the lab again from the same directory:

```bash
cd /tmp/ze-lab
netlab down --cleanup
cd <ze-checkout>
docker build -t netlab/ze:latest -f docker/Dockerfile.lab .
cd /tmp/ze-lab
netlab up topology.yml
```

When the checkout changes `contrib/netlab/`, give netlab the new daemon definition again: copy it over the netlab package, or export a new directory, because `package directory` needs a destination that does not exist. `./le test netlab run` builds its node image from the checkout on each run, so it needs no manual rebuild. To change a running node's configuration without a rebuild, send SIGHUP (see below).

## Stop and remove the lab

From the lab directory, `netlab down --cleanup` stops the lab and removes its containers and the files netlab generated. The automated run uses the same command, then fails if a node's container is still listed by `docker ps --all`. Check the same by hand: no r1, r2 or r3 container of the lab may remain.

```bash
netlab down --cleanup
docker ps --all
```

The lab directory, the lab image and any daemon definition you copied into the netlab package stay. Remove them when you no longer need the lab:

```bash
docker image rm netlab/ze:latest
rm <netlab>/netsim/daemons/ze.yml
rm -r <netlab>/netsim/daemons/ze
```

Then delete the lab directory you exported.

## One config file, five ignore files

netlab decides which templates a node needs from the `daemon_config` map in `ze.yml`, one entry per module. A module a node uses with no entry fails `netlab create` with `Cannot find <module> configuration template`.

Ze has no `include` directive, so it cannot read one file per module. `ze/ze.j2` renders the **whole** running configuration into `/etc/ze/ze.conf`, and every other key points at an `.ignore` file that nothing reads. This is the dnsmasq pattern, and it is required, not stylistic.

| Key | File | Read by ze |
|-----|------|-----------|
| `ze` | `/etc/ze/ze.conf` | Yes, the whole configuration |
| `bgp` | `/etc/ze/bgp.ignore` | No |
| `ospf` | `/etc/ze/ospf.ignore` | No |
| `isis` | `/etc/ze/isis.ignore` | No |
| `bfd` | `/etc/ze/bfd.ignore` | No |
| `routing` | `/etc/ze/routing.ignore` | No |

containerlab bind-mounts the rendered file into the node, and the node starts with `ze start /etc/ze/ze.conf`. netlab assigns the interface addresses with `ip` inside the container. The rendered empty `interface {}` block starts Ze's interface monitoring so `connected` discovers those addresses; it declares no managed addresses. Applying the empty block still clears Ze's IPv6 reverse-path checks and interface IPv6 forwarding default.

When `connected` starts or restarts, it subscribes before requesting the active interface provider's retained address inventory. Addresses already installed by netlab can therefore reach the local RIB and redistribution without another address change. The request uses the same event path for internal and external plugins and does not start an absent provider.

Each BGP peer's `redistribute-orchestrator` attachment receives `state` and can send `update`. All four peer attachments in the reference topology carry these grants, so a peer that establishes later can receive the current connected prefixes.

Each BGP peer attaches four processes. `bgp-rib` stores the peer's routes and elects the best one, and re-advertises nothing. `bgp-rs` sends what one peer announced to the node's other peers: without it a node passes on only its own connected, OSPF and IS-IS prefixes, and a lab with a node between two BGP sessions cannot reach across it. `bgp-adj-rib-in` is what `bgp-rs` reads to replay those routes to a peer whose session comes up later. `redistribute-orchestrator` carries the local prefixes into BGP.

Toward an external peer the render sets `next-hop self`. That is the default RFC 4271 Section 5.1.3 describes, written out because Ze's own default leaves a forwarded route's next hop as it arrived, and an external peer refuses a next hop that is another node's loopback.

Redistributed routes choose their default next hop for each destination BGP session. External peers use Ze's session address. Internal peers retain a gateway unless it is that peer's own address or an IPv6 link-local address; those cases also use Ze's session address. Connected routes have no gateway and use the session address. An explicit peer next-hop policy can override these defaults; the selected address still has to satisfy the wire-format and negotiated-capability checks.

The node first runs netlab's bounded `dataplane-wait` wrapper under `tini`. It waits for the initial Linux interface configuration to finish before starting Ze, so BGP does not bind an address that has not been assigned. The daemon definition selects shell-based initial configuration and keeps its local templates inside the exported lab.

Ze re-reads its configuration on SIGHUP only. netlab sends no SIGHUP, and `ze.yml` says so with `features.initial.reload: false`. A configuration change in a running lab needs `kill -HUP` on the ze process inside the node, or a node restart.

`netlab validate` reads the daemon through the CLI. `ze.yml` declares the show command as `ze cli -c "show $@ | json compact"` and netlab runs it with `docker exec`, so the output is JSON that netlab parses.

## The lab login

The rendered configuration declares one user, `netlab`, with the password `netlab`, and `ze.yml` puts the same pair in the container environment. This is a well-known credential in a throwaway container. Nothing in ze defaults to it and no image carries it. Override both with `netlab_lab_user` and `netlab_lab_password` in the topology, and change `clab.node.env` in `ze.yml` to match.

The template writes the password as `plaintext-password`. Ze hashes that leaf when it loads the file, so the running tree holds a bcrypt hash. The daemon warns once, naming the file, because the file still holds the secret.

## Declared modules

`ze.yml` declares five modules plus the `initial` block: bgp, ospf, isis, bfd, and routing (static routes). netlab tests whatever a daemon declares, so the file declares only what the template emits.

| Daemon or device | Feature keys |
|------------------|--------------|
| Ze | 6 |
| BIRD | 10 |
| FRR | 18 |
| Arista EOS | 19 |

Counts measured against netlab 26.08. Ze declares `isis` and BIRD does not. FRR declares twelve keys ze does not: evpn, gateway, lag, mpls, ripv2, sr, srv6, stp, tunnel, vlan, vrf, and vxlan.

## What is proven, and what is not

The live command passed on 2026-11-14 on arm64, in Ze's QEMU Docker host under HVF, with netlab 26.10 and the committed templates. It reached every BGP, OSPF, IS-IS and BFD adjacency, found both static routes in the kernel FIB, passed all six sourced loopback pings, and tore the lab down with no container left. No amd64 run from the committed templates is recorded.

| Statement | Evidence |
|-----------|----------|
| netlab accepts the daemon definition and finds a template for each module | `netlab create` exits 0 on the reference topology |
| The render is valid ze configuration | `ze config validate` exits 0 on each file under `contrib/netlab/golden/` |
| A daemon runs one of those renders and answers the show command with JSON | `test/plugin/netlab-lab-profile.ci` |
| Every declared protocol reaches its healthy state, both static routes reach the kernel FIB, and all six directed sourced loopback pings pass | `./le test netlab run` exits 0 after teardown (passed on arm64, 2026-11-14) |
| Each declared module passes netlab's own upstream integration suite | Not verified: no run here executes that suite |

## Automated live check

```bash
./le test netlab run
```

This stages current Ze binaries and builds a local node image plus the pinned tool container. Host Python and containerlab installations are unnecessary. The tool build prints Python, networklab, Ansible and containerlab versions and runs `pip check`. The completed tool build reported Python 3.14.10, netlab 26.10, Ansible Core 2.22.0 and containerlab 0.83.0, with `pip check` passing. This establishes the tool environment.

Run against a Docker daemon using Ze's kernel. The disposable own-system route is:

```bash
./le test qemu docker-lab lab "test netlab run" timeout 3600s
```

It needs native QEMU acceleration and the native-architecture Ze Docker-host image; missing image/kernel inputs are built through the existing setup path. The runner checks BGP, OSPF, IS-IS and BFD adjacencies, both static routes and all six directed loopback pings, then tears the topology down. The tool container shares the Docker host's PID and network namespaces; using a remote Docker socket alone cannot provide those namespaces.

Each run binds its nodes to its retained image tag and checks the built image identity before startup. Failed runs keep private address, route, protocol, state and log diagnostics before cleanup. The runner requests a YAML topology snapshot in addition to netlab's pickle snapshot. Protect these artifacts because configurations and logs can contain credentials. An existing deployment is refused rather than removed by another host-runtime run.

Ze sends and receives no LLDP frame, so a netlab validation that reads an LLDP table cannot pass. containerlab needs no LLDP, because its links are veths the topology names.

## Keeping the templates from drifting

```bash
./le test netlab check
```

It renders the templates with a real netlab, compares the result against `contrib/netlab/golden/`, and runs `ze config validate` on each golden file. A missing netlab is an error, never a skip. `./le test netlab update` rewrites the golden files, and you review the diff.

`test/plugin/netlab-lab-profile.ci` is the other half and needs no netlab. It starts a daemon from a golden file, logs in as the user the render declared, and parses the output of the show command netlab runs. The render check proves the templates emit what ze accepts. The functional test proves ze runs what they emitted.

## See also

- [In-tree netlab guide](https://github.com/ze-software/ze/blob/main/docs/guide/netlab.md) for the full reference.
- [contrib/netlab/README.md](https://github.com/ze-software/ze/blob/main/contrib/netlab/README.md), the source of truth for the artifacts.
- [Docker](docker) for the two container images.
- [Testing](testing) for the test targets.

> Adapted from [main/docs/guide/netlab.md](https://github.com/ze-software/ze/blob/main/docs/guide/netlab.md).
