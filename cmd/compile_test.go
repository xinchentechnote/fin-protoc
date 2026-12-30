package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const compileTestDSL = `options {
	GoPackage = "messages";
	GoModule = "github.com/example/messages";
}
packet Logon {
	u32 ClientId,
}
root packet RootPacket {
	u16 MsgType,
	match MsgType as Body {
		1: Logon,
	},
}`

func writeDslFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.dsl")
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
	return path
}

func TestCompileGeneratesGoCode(t *testing.T) {
	outDir := t.TempDir()
	err := Compile(writeDslFile(t, compileTestDSL), map[string]string{"go": outDir})
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(outDir, "root_packet.go"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "type RootPacket struct")

	_, err = os.Stat(filepath.Join(outDir, "root_packet_test.go"))
	assert.NoError(t, err)
}

func TestCompileNoOutputsIsNoop(t *testing.T) {
	err := Compile(writeDslFile(t, compileTestDSL), map[string]string{})
	assert.NoError(t, err)
}

func TestCompileFileNotFound(t *testing.T) {
	err := Compile(filepath.Join(t.TempDir(), "missing.dsl"), map[string]string{})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse file")
}

func TestCompileSyntaxError(t *testing.T) {
	err := Compile(writeDslFile(t, "packet A { u16 "), map[string]string{})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse file")
}

func TestCompileSemanticError(t *testing.T) {
	dsl := `packet Dup {}
packet Dup {}`
	err := Compile(writeDslFile(t, dsl), map[string]string{})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "found 1 syntax errors")
}

func TestCompileRejectsInvalidFieldsBeforeGeneration(t *testing.T) {
	for _, tc := range []struct{ name, input, diagnostic string }{
		{"padding", "packet A {\n  @leftPad() u8 X, }", ":2:2: @leftPad requires a fixed-length string"},
		{"length target", "root packet A { @lengthOf(Missing) u16 Len, u8 X, }", "Unknown @lengthOf target Missing"},
		{"length last", "root packet A { u16 Len @lengthOf(Missing), }", "Unknown @lengthOf target Missing"},
		{"length self", "root packet A { @lengthOf(Len) u16 Len, }", "must refer to a following field"},
		{"length type", "packet B {} root packet A { f32 Len @lengthOf(B), B, }", "requires an integer length field"},
		{"length object", "packet B {} root packet A { @lengthOf(B) B Len, B, }", "requires a scalar numeric field"},
		{"match key", "packet B {} packet A { match Key as Body { 1:B }, }", "Unknown match key field Key"},
		{"match branch", "packet A { u8 Key, match Key as Body { 1:Missing }, }", "Unknown match packet Missing"},
		{"duplicate field", "packet A { u8 X, u16 X, }", "Duplicate field X"},
		{"nested duplicate", "packet A { Inner { u8 X, u16 X, }, }", "Duplicate field X in packet Inner"},
		{"nested reference", "packet A { Inner { Missing X, }, }", "Unknown packet type Missing"},
		{"duplicate key", "packet B {} packet A { u8 Key, match Key as Body { 1:B, 1:B }, }", "Duplicate match key: 1"},
		{"overlapping lists", "packet B {} packet A { u8 Key, match Key as Body { [1,2]:B,\n  [3,2]:B }, }", ":2:5: Duplicate match key: 2"},
		{"unknown alias", "MetaData M { Missing Code, } packet A { Code X, }", "Unknown metadata type Missing"},
		{"tag overflow", "packet A { @tag(99999999999999999999999) u8 X, }", "Tag value out of range"},
		{"width overflow", "packet A { char[99999999999999999999999] X, }", "Fixed string length out of range"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out")
			err := Compile(writeDslFile(t, tc.input), map[string]string{"go": out})
			require.ErrorContains(t, err, tc.diagnostic)
			assert.NoDirExists(t, out)
		})
	}
}

func TestCompileWriteFailureReportsTarget(t *testing.T) {
	input := writeDslFile(t, compileTestDSL)
	// A regular file cannot be used as an output directory on any platform.
	blocked := filepath.Join(t.TempDir(), "existing")
	require.NoError(t, os.WriteFile(blocked, []byte("keep"), 0600))
	later := filepath.Join(t.TempDir(), "later")
	err := Compile(input, map[string]string{"go": blocked, "python": later})
	require.ErrorContains(t, err, "write error for Go")
	content, readErr := os.ReadFile(blocked)
	require.NoError(t, readErr)
	require.Equal(t, "keep", string(content))
	require.NoDirExists(t, later)
}

func TestCompileTargetBindings(t *testing.T) {
	// Pin the public names independently of the registry, including -c vs -C.
	targets := []struct{ key, long, short, file string }{
		{"lua", "--lua_output", "-l", "grammar_full.lua"},
		{"rust", "--rs_output", "-r", "grammar_full.rs"},
		{"go", "--go_output", "-g", "grammar_full.go"},
		{"java", "--java_output", "-j", "main/java/com/grammar/full/messages/GrammarFull.java"},
		{"python", "--py_output", "-p", "grammar_full.py"},
		{"cpp", "--cpp_output", "-c", "include/grammar_full.hpp"},
		{"zig", "--zig_output", "-z", "grammar_full.zig"},
		{"c", "--c_output", "-C", "grammar_full.h"},
	}
	require.Len(t, compileTargets, len(targets))
	input := filepath.Join("..", "internal", "parser", "testdata", "grammar_full.dsl")
	for _, mode := range []string{"key", "long", "short"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			args := []string{"-f", input}
			outputs := make(map[string]string)
			for _, target := range targets {
				outputs[target.key] = filepath.Join(dir, target.key)
				flag := target.long
				if mode == "short" {
					flag = target.short
				}
				args = append(args, flag, outputs[target.key])
			}
			if mode == "key" {
				require.NoError(t, Compile(input, outputs))
			} else {
				cmd := newCompileCommand()
				cmd.SetArgs(args)
				require.NoError(t, cmd.Execute())
			}
			for _, target := range targets {
				require.FileExists(t, filepath.Join(outputs[target.key], target.file))
			}
		})
	}
}

func TestCompileCommandsHaveIndependentFlags(t *testing.T) {
	first := newCompileCommand()
	output := filepath.Join(t.TempDir(), "go")
	require.NoError(t, first.ParseFlags([]string{"-f", writeDslFile(t, compileTestDSL), "-g", output}))

	// A validation-only command must neither inherit nor reset the first output.
	second := newCompileCommand()
	second.SetArgs([]string{"--file", writeDslFile(t, "root packet Second {}")})
	require.NoError(t, second.Execute())
	require.NoDirExists(t, output)

	first.SetArgs([]string{})
	require.NoError(t, first.Execute())
	require.FileExists(t, filepath.Join(output, "root_packet.go"))
	require.NoFileExists(t, filepath.Join(output, "second.go"))
}
