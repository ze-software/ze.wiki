//go:build ignore

// Design: (none -- standalone wiki build tool)
//
// gen-llms-txt.go — Generate llms.txt and llms-full.txt from the wiki.
//
// Parses _Sidebar.md for page ordering, extracts the first paragraph from each
// page as a description, and writes:
//   - llms.txt:      index with links and one-line descriptions
//   - llms-full.txt: full concatenation of all pages in sidebar order
//
// Usage: go run bin/gen-llms-txt.go [--base-url URL]
//
// Default base URL: https://codeberg.org/thomas-mangin/ze/wiki

package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const defaultBaseURL = "https://codeberg.org/thomas-mangin/ze/wiki"

var sidebarLinkRe = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)

type page struct {
	title   string
	slug    string
	section string
}

func main() {
	baseURL := defaultBaseURL
	for i, arg := range os.Args[1:] {
		if arg == "--base-url" && i+2 < len(os.Args) {
			baseURL = os.Args[i+2]
		}
	}

	root, err := findWikiRoot()
	if err != nil {
		fmt.Println("error:", err)
		os.Exit(2)
	}

	pages := parseSidebar(root)

	if err := writeLLMsTxt(root, baseURL, pages); err != nil {
		fmt.Println("error writing llms.txt:", err)
		os.Exit(1)
	}

	if err := writeLLMsFullTxt(root, pages); err != nil {
		fmt.Println("error writing llms-full.txt:", err)
		os.Exit(1)
	}

	fmt.Printf("Generated llms.txt and llms-full.txt (%d pages)\n", len(pages))
}

func parseSidebar(root string) []page {
	f, err := os.Open(filepath.Join(root, "_Sidebar.md"))
	if err != nil {
		fmt.Println("error:", err)
		os.Exit(2)
	}
	defer f.Close()

	var pages []page
	currentSection := ""

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()

		// Bold lines are section headers: **[Title](slug)** or **Title**
		if strings.HasPrefix(line, "**") {
			m := sidebarLinkRe.FindStringSubmatch(line)
			if m != nil {
				currentSection = m[1]
				pages = append(pages, page{title: m[1], slug: m[2], section: currentSection})
			} else {
				trimmed := strings.Trim(line, "* ")
				if trimmed != "" {
					currentSection = trimmed
				}
			}
			continue
		}

		// Regular list items are pages within the current section.
		m := sidebarLinkRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		pages = append(pages, page{title: m[1], slug: m[2], section: currentSection})
	}

	return pages
}

func writeLLMsTxt(root, baseURL string, pages []page) error {
	homeDesc := extractDescription(root, "Home")

	var b strings.Builder
	b.WriteString("# Ze\n\n")
	if homeDesc != "" {
		b.WriteString("> " + homeDesc + "\n\n")
	}

	lastSection := ""
	for _, p := range pages {
		if p.section != lastSection {
			lastSection = p.section
			b.WriteString("\n## " + p.section + "\n\n")
		}

		desc := extractDescription(root, p.slug)
		url := baseURL + "/" + p.slug
		if desc != "" {
			b.WriteString(fmt.Sprintf("- [%s](%s): %s\n", p.title, url, desc))
		} else {
			b.WriteString(fmt.Sprintf("- [%s](%s)\n", p.title, url))
		}
	}

	return os.WriteFile(filepath.Join(root, "llms.txt"), []byte(b.String()), 0644)
}

func writeLLMsFullTxt(root string, pages []page) error {
	var b strings.Builder

	b.WriteString("# Ze -- Complete Documentation\n\n")

	lastSection := ""
	for _, p := range pages {
		if p.section != lastSection {
			lastSection = p.section
			b.WriteString("\n---\n\n")
		}

		content, err := os.ReadFile(filepath.Join(root, p.slug+".md"))
		if err != nil {
			fmt.Printf("  warning: %s.md not found, skipping\n", p.slug)
			continue
		}

		b.WriteString(fmt.Sprintf("# %s\n\n", p.title))
		b.WriteString(strings.TrimSpace(string(content)))
		b.WriteString("\n\n")
	}

	return os.WriteFile(filepath.Join(root, "llms-full.txt"), []byte(b.String()), 0644)
}

func extractDescription(root, slug string) string {
	data, err := os.ReadFile(filepath.Join(root, slug+".md"))
	if err != nil {
		return ""
	}

	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" || strings.HasPrefix(line, ">") || strings.HasPrefix(line, "#") ||
			strings.HasPrefix(line, "![") || strings.HasPrefix(line, "|") {
			continue
		}

		desc := stripMarkdown(firstSentence(line))
		if len(desc) > 200 {
			desc = desc[:197] + "..."
		}
		return desc
	}

	return ""
}

var (
	boldRe = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	linkRe2 = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	codeRe = regexp.MustCompile("`([^`]+)`")
)

func stripMarkdown(s string) string {
	s = boldRe.ReplaceAllString(s, "$1")
	s = linkRe2.ReplaceAllString(s, "$1")
	s = codeRe.ReplaceAllString(s, "$1")
	return s
}

func firstSentence(s string) string {
	for i, ch := range s {
		if ch == '.' && i > 20 {
			rest := ""
			if i+1 < len(s) {
				rest = string(s[i+1])
			}
			if rest == " " || rest == "" || rest == "\n" {
				return s[:i+1]
			}
		}
	}
	return s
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
