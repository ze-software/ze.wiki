> **Pre-Alpha.** This page describes behavior that may change.

Class-of-Service (CoS) in Ze maps the 3-bit IEEE 802.1p Priority Code Point (PCP) in 802.1Q VLAN headers to internal priorities and back. The feature has two layers: named profiles defined under `class-of-service`, and per-interface or per-unit bindings that reference those profiles.

The `cos` plugin owns this surface. Removing the plugin removes all QoS configuration from interfaces.

A commit first verifies the candidate profiles without touching the running set, then installs them in one step, so a refused commit or a `show config validation` run never changes the profiles RADIUS and `show class-of-service` read. Interface units resolve their profile against the same candidate.

## Named profiles

Profiles live under `class-of-service { ieee-802.1p { ... } }`. Each profile defines an ingress map (PCP to priority) and an egress map (priority to PCP). PCP and priority values are 0 through 7.

```text
class-of-service {
    ieee-802.1p voip {
        ingress {
            pcp 5 { priority 7; }
            pcp 0 { priority 0; }
        }
        egress {
            priority 7 { pcp 5; }
            priority 0 { pcp 0; }
        }
    }
}
```

Unmapped PCP values keep priority 0 on ingress. Unmapped priorities are sent with PCP 0 on egress.

## Interface binding

The `class-of-service` leaf, and the inline maps below, are available on `ethernet`, `dummy`, `veth`, `bridge`, and `bond` interfaces and on their units. Reference a profile on an interface to apply it to all VLAN units on that interface. The profile must exist: this example uses the `voip` profile above, and a commit that names an unknown one is refused.

```text
interface {
    ethernet eth0 {
        class-of-service voip;
        unit 0 {
            vlan-id 100;
        }
        unit mgmt {
            vlan-id 200;
            class-of-service none;
        }
    }
}
```

All units inherit the interface-level profile. A unit can override it with a different profile name, or opt out entirely with `none`.

## Inline QoS maps

Instead of referencing a named profile, a unit can define its maps inline. Inline maps and a profile reference are mutually exclusive on the same unit, and inline maps need the unit's `vlan-id`.

```text
interface {
    ethernet eth0 {
        unit 0 {
            vlan-id 100;
            ingress-qos-map 5 { priority 7; }
            egress-qos-map 7 { pcp 5; }
        }
    }
}
```

Inline maps belong to the interface schema, on Ethernet, dummy, veth, bridge and bond units, so they keep working in a build without the `cos` plugin. Named profiles need the plugin: in a build without it, a unit that references a profile is refused at verify, naming the profile and the missing plugin. A unit with no reference, or with `class-of-service none` overriding its parent's reference, still works without the plugin.

## Dynamic per-subscriber CoS via RADIUS

For L2TP/PPPoE subscribers, the CoS profile can be assigned dynamically at session establishment through RADIUS attributes:

| Source | Attribute | Format |
|---|---|---|
| Filter-Id (11) | `cos:<profile-name>` | Selects a named 802.1p profile for the subscriber's access VLAN |
| Cisco-AVPair (vendor 9) | `subscriber:sub-qos-policy-in`, `subscriber:sub-qos-policy-out` | CoS profile name |
| Juniper ERX (vendor 4874) | Ingress-Policy-Name, Egress-Policy-Name | CoS profile name |
| Nokia (vendor 6527) | Alc-Subscriber-QoS-Override | CoS profile name |
| Huawei (vendor 2011) | HW-Subscriber-QoS-Profile | CoS profile name |
| MikroTik (vendor 14988) | Mikrotik-Rate-Limit | Shaper rate extraction (not CoS profile) |

Ze `cos:` Filter-Id takes priority over vendor-specific attributes. Unknown vendor IDs are silently ignored.

A rate that the RADIUS server writes into a Filter-Id or a MikroTik Rate-Limit is checked before it is scaled by its suffix. A value too large to count in bits per second is refused instead of wrapping round to a smaller, plausible rate, and the L2TP shaper then keeps its configured default rate for that session.

The profile is applied on session-up. Mid-session CoA (Change of Authorization) updates are supported: a new `cos:` Filter-Id in a CoA message switches the active profile. On session-down, the subscriber's QoS state reverts.

Dynamic per-subscriber CoS needs `cos` to run as an internal plugin. Started as an external process it logs a warning: static profiles and `show class-of-service` still work, but session-driven map updates do not apply. The subscriber part exists only in builds that carry L2TP (`ze_l2tp`).

| Metric | Counts |
|---|---|
| `ze_cos_dynamic_applied` | Dynamic profiles applied on session-up |
| `ze_cos_dynamic_reverted` | Dynamic profiles reverted on session-down |
| `ze_cos_dynamic_coa_changed` | Dynamic profiles changed by CoA |

## VPP support

VPP works, but it is post-release and is not supported in the first release. The first release supports the Linux kernel data plane.

When the VPP interface backend is active, CoS maps are applied through the VPP `qos-record` (ingress) and `qos-mark` (egress) APIs instead of netlink VLAN QoS map ioctls.

## CLI

```bash
show class-of-service                         # List all registered profiles with their maps
show subscriber                               # Brief listing includes the CoS profile when the cos plugin is loaded
show subscriber | limit id <id> | extensive   # Detail includes the CoS profile and its maps
request class-of-service cleanup              # Retry retained failed per-subscriber CoS cleanup once
```

`request class-of-service cleanup` takes no arguments and retries retained failed per-subscriber CoS cleanup once using each original access owner. It returns `attempted` and `recovered` counts, and it leaves live subscribers and active transaction tokens untouched. If any cleanup fails, the command reports the counts and an operator error with the fix command, while keeping confirmed native work from repeating.

## See also

- [Interfaces](configuration-interfaces) for the interface configuration surface.
- [L2TP/PPP](l2tp) for the subscriber session model and RADIUS integration.
- [Plugins](plugins) for the plugin catalogue.
- [Traffic Control](traffic-control) for per-interface queueing disciplines.

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
