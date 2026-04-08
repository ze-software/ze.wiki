# Ze Wiki -- Implementation Brief

This document is written for an AI agent (or a human) tasked with building out the Ze wiki according to `PLAN.md`. Read both files before starting. This file tells you *how* to do the work; `PLAN.md` tells you *what* to produce.

## 1. Context you need before you touch anything

**What Ze is.** Ze is a programmable BGP engine and event bus written in Go, the successor to ExaBGP. The engine itself knows nothing about BGP. BGP, interface management, RPKI, and everything else are plugins. Plugins can be in-tree Go modules or external processes in any language. There are five operator surfaces: SSH-accessible CLI, web UI, Birdwatcher-compatible looking glass, MCP server (for AI assistants), and a REST API. Configuration is YANG-modeled with hot reload, atomic commits, rollback, and per-user draft sessions. The project is pre-alpha.

**Where the source of truth lives.**

| Path | What is in it |
|------|---------------|
| `/Users/thomas/Code/codeberg.org/thomas-mangin/ze/wiki/` | The wiki repo you are writing into. Currently has `Home.md`, `images/`, `bin/inlinehtml.go`, plus the planning files. |
| `/Users/thomas/Code/codeberg.org/thomas-mangin/ze/main/` | The Ze code repo. |
| `/Users/thomas/Code/codeberg.org/thomas-mangin/ze/main/README.md` | Top-level project README. The component table and the plugin table are canonical. |
| `/Users/thomas/Code/codeberg.org/thomas-mangin/ze/main/docs/` | In-tree documentation. **This is your primary source material.** Most wiki pages are adapted (not invented) from a file under here. |
| `/Users/thomas/Code/codeberg.org/thomas-mangin/ze/main/docs/guide/` | Operator-facing guides. Closest match in tone to what the wiki needs. |
| `/Users/thomas/Code/codeberg.org/thomas-mangin/ze/main/docs/features/` | Per-feature reference. Use for the "what does this feature do" pages. |
| `/Users/thomas/Code/codeberg.org/thomas-mangin/ze/main/docs/architecture/` | Deep architecture docs. Often too long for the wiki, condense aggressively. |
| `/Users/thomas/Code/codeberg.org/thomas-mangin/ze/main/docs/plugin-development/` | Plugin SDK reference. |
| `/Users/thomas/Code/codeberg.org/thomas-mangin/ze/main/internal/` and `pkg/` | Source code, when you need to verify a claim. |

**Critical rule about source content:** the in-tree docs are the canonical source. Do not write a wiki page from scratch when an in-tree page already covers it. Adapt the in-tree page for the wiki audience and tone, then add `> Adapted from [main/docs/...](...)` at the bottom. If the in-tree page is wrong or out of date, fix it in the in-tree repo first, then mirror it.

## 2. What you must not do

These are the failure modes most likely to cost Thomas time later:

1. **Do not invent features.** If the README does not list it, the in-tree docs do not describe it, and the source code does not implement it, do not put it in the wiki. When in doubt, grep `main/internal/` first. Speculative features in documentation are worse than missing pages.
2. **Do not duplicate the in-tree docs.** Wiki pages should be shorter, more audience-led, and link back to the in-tree source for the deep dive.
3. **Do not write em dash characters in English prose.** The character U+2014 is forbidden. Use commas, colons, parentheses, or the ASCII double-hyphen `--`. This rule applies to every English word you write into the wiki. (It does not apply to code blocks.)
4. **Do not add emoji** unless Thomas asks.
5. **Do not generate images.** Re-use the screenshots already in `wiki/images/`. If a page needs a new diagram, leave a placeholder note and tell Thomas.
6. **Do not write marketing copy.** Honest, terse, technical. Pre-alpha status banners on every page that describes behavior that may change.
7. **Do not change anything in `main/`** as part of the wiki work, unless you discover that an in-tree doc is factually wrong, in which case fix it in `main/` first and call it out in your status report.
8. **Do not commit anything to git.** Stage your work; let Thomas review and commit. The wiki repo's `.git` is shared with Codeberg and a wrong push is publicly visible.

## 3. How to actually do the work

### Step 1 -- Confirm the plan

Read `PLAN.md` end to end. Specifically check:

- The eight decisions in section 2 of the plan. If any of them feel wrong given what you find in the code, surface that to Thomas before writing pages.
- The page list in section 4. Ensure every file you intend to create is on the list.
- The phasing in section 5. Default to Phase 1 only unless Thomas asks for more.

### Step 2 -- Inventory what already exists

For every page in Phase 1 that has `Status: existing`, locate its source in `main/docs/`. Build a map: wiki page -> source file. Confirm the source file actually exists with `ls`. If a source file is missing, mark the page `new` and note it.

### Step 3 -- Create the directory tree

Create the section directories under `wiki/` (`about/`, `first-steps/`, `configuration/`, etc.). Create `index.md` in each one as the section landing page.

### Step 4 -- Write Phase 1 pages

For each Phase 1 page, in this order:

1. Read the source file (if any).
2. Read any related code under `main/internal/` to verify claims.
3. Write the wiki page. Aim for the page outline in `PLAN.md` section 4. Keep pages focused: most should be 200-800 words. Architecture and reference pages can go longer.
4. Add the source pointer at the bottom.
5. Add cross-links to related wiki pages using relative paths.

### Step 5 -- Write the navigation

`_Sidebar.md` is the persistent left-hand navigation in the Codeberg wiki. Build it from the structure in `PLAN.md` section 3. Hierarchical, one entry per top-level section, expandable nested entries. Link to each section's `index.md`.

`_Footer.md` is per-page. Keep it short: license, repo, Discord, "edit this page" link.

### Step 6 -- Rewrite Home.md

Replace the existing `Home.md` with the card-grid landing page from `PLAN.md` section 4.1. Use the existing screenshots in `wiki/images/`. Keep the tagline tight.

### Step 7 -- Self-review

Before reporting done, walk every link in `_Sidebar.md` and `Home.md`. Every link should resolve to a file that exists. Stub pages are fine; broken links are not.

Run `grep -rn "[\u2014]" wiki/ --include="*.md"` (or the ripgrep equivalent) to find any em-dash characters that snuck in. Fix every one before reporting done.

### Step 8 -- Report

Report to Thomas with:

- Files created (list).
- Files modified (list).
- Pages from Phase 1 that you skipped or stubbed and why.
- Claims you could not verify against the source code.
- Decisions you took that were not covered by `PLAN.md`.
- Anything in `main/docs/` that you found to be wrong or outdated (do not silently fix).

Do not commit. Do not push.

## 4. Conventions cheat-sheet

These mirror `PLAN.md` section 6, condensed for quick reference:

```
- File names:           lowercase-with-hyphens.md
- Page H1:              from filename, set by Codeberg, do not write H1 in the file
- Page sub-headings:    start at ##
- Voice (guides):       second person ("you")
- Voice (reference):    third person
- Em dashes:            never. Use --, comma, colon, parens.
- Emoji:                never (unless Thomas asks)
- Code blocks:          triple backtick with language hint
- Cross-links:          relative paths
- Source pointer:       > Adapted from [main/docs/path/file.md](...) at the bottom of any adapted page
- Pre-alpha banner:     > **Pre-Alpha.** This page describes behavior that may change. -- at the top
- Length target:        200-800 words for guides; 800-2000 for reference; condense architecture pages aggressively
- Images:               re-use wiki/images/, do not generate new ones
```

## 5. Per-page template

Use this skeleton for every guide-style page:

```markdown
> **Pre-Alpha.** This page describes behavior that may change.

One-paragraph summary: who reads this, what they will know after reading it.

## When you would use this

Concrete situations.

## How it works

The mental model. Two to four short paragraphs.

## Configuration

Minimal working example as a fenced code block, then a short walkthrough of the fields.

## Verification

How to check it worked. Show the relevant `ze show` command and a sample of its output.

## Common problems

Bullet list of failure modes and what to do.

## See also

- [Related page](../path/to.md)
- [Deeper architecture doc](../../main/docs/architecture/...) if applicable

> Adapted from [main/docs/guide/file.md](https://codeberg.org/thomas-mangin/ze/src/branch/main/docs/guide/file.md).
```

Reference and plugin-reference pages use a different skeleton. For per-plugin pages:

```markdown
> **Pre-Alpha.** This page describes behavior that may change.

One-sentence purpose.

## Category

(storage / policy / resilience / validation / capabilities / address-families / infrastructure)

## Configuration

```yang
... or the CLI path and a minimal example
```

## Behavior

What the plugin does, when it acts, what it changes.

## Interactions

Other plugins it talks to, what events it emits or consumes.

## Source

`main/internal/component/.../<plugin>.go`
```

## 6. Acceptance criteria for Phase 1

Phase 1 is done when all of these are true:

1. Every Phase 1 page from `PLAN.md` section 5 exists, with at least the page template filled in (no empty files).
2. `Home.md`, `_Sidebar.md`, `_Footer.md` exist.
3. Every link in `Home.md` and `_Sidebar.md` resolves to a file that exists in the wiki repo.
4. No em dash characters anywhere in the wiki repo's `.md` files.
5. Every adapted page has a source pointer at the bottom.
6. Every guide-style page that describes pre-alpha behavior has the pre-alpha banner.
7. The wiki, browsed locally, gives a curious operator a coherent ten-minute tour from `Home.md` to a working first peer.
8. The implementation report exists and lists every deviation from `PLAN.md`.

## 7. When to ask Thomas

Ask before doing, not after, in these cases:

- A decision in `PLAN.md` section 2 looks wrong given what the code says.
- A page on the Phase 1 list cannot be written because the underlying feature is broken or missing.
- An in-tree doc you were going to mirror is significantly wrong.
- The page list is missing something obvious that the code clearly supports.
- You want to add a page that is not in `PLAN.md`.

Do not ask before:

- Routine adaptation of an in-tree doc to the wiki audience.
- Choosing exact wording.
- Reorganising sub-headings within a page.
- Skipping Phase 2 pages to focus on Phase 1.

## 8. Handover format

When you finish, write your report to `WIKI-BUILD-REPORT.md` at the root of the wiki repo (Thomas can delete it later). Use this structure:

```markdown
# Wiki build report

## Phase
Phase 1 / Phase 2 / partial.

## Files created
- path -- one-line note

## Files modified
- path -- one-line note

## Phase 1 pages skipped
- path -- reason

## Unverified claims
- page -- claim -- why I could not verify

## Decisions taken outside PLAN.md
- decision -- reason

## Issues found in main/docs/
- file -- problem -- whether I fixed it

## Next steps for Phase 2
- bullet list
```

That is the complete brief. Read `PLAN.md` next.
