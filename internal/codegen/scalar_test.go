package codegen_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/cgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/cppgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/gogen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/javagen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/luagen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/pygen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/rustgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/ziggen"
	"github.com/xinchentechnote/fin-protoc/internal/testutil"
)

func TestScalarTargetMappings(t *testing.T) {
	for _, tc := range []struct {
		name, goType, javaType, cType, luaField string
		size                                    int
	}{
		{"char", "uint8", "byte", "uint8_t", "char", 1},
		{"u8", "uint8", "byte", "uint8_t", "uint32", 1},
		{"u16", "uint16", "short", "uint16_t", "uint32", 2},
		{"u32", "uint32", "int", "uint32_t", "uint32", 4},
		{"u64", "uint64", "long", "uint64_t", "uint64", 8},
		{"i8", "int8", "byte", "int8_t", "int", 1},
		{"i16", "int16", "short", "int16_t", "int", 2},
		{"i32", "int32", "int", "int32_t", "int", 4},
		{"i64", "int64", "long", "int64_t", "int64", 8},
		{"f32", "float32", "float", "float", "float", 4},
		{"f64", "float64", "double", "double", "double", 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := testutil.ParseDSL(t, "options { JavaPackage = \"demo\"; GoPackage = \"demo\"; } root packet Frame { "+tc.name+" Value, }")
			wire := tc.name
			if wire == "char" {
				wire = "u8"
			}
			require.Contains(t, generated(t, gogen.New(m), "frame.go"), "Value "+tc.goType+" ")
			require.Contains(t, generated(t, javagen.New(m), "main/java/demo/Frame.java"), "private "+tc.javaType+" value;")
			require.Contains(t, generated(t, cgen.New(m), "frame.h"), " "+tc.cType+" value;")
			require.Contains(t, generated(t, cgen.New(m), "frame.c"), "fc_buffer_put_"+wire+"(buf, self->value)")
			cpp := generated(t, cppgen.New(m), "include/frame.hpp")
			require.Contains(t, cpp, " "+tc.cType+" value;")
			require.Contains(t, cpp, "buf.write_"+wire+"(value);")
			require.Contains(t, generated(t, pygen.New(m), "frame.py"), "buffer.write_"+wire+"(self.value)")
			zig := generated(t, ziggen.New(m), "frame.zig")
			require.Contains(t, zig, "try buf.put("+wire+", self.value);")
			require.Contains(t, zig, "const value = try r.get("+wire+");")
			lua := generated(t, luagen.New(m), "frame.lua")
			require.Contains(t, lua, "ProtoField."+tc.luaField+"(")
			require.Contains(t, lua, fmt.Sprintf("buf(offset, %d)", tc.size))
			for _, little := range []bool{false, true} {
				m.Config.LittleEndian = little
				method := tc.name
				if little && tc.size > 1 {
					method += "_le"
				}
				rust := generated(t, rustgen.New(m), "frame.rs")
				require.Contains(t, rust, "let value = reader.get_"+method+"()?;")
				write, read := "buf.put_"+method+"(self.value);", "buf.get_"+method+"()"
				if tc.name == "char" {
					write, read = "put_char(buf, self.value);", "get_char(buf)?"
				}
				require.Contains(t, rust, write)
				require.Contains(t, rust, "let value = "+read+";")
				require.Contains(t, rust, "out.value = "+read+";")
			}
		})
	}
}

func TestScalarWidthInLittleEndianFields(t *testing.T) {
	m := testutil.ParseDSL(t, "options { LittleEndian = true; ArrayPrefixLenType = u8; StringPrefixLenType = u32; }"+
		"root packet Frame { int64 Length @lengthOf(Payload), char[4] Payload, repeat float64 Prices, repeat char Codes, string Note, }")
	files, err := gogen.New(m).Generate()
	require.NoError(t, err)
	code := string(files["frame.go"])
	require.Contains(t, code, "binary.LittleEndian.PutUint64(buf.Bytes()[payloadPos:payloadPos + 8], uint64(p.Length))")
	require.Contains(t, code, "codec.ReadBasicTypeLE[uint8](buf)")
	require.Contains(t, code, "uint64(buf.Len() / 8)")
	require.Contains(t, code, "codec.ReadBasicTypeLE[float64](buf)")
	require.Contains(t, code, "codec.WriteBasicTypeLE(buf, uint8(len(p.Prices)))")
	require.Contains(t, code, "codec.ReadBasicTypeListLE[uint8,uint8](buf)")
	require.Contains(t, code, "codec.WriteBasicTypeListLE[uint8](buf, p.Codes)")
	lua := generated(t, luagen.New(m), "frame.lua")
	require.Contains(t, lua, "buf(offset, 1):le_uint()")
	require.Contains(t, lua, "buf(offset, 4):le_uint()")
}
