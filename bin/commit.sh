#!/usr/bin/env bash
set -e

git add -A
git status --short

git commit -m "$(cat <<'EOF'
Use flat page names in links for GitHub wiki compatibility

GitHub wiki resolves pages by filename alone, ignoring directories.
Rewrote 538 links to use basename only (e.g., about/what-is-ze →
what-is-ze). Renamed 12 index.md files to their section name (e.g.,
about/index.md → about/about.md) and 2 colliding basenames
(plugin-development/testing.md → plugin-testing.md,
configuration/bgp/bgp-role.md → configuration-bgp-role.md).
Files stay in subdirectories; only link targets changed.

Added bin/fix-wiki-links.go tool. Removed bin/flatten-wiki.go,
bin/strip-md-ext.go, bin/root-relative-links.go (superseded).
Updated check-links.go to resolve by basename like GitHub wiki.

Co-Authored-By: Claude Opus 4.6 (1M context) <noreply@anthropic.com>
EOF
)"

rm -f bin/commit.sh
