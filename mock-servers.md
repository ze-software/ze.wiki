> **Pre-Alpha.** This page describes behavior that may change.

The functional test harness and its mock servers live in `le`, the development launcher (they were the separate `ze-test` program). `./le test <suite>` drives the `.ci` functional test files, and `./le mock <name>` runs a set of built-in mock servers that stand in for external services during testing. Each mock is deterministic: given the same input, it returns the same output, so functional tests are reproducible without network access or third-party dependencies.

## Mock servers

| Command | Description |
|---|---|
| `./le mock cymru` | Fake Team Cymru DNS server returning deterministic ASN-to-name TXT records. |
| `./le mock dns` | Deterministic DNS mock. |
| `./le mock httpd` | Serves a directory over HTTP for tests. |
| `./le mock irr` | Fake RPSL whois server for IRR AS-SET expansion and prefix lookups. |
| `./le mock lg` | A looking glass whose engine fails, for error-path tests. |
| `./le mock peeringdb` | Fake PeeringDB HTTP server returning deterministic prefix counts derived from ASN. |
| `./le mock radius` | Mock RADIUS server (RFC 2865) for AAA admin-auth testing. |
| `./le mock rpki` | Deterministic RPKI RTR cache server (validation state derived from IP prefix modulo). |
| `./le mock rtr` | RTR cache server with explicit VRPs via `--vrp` and ASPA records via `--aspa` (RTR v2). |
| `./le mock syslog` | Syslog receiver that can match a regex pattern and exit on match (for assertions). |
| `./le mock tacacs` | Mock TACACS+ server (RFC 8907) for AAA testing. |

## Test tools

| Command | Description |
|---|---|
| `./le test bgp` | Run BGP functional tests (encoding, plugin, decoding, parsing, reload, chaos). |
| `./le test peer` | BGP test peer with sink, echo, and check modes for session-level testing. |
| `./le test replay` | Replay a captured BGP session. |
| `./le test editor` | Run editor functional tests from `.et` files (config editing, completion). |
| `./le test ui` | Run UI functional tests from `.ci` files (CLI completion, editor features). |
| `./le test web` | Run web browser functional tests from `.wb` files. |
| `./le test mcp` | MCP client that sends commands to the daemon via its MCP endpoint. |
| `./le test managed` | Run managed config functional tests (hub config, per-client auth, fleet management). |
| `./le test fixture` | Run one compiled `.ci` fixture helper. |
| `./le test fail-syscall` | Run a command with one syscall failing. |
| `./le dns query` | Send one DNS query and print every reply field. |

## Usage

Each mock is invoked as `./le mock <name> [flags]`, and each test tool as `./le test <name> [flags]`. A help word after the command asks the tool for its own flag list.

### Running functional tests

```bash
./le test bgp encode --all            # Run all encoding tests
./le test bgp plugin --list           # List available plugin tests
./le test editor --all                # Run all editor tests
./le test ui --all                    # Run all UI tests
./le test web --all                   # Run all web browser tests
./le test managed --all               # Run all managed config tests
```

### Starting mock servers

```bash
./le test peer --mode sink --port 1179          # BGP sink peer on port 1179
./le mock rpki --port 3323                      # Deterministic RPKI cache
./le mock rtr --port 3323 --vrp 10.0.0.0/8,24,65001   # Explicit VRP mock (RTR v1)
./le mock rtr --port 3323 --vrp 10.0.0.0/8,24,65001 --aspa 64502:64501  # VRP + ASPA (RTR v2)
./le mock cymru --port 5553                     # Team Cymru DNS mock
./le mock irr --port 4343                       # IRR whois mock
./le mock peeringdb --port 8080                 # PeeringDB HTTP mock
./le mock syslog --port 5514 --pattern "ERROR"  # Syslog with pattern match
```

### MCP client

```bash
./le test mcp --port 8080 < commands.txt
```

Reads Ze commands from stdin (one per line), sends each via MCP `ze_execute` to the daemon, and prints the responses. Lines starting with `#` are comments, and `wait <duration>` pauses between commands.

## Testing against other BGP daemons

The mocks stand in for external services, but they do not generate FRR or BIRD configs. Running the same chaos scenario against FRR (`bgpd`) or BIRD is handled by the chaos orchestrator (`./le chaos run`), which generates the matching daemon config and can fork the daemon directly. See [Chaos testing: multi-daemon](chaos-testing#multi-daemon-frr-and-bird).

## See also

- [Testing](testing) for the full test suite overview.
- [Chaos testing](chaos-testing) for the chaos orchestrator and FRR/BIRD multi-daemon runs.

> Adapted from [main/docs/functional-tests.md](https://github.com/ze-software/ze/blob/main/docs/functional-tests.md).
