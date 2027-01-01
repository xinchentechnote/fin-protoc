package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func writeGeneratedFiles(dir string, files map[string][]byte) error {
	return writeOutputs("", []generatedFiles{{lang: "Go", path: dir, files: files}})
}

// On Windows, os.Stat can defer looking up a file's ID until os.SameFile
// is called. Capture it from a handle before a rename changes the path,
// then close the handle so it cannot block replacement.
func snapshotFile(t *testing.T, path string) os.FileInfo {
	t.Helper()
	f, err := os.Open(path)
	require.NoError(t, err)
	info, err := f.Stat()
	require.NoError(t, f.Close())
	require.NoError(t, err)
	return info
}

func TestWriteGeneratedFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string][]byte{
		"root.go":    []byte("package messages"),
		"sub/one.go": []byte("first version"),
	}
	require.NoError(t, writeGeneratedFiles(dir, files))
	for name, want := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		require.Equal(t, want, data)
	}
	require.NoError(t, writeGeneratedFiles(dir, map[string][]byte{"sub/one.go": []byte("new")}))
	data, err := os.ReadFile(filepath.Join(dir, "sub/one.go"))
	require.NoError(t, err)
	require.Equal(t, "new", string(data))
}

func TestWriteGeneratedFilesLeavesNoPartialOutput(t *testing.T) {
	dir := t.TempDir()
	blocked := filepath.Join(dir, "b")
	require.NoError(t, os.Mkdir(blocked, 0755))
	err := writeGeneratedFiles(dir, map[string][]byte{"c": nil, "b": nil, "a": nil})
	require.ErrorContains(t, err, blocked)
	require.NoFileExists(t, filepath.Join(dir, "a"))
	require.DirExists(t, blocked)
	require.NoFileExists(t, filepath.Join(dir, "c"))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a"), []byte("keep"), 0600))
	require.ErrorContains(t, writeGeneratedFiles(dir, map[string][]byte{"a/nested": nil}), "write error for Go")
}

func TestGeneratedFilePreservesExistingPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "packet.go")
	require.NoError(t, os.WriteFile(path, []byte("original"), 0600))
	original := snapshotFile(t, path)
	require.NoError(t, writeGeneratedFiles(dir, map[string][]byte{"packet.go": []byte("replacement")}))
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, original.Mode().Perm(), info.Mode().Perm())
	require.False(t, os.SameFile(original, info), "existing file was modified in place")
	require.NoError(t, os.Chmod(path, 0400))
	t.Cleanup(func() { _ = os.Chmod(path, 0600) })
	require.ErrorContains(t, writeGeneratedFiles(dir, map[string][]byte{"packet.go": []byte("ignored")}), path)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "replacement", string(data))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestGeneratedFileReplacesTargetAndKeepsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "actual.go")
	link := filepath.Join(dir, "packet.go")
	require.NoError(t, os.WriteFile(target, []byte("old"), 0600))
	if err := os.Symlink(filepath.Base(target), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	original := snapshotFile(t, target)
	files := map[string][]byte{"packet.go": []byte("new")}
	require.NoError(t, writeGeneratedFiles(dir, files))
	current, err := os.Stat(target)
	require.NoError(t, err)
	require.False(t, os.SameFile(original, current), "existing file was modified in place")
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, "new", string(data))
	dest, err := os.Readlink(link)
	require.NoError(t, err)
	require.Equal(t, filepath.Base(target), dest)

	require.NoError(t, os.Remove(target))
	require.Error(t, writeGeneratedFiles(dir, files))
	require.NoFileExists(t, target)
	_, err = os.Readlink(link)
	require.NoError(t, err)
}
