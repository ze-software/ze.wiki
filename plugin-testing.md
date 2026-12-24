> **Pre-Alpha.** This page describes behavior that may change.

The Ze plugin SDK is designed to be testable. The `net.Pipe()` pair is the usual trick: one end becomes the plugin, the other end is the test driving the engine side. You simulate the five-stage startup, deliver events, execute commands, and assert against what the plugin did. No real daemon needed.

A program in any language can also be checked from outside, with no test code at all: start there.

This page covers the patterns that work. The full in-tree testing guide is at [`main/docs/plugin-development/testing.md`](https://github.com/ze-software/ze/blob/main/docs/plugin-development/testing.md).

## Checking that a program is a valid plugin

The conformance checker starts your program in query mode (`ZE_PLUGIN_MODE=declare`), reads the declaration it prints, and judges it with the daemon's own stage-1 checks. It needs no daemon and no config file.

```bash
ze show plugin conformance run "./my-plugin --flag"
ze show plugin conformance run "./my-plugin --flag" name acme-monitor
```

The value after `run` is the run string you would configure, as one quoted word. Each row has a `check`, a `stage`, a `verdict`, and for a row that did not pass a `reason` and a `fix`.

| Verdict | Meaning |
|---|---|
| `pass` | The check ran and the program conforms. |
| `fail` | The daemon would refuse this declaration, for the reason given. |
| `not-judged` | Nobody ran this check. The TLS connection, stages 2 to 5 and the runtime callbacks need a daemon. |

The command exits 0 when no row failed, 1 when one did, and 2 when the check did not run. A report with no failed row is not full conformance: read the `not-judged` rows, and test those behaviours under a daemon.

It runs only in your own shell, because a daemon never starts a program a remote caller names. For an external endpoint that is already in the running config, use `request plugin conformance name <endpoint>`, over any surface. It needs edit authorization.

## The test pair helper

Every test starts with a `net.Pipe()` and an `sdk.NewWithConn()` call. A small helper factors out the boilerplate.

```go
import (
    "net"
    "testing"

    "github.com/ze-software/ze/pkg/plugin/rpc"
    "github.com/ze-software/ze/pkg/plugin/sdk"
)

func newTestPair(t *testing.T) (*sdk.Plugin, *rpc.MuxConn) {
    t.Helper()

    pluginEnd, engineEnd := net.Pipe()
    t.Cleanup(func() {
        pluginEnd.Close()
        engineEnd.Close()
    })

    p := sdk.NewWithConn("test-plugin", pluginEnd)

    engineConn := rpc.NewConn(engineEnd, engineEnd)
    engineMux  := rpc.NewMuxConn(engineConn)
    t.Cleanup(func() { engineMux.Close() })

    return p, engineMux
}
```

`engineMux` is the engine-side driver. You use it to send callbacks into the plugin (`CallRPC`) and to read the plugin's outgoing requests (`Requests()`).

## Testing an event handler

The pattern is four steps: register the callback, run the plugin in a goroutine, drive the startup from the engine side, and deliver an event.

```go
func TestEventHandler(t *testing.T) {
    p, engineMux := newTestPair(t)

    eventReceived := make(chan string, 1)
    p.OnEvent(func(event string) error {
        eventReceived <- event
        return nil
    })

    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    errCh := make(chan error, 1)
    go func() {
        errCh <- p.Run(ctx, &sdk.Registration{})
    }()

    completeStartup(t, ctx, engineMux)

    eventInput := struct {
        Event string `json:"event"`
    }{
        Event: `{"type":"bgp","bgp":{"peer":{"address":"10.0.0.1"}}}`,
    }
    _, err := engineMux.CallRPC(ctx, "ze-plugin-callback:deliver-event", eventInput)
    require.NoError(t, err)

    select {
    case got := <-eventReceived:
        assert.Contains(t, got, "10.0.0.1")
    case <-time.After(time.Second):
        t.Fatal("event callback not called")
    }

    // Shutdown cleanly.
    byeInput := struct {
        Reason string `json:"reason"`
    }{Reason: "test-done"}
    _, _ = engineMux.CallRPC(ctx, "ze-plugin-callback:bye", byeInput)

    require.NoError(t, <-errCh)
}
```

`completeStartup` drives stages 1 through 5. The helper lives in `pkg/plugin/sdk/sdk_test.go` and is the one you borrow when writing new tests. If you write your own, answer stage 1 with the protocol version: the SDK refuses an empty `ok`.

```go
req := <-engineMux.Requests()
require.NoError(t, engineMux.SendResult(ctx, req.ID,
    &rpc.DeclareRegistrationOutput{ProtocolVersion: rpc.ProtocolVersion}))
```

## Testing a command handler

`OnExecuteCommand`'s answer is a head, its records and a terminator on the
wire, never one JSON line. `CallRPC` cannot read that sequence: it would take
the head line's tail as the whole payload. Use `CallAnswer` and collapse the
answer instead, which is the engine's own three steps:

```go
func executeCommand(t *testing.T, ctx context.Context, mux *rpc.MuxConn, input any) *rpc.ExecuteCommandOutput {
    t.Helper()

    answer, err := mux.CallAnswer(ctx, "ze-plugin-callback:execute-command", input)
    require.NoError(t, err)

    document, collapseErr := rpc.CollapseAnswer(answer)
    require.NoError(t, answer.Err(), "the answer must reach its terminator")
    require.NoError(t, collapseErr)
    return &rpc.ExecuteCommandOutput{Status: answer.Status, Data: document}
}
```

Read `answer.Err()` after the collapse, not before: the walk over `answer` is
what fills it.

## What to test

The handful of things that pay off most.

**The happy path for every command.** `OnExecuteCommand` with each registered command name, with valid arguments, asserting on the `(status, data)` return.

**The error paths only your handler knows.** A name the config does not hold, a target that does not answer. Ze itself refuses a missing argument, an invalid value and an unknown word from the command's YANG node, so the conformance check and a functional test cover those.

**`OnConfigure` with your YANG.** Load your YANG file, feed a matching JSON payload through `CallRPC("ze-plugin-callback:configure", ...)`, assert that your plugin's internal state reflects the config.

**Event subscription.** If your plugin receives events, assert that the messages are in the `receives` list of the stage-1 declaration that the plugin sent.

**`OnConfigVerify` rejects bad config.** The engine's reload path depends on this. A verify handler that never rejects anything does not actually protect you. A test that drives a reload needs `OnConfigApply` or `DeclareAppliesNothing` registered: without either, the SDK refuses the reload.

**`OnBye`.** The plugin should release its external resources when it is removed. Deliver a `bye` and assert that the hook ran. A daemon stop sends no `bye`, so close the connection too, and assert that `Run` returns nil and the cleanup after it ran.

## What not to test in the SDK harness

Things that belong in a different test layer:

- The wire format of the plugin protocol. That is `pkg/plugin/rpc`'s job.
- The 5-stage handshake itself. The SDK test suite already covers it.
- Integration with a real daemon. Use the functional test suite (`./le test`) for that. It spins up a real Ze and drives it through real commands.

## Real-daemon tests

When you want to test your plugin against the real engine, write a functional test: a `.ci` file under `test/plugin/` that starts a real Ze and drives it with real commands. [Testing](testing) describes the format.

```bash
./le test functional plugin
```

A plugin that ships inside Ze also owes a smoke fixture, `<package>/testdata/smoke.ci`: a small config that starts the plugin and wakes its workers. The smoke suite then checks that the plugin stays running.

```bash
./le test smoke check
./le test smoke run plugin <plugin-name>
```

`./le test smoke check` fails when a shipped plugin has no fixture.

`./le test mcp` is a client for the MCP server. Its `wait-established` step waits for a BGP session, which is how a script avoids racing the session.

These tests are slower than the SDK unit tests, and they test real behaviour against a compiled binary, which is exactly what you want before shipping a plugin.

## Fuzz testing

If your plugin parses external input (NLRI bytes, capability payloads, JSON from another process), write a fuzz harness. Ze has project-wide fuzz testing and the plugin's parser is no exception. The pattern is the same as any Go fuzz target.

```go
func FuzzDecodeNLRI(f *testing.F) {
    f.Add([]byte{0x00, 0x18, 0x0a, 0x00, 0x00})
    f.Fuzz(func(t *testing.T, data []byte) {
        _, _ = decodeNLRI(data)  // Must not panic.
    })
}
```

`./le test fuzz run` runs every fuzz target in the tree, and `./le test fuzz list` prints them.

## See also

- [Handlers](handlers) for the `On*` callbacks you will test.
- [Commands](commands) for the command surface.
- [Go plugins](go-plugins) for the SDK reference.
- [In-tree testing guide](https://github.com/ze-software/ze/blob/main/docs/plugin-development/testing.md) for the full version.

> Adapted from [main/docs/plugin-development/testing.md](https://github.com/ze-software/ze/blob/main/docs/plugin-development/testing.md).
