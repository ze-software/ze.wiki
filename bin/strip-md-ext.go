//go:build ignore

// strip-md-ext.go — Remove .md extension from internal wiki links.
//
// Rewrites [text](path.md) to [text](path) and [text](path.md#anchor) to
// [text](path#anchor) in all .md files. Skips external URLs (http/https/mailto).
//
// Usage: go run bin/strip-md-ext.go [--dry-run]

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Matches ](something.md) or ](something.md#anchor) but not URLs.
var linkRe = regexp.MustCompile(`\]\(([^)]+)\.md(#[^)]*)?(\))`)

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
		if strings.HasPrefix(rel, "build/") {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		original := string(data)
		result := linkRe.ReplaceAllStringFunc(original, func(match string) string {
			sub := linkRe.FindStringSubmatch(match)
			target := sub[1]
			anchor := sub[2]

			// Skip external URLs.
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") {
				return match
			}

			count++
			return "](" + target + anchor + ")"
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
