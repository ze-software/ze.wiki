> **Pre-Alpha.** This page describes behavior that may change.

Ze runs OCI containers itself, declared under the `container` configuration root. There is no external container daemon: the runtime is part of the `ze` binary. This page covers containers that Ze hosts. To run Ze inside a Docker container instead, see [Docker](docker).

Container support ships in the default daemon and appliance builds, behind the `ze_container` build tag. Like every capability other than BGP and BMP, it is experimental in the first release (see [Status](status)).

## Requirements

| Requirement | Detail |
|-------------|--------|
| Linux | Containers do not run on other platforms. |
| Root | Any enabled container needs Ze to run as root. A service that runs as the unprivileged `ze` user refuses the configuration with `container configuration requires root`. |
| cgroup v2 | The host must use cgroup v2, on a kernel with `CONFIG_CFS_BANDWIDTH`. |
| ext4 project quotas | Needed to cap writable layers and volumes: a kernel with `CONFIG_QUOTA` and a data directory on ext4 mounted with `prjquota`. `ze doctor` reports a host that lacks them. |
| Kernel interface backend | `container network` creates Linux bridges and veth pairs, so it is refused under the VPP backend. VPP itself is not supported in the first release. |

## How the model works

- **Configuration decides whether a container runs.** Each container is a `container instance <name>` entry with `enabled` (default `true`). There is no `start` or `stop` command. Set `enabled false` to stop a container and keep its configuration.
- **You fetch images explicitly.** Committing a container whose image is not in the store succeeds, and the container waits in the `waiting-image` state. It starts by itself once the image has been fetched.
- **Short image names resolve once.** A name with no registry host resolves on `docker.io` (with `library/` for a single-word name), and no tag means `latest`. Listings show the whole resolved reference and its `sha256` digest.
- **Every container has limits.** No resource limit accepts `0` as "unlimited".
- **Published ports still need a firewall rule.** Publishing a port adds the address translation. If your forward chain drops by default, you must also accept the traffic.
- **Volumes are managed by Ze.** They live in Ze's own store and survive image updates. Host paths cannot be mounted.

## First container

Fetch the image, then check that it arrived:

```bash
ze create container image reference redis:7
ze show container image list
```

The command returns within 20 seconds. A longer fetch continues in the background, and `show container image list` reports its progress.

In `ze config edit`, configure a network, the container, a published port, and the firewall rule that accepts its traffic:

```text
set interface backend kernel
set container network lan prefix 10.200.0.0/24
set container instance cache image redis:7
set container instance cache network lan
set container instance cache port redis public-port 6379
set container instance cache port redis container-port 6379
set container instance cache description "Local Redis cache"
set firewall table main family inet
set firewall table main chain forward type filter
set firewall table main chain forward hook forward
set firewall table main chain forward policy drop
set firewall table main chain forward term established when connection-state established,related
set firewall table main chain forward term established then accept
set firewall table main chain forward term cache when protocol tcp
set firewall table main chain forward term cache when destination-port 6379
set firewall table main chain forward term cache when output-interface zcn-lan
set firewall table main chain forward term cache then accept
```

**This forward chain drops all other transit traffic.** On a router that already forwards for a LAN, add only the `cache` term to your existing forward chain. Commit with `commit confirmed 120`, check that traffic still flows, then run `commit accept`.

Then look at the result. The quotes keep your shell from treating `|` as its own pipe:

```bash
ze show container list
ze cli -c "show container list | limit name cache | extensive"
ze cli -c "show container log | limit name cache"
ze show container network list
ze show doctor
```

If a firewall rule is missing, the container still runs, and `ze show doctor` reports `doctor-container-port-blocked` with the `set firewall` lines to add.

## Configuration

### Container instance

Settings under `container instance <name>`:

| Setting | Default | Description |
|---------|---------|-------------|
| `image` | required | Image reference: short name, full registry reference, or digest. |
| `enabled` | `true` | Whether Ze runs the container. |
| `restart` | `on-failure` | `never`, `on-failure`, or `always`. |
| `entrypoint`, `argument` | from the image | Ordered lists of words: the program and its arguments. |
| `environment <NAME>` | | `value <text>`, or `secret <text>` for a value that `show config` hides. |
| `hostname` | instance name | Host name inside the container. |
| `memory` | `512` | MiB. |
| `shared-memory` | `64` | MiB. |
| `cpu` | `100` | Percent of one core. `150` is one and a half cores. |
| `process-limit` | `256` | Maximum number of processes. |
| `storage` | `256` | MiB for the writable layer. |
| `stop-timeout` | `10` | Seconds between the stop signal and the kill, 1 to 30. |
| `stop-signal` | from the image, else `term` | `term`, `int`, `quit`, `hup`, `usr1`, or `usr2`. |
| `log` | `buffer` | `buffer`, `system`, or `none`. See [Logs](#logs). |
| `volume <name>` | | `destination`, `size` (default 64 MiB), and `read-only`. |
| `network <name>` | | A `container network` to attach to, with optional `address` and `mac-address`. |
| `port <name>` | | `container-port`, `public-port`, `public-address`, and `protocol` (default `tcp`). |
| `health-check` | | See [Health checks](#health-checks). |

Extra privileges are granted one by one with `capability`, `host-namespace`, or `device`. There is no "all privileges" setting.

### Networks

`container network <name>` creates a bridge called `zcn-<name>`, so the name has at most 11 characters. It takes a `prefix`, an optional `gateway`, an `mtu` (default 1500), and `masquerade` (default `true`), which translates the containers' outbound traffic.

### Registries

`container registry <host>` sets how Ze reaches a registry: `transport` (`https` by default, or `http`), `trust-anchor` for a private certificate authority, `mirror`, and `authentication` with a `username` and `password`. There is no setting that skips TLS verification.

## Commands

| Command | Purpose |
|---------|---------|
| `show container list` | Every configured container with its state, health, reason, image, digest, and restart count. Add `\| limit name <name> \| extensive` for full detail on one. |
| `show container log [lines <n>] [after <seq>]` | Recent output, 100 lines by default. Add `\| limit name <name>` for one container. `after` needs that limit. |
| `monitor container log` | Stream new output over SSH or the CLI. |
| `request container restart name <name>` | Restart a running container, or start a `stopped` or `failed` one. |
| `request container shell name <name>` | Open a shell in a running container. See [Container Shell](container-shell). |
| `create container image reference <ref>` | Fetch an image into the store. |
| `show container image list` | Stored images, fetches in progress, and failed fetches. |
| `update container image name <name>` | Fetch the container's image again. If it changed, the container restarts on it with an empty writable layer, and the old image is kept as `previous`. |
| `update container image rollback name <name>` | Go back to the previous image and its writable layer. |
| `delete container image digest <digest>` | Delete one image. Refused while a configured container holds it as `current` or `previous`. |
| `delete container image all` | Delete every image that no configured container holds. |
| `show container store` | Store path, free space, and whether storage caps are enforced (`caps-enforced`). |
| `show container volume list` | Volumes, including orphans that the configuration no longer declares. |
| `delete container volume name <vol> instance <name>` | Delete an orphaned volume. |
| `clear container layer name <name>` | Empty a container's writable layer, restarting it if it runs. |
| `show container network list` | Networks with their prefix, gateway, bridge, and number of attached containers. |
| `show container interface list` | Each attachment with its host interface, address, and state. |

## Container states

| State | Meaning |
|-------|---------|
| `running` | The container's program is running. |
| `waiting-image` | The image is not in the store. Fetch it with `create container image reference`. |
| `restarting` | The program exited or a start failed, and Ze is waiting before the next try. The wait grows from 1 to 30 seconds, and resets after 60 seconds of running. |
| `stopped` | The program exited and the `restart` policy keeps it stopped, or no start has ended yet. |
| `disabled` | `enabled` is `false`. |
| `failed` | Five starts in a row failed, so Ze stopped trying. The `reason` names the step and the cause. |

## Health checks

A `health-check` runs a command inside the container at an interval:

```text
set container instance cache health-check command "/usr/bin/redis-cli ping"
set container instance cache health-check interval 15
set container instance cache health-check timeout 3
set container instance cache health-check retries 3
set container instance cache health-check start-period 30
```

`interval` defaults to 30 seconds, `timeout` to 5 and `retries` to 3. `timeout` must not exceed `interval`. Failures during `start-period` do not mark the container unhealthy.

Health checks only report. An `unhealthy` container keeps running and is never restarted for it. The state appears in `show container list`, and `ze show doctor` raises `doctor-container-unhealthy`.

## Logs

| `log` value | Effect |
|-------------|--------|
| `buffer` | Keeps the newest 1 MiB of output in memory. A daemon restart clears it. |
| `system` | The same buffer, and each line also goes to Ze's system log. |
| `none` | Discards output. `show container log` refuses the container. |

Ze never prints environment secrets or registry passwords itself. It does show whatever the workload or its health check prints, so keep secrets out of that output.

## Monitoring

`ze show doctor` reports container problems under codes that start with `doctor-container-`, each with a fix. `ze show diagnostic <code>` explains one. With Prometheus telemetry enabled, Ze exports `ze_container_*` metrics for the container states, restarts, out-of-memory kills, health checks, and shell sessions.

## See also

- [Container Shell](container-shell) for shells and one-shot commands inside a container.
- [Firewall](firewall) for the forward chain that published ports need.
- [Features by Data Plane](dataplane-features) for `container network` on the kernel data plane.
- [Health Checks](health-checks) for the doctor checks.
- [Docker](docker) to run Ze itself in a container.

> Adapted from [main/docs/guide/containers.md](https://github.com/ze-software/ze/blob/main/docs/guide/containers.md).
