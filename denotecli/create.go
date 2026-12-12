// create.go
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

// nowFunc is the clock create uses; tests pin it to force same-second IDs.
var nowFunc = time.Now

// idInUseError reports that the destination directory already holds, or is
// concurrently claiming, the Denote ID this create would issue. create fails
// explicitly instead of overwriting or issuing a second note with the same ID
// (issue #1). The guarantee covers the --dir destination, not a whole
// collection written by independent tools.
type idInUseError struct {
	id     string
	dir    string
	reason string
}

func (e *idInUseError) Error() string {
	return fmt.Sprintf("id in use: %s in %s (%s); no note written, retry after the second changes",
		e.id, e.dir, e.reason)
}

// CreateNote creates a new Denote note with proper naming and header.
func CreateNote(dir string, title string, tags []string, content string) (string, error) {
	return createNoteAt(dir, title, tags, content, nowFunc())
}

func createNoteAt(dir string, title string, tags []string, content string, now time.Time) (string, error) {
	dir = expandHome(dir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("mkdir %s: %w", dir, err)
	}

	id := now.Format("20060102T150405")
	date := now.Format("[2006-01-02 Mon 15:04]")

	slug := slugify(title)
	sort.Strings(tags)
	tagSuffix := ""
	if len(tags) > 0 {
		tagSuffix = "__" + strings.Join(tags, "_")
	}

	filename := fmt.Sprintf("%s--%s%s.org", id, slug, tagSuffix)
	path := filepath.Join(dir, filename)

	// Build header
	var header strings.Builder
	fmt.Fprintf(&header, "#+title:      %s\n", title)
	fmt.Fprintf(&header, "#+date:       %s\n", date)
	if len(tags) > 0 {
		fmt.Fprintf(&header, "#+filetags:   :%s:\n", strings.Join(tags, ":"))
	}
	fmt.Fprintf(&header, "#+identifier: %s\n", id)
	fmt.Fprintf(&header, "#+export_file_name: %s.md\n", id)

	body := header.String()
	if content != "" {
		body += "\n" + content + "\n"
	}

	// 1. Claim the ID atomically for this directory. A second writer racing
	//    on the same second — same title or not — loses here.
	claim := filepath.Join(dir, ".denotecli-"+id+".claim")
	cf, err := os.OpenFile(claim, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", &idInUseError{id, dir, "another create holds the claim"}
		}
		return "", fmt.Errorf("claim %s: %w", claim, err)
	}
	cf.Close()
	defer os.Remove(claim)

	// 2. Under the claim, refuse if any note in the directory already carries
	//    the ID. Writers that finished earlier are visible here because they
	//    wrote their note before releasing their claim.
	if existing, err := findIDInDir(dir, id); err != nil {
		return "", err
	} else if existing != "" {
		return "", &idInUseError{id, dir, "existing note " + existing}
	}

	// 3. Never overwrite, even against a writer that ignores the claim.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", &idInUseError{id, dir, "existing note " + filename}
		}
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	if _, err := f.WriteString(body); err != nil {
		f.Close()
		os.Remove(path)
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	return path, nil
}

// findIDInDir returns the name of a directory entry whose Denote ID is id,
// or "" if none. It looks at the destination directory only, and at any
// extension (a .md note with the ID collides just as an .org one does).
func findIDInDir(dir, id string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("read dir %s: %w", dir, err)
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, id+"--") || strings.HasPrefix(name, id+"==") {
			return name, nil
		}
	}
	return "", nil
}

var nonSlugRe = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// slugify converts title to Denote-style slug (lowercase, hyphens).
func slugify(title string) string {
	s := strings.ToLower(title)
	// Replace non-letter/non-digit runs with hyphens
	s = nonSlugRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	// Collapse multiple hyphens
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return s
}

// sanitizeTag ensures tag is valid (lowercase alphanum+hyphen).
func sanitizeTag(tag string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(tag) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
