> **Pre-Alpha.** This page describes behavior that may change.

Configuration in Ze is one tree, validated by one set of YANG schemas, edited from any of the five operator surfaces (CLI, web UI, Looking Glass, MCP, REST API), committed atomically, and rolled back as a unit. There is no separate "running" file and "candidate" file living in the daemon's head. There is the committed config, your private draft on top of it, and the operations you use to move between them.

## The mental model

Every field in Ze has a YANG type and a YANG path. Built-in YANG schemas compile at build time, while external plugins supply their YANG modules at startup. The CLI prompts, the web UI forms, the validation messages, and the wire format the MCP server speaks all come from the same schemas, which means a config you can write at the CLI is exactly the config the web UI will let you write, and the validators that run before commit are the same in both places.

Plugin endpoints and message wiring live under `bus { ... }`, which replaces the retired `plugin { }` and `attach process` blocks. Inside the editor, `show | implied` (and `show config running | implied` in operational mode) reveals registered defaults such as auto-loaded endpoints, default bus wiring, and auto-inserted filter steps alongside your written configuration.

When you connect, Ze gives you a per-user draft session sitting on top of the committed tree. Edits go into your draft. Other users see their own drafts and the last committed version, not yours. Your draft survives disconnection, so you can leave a half-finished change and come back to it.

## The four operations

The operator workflow is the same one a JunOS or Cisco IOS user already knows.

```text
ze# edit bgp peer upstream            # Drop into the peer subtree
ze[bgp peer upstream]# set timer receive-hold-time 180
ze[bgp peer upstream]# top
ze# show | compare                    # See your pending changes
ze# commit now                        # Apply atomically
```

`show | compare` shows your draft against the committed tree. `commit now` runs the schema validators, then applies your draft as one atomic change. If validation fails, nothing is applied: your draft is still there for you to fix. A bare `commit` is refused so a typo never applies a configuration.

Every committed config is kept. `show | history` lists the revisions with their numbers, and `rollback <N>` loads one back into your draft for you to check and commit. If you suspect a change might lock you out (you are editing the SSH config, you are tightening firewall rules, you are touching peer authentication on a peer you are connected through), use `commit confirmed <N>`. It applies the change, starts an N-second rollback timer, and reverts unless you type `commit accept` before the timer expires.

`discard all` throws away your draft if you change your mind before committing, and `discard <path>` drops one part of it.

## Hot reload, not daemon restart

Commits never restart the daemon. The new tree is hot-applied: the parts of Ze that care about a given subtree are notified, and they reconfigure in place. Adding or removing a peer is online. Changing a peer's addresses, its MD5 password, or a capability that both ends negotiate restarts that peer's session.

A commit applies interface and address changes first, then SSH access, then routing. When it changes several routing protocols, Ze starts them in the order of their configured `rib distance`, lowest first, one second apart. Unchanged parts are skipped.

If you would rather edit a config file out of band (in your editor of choice, in a Git working tree, in an Ansible template) you can. `ze config validate myconfig.conf` runs the same validators against the file. `ze config import myconfig.conf` stores it as the new active version and keeps the previous one for rollback, so validate the file before you import it.

## What the schemas enforce

The validators run at every commit, every CLI submit, every web UI save, and every `ze config validate`. They are not advisory.

A few of the rules worth knowing about up front:

- Required fields must be present after inheritance is resolved (`ze:required`). For a BGP peer that means the remote IP, the remote AS, and the local AS, any of which can be inherited from a group or from the global BGP block.
- A missing YANG mandatory node refuses the same way on every surface, including one below a non-presence container the file leaves out (RFC 7950 Section 7.6.5), in every top-level section the file writes. In `bgp`, a global `router-id` or `session asn local` that every peer resolves counts as present, and a `bgp` section with no `peer` and no `group` needs neither. A mandatory node missing inside a `peer` or `group` entry is refused, even when a group would supply its value at run time.
- Every negotiated address family must have a `prefix { maximum }`. Ze refuses to start without it. This is RFC 4486 and it exists because nobody actually wants what happens when you forget.
- Unknown keys are rejected with a suggestion for the closest valid one. Typos do not silently disappear.

## Inheritance

The BGP subtree uses three levels: `bgp { }` globals, `bgp { group { } }` defaults for a group, and `bgp { peer { } }` overrides for a single peer. Container nodes (`capability`, `family`, `timer`) are deep-merged. Leaf values override. You set what is common at the BGP or group level and let peers override only what is genuinely peer-specific.

## See also

- [BGP peers](peers) for the per-peer settings.
- [CLI tour](cli-tour) for the operator workflow in five minutes.
- [Web UI tour](web-ui-tour) for the same operations through a browser.

> Adapted from [main/docs/features/configuration.md](https://github.com/ze-software/ze/blob/main/docs/features/configuration.md) and [main/docs/guide/configuration.md](https://github.com/ze-software/ze/blob/main/docs/guide/configuration.md).
