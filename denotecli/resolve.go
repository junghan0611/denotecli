// resolve.go
package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// ambiguousIDError reports that one Denote ID names more than one real note.
// read, read --outline and graph all return this same error rather than each
// silently picking a different file (issue #1).
type ambiguousIDError struct {
	id    string
	paths []string
}

func (e *ambiguousIDError) Error() string {
	return fmt.Sprintf("ambiguous id: %s matches %d notes: %s",
		e.id, len(e.paths), strings.Join(e.paths, ", "))
}

// canonicalPath folds the different spellings of one file (nested --dirs
// roots, relative paths, symlinked roots) into one key.
func canonicalPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	return filepath.Clean(p)
}

// resolveID returns the single note carrying id. The same file observed twice
// (e.g. --dirs ~/org,~/org/notes) counts once. Duplicates of other IDs are
// irrelevant here and never block the lookup.
func resolveID(files []DenoteFile, id string) (DenoteFile, error) {
	var match DenoteFile
	seen := make(map[string]bool)
	var paths []string
	for _, f := range files {
		if f.ID != id {
			continue
		}
		key := canonicalPath(f.Path)
		if seen[key] {
			continue
		}
		seen[key] = true
		if len(paths) == 0 {
			match = f
		}
		paths = append(paths, f.Path)
	}
	switch len(paths) {
	case 0:
		return DenoteFile{}, errNotFound(id)
	case 1:
		return match, nil
	}
	sort.Strings(paths)
	return DenoteFile{}, &ambiguousIDError{id: id, paths: paths}
}
