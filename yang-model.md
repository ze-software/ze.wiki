> **Pre-Alpha.** This page describes behavior that may change.

Every field in Ze comes from a YANG schema. The CLI prompts, the web UI forms, the REST API URLs, the MCP tool signatures, the validation error messages, and the tab completion candidates all derive from the same schemas. Changing a schema updates every surface at once. This page covers how to read the schemas, how to map them to config paths, and what happens when validation fails.

## Where the schemas live

The schemas are split between the engine and the plugins.

**Engine schemas.** Each top-level container lives in its own component directory: BGP at `internal/component/bgp/yang/`, system at `internal/component/config/system/yang/`, environment at `internal/component/hub/yang/`, telemetry at `internal/component/telemetry/yang/`. These define the top-level containers (`bgp`, `system`, `environment`, `telemetry`), the ze-specific extensions (`ze:required`, `ze:suggest`, `ze:decorate`), and the cross-cutting types.

**Subsystem schemas.** Each subsystem has its own `yang/` directory. The BGP subsystem has one under `main/internal/component/bgp/yang/`, and each BGP plugin has its own under `main/internal/component/bgp/plugins/<plugin>/yang/`. Interface management has one under `main/internal/component/iface/yang/`. The web UI has one. The system block has one.

**Build-time compiled schemas and external plugins.** Built-in YANG modules compile and validate at build time into generated Go registrations rather than being parsed from text at every startup. On an Apple M4 Max, moving built-in schema compilation to build time reduced median daemon time-to-ready from 169 ms to 140 ms (increasing binary size by 11.4 MB). External plugins still supply YANG module text at startup, and Ze compiles and joins those modules against the built-in schema during Stage 1.

## Reading a schema from a running daemon

The fastest way to look at a schema is through `ze schema`, which reads the in-memory schemas directly.

```bash
ze schema list                        # Every registered module
ze schema show ze-bgp-conf            # Full YANG text of a module
ze schema methods ze-bgp-conf         # Every RPC the module declares
ze schema events                      # Every notification type
ze schema handlers                    # Which handler serves which module
ze schema protocol                    # Protocol version and wire format
```

The output of `ze schema show` is the same YANG text that lives in the source file. It cannot go out of sync with the code because it is the same bytes.

## How a YANG path maps to a config path

The YANG path and the config path are the same thing, with minor syntactic adjustments.

```text
YANG:    /bgp/peer[name='upstream']/timer/receive-hold-time
CLI:     bgp peer upstream timer receive-hold-time
File:    bgp { peer upstream { timer { receive-hold-time 180; } } }
URL:     /show/bgp/peer/upstream/timer/receive-hold-time
```

The file format is hierarchical with curly-brace containers. The CLI flattens the path with spaces. The web URL uses slashes. All three resolve to the same YANG node.

When `ze schema show` shows you a `container`, a file-format block is the way to write it: `foo { ... }`. A `list` is the same but keyed, so every entry takes a key: `list peer { key name; }` becomes `peer <name> { ... }` in the file. A `leaf` is a single value: `leaf receive-hold-time { type uint16; }` becomes `receive-hold-time <value>;`.

## List entry order

A `list` reaches a plugin as a JSON object keyed by its key leaf, and that object carries no order. For a list whose evaluation depends on the order the operator wrote it (a first-match-wins filter, a firewall chain, a failover server list), the schema declares `ordered-by user`, and Ze carries the operator's order across to the plugin as a sidecar key beside the list: the list name with an `@` prefix, holding the entry keys in order. A list with one entry carries no sidecar, because one entry needs no order.

A plugin that reads such a list without going through the order-aware reader gets no guaranteed order at all. A list of two or more entries delivered with no sidecar is refused rather than sorted, because sorting a keyed list by name is deterministic but silently replaces the operator's order with the alphabet. See [Plugin development: YANG schema](yang-schema) for how to declare and read an ordered list.

## The ze extensions

Ze adds a small set of YANG extensions on top of the standard types. The ones you will see most are `ze:required`, `ze:suggest`, and `ze:decorate`.

**`ze:required`.** Marks a leaf that must have a value after inheritance is resolved. The BGP peer's `connection/remote/ip`, `session/asn/local`, and `session/asn/remote` all carry this extension. Validation runs at `ze config validate`, at editor commit, and at daemon startup. A missing required field rejects the commit with a message that names the field.

**`ze:suggest`.** Marks a leaf that is not mandatory but should be offered in the web UI creation form with inherited defaults. Used for fields that have a sensible default but that operators typically override per peer.

**`ze:decorate`.** Attaches a decorator to a leaf so the web UI can show enriched display text. AS numbers carry a decorator that looks up the organisation name via Team Cymru DNS, which is why the web UI shows `AS30740 (Exa Networks)` instead of just `30740`. Only a single-valued leaf can carry a decorator. A `ze:decorate` written on a leaf-list is refused when the schema is built, naming the decorator and the path, because the render path reads the decorator off a single-leaf node and would drop it in silence.

## Validation runs everywhere

Every place that touches the config tree runs the same validators. That includes commit on the SSH CLI, save in the web UI, a commit from the REST API, a commit from an MCP tool, `ze config validate` on a file, daemon startup, and SIGHUP reload. There is one set of rules, and it is enforced in one place: the YANG parser and the validators that sit behind it.

**The registered `ze:validate` value validators run at daemon start and on reload.** One walk serves both the offline check and the daemon, so `ze config validate` and `ze start` cannot reach different verdicts on the same file.

A value a registered validator refuses stops the daemon, and fails a SIGHUP reload without touching the running config. There is no override and no force flag. The reload message names the section, the leaf, and the rule:

```text
reload error: reload: config validation failed:
isis: isis/net: "49.0001.00" is not a valid IS-IS NET for isis/net: length 4 octets, want 8..20
```

A refusal never rewrites the config file on disk. Rollback recovery is declined for a validator refusal and kept for a parse failure, so an operator's typo cannot start the daemon on a config they never wrote. A refusal on a leaf that holds a secret prints the error type and not the value.

A missing mandatory field is refused on every surface, including below an absent non-presence container (RFC 7950 Section 7.6.5), in every top-level section the configuration writes. In `bgp`, global inheritance is an explicit exception: a global `router-id` or `session asn local` that every peer resolves counts as present, and a `bgp` section with no `peer` and no `group` needs neither. A mandatory node missing inside a `peer` or `group` entry is still refused.

Validation covers the obvious things (type checks, ranges, regex patterns, enum values, `length` limits) and a few of the less obvious ones. `length` is checked before `pattern`, so an over-long value reports its length rather than a pattern miss. The `ze:required` extension checks for presence after inheritance. Leafrefs check that the referenced value exists. Custom validators (IP address, MAC address, prefix, kernel device name) check format and range. Unknown keys are rejected with a suggestion for the closest valid key.

Standard YANG cardinality is enforced too. A leaf-list declared `min-elements 1` is rejected when it is absent and when it is present but empty, which is what catches a VRRP group configured with no virtual address. Absence is the case worth calling out: goyang never marks a leaf-list mandatory, so the schema walk scans for a min-bounded leaf-list that never appeared rather than relying on the mandatory check.

**Build and vocabulary gates.** If a compiled-in module references a `ze:validate` validator or `ze:reference` source that the binary does not hold, startup refuses with doctor code `doctor-build-registration-unheld` naming the module, extension, name, and schema path. In addition, an enum vocabulary agreement gate (`./le arch enumeration check`) compares Go switches, maps, slices, arrays, and const blocks tagged with `// enumeration: yang <module>/<leaf-path>` against the YANG enumeration values so Go code and YANG schemas cannot drift apart.

## A minimal schema example

```yang
module ze-my-plugin {
    namespace "urn:ze:my-plugin";
    prefix ze-mp;

    container my-plugin {
        description "Configuration for the my-plugin feature";

        leaf enabled {
            type boolean;
            default true;
            description "Turn the plugin on or off";
        }

        list endpoint {
            key "name";
            description "Endpoints this plugin watches";

            leaf name {
                type string { length "1..64"; }
            }

            leaf url {
                type string;
                mandatory true;
            }

            leaf timeout {
                type uint32 { range "1..3600"; }
                default 30;
            }
        }
    }
}
```

The file-format config that validates against this:

```text
my-plugin {
    enabled true;
    endpoint api {
        url     "https://api.example.com";
        timeout 60;
    }
    endpoint backup {
        url "https://backup.example.com";
    }
}
```

The `backup` endpoint uses the `timeout` default of 30 because it does not set its own value.

## When validation fails

A value outside an enumeration, a range, a length or a format is refused with the setting's full path, what the leaf accepts, and the line that fixes it. `ze config validate` prints this for a mistyped value in a file:

```text
line 18: bgp peer peer1 session capability route-refresh: "requre" is not an accepted value (did you mean require?)
route-refresh accepts only these values:
  enable   Advertise the capability; no enforcement
  disable  Do not advertise the capability; no enforcement
  require  Advertise the capability; refuse the session when the peer does not offer it
  refuse   Do not advertise the capability; refuse the session when the peer offers it
fix: route-refresh require;
```

The problem and the reason read the same on every surface. Only the start of the first line and the `fix:` line change: a file gets the line to write, and the editor, the web UI, REST, gRPC and gNMI get a `set` command.

A missing mandatory field names the field and the command that supplies it:

```text
error: load config: config validation failed:
bgp: bgp/router-id: mandatory field "router-id" is missing: the YANG schema marks bgp/router-id mandatory (RFC 7950 Section 7.6.5); add it with `set bgp router-id <value>`
```

For scripts, `ze show config validation <file> '|' json` gives each refusal as a diagnostic with its code, path, accepted values and fix.

## See also

- [Overview](overview) for the commit workflow.
- [Introspection](introspection) for the `ze schema` command surface.
- [Plugin development: YANG schema](yang-schema) for authoring a schema.
- [Configuration reference](configuration-reference) for the per-field reference pointers.

> Adapted from [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md) and [main/docs/architecture/config/](https://github.com/ze-software/ze/tree/main/docs/architecture/config).
