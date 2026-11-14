> **Pre-Alpha.** This page describes behavior that may change.

A plugin exposes commands by declaring them in its `Registration` at startup and handling them with `OnExecuteCommand` at runtime. Once declared, the command is visible on every operator surface automatically: the CLI shell, `ze cli -c`, the MCP server, the REST API, and the Looking Glass (if it is read-only). You do not wire it up five times. You declare it once.

This page covers the author side. The consumer side (how commands flow from the CLI through the dispatcher to the plugin) is in the architecture reference.

## Declaring a command

Commands go in the `Commands` field of `sdk.Registration`. The engine learns about them during stage 1 (`declare-registration`).

```go
err := p.Run(ctx, &sdk.Registration{
    Commands: []sdk.CommandDecl{
        {Name: "show my-plugin status",  ShortHelp: "Show current status"},
        {Name: "request my-plugin check", ShortHelp: "Trigger immediate check", Args: []string{"target"}},
    },
})
```

| Field | Purpose |
|---|---|
| `Name` | The full command name. Use spaces to group (`show my-plugin status`). The first word MUST be a canonical verb (`show`, `request`, `clear`, ...): the engine refuses any other name at registration. |
| `ShortHelp` | The one-line summary shown wherever the command appears on one line (completion, lists). At most 256 bytes. |
| `Description` | The longer explanation the command's own help page prints under the summary. At most 4096 bytes. |
| `Args` | The expected positional arguments. Used for tab completion and help text. |

`CommandDecl` also carries `Shape`, `Columns`, and `AddressFields`, which decide what the CLI's pipe operators can do with your answer (see "Declaring what your answer holds" below).

## Handling a command

Register `OnExecuteCommand` before calling `Run()`. The handler receives the command serial (a correlation id for the request), the command name, the arguments, and the peer selector if one was provided, and returns the answer as a Go value rather than a pre-marshaled string.

```go
p.OnExecuteCommand(func(serial, command string, args []string, peer string) (status string, data any, err error) {
    switch command {
    case "show my-plugin status":
        return "done", map[string]any{"status": "running", "uptime": 3600}, nil

    case "request my-plugin check":
        if len(args) < 1 {
            return "error", map[string]string{"error": "usage: request my-plugin check <target>"}, nil
        }
        result := performCheck(args[0])
        return "done", result, nil

    default:
        return "error", map[string]string{"error": "unknown command: " + command}, nil
    }
})
```

## Dispatching another plugin's command

When a plugin calls `DispatchCommand`, it sends the command's own filters as arguments, never as a pipe chain: `show bgp rib received first 3 count`, not the operator's spelling with pipes. The engine refuses a line holding a pipe character outside double quotes, because the answer is data and a pipe chain renders text; the refusal names the line to send instead. A pipe inside double quotes is an ordinary argument value.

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

`Key` names the envelope the rows belong under, and MUST NOT be `errors`, which is reserved for rows the walk rejected. `Rows` is walked once, before your handler returns; do not store the sequence, and keep whatever it reads alive until then. A walk of 256 rows or fewer collapses to one document automatically, the same JSON the command would answer with no rows at all, so a caller sees one shape regardless of how the handler produced it.

**Handler error.** Return a non-nil error. The SDK sends an error response and the status and data values are ignored.

```go
return "", nil, fmt.Errorf("operation failed: database timeout")
```

**User-facing validation failure.** Return `"error"` as the status with an explanatory message in `data`, and `nil` for the error. The engine treats the response as a successful RPC but the operator sees the error message.

```go
return "error", map[string]string{"error": "usage: request my-plugin check <target>"}, nil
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

`top` opens the answer and states how the records read: `doc` for one document, `map` for rows that carry their own keys, `tab` for rows read against declared column names, `blob` for text or bytes read as they are. `row` is one record your command produced (`bad` is one it rejected; the walk goes on). `end` is the terminator (spelled `wrn` when the handler returned status `warning`, which the engine reads back as `warning`), and states how many records were produced, how many were rejected, and an optional message. The engine reads that sequence back into one status and one data value.

On a handler error:

```text
#17 error {"message":"operation failed: database timeout"}
```

## Fields in `ExecuteCommandInput`

| Field | Type | Purpose |
|---|---|---|
| `serial` | string | Correlation id for the request. |
| `command` | string | Command name (e.g. `"show my-plugin status"`). |
| `args` | `[]string` | Additional arguments. May be empty. |
| `peer` | string | Peer selector. May be empty. |

The `peer` field is the selector from the CLI (e.g. `*`, a peer name, or an IP). Use it to narrow your command's effect to the peers the operator targeted.

## Declaring what your answer holds

Declare a shape and the CLI publishes the pipe operators your command supports, and refuses the others by name before your handler runs. Declare nothing and the CLI waits for the answer, then refuses from what it has in hand.

```go
err := p.Run(ctx, &sdk.Registration{
    Commands: []sdk.CommandDecl{{
        Name:          "show my-plugin peers",
        ShortHelp:     "Show the sessions",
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
        {Name: "show my-plugin status", ShortHelp: "Show current status"},
    },
    Pipes: []sdk.PipeDecl{{
        Command:     "show my-plugin status",
        Name:        "totals",
        Description: "The counters, without the per-session rows",
        Expansion:   "display sessions-total sessions-established",
    }},
})
```

| Field | Required | Purpose |
|---|---|---|
| `Command` | Yes | Command path the alias sits on. MUST be one of your own declared commands |
| `Name` | Yes | The word typed after the pipe character (kebab-case) |
| `Description` | No | The line completion and `command help` show beside the name |
| `Expansion` | Yes | The operator chain the name stands for |

The name MUST be free: it cannot be a built-in operator name, a pipe filter name on an overlapping command path, or an alias name the same command path already carries. It takes no argument and cannot name another alias, so expansion is one pass. `ze cli` with no command argument expands the chain in the client process, where a plugin alias is not registered, so it answers `pipe error: unknown pipe operator: <name>` there; it resolves over `ze cli -c "<command>"` and in the interactive session a plain ssh client reaches.

## How a positional token finds its argument

Ze matches the operator's positional tokens against the declared `ArgDef` list before your handler runs.

- Every argument kind takes part in the match, typed kinds included. A `uint16` port and a plain string are both offered a token, so `show tcp-check 127.0.0.1 1 timeout 2s` binds `1` to the port instead of skipping it and then failing with `required argument missing: port`.
- Mandatory definitions are offered a token before optional ones. An optional pattern-less string can no longer take the value a required argument needed.
- A single spare token becomes the peer selector when the command declares that it requires one, no selector arrived out of band, and there is exactly one spare token. That is what makes `delete bgp peer 127.0.0.1` work when `peer` is the last key word of the command. A command that takes one token AND declares a mandatory selector is not affected: the one-spare-token fence keeps its argument out of the selector slot.
- A validation failure is reported at the position where it was found, so the operator-visible message order does not change.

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

A plugin-proxied command is registered in both the dispatcher and the plugin command registry, deliberately, so the dispatcher can route to the plugin. The merged command list deduplicates on the name both sources key on, keeps the dispatcher entry, fills an empty dispatcher help text from the plugin description, and sorts by name. Consumers of the list (the MCP tool schema, the API command lister) therefore see one stable entry per command rather than two whose content depended on map iteration order.

## A few patterns that come up

**Forward to a worker.** The handler runs on the plugin's event loop. If the command does real work, push the request onto a channel and return a status that says "accepted" or "in progress". The operator can poll for the result with a separate command.

**JSON all the way.** `data` is `any`, and the SDK marshals it once. Return structured Go values even when the output is trivial. It plays better with `ze cli ... | json` and with the MCP tools.

**Tab completion.** The `Args` field gives Ze a hint for tab completion. For dynamic completion (peer names, family names), the engine generates candidates from its own registry, so you usually do not need to do anything extra.

## See also

- [Handlers](handlers) for the full `OnExecuteCommand` signature.
- [Go plugins](go-plugins) for the surrounding SDK.
- [Interfaces: CLI](cli) for the operator side of the pipe.
- [In-tree commands reference](https://github.com/ze-software/ze/blob/main/docs/plugin-development/commands.md) for the full version.

> Adapted from [main/docs/plugin-development/commands.md](https://github.com/ze-software/ze/blob/main/docs/plugin-development/commands.md).
