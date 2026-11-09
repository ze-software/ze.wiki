> **Pre-Alpha.** This page describes behavior that may change.

Every plugin that has its own configuration ships a YANG schema. Ze parses the schema at plugin registration, uses it to drive the CLI prompts, the web UI forms, the REST API, and the MCP tools, and runs the validators on every commit. The plugin gets the parsed config delivered during stage 2 of startup, as a list of JSON-encoded sections.

This page covers how to author a schema for a plugin. The deeper reference material lives in the [in-tree YANG schema guide](https://github.com/ze-software/ze/blob/main/docs/plugin-development/schema.md).

## Registering a schema

You declare the schema in the `Schema` field of `sdk.Registration`, the struct you pass to `p.Run()`.

```go
p := sdk.NewWithConn("my-plugin", conn)

p.Run(ctx, &sdk.Registration{
    Schema: &sdk.SchemaDecl{
        Module:    "ze-my-plugin",
        Namespace: "urn:ze:my-plugin",
        YANGText:  myPluginYANG,
        Handlers:  []string{"my-plugin"},
    },
    WantsConfig: []string{"my-plugin"},
})
```

| Field | Purpose |
|---|---|
| `Module` | YANG module name. |
| `Namespace` | URI unique to this module. |
| `YANGText` | The full text of the YANG module. |
| `Handlers` | Config path prefixes this plugin handles. |

Internal plugins embed the YANG file at compile time with `//go:embed`. External plugins can load it from any source: a file, a constant, a network fetch.

```go
import _ "embed"

//go:embed my-plugin.yang
var myPluginYANG string
```

## A minimal schema

```yang
module my-plugin {
    namespace "urn:my-company:my-plugin";
    prefix mp;

    container my-plugin {
        leaf enabled {
            type boolean;
            default true;
        }
    }
}
```

That is enough for Ze to accept a `my-plugin { enabled true; }` block in a config file, validate it, and deliver the parsed JSON to the plugin in stage 2.

## Types you will actually use

| YANG type | Go type | Notes |
|---|---|---|
| `string` | `string` | Plain text, optionally with `length` or `pattern` constraints. |
| `boolean` | `bool` | `true` or `false`. |
| `uint8`, `uint16`, `uint32`, `uint64` | unsigned integers | `range` restricts valid values. |
| `int8`, `int16`, `int32`, `int64` | signed integers | Same. |
| `enumeration` | string (enum member name) | Fixed set of values. |
| `leafref` | the referenced type | Validated against another YANG leaf in the tree. |

## Constraints

Ze runs the schema validators on every commit, on `ze config validate`, at daemon start, and on SIGHUP reload. Use them. Do not defer validation to your handler code when the schema can catch the problem at commit time.

`range`, `pattern`, `length`, and `enum` are all enforced. `length` is checked before `pattern`, so an over-long value reports its length rather than a pattern miss. A `length` you write is a real constraint, not documentation.

```yang
leaf port {
    type uint16 {
        range "1..65535";
    }
}

leaf hold-time {
    type uint16 {
        range "0 | 3..65535";
    }
}

leaf name {
    type string {
        length "1..64";
    }
}

leaf ipv4-address {
    type string {
        pattern '[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+';
    }
}

leaf action {
    type enumeration {
        enum allow;
        enum deny;
        enum log;
    }
}
```

## Containers and lists

A container is a single named block with sub-fields. A list is a named list keyed by one or more leaves.

```yang
container settings {
    leaf timeout { type uint32; }
    leaf retries { type uint8;  }
}

list endpoint {
    key "name";
    leaf name    { type string;  }
    leaf url     { type string;  }
    leaf enabled { type boolean; default true; }
}
```

In the config file:

```text
settings {
    timeout 30;
    retries 3;
}

endpoint api {
    url "https://api.example.com";
}
endpoint backup {
    url     "https://backup.example.com";
    enabled false;
}
```

## Leaf-lists

A `leaf-list` is an unkeyed list of a single scalar type: a list of prefixes, of AS numbers, of interface names.

```yang
leaf-list allow-source {
    type string;
    description "Prefixes allowed to source this feature";
}
```

In the config file, repeat the leaf:

```text
allow-source 10.0.0.0/8;
allow-source 192.168.0.0/16;
```

The delivered JSON shape depends on how many values the operator wrote: the key is absent when the leaf-list is empty, a bare string at exactly one value, and a JSON array at two or more. A reader that always asserts an array reads a one-value leaf-list as absent and silently drops it, which is a common enough mistake to call out explicitly. An internal plugin reads a leaf-list with `internal/core/configvalue.LeafList`, which accepts all three shapes rather than asserting one. An external plugin parsing the JSON directly needs to handle the same three shapes itself.

## List entry order

Declare `ordered-by user` on a list whose evaluation depends on the order the operator wrote it: a first-match-wins filter, a chain of rules, a failover list.

```yang
list rule {
    ordered-by user;
    key "name";
    leaf name   { type string; }
    leaf action { type enumeration { enum accept; enum deny; } }
}
```

Ze delivers a list to your plugin as a JSON object keyed by the list's key leaf, and a JSON object has no order. The entry order rides beside the list under a sidecar key: the list name with an `@` prefix (`@rule`), holding the entry keys as a JSON array, in the order the operator wrote them. A list of one entry carries no sidecar, because one entry needs no order.

An internal plugin reads the order with `internal/core/configorder.Entries`, which refuses a list of two or more entries delivered with no sidecar rather than substituting an alphabetical order. An external plugin implements the same contract: read the sidecar key when it is present, and treat a list of two or more entries with no sidecar as an error rather than guessing an order. See the [YANG model page](yang-model#list-entry-order) for the operator-facing side of this, and the in-tree [process protocol reference](https://github.com/ze-software/ze/blob/main/docs/architecture/api/process-protocol.md) for the full wire format.

## Mandatory, default, required

YANG has a `mandatory true` flag for leaves that must be present. Ze also has a custom extension, `ze:required`, for leaves that must be present after inheritance resolves (the BGP subtree uses it for the remote IP, remote AS, and local AS of every peer). Use `mandatory` for leaves that must be in the literal config; use `ze:required` for leaves that must exist somewhere in the inheritance chain.

```yang
leaf required-field {
    type string;
    mandatory true;
}

leaf optional-field {
    type uint32;
    default 100;
}
```

## Leafrefs

`leafref` ties one leaf's value to another leaf in the tree. Ze validates the reference at commit time and rejects configs where the referenced value does not exist.

```yang
list peer-group {
    key "name";
    leaf name { type string; }
}

leaf group {
    type leafref {
        path "/bgp/peer-group/name";
    }
}
```

## The five rules worth knowing

1. **Use meaningful namespaces.** Include your organisation or project prefix. Collisions are painful.
2. **Write descriptions on every container and leaf.** They appear in the CLI help, the web UI tooltips, and `ze schema show`.
3. **Set sensible defaults.** Reduce the amount of config a user has to write to get something working.
4. **Validate in YANG first.** Ranges, patterns, enums, lengths, leafrefs. Do not duplicate validation in handler code.
5. **List your handler prefixes.** The `Handlers` field in `SchemaDecl` tells Ze which config paths your plugin handles. Without it, the plugin does not see the config sections.

**Claim your config root.** A top-level config root no plugin and no hub handler claims is stored and delivered to nobody, so the operator's config has no effect while looking accepted. `ze doctor` reports it as `doctor-config-root-unclaimed`, and a build-time gate refuses a schema that adds one.

**`ze:decorate` goes on a single-valued leaf only.** A decorator on a leaf-list is refused when the schema is built, naming the decorator and the path, because the render path reads it off a single-leaf node and would otherwise drop it in silence.

## A complete example

```yang
module acme-monitor {
    namespace "urn:acme:monitor";
    prefix   acme;

    description "ACME endpoint monitoring plugin";

    container acme-monitor {
        description "Monitor configuration";

        leaf endpoint {
            type string;
            mandatory true;
            description "HTTPS endpoint to monitor";
        }

        leaf interval {
            type uint32 {
                range "10..3600";
            }
            default 60;
            description "Check interval in seconds";
        }

        list alert {
            key "name";
            description "Alert destinations";

            leaf name {
                type string { length "1..64"; }
            }

            leaf email {
                type string;
            }
        }
    }
}
```

And the plugin main:

```go
package main

import (
    "context"
    _ "embed"
    "log"
    "os"
    "os/signal"

    "github.com/ze-software/ze/pkg/plugin/sdk"
)

//go:embed acme-monitor.yang
var acmeMonitorYANG string

func main() {
    p, err := sdk.NewFromEnv("acme-monitor")
    if err != nil {
        log.Fatal(err)
    }

    p.OnConfigure(func(sections []sdk.ConfigSection) error {
        for _, s := range sections {
            log.Printf("config root=%s data=%s", s.Root, s.Data)
        }
        return nil
    })

    ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
    defer cancel()

    err = p.Run(ctx, &sdk.Registration{
        Schema: &sdk.SchemaDecl{
            Module:    "acme-monitor",
            Namespace: "urn:acme:monitor",
            YANGText:  acmeMonitorYANG,
            Handlers:  []string{"acme-monitor"},
        },
        WantsConfig: []string{"acme-monitor"},
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

## See also

- [Handlers](handlers) for how the parsed config reaches your plugin.
- [Go plugins](go-plugins) for the SDK surface.
- [In-tree YANG schema guide](https://github.com/ze-software/ze/blob/main/docs/plugin-development/schema.md) for the long version.

> Adapted from [main/docs/plugin-development/schema.md](https://github.com/ze-software/ze/blob/main/docs/plugin-development/schema.md).
