//go:build ignore

// fix-wiki-links.go — Make wiki links GitHub-compatible.
//
// GitHub wiki resolves pages by filename alone, ignoring subdirectories.
// This tool:
//   1. Renames index.md files to their section name (e.g., about/index.md → about/about.md)
//   2. Renames colliding basenames with a section prefix
//   3. Rewrites all links to use basename only (no directory path)
//
// Usage: go run bin/fix-wiki-links.go [--dry-run]

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var linkRe = regexp.MustCompile(`\]\(([^)]+)\)`)

var skipDirs = map[string]bool{
	"images": true, "bin": true, ".git": true, ".claude": true, "build": true, "presentation": true,
}

// Explicit renames for collisions (old relative path without .md → new basename without .md).
var explicitRenames = map[string]string{
	// index.md files → section name
	"about/index":              "about",
	"blueprints/index":         "blueprints",
	"chaos-testing/index":      "chaos-testing",
	"configuration/index":      "configuration",
	"configuration/bgp/index":  "configuration-bgp",
	"development/index":        "development",
	"first-steps/index":        "first-steps",
	"interfaces/index":         "interfaces",
	"operation/index":           "operation",
	"plugin-development/index": "plugin-development",
	"plugins/index":            "plugins",
	"reference/index":          "reference",
	// Basename collisions
	"plugin-development/testing":  "plugin-testing",
	"configuration/bgp/bgp-role":  "configuration-bgp-role",
}

func main() {
	dryRun := len(os.Args) > 1 && os.Args[1] == "--dry-run"

	root, err := findWikiRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}

	// Phase 1: Build full link map (old path without .md → new basename without .md).
	// Also collect all pages for basename lookup.
	linkMap := map[string]string{} // "about/what-is-ze" → "what-is-ze"

	// First, add explicit renames.
	for old, new := range explicitRenames {
		linkMap[old] = new
	}

	// Then, add all other pages (basename extraction).
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		parts := strings.Split(rel, string(os.PathSeparator))
		if len(parts) > 1 && skipDirs[parts[0]] {
			return nil
		}

		key := strings.TrimSuffix(rel, ".md")
		if _, exists := linkMap[key]; !exists {
			base := strings.TrimSuffix(filepath.Base(rel), ".md")
			linkMap[key] = base
		}
		return nil
	})

	// Phase 2: Rename files on disk.
	renameCount := 0
	for old, new := range explicitRenames {
		oldPath := filepath.Join(root, old+".md")
		dir := filepath.Dir(oldPath)
		newPath := filepath.Join(dir, new+".md")
		if oldPath == newPath {
			continue
		}
		if _, err := os.Stat(oldPath); os.IsNotExist(err) {
			continue
		}
		renameCount++
		if dryRun {
			fmt.Printf("  rename: %s.md → %s/%s.md\n", old, filepath.Base(dir), new)
		} else {
			if err := os.Rename(oldPath, newPath); err != nil {
				fmt.Fprintf(os.Stderr, "  error renaming %s: %v\n", old, err)
			}
		}
	}
	fmt.Printf("%d files renamed.\n", renameCount)

	// Phase 3: Rewrite links in all .md files.
	linkCount := 0
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		parts := strings.Split(rel, string(os.PathSeparator))
		if len(parts) > 1 && skipDirs[parts[0]] {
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

			// Skip external URLs, anchors.
			if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
				strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") || target == "" {
				return match
			}

			// Split anchor.
			anchor := ""
			if i := strings.Index(target, "#"); i >= 0 {
				anchor = target[i:]
				target = target[:i]
			}
			if target == "" {
				return match
			}

			// Skip non-wiki links.
			for _, ext := range []string{".png", ".jpg", ".svg", ".gif", ".go", ".sh"} {
				if strings.HasSuffix(target, ext) {
					return match
				}
			}

			// Look up in link map (full path match first).
			if newTarget, ok := linkMap[target]; ok {
				linkCount++
				return "](" + newTarget + anchor + ")"
			}

			// If target has a directory component, try basename.
			if strings.Contains(target, "/") {
				base := filepath.Base(target)
				// Check it's a known page base.
				for _, v := range linkMap {
					if v == base {
						linkCount++
						return "](" + base + anchor + ")"
					}
				}
			}

			return match
		})

		if result != original && !dryRun {
			os.WriteFile(path, []byte(result), info.Mode())
		}
		return nil
	})

	fmt.Printf("%d links rewritten.\n", linkCount)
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
