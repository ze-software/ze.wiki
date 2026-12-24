> **Pre-Alpha.** This page describes behavior that may change.

SRv6 (Segment Routing over IPv6) Prefix-SID support (RFC 8669, RFC 9252).

Ze receives BGP routes carrying SRv6 Prefix-SID attributes, extracts SRv6 SIDs, validates them, and programs encapsulation into the FIB. The first release supports Linux kernel FIB programming only. The VPP backend works, but it is post-release and not supported in the first release. Ze operates as an ingress PE: it consumes received SRv6 SIDs and can advertise an explicit Service SID, but it does not allocate egress Service SIDs or install endpoint behaviors.

An external review of the Prefix-SID code found and fixed eight RFC 9252 compliance bugs (see [RFC compliance](#rfc-compliance) for the per-bug list). The wire format is now cross-checked against the RFC byte diagrams, the validator and the SID extractor agree on minimum lengths, and the SID Structure Sub-Sub-TLV is parsed with the correct field layout and length.

## Category

Address families.

## Behaviour

| Feature | Description |
|---------|-------------|
| Attribute parsing | PrefixSID (code 40) stored as opaque bytes; SRv6 SID extracted lazily at best-path time |
| L3/L2 Service TLVs | Types 5 (L3 Service) and 6 (L2 Service) per RFC 9252 Section 3.1 |
| SID extraction | First SRv6 SID Information Sub-TLV (type 1) within the first L3 (type 5) and the first L2 (type 6) Service TLV; a later instance of a type is ignored even when the first holds no valid SID |
| Transposition | SID Structure Sub-Sub-TLV reconstructs full SID from NLRI label bits (VPN/EVPN) |
| Path ineligibility | A path whose Service TLVs leave it no SID valid for its family is excluded: no SID, an invalid SID Structure, a transposition wider than the label field, or any transposition on a family without one |
| SID resolvability | Reconstructed SRv6 Service SID must have a resolving route in Loc-RIB before BGP best-path selection (RFC 9252 Sections 5 and 6), with optional per-peer or per-family `srv6-sid-resolvability` local-policy bypass; `sysrib` keeps a FIB-time guard as defense-in-depth |
| EBGP filtering | PrefixSID from EBGP peers discarded unless `accept-srv6-prefix-sid` is set |
| EBGP propagation | PrefixSID removed from every UPDATE to an EBGP peer unless `propagate-srv6-prefix-sid` is set |
| Validation | Malformed SRv6 Service TLVs trigger treat-as-withdraw (RFC 9252 Section 3.4) |
| Propagation | Label-Index Reserved and Flags are cleared on every transmission on IPv4/IPv6 labeled unicast, relay included; on other families the Label-Index TLV is unrecognized and leaves unchanged. Originator SRGB and unknown TLVs stay byte-identical. A next-hop change removes only the SRv6 Service TLVs (types 5 and 6), the whole attribute only when no TLV remains; the SR domain boundary strips it whole |
| Linux FIB | SEG6 lwtunnel encap via netlink |
| VPP FIB | Single-Service-SID encapsulation policy with a distinct local binding SID (BSID), then per-prefix/table steering; shared policies are removed after their last reference |
| Origination | Static route configuration and `update text` can advertise an explicit Service SID |

## Configuration

EBGP peers require explicit opt-in, in each direction. IBGP peers accept and advertise PrefixSID by default.

```text
bgp {
    router-id 192.0.2.1
    session {
        asn {
            local 65000
        }
    }
    peer pe1 {
        session {
            accept-srv6-prefix-sid true
            propagate-srv6-prefix-sid true
        }
    }
}
```

| Option | Location | Default | Description |
|--------|----------|---------|-------------|
| `accept-srv6-prefix-sid` | `bgp/peer/session` | `false` | Accept PrefixSID attribute from this EBGP peer (RFC 8669 Section 4) |
| `propagate-srv6-prefix-sid` | `bgp/peer/session` | `false` | Advertise PrefixSID attribute to this EBGP peer (RFC 8669 Section 8) |

Set both leaves on an EBGP neighbor that is part of the same SR domain, and leave both unset on every other EBGP neighbor.

No additional configuration is needed for IBGP sessions or Linux FIB programming: a resolvable best-path Service SID selects ingress encapsulation. VPP (post-release, not supported in the first release) also needs an IPv6 underlay route, an encapsulation source and the relevant tables (see VPP below). To choose which SRv6 services a peer receives, use its export filter chain: a route the chain denies is withheld whole.

### Pre-selection SRv6 Service SID resolvability (`srv6-sid-resolvability`)

By default, Ze enforces RFC 9252 Sections 5 and 6 before BGP best-path selection. Every received path carrying a valid SRv6 Service SID must resolve its reconstructed 128-bit Service SID in Loc-RIB to compete for best path. Unresolvable paths stay in Adj-RIB-In, appear in `show rib bgp | hidden` with `"hidden": true` and `"hidden-reason": "srv6-sid-unresolvable"`, increment `ze_rib_srv6_sid_unresolvable_exclusions_total`, and raise `doctor-bgp-srv6-sid-unresolvable` in `show doctor`. They re-enter selection automatically when a covering IPv6 locator route appears.

To bypass BGP pre-selection Service SID resolvability per RFC 9252 Section 5 local policy (for example on a route reflector), configure `srv6-sid-resolvability` at `bgp`, `group`, `peer`, or `group/peer` scope globally or per address family:

```text
bgp {
    router-id 192.0.2.1;
    session {
        asn {
            local 65000;
        }
    }
    group rr-clients {
        srv6-sid-resolvability {
            ignore false;
            family ipv4/mpls-vpn {
                ignore true;
            }
        }
    }
}
```

Precedence is most-specific wins: peer family > peer > group family > group > global `bgp` family > global `bgp` > strict default (`false`). Reload and rollback re-evaluate retained routes immediately. Setting `ignore true` bypasses only the BGP pre-selection Service SID check: `sysrib` still guards single-SID FIB installation as defense-in-depth, and neither RFC 9252 Section 7 SID validity nor RFC 4271 `NEXT_HOP` resolvability is bypassed.

## Data flow

```text
BGP UPDATE with PrefixSID (attr 40)
  |
  v
Wire parser: stores PrefixSID in OtherAttrs (opaque bytes)
  |
  v
RFC 7606 validator: checks TLV structure, rejects malformed
  |
  v
EBGP filter: discards attr 40 unless accept-srv6-prefix-sid is set
  |
  v
RIB pre-selection admission:
  |  isSRv6Ineligible(fam, entry) excludes SRv6 paths with no SID valid for the family (RFC 9252 Section 7)
  |  candidateSRv6SIDResolved checks reconstructed Service SID reachability in Loc-RIB before best-path selection (RFC 9252 Sections 5 and 6)
  |    unresolvable paths stay in Adj-RIB-In (show rib bgp | hidden, show doctor)
  |    srv6-sid-resolvability { ignore true; } may bypass reachability per peer or per family
  |
  v
Best-path emission: storedPathSRv6SID() extracts SID from the winner's OtherAttrs
  |  For VPN/EVPN: applies transposition (label bits -> SID function)
  |
  v
sysrib (defense-in-depth): stores srv6SID on protocolRoute, tracks SID for resolution
  |  Still withholds single-SID FIB emission if SID has no covering route in Loc-RIB
  |  Cascade re-evaluates when SID reachability changes
  |
  v
FIB backend:
  Linux: netlink.SEG6Encap{Mode: encap, Segments: [SID]}
  VPP:   encap policy (local BSID -> [SID]), then per-prefix steering
```

## Transposition (VPN/EVPN)

For SAFI 128 (VPN) and SAFI 70 (EVPN), RFC 9252 Section 3.2.1 specifies that part of the SRv6 SID function bits are encoded in the MPLS label field of the NLRI instead of in the SID Information Sub-TLV. Ze reconstructs the full SID:

1. Extract partial SID from SID Information Sub-TLV
2. Read transposition parameters from SID Structure Sub-Sub-TLV (offset, length)
3. Read label from NLRI (stored as side-data in PeerRIB)
4. OR label bits into SID at the specified bit offset

When Transposition Length is 0, no reconstruction is needed (the full SID is in the Sub-TLV). This is the common case for IPv6 unicast.

## FIB backends

### Linux kernel

Routes with SRv6 SID are installed with SEG6 lightweight tunnel encapsulation:

```text
ip route add <prefix> via <nexthop> encap seg6 mode encap segs <SID>
```

Implemented via `netlink.SEG6Encap` in `buildRichRoute`. A valid SRv6 Service SID selects IPv6 encapsulation even when the NLRI carries labels: those fields can hold transposed SID bits and are not MPLS forwarding labels.

The kernel needs `CONFIG_IPV6_SEG6_LWTUNNEL`. Ze's runtime kernel builds it in and also includes patch 0014 (`CONFIG_IPV6_SEG6_FORWARD_TTL=y`) for inner IPv4 TTL and IPv6 Hop Limit decrement (RFC 8986 Section 5.1) and patch 0015 (`CONFIG_IPV6_SEG6_FORWARD_FRAG=y`) for inner IPv4 fragmentation of forwarded DF-clear IPv4 packets before seg6 encapsulation so emitted outer IPv6+SRH packets fit the egress MTU.

On a stock kernel without patch 0015, oversized DF-clear IPv4 packets are dropped after seg6 encapsulation (`LL-SEG6-HEADEND-NO-DF-CLEAR-FRAG`). `ze doctor` probes kernel capabilities and reports missing or unknown support as warnings without blocking startup: `doctor-srv6-forward-frag-unavailable`, `doctor-srv6-forward-frag-unknown`, `doctor-srv6-forward-ttl-not-decremented`, `doctor-srv6-forward-ttl-unknown`, `doctor-srv6-encap-unavailable`, and `doctor-srv6-encap-unknown`. A kernel without `CONFIG_IPV6_SEG6_LWTUNNEL` refuses route install with `EOPNOTSUPP`.

### VPP (post-release)

The VPP backend works, but it is not supported in the first release (which ships with the Linux kernel dataplane).

VPP creates an encapsulation policy before steering a prefix into it. The policy uses a distinct local binding SID (BSID), picked at random from `fd00::/8`, never the advertised egress Service SID. `fib vpp table-id` selects the policy and outer IPv6 lookup table for every route, and Ze refuses an SRv6 route whose VPP table does not exist. SRv6 steering takes precedence over both MPLS and plain routes in the VPP dispatch logic.

- **Ownership is durable** in daemon state. A restore checks confirmed policy contents and steering references before changing anything; foreign or ambiguous live resources fail closed rather than being adopted or deleted.
- **Bounded admission.** At most 4,096 ownership keys across policies, steering and transition records. New growth that cannot fit is refused before mutation; replay and withdrawal of existing keys stay available.
- **No VPP, no writer.** With no VPP connector, or a GoVPP channel that will not open, `fib-vpp` programs nothing and logs `no route is programmed into VPP`. The Connected and Reconnected events retry and replay every route. Meanwhile `show fib vpp` refuses with the cause instead of answering an empty list.
- A managed-VPP reconnect replays requests, but a partial replay is not a complete snapshot and does not withdraw omitted live routes. An external VPP process restart sends no reconnect notification.

## RFC compliance

### RFC 8669 (Prefix-SID Attribute)

| Requirement | Section | Status |
|-------------|---------|--------|
| Attribute code 40, optional transitive | 3 | Implemented |
| TLV format: 1B type + 2B length | 3 | Implemented |
| Unknown TLVs preserved on propagation | 3 | Implemented (opaque forwarding) |
| EBGP: discard unless configured to accept | 4 | Implemented (`accept-srv6-prefix-sid`) |
| Propagation to other ASes explicitly configured | 8 | Implemented (`propagate-srv6-prefix-sid`) |
| Malformed attribute: attribute-discard | 6 | Implemented. On IPv4/IPv6 labeled unicast a Label-Index TLV of a length other than 7, an Originator SRGB TLV of a length other than 2 + 6N (N >= 1), a TLV overrunning the attribute, and trailing octets discard attribute 40; an empty attribute is discarded on every family. Off labeled unicast, types 1 and 3 are unrecognized and kept |
| Invalid attribute (no Label-Index on labeled unicast) | 4.1, 6 | Implemented: attribute-discard on labeled unicast; kept on other families |
| Repeated single-occurrence TLV: all but the first discarded | 6 | Implemented for Label-Index and the SRv6 L3 and L2 Service TLVs, at ingest |
| Label-Index Reserved and Flags cleared on transmit | 3.1 | Implemented on labeled unicast, after export policy, for forwarded and originated routes |
| Originator SRGB propagated unchanged | 3.2 | Implemented |

### RFC 9252 (SRv6 Overlay Services)

| Requirement | Section | Status |
|-------------|---------|--------|
| L3 Service TLV (type 5) | 3.1 | Implemented |
| L2 Service TLV (type 6) | 3.1 | Implemented |
| SID Information Sub-TLV (type 1) | 3.2 | Implemented |
| First SID Sub-TLV preferred | 3.2 SHOULD | Implemented |
| SID Structure Sub-Sub-TLV | 3.2.1 | Implemented |
| Transposition reconstruction | 3.2.1 | Implemented (VPN/EVPN) |
| SID Structure validity | 3.2.1 | Implemented: length other than 6, LBL+LNL+FL+AL above 128 or below Transposition Offset + Length (errata 7817), a zero Transposition Length with a non-zero offset, or a non-zero Argument Length make the SID invalid |
| Transposition only where it applies | 7 | Implemented: a non-zero transposition on IPv6 unicast or labeled unicast leaves the path with no valid SID |
| NH unchanged: preserve TLVs | 3.3 | Implemented. An explicit A-to-A rewrite keeps the Service TLVs |
| NH changed: remove Service TLVs | 3.3 | Implemented. The next hop is compared after export policy, configured rewriting and link-local normalization; a policy-only A-to-B rewrite removes them even with next-hop `auto` or `unchanged`. In a mixed UPDATE the MP_REACH next hop governs |
| Malformed Service TLV: treat-as-withdraw | 3.4 | Implemented |
| Path ineligibility (no valid SID) | 5 | Implemented |
| SID resolvability check | 5, 6 | Implemented before BGP best-path selection (Loc-RIB LPM, optional `srv6-sid-resolvability` bypass, `show rib bgp \| hidden`, `doctor-bgp-srv6-sid-unresolvable`, `ze_rib_srv6_sid_unresolvable_exclusions_total`, plus `sysrib` defense-in-depth) |

### Compliance fixes

An external review found eight RFC compliance bugs. Five were wire-format encoding errors and three were state-machine gaps. All are fixed.

| # | Bug | Fix |
|---|-----|-----|
| 1 | SID Information Sub-TLV emitted 20 bytes | Now 21 bytes: Reserved(1) + SID(16) + Flags(1) + Behavior(2) + Reserved(1) (RFC 9252 Section 3.2) |
| 2 | Endpoint Behavior parsed as uint8 | Parsed as uint16 |
| 3 | Wrong Label-Index TLV field layout | Corrected to the RFC wire diagram |
| 4 | Validator and extractor disagreed on minimum length | Both now require `subLen >= 21` |
| 5 | SID Structure Sub-Sub-TLV length / layout | 6-byte value: LBL + LNL + FL + AL + TransposLen + TransposOffset; any other length now makes the SID invalid |
| 6 | Transposition read low-order label bits | Reads high-order bits using the label field width (20 for VPN, 24 for EVPN), per errata 7652 |
| 7 | Best-change short-circuit ignored the SRv6 SID | SID-only changes now trigger re-emission |
| 8 | sysrib stored `resolvedNH` before the SID resolvability check | Derived state persists only after every gate (NH resolution and SID resolvability) passes |

The `LBL + LNL + FL + AL <= 128` check uses `> 128` per errata 7817.

## Limitations

- **Ingress PE only.** Ze consumes SRv6 SIDs from received routes. It does not allocate egress Service SIDs or install endpoint behaviors; a static route or `update text` can advertise an explicit Service SID. When re-advertising with a changed next-hop, the SRv6 Service TLVs are removed.
- **No SID arguments.** Ze knows no Endpoint Behavior, so it ignores every SID whose structure carries a non-zero Argument Length.
- **No SRv6 capability negotiation.** PrefixSID is optional-transitive, so it propagates without negotiation. Ze does not signal SRv6 support via capabilities.
- **A Service SID is always looked up in the main table**, for a route of any table.
- **No installation without a route to the SID**, even with `srv6-sid-resolvability { ignore true; }`: BGP selects and propagates the route, but Ze does not install it until a route covers the SID.
- **No SRv6 policy.** Ze programs single-SID encapsulation. SRv6 segment lists (multi-hop SR paths) are not supported.

## See also

- [Address Families](address-families)
- [SR-Policy NLRI](bgp-nlri-srpolicy) for the SAFI 73 policy family
- [FIB](fib)
- [MPLS / LDP / RSVP-TE](mpls)
- [RFC Implementation](rfc-implementation)

> Adapted from [main/docs/features/srv6.md](https://github.com/ze-software/ze/blob/main/docs/features/srv6.md).
