//go:build ignore

// root-relative-links.go — Convert all relative wiki links to root-relative paths.
//
// Rewrites [text](../path/page) and [text](./page) to [text](path/page)
// resolved from the wiki root. Only touches internal links (skips URLs,
// anchors, images).
//
// Usage: go run bin/root-relative-links.go [--dry-run]

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var linkRe = regexp.MustCompile(`\]\(([^)]+)\)`)

func main() {
	dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"

	root, err := findWikiRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}

	count := 0
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if strings.HasPrefix(rel, "build/") || strings.HasPrefix(rel, ".claude/") {
			return nil
		}

		fileDir, _ := filepath.Rel(root, filepath.Dir(path))

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		original := string(data)
		result := linkRe.ReplaceAllStringFunc(original, func(match string) string {
			sub := linkRe.FindStringSubmatch(match)
			target := sub[1]

			// Skip external URLs, anchors, images, empty.
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
				strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") || target == "" {
				return match
			}

			// Split off anchor.
			anchor := ""
			if i := strings.Index(target, "#"); i >= 0 {
				anchor = target[i:]
				target = target[:i]
			}
			if target == "" {
				return match
			}

			// Skip image references.
			if strings.HasSuffix(target, ".png") || strings.HasSuffix(target, ".jpg") ||
				strings.HasSuffix(target, ".svg") || strings.HasSuffix(target, ".gif") {
				return match
			}

			// Already root-relative (no ../ or ./) and file is at root level.
			if fileDir == "." && !strings.HasPrefix(target, "../") && !strings.HasPrefix(target, "./") {
				return match
			}

			// Resolve the target relative to the file's directory.
			resolved := filepath.Join(fileDir, target)
			resolved = filepath.Clean(resolved)

			// If nothing changed, skip.
			if resolved == target {
				return match
			}

			count++
			return "](" + resolved + anchor + ")"
		})

		if result != original {
			if dryRun {
				fmt.Printf("  would rewrite: %s\n", rel)
			} else {
				os.WriteFile(path, []byte(result), info.Mode())
			}
		}
		return nil
	})

	if dryRun {
		fmt.Printf("%d links would be rewritten.\n", count)
	} else {
		fmt.Printf("%d links rewritten.\n", count)
	}
}

func findWikiRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "_Sidebar.md")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("cannot find wiki root (_Sidebar.md) from working directory")
}
