package codegen_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/cgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/cppgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/gogen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/javagen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/pygen"
	"github.com/xinchentechnote/fin-protoc/internal/testutil"
)

func TestWideMatchLiterals(t *testing.T) {
	for _, tc := range []struct{ typ, key, java, c string }{
		{"u32", "4294967295", "0xFFFFFFFFL", "4294967295"},
		{"i64", "9223372036854775807", "0x7FFFFFFFFFFFFFFFL", "9223372036854775807"},
		{"u64", "18446744073709551615", "0xFFFFFFFFFFFFFFFFL", "18446744073709551615ULL"},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			m := testutil.ParseDSL(t, "options { JavaPackage = \"demo\"; } packet Accepted { u8 Code, } root packet Limits { "+tc.typ+" Key, match Key as Body { "+tc.key+":Accepted }, }")
			java := javagen.New(m)
			require.Contains(t, generated(t, java, "main/java/demo/Limits.java"), tc.java+", Accepted::new")
			require.Contains(t, generated(t, java, "test/java/demo/LimitsTest.java"), tc.java+");")
			cpp := cppgen.New(m)
			require.Contains(t, generated(t, cpp, "include/limits.hpp"), tc.c+", Accepted);")
			require.Contains(t, generated(t, cpp, "test/limits_test.cpp"), "original.key = "+tc.c+";")
			c := cgen.New(m)
			require.Contains(t, generated(t, c, "limits.c"), "case "+tc.c+":")
			require.Contains(t, generated(t, c, "tests.c"), "msg.key = "+tc.c+";")
		})
	}
}

func TestLengthOfStringWithBytePrefix(t *testing.T) {
	m := testutil.ParseDSL(t, "options { JavaPackage = \"demo\"; } root packet TextBlock { u8 Length @lengthOf(Payload), char[4] Payload, }")
	goCode, err := gogen.New(m).Generate()
	require.NoError(t, err)
	code := string(goCode["text_block.go"])
	require.Contains(t, code, "codec.WriteFixedString(buf, p.Payload, 4)")
	require.Contains(t, code, "buf.Bytes()[payloadPos] = byte(p.Length)")
	require.NotContains(t, code, "encoding/binary")
	require.NotContains(t, code, "p.Payload.Encode(")

	java := generated(t, javagen.New(m), "main/java/demo/TextBlock.java")
	require.Contains(t, java, "writeFixedString(byteBuf, this.payload, 4)")
	require.Contains(t, java, "byteBuf.setByte(lengthPos, this.length)")
	python := generated(t, pygen.New(m), "text_block.py")
	require.Contains(t, python, "write_fixed_string(buffer, self.payload, 4")
	require.Contains(t, python, "buffer.write_u8_at(length_pos, self.length)")
	cpp := generated(t, cppgen.New(m), "include/text_block.hpp")
	require.Contains(t, cpp, "codec::write_fixed_string(buf, payload, 4)")
	require.Contains(t, cpp, "buf.write_u8_at(lengthPos, payloadLen_)")
}
