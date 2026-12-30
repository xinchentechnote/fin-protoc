package parser

import (
	"log"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/model"
)

func TestReadFileToString(t *testing.T) {
	// Create a temporary file for testing
	tempFile, err := os.CreateTemp("", "test_file")
	require.NoError(t, err)
	defer func(name string) {
		err := os.Remove(name)
		if err != nil {
			log.Fatal(err)
		}
	}(tempFile.Name())

	content := "test content"
	_, err = tempFile.WriteString(content)
	require.NoError(t, err)
	err = tempFile.Close()
	if err != nil {
		log.Fatal(err)
		return
	}

	tests := []struct {
		name        string
		filename    string
		expected    string
		expectError bool
	}{
		{
			name:        "existing file",
			filename:    tempFile.Name(),
			expected:    content,
			expectError: false,
		},
		{
			name:        "non-existent file",
			filename:    "nonexistent.txt",
			expected:    "",
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := ReadFileToString(tt.filename)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestNewPacketDslParserByFile(t *testing.T) {
	// Create a temporary file with valid DSL content
	tempFile, err := os.CreateTemp("", "test_dsl")
	require.NoError(t, err)
	defer func(name string) {
		err := os.Remove(name)
		if err != nil {
			log.Fatal(err)
		}
	}(tempFile.Name())

	content := "packet TestPacket { u32 field1; }"
	_, err = tempFile.WriteString(content)
	require.NoError(t, err)
	err = tempFile.Close()
	if err != nil {
		log.Fatal(err)
		return
	}

	tests := []struct {
		name        string
		filename    string
		expectError bool
	}{
		{
			name:        "valid DSL file",
			filename:    tempFile.Name(),
			expectError: false,
		},
		{
			name:        "non-existent file",
			filename:    "nonexistent.dsl",
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parser, _, err := NewPacketDslParserByFile(tt.filename)
			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, parser)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, parser)
			}
		})
	}
}

func TestNewPacketDslParserByContent(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		expectError bool
	}{
		{
			name:        "valid DSL content",
			content:     "packet TestPacket { u32 field1; }",
			expectError: false,
		},
		{
			name:        "empty content",
			content:     "",
			expectError: false, // ANTLR can parse empty content
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parser, _, err := NewPacketDslParserByContent(tt.content)
			if tt.expectError {
				assert.Error(t, err)
				assert.Nil(t, parser)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, parser)
			}
		})
	}
}

func TestParseCharArrayType(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected int
		ok       bool
	}{
		{
			name:     "valid char array",
			input:    "char[10]",
			expected: 10,
			ok:       true,
		},
		{
			name:     "invalid format",
			input:    "char10]",
			expected: 0,
			ok:       false,
		},
		{
			name:     "not a char array",
			input:    "string",
			expected: 0,
			ok:       false,
		},
		{
			name:     "empty brackets",
			input:    "char[]",
			expected: 0,
			ok:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			size, ok := model.ParseCharArrayType(tt.input)
			assert.Equal(t, tt.ok, ok)
			if ok {
				assert.Equal(t, tt.expected, size)
			}
		})
	}
}

func TestRenderToString(t *testing.T) {
	tests := []struct {
		name        string
		tmpl        string
		lang        string
		data        interface{}
		expected    string
		expectError bool
	}{
		{
			name:        "simple template",
			tmpl:        "Hello, {{.Name}}!",
			lang:        "test",
			data:        struct{ Name string }{Name: "World"},
			expected:    "Hello, World!",
			expectError: false,
		},
		{
			name:        "invalid template",
			tmpl:        "Hello, {{.InvalidField}}!",
			lang:        "test",
			data:        struct{ Name string }{Name: "World"},
			expected:    "",
			expectError: true,
		},
		{
			name:        "empty template",
			tmpl:        "",
			lang:        "test",
			data:        struct{}{},
			expected:    "",
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := RenderToString(tt.tmpl, tt.lang, tt.data)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}
