package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/parser"
)

// runFormat executes the format command with the given flags and returns the
// command error (nil means exit code 0 for the CLI).
func runFormat(t *testing.T, args ...string) error {
	t.Helper()
	// reset the shared flag bindings so values cannot leak between tests
	file, dsl = "", ""
	rootCmd.SetArgs(append([]string{"format"}, args...))
	return rootCmd.Execute()
}

func TestFormatFromDslString(t *testing.T) {
	assert.NoError(t, runFormat(t, "-d", "packet A { u16 X, }"))
}

func TestFormatRequiresInput(t *testing.T) {
	err := runFormat(t)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "please provide a DSL string or a file path")
}

func TestFormatFileNotFound(t *testing.T) {
	err := runFormat(t, "-f", filepath.Join(t.TempDir(), "missing.dsl"))
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "read file")
}

func TestFormatWritesBackToFile(t *testing.T) {
	input := "packet A{u16 X,}"
	path := filepath.Join(t.TempDir(), "in.dsl")
	require.NoError(t, os.WriteFile(path, []byte(input), 0644))

	assert.NoError(t, runFormat(t, "-f", path))

	expected, err := parser.FormatPacketDsl(input)
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, expected, string(data))
	assert.NotEqual(t, input, string(data), "file should have been reformatted")
}

// TestFormatWriteFailureReturnsError guards the write-back error path: a
// failed write must surface as a command error (non-zero exit), not success.
func TestFormatWriteFailureReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "readonly.dsl")
	require.NoError(t, os.WriteFile(path, []byte("packet A { u16 X, }"), 0444))
	t.Cleanup(func() { _ = os.Chmod(path, 0644) })

	err := runFormat(t, "-f", path)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "write formatted DSL")
}

func TestFormatRejectsInvalidInputWithoutChangingFile(t *testing.T) {
	for name, input := range map[string]string{
		"unrecognized top level": "typo packet A {}",
		"between packets":        "packet A {} typo packet B {}",
		"trailing tokens":        "packet A {} leftovers",
		"invalid character":      "packet A { u8 x$, }",
		"trailing character":     "packet A {} $",
		"missing brace":          "packet A { u8 x,",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeDslFile(t, input)
			err := runFormat(t, "-f", path)
			assert.ErrorContains(t, err, "line 1:")
			got, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, input, string(got))
			assert.ErrorContains(t, Compile(path, nil), "line 1:")
		})
	}
}

func TestFormatPreservesPermissionsAndSymlink(t *testing.T) {
	path := writeDslFile(t, "packet A{u8 x,}")
	require.NoError(t, os.Chmod(path, 0600))
	before, err := os.Stat(path)
	require.NoError(t, err)
	link := filepath.Join(filepath.Dir(path), "link.dsl")
	if err := os.Symlink(filepath.Base(path), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	require.NoError(t, runFormat(t, "-f", link))
	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink)
	info, err = os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, before.Mode().Perm(), info.Mode().Perm())
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "packet A {\n    u8 x,\n}", string(got))
}
