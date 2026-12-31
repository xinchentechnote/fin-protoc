package indent

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLine(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "single line",
			input:    "test",
			expected: "    test\n",
		},
		{
			name:     "multi line",
			input:    "line1\nline2",
			expected: "    line1\n    line2\n",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "    \n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Line(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestBlock(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "single line",
			input:    "test",
			expected: "    test",
		},
		{
			name:     "multi line",
			input:    "line1\nline2",
			expected: "    line1\n    line2",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "    ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Block(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestSpaces(t *testing.T) {
	tests := []struct {
		name     string
		spaces   int
		input    string
		expected string
	}{
		{
			name:     "2 spaces single line",
			spaces:   2,
			input:    "test",
			expected: "  test",
		},
		{
			name:     "3 spaces multi line",
			spaces:   3,
			input:    "line1\nline2",
			expected: "   line1\n   line2",
		},
		{
			name:     "0 spaces",
			spaces:   0,
			input:    "test",
			expected: "test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Spaces(tt.input, tt.spaces)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestPreserveLineEndingsAndEmptyLines(t *testing.T) {
	const input = "\n报文\r\n\nend\n"
	const block = "    \n    报文\r\n    \n    end\n    "
	assert.Equal(t, block, Block(input))
	assert.Equal(t, block+"\n", Line(input))
	assert.Equal(t, "  \n  报文\r\n  \n  end\n  ", Spaces(input, 2))
	assert.Equal(t, input, Spaces(input, 0))
}

func TestWriteLineAppendsAtDepth(t *testing.T) {
	for _, input := range []string{"", "x", "\n", "报文\r\n\nend\n"} {
		var b strings.Builder
		b.WriteString("before\n")
		WriteLine(&b, 0, input)
		WriteLine(&b, 1, input)
		WriteLine(&b, 2, input)
		WriteLine(&b, 3, input)
		want := "before\n" + input + "\n" + Line(input) + Line(Block(input)) + Line(Block(Block(input)))
		assert.Equal(t, want, b.String())
	}
}
