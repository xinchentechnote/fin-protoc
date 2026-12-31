package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCompileLeavesIdenticalOutputsUntouched(t *testing.T) {
	input := filepath.Join("..", "internal", "parser", "testdata", "grammar_full.dsl")
	dir := t.TempDir()
	outputs := make(map[string]string)
	for _, target := range compileTargets {
		outputs[target.key] = filepath.Join(dir, target.key)
	}
	require.NoError(t, Compile(input, outputs))

	// An old timestamp makes accidental rewrites visible even on a coarse clock.
	stamp := time.Unix(1000000000, 0)
	before := make(map[string]os.FileInfo)
	for _, root := range outputs {
		count := len(before)
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			if err := os.Chtimes(path, stamp, stamp); err != nil {
				return err
			}
			before[path], err = os.Stat(path)
			return err
		})
		require.NoError(t, err)
		require.Greater(t, len(before), count, root)
	}
	require.NoError(t, Compile(input, outputs))
	for path, original := range before {
		current, err := os.Stat(path)
		require.NoError(t, err)
		require.True(t, os.SameFile(original, current), path)
		require.Equal(t, original.ModTime(), current.ModTime(), path)
	}
}

func TestPublishOnlyDifferentFiles(t *testing.T) {
	dir := t.TempDir()
	large := bytes.Repeat([]byte("x"), 130001)
	files := map[string][]byte{
		"empty": {}, "equal": large, "last": bytes.Clone(large),
		"shorter": []byte("old data"), "longer": []byte("old"),
	}
	require.NoError(t, writeGeneratedFiles(dir, files))
	files["last"][len(large)-1] = 'y'
	files["shorter"] = []byte("old")
	files["longer"] = []byte("old data")
	files["new"] = []byte{}
	plan, err := planOutputs("", []generatedFiles{{"Go", dir, files}})
	require.NoError(t, err)
	var replaced []string
	err = publishFiles(plan, func(from, to string) error {
		replaced = append(replaced, filepath.Base(to))
		return os.Rename(from, to)
	})
	require.NoError(t, err)
	require.Equal(t, []string{"last", "longer", "new", "shorter"}, replaced)
	for name, content := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		require.True(t, bytes.Equal(content, data), name)
	}
}

func TestUnchangedSymlinkAndReadOnlyTarget(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "original")
	require.NoError(t, os.WriteFile(path, []byte("keep"), 0400))
	t.Cleanup(func() { _ = os.Chmod(path, 0600) })
	link := filepath.Join(dir, "link")
	if err := os.Symlink("original", link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	require.NoError(t, writeGeneratedFiles(dir, map[string][]byte{"link": []byte("keep")}))
	require.ErrorContains(t, writeGeneratedFiles(dir, map[string][]byte{"link": []byte("edit")}), "not a writable regular file")
	assertFileContent(t, path, "keep")
	_, err := os.Readlink(link)
	require.NoError(t, err)
}

func TestUnchangedOutputsStillParticipateInRollback(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, writeGeneratedFiles(dir, map[string][]byte{"a": []byte("keep"), "b": []byte("old")}))
	path := filepath.Join(dir, "a")
	original, err := os.Stat(path)
	require.NoError(t, err)
	plan, err := planOutputs("", []generatedFiles{{"Go", dir, map[string][]byte{
		"a": []byte("keep"), "b": []byte("new"), "c": nil,
	}}})
	require.NoError(t, err)
	failure := errors.New("last rename failed")
	err = publishFiles(plan, func(from, to string) error {
		require.NotEqual(t, "a", filepath.Base(to))
		if filepath.Base(to) == "c" {
			assertFileContent(t, filepath.Join(dir, "b"), "new")
			return failure
		}
		return os.Rename(from, to)
	})
	require.ErrorIs(t, err, failure)
	current, err := os.Stat(path)
	require.NoError(t, err)
	require.True(t, os.SameFile(original, current))
	assertFileContent(t, filepath.Join(dir, "b"), "old")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 2)
}

func TestReplacedUnchangedDestinationCausesRollback(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, writeGeneratedFiles(dir, map[string][]byte{"a": []byte("keep"), "b": []byte("old")}))
	plan, err := planOutputs("", []generatedFiles{{"Go", dir, map[string][]byte{"a": []byte("keep"), "b": []byte("new")}}})
	require.NoError(t, err)
	err = publishFiles(plan, func(from, to string) error {
		require.Equal(t, "b", filepath.Base(to))
		require.NoError(t, writeFileAtomically(filepath.Join(dir, "a"), []byte("external")))
		return os.Rename(from, to)
	})
	require.ErrorContains(t, err, "changed during generation")
	assertFileContent(t, filepath.Join(dir, "a"), "external")
	assertFileContent(t, filepath.Join(dir, "b"), "old")
}

func TestPublishRejectsInPlaceEditAfterPlan(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(path, []byte("old"), 0600))
	stamp := time.Unix(1000000000, 0)
	require.NoError(t, os.Chtimes(path, stamp, stamp))
	plan, err := planOutputs("", []generatedFiles{{"Go", dir, map[string][]byte{"file": []byte("new")}}})
	require.NoError(t, err)
	// Same identity and length, different modification time.
	require.NoError(t, os.WriteFile(path, []byte("ext"), 0600))
	require.ErrorContains(t, publishFiles(plan, os.Rename), "changed during generation")
	assertFileContent(t, path, "ext")
}

func TestOutputDirectoryResolutionIsLocalToPlan(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "out")
	files := map[string][]byte{"a": []byte("first"), "b": []byte("second")}
	for _, name := range []string{"one", "two"} {
		dir := filepath.Join(root, name)
		require.NoError(t, os.Mkdir(dir, 0755))
		if err := os.Symlink(dir, link); err != nil {
			t.Skipf("directory symlinks unavailable: %v", err)
		}
		require.NoError(t, writeGeneratedFiles(link, files))
		assertFileContent(t, filepath.Join(dir, "a"), "first")
		assertFileContent(t, filepath.Join(dir, "b"), "second")
		require.NoError(t, os.Remove(link))
	}
}
