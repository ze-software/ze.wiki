//go:build ignore

// Design: (none -- standalone wiki build tool)
//
// inlinehtml.go - Inline external images as base64 data URIs in HTML files
//
// Reads an HTML file, finds all <img src="..."> tags referencing local image
// files, replaces them with base64 data URIs, and writes the result to stdout.
// Image paths are resolved relative to the HTML file's directory.
// Wiki image paths with raw/ prefix are resolved without it.
//
// Usage: go run bin/inlinehtml.go <input.html> [> output.html]

package main

import (
	"encoding/base64"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var errCount int

func inlineImages(inputPath string) ([]byte, error) {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return nil, err
	}

	baseDir := filepath.Dir(inputPath)

	// Match <img src="..."> where src is a relative file path (not data: or http)
	re := regexp.MustCompile(`(<img\s[^>]*?src=")([^"]+)(")`)

	result := re.ReplaceAllFunc(data, func(match []byte) []byte {
		parts := re.FindSubmatch(match)
		if len(parts) != 4 {
			return match
		}

		prefix := parts[1]
		src := string(parts[2])
		suffix := parts[3]

		if strings.HasPrefix(src, "data:") || strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
			return match
		}

		// Wiki image paths use raw/ prefix; strip it for local file resolution
		localSrc := strings.TrimPrefix(src, "raw/")
		imgPath := filepath.Join(baseDir, localSrc)
		imgData, readErr := os.ReadFile(imgPath)
		if readErr != nil {
			errCount++
			return match
		}

		ext := filepath.Ext(src)
		mimeType := mime.TypeByExtension(ext)
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}

		encoded := base64.StdEncoding.EncodeToString(imgData)
		dataURI := fmt.Sprintf("data:%s;base64,%s", mimeType, encoded)

		var buf []byte
		buf = append(buf, prefix...)
		buf = append(buf, []byte(dataURI)...)
		buf = append(buf, suffix...)
		return buf
	})

	return result, nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Println("Usage: inlinehtml <input.html>")
		return
	}

	result, err := inlineImages(os.Args[1])
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	if _, err := os.Stdout.Write(result); err != nil {
		fmt.Println("error writing output:", err)
		return
	}

	if errCount > 0 {
		fmt.Println("warning:", errCount, "images could not be read")
	}
}
