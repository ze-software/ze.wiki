> **Pre-Alpha.** This page describes behavior that may change.

Ask a model about the router you are logged in to, from inside an interactive `ze cli` session. Your laptop connects to the model, so this works on a router with no internet access. The router opens a channel back through your SSH session. It holds no API key and no AI configuration, and it opens no extra listener.

This page is about a model that answers inside your own session. To let a coding agent on your machine drive Ze, see [Use Ze with an AI agent](ai-agent).

Prompts and command output can hold router data. Choose a model endpoint you are allowed to send it to.

## Ask your first question

Your account needs permission to run `request ai`. This example uses a model on your laptop that takes requests without a key, such as one served by Ollama, and assumes you have no `ai.conf` yet:

```bash
ze cli --remote router.mgmt:2222 --ai-endpoint http://127.0.0.1:11434/v1 --ai-model qwen2.5:32b
```

At the router prompt, ask:

```text
request ai prompt Explain what the states in show bgp peer mean. Do not make changes.
```

`Ctrl+C` cancels the turn. If Ze asks to run an action, `n` declines it.

| Symptom | What to check |
|---|---|
| Ze asks for an interactive session | Reconnect with `ze cli` and forwarding enabled. A one-shot `-c` command, REST, gRPC and MCP cannot use the assistant. |
| The client asks for a model or endpoint | With no active profile, pass both `--ai-model` and `--ai-endpoint`. |
| Ze names a profile that denies the request | The `edit` rules of your authorization profile must allow `request ai`. |
| SSH works but the model cannot be reached | Test the endpoint from the laptop. `127.0.0.1` in the example is the laptop, not the router. |

## Laptop configuration

`ze cli` reads its AI profiles from `~/.config/ze/ai.conf` (or `$XDG_CONFIG_HOME/ze/ai.conf`). It refuses a file that others can read, so run `chmod 0600 ~/.config/ze/ai.conf`. This file belongs to the laptop. It is not router configuration.

```text
ai {
    forward-by-default true;
    default-profile local;

    profile local {
        type openai-compatible;
        base-url "http://127.0.0.1:11434/v1";
        model "qwen2.5:32b";
    }

    profile work-claude {
        type anthropic;
        model "claude-sonnet-4-6";
        api-key-env "ANTHROPIC_API_KEY";
    }
}
```

| Key | Meaning |
|---|---|
| `forward-by-default` | Turn forwarding on for every session. Needs `default-profile`. |
| `default-profile` | The profile used when you pass no `--ai-profile`. |
| `profile <name> type` | `openai-compatible` (Ollama, llama.cpp, vLLM, Google Gemini's compatible endpoint, a corporate gateway), `anthropic`, or `openai`. |
| `profile <name> base-url` | Required for `openai-compatible`. The other two have their vendor's address as default. |
| `profile <name> model` | The model name. |
| `profile <name> api-key-env` | The **name** of an environment variable on the laptop that holds the key. The file never holds the key itself. |

A consumer subscription (ChatGPT Plus, Claude Pro, Google AI Pro) gives no API key, so it cannot back this assistant. Use a pay-as-you-go key or a local model, or use the subscription through a [coding agent on your machine](ai-agent).

| `ze cli` flag | Effect |
|---|---|
| `--ai-profile <name>` | Use this profile for the session. |
| `--no-ai` | Turn forwarding off for the session. Use it when you connect to a device you do not trust. |
| `--ai-endpoint <url>` | Override the profile's `base-url`. |
| `--ai-model <model>` | Override the profile's `model`. |

## One question, or a conversation

`request ai prompt <text>` runs one prompt. Every word after `prompt` is part of it. The answer streams into the session, and each tool the model uses prints a `[tool: <name>]` line.

`request ai chat` opens a full-screen conversation that remembers earlier turns. The history stays in memory, 40 messages or 64 KiB by default, and the oldest question and answer go first. Closing the chat or the session discards it.

| Key in the chat | Effect |
|---|---|
| `Enter` | Send the prompt. |
| `Ctrl+C` | Cancel the running turn, or clear the input when idle. |
| `Esc`, or `Ctrl+D` on an empty line | Close the chat. |
| `PgUp`, `PgDn`, `Up`, `Down` | Scroll. |

## What the assistant can do

The model gets seven tools: the command reference, the bundled guides, one tool that runs Ze commands, and four that stage, remove, compare and validate candidate configuration.

- **Read.** `show` and `resolve` commands run at once, with your own permissions.
- **Act.** Operational commands such as `clear` or `request` stop at `[confirm] Allow AI to run: <cmd> [y/N]?`. Only `y` runs the command.
- **Configure.** Changes go to your session's candidate only. The assistant never commits. A turn that leaves changes ends with the diff, for you to review and then `commit` or `commit confirmed`.
- **Never.** `commit`, `set` and `delete` as commands, `monitor`, a nested `request ai`, and pipes that save files are refused without asking.

A turn is limited to 12 steps, 32 KiB for each tool answer, and 120 seconds by default.

## Permissions and audit

Ze judges both commands under the `edit` rules of your [authorization](authorization) profile, before it opens the channel to your laptop. The built-in `read-only` profile is refused. To allow questions and no changes, write a profile that allows `request ai` in `edit` and `show` in `run`, and denies configuration changes.

The [audit trail](audit) records every turn as `ai-turn` and every tool call as `ai-tool-call`, under your username. Known secrets are masked. A secret you describe in prose is not recognized, so do not paste one into a prompt.

There is no switch for the assistant in the router's configuration. An organization that does not want it denies `request ai` in its profiles, or builds Ze without the `ze_ai` tag.

## What leaves the router

Your prompts and everything the assistant reads go through your laptop to the endpoint your profile names. The router cannot see or restrict that endpoint.

| Endpoint | Where the data goes |
|---|---|
| A model on the laptop | It stays on the laptop. |
| An internal server | It stays on your network. |
| A cloud vendor | It leaves your network for that vendor. |

The laptop side sends requests only to the configured `base-url`, adds the API key itself, and refuses redirects to another host. A compromised router can still spend your quota on that one endpoint while the session is open. A model can also be misled by text it reads, so read each `[y/N]` prompt and the diff before you accept.

## See also

- [Use Ze with an AI agent](ai-agent) for an agent that runs on your own machine.
- [MCP](mcp) for an assistant that connects to the daemon over HTTP.
- [Editor Workflow](editor-workflow) to review and commit what the assistant staged.
- [Authorization](authorization) for the profiles that allow or deny it.

> Adapted from [main/docs/guide/ssh-ai-assistant.md](https://github.com/ze-software/ze/blob/main/docs/guide/ssh-ai-assistant.md).
