package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCompileRejectsPacketCycles(t *testing.T) {
	for _, tc := range []struct{ name, input, cycle string }{
		{"self", "packet A { A child, }", "A -> A"},
		{"mutual", "packet A { B b, } packet B { A a, }", "A -> B -> A"},
		{"nested", "packet A { Inner { B b, }, } packet B { A a, }", "A -> Inner -> B -> A"},
		{"repeat", "packet A { repeat A children, }", "A -> A"},
		{"match list", "packet A { B b, } packet B { u8 K, match K as Body {\n  [1,2]:A, }, }", "A -> B -> A"},
		{"non-root cycle", "packet Wrapper { A a, } packet A { B b, } packet B { A a, }", "A -> B -> A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Check the model before invoking any recursive test-data generators.
			err := Compile(writeDslFile(t, tc.input), nil)
			require.ErrorContains(t, err, "Cyclic packet reference: "+tc.cycle)
			require.Equal(t, 1, strings.Count(err.Error(), "Cyclic packet reference"))
			if tc.name == "match list" {
				require.ErrorContains(t, err, ":2:3:")
			}
		})
	}
}

func TestCompileValidatesMatchKeys(t *testing.T) {
	for _, tc := range []struct{ name, field, keys, message string }{
		{"wrong kind", "u8", `"1"`, "requires a numeric key"},
		{"string key", "string", "1", "requires a quoted string"},
		{"mixed list", "char[4]", `["A",2]`, "requires a quoted string"},
		{"unsigned range", "uint8", "256", "out of range for u8"},
		{"signed range", "int16", "32768", "out of range for i16"},
		{"u64 overflow", "u64", "18446744073709551616", "out of range for u64"},
		{"char overflow", "char", "256", "out of range for char"},
		{"UTF-8 width", "zchar[2]", `"沪"`, "3 bytes"},
		{"equivalent decimal", "u8", "[10,010]", "Duplicate match key: 10"},
		{"equivalent string", "string", `["A","\u0041"]`, `Duplicate match key: "A"`},
		{"list field", "repeat u16", "1", "Invalid match key field"},
		{"float field", "f32", "1", "Invalid match key field"},
		{"object field", "B", "1", "Invalid match key field"},
		{"invalid escape", "string", "\"\\q\"", "invalid string match key"},
		{"dynamic width", "string", "\"" + strings.Repeat("a", 256) + "\"", "allows at most 255"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := "options { StringPrefixLenType = u8; } packet B {} packet A { " + tc.field + " K, match K as Body { " + tc.keys + ":B }, }"
			assertNoGeneration(t, input, tc.message)
		})
	}
}

func TestCompileValidatesAttributes(t *testing.T) {
	for _, tc := range []struct{ name, fields, message string }{
		{"conflicting padding", "@leftPad() @rightPad('0') char[3] X,", "Duplicate padding"},
		{"repeated tag", "@tag(0) @tag(1) u8 X,", "Duplicate @tag"},
		{"conflicting prefix", `@lengthOf(B) @calculatedFrom("CRC32") u32 Len, B,`, "Conflicting computed field attributes"},
		{"prefix and suffix", `@calculatedFrom("CRC32") u32 Len @lengthOf(B), B,`, "Conflicting computed field attributes"},
		{"duplicate checksum", "@calculatedFrom(\"CRC32\") u32 Sum @calculatedFrom(\"CRC32\"),", "Duplicate @calculatedFrom"},
		{"duplicate length", "@lengthOf(B) u16 Len @lengthOf(B), B,", "Duplicate @lengthOf"},
		{"suffix checksum", `string Sum @calculatedFrom("CRC32"),`, "requires an integer"},
		{"prefix checksum", `@calculatedFrom("CRC32") f32 Sum,`, "requires an integer"},
		{"checksum type", `u16 Sum @calculatedFrom("CRC32"),`, "CRC32 requires u32"},
		{"unknown checksum type", `Sum @calculatedFrom("Custom"),`, "requires an integer"},
		{"duplicate discriminator", "u8 K, match K as X { 1:B }, match K as Y { 2:B },", "Duplicate match for field K"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertNoGeneration(t, "packet B {} root packet A { "+tc.fields+" }", tc.message)
		})
	}
}

func assertNoGeneration(t *testing.T, input, message string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out")
	err := Compile(writeDslFile(t, input), map[string]string{"go": out, "rust": out})
	require.ErrorContains(t, err, message)
	require.NoDirExists(t, out)
}

func TestCompileChecksRootBeforeWriting(t *testing.T) {
	input := writeDslFile(t, "options { GoPackage = \"messages\"; } packet Foo { u8 Id, }")
	for _, lang := range []string{"cpp", "python", "lua"} {
		t.Run(lang, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out")
			err := Compile(input, map[string]string{"go": out, lang: out})
			require.ErrorContains(t, err, "requires a root packet")
			require.NoDirExists(t, out)
		})
	}
	out := t.TempDir()
	require.NoError(t, Compile(input, map[string]string{"go": out}))
	require.FileExists(t, filepath.Join(out, "foo.go"))
}

func TestCompileRejectsConflictingSingleFileTypes(t *testing.T) {
	input := writeDslFile(t, `options { JavaPackage = "com.test.messages"; }
packet Left { Entry { u8 Id, }, }
packet Right { Entry { u32 Price, }, }
root packet Both { Left L, Right R, }`)
	// Each Java type scopes its own inner class. C++ and Python emit both
	// Entry types at file scope, which would hide or redefine one of them.
	out := filepath.Join(t.TempDir(), "out")
	for _, target := range []string{"cpp", "python"} {
		t.Run(target, func(t *testing.T) {
			err := Compile(input, map[string]string{"java": out, target: out})
			require.ErrorContains(t, err, "conflicting packet name Entry")
			require.ErrorContains(t, err, "2:14")
			require.ErrorContains(t, err, "3:15")
			require.NoDirExists(t, out)
		})
	}
	require.NoError(t, Compile(input, map[string]string{"java": out}))
	require.FileExists(t, filepath.Join(out, "main/java/com/test/messages/Both.java"))
}
