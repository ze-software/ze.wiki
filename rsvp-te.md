> **Pre-Alpha.** This page describes behavior that may change.

RSVP-TE (RFC 3209, on top of RFC 2205 RSVP) signals explicitly-routed MPLS LSP tunnels with bandwidth reservation. It runs directly over IP as protocol 46 and requires `CAP_NET_RAW`.

## Status

Experimental. The engine emits push/swap/pop entries on the `mpls-fib` event bus, and under `interface { backend kernel; }` `fib-kernel` installs IP routes with labels for push and AF_MPLS routes for swap/pop; under `backend vpp` (which works, but is not supported in the first release) `fib-vpp` installs them in VPP, which has no form for a facility-backup push (see [VPP](vpp#mpls-label-programming)). A native Linux carrier exercises those paths end to end with three Ze daemons. Independent-peer coverage is freeRouter only, in the Docker suite `./le test integration interop-rsvpte` (see Test carriers below). Neither establishes complete RFC conformance. Use for evaluation, not production forwarding.

## Configuration

```text
rsvp-te {
    router-id 10.0.0.1

    interface eth0 {
        max-bandwidth            10e9
        max-reservable-bandwidth 8e9
        address                  10.0.0.4/30
    }

    tunnel to-egress {
        destination 10.0.0.9
        tunnel-id   1
        bandwidth   1e9
        explicit-route 1 {
            address 10.0.0.5/32
        }
        explicit-route 2 {
            address 10.0.0.9/32
        }
        fast-reroute {
            backup          facility
            node-protection false
        }
    }

    bypass around-eth0 {
        merge-point 10.0.0.5
        explicit-route 1 {
            address 10.1.0.5/32
        }
    }
}
```

| Field | Meaning |
|-------|---------|
| `router-id` | Identifies this LSR and sets the SESSION extended-tunnel-id. RESV replies are sourced from an IPv4 address on the outgoing interface. A commit that changes it is not applied: the running value is kept with a warning, and a restart is needed. |
| `interface` | Per-link `max-bandwidth` / `max-reservable-bandwidth` used by admission control. |
| `address` | The local link prefix (e.g. `10.0.0.4/30`). Lets admission map an LSP to this interface when more than one is configured: the neighbor's address is matched against each interface's prefix. Optional with a single interface. An interface without it is not admission-enforced in a multi-interface config (a startup warning lists how many). |
| `tunnel` | An ingress (head-end) LSP. Each `explicit-route <index>` names a hop `address` (IPv4 prefix) from this node toward the `destination` (the egress tunnel endpoint); `type strict\|loose` defaults to strict. |
| `fast-reroute` (on a tunnel) | Request RFC 4090 local protection. `backup` is `facility` (one bypass protects many LSPs, the default) or `one-to-one`; `node-protection true` asks for a backup around the next node (not just the next link); `bandwidth-protection` and `hop-limit` (default 16) tune the backup. Presence of the container enables protection. |
| `bypass` | A facility-backup bypass LSP from this node (a Point of Local Repair) to a `merge-point` along an `explicit-route` that avoids the protected resource. ze has no IGP/CSPF, so bypass paths are explicit. `node-protection true` marks a bypass that merges at a next-next hop. |
| `refresh-period` | How often PATH and RESV are re-sent, 1..65535 s, default 30. Advertised in TIME_VALUES, from which a neighbour derives the lifetime of the state Ze created (RFC 2205 Section 3.7). |
| `refresh-multiplier` | Missed refreshes before state expires, 1..255, default 3 (90 s at the defaults). Expiry releases the bandwidth, the MPLS forwarding entry and the label, then emits `lsp-down`. A reservation no RESV refreshed expires the same way while its PATH state stays: a transit then sends a ResvTear upstream. |
| `setup-priority` / `hold-priority` (on a tunnel) | RSVP setup/hold priority (0 = highest, default 7). |

### Reservation policy

`reservation-policy` decides which reservations this router admits, by sender and endpoint IPv4 address. Ze reads the rules in ascending index order and the first match decides. When none matches, `default-action` applies, which is `permit` unless you change it.

```text
policy {
    address-group pe {
        cidr [ 10.0.0.0/30 ];
    }
}
rsvp-te {
    reservation-policy {
        default-action permit;
        rule 10 {
            sender-prefix @pe;
            endpoint-prefix 10.0.0.9/32;
            action deny;
        }
    }
}
```

`sender-prefix` and `endpoint-prefix` each take an IPv4 prefix, a host address, `@<name>` for a static `policy address-group`, or `none`. A side you leave out matches any address, and `none` matches nobody. A value with IPv6 members only is refused, and so is a group filled from a live source (`dns`, `url`, `country`, `dynamic`). An edit to a group the policy names takes effect on reload. A bad policy is refused at commit, reload and `ze config validate`; at start it leaves RSVP-TE alone off, reported as `doctor-service-not-started`.

## How signaling works

1. **Ingress** sends a PATH along the ERO toward the egress.
2. **Transit** nodes consume their own ERO hop, relay the PATH downstream, and on the returning RESV allocate a local label, program a swap, and relay the RESV upstream.
3. **Egress** allocates a label and returns a RESV.
4. **Ingress** records the downstream label and the LSP comes up.
5. Soft-state is maintained by periodic PATH refresh; `PathTear` removes it.

A PATH, `PathTear` or `ResvConf` for another node whose IP TTL has run out is dropped and logged, and `ze doctor` reports `doctor-rsvpte-ttl-exhausted`: the path loops, or it is longer than the sender's TTL allows.

Admission control reserves the requested bandwidth per interface. A RESV that exceeds the available bandwidth is answered with a `ResvErr` (admission-control failure).

### Message validation

Every received message is checked against the RFC 2205 Section 3.1 grammar: an object written without brackets is mandatory. A PATH or RESV missing SESSION, RSVP_HOP or TIME_VALUES (or, for RESV, STYLE) is dropped and logged, with no PathErr or ResvErr sent, as RFC 2205 Appendix B directs. A PATH with no SENDER_TSPEC is dropped rather than admitted at zero bandwidth (Section 3.1.3). A NULL object (Class-Num 0) is recognised and ignored rather than rejected. A RESV names its sender with FILTER_SPEC (Class-Num 10, C-Type 7), as RFC 2205 Section 3.1.4 and RFC 3209 Section 3 require; Ze still decodes both forms on receipt. Make-before-break reroute signals a replacement LSP (new LSP-ID, SHARED-EXPLICIT style) and tears the old one down only once the new one is up.

## Fast Reroute (RFC 4090)

Fast Reroute pre-signals a backup so an LSP survives a link or node failure with local repair instead of waiting for the head-end to re-signal from scratch. ze implements **facility backup** (one bypass LSP protects every LSP crossing a resource):

1. A tunnel with `fast-reroute` sends a PATH carrying a `FAST_REROUTE` object and a `SESSION_ATTRIBUTE` with "local protection desired" set.
2. A transit node that can protect the next resource (a **Point of Local Repair**) selects a configured `bypass` whose `merge-point` is the next hop (link protection) or the next-next hop (node protection), arms it, and records "local protection available" in its RESV `RECORD_ROUTE`.
3. On a link failure the PLR redirects the protected LSP onto the bypass by pushing the bypass label over the protected label (a 2-label stack) and forwarding via the bypass next hop, within the link-down event handling and with no re-signaling round trip. It records "local protection in use".
4. Where an upstream hop exists, the PLR sends a `PathErr` "Notify" (code 25, value 3 "Tunnel locally repaired") toward the head-end and **keeps the LSP up** (it does not tear it down). For node protection it pushes the next-next hop's recorded label (label recording is requested automatically).
5. The head-end re-optimizes onto a fresh path (make-before-break) and tears the locally-repaired LSP once the replacement is up.

Without a usable bypass, Ze withdraws the affected LSP: transit and egress nodes send `PathErr` to a known upstream hop, and the ingress publishes a local path-error event. One-to-one (detour) backup is tracked separately and not yet implemented.

## Dataplane

The signaling engine does not touch the kernel directly. It emits push/swap/pop forwarding entries on the `mpls-fib` event bus, and `fib-kernel` programs them (IP route plus label for push, AF_MPLS routes for swap/pop), keeping `fib-kernel` the single kernel-FIB owner.

## Reload semantics

`rsvp-te` reconciles its tunnel set on reload without restarting the engine:

| Change | Reload behaviour |
|--------|------------------|
| Added tunnel | Signaled (PATH sent along its ERO). |
| Changed ERO / bandwidth | Rerouted make-before-break (new LSP-ID, old torn down once the new one is up). A second change supersedes a pending replacement while the established LSP keeps forwarding. |
| Removed tunnel | Torn down with `PathTear`, including every make-before-break generation, even a replacement still pending. |
| Interface bandwidth | Hot-applied to admission; live reservations are preserved (the link is not opened past `max-reservable-bandwidth` until pre-reload LSPs drain). |
| Removed interface | Stops being serviced and leaves `show rsvp-te interface`; its reservation records are dropped, but the LSPs using it stay up (a withdrawn bandwidth declaration is not a teardown, RFC 2205 Section 2.4). Added back, it accounts from zero until those LSPs drain. |
| `refresh-period` / `refresh-multiplier` | Take effect on the next refresh tick. |
| Bypass set | Reloaded; FRR re-arms against the new bypasses. |
| `router-id` | Restart-class. A configured change is rejected with a WARN and the running value is kept (no split-brain). |

## Test carriers

| Carrier | What it proves |
|---|---|
| `TestRSVPNativeProducer` | Three Ze daemons in private namespaces. Checks installed forwarding state when an LSP reports Up, then sends UDP through the push, swap and pop paths and matches labels on both captured links. Also covers rejected installs, strict and loose paths, two bypass contexts, link-down repair, RESV_CONFIRM, make-before-break, and label removal on withdrawal before soft-state expiry. |
| `./le test integration interop-rsvpte` | Docker suite, no root needed. A Ze transit expands a loose ERO hop, forwards a strict hop and refuses an outside strict hop with PathErr 24/2, and freeRouter parses and relays the PATH, PathErr, ResvErr and ResvTear Ze originates to another Ze node. freeRouter routes each hop without reading the strict bit, so the strict-hop scenarios prove it relays what Ze sends, not that it agrees on strict-hop validation. Two scenarios use a knob of a test-only freeRouter patch. |
| `TestRSVPFreeRouterInterop` | Manual Linux procedure: freeRouter as ingress, Ze as egress, for an IPv4 point-to-point LSP: captured PATH and matching RESV, labelled ICMP replies, and PathTear removing Ze's pop route. It has no recorded pass, and covers no transit, Ze ingress, fast reroute, make-before-break or preemption. |

freeRouter cannot serve as a Ze-ingress oracle: it requires SESSION_ATTRIBUTE on PATH, which Ze sends only when protection is configured, and ADSPEC on PathTear, which Ze omits. freeRouter publishes no stable release, so its source pin (`ZE_SOURCE_COMMIT` in `test/interop-rsvpte/Dockerfile.freertr`) follows upstream master and moves at least monthly with `./le lab pin update dockerfile test/interop-rsvpte/Dockerfile.freertr`; the image build refuses a pin more than a month old. Build and run steps are in the in-tree guide.

## Inspecting LSPs

The RSVP-TE component exposes four introspection commands that report LSP, interface, tunnel, and protection state as JSON, available both under the top-level `show` grammar and as direct plugin commands. The `show` forms proxy to the plugin commands through the dispatcher.

| Command | Reports |
|---------|---------|
| `show rsvp-te lsp` | All LSPs: state, role, bandwidth, in/out labels. |
| `show rsvp-te interface` | Per-interface reserved / available / max bandwidth. |
| `show rsvp-te tunnel` | Configured tunnels and their state. |
| `show rsvp-te fast-reroute` | RFC 4090 protection state: each configured bypass LSP and each protected LSP with its armed bypass and whether protection is available / in use. |

## Metrics

`ze_rsvpte_lsps_active`, `ze_rsvpte_lsps_total`, `ze_rsvpte_path_sent_total`, `ze_rsvpte_path_recv_total`, `ze_rsvpte_resv_sent_total`, `ze_rsvpte_resv_recv_total`, `ze_rsvpte_patherr_recv_total`, `ze_rsvpte_admission_denied_total`, `ze_rsvpte_local_repairs_total`, `ze_rsvpte_protected_lsps`, `ze_rsvpte_bypass_lsps`.

## See also

- [MPLS](mpls) for the kernel MPLS FIB and LDP.
- [FIB](fib) for the route-installation pipeline.
- [Kernel FIB](fib-kernel) for the netlink backend that owns the kernel FIB.

> Adapted from [main/docs/guide/rsvp-te.md](https://github.com/ze-software/ze/blob/main/docs/guide/rsvp-te.md).
