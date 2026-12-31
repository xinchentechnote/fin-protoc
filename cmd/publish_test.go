package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, want, string(data))
}

func TestCompileRejectsConflictingOutputsBeforeWriting(t *testing.T) {
	input := writeDslFile(t, compileTestDSL)
	t.Run("reserved name in later language", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "out")
		err := Compile(writeDslFile(t, "root packet Root {}"), map[string]string{"go": dir, "c": dir})
		require.ErrorContains(t, err, "root.h")
		require.ErrorContains(t, err, "failed to generate C code")
		require.NoDirExists(t, dir)
	})
	t.Run("file used as output directory", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "out")
		err := Compile(input, map[string]string{"go": dir, "rust": filepath.Join(dir, "logon.go", "sub")})
		require.ErrorContains(t, err, "logon.go")
		require.ErrorContains(t, err, "Rust")
		require.ErrorContains(t, err, "Go")
		require.NoDirExists(t, dir)
	})
	t.Run("input is an output", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "root_packet.go")
		require.NoError(t, os.WriteFile(path, []byte(compileTestDSL), 0600))
		err := Compile(path, map[string]string{"go": dir})
		require.ErrorContains(t, err, "would overwrite input")
		assertFileContent(t, path, compileTestDSL)
		require.NoFileExists(t, filepath.Join(dir, "logon.go"))
	})
	t.Run("different targets resolve to one file", func(t *testing.T) {
		dir := t.TempDir()
		goFile := filepath.Join(dir, "logon.go")
		require.NoError(t, os.WriteFile(goFile, []byte("keep"), 0600))
		if err := os.Symlink("logon.go", filepath.Join(dir, "logon.rs")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		err := Compile(input, map[string]string{"rust": dir, "go": dir})
		require.ErrorContains(t, err, "conflicting output paths")
		require.ErrorContains(t, err, "logon.rs")
		require.ErrorContains(t, err, "logon.go")
		assertFileContent(t, goFile, "keep")
		require.NoFileExists(t, filepath.Join(dir, "lib.rs"))
	})
}

func TestCompileSharedDirectoryCanBeRegenerated(t *testing.T) {
	dir := t.TempDir()
	outputs := map[string]string{"go": dir, "rust": dir}
	for _, field := range []string{"OldPrice", "NewPrice"} {
		require.NoError(t, Compile(writeDslFile(t, "root packet Frame { u32 "+field+", }"), outputs))
	}
	for name, expected := range map[string]string{"frame.go": "NewPrice", "frame.rs": "new_price"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		require.Contains(t, string(data), expected)
	}
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 5)
}

func TestCompileStagingFailurePreservesEarlierLanguage(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "lib.rs")
	require.NoError(t, os.WriteFile(old, []byte("previous"), 0600))
	blocked := filepath.Join(dir, "root_packet.go")
	require.NoError(t, os.Mkdir(blocked, 0755))
	err := Compile(writeDslFile(t, compileTestDSL), map[string]string{"rust": dir, "go": dir})
	require.ErrorContains(t, err, "write error for Go")
	assertFileContent(t, old, "previous")
	require.DirExists(t, blocked)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 2)
}

func TestOutputPlanChecksRelativePaths(t *testing.T) {
	dir := t.TempDir()
	require.ErrorContains(t, writeGeneratedFiles(dir, map[string][]byte{"../out": nil}), "invalid")
	require.ErrorContains(t, writeGeneratedFiles(dir, map[string][]byte{"./a": nil, "a": nil}), "conflicting output paths")
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	err := writeOutputs("", []generatedFiles{
		{"first", dir, map[string][]byte{"new/file": nil}},
		{"second", alias, map[string][]byte{"new/file": nil}},
	})
	require.ErrorContains(t, err, "conflicting output paths")
	require.NoDirExists(t, filepath.Join(dir, "new"))
}

func TestPublishRollsBackAcrossTargets(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "a.go")
	require.NoError(t, os.WriteFile(old, []byte("original"), 0600))
	orig, err := os.Stat(old)
	require.NoError(t, err)
	plan, err := planOutputs("", []generatedFiles{
		{"Go", dir, map[string][]byte{"a.go": []byte("new"), "b/new.go": nil}},
		{"Rust", filepath.Join(dir, "rust"), map[string][]byte{"lib.rs": nil}},
	})
	require.NoError(t, err)
	failure := errors.New("injected rename failure")
	err = publishFiles(plan, func(from, to string) error {
		if filepath.Base(to) == "lib.rs" {
			assertFileContent(t, old, "new")
			require.FileExists(t, filepath.Join(dir, "b/new.go"))
			return failure
		}
		return os.Rename(from, to)
	})
	require.ErrorIs(t, err, failure)
	require.ErrorContains(t, err, "Rust")
	assertFileContent(t, old, "original")
	restored, err := os.Stat(old)
	require.NoError(t, err)
	require.True(t, os.SameFile(orig, restored))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestPublishDoesNotOverwriteUnexpectedFile(t *testing.T) {
	dir := t.TempDir()
	plan, err := planOutputs("", []generatedFiles{{"Go", dir, map[string][]byte{"a": nil, "b": nil}}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b"), []byte("external"), 0600))
	err = publishFiles(plan, os.Rename)
	require.ErrorContains(t, err, "changed during generation")
	require.NoFileExists(t, filepath.Join(dir, "a"))
	assertFileContent(t, filepath.Join(dir, "b"), "external")
}

func TestRollbackKeepsBackupWhenRestoreFails(t *testing.T) {
	dir := t.TempDir()
	blocked := filepath.Join(dir, "a")
	require.NoError(t, os.WriteFile(blocked, []byte("original"), 0600))
	plan, err := planOutputs("", []generatedFiles{{"Go", dir, map[string][]byte{"a": nil, "b": nil}}})
	require.NoError(t, err)
	failure := errors.New("injected rename failure")
	var backup string
	err = publishFiles(plan, func(from, to string) error {
		if filepath.Base(to) == "b" {
			backup = plan[0].backup
			require.NoError(t, os.Remove(blocked))
			require.NoError(t, os.Mkdir(blocked, 0755))
			return failure
		}
		return os.Rename(from, to)
	})
	require.ErrorIs(t, err, failure)
	require.ErrorContains(t, err, "restore")
	require.ErrorContains(t, err, backup)
	assertFileContent(t, backup, "original")
}

func TestBackupFallbackKeepsUnrelatedFiles(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "frame")
	require.NoError(t, os.WriteFile(old, []byte("original"), 0600))
	plan, err := planOutputs("", []generatedFiles{{"Go", dir, map[string][]byte{"frame": nil}}})
	require.NoError(t, err)
	file := plan[0]
	require.NoError(t, file.stage())
	// An occupied link name forces the copy path even on a local filesystem.
	occupied := file.temp + ".bak"
	require.NoError(t, os.WriteFile(occupied, []byte("unrelated"), 0600))
	require.NoError(t, file.saveOriginal())
	require.NotEqual(t, occupied, file.backup)
	require.NoError(t, os.Rename(file.temp, file.dest))
	require.NoError(t, rollback(plan))
	assertFileContent(t, occupied, "unrelated")
	assertFileContent(t, old, "original")
	info, err := os.Stat(old)
	require.NoError(t, err)
	require.Equal(t, file.original.Mode().Perm(), info.Mode().Perm())
}

func TestPublishRejectsChangedParent(t *testing.T) {
	dir := t.TempDir()
	plan, err := planOutputs("", []generatedFiles{{"Go", dir, map[string][]byte{"a/nested/one": nil, "b/two": nil}}})
	require.NoError(t, err)
	blocked := filepath.Join(dir, "b")
	require.NoError(t, os.WriteFile(blocked, []byte("external"), 0600))
	err = publishFiles(plan, os.Rename)
	require.ErrorContains(t, err, "create directory")
	assertFileContent(t, blocked, "external")
	require.NoDirExists(t, filepath.Join(dir, "a"))
}
