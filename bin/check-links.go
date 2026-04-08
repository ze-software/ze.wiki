//go:build ignore

// Design: (none -- standalone wiki build tool)
//
// check-links.go - Verify every markdown link in the wiki resolves to an existing file.
//
// Walks all .md files, extracts [text](path) links, resolves them relative to
// the containing file, and checks the target exists on disk. Also flags stale
// references to old filenames that were renamed.
//
// Usage: go run bin/check-links.go [--quiet]
//
// Exit codes: 0 = all links OK, 1 = broken or stale references found.

package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var linkRe = regexp.MustCompile(`\]\(([^)]+)\)`)

// staleRe matches old plugin names used as standalone backticked identifiers
// or link text — not inside source paths like `internal/plugins/fibkernel/`.
var staleRe = regexp.MustCompile(
	"(?:" +
		`\[(?:fibkernel|fibp4|ifacedhcp|ifacenetlink)\]\(` + // [fibkernel](...) link text
		"|" +
		`\| ` + "`?" + `(?:fibkernel|fibp4|ifacedhcp|ifacenetlink)` + "`?" + ` \|` + // table cells
		")",
)

// staleBacktickRe matches backticked old names that are NOT Go package paths.
var staleBacktickRe = regexp.MustCompile("`(fibkernel|fibp4|ifacedhcp|ifacenetlink)`")

type issue struct {
	file    string
	line    int
	kind    string
	target  string
}

func main() {
	quiet := len(os.Args) > 1 && os.Args[1] == "--quiet"

	root, err := findWikiRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}

	var issues []issue

	// Build a set of all page basenames (GitHub wiki resolves by name alone).
	pageNames := map[string]bool{}
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		base := strings.TrimSuffix(filepath.Base(path), ".md")
		pageNames[base] = true
		return nil
	})

	// Pass 1: check all markdown links.
	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}

		rel, _ := filepath.Rel(root, path)

		// Skip build reports — they contain placeholder links.
		if strings.HasPrefix(rel, "build/") {
			return nil
		}

		dir := filepath.Dir(path)

		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()

		scanner := bufio.NewScanner(f)
		lineno := 0
		for scanner.Scan() {
			lineno++
			line := scanner.Text()

			for _, m := range linkRe.FindAllStringSubmatch(line, -1) {
				target := m[1]

				// Skip URLs, anchors, empty.
				if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
					strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") || target == "" {
					continue
				}

				// Strip anchor fragment.
				if i := strings.Index(target, "#"); i >= 0 {
					target = target[:i]
				}
				if target == "" {
					continue
				}

				// GitHub wiki resolves by basename. Check if target
				// matches a known page name (with or without path).
				base := filepath.Base(target)
				if !pageNames[base] && !pageNames[target] {
					// Also try file-relative and root-relative paths on disk.
					candidates := []string{
						filepath.Join(dir, target),
						filepath.Join(dir, target+".md"),
						filepath.Join(root, target),
						filepath.Join(root, target+".md"),
					}
					found := false
					for _, c := range candidates {
						if _, err := os.Stat(c); err == nil {
							found = true
							break
						}
					}
					if !found {
						issues = append(issues, issue{rel, lineno, "BROKEN", m[1]})
					}
				}
			}

			// Pass 2 inline: check for stale old plugin names used as identifiers.
			if m := staleRe.FindString(line); m != "" {
				issues = append(issues, issue{rel, lineno, "STALE", m})
			} else if ms := staleBacktickRe.FindStringSubmatch(line); ms != nil {
				// Only flag backticked names when NOT inside a path or Go package context.
				if !strings.Contains(line, "/"+ms[1]) && !strings.Contains(line, ms[1]+"/") &&
					!strings.Contains(line, "internal/plugins") {
					issues = append(issues, issue{rel, lineno, "STALE", "`" + ms[1] + "`"})
				}
			}
		}
		return scanner.Err()
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error walking wiki:", err)
		os.Exit(2)
	}

	if len(issues) == 0 {
		if !quiet {
			fmt.Println("All links OK.")
		}
		os.Exit(0)
	}

	if !quiet {
		for _, iss := range issues {
			fmt.Printf("  %s: %s:%d -> %s\n", iss.kind, iss.file, iss.line, iss.target)
		}
		fmt.Printf("\n%d broken or stale reference(s) found.\n", len(issues))
	}
	os.Exit(1)
}

// findWikiRoot returns the wiki root by walking up from the current directory
// or the binary location until it finds _Sidebar.md.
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
