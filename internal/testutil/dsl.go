// Package testutil builds validated DSL fixtures for parser and generator tests.
package testutil

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/model"
	"github.com/xinchentechnote/fin-protoc/internal/parser"
)

// ParseDSL exercises the same parsing and validation path as the CLI.
func ParseDSL(t testing.TB, dsl string) *model.BinaryModel {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.dsl")
	require.NoError(t, os.WriteFile(path, []byte(dsl), 0600))
	m, err := parser.ParseFile(path)
	require.NoError(t, err)
	require.Empty(t, m.SyntaxErrors)
	return m
}

// SmokeDSL exercises the field kinds every generator must handle:
// basic types, fixed/dynamic strings, repeat, match and object references.
const SmokeDSL = `options {
	JavaPackage = "com.example.messages";
	GoPackage = "messages";
	GoModule = "github.com/example/messages";
}
packet Logon {
	char[10] UserName ` + "`user name`" + `,
	string Password ` + "`password`" + `,
	u64 ClientId,
}
root packet SampleBinary {
	u16 MsgType,
	match MsgType as Body {
		1: Logon,
	},
	u32 Count,
	repeat string Extra,
}`
