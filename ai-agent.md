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

Ask it to use the ze skill, for example "use the ze skill and check my configuration". The agent reads the guide itself with `ze show skill ze`, the guide built into your binary, which names the entry points: config validation, diagnostic codes, repair plans and the `ze help ai --json` command reference. `ze show skills` lists the other bundled guides, and the agent loads the one it needs with `ze show skill <name>`. As the guides ship inside the binary, they match the code you run.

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
guide: the ze skill, read it with ze show skill ze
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

When the agent reaches a router over [MCP](mcp) (or REST, gRPC, SSH, the web), send the same commands over that connection, for example `create agent skill` through `ze_execute`. The router reads and writes nothing: it answers, per harness, the path relative to your home directory and the skill to write there on the agent's machine. That skill tells the agent to ask the router for `show skill ze` over the connection it already uses. No hook comes with it, as the hook needs a local `ze`.

## See also

- [MCP](mcp) to connect an agent to a running daemon.
- [Introspection](introspection) for `ze help ai` and the other discovery surfaces.
- The [command reference in the repository](https://github.com/ze-software/ze/blob/main/docs/guide/command-reference.md#create-agent-skill) for every state each agent command can answer.

> Adapted from [main/docs/guide/ai-agent.md](https://github.com/ze-software/ze/blob/main/docs/guide/ai-agent.md).
