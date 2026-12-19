package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func buildTestCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "denotecli")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	return bin
}

// Run the real entry point: package tests cannot detect regressions in argument
// dispatch, exit status, or the separation between JSON and diagnostics.
func TestCLIContract(t *testing.T) {
	bin := buildTestCLI(t)

	t.Run("empty search versus invalid flag", func(t *testing.T) {
		root := t.TempDir()
		for _, cmd := range []string{"search", "search-content", "search-headings"} {
			t.Run(cmd, func(t *testing.T) {
				got := runCLI(t, bin, root, cmd, "missing", "--dirs", root)
				if got.code != 0 || got.stderr != "" || strings.TrimSpace(got.stdout) != "[]" {
					t.Fatalf("empty search: got %+v, want exit 0, JSON [], no stderr", got)
				}
				got = runCLI(t, bin, root, cmd, "missing", "--dirs", root, "--tag", "sample")
				got.assertFailure(t, "unknown flag: --tag")
			})
		}
	})

	t.Run("ambiguous read and graph", func(t *testing.T) {
		root := t.TempDir()
		a, b := fixedID+"--a.org", fixedID+"--b.org"
		writeNote(t, root, a, "#+title: A\n\nfirst body\n")
		writeNote(t, root, b, "#+title: B\n\nsecond body\n")
		lookups := [][]string{{"read", fixedID}, {"read", fixedID, "--outline"}, {"graph", fixedID}}
		for _, args := range lookups {
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				got := runCLI(t, bin, root, append(args, "--dirs", root)...)
				got.assertFailure(t, "ambiguous id: "+fixedID, filepath.Join(root, a), filepath.Join(root, b))
			})
		}
	})

	t.Run("create reports the written note and refuses a file as directory", func(t *testing.T) {
		root := t.TempDir()
		const body = "* Sample heading\nSample body"
		got := runCLI(t, bin, root, "create", "--dir", root, "--title", "Sample Note", "--tags", "z,a", "--content", body)
		note := decodeCLI[DenoteFile](t, got)
		if note.ID == "" || note.Title != "sample-note" || !slices.Equal(note.Tags, []string{"a", "z"}) {
			t.Fatalf("unexpected create metadata: %+v", note)
		}
		name := note.ID + "--sample-note__a_z.org"
		path := filepath.Join(root, name)
		if note.Path != path || !slices.Equal(listDir(t, root), []string{name}) {
			t.Fatalf("reported path %q or directory contents do not match lone note %q", note.Path, path)
		}
		original := readFile(t, path)
		if !strings.Contains(original, "#+identifier: "+note.ID+"\n") ||
			!strings.Contains(original, ":a:z:\n") || !strings.HasSuffix(original, "\n"+body+"\n") {
			t.Fatalf("unexpected on-disk note: %q", original)
		}

		got = runCLI(t, bin, root, "create", "--dir", path, "--title", "Must Not Write")
		got.assertFailure(t, "mkdir", path)
		if !slices.Equal(listDir(t, root), []string{name}) || readFile(t, path) != original {
			t.Fatal("failed create changed the directory or its existing note")
		}
	})

	t.Run("rename dry-run leaves source bytes and paths unchanged", func(t *testing.T) {
		root := t.TempDir()
		name := fixedID + "--sample__old.org"
		const original = "#+title: Sample\n#+filetags: :old:\n\n* Body\n"
		writeNote(t, root, name, original)
		got := runCLI(t, bin, root, "rename-tag", "--dirs", root, "--from", "old", "--to", "new", "--dry-run")
		plan := decodeCLI[RenameTagResult](t, got)
		if !plan.DryRun || plan.Modified != 1 || plan.OldTag != "old" || plan.NewTag != "new" {
			t.Fatalf("unexpected preview: %+v", plan)
		}
		if !slices.Equal(listDir(t, root), []string{name}) || readFile(t, filepath.Join(root, name)) != original {
			t.Fatal("dry-run changed directory entries or source bytes")
		}
	})

	t.Run("agenda rejects an incomplete range", func(t *testing.T) {
		root := t.TempDir()
		got := runCLI(t, bin, root, "agenda", "--dirs", root, "--from", "2026-12-19")
		got.assertFailure(t, "--from and --to must be used together")
	})
}

type cliResult struct {
	code           int
	stdout, stderr string
}

func runCLI(t *testing.T, bin, root string, args ...string) cliResult {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = root
	// Even an accidental fallback to the default notes directory stays isolated.
	cmd.Env = append(cmd.Environ(), "HOME="+root, "USERPROFILE="+root)
	var out, diag bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diag
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("run %v: %v", args, err)
		}
		code = exit.ExitCode()
	}
	return cliResult{code: code, stdout: out.String(), stderr: diag.String()}
}

func (r cliResult) assertFailure(t *testing.T, diagnostics ...string) {
	t.Helper()
	if r.code != 1 || r.stdout != "" || !strings.HasPrefix(r.stderr, "error: ") {
		t.Fatalf("got %+v, want exit 1, empty stdout and an error on stderr", r)
	}
	for _, text := range diagnostics {
		if !strings.Contains(r.stderr, text) {
			t.Errorf("stderr %q does not contain %q", r.stderr, text)
		}
	}
}

func decodeCLI[T any](t *testing.T, r cliResult) T {
	t.Helper()
	var result T
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("got %+v, want exit 0 and empty stderr", r)
	}
	if err := json.Unmarshal([]byte(r.stdout), &result); err != nil {
		t.Fatalf("invalid JSON stdout %q: %v", r.stdout, err)
	}
	return result
}
