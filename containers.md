> **Pre-Alpha.** This page describes behavior that may change.

> **Future / In-Progress (Not Supported in First Release).** Container hosting is under active development (`Scope: future`) and is not supported in the first release. Its start path has not yet been proven end-to-end on a real kernel.

Ze includes an in-progress OCI container runtime behind the `ze_container` build tag. The goal is to run confined, supervised OCI containers directly inside Ze without an external container daemon or cgo.

## Build gate and runtime architecture

The `container` plugin and its supporting packages are compiled when the `ze_container` build tag is set. The default daemon build and the appliance build include `ze_container` and link the image store package.

- **Pure-Go `runc/libcontainer` runtime:** Ze vendors `github.com/opencontainers/runc/libcontainer` (v1.5.3) behind a six-patch series so it runs with cgo disabled. The single `ze` binary serves the container init role when launched with `_LIBCONTAINER_INITPIPE`.
- **Pure-Go seccomp BPF filter:** Every container runs under the default Moby system-call profile assembled into classic BPF for x86-64 and AArch64 in pure Go, without `libseccomp` or cgo. Calls not allowed by the profile return `EPERM` (or `ENOSYS` above the table ceiling), and 32-bit audit architectures are killed.
- **cgroup v2 and kernel requirement:** Containers require a Linux host in cgroup v2 unified mode and are cloned directly into their cgroup (`CLONE_INTO_CGROUP`). Hard CPU limits require `CONFIG_CFS_BANDWIDTH`. Ze enrolls this check as the `container-cpu-limit` kernel capability and refuses to validate, start, or reload enabled containers on kernels without it (`doctor-container-kernel-cpu-limit-unavailable` and `doctor-container-kernel-cpu-limit-unknown`).

## Configuration

Container instances are declared under `container { instance <name> { ... } }`:

```text
container {
    instance probe {
        image "docker.io/library/alpine:latest";
        enabled true;
        stop-timeout 10;
        stop-signal term;
    }
}
```

| Leaf | Type | Default | Description |
|------|------|---------|-------------|
| `image` | string (1..255) | required | OCI image reference (short name, full registry reference, or sha256 digest). Short names complete on `docker.io`, and an omitted tag defaults to `latest`. |
| `enabled` | boolean | `true` | Controls whether Ze runs the container. Setting `false` stops the container and holds it in the `disabled` state while keeping its configuration. |
| `stop-timeout` | uint16 (1..30 s) | `10` | Seconds to wait after sending the stop signal before killing all processes through `cgroup.kill`. |
| `stop-signal` | enum | image default or `term` | Stop signal sent to container init: `term`, `int`, `quit`, `hup`, `usr1`, or `usr2`. |

The schema also defines `container network` (Linux `kernel` data plane only, creating `zcn-<name>` bridges and veth attachments) and `container registry` (transport, mirror, and credentials).

## Operational commands

Four commands answer in builds with `ze_container`:

| Command | Behavior |
|---------|----------|
| `show container list` | Lists every configured container with `name`, `state` (`running`, `waiting-image`, `restarting`, `stopped`, `disabled`, or `failed`), `reason`, `image`, `digest`, and `since`. |
| `request container restart name <name>` | Stops a running container with its stop signal (then kills it after `stop-timeout`) and starts a fresh process. Refuses disabled containers and containers waiting for an image. |
| `show container image list` | Lists stored images, fetches in progress, and failed fetches. |
| `create container image reference <ref>` | Fetches an OCI image from its registry into the store, verifying digests and sizes. |

## Current gaps and limitations

The container runtime is incomplete and not ready for production use:

- **Not yet proven on a real kernel:** Functional tests live under `test/container/`, but no real-kernel run is recorded yet.
- **Unimplemented image and volume commands:** Eight other declared image-store commands (`show container store`, `show container volume list`, `update container image name`, `update container image rollback name`, `delete container image digest`, `delete container image all`, `delete container volume`, and `clear container layer name`) currently refuse as not implemented.
- **Volumes refused:** A container declaring volumes is refused at start as not implemented.
- **Missing runtime features:** There is no restart policy, no `show container log` or `monitor container log` command or `log` setting, no cgroup device filter (so `CAP_MKNOD` is withheld), and no resource limit or capability grant config leaves yet.

## See also

- [Features by Data Plane](dataplane-features) for `container network` kernel-only data-plane gating.
- [Health Checks](health-checks) for kernel capability checks and runtime doctor checks.

> Adapted from [main/features/containers.md](https://github.com/ze-software/ze/blob/main/features/containers.md) and [main/docs/architecture/container/runtime.md](https://github.com/ze-software/ze/blob/main/docs/architecture/container/runtime.md).
