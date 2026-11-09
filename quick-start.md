> **Pre-Alpha.** This page describes behavior that may change.

You have a built `ze` binary. This page gets a BGP session up in about five minutes. By the end you will have a running daemon, one peer, one announced prefix, and a CLI that talks to the daemon over SSH.

If you have not built Ze yet, read [Install](install) first.

## Initialize credentials

Ze runs an SSH server on localhost for every CLI call. This keeps the control plane authenticated even when multiple users share the host. You set up the credentials once, in the folder that will hold the example config:

```bash
export ZE_CONFIG_DIR="$PWD"
bin/ze init
```

The prompt asks for a username, a password, an SSH host (defaults to `127.0.0.1`), a port (defaults to `2222`), and an instance name (defaults to the hostname). Passwords are stored bcrypt-hashed in Ze's local store, a `database/` directory in the configuration folder.

You can script this:

```bash
echo -e "admin\nsecret" | bin/ze init
```

Running `ze init` a second time refuses with `database already exists`. If you need to start over, stop the daemon and run `ze init --force`. The old store is kept as `database.replaced-<stamp>` once the fresh one is in place. `--force --yes` confirms the replacement in a script, and the replacement refuses while any process owns the store. To start from an existing backup instead, run `ze init --from <file>`, which imports a local blob; see [Backup and restore](backup-and-restore).

## Write a minimal config

Save this as `example.conf`:

```
static {
    table default {
        route 172.16.0.0/24 {
            next {
                hop 10.0.0.1 {
                }
            }
        }
    }
}

redistribute {
    destination bgp {
        import static
    }
}

bgp {
    router-id 10.0.0.1
    session {
        asn {
            local 65000
        }
    }

    peer test-peer {
        connection {
            remote {
                ip 10.0.0.2
            }
            local {
                ip 10.0.0.1
            }
        }

        session {
            asn {
                local 65000
                remote 65001
            }
            family {
                ipv4/unicast {
                    prefix {
                        maximum 1000000
                    }
                }
            }
        }

        filter {
            export {
                final accept
            }
        }

        update {
            attribute {
                origin igp
                next-hop 10.0.0.1
            }
            nlri {
                ipv4/unicast add 192.168.1.0/24
            }
        }
    }
}
```

This advertises two prefixes to `test-peer`, one by each of the two ways a prefix gets into BGP:

- **Redistribution** (`172.16.0.0/24`): a `static` route pulled into BGP by the top-level `redistribute { destination bgp { import static } }` block. Every source protocol (`static`, `connected`, `kernel`, `ospf`, `isis`, ...) redistributes into any destination the same way.
- **Direct announcement** (`192.168.1.0/24`): a prefix declared inline in the peer's `update {}` block, sent when the session establishes. The automatic End-of-RIB marker follows Ze's own routes; `behavior { manual-eor true }` suppresses the marker, not the routes.

The `filter { export { final accept } }` block is required: `test-peer` is an EBGP peer (AS 65001), and with no export policy Ze sends an EBGP peer no routes at all (RFC 8212 Section 3), originated ones included. See [Policies](policies).

No `plugin` block is needed: the RIB plugin loads on its own. A `process` binding, which attaches a plugin or your own program to a peer, is the advanced route; see [Plugins](plugins).

## Validate and start

Always validate before starting:

```bash
bin/ze config validate example.conf
```

You should see `configuration valid: example.conf` (add `-v` to see peer and plugin counts). Then start the daemon:

```bash
bin/ze start example.conf
```

The config path is a value, so it follows the `start` keyword. A bare `ze example.conf` is refused with `unknown command: example.conf` (exit 1): position 1 is reserved for commands, and the only free-form value there is `-`, which reads the config from stdin. With no file, `ze start` uses the config the store names, and refuses with exit 1 if the store's instance name cannot be read; `ze doctor` checks the store.

Ze logs to stderr. The default level is `warn`, so silence is a good sign. Add `-d` for debug logging while you are getting a feel for what is happening:

```bash
bin/ze -d start example.conf
```

## Verify

Open another terminal. Keep `ZE_CONFIG_DIR` set there too, so the CLI reads the credentials from the same folder. All these commands talk to the daemon over the SSH control channel you set up with `ze init`:

```bash
bin/ze status                      # is the daemon alive?
bin/ze cli -c "show bgp peer list"              # list configured peers
bin/ze cli -c "show bgp peer test-peer detail"  # peer state and counters
bin/ze cli -c "monitor event"                   # live event stream, Ctrl-C to exit
```

If the peer is in `IDLE` or `CONNECT` and stuck there, the other side is unreachable. That is expected for this example: `10.0.0.2` is almost certainly not live on your box.

## Test without a real peer

To see a session actually come up, use the bundled sink peer. It accepts any BGP session and replies with keepalives:

```bash
bin/le test peer --mode sink --port 1179 --asn 65001
```

Point your config at `127.0.0.1:1179` and restart Ze. The session will go to `ESTABLISHED` and your announced prefix will appear in the sink peer's log.

## Stop and restart

```bash
bin/ze signal stop       # graceful shutdown, no GR marker
bin/ze signal restart    # graceful restart with GR marker, preserves routes
```

## Next

- [CLI Tour](cli-tour) for the interactive editor.
- [Web UI Tour](web-ui-tour) for the browser.
- [Configuration](configuration) when you want more than one peer.

> Adapted from [main/docs/guide/quickstart.md](https://github.com/ze-software/ze/blob/main/docs/guide/quickstart.md).
