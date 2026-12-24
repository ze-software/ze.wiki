> **Pre-Alpha.** This page describes behavior that may change.

A plugin exposes a command in three parts: a YANG node that defines the command, its help and its arguments; an entry in its `Registration` that routes the command to the plugin; and an `OnExecuteCommand` handler that answers it. Once declared, the command is visible on every operator surface automatically: the CLI shell, `ze cli -c`, the MCP server, the REST API and gRPC. You do not wire it up five times. You declare it once.

This page covers the author side. The consumer side (how commands flow from the CLI through the dispatcher to the plugin) is in the architecture reference.

## Defining the command in YANG

Put the command in a module whose name ends in `-cmd`. A command is a `config false` container that holds `ze:command`, and its path is what the operator types.

```yang
module my-plugin-cmd {
    namespace "urn:example:my-plugin:cmd";
    prefix mycmd;
    import ze-extensions { prefix ze; }

    container show {
        config false;
        container my-plugin {
            config false;
            ze:help "Inspect my-plugin.";
            container status {
                config false;
                ze:command "my-plugin:show-status";
                ze:help "Show the current status.";
            }
        }
    }

    container request {
        config false;
        container my-plugin {
            config false;
            ze:help "Act on my-plugin.";
            container check {
                config false;
                ze:command "my-plugin:request-check";
                ze:help "Check one target now.";
                leaf target {
                    type string { length "1..64"; }
                    mandatory true;
                    ze:help "Name of the target.";
                }
            }
        }
    }
}
```

- The first container is a verb (`show`, `request`, `clear`, ...). A path another module declares refuses the start.
- `ze:command` names the command's wire method, `<word>:<word>`. No other module may declare the same one.
- Each leaf is an argument. Ze checks the value against the leaf's type, `length`, `range`, pattern or enumeration, and `mandatory true` makes it required.
- `ze:help` is the one-line summary, at most 256 bytes. `description` is the longer explanation, at most 4096 bytes. Every command, and every container your module adds on the way to it, needs `ze:help`.
- `ze:hidden true` hides a command, or a whole branch, from discovery.
- `ze:rpc "<module>:<rpc>"` names an rpc of an `-api` module. MCP, REST and gRPC take the parameters from the command's own leaves, and from that rpc when the command has none.

## Declaring the command

Commands go in the `Commands` field of `sdk.Registration`, beside the module that defines them. The engine reads both during stage 1 (`declare-registration`).

```go
err := p.Run(ctx, &sdk.Registration{
    Schemas: []sdk.SchemaDecl{
        {Module: "my-plugin-cmd", Namespace: "urn:example:my-plugin:cmd", YANGText: cmdYANG},
    },
    Commands: []sdk.CommandDecl{
        {Name: "show my-plugin status"},
        {Name: "request my-plugin check"},
    },
})
```

The two lists must agree. Ze refuses the start when a declared command is the path of no `ze:command` node, and when a node of your modules is reached by no declared command. `ze show plugin conformance run "./my-plugin"` reports both before the plugin ever runs under a daemon.

| Field | Purpose |
|---|---|
| `Name` | The path of the `ze:command` node (`show my-plugin status`). The only required field. |
| `Shape`, `Columns`, `AddressFields` | What the answer holds. See "Declaring what your answer holds" below. |
| `Examples` | Example command lines, each a `Command` with no leading `ze ` and a one-line `Summary`. At most 16 for each command, 1 to 512 bytes for each field. They appear in `show command help` and `ze help command`. |
| `Failures` | The operational failures the command can report, each with a message and a fix. |
| `Timeout` | How long Ze waits for the answer, in seconds, from 1 to 3600. The default is 30. |
| `Completable` | Whether the command supports tab completion. |
| `DefaultSelector`, `DefaultSelectorChoices`, `LeftoverRedirect` | What one word typed after the command stands for. See "Pipe operations" below. |
| `Interactive`, `InteractiveOneShot` | The command opens an interactive session, served by `OnInteractiveOpen`. See [Handlers](handlers#oninteractiveopen). |

Help text and arguments are not fields: they live on the YANG node. Stage 1 refuses a declaration with a key it does not know.

## Handling a command

Register `OnExecuteCommand` before calling `Run()`. The handler receives the command serial (a correlation id for the request), the command name, the arguments, the peer selector if one was provided, and the pipe operations the command declares, and returns the answer as a Go value rather than a pre-marshaled string.

```go
p.OnExecuteCommand(func(serial, command string, args []string, peer string, pipe []sdk.PipeOperation) (status string, data any, err error) {
    switch command {
    case "show my-plugin status":
        return "done", map[string]any{"status": "running", "uptime": 3600}, nil

    case "request my-plugin check":
        // Ze checked the value against the leaf `target`: args holds it.
        return "done", performCheck(args[0]), nil
    }
    return "", nil, fmt.Errorf("my-plugin does not serve %q", command)
})
```

Write no usage message and no argument check. Ze refuses a missing argument, a value the leaf's type does not accept, and an unknown word before your handler runs, with the line to type instead. The handler answers for what only it knows, such as a name the config does not hold, with an error whose last line is `fix: ` and the command that clears it.

## Dispatching another plugin's command

When a plugin calls `DispatchCommand`, it sends the line an operator types, pipes included: `show rib bgp | received | first 3 | count`. The engine hands the target command the operations it declares and runs the rest of the chain over the answer. A selection word typed as an argument (`show rib bgp received`) is refused, with the pipe form as the fix. A pipe inside double quotes is an ordinary argument value.

## Return values

`OnExecuteCommand` returns `(status string, data any, err error)`.

**Success with data.** Return a short status string (`"done"` is the usual choice) and the structured result as a Go value: a map, a struct, or anything `encoding/json` marshals. The SDK marshals it once and sends it as the answer's one record.

```go
return "done", map[string]any{
    "count": 42,
    "items": []string{"a", "b"},
}, nil
```

**Success without data.** Return `"done"` and `nil`. Nothing is not the same answer as an empty collection: a handler that reports nothing writes no record, and the terminator says so.

```go
return "done", nil, nil
```

**Success with rows.** A command that walks a large collection returns `sdk.Records` rather than a value it built whole, so the SDK writes one line per row and neither side holds the whole answer in memory:

```go
return "done", sdk.Records{Key: "sessions", Rows: sessionRows()}, nil
```

`Key` names the envelope the rows belong under, and MUST NOT be `errors`, which is reserved for rows the walk rejected. Set `Scalars` to state a fact beside the rows, such as their count. `Rows` is walked once, before your handler returns; do not store the sequence, and keep whatever it reads alive until then. A walk of 256 rows or fewer collapses to one document automatically, the same JSON the command would answer with no rows at all, so a caller sees one shape regardless of how the handler produced it.

**Handler error.** Return a non-nil error. The SDK sends an error response and the status and data values are ignored.

```go
return "", nil, fmt.Errorf("operation failed: database timeout")
```

**User-facing failure.** Return `"error"` as the status with an explanatory message in `data`, and `nil` for the error. The engine treats the response as a successful RPC but the operator sees the error message.

```go
return "error", map[string]string{"error": "target web1 is not configured"}, nil
```

The distinction matters: a Go `error` from the handler is a plugin bug, and the engine logs it. A `"error"` status is an expected failure that the user should see.

## The wire surface

Commands are delivered as `execute-command` RPCs over the plugin connection, with `#<id> <verb> [<json>]` framing.

```text
#17 ze-plugin-callback:execute-command {"serial":"abc123","command":"show my-plugin status","args":[],"peer":""}
```

The answer is a head, its records, and a terminator, on every connection: the same three-line shape whether your handler built one value or walked a table.

```text
#17 top doc 0: 0:
#17 row 34:{"status":"running","uptime":3600}
#17 end 1 0 0:
```

`top` opens the answer and states how the records read: `doc` for one document, `map` for rows that carry their own keys, `tab` for rows read against declared column names, `blob` for text or bytes read as they are. `row` is one record your command produced (`bad` is one it rejected; the walk goes on). `end` is the terminator (spelled `wrn` when the handler returned status `warning`, which the engine reads back as `warning`, and `sum` when a streamed answer states scalars beside its rows), and states how many records were produced, how many were rejected, and an optional message. The engine reads that sequence back into one status and one data value.

On a handler error:

```text
#17 error {"message":"operation failed: database timeout"}
```

## Fields in `ExecuteCommandInput`

| Field | Type | Purpose |
|---|---|---|
| `serial` | string | Correlation id for the request. |
| `command` | string | Command name (e.g. `"show my-plugin status"`). |
| `args` | `[]string` | The words after the command path, once Ze accepted them. May be empty. |
| `peer` | string | Peer selector. May be empty. |
| `pipe` | `[]PipeOperation` | The pipe operations your command declares, in the order typed, each a name and its words. |

The `peer` field is the selector from the CLI (e.g. `*`, a peer name, or an IP). Use it to narrow your command's effect to the peers the operator targeted.

## Declaring what your answer holds

Declare a shape and the CLI publishes the pipe operators your command supports, and refuses the others by name before your handler runs. Declare nothing and the CLI waits for the answer, then refuses from what it has in hand.

```go
err := p.Run(ctx, &sdk.Registration{
    Commands: []sdk.CommandDecl{{
        Name:          "show my-plugin peers", // a ze:command node of the module in Schemas
        Shape:         "tab",
        Columns:       []string{"address", "state", "up"},
        AddressFields: []string{"address"},
    }},
})
```

| Field | Type | Purpose |
|---|---|---|
| `Shape` | string | What the answer holds: `doc` (one document or value, no row operator applies), `map` (rows that carry their own keys), `tab` (rows read against `Columns`), or `blob` (text or bytes read as they are). Any other spelling fails startup |
| `Columns` | `[]string` | The answer's keys, in the order a person reads them. Needs a `Shape` that has rows |
| `AddressFields` | `[]string` | The keys whose value holds an IP address or a prefix. Needs a `Shape`; gates `\| resolve` and `\| origin` |

A column name MUST be a key your handler writes, in the same spelling; the engine cannot check this, and a name that names nothing orders nothing. Declare one shape for every argument shape the command takes: a command that answers rows with no argument and one bare object with an argument declares neither branch truthfully.

## Naming a pipe alias for your command

A pipe alias is the word an operator types after the pipe character, standing for an operator chain they would otherwise type in full. Declare one in the `Pipes` list of the same `Registration`:

```go
err := p.Run(ctx, &sdk.Registration{
    Commands: []sdk.CommandDecl{
        {Name: "show my-plugin status"}, // a ze:command node of the module in Schemas
    },
    Pipes: []sdk.PipeDecl{{
        Command:     "show my-plugin status",
        Name:        "totals",
        Description: "The counters, without the per-session rows",
        Expansion:   "select sessions-total sessions-established",
    }},
})
```

| Field | Required | Purpose |
|---|---|---|
| `Command` | Yes | Command path the alias sits on. MUST be one of your own declared commands |
| `Name` | Yes | The word typed after the pipe character (kebab-case) |
| `Description` | No | The line completion and `command help` show beside the name |
| `Expansion` | Yes, for an alias | The operator chain the name stands for. An entry with `Argument` instead is a pipe operation (below) |

The name MUST be free: it cannot be a built-in operator name, a pipe filter name on an overlapping command path, or an alias name the same command path already carries. It takes no argument and cannot name another alias, so expansion is one pass. The alias resolves in `ze cli`, over `ze cli -c "<command>"` and ssh, and for a dispatched command, MCP, REST and gRPC. It does not resolve for a command typed inside `ze config edit`, which reads the chain in the client process and answers `pipe error: unknown pipe operator: <name>`.

## Pipe operations

A pipe operation is a word after the pipe character that your handler runs itself, before the answer exists. Use one for a selection Ze should not compute by reading every row, such as `show my-plugin sessions | top-talkers 5`. Declare it in the same `Pipes` list, with `Argument` in place of `Expansion`:

```go
Pipes: []sdk.PipeDecl{{
    Command:     "show my-plugin sessions",
    Name:        "top-talkers",
    Description: "The N sessions with the most traffic",
    Argument:    "count",
}},
```

`Argument` is one of `none`, `optional`, `text`, `count`, `fields` or `path`. Ze checks the typed words against it. Your handler reads the operations in its `pipe` parameter, never in `args`, and Ze applies the rest of the chain to your answer. You can also declare the name of a generic operator such as `count`, `first` or `where` to compute it yourself.

`| limit <key> <value>` is the usual way to narrow an answer. It takes `Argument: "text"`, the accepted `Keys`, and a value kind for each key, which is the check Ze runs before your handler is asked. `DefaultSelector` on the command says which key a single bare word stands for:

```go
Commands: []sdk.CommandDecl{{
    Name:            "show my-plugin sessions",
    DefaultSelector: "peer", // `show my-plugin sessions edge1` runs as `| limit peer edge1`
}},
Pipes: []sdk.PipeDecl{{
    Command:   "show my-plugin sessions",
    Name:      "limit",
    Argument:  "text",
    Keys:      []string{"peer"},
    KeyValues: []rpc.KeyValueDecl{{Key: "peer", Kind: "name"}},
}},
```

## How a positional token finds its argument

Ze matches the operator's words against the argument leaves of the command's node before your handler runs.

- Every argument kind takes part in the match, typed kinds included. A `uint16` port and a plain string are both offered a token, so `show tcp-check 127.0.0.1 1 timeout 2s` binds `1` to the port instead of skipping it and then failing with `required argument missing: port`.
- Mandatory definitions are offered a token before optional ones. An optional pattern-less string can no longer take the value a required argument needed.
- A single spare token becomes the peer selector when the command declares that it requires one, no selector arrived out of band, and there is exactly one spare token. That is what makes `delete bgp peer 127.0.0.1` work when `peer` is the last key word of the command. A command that takes one token AND declares a mandatory selector is not affected: the one-spare-token fence keeps its argument out of the selector slot.
- A line with several faults is refused once, with each fault on a line of its own and the correction last.

## Wildcards and exclusions on a destructive command

A command that acts on ONE peer resolves its selector through the shared resolver. It accepts a name, an address, an ASN (`as65001`), or a prefix, and it refuses two forms:

| Selector | Verdict |
|---|---|
| `*` or empty | Refused: the command requires one specific peer |
| `!edge1`, `!as65001`, `!10.0.0.0/24` | Refused: an exclusion selector cannot name one peer |
| A selector matching several peers | Refused as ambiguous, never resolved to a guess |
| A selector matching nothing | Refused, with the selector quoted |

A filter for a `show` command is different: a complement is a good answer when the command narrows a list rather than acting on one target.

## A proxied command appears once

A plugin-proxied command is registered in both the dispatcher and the plugin command registry, deliberately, so the dispatcher can route to the plugin. The merged command list deduplicates on the name both sources key on, keeps the dispatcher entry, fills an empty dispatcher help text from the plugin's, and sorts by name. Consumers of the list (the MCP tool schema, the API command lister) therefore see one stable entry per command rather than two whose content depended on map iteration order.

## A few patterns that come up

**Forward to a worker.** The handler runs on the plugin's event loop. If the command does real work, push the request onto a channel and return a status that says "accepted" or "in progress". The operator can poll for the result with a separate command.

**JSON all the way.** `data` is `any`, and the SDK marshals it once. Return structured Go values even when the output is trivial. It plays better with `ze cli ... | json` and with the MCP tools.

**Tab completion.** Ze completes the command path, its argument leaves and its pipe operations from what you declared. You do not need to do anything extra.

## See also

- [Handlers](handlers) for the full `OnExecuteCommand` signature.
- [Go plugins](go-plugins) for the surrounding SDK.
- [Interfaces: CLI](cli) for the operator side of the pipe.
- [In-tree commands reference](https://github.com/ze-software/ze/blob/main/docs/plugin-development/commands.md) for the full version.

> Adapted from [main/docs/plugin-development/commands.md](https://github.com/ze-software/ze/blob/main/docs/plugin-development/commands.md).
