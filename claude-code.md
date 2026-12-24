> **Pre-Alpha.** This page describes behavior that may change.

Ze is developed with [Claude Code](https://claude.ai/code), and the repo ships a set of project-specific slash commands under `ai/skills/`. They are available inside Claude Code when you are working in the Ze repository and they encode the project's workflow: spec-driven, TDD, multi-agent review, structured commits. This page is the cheat sheet.

The canonical version is [`main/docs/contributing/claude-code-cheatsheet.md`](https://github.com/ze-software/ze/blob/main/docs/contributing/claude-code-cheatsheet.md).

## Quick reference

| Command | What it does |
|---|---|
| `/ze-status [full\|progress\|project]` | Where the current task stands and the next action, or a project overview with no active task. `full` reviews this session, `progress [spec]` names the first incomplete step of a spec, `project` shows the whole project. |
| `/ze-explore <topic>` | Find and read all files related to a topic. |
| `/ze-spec` | Create or resume a spec (a design document for a task). |
| `/ze-design` | Stress-test a design through structured decisions. |
| `/ze-disposition [stem\|stale]` | Before picking up an old spec: does it still belong in `main`? One verdict per spec, recorded in it. |
| `/ze-audit` | Pre-implementation: what code already exists for this spec? |
| `/ze-implement` | Implement a spec end to end (TDD, review loops, docs). Stops before closure. |
| `/ze-close` | Close an implemented spec: deliverables, security and docs checks, the Review Gate, then the two commits that land the work and delete the spec. |
| `/ze-verify` | Run the scoped tests for what changed, in the main checkout, and report. It never runs any `./le verify` command. |
| `/ze-check` | Completeness check on uncommitted changes (scoped tests, missing companion docs or tests) without committing. |
| `/ze-debug` | Investigate a failing test with parallel hypotheses. |
| `/ze-test` | Write or change a `.ci` functional test: drafted outside `test/`, asserting on state rather than time, proven under load, then promoted. |
| `/ze-test-judge` | Independent judgement of a test change that could lower what a test proves. |
| `/ze-review` | Quick single-pass review of uncommitted changes. |
| `/ze-review-deep` | Exhaustive review with up to eleven specialised agents. |
| `/ze-review-spec` | Did we build what the spec says? |
| `/ze-review-docs` | Documentation accuracy and completeness. |
| `/ze-hunt [path]` | Sweep the tree for the recorded bug classes and triage each hit. |
| `/ze-commit` | Commit the named changes through a `./le commit create` script. No verification. |
| `/ze-commit-check` | The same, running the scoped tests first when the change needs them. |
| `/ze-handoff` | Generate a handoff document for the next session. |
| `/ze-rfc` | Write or update an RFC implementation summary under `standards/rfc/short/`. |
| `/ze-rfc-audit` | Check that RFC-tagged tests still enforce the letter and spirit of their requirement. |
| `/ze-find-alloc` | Scan encoding paths for allocations that should use buffers. |
| `/ze-fix-alloc <file:line>` | Convert a specific allocation to buffer-writing. |
| `/ze-mutation-fix` | Mutation-test one package, then strengthen its tests or fix the bugs surviving mutants expose. |
| `/ze-extract <src> <dst> <symbols>` | Move Go symbols between files. |
| `/ze-doc-update` | Bring `docs/` and the wiki up to date with user-facing changes. |
| `/ze-update-report` | Draft the update report, update the website, and post the approved `ze-news` message. |

## Workflows

### Contributing a new feature

The standard loop, start to finish.

```text
/ze-explore <area>         # Understand what exists.
/ze-spec                   # Write the spec (design, acceptance criteria, test plan).
/ze-audit                  # Check what is already implemented.
/ze-implement              # TDD implementation with built-in reviews.
/ze-verify                 # Run the scoped tests the change reaches.
/ze-review-deep            # Multi-agent review before submission.
/ze-close                  # Review Gate, then the commits that land the spec.
```

The maintainer runs the same workflow on every contribution before merging, so running it yourself before submitting is the fastest way to get a patch through review.

### Fixing a bug

```text
/ze-debug                  # Paste the failing test output, get parallel investigation.
/ze-verify                 # Confirm the fix with the tests it reaches.
/ze-review                 # Quick review of the fix.
/ze-commit                 # Commit it.
```

### Reviewing a branch

Four different review commands for four different scopes.

```text
/ze-review                 # Quick single-pass, uncommitted changes, ~2 minutes.
/ze-review-deep            # Exhaustive, up to eleven parallel agents.
/ze-review-deep branch     # Same, but reviewing the whole branch vs main.
/ze-review-spec            # Check implementation against spec.
/ze-review-docs            # Check documentation against code.
```

### Session management

```text
/ze-status                 # Current task and next action, or the project overview.
/ze-status full            # What did this session do or skip?
/ze-status progress [spec] # Which step of the spec is incomplete?
/ze-status project         # What needs attention across Ze?
/ze-handoff                # Prepare state for a new session.
```

Add `help` or `?` to any command to read what it does without running it: `/ze-commit help` makes no commit.

## The review family

The four review commands are not redundant. They cover different scopes at different depths.

| Command | Scope | Depth | When to use |
|---|---|---|---|
| `/ze-review` | Uncommitted changes. | Single pass, ~2 min. | Quick sanity check. |
| `/ze-review-deep` | Uncommitted or branch. | Up to 11 parallel specialised agents. | Before merge or before submitting a large change. |
| `/ze-review-spec` | Selected spec. | Spec vs code comparison. | After implementing a spec. |
| `/ze-review-docs` | `docs/` directory. | Accuracy and completeness. | Periodic documentation audit. |

`/ze-review-deep` is the one the maintainer runs on every contribution. Running it yourself first catches the problems the maintainer would have caught.

`/ze-hunt` is not a review: the reviews look at the diff, while `/ze-hunt` sweeps the existing tree for the bug classes recorded in `plan/learned/RECURRING-PATTERNS.md`.

## The safety rules

A few things to know about the slash commands.

`/ze-commit` never runs `git commit` or `git add` directly. It goes through `./le commit create`, which writes a message file and a commit script naming exactly the files of this change, and the script is what commits. Sessions share one checkout and one index, so a loose `git add` would carry another session's work.

`/ze-verify` runs the scoped tests for what changed. It never runs any `./le verify` command: the full verification is the release check, which GitHub CI runs on a pushed commit.

A test change that could lower what a test proves is never judged by its author. `/ze-test-judge` runs in an independent agent, and its approval travels as a `Weakening-approved:` or `RFC-approved:` line in the commit.

All review commands are read-only. They report findings, they do not make changes.

The commands do not push, force-push or rewrite history. A push happens only when the owner orders it, through `./le commit push`.

## Where a skill lives

Each command is a skill, and its text is one file, `ai/skills/<name>.md`. Edit that file. A change to its body takes effect the next time the skill is loaded, with nothing to run.

Claude Code, Codex, OpenCode and Pi each look for skills in their own directory (`.claude/skills/`, `.codex/skills/`, `.agents/skills/`). Those directories are generated and git-ignored. Each holds one stub per skill: its name, its description, and an instruction to read `ai/skills/<name>.md` in full. Never edit a stub.

Run `./le ai sync update` after cloning, and whenever you add, remove or rename a skill or change its name or description. Editing a skill's body needs no sync. The sync refuses a skill file with no description, removes the stub of a skill that is gone, and names any other file it finds there with the command that deletes it.

## See also

- [Contributing](contributing) for the surrounding contribution workflow.
- [Coding standards](coding-standards) for the rules the commands enforce.
- [`main/docs/contributing/claude-code-cheatsheet.md`](https://github.com/ze-software/ze/blob/main/docs/contributing/claude-code-cheatsheet.md) for the canonical version.

> Adapted from [main/docs/contributing/claude-code-cheatsheet.md](https://github.com/ze-software/ze/blob/main/docs/contributing/claude-code-cheatsheet.md).
