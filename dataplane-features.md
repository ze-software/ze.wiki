> **Pre-Alpha.** This page describes behavior that may change.

> **Release Scope.** The Linux **kernel** data plane ships in the first release. The **VPP** data plane works in builds with the `ze_vpp` build tag, but VPP is post-release and is not supported in the first release.

Ze forwards packets through the Linux kernel (`kernel`) or through VPP (`vpp`). The primary selector (`interface backend`) chooses the forwarding data plane for the deployment. Every pluggable backend, FIB writer, feature, and YANG `ze:backend` gate declares its data-plane requirement in code.

## Breaking selector rename

Ze renamed the Linux backend selector values to `kernel` across all three forwarding subsystems. The old names have no aliases and are refused during validation and startup.

| Selector | Role | Governed roots | Schema default | Registered backends | Retired name |
|----------|------|----------------|----------------|---------------------|--------------|
| `interface backend` | Primary data plane | `interface` | `kernel` | `kernel`, `vpp` | `netlink` |
| `firewall backend` | Secondary | `firewall`, `system conntrack` | `kernel` | `kernel`, `vpp` | `nft` |
| `traffic control backend` | Secondary | `traffic control` | `kernel` | `kernel`, `vpp` | `tc` |

When a secondary selector is active (set explicitly, governing a configured root, or followed by an active table producer), its value must match `interface backend`. An unused secondary selector left at its default refuses nothing. A selector whose value no backend in the build registers is refused, whether you wrote the value or it is the default. The fix is the schema default when the build registers it, otherwise the first backend the build does register. A build with no backend for the selector points you to `ze show plugin list` instead.

A matching VPP configuration pairs the selectors:

```text
interface {
    backend vpp;
}
firewall {
    backend vpp;
}
traffic {
    control {
        backend vpp;
    }
}
```

## Shared compatibility guard

One shared verifier (`evaluateDataPlaneVerdict`) checks every data-plane selector, FIB writer, feature declaration, and YANG `ze:backend` gate. Ze enforces this guard across every configuration entry point:

- `ze config validate`
- Interactive and API commits
- SSH and web configuration uploads
- Live reloads (`SIGHUP` and `request reload`)
- Daemon startup
- `ze doctor` (reported under `doctor-dataplane-mismatch`)

Each refusal names the mismatch, explains why the selected plane cannot carry the feature, and prints the exact command to fix it.

## FIB writers

Each FIB plugin declares whether it programs a data plane (`ProgramsFIB`) and which plane it targets. Without an explicit `fib` block, Ze loads the writer matching `interface backend`. An explicit `fib` block always overrides automatic selection.

| Plugin | Config block | Data plane | Host-side | Behavior |
|--------|--------------|------------|-----------|----------|
| `fib-kernel` | `fib kernel` | `kernel` | yes | Programs Linux kernel routes. Accepted alone on `kernel`, accepted beside `fib vpp` on `vpp`, and refused alone on `vpp` (fix: `set fib vpp`). |
| `fib-vpp` | `fib vpp` | `vpp` | no | Programs VPP FIB routes. Accepted on `vpp` and refused on `kernel`. |
| `fib-dummy` | `fib dummy` | none | no | Holds selected system RIB routes in memory without writing to any forwarding table. Accepted under `kernel` or `vpp`, and refused beside any other FIB plugin. |
| `fib-p4` | `fib p4` | none | no | Explicit experimental P4 block only. Not compared against `interface backend`. |

Running `fib kernel` beside `fib vpp` under `interface backend vpp` keeps Linux host routes programmed for local services (SSH, web UI, BGP sockets) while VPP forwards transit traffic.

## Selector-following features

These features program rules through a component backend selector. When any of them is active in the configuration or via `--plugin`, its governing selector must match `interface backend`.

| Feature | Config path | Follows selector | Active when | Why |
|---------|-------------|------------------|-------------|-----|
| `firewall` | `firewall`, `system conntrack` | `firewall backend` | Root present or explicit selector | Firewall rules program the selected firewall backend. |
| `traffic-control` | `traffic control` | `traffic control backend` | Root present or explicit selector | Queueing and policing program the selected traffic-control backend. |
| `anomaly-shape` | `anomaly shape` | `firewall backend` | Config root present | Anomaly shaping registers firewall tables. |
| `copp` | `control-plane-protection` | `firewall backend` | Config root present | Control-plane protection registers firewall tables. |
| `ddos-local` | `ddos local` | `firewall backend` | Config root present | Local DDoS mitigation registers firewall tables. |
| `firewall-wireguard` | `interface wireguard` | `firewall backend` | A WireGuard interface has `allow-from` or `deny-from` | WireGuard [source access lists](source-access-lists) register firewall tables. |
| `flowspec-firewall` | `flowspec-firewall` | `firewall backend` | Plugin selected in config or `--plugin` | FlowSpec firewall bridge registers firewall tables. |

## Fixed-plane and host-side features

Kernel-only fixed-plane features are refused under `interface backend vpp` at validation, commit, reload, and startup, and reported by `ze doctor` under `doctor-dataplane-mismatch`.

Host-side features (such as `sysctl`) stay accepted on every data plane. Keys that configure Linux host behavior apply on any data plane, while packet-forwarding keys such as `rp_filter` act only on packets punted to Linux rather than packets forwarded by VPP.

| Owner | Config path | Supported planes | Host-side | Why |
|-------|-------------|------------------|-----------|-----|
| `flow-export` | `flow-export conntrack` | `kernel` | no | The kernel conntrack table does not see flows forwarded by VPP. |
| `flow-export` | `flow-export sampling` | `kernel` | no | Flow export sampling installs a kernel traffic-control filter. |
| `gtsm` | `bgp` (with `ttl`) | `kernel` | no | GTSM programs Linux kernel host routes and a kernel nftables drop table. |
| `ike` | `vpn ipsec` | `kernel` | no | IPsec programs Linux kernel XFRM state only. |
| `l2tp` | `environment l2tp server` | `kernel` | no | L2TP programs Linux PPP interfaces in the kernel only. |
| `policy-routes` | `policy route` | `kernel` | no | Policy routing programs Linux kernel `ip rule` entries and nftables marks. |
| `routing-table` | `routing rule` | `kernel` | no | Standalone routing rules program Linux kernel `ip rule` entries. |
| `sysctl` | `sysctl` | `kernel` | yes | Sets Linux host kernel tunables on any data plane. |

## Interfaces: kernel vs VPP matrix

The config engine walks the written configuration before applying schema defaults and refuses any node whose `ze:backend` annotation excludes the active backend.

| Interface feature | `kernel` | `vpp` | Notes |
|-------------------|----------|-------|-------|
| `ethernet`, `dummy`, `loopback`, VLAN units | Yes | Yes | Supported on both planes. |
| `bond` | Yes | Yes | Both `802.3ad` and static modes. VPP requires `vpp plugins lacp true` for `802.3ad` (not needed for static modes) and rejects kernel-only leaves (`min-links`, `primary`, `primary-reselect`, `fail-over-mac`, `miimon`, `up-delay`, `down-delay`, `lacp system-priority`, `lacp select`) and `encap2+3`/`encap3+4`/`vlan+srcmac` hash policies. |
| `wireguard` | Yes | Yes | Requires `vpp plugins wireguard true` on VPP. |
| `tunnel` (`gre`, `gretap`, `ipip`, `vxlan`) | Yes | Yes | Outer `ttl` on `gre`, `gretap`, and `ipip` is `kernel`-only. |
| `tunnel` (`sit`, `ip6gre`, `ip6gretap`, `ip6tnl`, `ipip6`) | Yes | Refused | Kernel-only tunnel encapsulations. |
| `bridge`, `veth`, `pppoe-client`, `xfrm` | Yes | Refused | Kernel-only interface kinds. |
| `unit mirror` | Yes | Yes | Uses `tc mirred` on `kernel` and SPAN on `vpp`. |
| `ipv4 dhcp`, `ipv4 vrrp`, `ipv6 vrrp` | Yes | Refused | Kernel-only per-unit services. |
| `ipv6 autoconf`, `ipv6 accept-ra`, `ipv6 dhcpv6`, `ipv6 delegated-prefix`, `ipv6 router-advertisement`, `ipv6 rpf-check` | Yes | Refused | Kernel-only IPv6 unit features. |
| `container network` | Yes | Refused | Container networking uses Linux kernel bridges and veth pairs. |

## Firewall and traffic-control VPP limits

In addition to YANG `ze:backend` gates, the VPP verifiers enforce per-rule and per-qdisc compatibility limits before apply:

- **Firewall on VPP:** Filter chains translate to VPP ACL rules and NAT chains translate to VPP NAT44-ED. VPP refuses `connection-mark`, `connection-mark-set`, `notrack`, `tcp-mss-clamp-to-pmtu`, `flowtable`, `tproxy`, `socket-transparent`, `destination-local`, `fib`, `dynamic` address groups, `external` address groups (`/policy/address-group/external`), `add-to-group`, `reject`, `redirect`, `counter`, `log`, `jump`, `goto`, `return`, non-base chains, named sets, `input-interface`, `output-interface`, `dscp`, `dscp-set`, `hop-limit`, `tcp-mss`, `control-plane-protection`, and `firewall irr interface` bindings. SNAT and masquerade refuse source-address matches on VPP, and DNAT requires both `protocol` and `destination-port`. See [Firewall](firewall) for the complete table.
- **Policy-routing local routes:** `/routing/table/static/route/local` (`RTN_LOCAL` routes used with TPROXY mark routing rules) is `kernel`-only and refused under `interface backend vpp`.
- **Traffic control on VPP:** Supports `htb` and `tbf` qdiscs with `dscp` and `protocol` filters. Root qdisc `rate` (`traffic/control/interface/qdisc/rate`), `mark` filters, and other qdiscs are refused on VPP. See [Traffic Control](traffic-control) for the full matrix.

## See also

- [VPP Data Plane](vpp) for VPP lifecycle, LCP pairing, and dual-FIB configuration.
- [FIB Dummy](fib-dummy) for holding selected routes in memory without programming any forwarding table.
- [Firewall](firewall) for firewall VPP compatibility limits.
- [Interfaces](configuration-interfaces) for interface backend behavior.
- [Traffic Control](traffic-control) for traffic-control VPP compatibility limits.

> Adapted from [main/docs/guide/dataplane-features.md](https://github.com/ze-software/ze/blob/main/docs/guide/dataplane-features.md).
