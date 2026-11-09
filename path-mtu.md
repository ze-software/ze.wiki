> **Pre-Alpha.** This page describes behavior that may change.

# Path MTU

`show mtu` measures the path MTU to every configured IPsec peer and to a reference address, works out what each tunnel can carry from the transform it actually negotiated, and says whether each XFRM interface is sized correctly. It prints the configuration commands that would fix a tunnel, and changes nothing itself.

`show ping` and `show traceroute` can set the Don't Fragment bit, so an operator can probe a path by hand with the same socket the diagnostic uses.

## show mtu

```text
show mtu [host <address>] [exhaustive] [detail]
```

| Word | Meaning |
|---|---|
| `host <address>` | Measure one IPv4 or IPv6 address instead of the peers and the reference. A name is refused. |
| `exhaustive` | Probe every size on the wire. The kernel's cached path MTU and any value a router reported are both discarded, so a stale or poisoned value cannot reach the answer. Slower. |
| `detail` | Add, per target, every probe size sent and the answer it received. |

A default run:

1. Lists one target per IPsec tunnel: the installed remote while the Child SA is up, else the configured remote when it is an address. An address reached through two tunnels is measured once.
2. Reads the underlay interface the route to the first target leaves by, and its MTU.
3. Measures each target with Don't Fragment probes.
4. Re-measures a target whose IKE SA is up over the SA itself (below).
5. Measures the reference address.
6. Sizes each tunnel, classifies it, and writes the command that corrects it.
7. Advises on the underlay interface, and reports local kernel state.

The answer is one document, so `| json`, `| yaml` and `| table` render the same data. Every key is kebab-case, and a key that nobody computed is absent rather than zero.

### Confirming a figure over IKE

ICMP probing is only as good as the ICMP errors that come back, and a firewall that eats them makes a path look larger than it is. For a tunnel whose IKE SA is up, Ze sends a padded probe inside the IKE SA, which the far end has to decrypt and authenticate to answer. A reply proves the path carries that size whole. The figure then replaces the ICMP one only when IKE refuted it.

Each measurement row names its `prober`: `icmp`, or `ike` when the live SA confirmed or measured the figure, and `ike-confirmed` gives the size the padded exchange proved. When the IKE prober declines (no engine, a failed exchange, the exchange budget), the ICMP figure stays and `ike-declined` says why.

### Tunnel sizing

The ESP overhead is derived from the Child SA as installed: the outer header (20 octets for an IPv4 endpoint, 40 for IPv6), 8 more when the SA is UDP-encapsulated, the ESP header, the cipher's IV, ICV and block, and the 2-octet trailer. Nothing is assumed from the configuration, and the sizes come from the same cipher metadata that decides which ESP transforms the config accepts, so MTU advice and config admission cover the same set.

| Cipher | IV | ICV | Alignment block |
|---|---|---|---|
| AES-GCM | 8 | 16 | 4 |
| ChaCha20-Poly1305 | 8 | 16 | 4 |
| AES-CBC | 16 | integrity MAC | 16 |
| 3DES | 8 | integrity MAC | 8 |
| NULL (integrity only) | none | integrity MAC | 4 |

The integrity MAC is truncated to 12, 16, 24 or 32 octets for HMAC-SHA-1, -256, -384 and -512. ChaCha20's four-byte salt belongs to the SA's key material and is not counted. A transform with no installable ESP framing (AES-CCM, for example), or one the engine could not resolve, is reported as not sized, never computed from a default.

| Figure | Meaning |
|---|---|
| `ceiling` | The largest inner packet the path carries through this tunnel |
| `recommended` | The ceiling less a 32-octet margin, aligned to the cipher block. Absent when it would fall below 1280 for inner IPv6 or 576 for inner IPv4 |
| `mss` | The TCP MSS that follows from the recommended MTU |

A tunnel is classified against its interface's current MTU, first match wins:

| Verdict | Condition | Command |
|---|---|---|
| `down` | The interface or the Child SA is down | none |
| `no-usable-mtu` | No recommended value exists | none |
| `oversized` | Current MTU is above the ceiling | `set interface xfrm <name> mtu <recommended>` |
| `tight` | Current MTU is within 32 octets of the ceiling | the same |
| `under-utilized` | Current MTU differs from the recommended one | the same |
| `ok` | Otherwise | none |

The run's own `verdict` is `action-needed` for any `oversized` or `no-usable-mtu` tunnel, or a fault note such as a fragmentation failure counter; `check` for any `tight` or `down` tunnel; `no-tunnels` when there are none; and `ok` otherwise.

A tunnel is not sized when it is policy-based (`if-id 0`), when no XFRM interface carries its `if-id`, when the child holds no traffic selector, or when no peer path was measured.

### The reference address

The reference is an address outside the tunnels. It tells a clamped access circuit from a clamped peer path: if it measures the full interface MTU the circuit is not clamped, and if it measures the same as the peers the whole circuit is.

```text
environment {
    mtu {
        reference-address 1.1.1.1;
    }
}
```

The leaf has no default, because a fixed public address is unreachable from a host with no internet access. The reference is chosen in this order:

| Order | Source |
|-------|--------|
| 1 | The `reference-address` leaf, or the environment key `ze.mtu.reference-address`, which wins over it |
| 2 | The first `system { name-server }` of the running config: an address the operator configured and the host must already reach |
| 3 | Neither: a default run is refused before any probe, naming both leaves to set |

Only a default run needs the reference: `show mtu host <address>` is never refused for want of one.

| Underlay advice | When | Command |
|---|---|---|
| `not-clamped` | The reference measured at least the interface MTU | none: lowering the interface costs every other destination |
| `circuit-clamped` | The reference measured the same as the tightest peer | `set interface <kind> <name> mtu <reference>` |
| `two-clamps` | Otherwise, with a reference answer | `set interface <kind> <name> mtu <smaller of the two>`, to confirm with a third address |
| `at-standard`, `capped-by-interface`, `undecidable`, `unreadable` | The interface already sets the limit, or no reference answered | none |

### Local state

Beside the measurements, `show mtu` reports the fragmentation counters since boot (a non-zero `IpFragFails` is a fault: a PMTU blackhole in progress), the `net.ipv4.tcp_mtu_probing` sysctl, and whether the kernel's cached path MTU for a target disagrees with the measurement. `ze doctor` runs the check `mtu-local-state`, which warns with `doctor-mtu-local-state` when either the counters or the sysctl cannot be read.

## Don't Fragment on ping and traceroute

`show ping`, `show traceroute`, `resolve ping` and `resolve traceroute` take `do-not-fragment <mode>`:

| Mode | Behavior |
|---|---|
| `honor-cache` | Sets the DF bit and honors the kernel's cached path MTU: a probe larger than the cached value is refused at send time, and a router's Fragmentation Needed answer updates the cache. |
| `bypass-cache` | Sets the DF bit and ignores the cached value, so the probe goes on the wire at full size and the path answers for itself. This is how `tracepath` measures. |
| absent | The kernel fragments a probe larger than the path, as before the keyword existed. |

In both DF modes Ze reads the reported next-hop MTU back off the socket's error queue. A zero value, which RFC 1191 makes an old router's signal, and an IPv6 value below 1280 are treated as no value.

## Probes without privilege

Every probe opens its ICMP socket through one constructor. When the raw socket is refused (`EPERM` or `EACCES`, for example without `CAP_NET_RAW`), Ze opens Linux's unprivileged ICMP datagram socket instead. If that is refused as well, the error names both remedies: grant `CAP_NET_RAW`, or widen `net.ipv4.ping_group_range`.

## Interop

The strongSwan scenarios `mtu-tunnel-sizing-strongswan`, `mtu-negotiated-transform`, `mtu-nat-installed-endpoint` and `ike-padded-probe-strongswan` check the sizing, the transform-derived overhead, a NAT-installed endpoint and the padded IKE probe against a real peer.

## See also

- [IPsec](ipsec) for the tunnels `show mtu` sizes.
- [Interfaces: XFRM](configuration-interfaces#xfrm-interfaces) for the interface the commands set.
- [Command Reference](command-reference) for the full command list.

> Adapted from [main/docs/architecture/diagnostics/path-mtu.md](https://github.com/ze-software/ze/blob/main/docs/architecture/diagnostics/path-mtu.md) and [main/docs/architecture/diagnostics/active-probes.md](https://github.com/ze-software/ze/blob/main/docs/architecture/diagnostics/active-probes.md).
