package parser_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/model"
	"github.com/xinchentechnote/fin-protoc/internal/testutil"
)

func TestSharedPacketReferences(t *testing.T) {
	m := testutil.ParseDSL(t, "root packet Root { Left L, Right R, repeat Leaf Many, }"+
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
			m := testutil.ParseDSL(t, "options { StringPrefixLenType = u8; } MetaData M { u8 Kind, Kind KindAlias, }"+
				"root packet Msg { "+tc.field+" Key, match Key as Body { "+tc.literal+": Child }, } packet Child {}")
			match := m.RootPacket.FieldMap["Body"].Attr.(*model.MatchFieldAttribute)
			require.Same(t, m.RootPacket.FieldMap["Key"], match.MatchKeyField)
			require.Equal(t, tc.want, match.MatchPairs[0].Key)
			require.Equal(t, match.MatchPairs, m.RootPacket.MatchFields["Key"])
		})
	}
}

func TestComputedFieldTypeAndExplicitPadding(t *testing.T) {
	m := testutil.ParseDSL(t, "MetaData M { u8 Len, uint32 Sum, } root packet Msg {"+
		"u16 Len @lengthOf(Name), @tag(0) @rightPad('0') zchar[6] Name,"+
		"Sum @calculatedFrom(\"CRC32\"), @calculatedFrom(\"Custom\") i64 CustomSum, }")
	fields := m.RootPacket.FieldMap
	require.Equal(t, "u16", fields["Len"].GetType())
	require.Equal(t, "u32", fields["Sum"].GetType())
	require.Equal(t, "i64", fields["CustomSum"].GetType())
	require.Equal(t, &model.Padding{PadChar: "'0'"}, fields["Name"].Attr.(*model.FixedStringFieldAttribute).Padding)
}
