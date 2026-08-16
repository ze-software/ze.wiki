> **Pre-Alpha.** This page describes behavior that may change.

Ze is developed with [Claude Code](https://claude.ai/code), and the repo ships a set of project-specific slash commands under `.claude/skills/`. They are available inside Claude Code when you are working in the Ze repository and they encode the project's workflow: spec-driven, TDD, multi-agent review, structured commits. This page is the cheat sheet.

The canonical version is [`main/docs/claude-code-cheatsheet.md`](https://github.com/ze-software/ze/blob/main/docs/claude-code-cheatsheet.md).

## Quick reference

| Command | What it does |
|---|---|
| `/ze-status` | What needs my attention? Dashboard with suggested next actions. |
| `/ze-explore <topic>` | Find and read all files related to a topic. |
| `/ze-spec` | Create or resume a spec (a design document for a task). |
| `/ze-design` | Stress-test a design through structured decisions. |
| `/ze-audit` | Pre-implementation: what code already exists for this spec? |
| `/ze-implement` | Implement a spec end to end (TDD, review loops, docs). |
| `/ze-precommit-verify` | Run `make ze-precommit-verify` and format the results. |
| `/ze-debug` | Investigate a failing test with parallel hypotheses. |
| `/ze-review` | Quick single-pass review of uncommitted changes. |
| `/ze-review-deep` | Exhaustive review with nine specialised agents. |
| `/ze-review-spec` | Did we build what the spec says? |
| `/ze-review-docs` | Documentation accuracy and completeness. |
| `/ze-commit` | Prepare a scoped commit script (does not commit directly). |
| `/ze-recap` | Summarise the current session state. |
| `/ze-handoff` | Generate a handoff document for the next session. |
| `/ze-rfc` | Generate an implementation summary from an RFC. |
| `/ze-find-alloc` | Scan encoding paths for allocations that should use buffers. |
| `/ze-fix-alloc <file:line>` | Convert a specific allocation to buffer-writing. |
| `/ze-extract <src> <dst> <symbols>` | Move Go symbols between files. |

## Workflows

### Contributing a new feature

The standard loop, start to finish.

```text
/ze-explore <area>         # Understand what exists.
/ze-spec                   # Write the spec (design, acceptance criteria, test plan).
/ze-audit                  # Check what is already implemented.
/ze-implement              # TDD implementation with built-in reviews.
/ze-precommit-verify                 # Run the full test suite.
/ze-review-deep            # Multi-agent review before submission.
/ze-commit                 # Prepare the commit.
```

The maintainer runs the same workflow on every contribution before merging, so running it yourself before submitting is the fastest way to get a patch through review.

### Fixing a bug

```text
/ze-debug                  # Paste the failing test output, get parallel investigation.
/ze-precommit-verify                 # Confirm the fix does not break anything else.
/ze-review                 # Quick review of the fix.
/ze-commit                 # Prepare the commit.
```

### Reviewing a branch

Four different review commands for four different scopes.

```text
/ze-review                 # Quick single-pass, uncommitted changes, ~2 minutes.
/ze-review-deep            # Exhaustive, nine parallel agents.
/ze-review-deep branch     # Same, but reviewing the whole branch vs main.
/ze-review-spec            # Check implementation against spec.
/ze-review-docs            # Check documentation against code.
```

### Session management

```text
/ze-status                 # What needs attention?
/ze-recap                  # Where am I in the current task?
/ze-handoff                # Prepare state for a new session.
```

## The review family

The four review commands are not redundant. They cover different scopes at different depths.

| Command | Scope | Depth | When to use |
|---|---|---|---|
| `/ze-review` | Uncommitted changes. | Single pass, ~2 min. | Quick sanity check. |
| `/ze-review-deep` | Uncommitted or branch. | 9 parallel specialised agents. | Before merge or before submitting a large change. |
| `/ze-review-spec` | Selected spec. | Spec vs code comparison. | After implementing a spec. |
| `/ze-review-docs` | `docs/` directory. | Accuracy and completeness. | Periodic documentation audit. |

`/ze-review-deep` is the one the maintainer runs on every contribution. Running it yourself first catches the problems the maintainer would have caught.

## The safety rules

A few things to know about the slash commands.

`/ze-commit` does not run `git commit`. It generates a commit script that you run yourself. This is deliberate: commits are a human decision, and the tool makes it easy to prepare one without taking away your ability to inspect it first.

`/ze-precommit-verify` is the same as `make ze-precommit-verify` with structured output. It does not do anything the Make target does not do.

All review commands are read-only. They report findings, they do not make changes.

The commands assume a working tree. They do not push to a remote, they do not force-push, they do not rewrite history. Commits that need that treatment are for the human.

## See also

- [Contributing](contributing) for the surrounding contribution workflow.
- [Coding standards](coding-standards) for the rules the commands enforce.
- [`main/docs/claude-code-cheatsheet.md`](https://github.com/ze-software/ze/blob/main/docs/claude-code-cheatsheet.md) for the canonical version.

> Adapted from [main/docs/claude-code-cheatsheet.md](https://github.com/ze-software/ze/blob/main/docs/claude-code-cheatsheet.md).
