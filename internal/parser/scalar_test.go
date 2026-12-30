package parser

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/model"
)

func TestScalarTargetMappings(t *testing.T) {
	for _, tc := range []struct {
		name, goType, javaType, cType, luaField, luaReader string
		size                                               int
	}{
		{"char", "uint8", "byte", "uint8_t", "char", "uint", 1},
		{"u8", "uint8", "byte", "uint8_t", "uint32", "uint", 1},
		{"u16", "uint16", "short", "uint16_t", "uint32", "uint", 2},
		{"u32", "uint32", "int", "uint32_t", "uint32", "uint", 4},
		{"u64", "uint64", "long", "uint64_t", "uint64", "uint64", 8},
		{"i8", "int8", "byte", "int8_t", "int", "int", 1},
		{"i16", "int16", "short", "int16_t", "int", "int", 2},
		{"i32", "int32", "int", "int32_t", "int", "int", 4},
		{"i64", "int64", "long", "int64_t", "int64", "int64", 8},
		{"f32", "float32", "float", "float", "float", "float", 4},
		{"f64", "float64", "double", "double", "double", "float", 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &model.BinaryModel{Config: model.NewConfiguration(nil)}
			f := &model.Field{Name: "Value", Attr: &model.BasicFieldAttribute{Type: tc.name}}
			p := &model.Packet{Name: "Frame", Fields: []*model.Field{f}}
			wire := tc.name
			if wire == "char" {
				wire = "u8"
			}
			require.Equal(t, tc.goType, NewGoGenerator(m).getFieldType(f))
			require.Equal(t, tc.javaType, NewJavaGenerator(m).GetFieldType(f))
			require.Equal(t, tc.cType, cBasicTypes[tc.name])
			require.Equal(t, tc.cType, NewCppGenerator(m).getFieldType(f))
			require.Equal(t, wire, cPutType(tc.name))
			require.Equal(t, wire, cppBeName(cppBasicTypeMap[tc.name]))
			require.Equal(t, wire, pyBasicTypeMap[tc.name].BasicType)

			zig := NewZigGenerator(m)
			require.Equal(t, "try buf.put("+wire+", self.value);", zig.EncodeField(p, f))
			require.Equal(t, "const value = try r.get("+wire+");", zig.DecodeField(p.Name, f))
			lua := NewLuaWspGenerator(m)
			require.Contains(t, lua.generateFieldDefinitionFromPacket(p), "ProtoField."+tc.luaField+"(")
			rust := NewRustGenerator(m)
			for _, little := range []bool{false, true} {
				m.Config.LittleEndian = little
				method, reader := tc.name, tc.luaReader
				if little {
					reader = "le_" + reader
					if tc.size > 1 {
						method += "_le"
					}
				}
				require.Equal(t, fmt.Sprintf("local value = buf(offset, %d):%s()", tc.size, reader), lua.decodeFieldForLocal(f))
				require.Equal(t, "let value = reader.get_"+method+"()?;", rust.decodeBorrowedField(p.Name, f))
				write, read := "buf.put_"+method+"(self.value);", "buf.get_"+method+"()"
				if tc.name == "char" {
					write, read = "put_char(buf, self.value);", "get_char(buf)?"
				}
				require.Equal(t, write, rust.EncodeField(p, f))
				require.Equal(t, "let value = "+read+";", rust.DecodeField(p.Name, f))
				require.Equal(t, "out.value = "+read+";", rust.decodeIntoField(p.Name, f))
			}
		})
	}
}

func TestScalarWidthInLittleEndianFields(t *testing.T) {
	m := parseDSL(t, "options { LittleEndian = true; ArrayPrefixLenType = u8; StringPrefixLenType = u32; }"+
		"root packet Frame { int64 Length @lengthOf(Payload), char[4] Payload, repeat float64 Prices, repeat char Codes, }")
	files, err := NewGoGenerator(m).Generate()
	require.NoError(t, err)
	code := string(files["frame.go"])
	require.Contains(t, code, "binary.LittleEndian.PutUint64(buf.Bytes()[payloadPos:payloadPos + 8], uint64(p.Length))")
	require.Contains(t, code, "codec.ReadBasicTypeLE[uint8](buf)")
	require.Contains(t, code, "uint64(buf.Len() / 8)")
	require.Contains(t, code, "codec.ReadBasicTypeLE[float64](buf)")
	require.Contains(t, code, "codec.WriteBasicTypeLE(buf, uint8(len(p.Prices)))")
	require.Contains(t, code, "codec.ReadBasicTypeListLE[uint8,uint8](buf)")
	require.Contains(t, code, "codec.WriteBasicTypeListLE[uint8](buf, p.Codes)")
	c := NewCGenerator(m)
	require.Equal(t, 1, c.arrayPrefixBytes())
	require.Equal(t, 4, c.stringPrefixBytes())
	require.Equal(t, 2, cPrefixBytes("i64"))
	require.Equal(t, 8, cPrefixBytes("u64"))
	lua := NewLuaWspGenerator(m)
	require.Contains(t, lua.decodeListSize("tree", m.RootPacket, m.RootPacket.FieldMap["Prices"]), "buf(offset, 1):le_uint()")
	require.Contains(t, lua.decodeStringLen("tree", m.RootPacket, m.RootPacket.FieldMap["Payload"]), "buf(offset, 4):le_uint()")
}

func TestUnknownScalarsKeepDiagnostics(t *testing.T) {
	// Synthetic models bypass the parser. Unsupported types must not silently
	// generate zero-width accesses or calls to nonexistent codec methods.
	m := &model.BinaryModel{Config: model.NewConfiguration(nil)}
	f := &model.Field{Name: "Value", Attr: &model.BasicFieldAttribute{Type: "unknown"}}
	p := &model.Packet{Name: "Frame"}
	rust := NewRustGenerator(m)
	require.Contains(t, rust.EncodeField(p, f), "unknown type for encode")
	require.Contains(t, rust.DecodeField(p.Name, f), "unknown type for decode")
	require.Contains(t, rust.decodeIntoField(p.Name, f), "unknown type for decode_into")
	require.Contains(t, rust.decodeBorrowedField(p.Name, f), "unknown type for decode_ref")
	zig := NewZigGenerator(m)
	require.Contains(t, zig.EncodeField(p, f), "unknown type for encode")
	require.Contains(t, zig.DecodeField(p.Name, f), "unknown type for decode")
	lua := NewLuaWspGenerator(m)
	require.Contains(t, lua.decodeFieldForLocal(f), "unsupported numeric type")
	require.Contains(t, lua.decodeField("tree", p, f), "unsupported numeric type")
	m.Config.StringLenPrefixLenType = "unknown"
	f.Attr = &model.DynamicStringFieldAttribute{}
	require.Contains(t, rust.decodeBorrowedField(p.Name, f), "unknown string prefix for decode_ref")
	require.Contains(t, lua.decodeFieldForLocal(f), "unsupported numeric type")
}
