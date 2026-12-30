package parser

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gen "github.com/xinchentechnote/fin-protoc/internal/grammar"
)

func TestFormatPacketDsl(t *testing.T) {
	dsl, _ := ReadFileToString("testdata/sample_binary.dsl")
	expectedDsl, _ := ReadFileToString("testdata/sample_binary_formatted.dsl")
	formattedDsl, err := FormatPacketDsl(dsl)
	require.NoError(t, err)
	assert.Equal(t, strings.TrimSpace(strings.ReplaceAll(expectedDsl, "\r\n", "\n")), strings.TrimSpace(formattedDsl))
}

func TestFormatPacketDsl1(t *testing.T) {
	formattedDsl, err := FormatPacketDsl("root  packet    MyPacket  {  int64  name   `description` , }")
	assert.NoError(t, err)
	assert.Equal(t, formattedDsl, "root packet MyPacket {\n    int64 name `description`,\n}")
}

func TestVisitMetaDataDefinition(t *testing.T) {
	input := `
MetaData SampleMeta {
    string   key  ` + "`" + `a description` + "`" + ` ,
    int32   value  ` + "`" + `another desc` + "`" + `
}
`
	p, stream, err := NewPacketDslParserByContent(input)
	assert.NoError(t, err)
	formatter := NewPacketDslFormattor(stream)
	got := formatter.VisitMetaDataDefinition(p.MetaDataDefinition().(*gen.MetaDataDefinitionContext)).(string)

	expected := `MetaData SampleMeta {
    string key ` + "`" + `a description` + "`" + `,
    int32 value ` + "`" + `another desc` + "`" + `,
}`

	assert.Equal(t, got, expected)
}

func TestVisitMatchField(t *testing.T) {
	input := `
match    bodyType   as  body  {
     "A" : ValA,
     10 : Val10
}
`
	p, stream, err := NewPacketDslParserByContent(input)
	assert.NoError(t, err)
	formatter := NewPacketDslFormattor(stream)
	got := formatter.VisitMatchFieldDeclaration(p.MatchFieldDeclaration().(*gen.MatchFieldDeclarationContext)).(string)

	expected := `match bodyType as body {
    "A" : ValA,
    10 : Val10,
}`

	got = strings.TrimSpace(got)
	expected = strings.TrimSpace(expected)
	assert.Equal(t, got, expected)
}

func TestFormatStringList(t *testing.T) {
	values := []string{"1", "2", "3", "4", "5", "6", "7"}
	got := formatStringList(values, 3)

	expected := `[
    1, 2, 3,
    4, 5, 6,
    7
]`

	assert.Equal(t, got, expected)
}

func TestFormatPreservesSourceTokens(t *testing.T) {
	full, err := ReadFileToString(grammarFullDSL)
	require.NoError(t, err)
	for name, input := range map[string]string{
		"full grammar":            full,
		"empty":                   "",
		"comments only":           "// first\n// second",
		"comments and attributes": "// head\nMetaData M { // type\n char[4] Code, // code\n Code Alias,\n// last\n}\npacket A { // start\n @leftPad() // pad\n Alias X `label`, // x\n // close\n} // end\n// footer",
		"multiline description":   "packet A { Inner { u8 X `第一行\n  second\nthird`, }, }",
		"mixed list":              `packet A { match X as Body { ["a", 2, "b", 3]: B, }, }`,
	} {
		t.Run(name, func(t *testing.T) {
			formatted, err := FormatPacketDsl(input)
			require.NoError(t, err)
			again, err := FormatPacketDsl(formatted)
			require.NoError(t, err)
			assert.Equal(t, formatted, again)
			tokens := func(text string) []string {
				_, stream, err := NewPacketDslParserByContent(text)
				require.NoError(t, err)
				stream.Fill()
				var result []string
				for _, token := range stream.GetAllTokens() {
					result = append(result, token.GetText())
				}
				return result
			}
			assert.Equal(t, tokens(input), tokens(formatted))
		})
	}
}

func TestFormatOptionalMatchComma(t *testing.T) {
	got, err := FormatPacketDsl("packet A {match X as Body { 1:B 2:C },}")
	require.NoError(t, err)
	assert.Contains(t, got, "1 : B,")
	assert.Contains(t, got, "2 : C,")
}

func TestFormatRefusesToLoseInlineComment(t *testing.T) {
	input := "packet A { u8 // keep this\n X, }"
	got, err := FormatPacketDsl(input)
	require.ErrorContains(t, err, "line 1:")
	assert.Equal(t, input, got)
}
