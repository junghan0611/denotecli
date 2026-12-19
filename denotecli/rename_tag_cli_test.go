package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestCLIRenameTagSafety(t *testing.T) {
	bin := buildTestCLI(t)
	const src = "20260101T100000--test__old.org"
	const dst = "20260101T100000--test__new.org"
	const early = "20251231T100000--first__old.org"
	const original = "#+filetags: :old:\nSOURCE\n"
	const other = "#+filetags: :new:\nOTHER ORIGINAL\n"

	for _, scenario := range []string{"regular file", "directory", "dangling link", "converging candidates", "read-only source"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			writeNote(t, root, early, original)
			writeNote(t, root, src, original)
			path := filepath.Join(root, dst)
			switch scenario {
			case "regular file":
				writeNote(t, root, dst, other)
			case "directory":
				writeNote(t, path, "sentinel", other)
			case "dangling link":
				if err := os.Symlink("does-not-exist", path); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			case "converging candidates":
				writeNote(t, root, "20260101T100000--test__new_old.org", original+other)
			case "read-only source":
				if runtime.GOOS == "windows" {
					t.Skip("requires Unix mode bits")
				}
				if err := os.Chmod(filepath.Join(root, src), 0400); err != nil {
					t.Fatal(err)
				}
			}
			before := listDir(t, root)
			for _, mode := range []string{"preview", "apply"} {
				t.Run(mode, func(t *testing.T) {
					args := []string{"rename-tag", "--dirs", root, "--from", "old", "--to", "new"}
					if mode == "preview" {
						args = append(args, "--dry-run")
					}
					got := runCLI(t, bin, root, args...)
					if scenario == "read-only source" {
						got.assertFailure(t, "read-only", src)
					} else {
						got.assertFailure(t, "collision", path)
					}
					if after := listDir(t, root); !slices.Equal(after, before) {
						t.Errorf("directory changed: %v -> %v", before, after)
					}
					for _, name := range []string{early, src} {
						if value := readFile(t, filepath.Join(root, name)); value != original {
							t.Errorf("%s changed to %q", name, value)
						}
					}
					switch scenario {
					case "regular file":
						if value := readFile(t, path); value != other {
							t.Errorf("destination changed to %q", value)
						}
					case "directory":
						if value := readFile(t, filepath.Join(path, "sentinel")); value != other {
							t.Errorf("destination sentinel changed to %q", value)
						}
					case "dangling link":
						if target, err := os.Readlink(path); err != nil || target != "does-not-exist" {
							t.Errorf("destination link = %q, %v", target, err)
						}
					case "converging candidates":
						if value := readFile(t, filepath.Join(root, "20260101T100000--test__new_old.org")); value != original+other {
							t.Errorf("other candidate changed to %q", value)
						}
					case "read-only source":
						info, err := os.Stat(filepath.Join(root, src))
						if err != nil || info.Mode().Perm() != 0400 {
							t.Errorf("read-only source mode changed: %v, %v", info, err)
						}
					}
				})
			}
		})
	}

	t.Run("missing values never open the default collection", func(t *testing.T) {
		cases := []struct {
			name string
			args []string
			flag string
		}{
			{"trailing dirs", []string{"--from", "old", "--to", "new", "--dirs"}, "--dirs"},
			{"dir followed by dry-run", []string{"--from", "old", "--to", "new", "--dirs", "--dry-run"}, "--dirs"},
			{"empty dirs", []string{"--from", "old", "--to", "new", "--dirs", ""}, "--dirs"},
			{"missing source tag", []string{"--from", "--to", "new"}, "--from"},
			{"missing replacement tag", []string{"--from", "old", "--to", "--dry-run"}, "--to"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				root := t.TempDir()
				defaultOrg := filepath.Join(root, "org")
				writeNote(t, defaultOrg, src, original)
				got := runCLI(t, bin, root, append([]string{"rename-tag"}, tc.args...)...)
				if !slices.Equal(listDir(t, defaultOrg), []string{src}) || readFile(t, filepath.Join(defaultOrg, src)) != original {
					t.Error("malformed invocation changed the isolated default collection")
				}
				got.assertFailure(t, "missing value for "+tc.flag)
			})
		}
	})

	t.Run("unsafe tags", func(t *testing.T) {
		root := t.TempDir()
		writeNote(t, root, src, original)
		for _, tag := range []string{"../elsewhere", `nested\elsewhere`, "two_tags", "two:tags", "two,tags", "two\ntags"} {
			for _, mode := range [][]string{nil, {"--dry-run"}} {
				got := runCLI(t, bin, root, append([]string{"rename-tag", "--dirs", root, "--from", "old", "--to", tag}, mode...)...)
				got.assertFailure(t, "invalid new tag")
			}
		}
		if !slices.Equal(listDir(t, root), []string{src}) || readFile(t, filepath.Join(root, src)) != original {
			t.Fatal("rejected tags changed the directory or source")
		}
	})

	t.Run("failed staging leaves source untouched", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("requires Unix mode bits")
		}
		root := t.TempDir()
		path := filepath.Join(root, src)
		writeNote(t, root, src, original)
		if err := os.Chmod(root, 0500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(root, 0700); err != nil {
				t.Error(err)
			}
		})
		if probe, err := os.CreateTemp(root, "probe-"); err == nil {
			if err := probe.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(probe.Name()); err != nil {
				t.Fatal(err)
			}
			t.Skip("caller can write despite directory mode")
		} else if !os.IsPermission(err) {
			t.Fatalf("could not establish staging precondition: %v", err)
		}
		got := runCLI(t, bin, root, "rename-tag", "--dirs", root, "--from", "old", "--to", "new")
		got.assertFailure(t, "stage update", path)
		if !slices.Equal(listDir(t, root), []string{src}) || readFile(t, path) != original {
			t.Fatal("failed staging changed the directory or source")
		}
	})

	t.Run("overlapping roots and successful JSON paths", func(t *testing.T) {
		root := t.TempDir()
		notes := filepath.Join(root, "notes")
		writeNote(t, notes, src, original)
		source := filepath.Join(notes, src)
		if err := os.Chmod(source, 0640); err != nil {
			t.Fatal(err)
		}
		args := []string{"rename-tag", "--dirs", root + "," + notes, "--from", "old", "--to", "new"}
		preview := decodeCLI[RenameTagResult](t, runCLI(t, bin, root, append(args, "--dry-run")...))
		if !preview.DryRun || preview.Modified != 1 || !slices.Equal(preview.Files, []string{source}) {
			t.Fatalf("unexpected preview: %+v", preview)
		}
		if !slices.Equal(listDir(t, notes), []string{src}) || readFile(t, source) != original {
			t.Fatal("preview changed directory entries or source")
		}
		out := filepath.Join(notes, dst)
		result := decodeCLI[RenameTagResult](t, runCLI(t, bin, root, args...))
		if result.DryRun || result.Modified != 1 || !slices.Equal(result.Files, []string{out}) {
			t.Fatalf("unexpected apply result: %+v", result)
		}
		if !slices.Equal(listDir(t, notes), []string{dst}) || !strings.Contains(readFile(t, out), ":new:\nSOURCE\n") {
			t.Fatal("wrong directory entries or output bytes")
		}
		if runtime.GOOS != "windows" {
			info, err := os.Stat(out)
			if err != nil || info.Mode().Perm() != 0640 {
				t.Fatalf("destination permission bits changed: %v, %v", info, err)
			}
		}
	})
}
