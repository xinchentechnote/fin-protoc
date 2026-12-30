package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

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

func TestWriteGeneratedFilesStopsAtFirstError(t *testing.T) {
	dir := t.TempDir()
	blocked := filepath.Join(dir, "b")
	require.NoError(t, os.Mkdir(blocked, 0755))
	err := writeGeneratedFiles(dir, map[string][]byte{"c": nil, "b": nil, "a": nil})
	require.ErrorContains(t, err, blocked)
	require.FileExists(t, filepath.Join(dir, "a"))
	require.DirExists(t, blocked)
	require.NoFileExists(t, filepath.Join(dir, "c"))
	require.ErrorContains(t, writeGeneratedFiles(dir, map[string][]byte{"a/nested": nil}), "create directory")
}

func TestGeneratedFilePreservesExistingPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "packet.go")
	require.NoError(t, os.WriteFile(path, []byte("original"), 0600))
	original, err := os.Stat(path)
	require.NoError(t, err)
	require.NoError(t, writeGeneratedFiles(dir, map[string][]byte{"packet.go": []byte("replacement")}))
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, original.Mode().Perm(), info.Mode().Perm())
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
