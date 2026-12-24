> **Pre-Alpha.** This page describes behavior that may change.

Ze can act as a Linux MPLS label-switching router (LSR). BGP labeled-unicast routes (RFC 8277) received from peers are programmed into the kernel MPLS FIB as label-push entries via netlink lwtunnel, so Ze forwards labeled traffic without VPP.

## Kernel MPLS forwarding

Labels are validated as 20-bit values, and the label stack is limited to 16 entries deep. The dataplane is owned by a single producer: `fib-kernel` under `interface { backend kernel; }`, or `fib-vpp` under `interface { backend vpp; }` (see [On VPP](#on-vpp)).

All table-0 MPLS ingress label pushes flow through the unified Loc-RIB and `sysrib` under single-writer administrative-distance selection, rather than bypassing `sysrib` on `mpls-fib`:

- **BGP labeled-unicast (SAFI 4)** routes arbitrate in the same unicast Loc-RIB table as SAFI 1 routes, so a better-ranked BGP labeled-unicast route wins cleanly against OSPF, IS-IS, static, RSVP-TE, and LDP bindings.
- **OSPF Segment Routing** attaches outgoing Prefix-SID labels to OSPF's own routes in the Loc-RIB.
- **RSVP-TE** ingress LSPs compete under `rib { distance { rsvp-te } }` (default `100`), carrying path MTU to Linux `RTAX_MTU` and omitting Implicit NULL label 3 on the wire.
- **LDP** publishes remote FEC-to-label bindings so `sysrib` decorates unlabeled winning OSPF, IS-IS, and static unicast routes whose resolved next hop matches the advertising LDP peer (never overwriting connected, BGP, RSVP-TE, or already-labeled routes).

The direct `mpls-fib` bus carries only `AF_MPLS` transit swap/pop entries and RSVP-TE private-table facility-backup bypasses; table-0 pushes on that channel are refused. `fib-kernel` persists `AF_MPLS` in-label ownership in Ze's state store so restarts with `flush-on-stop false` reclaim attributed labels without `EEXIST` and sweep dropped labels after `sweep-delay`, while `flush-on-stop true` flushes all Ze-owned `AF_MPLS` labels on stop.

### BGP labeled-unicast to the kernel

BGP labeled-unicast routes (RFC 8277) received from peers carry an MPLS label per prefix. They compete in the same unicast Loc-RIB table as SAFI 1 routes, and when selected `fib-kernel` programs each into the Linux MPLS FIB as a label-push entry over the resolved next-hop (an IP route plus the label, via netlink lwtunnel), so Ze forwards labeled traffic without VPP. See [Labeled Unicast](bgp-nlri-labeled) for the BGP family that feeds these labels.

## Enabling MPLS

MPLS label processing is per-interface. Enable it on each interface that should accept labeled packets:

```text
interface {
    ethernet eth0 {
        unit 0 {
            mpls {
                enabled true
            }
        }
    }
}
```

This sets `net.mpls.conf.eth0.input=1`. The global label-table size is the `net.mpls.platform_labels` sysctl. Its kernel default is 0, which disables MPLS entirely, so ze writes the full 20-bit space (1048575) once, just before it programs its first label. A value you set in the `sysctl {}` block is never overwritten: only a table reading exactly 0 is repaired.

The Linux kernel needs MPLS support (`mpls_router` and `mpls_iptunnel`, as modules or built in). Ze probes for the AF_MPLS table rather than the module list, because a built-in kernel lists no module.

| Probe result | What happens |
|---|---|
| `/proc/sys/net/mpls/platform_labels` missing while the config asks the kernel FIB to forward MPLS | `doctor-mpls-unavailable` at error severity. `ze` refuses to start and `ze config validate` fails. There is no override: advertising label forwarding the kernel cannot do would blackhole traffic. |
| The probe could not be read | `doctor-mpls-unknown` at warning severity, and ze starts. |

RSVP-TE transit routes carry the LSP's path MTU only on a kernel with `CONFIG_MPLS_IP_MTU`, which Ze's appliance kernel adds. On a stock kernel Ze still installs every transit swap and pop without the MTU, so the LSP comes up and forwards, but an oversized labeled packet is dropped rather than fragmented or answered with ICMP (Linux limitation `LL-MPLS-FORWARD-NO-PMTU`). The daemon logs this once, and `ze doctor` reports `doctor-mpls-transit-mtu-unenforced` at warning severity; neither refuses a start.

A VPP or P4 FIB backend is never judged on the kernel's AF_MPLS table. The requirement belongs to `fib-kernel`, the plugin that programs kernel labels. LDP and RSVP-TE load it under `interface { backend kernel; }` with no `fib { }` block, and a `fib { kernel { } }` block loads it too.

**Label TTL.** The sysctl `net.mpls.ip_ttl_propagate 0` is refused in the `sysctl {}` block: with it, Linux writes `net.mpls.default_ttl` into every label Ze pushes instead of the packet's IP TTL, which RFC 3032 Section 2.4.3 forbids. Leave the key unset (the kernel default is 1) or set it to 1. A value written outside Ze is caught too: while MPLS is in use on the kernel FIB, `ze doctor` reads the key and reports `0` as `doctor-mpls-ttl-propagate-off` (error, with the sysctl command that fixes it), and an unreadable or unexpected value as `doctor-mpls-ttl-propagate-unknown` (warning).

### On VPP

VPP works, but it is not supported in the first release.

On `interface { backend vpp; }`, `fib-vpp` programs the LDP and RSVP-TE swap and pop entries into VPP's MPLS table 0, and `mpls { enabled true; }` on a unit enables MPLS input on the VPP interface instead of only writing the sysctl. Each entry is installed twice, once per value of the S bit, so `show mpls fib` in `vppctl` lists each label as `eos` and `neos`. A pop imposes the Implicit NULL label; an egress pop with no next hop looks the packet up in the IP table of its FEC's family. Labels are pushed in uniform mode, so the label TTL is copied from the IP TTL. VPP has no per-route MTU, so labeled frames are bounded by the interface MTU (fib-vpp warns once), and an RSVP-TE facility-backup push into a private table is refused, because VPP has no packet-mark context. See [VPP](vpp#mpls-label-programming).

## Inspecting the forwarding table

```text
ze show mpls forwarding                          # all installed MPLS entries
ze cli -c "show mpls forwarding | first 500"     # cap the response size
```

Each row reports the incoming label (`in-label`) or destination prefix (`fec`), the `operation` (`push`, `swap`, or `pop`), any outgoing `out-labels`, the `next-hop`, and the egress `device`. On the kernel data plane a `push` row also names the route table of its prefix in `table-id`, 254 for the main table. `| first <n>` caps the number of rows returned. The command reads the selected data plane: the kernel AF_MPLS table and labeled IP routes under `backend kernel`, and VPP MPLS table 0 plus VPP's labeled IP routes, in the same row format, under `backend vpp`. When VPP does not answer, the command fails and names `ze doctor`. It never answers an empty table.

## Metrics

| Metric | Meaning |
|--------|---------|
| `ze_fibkernel_mpls_routes_installed` | Current MPLS labeled-route count. |
| `ze_fibkernel_mpls_installs_total` | MPLS routes successfully programmed. |

## Label distribution

Two label-distribution protocols are available (both experimental):

- **LDP** (RFC 5036) for IGP-shortest-path label distribution.
- **RSVP-TE** (RFC 3209) for traffic-engineered explicit-path LSPs with bandwidth reservation, including RFC 4090 facility-backup fast reroute. See [RSVP-TE](rsvp-te).

### LDP

LDP implements UDP multicast Hello discovery, a TCP session FSM, and a label information base of FEC-to-label bindings.

```text
ldp {
    lsr-id 10.0.0.1
    transport-address 10.0.0.1
    interfaces eth0
    interfaces eth1
}
```

| Field | Meaning |
|-------|---------|
| `lsr-id` | This router's LSR identifier (IPv4 address format). |
| `transport-address` | Address advertised for the LDP TCP session. |
| `interfaces` | One entry per interface on which LDP Hello discovery runs (repeat the leaf for each interface). |
| `hello-interval` / `hello-hold-time` | Optional Hello timers (defaults 5s / 15s). |
| `keepalive-time` | KeepAlive Time proposed in each new session's Initialization, 1..65535 seconds, default 60. |
| `hop-count-max` | Largest Hop Count TLV value a Label Mapping may carry, 1..255, default 254. |

**KeepAlive.** The two LSRs keep the lower of their proposals (RFC 5036 section 3.5.3). Ze sends a KeepAlive every third of the negotiated value. When no PDU arrives within the negotiated value, Ze sends the peer a KeepAlive Timer Expired Notification, then closes the session. The value is negotiated once, so a change applies to sessions that open afterwards. A peer proposing a KeepAlive Time of 0 is refused with the Session Rejected/Bad KeepAlive Time Notification (section 3.9) and the connection is closed; a peer proposing a protocol version other than 1 gets the Bad Protocol Version Notification.

**Initialization.** During initialization `OPENSENT` accepts only an Initialization message and `OPENREC` accepts only a KeepAlive. Any other message, a Notification included, triggers a Shutdown Notification and ends the transport session before its body is applied. The Initialization PDU's LSR ID and label-space ID must match the Hello adjacency that opened the session; a mismatch receives Session Rejected/No Hello.

**Loop detection.** A Label Mapping whose Hop Count exceeds `hop-count-max` is answered with a Loop Detected Notification and not used (RFC 5036 section 3.4.4.1).

**Session setup backoff.** A setup attempt that fails before the session is operational (an Initialization NAK'd by either side, a transport closed during the exchange, a refused TCP connect) delays the next attempt by 15 seconds, doubling on each further failure up to 2 minutes (RFC 5036 section 2.5.3). A session that reaches operational, or the adjacency expiring, clears the backoff. The Hello is the tick, so an adjacency that stops sending Hellos retries nothing.

Inspect LDP state with `show ldp neighbor` (session state, transport address) and `show ldp binding` (FEC-to-label bindings). A label binding learned from a neighbor is published to `sysrib`, which decorates unlabeled winning OSPF, IS-IS, and static unicast routes whose resolved next hop matches the advertising LDP peer (in the kernel MPLS FIB under `interface { backend kernel; }` and in VPP under `backend vpp`). Transit swap and pop entries emit on `mpls-fib`.

With the LDP log at info (`environment { log { ldp info } }`), Ze logs `ldp: session operational` with the peer address when a session reaches OPERATIONAL. When a session ends without Ze stopping it (peer close, fatal Notification, KeepAlive expiry, or an unacceptable message), Ze logs a WARN with the peer, cause, and fix (`ze show ldp neighbor`) under `doctor-ldp-session-ended` and raises an error event visible in `ze show errors` and `ze doctor`.

LDP binds UDP/TCP port 646. `ze doctor` warns (`doctor-ldp-port-unavailable`) when the port cannot be bound: it needs `CAP_NET_BIND_SERVICE` or root, or the port is already in use.

## Status

LDP and RSVP-TE are experimental. Both work in the control plane: table-0 ingress label pushes arbitrate through the unified Loc-RIB and `sysrib`, while transit swap/pop entries and RSVP-TE private-table facility-backup bypasses emit on the `mpls-fib` bus. Ze-to-Ze fast reroute is covered by an in-memory fabric test, and cross-vendor RSVP-TE interop runs against freeRouter in the Docker suite `./le test integration interop-rsvpte` (see [RSVP-TE](rsvp-te)). Open gaps: RSVP message validation, RFC 4090 one-to-one backup, and interop with RSVP-TE implementations other than freeRouter. Use for evaluation, not production forwarding.

LDP and RSVP-TE compile out with the `ze_ldp` and `ze_rsvpte` build tags (on by default; a build without them rejects `ldp {}` and `rsvp-te {}` as unknown). The `show mpls` operational surface compiles out with `ze_mpls`; kernel MPLS forwarding itself stays.

## See also

- [RSVP-TE](rsvp-te) for traffic-engineered explicit-path LSPs.
- [FIB](fib) for the route-installation pipeline.
- [Kernel FIB](fib-kernel) for the netlink backend that owns the kernel FIB.
- [Labeled Unicast](bgp-nlri-labeled) for the BGP family that feeds MPLS labels.
- [VPP Data Plane](vpp) for MPLS forwarding on the VPP dataplane.
- [sysctl](sysctl) for tuning `net.mpls.*`.

> Adapted from [main/docs/guide/mpls.md](https://github.com/ze-software/ze/blob/main/docs/guide/mpls.md).
