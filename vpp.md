> **Pre-Alpha.** This page describes behavior that may change.

> **Release Scope.** VPP works in builds compiled with the `ze_vpp` build tag, but VPP is post-release and is **not supported in the first release**. Only the Linux `kernel` data plane is supported in the first release. See [Features by Data Plane](dataplane-features) for the full compatibility matrix.

Ze optionally integrates with VPP (the FD.io Vector Packet Processor) to forward packets at DPDK speed. When `vpp.enabled` is true, ze takes ownership of the whole VPP lifecycle: startup, DPDK NIC binding, GoVPP connection, crash recovery, and clean teardown.

## How it fits together

```
BGP reactor -> protocol RIB -> sysRIB
                                 |
                          +------+------+
                          |             |
                     fib-kernel     fib-vpp
                     (netlink)      (GoVPP)
                          |             |
                          v             v
                    Linux FIB       VPP FIB
                     (local)        (transit)
```

With no `fib` block under `interface backend vpp`, Ze loads `fib-vpp` automatically and does not load `fib-kernel`. To keep Linux host routes programmed beside VPP's forwarding table (for SSH, the web UI, and BGP TCP sessions), configure both `fib { kernel { } }` and `fib { vpp { } }` together. Writing `fib kernel` alone under `interface backend vpp` is refused at validation, commit, reload, and startup (`doctor-dataplane-mismatch`, fix: `set fib vpp`). See [Features by Data Plane](dataplane-features).

Ze does not install VPP: it starts the program at `/usr/bin/vpp`, which you install yourself. The appliance image holds no VPP program, so a managed VPP cannot start there yet.

## Configuration

Minimal example:

```
vpp {
    enabled true;
    dpdk {
        interface 0000:03:00.0 { name xe0; }
        interface 0000:03:00.1 { name xe1; }
    }
}
```

Full reference:

| Path | Type | Default | Description |
|------|------|---------|-------------|
| `vpp.enabled` | boolean | false | Master switch. |
| `vpp.external` | boolean | false | Connect to an existing VPP (skip `startup.conf`, NIC bind, exec). This mode will change after the first release: see External mode. |
| `vpp.api-socket` | string | `/run/vpp/api.sock` | GoVPP Unix socket path. |
| `vpp.startup-cli-file` | absolute path | unset | Optional VPP CLI command file executed synchronously via native `exec <path>` on the matched supervised API generation before statistics and service readiness. Checked as a readable regular file before startup (`doctor-vpp-startup-cli-file`). Ignored in external mode. |
| `vpp.cpu.main-core` | uint8 | auto | CPU core for VPP main thread. |
| `vpp.cpu.workers` | uint8 | auto | Number of worker threads. Ze takes the worker cores from the CPUs the kernel isolated (`/sys/devices/system/cpu/isolated`), lowest first, leaving out `main-core` and any isolated CPU that is no longer online. On a host that isolated nothing, it falls back to the cores right after `main-core`, and `ze doctor` reports `doctor-vpp-cpu-isolation`. A count the host cannot satisfy is refused at commit. |
| `vpp.cpu.worker-cores` | CPU list | unset | Worker cores named explicitly, in the kernel's `isolcpus` syntax (`2-4`, `2,4,6`). Cannot be set together with `workers`. A core the host does not have, a core that is also `main-core`, and a core listed twice are each refused at commit. |
| `vpp.cpu.poll-sleep` | Nms (0-100ms) | unset | Fixed sleep between VPP main-loop polls (`ms` only, e.g. `10ms`). Omit for lowest latency (workers busy-poll at 100% CPU); set it on shared or dev hosts to trade latency for idle CPU. |
| `vpp.memory.main-heap` | size | 1G | Emitted as `memory { main-heap-size ... }`; the heap page size stays at VPP's OS-page default. 1536M for full DFZ (about 958k IPv4 + 198k IPv6 routes). |
| `vpp.memory.hugepage-size` | `2M`, `1G`, or `default` | `2M` | Sets the buffers and stats page-size directives: `2M` emits `default-hugepage`, `1G` emits `1G`, and `default` emits native base pages without a hugepage reservation. |
| `vpp.memory.buffers` | uint32 | 128000 | `buffers-per-numa`, beside a fixed `default data-size 2048`. 128k is proven for a full DFZ at 10G; packet data needs about 250 MiB per NUMA node plus metadata. |
| `vpp.dpdk.interface[pci].name` | string | required | Short interface name (e.g. xe0). |
| `vpp.stats.poll-interval` | uint16 | 30 | Seconds between stats reads. |
| `vpp.lcp.enabled` | boolean | true | Linux Control Plane plugin (`tap_plugin.so`, `linux_cp_plugin.so`, and `linux_nl_plugin.so`; `tap_plugin.so` is required in VPP v26.06 with `plugin default { disable }`). |
| `vpp.lcp.sync` | boolean | true | Mirror VPP link/MTU/IP changes into the Linux TAPs. |
| `vpp.lcp.auto-subint` | boolean | true | Auto-create Linux TAPs for dot1q and QinQ sub-interfaces. |
| `vpp.lcp.netns` | string | dataplane | Network namespace where LCP TAPs appear, also emitted as VPP's global `default netns`. Must be printable, carry no whitespace or path separator, and stay under 256 characters. VPP resolves this literally as `/var/run/netns/<name>`. Setting `host` or `root` does **not** reach the host namespace and triggers `doctor-vpp-lcp-netns`. Two remedies work today: leave `vpp.lcp.netns` empty (clears `default netns` so TAPs stay in VPP's own namespace where Ze runs), or run Ze inside the configured namespace. `ze doctor` reports `doctor-vpp-lcp-netns` for any non-empty value. |
| `vpp.plugins.dpdk` | boolean | true | Load the DPDK plugin. Explicit `false` is refused if DPDK interfaces are configured. |
| `vpp.plugins.af-packet` | boolean | false | Load the AF_PACKET plugin for an explicitly configured host-interface access path (pair with `vpp.plugins.dpdk false` and `vpp.memory.hugepage-size default` when using base pages). |
| `vpp.plugins.wireguard` | boolean | false | Load `wireguard_plugin.so` so the VPP interface backend can program WireGuard tunnels. `ze doctor` warns (`doctor-vpp-wireguard`) if a wireguard interface is configured under vpp with this off. |
| `vpp.plugins.lacp` | boolean | false | Load `lacp_plugin.so` so the VPP interface backend can program `802.3ad` LACP bonds (static bond modes do not need it). `verifyLACPPluginTree` and `ze doctor` (`doctor-vpp-lacp`) refuse an `802.3ad` bond under `backend vpp` with this off. |

When a VPP PPPoE provider is installed and PPPoE access interfaces are configured under `interface backend vpp`, Ze enables `pppoe_plugin.so` and the `enable-pass-nd-and-dhcpv6` startup flag automatically with no separate plugin toggle. Both VPP and LCP must be enabled in the configuration.

The generated `startup.conf` targets upstream VPP v26.06 grammar (unix, api-segment, socksvr, cpu, buffers, dpdk, plugins, linux-cp, linux-nl, memory and statseg sections, some conditional), for example `buffers { default data-size 2048 ... }`, `linux-nl { nl-rx-buffer-size 67108864 }` and `memory { main-heap-size ... }`. Matching the grammar does not prove native startup: the installed VPP plugins, hugepage reservation, CPU affinity and device or namespace permissions must also support the configuration. `./le test qemu vpp-hugepages` is the boot-time hugepage reservation proof.

### FIB programming

```
interface { backend vpp; }
vpp { enabled true; }
fib {
    vpp {
        table-id 0;
    }
}
```

There is no `enabled` setting under `fib vpp`: the block being present is the switch.

`fib.vpp.table-id` (default 0) is the VPP table that holds the routes of the main table. Values `1000` to `1999` are refused, because the routes of each network instance go in the VPP table of the instance's number. A commit that changes `table-id` moves no route: the new table takes effect when VPP next connects or Ze restarts, and until then `ze show doctor` reports `doctor-fib-vpp-table-id-pending`. `batch-size` and `batch-interval-ms` are not implemented, and a configuration that writes either is refused.

### External mode

When something else owns VPP (systemd, container sidecar):

```text
vpp {
    enabled true;
    external true;
    api-socket /run/vpp/api.sock;
}
```

Ze connects to the API socket, runs telemetry, and programs the FIB, but does not start VPP, run `startup-cli-file`, or bind NICs. This mode will change: the design is that Ze refuses to run VPP unmanaged, so with an external VPP you will accept that Ze may stop and restart it. That is not built yet.

## What ze manages

When VPP is ze-owned (not external):

1. Parses `vpp { }` YANG config.
2. Renders `startup.conf`.
3. Loads `vfio`, `vfio_pci`, `vfio_iommu_type1` kernel modules.
4. Unbinds NICs from current driver, binds to vfio-pci.
5. Execs the VPP binary.
6. Connects GoVPP to the API socket.
7. Starts the stats poller.
8. On crash: backoff (1s to 30s), restart, replay RIB.
9. On shutdown: stops the VPP process it started, then restores each NIC's original driver and driver override.

## System prerequisites

| Requirement | How to provide it |
|-------------|-------------------|
| Hugepages (~6 GB production, 2 GB lab) | `/sys/kernel/mm/hugepages/` or `/etc/sysctl.d/` |
| IOMMU enabled | BIOS: VT-d / AMD-Vi. Kernel: `intel_iommu=on iommu=pt` |
| CPU isolation for workers | Appliance: `image.isolated-cpus` in `appliance.json`, which sets `isolcpus`, `nohz_full` and `rcu_nocbs` for those cores. Other hosts: the same three kernel command-line arguments. Ze then takes its worker cores from that set. |
| DPDK-compatible NIC | Intel i210/i350, X520/X540, X710/XL710, E810, VirtIO |

## Observability

- **Prometheus metrics:** per-interface rx/tx packets/bytes/drops/errors, per-node clocks, system vector rates.
- **`show fib vpp`:** JSON dump of routes `fib-vpp` believes it has installed, each with its VPP `table-id` (returns an explicit error while VPP is disconnected rather than an empty list).
- **`show vpp runtime`:** statistics for each VPP graph node.
- **`show vpp trace start [node <node>] [packets <n>]`:** traces the next packets that enter at a node (1 to 10000, 100 by default, at `dpdk-input` by default). `show vpp trace show` prints them and `show vpp trace clear` discards them.
- **`vppctl`:** Direct VPP introspection via `/run/vpp/cli.sock`.

## MPLS label programming

The fib-vpp plugin programs MPLS labels from BGP labeled unicast routes. When a best-path route carries MPLS labels, fib-vpp installs the corresponding label push operation in VPP's FIB. Labels flow from the BGP wire through the RIB to VPP without manual configuration. Every label is pushed in uniform mode, so the label TTL is copied from the IP TTL.

Transit swap and pop entries from LDP, RSVP-TE and OSPF Segment Routing arrive on the `mpls-fib` bus, as they do for `fib-kernel`. fib-vpp creates MPLS table 0 and installs each entry as two MPLS routes, one per value of the S bit (so `vppctl show mpls fib` lists `eos` and `neos`), never in `fib.vpp.table-id`. A pop imposes the Implicit NULL label; an egress pop with no next hop looks the packet up in IP table `fib.vpp.table-id` of its FEC's family. VPP has no per-route MTU, so an entry's path MTU is not installed and fib-vpp warns once. A push into a private table (an RSVP-TE facility-backup context) is refused, because VPP has no packet-mark context. `mpls { enabled true; }` on an interface unit enables MPLS input on the VPP interface. `show mpls forwarding` reads VPP's tables under `backend vpp`. See [MPLS](mpls#on-vpp).

## Routes a previous run left in VPP

VPP keeps its FIB when Ze stops, and fib-vpp does not flush on stop, so routes a previous run installed keep forwarding after a restart. fib-vpp installs every IP route, labeled pushes included, under a VPP FIB source of its own named `ze-fib-vpp`, so a delete removes only fib-vpp's contribution: an interface, DHCP, CLI or other API client's route for the same prefix stays. When the writer opens, before it installs anything, it lists every route under that source in every IPv4 and IPv6 table. After the system RIB and the label sources replay what they want, it waits 30 seconds and removes each listed route nobody announced again. The label table is swept the same way. When a table cannot be read, nothing is marked, so nothing is swept.

The runtime doctor check `fib-vpp-stale-routes` reports `doctor-fib-vpp-stale-route` (error) for a stale route VPP refused to remove, for IP tables the writer could not read, and for a writer that could not open because VPP gave it no FIB source. Each finding's fix is `ze signal restart`, after a VPP release that serves `fib_source_add` and `ip_route_add_del_v2` for the last case.

## Interface names

A configured interface name can differ from VPP's name: a VLAN named `qos0.100` may appear as `loop1.100` in VPP. Link and address reads resolve the configured name through the same registered interface index the writes use, so a reload updates the existing VLAN. If that index cannot be read, the reload refuses rather than treating the VLAN as absent and creating it again. An unregistered name is looked up as an exact VPP interface name.

## Firewall VPP backend

The [firewall](firewall) plugin supports a VPP backend (`backend vpp`) that uses VPP's ACL classify pipeline for packet filtering and NAT44-ED for SNAT/DNAT/masquerade. See the [firewall page](firewall) for details.

## VPP interface backend

When an interface selects `backend vpp`, ze manages it directly through the GoVPP binary API instead of the kernel. The backend reports what it changed the same way the `kernel` backend does: an interface-created event after each create succeeds, and address-added and address-removed events after VPP confirms an address change. A reload that adds a VPP interface or address therefore completes instead of timing out and rolling back.

The `interface bridge` list is accepted under the `kernel` backend only. Alongside plain interfaces (create, delete, address, admin state, MTU, monitor), the backend supports:

- **Tunnels:** GRE, GRETAP, IPIP, and VXLAN, under `interface { tunnel <name> { encapsulation { <kind> { ... } } } }` with a `local { ip ... }` source and `remote { ip ... }` destination. VXLAN adds a mandatory `vni` and an optional `port` (default 4789). VPP terminates tunnels on an address, so a local-interface source is not accepted on this backend, and the GRE `key` field is not carried (the VPP GRE API has none). The VPP tunnel API has no outer TTL either, so a commit that sets `ttl` on a tunnel using the vpp backend is refused.
- **Port mirroring (SPAN):** a `mirror` block copies a port's traffic to another. `ingress <port>` mirrors received traffic, `egress <port>` mirrors transmitted traffic; setting both gives RX+TX. Removing a mirror attempts every destination even if one fails to resolve, so a source mirrored to two destinations does not keep copying to the second one just because the first could not be torn down.
- **Idempotent dummy/loopback creation:** re-applying a `dummy` interface entry keeps the loopback VPP already created for it instead of allocating a new one on every apply. `os-name` and `mac { match }` selectors are honored on this backend the same as on `kernel`, including for bridge members and mirror destinations.
- **Bonds and LACP:** supports `interface bond <name>` in modes `802.3ad`, `active-backup`, `balance-xor`, `broadcast`, and `balance-rr`, hash policies `layer2`, `layer2+3`, and `layer3+4`, and `lacp rate`/`mode` via `BondEthernet` and `lacp_plugin.so` (`vpp { plugins { lacp true; } }` for `802.3ad` only). Kernel-only leaves (`min-links`, `primary`, `primary-reselect`, `fail-over-mac`, `miimon`, `up-delay`, `down-delay`, `lacp system-priority`, `lacp select`, and `encap2+3`/`encap3+4`/`vlan+srcmac` hash policies) are rejected under exact-or-reject. LCP TAP pairing works on bonds and is refused on enslaved physical members; member role guards block incompatible bridge/mirror/LCP attachments. On clean managed VPP stops (`vpp.external` false), `OnDrain` detaches `802.3ad` members and waits ~200 ms so slow-rate (90 s) partners stop forwarding promptly. Proven against real VPP v26.06 by `TestVPPBondLACPDeployment`.
- **WireGuard:** `interface { wireguard <name> { private-key ...; listen-port ...; peer <name> { public-key ...; endpoint { ip; port } allowed-ips ...; } } }`. Requires `vpp.plugins.wireguard true`. The VPP WireGuard API carries no per-peer preshared key or fwmark, so those `kernel`-only options are not programmed here.
- **LCP pairs:** the Linux Control Plane shadows a VPP interface into a Linux TAP in the `vpp.lcp.netns` namespace, so kernel networking (for example the BGP TCP listener) can still `bind()` and `connect()`. Pairs are created through `lcp_itf_pair_add_del`; the host name is capped at the Linux 15-byte limit.

```text
interface {
    backend vpp;
    tunnel gre0 {
        encapsulation {
            gre {
                local { ip 10.0.0.1; }
                remote { ip 10.0.0.2; }
            }
        }
    }
    tunnel vx0 {
        encapsulation {
            vxlan {
                local { ip 10.0.0.1; }
                remote { ip 10.0.0.2; }
                vni 100;
            }
        }
    }
}
```

GRE tunnels and WireGuard interfaces are proven against real VPP 25.10. LACP bonds, and an LCP pair on a bond, are proven against real VPP 26.06.

### One interface, conflicting uses

`ze config validate`, commit and reload refuse a configuration that gives one VPP interface two uses VPP cannot combine:

| Use | Refused beside |
|---|---|
| Bond or bridge member | a feature such as PPPoE access or traffic control, a mirror destination, an LCP pair, or membership of a second bond or bridge |
| Mirror destination | a feature, a membership, or an LCP pair |

An LCP pair and a feature on one interface are compatible. Removing an interface or a VLAN unit that another part of the configuration still names is refused too. A daemon start is not blocked: `ze doctor` reports the conflict under `doctor-vpp-interface-in-use`.

## Traffic control VPP backend

The traffic-control subsystem has a VPP backend, selected with `traffic { control { backend vpp; } }` (the default is `kernel`). It classifies and polices in VPP's classify + policer pipeline:

- **Policing by DSCP:** a class with `match { type dscp; value N; }` steers DSCP-matched packets (IPv4 TOS or IPv6 traffic-class, values 0-63) to that class's policer.
- **Protocol filtering:** a `match { type protocol; value N; }` steers by IP protocol / next-header (0-255) through a VPP classify table into the policer.
- **Multi-class steering:** several filtered classes on one interface share chained classify tables and each get their own policer; an unfiltered class binds to the egress policer. Every class in a multi-class config must carry a steering filter.

The backend accepts the `htb` and `tbf` qdiscs and the `dscp` and `protocol` filter types. The `mark` filter and other qdiscs (`prio`, `hfsc`, `sfq`, and so on) have no faithful VPP equivalent and are rejected at commit. The classify offsets were validated against real VPP 25.10. See [Traffic Control](traffic-control) for the config surface shared with the `kernel` backend.

## Static routes in VPP

When `interface backend vpp` is active, named-table static routes program VPP's FIB directly (via `ip_route_add_del`) instead of the kernel, mapping forward, blackhole (drop), and reject next-hops and honoring the per-route table ID. Named-table static routes follow the active data plane and never fall back to the kernel when `vpp` is selected. Interface-only next-hops are not yet programmed on the VPP backend. Main-table static routes go through `sysrib` to `fib-vpp`.

## Host tuning and doctor checks

Two knobs tune VPP's host footprint:

- **Poll-sleep** (`vpp.cpu.poll-sleep`): a fixed sleep between main-loop polls, in whole milliseconds. Omit it for lowest latency (workers busy-poll at 100% CPU); set a value like `10ms` on a shared or development host to trade latency for idle CPU.
- **Hugepages:** on the gokrazy appliance ze owns the kernel cmdline, so `image.hugepages` (and optionally `image.memory-bytes`) in `appliance.json` bakes the reservation into the boot cmdline. On a general-purpose host you reserve hugepages yourself.

`ze doctor` guards the VPP prerequisites, and only fires when `vpp.enabled` is true:

| Check | Fires when |
|---|---|
| `doctor-vpp-hugepages` | No hugepages reserved (error), or the reservation is smaller than requested or than the estimated need (warning). |
| `doctor-vpp-lcp-netns` | `vpp.lcp.netns` is non-empty (no BGP stanza required). Reports a specific warning when set to `host` or `root`, and checks whether the named namespace exists under `/var/run/netns/`. Leave `vpp.lcp.netns` empty or run Ze inside that namespace. |
| `doctor-vpp-lcp-plugin` | `vpp.lcp` is on, but the running VPP does not report `linux_cp_plugin.so` as loaded. |
| `doctor-vpp-wireguard` | A `wireguard` interface uses `backend vpp` but `vpp.plugins.wireguard` is off. |
| `doctor-vpp-lacp` | An `802.3ad` `bond` interface uses `backend vpp` but `vpp.plugins.lacp` is off or `lacp_plugin.so` is not loaded. |
| `doctor-vpp-startup-cli-file` | `vpp.startup-cli-file` names an invalid, missing, unreadable, or non-regular file. |
| `vpp-dpdk` | Inspects original PCI driver and `driver_override_raw` state for configured DPDK devices without binding them. |
| `doctor-vpp-interface-in-use` | One interface has uses VPP cannot combine. |
| `doctor-fib-vpp-table-id-pending` | A committed `fib vpp table-id` is not in use yet. Restart Ze to use it now. |
| `doctor-fib-vpp-srv6-refused` | An SRv6 service route was refused (for example because its VPP table does not exist or no persistent store is initialized) or durable SRv6 ownership restore failed (blocking further route mutations to preserve forwarding). Plain IP and MPLS routes continue to program when no persistent store exists and no SRv6 route is requested. |

`doctor-vpp-lcp-plugin` exists because a VPP built without the plugin accepts the
config and then fails the *whole* apply at the binary-API layer, with a raw VPP
error that names the failing message rather than the missing plugin. The check
reads the running VPP with `vppctl show plugins`, not the filesystem: what matters
is what the loaded VPP has, not whether a copy exists on disk. Severity follows
what the probe proved: a probe that answered and did not list `linux_cp_plugin.so`
is an ERROR, because the first LCP pair creation then fails the whole apply. A
probe that gave no usable answer stays a WARNING and never claims the plugin is
missing: `vppctl` exits non-zero the same way for an absent binary, an absent
socket, and a wedged VPP, and it can also exit zero with empty or truncated
output, none of which says anything about the plugin set.

## Crash recovery and reconnect

If the GoVPP channel cannot open or VPP is disabled, `fib-vpp` programs no route and logs an ERROR naming the cause; the rest of ze keeps running, and `show fib vpp` answers the cause as an error, never an empty route list. When VPP connects, the plugin opens its writer and asks the system RIB to replay every route.

If VPP exits unexpectedly, the component emits `("vpp", "disconnected")`, backs off (1s doubling to a 30s cap), restarts VPP, and re-emits `("vpp", "reconnected")`. On each (re)connect it tears down and recreates the stats poller and GoVPP connection so no stale connection state survives. The dependent plugins then reset: `fib-vpp` reinitializes its backend and broadcasts a full-table replay request, so the entire system RIB is reprogrammed into the fresh VPP, and the interface backend re-runs its monitor. This clears forwarding state left behind by the crashed process.

## Implementation status

| Phase | Scope | Status |
|-------|-------|--------|
| vpp-3 | MPLS label stacks on IP routes | In tree: label push on IP route installs and replacements, and transit swap and pop from LDP, RSVP-TE and OSPF-SR in MPLS table 0. A facility-backup push into a private table is refused. |
| vpp-4 | VPP-native interface backend (`interface { backend vpp; }`) | In tree: interfaces, addressing, tunnels, mirror, WireGuard, bonds/LACP (`BondEthernet` + `lacp_plugin.so`, proven on VPP v26.06), LCP pairs. |
| vpp-5 | Other forwarding features: policers, ACLs, SRv6, sampling | Each has its own state: see [Features by Data Plane](dataplane-features). SRv6 service routes are below. |
| netns | BGP listening inside a named network namespace | Not in tree: BGP binds in whatever namespace the ze process runs in, hence the `vpp.lcp.netns` advice above. |

## SRv6 service routes

The FIB plugin installs a BGP SRv6 service route as a single-Service-SID encapsulation policy, then prefix steering onto it. The received egress Service SID is the policy's segment; Ze allocates a separate local BSID for steering and shares one policy across every prefix using that SID. Replacement installs the new steering before releasing the old policy, and withdrawal releases a policy only after its last reference. Ze does not allocate egress Service SIDs or install remote endpoint behaviors.

You provide the IPv6 underlay route, the encapsulation source and the tables. `fib.vpp.table-id` selects the policy and outer IPv6 lookup table, for a route of any table. A main route is steered in that same table, and a route of a network instance in the VPP table of the instance's number. A route whose VPP table does not exist is refused: create it with `vppctl ip table add <n>` (IPv4) or `vppctl ip6 table add <n>` (IPv6), then restart Ze. The Service SID must still resolve.

Ownership is kept under durable keys in `meta/fib-vpp/srv6/`, at most 4,096 keys in total (policy, steering and fallback records all count). Restore validates confirmed policy contents and live steering references before changing anything; an unconfirmed creation found live fails closed with its BSID in the error, for the operator to reconcile. Matching live state is never adopted as proof of ownership, and other writers must not race Ze on the same steering entries, because VPP has no conditional steering replacement.

## See also

- [Features by Data Plane](dataplane-features) for the full kernel versus VPP compatibility matrix.
- [In-tree VPP guide](https://github.com/ze-software/ze/blob/main/docs/guide/vpp.md) for the full reference.
- [Traffic Control](traffic-control) for the VPP traffic control backend.
- [FIB](fib) for how routes reach the forwarding table.

> Adapted from [main/docs/guide/vpp.md](https://github.com/ze-software/ze/blob/main/docs/guide/vpp.md) and [main/docs/research/vpp-deployment-reference.md](https://github.com/ze-software/ze/blob/main/docs/research/vpp-deployment-reference.md).
