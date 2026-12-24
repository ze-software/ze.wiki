> **Pre-Alpha.** This page describes behavior that may change.

If you want an AI coding agent to test Ze for you, one command sets it up. `ze create agent skill` installs a skill named `ze` that sends the agent to the guide your installed `ze` serves, so the agent always works from the version you run. For Claude Code and Codex it also adds a session-start hook, so every new session starts knowing the Ze version, whether the daemon answers, and where the configuration is.

Give the agent a lab, not a live network.

## Before you start

`ze` must be installed on the machine the agent runs on, and on the path the agent sees: the skill and the hook both run `ze`. See [Quick Start](quick-start) to build and install it.

## Set the agent up

Run it as the user who runs the agent, on the machine the agent runs on:

```text
$ ze create agent skill
Ze set the ze skill up for each harness below. A refused row names its fix.

claude skill: created (harness found)
  /home/you/.claude/skills/ze/SKILL.md

claude hook: created (harness found)
  /home/you/.claude/settings.json

codex skill: created (harness found)
  /home/you/.agents/skills/ze/SKILL.md
  Codex, OpenCode and Pi all read this one file.

codex hook: created (harness found)
  /home/you/.codex/hooks.json
  Codex skips a new or changed hook until you trust it. To trust it, open Codex, run /hooks, and trust the hook that runs ze show agent context.
```

Ze sets up each harness whose configuration directory exists (`~/.claude`, `~/.codex`, `~/.config/opencode`, `~/.pi`). `ze create agent skill agent codex` sets up one harness even before its directory exists. A refused row says how to fix it, and the command then exits 1.

## Trust the hook in Codex

Codex does not run a new or changed hook until you trust it: open Codex, run `/hooks`, and trust the hook that runs `ze show agent context`. Do it again whenever `ze create agent skill` updates the hook. Ze never writes Codex's trust store, so it can tell you the hook is installed, not whether Codex trusts it.

## What to ask the agent first

Ask the agent to use the `ze` skill, for example "use the ze skill and check my configuration". The agent reads the guide built into your binary with `ze cli -c "show skill | limit name ze"` (add `| recursive` for the full guide: `show skill | limit name ze | recursive`, which works the same over SSH, MCP, REST and gRPC). `ze show skills` lists the other bundled guides, and the agent loads one with `ze cli -c "show skill | limit name <name>"`. Because the guides ship inside the binary, they match the code you run.

## Live diagnostics playbook

The bundled `ze` and `ze-diagnostics` skills include a live diagnostics playbook so an agent can diagnose a misbehaving daemon with minimal round-trips.

Start from a single diagnostics snapshot:

- CLI: `ze cli -c "show system diagnostics | json"`
- MCP tool: `ze_show_system` with `action: "diagnostics"` (or `ze_execute` with `show system diagnostics`)
- MCP resource: `resources/read` on `ze://diagnostics` (read-only, 5-second live-state TTL)

One call returns build version, component health, doctor findings, recent errors and active warnings, saved crash files, unhealthy plugins, reload status (with `last-operation-id`), recent warn/error logs, and process runtime vitals (`watchdog-running`, `stall-count`, `hung-handler-count`, `bad-packet-count`). Sections report `available: false` when a source is unreachable and `truncated: true` when lists are capped.

From that snapshot, the `ze-diagnostics` skill routes the agent to targeted follow-ups:

| Symptom | Follow-up commands |
|---|---|
| Crashes or recovered panics (`doctor-internal-defect`) | `show crashes \| limit name <file>` |
| Wedged handlers or daemon stalls | `show system watchdog`, `show system goroutines \| limit mode blocked`, and `show system trace \| limit id <id>` |
| Failed or slow config reloads | `show system reload \| history` and `show system reload \| status` |
| Cross-surface incident correlation | Append `\| limit operation <id>` to `show log recent`, `show event recent`, `show errors`, `show audit`, or `show system reload \| history` |
| CPU, memory, or lock contention | `show system profile type <cpu\|heap\|allocs\|mutex\|block\|goroutine> \| summary` |
| Pre-incident execution traces | `show system trace`, `request system trace snapshot`, and `show system trace \| limit id <id>` |
| Misbehaving internal or forked plugin | Append `\| limit plugin <name>` to `show system goroutines`, `show system profile`, `show runtime memory`, `show system memory`, or `show log recent` |
| Dataplane drift (`doctor-dataplane-drift`) | `show system drift` or `show system drift \| limit subsystem <name>` |
| Firewall drops or unexpected accepts | `show firewall trace table <t> [chain <c>] ...` |
| Malformed BGP frames or panic reproducers | `show system bad-packets \| limit protocol bgp` |
| Portable live diagnostic snapshot | `request support archive module log-ring,report,health,watchdog,bad-packets,drift,goroutines,event-ring,plugins,reload-history` |

Over daemon surfaces, `request support archive` saves the archive to the daemon store and returns an `archive-key` to read with `show data cat | limit key <key>`. Over MCP, agents pass pipe stages in the structured `pipe` array rather than inside argument strings.

## What it changed

| File | What Ze put there |
|---|---|
| `~/.claude/skills/ze/SKILL.md` | The `ze` skill, for Claude Code |
| `~/.claude/settings.json` | A session-start hook that runs `ze show agent context` |
| `~/.agents/skills/ze/SKILL.md` | The `ze` skill that Codex, OpenCode and Pi read |
| `~/.codex/hooks.json` | The same hook, for Codex |

`CLAUDE_CONFIG_DIR` moves both Claude Code files when it is set. `CODEX_HOME` moves only Codex's `hooks.json`: the skill Codex reads stays at `~/.agents/skills/ze/SKILL.md`. Ze appends its hook to the session-start list and keeps every other byte of the file, other tools' hooks included; a file it does not fully understand is refused and left alone. OpenCode and Pi get the skill only, as Ze knows no session-start hook format for them.

At each session start the hook adds a few lines like these to the agent's context:

```text
ze dev (built unknown)
daemon: not answering at 127.0.0.1:2222 (dial tcp 127.0.0.1:2222: connect: connection refused)
config directory: /etc/ze
guide: the ze skill, read it with ze cli -c "show skill | limit name ze"
```

It waits at most one second for the daemon and never fails the session. Without `ze` on the harness's path it prints nothing.

## Check the setup

```bash
ze show agent skill                  # what is installed, per harness; changes nothing
```

Run `ze create agent skill` again after you upgrade Ze: it rewrites what an older version wrote and leaves a current setup as it is.

## Remove the setup

```bash
ze delete agent skill                # remove what Ze wrote, from every harness found
```

Delete removes only what Ze wrote: a `SKILL.md` without Ze's marker line and every hook another tool added stay. Without `agent` it acts on every harness found, as `agent all` does; `agent <name>` limits it to one harness. Run `ze create agent skill` again after an upgrade; it rewrites what an older version wrote and leaves a current setup alone.

## An agent on another machine

When the agent reaches a router over [MCP](mcp) (or REST, gRPC, SSH, the web), send the same commands over that connection, for example `create agent skill` through `ze_execute`. The router reads and writes nothing: it answers, per harness, the path relative to your home directory and the skill to write there on the agent's machine. That skill tells the agent to ask the router for `show skill | limit name ze` over the connection it already uses. No hook comes with it, as the hook needs a local `ze`.

## An assistant inside your own ze cli session

This is the other direction: the model answers inside an interactive `ze cli` session, and your laptop reaches it. The router holds no API key and needs no internet access, because Ze opens a channel back through the SSH session you already have, and `ze cli` makes the call. Standard builds include it, and it does nothing until your laptop has a profile in `~/.config/ze/ai.conf`. A custom build can leave it out by dropping the `ze_ai` tag.

```text
request ai prompt explain why BGP peer 198.51.100.1 is not established
request ai chat
```

`request ai prompt <text>` runs one prompt. Every word after `prompt` is part of it. `request ai chat` opens a conversation that remembers earlier turns until you close it.

The assistant reads with `show` commands, asks you `[y/N]` before it runs an action, and stages configuration changes for you to review. It never commits them. The read-only profile is refused both commands. [SSH AI Assistant](ssh-ai-assistant) covers the profile file, the providers, the tools and what leaves the router.

## See also

- [MCP](mcp) to connect an agent to a running daemon.
- [SSH AI Assistant](ssh-ai-assistant) for the assistant inside your own `ze cli` session.
- [Introspection](introspection) for `ze help ai` and the other discovery surfaces.
- The [command reference in the repository](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md#create-agent-skill) for every state each agent command can answer.

> Adapted from [main/docs/guide/ai-agent.md](https://github.com/ze-software/ze/blob/main/docs/guide/ai-agent.md).
