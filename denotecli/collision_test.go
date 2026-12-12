// collision_test.go
//
// Regression tests for issue #1: same-second create silently overwrote a note
// or issued two notes with one ID, and read / graph then resolved that ID to
// different files.
//
// Contract locked here:
//   - create never overwrites; a second same-second create in the same --dir
//     fails with idInUseError whether or not the title differs.
//   - concurrent same-second creates: exactly one wins, the rest fail, no
//     claim file is left behind.
//   - read, read --outline and graph return the same ambiguousIDError when an
//     ID names more than one real note; the same note seen through nested
//     roots is not ambiguous; duplicates of other IDs never block a lookup.
//   - the successful create JSON shape is unchanged.

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var fixedNow = time.Date(2026, 12, 13, 6, 9, 30, 0, time.Local)

const fixedID = "20261213T060930"

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func wantIDInUse(t *testing.T, err error) {
	t.Helper()
	var e *idInUseError
	if !errors.As(err, &e) {
		t.Fatalf("want idInUseError, got %v", err)
	}
	if e.id != fixedID {
		t.Errorf("error id = %s, want %s", e.id, fixedID)
	}
}

func TestCreateSameSecondSameTitleDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	first, err := createNoteAt(dir, "A", []string{"test"}, "one", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	_, err = createNoteAt(dir, "A", []string{"test"}, "two", fixedNow)
	wantIDInUse(t, err)

	if got := readFile(t, first); !strings.Contains(got, "\none\n") || strings.Contains(got, "two") {
		t.Errorf("first note was modified:\n%s", got)
	}
	if names := listDir(t, dir); len(names) != 1 {
		t.Errorf("dir = %v, want only the first note", names)
	}
}

func TestCreateSameSecondDifferentTitleFails(t *testing.T) {
	dir := t.TempDir()
	if _, err := createNoteAt(dir, "A", []string{"test"}, "one", fixedNow); err != nil {
		t.Fatal(err)
	}
	_, err := createNoteAt(dir, "B", []string{"test"}, "three", fixedNow)
	wantIDInUse(t, err)
	if names := listDir(t, dir); len(names) != 1 || !strings.Contains(names[0], "--a__") {
		t.Errorf("dir = %v, want only A", names)
	}
}

func TestCreateCollidesWithAnyExtension(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, fixedID+"--other__test.md")
	os.WriteFile(md, []byte("keep"), 0644)
	_, err := createNoteAt(dir, "A", nil, "x", fixedNow)
	wantIDInUse(t, err)
	if readFile(t, md) != "keep" {
		t.Error("existing .md touched")
	}
}

func TestCreateRespectsForeignClaim(t *testing.T) {
	dir := t.TempDir()
	claim := filepath.Join(dir, ".denotecli-"+fixedID+".claim")
	os.WriteFile(claim, nil, 0644)
	_, err := createNoteAt(dir, "A", nil, "x", fixedNow)
	wantIDInUse(t, err)
	if _, err := os.Stat(claim); err != nil {
		t.Error("foreign claim was removed")
	}
	if names := listDir(t, dir); len(names) != 1 {
		t.Errorf("dir = %v, want only the foreign claim", names)
	}
}

func TestCreateNextSecondSucceeds(t *testing.T) {
	dir := t.TempDir()
	if _, err := createNoteAt(dir, "A", nil, "one", fixedNow); err != nil {
		t.Fatal(err)
	}
	if _, err := createNoteAt(dir, "A", nil, "two", fixedNow.Add(time.Second)); err != nil {
		t.Fatalf("next second should succeed: %v", err)
	}
	if names := listDir(t, dir); len(names) != 2 {
		t.Errorf("dir = %v, want 2 notes", names)
	}
}

func TestCreateConcurrentSameSecond(t *testing.T) {
	for round := 0; round < 20; round++ {
		dir := t.TempDir()
		const n = 16
		var wg sync.WaitGroup
		errs := make([]error, n)
		paths := make([]string, n)
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				title := "A"
				if i%2 == 1 {
					title = "B"
				}
				paths[i], errs[i] = createNoteAt(dir, title, []string{"test"}, title, fixedNow)
			}(i)
		}
		wg.Wait()

		wins := 0
		var winner string
		for i, err := range errs {
			if err == nil {
				wins++
				winner = paths[i]
				continue
			}
			var e *idInUseError
			if !errors.As(err, &e) {
				t.Fatalf("round %d: unexpected error %v", round, err)
			}
		}
		if wins != 1 {
			t.Fatalf("round %d: %d winners, want exactly 1", round, wins)
		}
		names := listDir(t, dir)
		if len(names) != 1 || filepath.Join(dir, names[0]) != winner {
			t.Fatalf("round %d: dir = %v, want only winner %s (no claim left)", round, names, winner)
		}
	}
}

// The success JSON of `create` is ParseFilename(created) + path; lock its
// keys and values so the fix does not move them.
func TestCreateSuccessJSONUnchanged(t *testing.T) {
	dir := t.TempDir()
	path, err := createNoteAt(dir, "Hello World", []string{"b", "a"}, "x", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	df, ok := ParseFilename(filepath.Base(path))
	if !ok {
		t.Fatal("parse")
	}
	df.Path = path
	b, _ := json.Marshal(df)
	var got map[string]any
	json.Unmarshal(b, &got)
	want := map[string]any{
		"id":    fixedID,
		"title": "hello-world",
		"tags":  []any{"a", "b"},
		"date":  "2026-12-13",
		"path":  filepath.Join(dir, fixedID+"--hello-world__a_b.org"),
	}
	if len(got) != len(want) {
		t.Errorf("keys = %v, want %v", got, want)
	}
	for k, v := range want {
		gb, _ := json.Marshal(got[k])
		wb, _ := json.Marshal(v)
		if string(gb) != string(wb) {
			t.Errorf("%s = %s, want %s", k, gb, wb)
		}
	}
}

// --- lookup ---

func writeNote(t *testing.T, dir, name, body string) {
	t.Helper()
	os.MkdirAll(dir, 0755)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func lookupAll(files []DenoteFile, id string) (titles []string, errs []error) {
	dc, err := ReadByID(files, id, 0, 0)
	titles, errs = append(titles, dc.Title), append(errs, err)
	do, err := ReadOutlineByID(files, id)
	titles, errs = append(titles, do.Title), append(errs, err)
	g, err := BuildGraph(files, id, 1)
	titles, errs = append(titles, g.Title), append(errs, err)
	return
}

func TestLookupAmbiguousIDFailsConsistently(t *testing.T) {
	dir := t.TempDir()
	writeNote(t, dir, fixedID+"--a__test.org", "#+title: A\n\ntwo\n")
	writeNote(t, dir, fixedID+"--b__test.org", "#+title: B\n\nthree\n")
	files := ScanDirs([]string{dir})

	_, errs := lookupAll(files, fixedID)
	var first string
	for i, err := range errs {
		var e *ambiguousIDError
		if !errors.As(err, &e) {
			t.Fatalf("lookup %d: want ambiguousIDError, got %v", i, err)
		}
		if len(e.paths) != 2 {
			t.Errorf("lookup %d: paths = %v", i, e.paths)
		}
		if i == 0 {
			first = err.Error()
		} else if err.Error() != first {
			t.Errorf("lookup %d: message differs:\n%s\n%s", i, err.Error(), first)
		}
	}
}

func TestLookupNestedRootsSameNoteNotAmbiguous(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "notes")
	writeNote(t, sub, fixedID+"--a__test.org", "#+title: A\n\nbody\n")
	files := ScanDirs([]string{root, sub})
	if len(files) != 2 {
		t.Fatalf("precondition: nested roots should observe the note twice, got %d", len(files))
	}
	titles, errs := lookupAll(files, fixedID)
	for i, err := range errs {
		if err != nil {
			t.Fatalf("lookup %d: %v", i, err)
		}
		if titles[i] != "A" {
			t.Errorf("lookup %d: title = %q", i, titles[i])
		}
	}
}

func TestLookupUnrelatedDuplicateDoesNotBlock(t *testing.T) {
	dir := t.TempDir()
	writeNote(t, dir, fixedID+"--a__test.org", "#+title: A\n")
	writeNote(t, dir, fixedID+"--b__test.org", "#+title: B\n")
	writeNote(t, dir, "20250101T100000--ok__test.org", "#+title: OK\n[[denote:"+fixedID+"]]\n")
	files := ScanDirs([]string{dir})
	titles, errs := lookupAll(files, "20250101T100000")
	for i, err := range errs {
		if err != nil {
			t.Fatalf("lookup %d: %v", i, err)
		}
		if titles[i] != "OK" {
			t.Errorf("lookup %d: title = %q", i, titles[i])
		}
	}
}

func TestLookupNotFoundUnchanged(t *testing.T) {
	_, errs := lookupAll(nil, "99999999T999999")
	for i, err := range errs {
		if err == nil || err.Error() != "not found: 99999999T999999" {
			t.Errorf("lookup %d: %v", i, err)
		}
	}
}
