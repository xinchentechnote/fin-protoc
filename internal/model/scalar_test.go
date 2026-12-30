package model

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScalarProperties(t *testing.T) {
	for _, tc := range []struct {
		name, alias string
		bytes       int
		kind        ScalarKind
		limit       uint64
	}{
		{"i8", "int8", 1, ScalarSigned, math.MaxInt8},
		{"i16", "int16", 2, ScalarSigned, math.MaxInt16},
		{"i32", "int32", 4, ScalarSigned, math.MaxInt32},
		{"i64", "int64", 8, ScalarSigned, math.MaxInt64},
		{"u8", "uint8", 1, ScalarUnsigned, math.MaxUint8},
		{"u16", "uint16", 2, ScalarUnsigned, math.MaxUint16},
		{"u32", "uint32", 4, ScalarUnsigned, math.MaxUint32},
		{"u64", "uint64", 8, ScalarUnsigned, math.MaxUint64},
		{"f32", "float32", 4, ScalarFloat, 0},
		{"f64", "float64", 8, ScalarFloat, 0},
		{"char", "char", 1, ScalarChar, math.MaxUint8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, spelling := range []string{tc.name, tc.alias, strings.ToUpper(tc.alias)} {
				s := ScalarOf(spelling)
				require.Equal(t, Scalar{tc.name, tc.bytes, tc.kind}, s)
				require.Equal(t, tc.name, getBasicType(spelling))
				require.Equal(t, tc.kind == ScalarSigned || tc.kind == ScalarUnsigned, s.IsInteger())
				limit, ok := s.matchLimit()
				require.Equal(t, tc.kind != ScalarFloat, ok)
				require.Equal(t, tc.limit, limit)
			}
		})
	}
}

func TestNonScalarTypes(t *testing.T) {
	for name, canonical := range map[string]string{
		"string": "string", "CHAR[]": "string", "char[8]": "char[8]",
		"TradeInfo": "TradeInfo", "u24": "u24", "": "",
	} {
		s := ScalarOf(name)
		require.Zero(t, s)
		require.False(t, s.IsInteger())
		_, ok := s.matchLimit()
		require.False(t, ok)
		require.Equal(t, canonical, getBasicType(name))
	}
}

func TestComputedFieldsRequireIntegers(t *testing.T) {
	for _, typ := range []string{"uint16", "int32", "char", "float64"} {
		t.Run(typ, func(t *testing.T) {
			m := NewBinaryModel()
			length := &LengthFieldAttribute{LengthType: typ, TargetField: &Field{Name: "Payload"}}
			payload := &Field{Name: "Payload", Attr: &DynamicStringFieldAttribute{}}
			m.AddPacket(&Packet{Name: "Frame", IsRoot: true, Fields: []*Field{
				{Name: "Length", Attr: length},
				payload,
				{Name: "Sum", Attr: &CheckSumFieldAttribute{Type: typ, CheckSumType: "Custom"}},
			}})
			m.ResolveDependencies()
			if typ == "char" || typ == "float64" {
				require.Len(t, m.SyntaxErrors, 2)
				require.Contains(t, m.SyntaxErrors[0].Msg, "integer checksum field")
				require.Contains(t, m.SyntaxErrors[1].Msg, "integer length field")
				require.Nil(t, payload.LenAttr)
				return
			}
			require.Empty(t, m.SyntaxErrors)
			require.Same(t, payload, length.TargetField)
			require.Same(t, length, payload.LenAttr)
		})
	}
}

func TestDynamicMatchLimitUsesPrefixBytes(t *testing.T) {
	for _, prefix := range []string{"u8", "u16"} {
		m := NewBinaryModel()
		m.Options[StringPrefixLenType] = prefix
		m.AddPacket(&Packet{Name: "Body"})
		m.AddPacket(&Packet{Name: "Frame", IsRoot: true, Fields: []*Field{
			{Name: "Key", Attr: &DynamicStringFieldAttribute{}},
			{Name: "Message", Attr: &MatchFieldAttribute{
				MatchKeyField: &Field{Name: "Key"},
				MatchPairs:    []MatchPair{{Key: strconv.Quote(strings.Repeat("x", 256)), Value: "Body"}},
			}},
		}})
		m.ResolveDependencies()
		if prefix == "u8" {
			require.Len(t, m.SyntaxErrors, 1)
			require.Contains(t, m.SyntaxErrors[0].Msg, "allows at most 255")
		} else {
			require.Empty(t, m.SyntaxErrors)
		}
	}
}
