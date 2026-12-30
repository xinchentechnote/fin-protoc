package parser

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/model"
)

func TestSharedPacketReferences(t *testing.T) {
	m := parseDSL(t, "root packet Root { Left L, Right R, repeat Leaf Many, }"+
		"packet Left { Inner { Leaf X, }, } packet Right { Inner { Leaf Y, }, }"+
		"packet Leaf { u8 Value, }")
	leaf := m.PacketsMap["Leaf"]
	for _, name := range []string{"Left", "Right"} {
		inner := m.PacketsMap[name].FieldMap["Inner"].Attr.(*model.ObjectFieldAttribute).RefPacket
		require.Same(t, leaf, inner.Fields[0].Attr.(*model.ObjectFieldAttribute).RefPacket)
	}
	require.Same(t, leaf, m.RootPacket.FieldMap["Many"].Attr.(*model.ObjectFieldAttribute).RefPacket)
}

func TestMatchKeyBoundaries(t *testing.T) {
	longKey := strconv.Quote(strings.Repeat("x", 255))
	for _, tc := range []struct{ field, literal, want string }{
		{"KindAlias", "010", "10"},
		{"uint8", "255", "255"},
		{"char", "000", "0"},
		{"i8", "127", "127"},
		{"u64", "18446744073709551615", "18446744073709551615"},
		{"char[3]", "\"沪\"", "\"沪\""},
		{"string", "\"010\"", "\"010\""},
		{"char[]", longKey, longKey},
	} {
		t.Run(tc.field, func(t *testing.T) {
			m := parseDSL(t, "options { StringPrefixLenType = u8; } MetaData M { u8 Kind, Kind KindAlias, }"+
				"root packet Msg { "+tc.field+" Key, match Key as Body { "+tc.literal+": Child }, } packet Child {}")
			match := m.RootPacket.FieldMap["Body"].Attr.(*model.MatchFieldAttribute)
			require.Same(t, m.RootPacket.FieldMap["Key"], match.MatchKeyField)
			require.Equal(t, tc.want, match.MatchPairs[0].Key)
			require.Equal(t, match.MatchPairs, m.RootPacket.MatchFields["Key"])
		})
	}
}

func TestComputedFieldTypeAndExplicitPadding(t *testing.T) {
	m := parseDSL(t, "MetaData M { u8 Len, uint32 Sum, } root packet Msg {"+
		"u16 Len @lengthOf(Name), @tag(0) @rightPad('0') zchar[6] Name,"+
		"Sum @calculatedFrom(\"CRC32\"), @calculatedFrom(\"Custom\") i64 CustomSum, }")
	fields := m.RootPacket.FieldMap
	require.Equal(t, "u16", fields["Len"].GetType())
	require.Equal(t, "u32", fields["Sum"].GetType())
	require.Equal(t, "i64", fields["CustomSum"].GetType())
	require.Equal(t, &model.Padding{PadChar: "'0'"}, fields["Name"].Attr.(*model.FixedStringFieldAttribute).Padding)
}

func TestWideMatchLiterals(t *testing.T) {
	for _, tc := range []struct{ typ, key, java, c string }{
		{"u32", "4294967295", "0xFFFFFFFFL", "4294967295"},
		{"i64", "9223372036854775807", "0x7FFFFFFFFFFFFFFFL", "9223372036854775807"},
		{"u64", "18446744073709551615", "0xFFFFFFFFFFFFFFFFL", "18446744073709551615ULL"},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			m := parseDSL(t, "packet Accepted { u8 Code, } root packet Limits { "+tc.typ+" Key, match Key as Body { "+tc.key+":Accepted }, }")
			pkt := m.RootPacket
			java := NewJavaGenerator(m)
			require.Contains(t, java.GenerateJavaClassFileForPacket(pkt, false), tc.java+", Accepted::new")
			require.Contains(t, java.GenerateJavaTestClassFileForPacket(pkt), tc.java+");")
			cpp := NewCppGenerator(m)
			require.Contains(t, cpp.generateHppFile(m), tc.c+", Accepted);")
			require.Contains(t, cpp.generateTestFile(m), "original.key = "+tc.c+";")
			c := NewCGenerator(m)
			require.Contains(t, c.generateDecode(pkt), "case "+tc.c+":")
			require.Contains(t, c.generateTests(), "msg.key = "+tc.c+";")
		})
	}
}

func TestLengthOfStringWithBytePrefix(t *testing.T) {
	m := parseDSL(t, "root packet TextBlock { u8 Length @lengthOf(Payload), char[4] Payload, }")
	packet := m.RootPacket
	goCode, err := NewGoGenerator(m).Generate(m)
	require.NoError(t, err)
	code := string(goCode["text_block.go"])
	require.Contains(t, code, "codec.WriteFixedString(buf, p.Payload, 4)")
	require.Contains(t, code, "buf.Bytes()[payloadPos] = byte(p.Length)")
	require.NotContains(t, code, "encoding/binary")
	require.NotContains(t, code, "p.Payload.Encode(")

	java := NewJavaGenerator(m).GenerateEncode(packet)
	require.Contains(t, java, "writeFixedString(byteBuf, this.payload, 4)")
	require.Contains(t, java, "byteBuf.setByte(lengthPos, this.length)")
	python := NewPythonGenerator(m).generateEncodeMethod(packet)
	require.Contains(t, python, "write_fixed_string(buffer, self.payload, 4")
	require.Contains(t, python, "buffer.write_u8_at(length_pos, self.length)")
	cpp := NewCppGenerator(m).generateEncode(packet)
	require.Contains(t, cpp, "codec::write_fixed_string(buf, payload, 4)")
	require.Contains(t, cpp, "buf.write_u8_at(lengthPos, payloadLen_)")
}
