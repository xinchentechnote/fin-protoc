package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/parser"
)

// TestGrammarFullGenerators runs every generator over the fixture and fails
// on fallback markers like "-- ... not supported --" that would otherwise
// silently produce uncompilable output.
func TestGrammarFullGenerators(t *testing.T) {
	m, err := parser.ParseFile(filepath.Join("..", "internal", "parser", "testdata", "grammar_full.dsl"))
	require.NoError(t, err)
	require.Empty(t, m.SyntaxErrors)

	// fallback markers emitted by the generators for unsupported constructs;
	// deliberately specific so legitimate error messages like Go's
	// "unknown message type" or Java's "Unsupported MsgType:" don't match
	fallbackMarkers := []string{
		"unknow type", "unknown type", "not supported",
		"unsupported type", "unsupport type", "unsupported numeric",
	}
	for _, target := range compileTargets {
		t.Run(target.name, func(t *testing.T) {
			gen := target.newGenerator(m)
			output, err := gen.Generate()
			require.NoError(t, err)
			require.NotEmpty(t, output)

			// Reuse one generator and model concurrently. Each invocation must
			// emit a complete, byte-identical file set without shared writes.
			for range 3 {
				t.Run("reuse", func(t *testing.T) {
					t.Parallel()
					again, err := gen.Generate()
					require.NoError(t, err)
					require.Len(t, again, len(output))
					for name, code := range output {
						require.True(t, bytes.Equal(code, again[name]), "changed or missing file %s", name)
					}
				})
			}

			for name, code := range output {
				assert.NotEmpty(t, code, "%s: %s is empty", target.name, name)
				lower := strings.ToLower(string(code))
				for _, marker := range fallbackMarkers {
					assert.NotContains(t, lower, marker,
						"%s: %s contains fallback marker %q", target.name, name, marker)
				}
			}
		})
	}
}
