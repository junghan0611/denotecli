// rename_tag.go
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// RenameTagResult holds the result of a tag rename operation.
type RenameTagResult struct {
	OldTag   string   `json:"old_tag"`
	NewTag   string   `json:"new_tag"`
	Modified int      `json:"modified"`
	Files    []string `json:"files"`
	DryRun   bool     `json:"dry_run"`
}

// RenameTag preflights the entire batch before applying individual notes. A
// late I/O failure can stop an in-progress batch; earlier changes are reported,
// not rolled back. It does not coordinate with other writers of source notes.
func RenameTag(files []DenoteFile, oldTag, newTag string, dryRun bool) (RenameTagResult, error) {
	oldTag, newTag = strings.ToLower(oldTag), strings.ToLower(newTag)
	if !validRenameTag(oldTag) {
		return RenameTagResult{}, fmt.Errorf("invalid old tag: %q", oldTag)
	}
	if !validRenameTag(newTag) {
		return RenameTagResult{}, fmt.Errorf("invalid new tag: %q", newTag)
	}
	plan, err := planTagRenames(files, oldTag, newTag)
	if err != nil {
		return RenameTagResult{}, err
	}

	paths := make([]string, 0, len(plan))
	if dryRun {
		for _, p := range plan {
			paths = append(paths, p.source)
		}
	} else {
		paths, err = applyTagRenames(plan)
		if err != nil {
			return RenameTagResult{}, err
		}
	}
	return RenameTagResult{OldTag: oldTag, NewTag: newTag, Modified: len(paths), Files: paths, DryRun: dryRun}, nil
}

func validRenameTag(tag string) bool {
	return tag != "" && !strings.ContainsAny(tag, `/\_:,<>|?*"`) &&
		strings.IndexFunc(tag, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) == -1
}

type tagRenamePlan struct {
	source, destination string
	info                fs.FileInfo
	content             string
	contentChanged      bool
}

func planTagRenames(files []DenoteFile, oldTag, newTag string) ([]tagRenamePlan, error) {
	var plan []tagRenamePlan
	seen := make(map[string]bool)
	destinations := make(map[string]string)
	for _, f := range files {
		if !hasTag(f.Tags, oldTag) {
			continue
		}
		dir, base := filepath.Dir(f.Path), filepath.Base(f.Path)
		// Canonicalize only the directory: reject source symlinks rather than
		// following them, and keep distinct hard-link directory entries distinct.
		realDir := canonicalPath(dir)
		sourceKey := filepath.Join(realDir, base)
		if seen[sourceKey] {
			continue
		}
		seen[sourceKey] = true

		destBase := rewriteFilenameTags(base, oldTag, newTag)
		p := tagRenamePlan{source: f.Path, destination: f.Path}
		if destBase != base {
			p.destination = filepath.Join(dir, destBase)
			destinationKey := filepath.Join(realDir, destBase)
			if other, ok := destinations[destinationKey]; ok {
				return nil, fmt.Errorf("destination collision at %q: both %q and %q map there", p.destination, other, p.source)
			}
			destinations[destinationKey] = p.source
			// Lstat treats all occupied directory entries, including dangling
			// symlinks, as collisions.
			if _, err := os.Lstat(p.destination); err == nil {
				return nil, fmt.Errorf("destination collision at %q for %q: already exists", p.destination, p.source)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("inspect destination %q: %w", p.destination, err)
			}
		}

		info, err := os.Lstat(p.source)
		if err != nil {
			return nil, fmt.Errorf("inspect source %q: %w", p.source, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("source %q is not a regular file", p.source)
		}
		p.info = info
		data, err := os.ReadFile(p.source)
		if err != nil {
			return nil, fmt.Errorf("read source %q: %w", p.source, err)
		}
		content := string(data)
		if updated := rewriteFiletags(content, oldTag, newTag); updated != content {
			p.content = updated
			p.contentChanged = true
			// Replacing through the directory must not bypass a source's
			// read-only mode or the caller's permission to write to the file.
			if info.Mode().Perm()&0222 == 0 {
				return nil, fmt.Errorf("source %q is read-only; front matter needs updating", p.source)
			}
			file, err := os.OpenFile(p.source, os.O_WRONLY, 0) // no truncate, no write
			if err != nil {
				return nil, fmt.Errorf("check write access to source %q: %w", p.source, err)
			}
			if err := file.Close(); err != nil {
				return nil, fmt.Errorf("close source %q: %w", p.source, err)
			}
		}
		plan = append(plan, p)
	}
	return plan, nil
}

func (p tagRenamePlan) checkSource() error {
	info, err := os.Lstat(p.source)
	if err != nil {
		return fmt.Errorf("inspect source %q: %w", p.source, err)
	}
	if !os.SameFile(p.info, info) || p.info.Mode() != info.Mode() ||
		p.info.Size() != info.Size() || !p.info.ModTime().Equal(info.ModTime()) {
		return fmt.Errorf("source %q changed after planning", p.source)
	}
	return nil
}

func applyTagRenames(plan []tagRenamePlan) ([]string, error) {
	paths := make([]string, 0, len(plan))
	var applied []string
	for _, p := range plan {
		changed, err := applyTagRename(p)
		if changed {
			applied = append(applied, p.destination)
		}
		if err != nil {
			if len(applied) != 0 {
				return nil, fmt.Errorf("%w; already applied to %q", err, applied)
			}
			return nil, err
		}
		paths = append(paths, p.destination)
	}
	return paths, nil
}

func applyTagRename(p tagRenamePlan) (changed bool, err error) {
	if p.source == p.destination && !p.contentChanged {
		return false, nil
	}
	if err := p.checkSource(); err != nil {
		return false, err
	}

	// A filename-only move needs no copy. Link the existing inode so its
	// unchanged bytes and metadata survive, then remove the old name.
	if !p.contentChanged {
		if err := publishTagRename(p.source, p.destination); err != nil {
			return false, err
		}
		return finishTagRename(p, p.info, os.Remove)
	}

	// Stage the updated bytes in the same directory as the destination.
	stage, err := os.CreateTemp(filepath.Dir(p.destination), ".denotecli-rename-*")
	if err != nil {
		return false, fmt.Errorf("stage update for %q: %w", p.source, err)
	}
	stagePath := stage.Name()
	defer func() {
		if stagePath != "" {
			if removeErr := os.Remove(stagePath); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
				err = errors.Join(err, fmt.Errorf("staging file remains at %q: %w", stagePath, removeErr))
			}
		}
	}()

	if _, err := stage.WriteString(p.content); err != nil {
		stage.Close()
		return false, fmt.Errorf("write staging file for %q: %w", p.source, err)
	}
	if err := stage.Chmod(p.info.Mode().Perm()); err != nil {
		stage.Close()
		return false, fmt.Errorf("set permissions for %q: %w", p.source, err)
	}
	stagedInfo, statErr := stage.Stat()
	if err := errors.Join(statErr, stage.Sync(), stage.Close()); err != nil {
		return false, fmt.Errorf("finish staging for %q: %w", p.source, err)
	}
	if err := p.checkSource(); err != nil {
		return false, err
	}

	if p.source == p.destination {
		// This is a header-only edit; replace the verified source path with
		// the completed stage, never truncate the original in place.
		if err := os.Rename(stagePath, p.source); err != nil {
			return false, fmt.Errorf("replace source %q: %w", p.source, err)
		}
		stagePath = ""
		return true, nil
	}
	if err := publishTagRename(stagePath, p.destination); err != nil {
		return false, err
	}
	return finishTagRename(p, stagedInfo, os.Remove)
}

func publishTagRename(staged, destination string) error {
	// Link atomically creates the destination entry only if nobody occupies
	// it. If the filesystem cannot hard-link, fail rather than clobbering.
	if err := os.Link(staged, destination); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("destination collision at %q: %w", destination, err)
		}
		return fmt.Errorf("publish destination %q: %w", destination, err)
	}
	return nil
}

// finishTagRename removes the original only after publishing. If that fails,
// withdraw our own destination if it still names the published inode.
func finishTagRename(p tagRenamePlan, published fs.FileInfo, remove func(string) error) (bool, error) {
	err := p.checkSource()
	if err == nil {
		err = remove(p.source)
	}
	if err == nil {
		return true, nil
	}
	failure := fmt.Errorf("could not remove source %q after publishing %q: %w", p.source, p.destination, err)
	info, err := os.Lstat(p.destination)
	if errors.Is(err, fs.ErrNotExist) {
		return false, failure
	}
	if err == nil && !os.SameFile(published, info) {
		err = errors.New("entry no longer names the published file")
	}
	if err == nil {
		err = remove(p.destination)
	}
	if err != nil {
		return false, fmt.Errorf("%w; could not withdraw destination %q: %w", failure, p.destination, err)
	}
	return false, failure
}

// rewriteFiletags updates actual front matter, not filetags examples in body text.
func rewriteFiletags(content, oldTag, newTag string) string {
	lines := strings.Split(content, "\n")
	walkFrontmatter(lines, func(i int, line string) {
		raw, ok := filetagsValue(line)
		if !ok {
			return
		}
		if tags, changed := replaceRenameTag(strings.Split(raw, ":"), oldTag, newTag); changed {
			indent := lines[i][:len(lines[i])-len(strings.TrimLeftFunc(lines[i], unicode.IsSpace))]
			cr := ""
			if strings.HasSuffix(lines[i], "\r") {
				cr = "\r"
			}
			lines[i] = indent + line[:len(filetagsKeyword)] + "   :" + strings.Join(tags, ":") + ":" + cr
		}
	})
	return strings.Join(lines, "\n")
}

// rewriteFilenameTags limits the change to the Denote tag slots, not the slug
// or signature (which may contain characters also used as separators).
func rewriteFilenameTags(filename, oldTag, newTag string) string {
	parts := denoteRe.FindStringSubmatchIndex(filename)
	if parts == nil || parts[8] < 0 {
		return filename
	}
	start, end := parts[8], parts[9]
	if tags, changed := replaceRenameTag(strings.Split(filename[start:end], "_"), oldTag, newTag); changed {
		return filename[:start] + strings.Join(tags, "_") + filename[end:]
	}
	return filename
}

func replaceRenameTag(tags []string, oldTag, newTag string) ([]string, bool) {
	if oldTag == newTag {
		return tags, false
	}
	var result []string
	found := false
	for _, tag := range tags {
		if strings.EqualFold(tag, oldTag) {
			found = true
		} else if !strings.EqualFold(tag, newTag) {
			result = append(result, tag)
		}
	}
	if !found {
		return tags, false
	}
	result = append(result, newTag)
	sort.Strings(result)
	return result, true
}
