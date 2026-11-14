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

There is a standalone mode where the plugin uses stdin and stdout with inline MuxConn framing instead of TLS. That mode exists for debugging, for the ExaBGP bridge, and for running a plugin under `ze exabgp plugin` from the command line.

## The 5-stage startup

Every plugin goes through five stages before it enters the runtime event loop. The Go SDK handles the flow for you through `Plugin.Run()`. For a non-Go external plugin, you implement the stages yourself.

1. **`declare-registration`** (plugin → engine). The plugin declares its `protocol-version`, families, commands, dependencies, config roots it wants to receive, its YANG schema, any named route filters (with the route fields each reads and sets), any show enrichers, and optionally its `failure-policy` (`restart`, `ignore` or `fatal`, `ignore` when omitted; see [Go plugins](go-plugins#when-your-plugin-fails)). The engine validates the declaration and replies `ok` with the protocol version both sides speak from then on: the lower of the two. A declaration with no `protocol-version` is refused with an error naming the version to declare. Version `1` is the current contract.
2. **`configure`** (engine → plugin). The engine delivers the plugin's config sections as a list of `{root, data}` pairs. The plugin parses them and replies `ok`, or rejects the config with an error (which aborts startup).
3. **`declare-capabilities`** (plugin → engine). The plugin declares any BGP capabilities it wants the engine to inject into OPEN messages to specific peers. Encoding is `hex`, `b64`, or `text`.
4. **`share-registry`** (engine → plugin). The engine sends the full command registry from every other loaded plugin. Informational: the plugin uses it to route command dispatches.
5. **`ready`** (plugin → engine). The plugin signals readiness with any startup subscriptions (event types, peer filters, format preference). The subscription is attached atomically to the ready signal so no event is lost in the race.

After stage 5, the engine can send `deliver-event` and `execute-command` requests at runtime, and `config-verify` and `config-apply` on a reload. The plugin can send `update-route`, `emit-event`, `subscribe-events`, `dispatch-command`, and a handful of codec helpers back.

`bye` (with a reason string) is sent only when the plugin is removed live from the config or its subsystem stops. A daemon stop sends no `bye`: the engine closes the connection, and the plugin must treat EOF as a clean shutdown.

## A wire-level example

Stage 1 registration, then a stage-2 configure, then a runtime event delivery.

```text
#1 ze-plugin-engine:declare-registration {"protocol-version":1,"families":[{"name":"ipv4/flow","mode":"both","afi":1,"safi":133}],"commands":[{"name":"flowspec status","short-help":"Show FlowSpec status"}],"wants-config":["bgp"]}
#1 ok {"protocol-version":1,"plugin-name":"flowspec"}

#1 ze-plugin-callback:configure {"sections":[{"root":"bgp","data":"{\"bgp\":{\"peer\":{...}}}"}]}
#1 ok

#42 ze-plugin-callback:deliver-event {"event":"{\"type\":\"state\",\"bgp\":{\"peer\":{\"address\":\"10.0.0.1\"},\"state\":\"up\"}}"}
#42 ok
```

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
the full sequence: wait for `top`, collect `row`/`bad` lines until `end`, and
take the terminator's counts and message as the answer's outcome. Neither line
states a verdict; it is derived: no rejected row and no message is `done`, a
`wrn` terminator is `warning`, records plus rejected rows is `partial`, a
message over no record is `error`, a message over records is `aborted`, and no
terminator at all is `truncated`.
<!-- source: pkg/plugin/rpc/answer_write.go -- WriteRecordAnswer, WriteDocumentAnswer -->
<!-- source: pkg/plugin/rpc/collapse.go -- CollapseAnswer, CollapseRecords -->

## What an external plugin can do

Everything an in-tree Go plugin can do, with the exception that in-process optimisations (DirectBridge, shared memory access) are not available. From the API surface:

- Receive BGP events as JSON.
- Declare and serve commands (`execute-command`).
- Encode and decode NLRI for a registered address family.
- Extend the config tree with a YANG schema.
- Verify and apply config diffs at reload time. A plugin that reads config must answer `config-apply`, or declare that it applies nothing; one that does neither refuses every reload that changes a section it reads, so the commit fails rather than being accepted and ignored.
- Re-declare its OPEN capabilities on each reload, which the engine installs when the reload commits.
- Inject BGP capabilities into OPEN.
- Validate incoming OPEN messages.
- Emit events onto the bus for other plugins to consume.
- Dispatch commands through the engine. A dispatched line holding a pipe character outside double quotes is refused: send the command's own filters as arguments.
- Raise and clear problems on the daemon's report bus with `ze-plugin-engine:report-issue` (fields `action`, `severity`, `code`, `subject`, `message`, `fix`). The engine sets the source from the plugin's configured name and refuses an unregistered code, an oversized field and more than 60 raises a minute. A forked plugin must use this route: its own copy of the report bus is read by nothing.
- Answer doctor checks (`ze-plugin-callback:doctor-check`), each finding carrying `fix`, the command that clears it.

### Naming and placement

An `external` name is 1 to 64 letters, digits and hyphens, the first a letter or digit: `collector` and `looking-glass` are accepted, `my_plugin` and `feed.v2` are not. The forked process authenticates under that name, so the commit refuses any other form. A process that connects back under a refused name, or with a token ze did not issue for that name, is refused; `ze doctor` lists it under `doctor-plugin-connect-back-refused`, naming the claimed name and never the token.

A plugin whose registration says it works only inside the daemon cannot run from an `external` block: it would start and do nothing. `ze doctor` reports such a block under `doctor-plugin-external-unsupported`, with the `internal` block to use instead.

A plugin left stopped by its failure policy or the respawn limit comes back with `ze request plugin restart <name>`, without restarting ze (see [Plugin development](plugin-development#restarting-a-plugin)).

## Query mode

Ze can start a plugin only to ask what it declares, with no daemon and no hub. It sets `ZE_PLUGIN_MODE=declare`; the plugin writes its stage-1 `declare-registration` line to stdout and exits 0, without opening files, dialing, binding or starting timers. The Go SDK does this through `sdk.RunOrDeclare(declaration, start)`, which never calls `start` in that mode. A non-Go plugin implements the same check itself.

## Show enricher callbacks

External plugins can contribute data to `show` commands via the enricher protocol. At registration (Stage 1), declare enricher support in the `declare-registration` payload. At runtime, the engine sends `ze-plugin-callback:enrich-show` requests when a `show` command needs plugin-contributed data. The plugin returns a JSON object with its fields within a 2-second timeout. If the plugin does not respond in time, the show command proceeds without its data. An enricher that failed to register or whose last call failed is reported by `show doctor` under `doctor-plugin-enricher-unavailable`, naming the plugin, the command and the key.

## Writing one in a language that is not Go

The protocol is text and JSON. Any language that can open a TLS socket (or use stdin/stdout in standalone mode), read newline-terminated lines, and parse JSON can implement it.

The moving parts to get right:

- Line framing: every message is one line terminated with `\n`.
- Correlation: maintain a monotonic id counter for outgoing requests and route incoming `ok`/`error` back to the caller.
- Multiplexing: the same connection carries requests in both directions. Your reader must distinguish method-name verbs (which are incoming requests) from `ok`/`error` (which are responses to your outgoing requests).
- The 5-stage startup flow, in order.
- Chain validation against `ZE_PLUGIN_CA_PEM` in the TLS handshake, before the token is sent.
- `protocol-version` in the stage-1 declaration.
- EOF as a clean shutdown: a daemon stop closes the connection without `bye`.

A Python implementation that mirrors the ExaBGP programmable model would read events from the connection, write update commands back, and use `execute-command` as the point where it extends the CLI with its own subcommands. A Rust implementation would use `tokio` for the async reader. A Ruby implementation would work through `OpenSSL::SSL::SSLSocket`. None of this requires generated stubs.

## See also

- [Plugin development index](plugin-development) for when to pick external over in-tree Go.
- [Go plugins](go-plugins) for the SDK-driven path.
- [In-tree plugin protocol reference](https://github.com/ze-software/ze/blob/main/docs/plugin-development/protocol.md) for the full wire protocol and every RPC.

> Adapted from [main/docs/plugin-development/protocol.md](https://github.com/ze-software/ze/blob/main/docs/plugin-development/protocol.md).
