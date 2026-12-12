package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExpectedArchiveName(t *testing.T) {
	got := expectedArchiveName("v0.1.9", "linux", "amd64")
	want := "axon_0.1.9_linux_amd64.tar.gz"
	if got != want {
		t.Fatalf("expectedArchiveName mismatch: got %q want %q", got, want)
	}

	got = expectedArchiveName("v0.1.9", "windows", "amd64")
	want = "axon_0.1.9_windows_amd64.zip"
	if got != want {
		t.Fatalf("expectedArchiveName mismatch: got %q want %q", got, want)
	}
}

func TestNormalizeReleaseVersion(t *testing.T) {
	if got := normalizeReleaseVersion("v0.1.9"); got != "0.1.9" {
		t.Fatalf("normalizeReleaseVersion mismatch: %q", got)
	}
	if got := normalizeReleaseVersion("0.1.9"); got != "0.1.9" {
		t.Fatalf("normalizeReleaseVersion mismatch: %q", got)
	}
}

func TestParseExpectedSHA256(t *testing.T) {
	manifest := strings.NewReader("" +
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa axon_0.1.9_linux_amd64.tar.gz\n" +
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb checksums.txt\n")

	h, err := parseExpectedSHA256(manifest, "axon_0.1.9_linux_amd64.tar.gz")
	if err != nil {
		t.Fatalf("parseExpectedSHA256 unexpected error: %v", err)
	}
	if h != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("unexpected hash: %s", h)
	}

	missingManifest := strings.NewReader("cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc otherfile\n")
	_, err = parseExpectedSHA256(missingManifest, "nope")
	if err == nil {
		t.Fatalf("expected error for missing checksum")
	}
}

func TestSanitizeArchivePath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"axon", "axon"},
		{"./axon", "axon"},
		{"dir/axon", "dir/axon"},
		{"../axon", ""},
		{"dir/../axon", ""},
		{"/abs/axon", ""},
		{"dir\\axon", "dir/axon"},
	}
	for _, c := range cases {
		got := sanitizeArchivePath(c.in)
		if got != c.want {
			t.Fatalf("sanitizeArchivePath(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

func writeFakeAxonScript(t *testing.T, path, ver string) {
	t.Helper()
	script := "#!/bin/sh\necho " + ver + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake script %s: %v", path, err)
	}
}

func TestInstallWithRollback_StagesAndReplaces(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script test is unix-only")
	}

	targetDir := t.TempDir()
	stagingSrcDir := t.TempDir()

	currentPath := filepath.Join(targetDir, "axon")
	newPath := filepath.Join(stagingSrcDir, "axon.new")
	backupPath := currentPath + ".bak"

	writeFakeAxonScript(t, currentPath, "0.3.17")
	writeFakeAxonScript(t, newPath, "0.3.18")

	if err := installWithRollback(currentPath, newPath, backupPath, "0.3.18"); err != nil {
		t.Fatalf("installWithRollback failed: %v", err)
	}

	if err := verifyBinaryVersion(currentPath, "0.3.18"); err != nil {
		t.Fatalf("updated binary verification failed: %v", err)
	}

	// Backup and temporary staged files should be cleaned up.
	entries, err := os.ReadDir(targetDir)
	if err != nil {
		t.Fatalf("readdir targetDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "axon" {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("expected only 'axon' in targetDir, got %v", names)
	}
}

func TestInstallWithRollback_RollsBackOnVersionMismatch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script test is unix-only")
	}

	targetDir := t.TempDir()
	stagingSrcDir := t.TempDir()

	currentPath := filepath.Join(targetDir, "axon")
	newPath := filepath.Join(stagingSrcDir, "axon.new")
	backupPath := currentPath + ".bak"

	writeFakeAxonScript(t, currentPath, "0.3.17")
	writeFakeAxonScript(t, newPath, "0.3.99")

	if err := installWithRollback(currentPath, newPath, backupPath, "0.3.18"); err == nil {
		t.Fatalf("expected version verification error, got nil")
	}

	// Original binary must be restored.
	if err := verifyBinaryVersion(currentPath, "0.3.17"); err != nil {
		t.Fatalf("expected rollback to 0.3.17, got error: %v", err)
	}

	// No staged .axon.new-* temp file should remain.
	matches, _ := filepath.Glob(filepath.Join(targetDir, ".axon.new-*"))
	if len(matches) != 0 {
		t.Fatalf("expected staged temp files to be cleaned up, found %v", matches)
	}
}
