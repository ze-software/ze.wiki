> **Pre-Alpha.** This page describes behavior that may change.

Run Ze in Docker for BGP evaluation or a daemon deployment where the host owns the network interfaces. Start from the repository root with Docker and its Compose plugin installed.

For production on bare metal or a dedicated VM, see [Appliance](appliance). To run OCI containers inside Ze instead, see [Containers](containers).

## Two images

Ze builds two container images. They carry the same daemon features and differ in the base.

| Local image | Recipe | Target | Base |
|-------------|--------|--------|------|
| `ze:local` | `deploy/docker/Dockerfile` | Deployment | `scratch`: no shell, no libc, no package manager |
| `netlab/ze:latest` | `deploy/docker/Dockerfile.lab` | Labs under netlab and containerlab | `alpine:3.24.3` with `tini` and `iproute2` |

These are local build tags, not public registry downloads. The lab image carries a shell and `ip` because containerlab and netlab assign topology addresses from outside the node. The scratch image has neither. Both include system CA certificates for outbound HTTPS; deployment images provide a writable temporary directory for provisioning and reload. See [netlab](netlab).

## Build the deployment image

```bash
docker build -f deploy/docker/Dockerfile -t ze:local .
```

`docker` is the producer. The wrapper that stamped a date-derived tag is gone, so name the image and the tag yourself, and pass the version stamp as build arguments when you want one:

```bash
docker build -f deploy/docker/Dockerfile \
  --build-arg ZE_VERSION="$(date -u +%g.%V.%u0)" \
  --build-arg ZE_BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -t myregistry/ze:v1 .
```

The version stamp follows the release name `YY.WW.DR` (see [Install](install#install-on-path-versioned-usrlocal-layout)). Without those arguments the binary reports version `dev` and build date `unknown`.

Both Dockerfiles derive their build tags from `feature-gates.txt`, the same list the shipped binary is built from, so the container runs the feature set the shipped binary runs. `ZE_TAGS` adds tags on top of that list. It does not replace it:

```bash
docker build -f deploy/docker/Dockerfile --build-arg ZE_TAGS=maprib -t ze:maprib .
```

That command builds the default feature set plus `maprib`.

## Build the lab image

```bash
docker build -f deploy/docker/Dockerfile.lab -t netlab/ze:latest .
```

This produces `netlab/ze:latest`. `-t` names it, and the same three build arguments apply. The image runs `ze` under `tini`, which forwards SIGHUP and SIGTERM to the daemon. SIGHUP is the config-push contract a lab tool uses. See [netlab](netlab).

## Initialize and start with Compose

Keep the supplied Compose file in place: its build context is relative to that file. Initialization, configuration import and the daemon mount the same named volume at `/etc/ze` and use the same `ZE_CONFIG_DIR`.

```bash
docker compose -f deploy/docker/compose.yaml build
docker compose -f deploy/docker/compose.yaml run --rm ze init
docker compose -f deploy/docker/compose.yaml run --rm -T ze config import --yes --name ze.conf - < deploy/docker/ze.conf
docker compose -f deploy/docker/compose.yaml up -d
```

Choose a username and strong password at the prompt. Keep the default host `127.0.0.1`, port `2222` and instance name `ze`. Run initialization once; it refuses to replace an existing store. Import replaces only the initial configuration seed, retaining its credential store. No password is built into the image or Compose file.

The deployment image's entrypoint is `/ze`. Compose uses bare `start` to read the active stored configuration. Its initial config enables SSH and defines no BGP peer; add peers through the editor and commit. An explicit `start <file>` instead makes that file authoritative, so do not add a competing config-file mount to this stored-config workflow.

## Verify and retain state

```bash
docker compose -f deploy/docker/compose.yaml logs ze
docker compose -f deploy/docker/compose.yaml exec ze /ze status
docker compose -f deploy/docker/compose.yaml exec ze /ze cli -c "show bgp peer"
ssh -p 2222 YOUR_USERNAME@127.0.0.1
```

Compose publishes BGP on host port `179` and management SSH on loopback port `2222`. Remote management needs an explicit management-address binding and host access policy. Web/API access needs both Ze listener configuration and Docker port publication.

```bash
docker compose -f deploy/docker/compose.yaml up -d --force-recreate
docker compose -f deploy/docker/compose.yaml exec ze /ze cli -c "show bgp peer"
docker compose -f deploy/docker/compose.yaml down
```

Configuration commits and login credentials survive recreation on the named volume. Ordinary `down` retains it. `down --volumes` discards that state; back it up before removal or an update. Rebuild the selected source revision and recreate the container during a maintenance window, then verify login, configuration, peers and routes. Do not use Ze's [self-update](self-update) inside a container. The completed recreation check used an earlier runtime image without captured source identity; it establishes no current-source preview result. `./le test deployment docker-compose` now walks this journey with `deploy/docker/compose.yaml` itself: it builds the image from the checkout (or runs a loaded image given as `image <reference>`), runs `ze init` and `ze config import` on the named volume, logs in over SSH, commits a change in the editor, removes the container and starts a new one, and requires the same login, the same SSH host key, a refused wrong password and the committed value in `show config running`. A pass prints `DEPLOYMENT-COMPOSE: PASS`. It removes only what its run-unique project created.

## Limitations

The deployment container runs on a scratch base. Features that require kernel access need extra privileges. The same table applies to the lab image:

| Feature | Requirement |
|---------|-------------|
| Interface configuration | `--cap-add NET_ADMIN` or `--privileged` |
| VPP data plane | Not supported in containers. Outside containers VPP works, but it is not supported in the first release |
| L2TP tunnels | `--cap-add NET_ADMIN` + host networking |
| nftables / firewall | `--cap-add NET_ADMIN` + `--cap-add NET_RAW` |
| Binding port 179 | Works by default (container runs as root) |
| Locking the executable in memory (`memlock` plugin) | `--ulimit memlock=-1` or `--cap-add IPC_LOCK`. Without it `ze doctor` warns under `doctor-memlock-rlimit-low` |

For BGP peering without interface management (route server, looking glass, policy testing), no extra capabilities are needed.

## Troubleshooting

**Container exits immediately:** initialize the volume and import its configuration before bare `start`. An explicit config path follows `start`; a bare path is refused. Read `docker compose -f deploy/docker/compose.yaml logs ze`.

**Cannot connect to CLI:** confirm initialization completed and connect to the configured SSH port. The supplied Compose example publishes loopback port `2222`.

**Peer won't connect:** If peering with the host, use `--network host` or the Docker bridge gateway IP. Container-to-container peering works on a shared Docker network.

## See also

- [Install](install) for native installation.
- [netlab](netlab) for labs built on the lab image.
- [Appliance](appliance) for the gokrazy VM appliance.
- [Quick Start](quick-start) for first-time setup.

> Adapted from [main/docs/guide/docker.md](https://github.com/ze-software/ze/blob/main/docs/guide/docker.md).
