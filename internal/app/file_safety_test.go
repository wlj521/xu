package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceLocalFileReplacesExisting(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, "new.part")
	local := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(tmp, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := replaceLocalFile(tmp, local); err != nil {
		t.Fatalf("replace: %v", err)
	}
	got, err := os.ReadFile(local)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("content = %q, want new", got)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("temporary file still exists: %v", err)
	}
	backups, err := filepath.Glob(local + ".xu-bak-*")
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 0 {
		t.Fatalf("backup files left behind: %v", backups)
	}
}

func TestReplaceLocalFileMissingTemporaryKeepsTarget(t *testing.T) {
	dir := t.TempDir()
	local := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(local, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := replaceLocalFile(filepath.Join(dir, "missing.part"), local); err == nil {
		t.Fatal("replace with a missing temporary file succeeded")
	}
	got, err := os.ReadFile(local)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old" {
		t.Fatalf("target was changed to %q", got)
	}
}

func TestLocalDownloadNameSanitizesAndDeduplicates(t *testing.T) {
	used := map[string]bool{}
	first := localDownloadName(used, `..\..\evil`)
	if strings.ContainsAny(first, `/\`) || first == "." || first == ".." {
		t.Fatalf("sanitized name %q can escape the download folder", first)
	}

	second := localDownloadName(used, "evil")
	third := localDownloadName(used, "EVIL")
	if strings.EqualFold(first, third) || strings.EqualFold(second, third) {
		t.Fatalf("names collide case-insensitively: %q, %q, %q", first, second, third)
	}
}

func TestSamePrefixWindowRejectsDifferentPart(t *testing.T) {
	first := bytes.Repeat([]byte("a"), 200<<10)
	second := append([]byte(nil), first...)
	second[len(second)-1] = 'b'
	if samePrefixWindow(bytes.NewReader(first), bytes.NewReader(second), int64(len(first))) {
		t.Fatal("a part with a different tail was accepted as the same source")
	}
	if !samePrefixWindow(bytes.NewReader(first), bytes.NewReader(first), int64(len(first))) {
		t.Fatal("identical content was rejected")
	}

	small := []byte("hello world")
	if !samePrefixWindow(bytes.NewReader(small), bytes.NewReader(small), int64(len(small))) {
		t.Fatal("identical small content was rejected")
	}
	other := []byte("hello there")
	if samePrefixWindow(bytes.NewReader(small), bytes.NewReader(other), int64(len(small))) {
		t.Fatal("different small content was accepted")
	}
}

func TestPathWithinRejectsParent(t *testing.T) {
	root := t.TempDir()
	if !pathWithin(root, filepath.Join(root, "sub", "file.txt")) {
		t.Fatal("an entry inside the root was rejected")
	}
	if pathWithin(root, filepath.Join(root, "..", "file.txt")) {
		t.Fatal("an entry outside the root was accepted")
	}
}
