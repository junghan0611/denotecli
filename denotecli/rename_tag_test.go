// rename_tag_test.go
package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func setupRenameTestDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes")
	os.MkdirAll(notes, 0755)

	files := []struct {
		name    string
		content string
	}{
		{"20250101T100000--테스트-노트__apples_emacs_test.org",
			"#+title: 테스트 노트\n#+filetags: :apples:emacs:test:\n#+identifier: 20250101T100000\n\n* 본문\n"},
		{"20250102T100000--두번째-노트__apples_vim.org",
			"#+title: 두번째 노트\n#+filetags: :apples:vim:\n#+identifier: 20250102T100000\n\n* 내용\n"},
		{"20250103T100000--다른-노트__emacs_config.org",
			"#+title: 다른 노트\n#+filetags: :emacs:config:\n#+identifier: 20250103T100000\n\n* 설정\n"},
	}

	for _, f := range files {
		os.WriteFile(filepath.Join(notes, f.name), []byte(f.content), 0644)
	}
	return dir
}

func TestRenameTagDryRun(t *testing.T) {
	dir := setupRenameTestDir(t)
	files := ScanDirs([]string{dir})

	result, err := RenameTag(files, "apples", "apple", true)
	if err != nil {
		t.Fatal(err)
	}
	if result.Modified != 2 {
		t.Errorf("expected 2 modified, got %d", result.Modified)
	}
	if !result.DryRun {
		t.Error("should be dry run")
	}

	// Verify files NOT actually changed
	files2 := ScanDirs([]string{dir})
	for _, f := range files2 {
		if hasTag(f.Tags, "apple") {
			t.Error("dry run should not modify files")
		}
	}
}

func TestRenameTagActual(t *testing.T) {
	dir := setupRenameTestDir(t)
	files := ScanDirs([]string{dir})

	result, err := RenameTag(files, "apples", "apple", false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Modified != 2 {
		t.Errorf("expected 2 modified, got %d", result.Modified)
	}

	// Re-scan and verify
	files2 := ScanDirs([]string{dir})
	appleCount := 0
	applesCount := 0
	for _, f := range files2 {
		for _, tag := range f.Tags {
			if tag == "apple" {
				appleCount++
			}
			if tag == "apples" {
				applesCount++
			}
		}
	}
	if appleCount != 2 {
		t.Errorf("expected 2 files with 'apple', got %d", appleCount)
	}
	if applesCount != 0 {
		t.Errorf("expected 0 files with 'apples', got %d", applesCount)
	}

	// Verify frontmatter also updated
	for _, f := range files2 {
		if hasTag(f.Tags, "apple") {
			data, _ := os.ReadFile(f.Path)
			content := string(data)
			if strings.Contains(content, ":apples:") {
				t.Errorf("frontmatter still has :apples: in %s", f.Path)
			}
			if !strings.Contains(content, ":apple:") {
				t.Errorf("frontmatter missing :apple: in %s", f.Path)
			}
		}
	}
}

func TestRenameTagSorted(t *testing.T) {
	dir := setupRenameTestDir(t)
	files := ScanDirs([]string{dir})

	// Rename 'apples' to 'aaa' — should sort before other tags
	result, err := RenameTag(files, "apples", "aaa", false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Modified != 2 {
		t.Fatal("expected 2")
	}

	// Verify tags are sorted in filename
	files2 := ScanDirs([]string{dir})
	for _, f := range files2 {
		if hasTag(f.Tags, "aaa") {
			// First tag should be 'aaa'
			if f.Tags[0] != "aaa" {
				t.Errorf("tags not sorted in filename: %v", f.Tags)
			}
		}
	}
}

func TestRenameTagNoMatch(t *testing.T) {
	dir := setupRenameTestDir(t)
	files := ScanDirs([]string{dir})

	result, err := RenameTag(files, "nonexistent", "something", false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Modified != 0 {
		t.Errorf("expected 0 modified, got %d", result.Modified)
	}
}

func TestRenameTagMerge(t *testing.T) {
	// If file already has newTag, rename should merge (not duplicate)
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes")
	os.MkdirAll(notes, 0755)
	os.WriteFile(filepath.Join(notes, "20250101T100000--note__apple_apples.org"),
		[]byte("#+title: note\n#+filetags: :apple:apples:\n#+identifier: 20250101T100000\n"), 0644)

	files := ScanDirs([]string{dir})
	result, err := RenameTag(files, "apples", "apple", false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Modified != 1 {
		t.Fatalf("expected 1, got %d", result.Modified)
	}

	// Should have apple once, not twice
	files2 := ScanDirs([]string{dir})
	for _, f := range files2 {
		count := 0
		for _, tag := range f.Tags {
			if tag == "apple" {
				count++
			}
		}
		if count != 1 {
			t.Errorf("apple count = %d, want 1. tags: %v", count, f.Tags)
		}
	}
}

func TestRewriteFilenameTags(t *testing.T) {
	cases := []struct {
		filename string
		oldTag   string
		newTag   string
		want     string
	}{
		{"20250101T100000--note__apples_emacs.org", "apples", "apple", "20250101T100000--note__apple_emacs.org"},
		{"20250101T100000--note__vim.org", "vim", "neovim", "20250101T100000--note__neovim.org"},
		{"20250101T100000--note.org", "test", "foo", "20250101T100000--note.org"}, // no tags section
	}
	for _, c := range cases {
		got := rewriteFilenameTags(c.filename, c.oldTag, c.newTag)
		if got != c.want {
			t.Errorf("rewriteFilenameTags(%q, %q, %q) = %q, want %q", c.filename, c.oldTag, c.newTag, got, c.want)
		}
	}
}

func TestRewriteFiletags(t *testing.T) {
	content := "#+title: Test\n#+filetags: :apples:emacs:test:\n#+identifier: 123\n"
	got := rewriteFiletags(content, "apples", "apple")
	if !strings.Contains(got, ":apple:") {
		t.Error("missing :apple:")
	}
	if strings.Contains(got, ":apples:") {
		t.Error("still has :apples:")
	}
	// Should be sorted
	if !strings.Contains(got, ":apple:emacs:test:") {
		t.Errorf("not sorted: %s", got)
	}
}

func TestRenameTagDestinationAppearsAfterPlanning(t *testing.T) {
	dir := t.TempDir()
	const first = "20250101T100000--first__old.org"
	const firstResult = "20250101T100000--first__new.org"
	const second = "20250102T100000--second__old.org"
	const secondResult = "20250102T100000--second__new.org"
	const original = "#+filetags: :old:\nSOURCE\n"
	const other = "separate writer's file\n"
	writeNote(t, dir, first, original)
	writeNote(t, dir, second, original)
	plan, err := planTagRenames(ScanDirs([]string{dir}), "old", "new")
	if err != nil || len(plan) != 2 {
		t.Fatalf("plan: %+v, %v", plan, err)
	}
	writeNote(t, dir, secondResult, other)
	_, err = applyTagRenames(plan)
	if !errors.Is(err, fs.ErrExist) || !strings.Contains(err.Error(), secondResult) ||
		!strings.Contains(err.Error(), "already applied to") || !strings.Contains(err.Error(), firstResult) {
		t.Fatalf("expected no-replace failure and earlier progress, got %v", err)
	}
	if got := listDir(t, dir); !slices.Equal(got, []string{firstResult, secondResult, second}) {
		t.Fatalf("unexpected directory entries: %v", got)
	}
	for name, want := range map[string]string{firstResult: "#+filetags:   :new:\nSOURCE\n", second: original, secondResult: other} {
		if got := readFile(t, filepath.Join(dir, name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestRenameTagWithdrawsPublishedFileWhenSourceRemovalFails(t *testing.T) {
	for _, failWithdrawal := range []bool{false, true} {
		name := "withdrawn"
		if failWithdrawal {
			name = "withdrawal failure reported"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			const original = "#+filetags: :old:\nSOURCE\n"
			const updated = "#+filetags: :new:\nSOURCE\n"
			writeNote(t, dir, "old.org", original)
			writeNote(t, dir, "new.org", updated)
			source, dest := filepath.Join(dir, "old.org"), filepath.Join(dir, "new.org")
			oldInfo, err := os.Stat(source)
			if err != nil {
				t.Fatal(err)
			}
			published, err := os.Stat(dest)
			if err != nil {
				t.Fatal(err)
			}
			p := tagRenamePlan{source: source, destination: dest, info: oldInfo}
			changed, err := finishTagRename(p, published, func(path string) error {
				if path == source || failWithdrawal {
					return fs.ErrPermission
				}
				return os.Remove(path)
			})
			if changed || !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), "could not remove source") {
				t.Fatalf("changed = %v, err = %v", changed, err)
			}
			if readFile(t, source) != original {
				t.Fatal("source changed")
			}
			if failWithdrawal {
				if !strings.Contains(err.Error(), "could not withdraw destination") || !strings.Contains(err.Error(), dest) ||
					!slices.Equal(listDir(t, dir), []string{"new.org", "old.org"}) || readFile(t, dest) != updated {
					t.Fatalf("withdrawal failure not preserved and reported: %v", err)
				}
			} else if !slices.Equal(listDir(t, dir), []string{"old.org"}) {
				t.Fatal("destination not withdrawn")
			}
		})
	}
}

func TestRenameTagPreservesOneSidedTagsAndBody(t *testing.T) {
	dir := t.TempDir()
	const headerOnly = "20250101T100000--header.org"
	const filenameOnly = "20250102T100000--filename__old.org"
	const example = "* Example\r\n#+filetags: :old:\r\n"
	writeNote(t, dir, headerOnly, "  #+FILETAGS: :OLD:\r\n\r\n"+example)
	writeNote(t, dir, filenameOnly, example)
	fileInfo, err := os.Stat(filepath.Join(dir, filenameOnly))
	if err != nil {
		t.Fatal(err)
	}
	result, err := RenameTag(ScanDirs([]string{dir}), "old", "new", false)
	dest := filepath.Join(dir, "20250102T100000--filename__new.org")
	if err != nil || result.Modified != 2 || !slices.Equal(result.Files, []string{filepath.Join(dir, headerOnly), dest}) {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	if got := readFile(t, filepath.Join(dir, headerOnly)); got != "  #+FILETAGS:   :new:\r\n\r\n"+example {
		t.Fatalf("header-only update: %q", got)
	}
	if info, err := os.Stat(dest); err != nil || !os.SameFile(info, fileInfo) || readFile(t, dest) != example {
		t.Fatalf("filename-only update changed source inode or contents: %v", err)
	}
	if got := listDir(t, dir); !slices.Equal(got, []string{headerOnly, filepath.Base(dest)}) {
		t.Fatalf("unexpected files: %v", got)
	}
}
