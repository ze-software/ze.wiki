> **Pre-Alpha.** This page describes behavior that may change.

An external plugin is a separate process. Ze launches it, sets a handful of environment variables, and the plugin connects back over a single TLS connection and speaks the plugin protocol. Any language that can read and write lines and parse JSON can implement one. The choice to go external (rather than in-tree Go) is the subject of the [plugin development index](plugin-development); this page covers the wire protocol and the startup flow.

## The wire format

Every message between the engine and the plugin is a single newline-terminated line.

```text
#<id> <method> [<json-params>]\n           # Request
#<id> ok      [<json-result>]\n            # Success response
#<id> error   [<json-error>]\n             # Error response
```

- `<id>` is a monotonically increasing `uint64` correlation id.
- `<method>` uses YANG-style `<module>:<rpc-name>` naming (`ze-plugin-engine:declare-registration`, `ze-plugin-callback:configure`).
- JSON payloads are optional, omitted when empty or null.
- Responses use `ok` or `error` as the verb. Requests use the method name.
- Three methods are the exception: `ze-plugin-callback:execute-command` (engine to
  plugin), and `ze-plugin-engine:dispatch-command` and
  `ze-plugin-engine:dispatch-command-args` (plugin to engine) answer with a head,
  zero or more records, and a terminator, never a single `ok` line. See
  "The record-answer sequence" below.

A single connection carries every RPC in both directions. `MuxConn` multiplexes the connection so plugin requests to the engine and engine requests to the plugin do not block each other. A background reader routes incoming lines by verb: `ok` and `error` go to the waiting `CallRPC` caller by id, method-name requests go to the plugin's request handler.

## How the connection happens

The engine starts the plugin process with a fixed set of environment variables.

| Variable | Purpose |
|---|---|
| `ZE_PLUGIN_HUB_HOST` | TLS host. Default `127.0.0.1`. |
| `ZE_PLUGIN_HUB_PORT` | TLS port. Default `12700`. |
| `ZE_PLUGIN_HUB_TOKEN` | Per-plugin auth token. Cleared from the environment after the SDK reads it. |
| `ZE_PLUGIN_CA_PEM` | PEM root of the certificate authority that issued the engine's TLS certificate. Required. |
| `ZE_PLUGIN_NAME` | The plugin name as configured in Ze. |

The plugin opens a TLS connection to `<HOST>:<PORT>`, validates the engine's certificate chain against the root in `ZE_PLUGIN_CA_PEM` and nothing else, and only then authenticates with `#0 auth {"token":"...","name":"..."}`. An absent or unparsable root is an error before the dial, never a connection with verification turned off. Because the anchor is the issuing authority rather than one certificate, a plugin that reconnects after the engine reissued its certificate still validates. The token is bound to the plugin name: a plugin cannot authenticate as a different plugin with its own token.

Standard output carries the protocol in one case only: query mode, where the plugin prints its declaration and exits (see [External YANG schemas and query mode](#external-yang-schemas-and-query-mode)).

## The 5-stage startup

Every plugin goes through five stages before it enters the runtime event loop. The Go SDK handles the flow for you through `Plugin.Run()`. For a non-Go external plugin, you implement the stages yourself.

1. **`declare-registration`** (plugin → engine). The plugin declares its `protocol-version`, families, commands, dependencies, config roots it wants to receive, its YANG schema, any named route filters (with the route fields each reads and sets), any show enrichers, the messages it sends and receives (`sends`, `receives`), and optionally its `failure-policy` (`restart`, `ignore` or `fatal`, `ignore` when omitted; see [Go plugins](go-plugins#when-your-plugin-fails)). The engine validates the declaration and replies `ok` with the protocol version both sides speak from then on: the lower of the two. A declaration with no `protocol-version` is refused with an error naming the version to declare. Version `1` is the current contract. Ze reads every key of the declaration and refuses one it does not know.
2. **`configure`** (engine → plugin). The engine delivers the plugin's config sections as a list of `{root, data}` pairs, with a `resolved` field on a root that refers to policy address groups. The plugin parses them and replies `ok`, or rejects the config with an error (which aborts startup).
3. **`declare-capabilities`** (plugin → engine). The plugin declares any BGP capabilities it wants the engine to inject into OPEN messages to specific peers. Encoding is `hex`, `b64`, or `text`.
4. **`share-registry`** (engine → plugin). The engine sends the full command registry from every other loaded plugin. Informational: the plugin uses it to route command dispatches.
5. **`ready`** (plugin → engine). The plugin signals readiness, with its `format`, `encoding` and `envelope` preferences for the events it will receive. Ze activates the stage-1 `receives` at this point, before any peer starts, so no event is lost in a race.

After stage 5, the engine can send `deliver-event` and `execute-command` requests at runtime, and `config-verify` and `config-apply` on a reload. The plugin can send `update-route`, `emit-event`, `subscribe-events`, `dispatch-command`, `route-install` and `route-remove`, `report-issue`, `metrics-publish`, and a handful of codec helpers back. A method nobody handles answers an error with the code `no-handler`.

`bye` (with a reason string) is sent only when the plugin is removed live from the config or its subsystem stops. A daemon stop sends no `bye`: the engine closes the connection, and the plugin must treat EOF as a clean shutdown.

## A wire-level example

Stage 1 registration, then a stage-2 configure, then a runtime event delivery.

```text
#1 ze-plugin-engine:declare-registration {"protocol-version":1,"families":[{"name":"ipv4/flow","mode":"both","afi":1,"safi":133}],"receives":[{"message":"bgp:state"}],"wants-config":["bgp"]}
#1 ok {"protocol-version":1,"plugin-name":"flowspec"}

#1 ze-plugin-callback:configure {"sections":[{"root":"bgp","data":"{\"bgp\":{\"peer\":{...}}}"}]}
#1 ok

#42 ze-plugin-callback:deliver-event {"event":"{\"type\":\"state\",\"bgp\":{\"peer\":{\"address\":\"10.0.0.1\"},\"state\":\"up\"}}"}
#42 ok
```

A plugin that serves a command also sends, in `schemas`, the `-cmd` YANG module that defines it, and names its path in `commands`. A command with no such node refuses the start. [Commands](commands) shows a module.

The Stage 1 answer names the plugin's configured instance name (`plugin-name`), which can differ from the implementation's name. Use it in recovery commands such as `ze request plugin restart <name>`.

The correlation id is reset per direction: the engine and the plugin each allocate their own id space, and `MuxConn` routes by verb.

## The record-answer sequence

`execute-command` and `dispatch-command` answer with a sequence instead of one
`ok` line, on every connection, whether the answer is a built value or a walk
over a large collection. The field after the id is a three-byte word saying
what the line is:

| Word | The line is |
|---|---|
| `top` | the head, which opens the answer |
| `row` | one record the command produced |
| `bad` | one record it rejected; the walk goes on |
| `end` | the terminator, which ends the answer |
| `wrn` | the terminator of a command that completed and states a warning |
| `sum` | the terminator of a streamed answer that states scalars beside its rows, such as a count of them |
| `nay` | the whole answer to a command text naming no command |

The head carries a second three-byte word saying how the records read: `doc`
for one document (the whole answer is that one value), `map` for one map of
names to values per record, or `tab` for one positional row per record, read
against declared column names.

Every field after those is positional: a NUMBER is decimal digits closed by a
space or the line end, and a TEXT is decimal digits, a colon, then that many
BYTES (a byte count, never a character count, so an empty text is `0:`).

```text
#17 top doc 0: 0:
#17 row 34:{"status":"running","uptime":3600}
#17 end 1 0 0:
```

The head's two trailing fields are the envelope name and the column names
(both empty here, so the document carries its own shape). The `row` line
states its payload's byte count, then those bytes. The terminator states the
record count, the rejected-record count, and an operational message (empty
here).

A plugin that reads `execute-command` or `dispatch-command` with a
single-line RPC helper reads only the head's tail and misses the rest. Read
the full sequence: wait for `top`, collect `row`/`bad` lines until `end`, `wrn` or `sum`, and
take the terminator's counts and message as the answer's outcome. Neither line
states a verdict; it is derived: no rejected row and no message is `done`, a
`wrn` terminator is `warning`, records plus rejected rows is `partial`, a
message over no record is `error`, a message over records is `aborted`, and no
terminator at all is `truncated`.
<!-- source: pkg/plugin/rpc/answer_write.go -- WriteRecordAnswer, WriteDocumentAnswer -->
<!-- source: pkg/plugin/rpc/collapse.go -- CollapseAnswer, CollapseRecords -->

## What an external plugin can do

Everything an in-tree Go plugin can do, with the exception that in-process optimisations (DirectBridge, shared memory access) are not available. From the API surface:

- Receive BGP and multi-namespace bus events as JSON (or text).
- Declare and serve commands (`execute-command`) and custom pipe operations (`pipes` in Stage 1), which receive the parsed `PipeOperation` stages alongside the command.
- Serve interactive sessions, for a command declared with `"interactive": true` and `"interactive-one-shot": "bounded"`. Ze sends `interactive-open`, `interactive-input`, `interactive-resize`, `interactive-signal` and `interactive-close`; the plugin answers with `interactive-output` and `interactive-exit`. Each message carries 1 to 16384 bytes as base64.
- Answer for a protocol on a shared command another owner opened to providers (`protocol-providers` in Stage 1).
- Encode and decode NLRI for a registered address family.
- Extend Ze with their own YANG modules (`schemas` in Stage 1): `-conf` for configuration roots or augments, `-cmd` for CLI commands, and `-api` for MCP, REST, and gRPC parameters.
- Accept `policy address-group` names in its own config: a leaf of type `policy:address-member` arrives with its prefixes in `resolved`, and a change to the group alone reaches the plugin. See [YANG schema](yang-schema#policy-address-groups-in-your-config).
- Verify and apply config diffs at reload time. A plugin that reads config must answer `config-apply`, or declare that it applies nothing; one that does neither refuses every reload that changes a section it reads, so the commit fails rather than being accepted and ignored.
- Re-declare its OPEN capabilities on each reload, which the engine installs when the reload commits.
- Inject BGP capabilities into OPEN.
- Validate incoming OPEN messages.
- Install and remove routes in the system routing tables (`route-install`, `route-remove`). Each entry names its table with `table-id`; 254 is the main table.
- Run as a routing protocol: with `routing-distance-key` and `defer-routing-activate` in Stage 1, Ze sends `routing-activate` once interfaces and management are up, in the order of the configured route distances.
- Hold a peer back until a filter has its data. See [Holding a peer until a filter is ready](#holding-a-peer-until-a-filter-is-ready).
- Emit events onto the bus for other plugins to consume.
- Dispatch commands through the engine (`dispatch-command` and `dispatch-command-args`). Both honor pipe chains identically to `ze cli -c`. Dispatched commands are checked against the endpoint's compiled `authz` command-prefix profile (`cli:<command path>` in the compiled bus filter).
- Raise and clear problems on the daemon's report bus with `ze-plugin-engine:report-issue` (fields `action`, `severity`, `code`, `subject`, `message`, `fix`). The engine sets the source from the plugin's configured name and refuses an unregistered code, an oversized field and more than 60 raises a minute. A forked plugin must use this route: its own copy of the report bus is read by nothing.
- Answer doctor checks (`ze-plugin-callback:doctor-check`), each finding carrying `fix`, the command that clears it.
- Answer dataplane drift checks (`ze-plugin-callback:drift-check`) for declared `drift-subsystems`, powering `show system drift` and `doctor-dataplane-drift`.
- Answer runtime inspection (`| plugin <name>` on `show system goroutines`, `show system profile`, `show runtime memory`, `show system memory`, and `show log recent`). In the Go SDK, runtime inspection runs on an independent worker goroutine so it answers even when the plugin's ordinary event loop is deadlocked. If an external plugin is wedged, disconnected, or non-Go, the daemon never sends a terminating signal. Instead, it returns a non-lethal fallback payload carrying Linux `/proc/<pid>` metrics and up to 32 lines of `stderr-tail`.

## Bus configuration and delivery queue

Declare external plugins as endpoints under `bus { }`:

```text
bus {
    endpoint collector {
        external {
            run "/usr/local/bin/collector";
            timeout 10s;
            on-exit withdraw;
        }
        encoding json;
        delivery-queue-max 65536;
        receive {
            allow [ bgp:update bgp:state ];
            from  [ /bgp/peer/upstream ];
        }
        send {
            allow [ cli:show ];
        }
    }
}
```

- `external { run; respawn; timeout; on-exit withdraw|keep; }` configures how Ze starts, restarts, and cleans up the process. `run` goes to `/bin/sh -c`, so the host needs a shell; an appliance image has none. Write `respawn true` only for a plugin that declares `failure-policy restart`: Ze does not start otherwise (see [When your plugin fails](go-plugins#when-your-plugin-fails)). `on-exit withdraw` is the default, while `keep` preserves ExaBGP compatibility.
- `send` and `receive` compile into per-participant bus filters and command-prefix `authz` profiles (`cli:<prefix>`). Refused sends increment `ze_bus_send_refused_total{participant,message}`.
- Inbound events flow through a bounded lossless growable FIFO delivery queue: it starts at 64 entries, grows up to `delivery-queue-max` (`64..1048576`, default `65536`), dispatches up to 512 events per batch, and shrinks back to 64 once drained. Queue depth and ceiling waits are exposed by `ze_plugin_delivery_queue_depth{plugin}` and `ze_plugin_delivery_backpressure_waits_total{plugin}`.

## External YANG schemas and query mode

At `ze start`, the daemon parses `bus` and `environment` first, starts every declared external endpoint, reads each plugin's Stage 1 `schemas` list (`-conf`, `-cmd`, `-api`) while holding Stage 1, joins and publishes those modules once for the daemon's lifetime, and then parses the full configuration.

External endpoint declarations and their YANG modules are fixed until Ze restarts:

- A reload that adds, removes, or changes an `external` endpoint declaration is refused under `doctor-config-reload-refused`.
- A restarted plugin that declares different YANG modules than at boot fails Stage 1 under `doctor-plugin-schema-changed`.
- Invalid or clashing modules refuse startup under `doctor-plugin-schema-refused`.
- A declared plugin that fails to declare at boot records `doctor-plugin-schema-undeclared`.

Offline configuration commands (`ze config validate`, `fmt`, `dump`, `diff`, `graph`, `migrate`, `completion`, and `edit`) start declared external programs in query mode (`ZE_PLUGIN_MODE=declare`, never running their main loop) when no daemon answers. In query mode, the plugin writes its Stage 1 `declare-registration` line to stdout and exits 0 without opening sockets, files, or timers. The Go SDK provides `sdk.RunOrDeclare(declaration, start)`, which never calls `start` in declare mode. A non-Go plugin implements the `ZE_PLUGIN_MODE=declare` check itself: it writes one line, `#1 ze-plugin-engine:declare-registration` and the declaration as compact JSON, and sends every banner and log line to stderr.

### Checking a program

`ze show plugin conformance run "<run string>"` starts the program in query mode and judges what it wrote, with no daemon and no config file. It works for a program in any language, exits 0 when no check failed and 1 when one did. In a running Ze, `request plugin conformance name <endpoint>` runs the same checks on a configured endpoint. [Testing](plugin-testing#checking-that-a-program-is-a-valid-plugin) explains the report.

### Naming and placement

An `external` endpoint name is 1 to 64 letters, digits, and hyphens, starting with a letter or digit (`collector` and `looking-glass` are accepted, while `my_plugin` and `feed.v2` are not). The forked process authenticates under that name, so commit refuses any other form. A process that connects back under a refused name or with a wrong token is refused and reported in `ze doctor` under `doctor-plugin-connect-back-refused`.

A plugin whose registration marks it in-daemon only (`RunsInProcessOnly`) cannot run as an `external` endpoint or with `process separate;`. `ze doctor` reports that block under `doctor-plugin-external-unsupported`.

A plugin left stopped by its failure policy or the respawn limit comes back with `ze request plugin restart <name>`, without restarting Ze (see [Plugin development](plugin-development#restarting-a-plugin)).

## Holding a peer until a filter is ready

A filter that judges routes against data it fetches judges them wrongly until that data is stored. Declare `"peers-wait": true` on the filter in Stage 1. Ze then asks the plugin before it starts a peer whose import chain runs the filter:

```text
#7 ze-plugin-callback:peer-ready {"peer":"edge1","address":"192.0.2.7","remote-as":65001,"filters":["import"]}
#7 ok {"answer":"wait","reason":"no prefix list is stored for AS65001","fix":"<the command that fetches it>"}
```

| Answer | Meaning |
|---|---|
| `ready` | The filters hold everything they need for the peer. |
| `wait` | The peer must not start. `reason` and `fix` are required, each one line of at most 512 bytes. |
| `needs-as` | The answer depends on the AS number, and the question carried no `remote-as`. Ze asks again once it has read the peer's OPEN. |

- Answer from what the plugin already holds, and never fetch inside the callback. No answer within 5 seconds, an error, or a stopped plugin all mean the peer waits.
- When the data arrives, emit `bgp:peer-readiness-changed` with `{"peers": ["edge1"]}`, naming each peer by name or address. Declare the message in Stage 1. The notice makes Ze ask again; Ze also asks every 10 seconds.
- Ze asks once more just before the session is Established. Any answer but `ready` ends the session with Cease / Other Configuration Change, and the peer waits. An Established session is never asked about.
- Stage 1 refuses `peers-wait` on an export-only filter.

In the Go SDK the handler is `OnPeerReady`. [bgp-filter-irr](bgp-filter-irr#a-peer-waits-for-its-list) shows what an operator sees while a peer waits.

## Show enricher callbacks

External plugins can contribute data to `show` commands via the enricher protocol. At registration (Stage 1), declare enricher support in the `declare-registration` payload. At runtime, the engine sends `ze-plugin-callback:enrich-show` requests when a `show` command needs plugin-contributed data. The plugin returns a JSON object with its fields within a 2-second timeout. If the plugin does not respond in time, the show command proceeds without its data. An enricher that failed to register or whose last call failed is reported by `show doctor` under `doctor-plugin-enricher-unavailable`, naming the plugin, the command and the key.

## Writing one in a language that is not Go

The protocol is text and JSON. Any language that can open a TLS socket, read newline-terminated lines, and parse JSON can implement it.

The moving parts to get right:

- Line framing: every message is one line terminated with `\n`.
- Correlation: maintain a monotonic id counter for outgoing requests and route incoming `ok`/`error` back to the caller.
- Multiplexing: the same connection carries requests in both directions. Your reader must distinguish method-name verbs (which are incoming requests) from `ok`/`error` (which are responses to your outgoing requests).
- The 5-stage startup flow, in order.
- Chain validation against `ZE_PLUGIN_CA_PEM` in the TLS handshake, before the token is sent.
- `protocol-version` in the stage-1 declaration.
- `ZE_PLUGIN_MODE=declare`, answered before anything else the program does.
- EOF as a clean shutdown: a daemon stop closes the connection without `bye`.

The [Python example](https://github.com/ze-software/ze/tree/main/examples/plugin/python) is a complete plugin with no Go SDK: a one-file library over the wire protocol, and a plugin that brings its own config, command and rpc modules. Its [Go twin](https://github.com/ze-software/ze/tree/main/examples/plugin/go) answers the same two commands. None of this requires generated stubs.

## See also

- [Plugin development index](plugin-development) for when to pick external over in-tree Go.
- [Go plugins](go-plugins) for the SDK-driven path.
- [In-tree plugin protocol reference](https://github.com/ze-software/ze/blob/main/docs/plugin-development/protocol.md) for the full wire protocol and every RPC.

> Adapted from [main/docs/plugin-development/protocol.md](https://github.com/ze-software/ze/blob/main/docs/plugin-development/protocol.md).
