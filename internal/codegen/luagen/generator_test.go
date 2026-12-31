package luagen

import (
	"fmt"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/xinchentechnote/fin-protoc/internal/model"
)

func TestNewLuaWspGenerator(t *testing.T) {
	binModel := &model.BinaryModel{
		PacketsMap: make(map[string]*model.Packet), Config: &model.Configuration{
			ListLenPrefixLenType:   "u16",
			StringLenPrefixLenType: "u8",
		},
	}

	generator := New(binModel)

	assert.NotNil(t, generator)
	assert.Equal(t, binModel, generator.Model())
}

func TestGenerateLua(t *testing.T) {
	rootPacket := &model.Packet{
		Name:   "TestProtocol",
		IsRoot: true,
		Fields: []*model.Field{
			{
				Name: "testField",
				Attr: &model.BasicFieldAttribute{Type: "u32"},
			},
		},
	}
	binModel := &model.BinaryModel{
		RootPacket: rootPacket,
		PacketsMap: map[string]*model.Packet{
			"TestProtocol": rootPacket,
		},
		Config: &model.Configuration{
			ListLenPrefixLenType:   "u16",
			StringLenPrefixLenType: "u8",
		},
	}

	generator := New(binModel)
	output, err := generator.Generate()

	assert.NoError(t, err)
	assert.NotEmpty(t, output)
	assert.Contains(t, output, "test_protocol.lua")
	assert.Contains(t, string(output["test_protocol.lua"]), "local test_protocol_proto")
	assert.Contains(t, string(output["test_protocol.lua"]), "function test_protocol_proto.dissector")
}

func TestGenerateSubDissector(t *testing.T) {
	packet := &model.Packet{
		Name: "TestPacket",
		Fields: []*model.Field{
			{
				Name: "testField",
				Attr: &model.BasicFieldAttribute{Type: "u32"},
			},
		},
	}
	binModel := &model.BinaryModel{
		PacketsMap: map[string]*model.Packet{
			"TestPacket": packet,
		},
		Config: &model.Configuration{
			ListLenPrefixLenType:   "u16",
			StringLenPrefixLenType: "u8",
		},
	}

	generator := New(binModel)
	code := generator.generateSubDissector("Parent", packet)

	assert.Contains(t, code, "local function dissect_test_packet")
	assert.Contains(t, code, "local subtree = tree:add(parent_proto")
	assert.Contains(t, code, "subtree:add(fields.test_packet_test_field")
}

func TestGenerateMainDissector(t *testing.T) {
	rootPacket := &model.Packet{
		Name:   "TestProtocol",
		IsRoot: true,
		Fields: []*model.Field{
			{
				Name: "testField",
				Attr: &model.BasicFieldAttribute{Type: "u32"},
			},
		},
	}
	binModel := &model.BinaryModel{
		RootPacket: rootPacket,
		PacketsMap: map[string]*model.Packet{
			"TestProtocol": rootPacket,
		},
		Config: &model.Configuration{
			ListLenPrefixLenType:   "u16",
			StringLenPrefixLenType: "u8",
		},
	}

	generator := New(binModel)
	code := generator.generateMainDissector(rootPacket)

	assert.Contains(t, code, "function test_protocol_proto.dissector")
	assert.Contains(t, code, "pinfo.cols.protocol = \"test_protocol\"")
	assert.Contains(t, code, "tree:add(fields.test_protocol_test_field")
}

func TestDecodeList(t *testing.T) {
	packet := &model.Packet{
		Name: "TestPacket",
	}
	field := &model.Field{
		Name:     "testList",
		Attr:     &model.BasicFieldAttribute{Type: "u32"},
		IsRepeat: true,
	}
	binModel := &model.BinaryModel{
		PacketsMap: map[string]*model.Packet{
			"TestPacket": packet,
		},
		Config: &model.Configuration{
			ListLenPrefixLenType:   "u16",
			StringLenPrefixLenType: "u8",
		},
	}

	generator := New(binModel)
	code := generator.decodeList("tree", packet, field)

	assert.Contains(t, code, "local test_packet_test_list_size = buf(offset, 2):uint()")
	assert.Contains(t, code, "tree:add(\"testList Size: \".. test_packet_test_list_size")
	assert.Contains(t, code, "for i=1,test_packet_test_list_size do")
	assert.Contains(t, code, "tree:add(fields.test_packet_test_list")
}

func TestLuaDecodeField(t *testing.T) {
	binModel := &model.BinaryModel{
		PacketsMap: make(map[string]*model.Packet),
		Config: &model.Configuration{
			ListLenPrefixLenType:   "u16",
			StringLenPrefixLenType: "u8",
		},
	}

	tests := []struct {
		name     string
		packet   model.Packet
		field    *model.Field
		expected string
	}{
		{
			name:   "u32 field",
			packet: model.Packet{Name: "TestPacket"},
			field:  &model.Field{Name: "testField", Attr: &model.BasicFieldAttribute{Type: "u32"}},
			expected: `tree:add(fields.test_packet_test_field, buf(offset, 4))
offset = offset + 4`,
		},
		{
			name:   "string field",
			packet: model.Packet{Name: "TestPacket"},
			field:  &model.Field{Name: "testField", Attr: &model.DynamicStringFieldAttribute{}},
			expected: `local test_packet_test_field_len = buf(offset, 1):uint()
tree:add("testField Len: ".. test_packet_test_field_len, buf(offset, 1))
offset = offset + 1
tree:add(fields.test_packet_test_field, buf(offset, test_packet_test_field_len))
offset = offset + test_packet_test_field_len`,
		},
		{
			name:   "match field",
			packet: model.Packet{Name: "TestPacket"},
			field: &model.Field{
				Name: "testField",
				Attr: &model.MatchFieldAttribute{
					MatchKeyField: &model.Field{
						Name: "msgType",
						Attr: &model.BasicFieldAttribute{Type: "u32"},
					},
					MatchPairs: []model.MatchPair{
						{Key: "1", Value: "Message1"},
					},
				},
			},
			expected: `if msg_type == 1 then -- Message1
    offset = dissect_message_1(buf, pinfo, tree, offset)
    pinfo.cols.info:set("Message1")
end`,
		},
		{
			name:   "char array",
			packet: model.Packet{Name: "TestPacket"},
			field: &model.Field{Name: "testField",
				Attr: &model.FixedStringFieldAttribute{Length: 10,
					Padding: &model.Padding{PadChar: "' '", PadLeft: false},
				}},
			expected: `tree:add(fields.test_packet_test_field, buf(offset, 10))
offset = offset + 10`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			generator := New(binModel)
			result := generator.decodeField("tree", &tt.packet, tt.field)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestDecodeListSize(t *testing.T) {
	packet := &model.Packet{
		Name: "TestPacket",
	}
	field := &model.Field{
		Name:     "testList",
		Attr:     &model.BasicFieldAttribute{Type: "u32"},
		IsRepeat: true,
	}
	binModel := &model.BinaryModel{
		PacketsMap: map[string]*model.Packet{
			"TestPacket": packet,
		},
		Config: &model.Configuration{
			ListLenPrefixLenType:   "u16",
			StringLenPrefixLenType: "u8",
		},
	}

	tests := []struct {
		name     string
		prefix   string
		expected string
	}{
		{
			name:   "u16 prefix",
			prefix: "u16",
			expected: `local test_packet_test_list_size = buf(offset, 2):uint()
tree:add("testList Size: ".. test_packet_test_list_size, buf(offset, 2))
offset = offset + 2`,
		},
		{
			name:   "u32 prefix",
			prefix: "u32",
			expected: `local test_packet_test_list_size = buf(offset, 4):uint()
tree:add("testList Size: ".. test_packet_test_list_size, buf(offset, 4))
offset = offset + 4`,
		},
		{
			name:     "unsupported prefix",
			prefix:   "invalid",
			expected: "-- unsupported numeric type: u32\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			binModel.Config.ListLenPrefixLenType = tt.prefix
			generator := New(binModel)
			result := generator.decodeListSize("tree", packet, field)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestDecodeStringLen(t *testing.T) {
	packet := &model.Packet{
		Name: "TestPacket",
	}
	field := &model.Field{
		Name: "testString",
		Attr: &model.DynamicStringFieldAttribute{},
	}
	binModel := &model.BinaryModel{
		PacketsMap: map[string]*model.Packet{
			"TestPacket": packet,
		}, Config: &model.Configuration{
			ListLenPrefixLenType:   "u16",
			StringLenPrefixLenType: "u8",
		},
	}

	tests := []struct {
		name     string
		prefix   string
		expected string
	}{
		{
			name:   "u8 prefix",
			prefix: "u8",
			expected: `local test_packet_test_string_len = buf(offset, 1):uint()
tree:add("testString Len: ".. test_packet_test_string_len, buf(offset, 1))
offset = offset + 1`,
		},
		{
			name:   "u16 prefix",
			prefix: "u16",
			expected: `local test_packet_test_string_len = buf(offset, 2):uint()
tree:add("testString Len: ".. test_packet_test_string_len, buf(offset, 2))
offset = offset + 2`,
		},
		{
			name:     "unsupported prefix",
			prefix:   "invalid",
			expected: "-- unsupported numeric type: string",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			binModel.Config.StringLenPrefixLenType = tt.prefix
			generator := New(binModel)
			result := generator.decodeStringLen("tree", packet, field)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGenerateFieldDefinition(t *testing.T) {
	packet := &model.Packet{
		Name: "TestPacket",
		Fields: []*model.Field{
			{
				Name: "testField",
				Attr: &model.BasicFieldAttribute{Type: "u32"},
			},
			{
				Name: "testString",
				Attr: &model.DynamicStringFieldAttribute{},
			},
		},
	}
	binModel := model.NewBinaryModel()
	binModel.AddPacket(packet)
	binModel.Config = &model.Configuration{
		ListLenPrefixLenType:   "u16",
		StringLenPrefixLenType: "u8",
	}

	generator := New(binModel)
	code := generator.generateFieldDefinition()

	assert.Contains(t, code, "local fields = {")
	assert.Contains(t, code, "-- Field from TestPacket")
	assert.Contains(t, code, "test_packet_test_field = ProtoField.uint32(\"test_packet.test_field\", \"testField\", base.DEC),")
	assert.Contains(t, code, "test_packet_test_string = ProtoField.string(\"test_packet.test_string\", \"testString\"),")
}

func TestGenerateFieldDefinitionFromPacket(t *testing.T) {
	packet := &model.Packet{
		Name: "TestPacket",
		Fields: []*model.Field{
			{
				Name: "test",
				Attr: &model.BasicFieldAttribute{Type: "u32"},
			},
			{
				Name: "testString",
				Attr: &model.DynamicStringFieldAttribute{},
			},
			{
				Name: "testChar",
				Attr: &model.BasicFieldAttribute{Type: "char"},
			},
		},
	}
	binModel := model.NewBinaryModel()
	binModel.Config = &model.Configuration{
		ListLenPrefixLenType:   "u16",
		StringLenPrefixLenType: "u8",
	}
	binModel.AddPacket(packet)

	generator := New(binModel)
	code := generator.generateFieldDefinitionFromPacket(packet)

	assert.Contains(t, code, "-- Field from TestPacket")
	assert.Contains(t, code, "test_packet_test = ProtoField.uint32(\"test_packet.test\", \"test\", base.DEC),")
	assert.Contains(t, code, "test_packet_test_string = ProtoField.string(\"test_packet.test_string\", \"testString\"),")
	assert.Contains(t, code, "test_packet_test_char = ProtoField.char(\"test_packet.test_char\", \"testChar\", base.OCT),")
}

func TestIsMatchField(t *testing.T) {
	tests := []struct {
		name       string
		field      *model.Field
		rootPacket model.Packet
		expected   bool
	}{
		{
			name: "is match field",
			field: &model.Field{
				Name: "msgType",
			},
			rootPacket: model.Packet{
				Fields: []*model.Field{
					{
						Name: "testField",
						Attr: &model.MatchFieldAttribute{MatchKeyField: &model.Field{
							Name: "msgType",
						}},
					},
				},
			},
			expected: true,
		},
		{
			name: "not match field",
			field: &model.Field{
				Name: "otherField",
			},
			rootPacket: model.Packet{
				Fields: []*model.Field{
					{
						Name: "testField",
						Attr: &model.MatchFieldAttribute{
							MatchKeyField: &model.Field{
								Name: "msgType",
							},
						},
					},
				},
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isMatchField(tt.field, &tt.rootPacket)
			assert.Equal(t, tt.expected, result)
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
			tmpl := template.Must(template.New(tt.lang).Parse(tt.tmpl))
			result, err := renderToString(tmpl, tt.data)
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

func TestUnknownScalarsKeepDiagnostics(t *testing.T) {
	// Synthetic models bypass the parser. Unsupported types must not silently
	// generate zero-width accesses or calls to nonexistent codec methods.
	m := &model.BinaryModel{Config: model.NewConfiguration(nil)}
	f := &model.Field{Name: "Value", Attr: &model.BasicFieldAttribute{Type: "unknown"}}
	p := &model.Packet{Name: "Frame"}
	lua := New(m)
	assert.Contains(t, lua.decodeFieldForLocal(f), "unsupported numeric type")
	assert.Contains(t, lua.decodeField("tree", p, f), "unsupported numeric type")
	m.Config.StringLenPrefixLenType = "unknown"
	f.Attr = &model.DynamicStringFieldAttribute{}
	assert.Contains(t, lua.decodeFieldForLocal(f), "unsupported numeric type")
}

func TestScalarReaders(t *testing.T) {
	m := &model.BinaryModel{Config: model.NewConfiguration(nil)}
	g := New(m)
	for _, tc := range []struct {
		name, reader string
		size         int
	}{
		{"char", "uint", 1},
		{"u8", "uint", 1},
		{"u16", "uint", 2},
		{"u32", "uint", 4},
		{"u64", "uint64", 8},
		{"i8", "int", 1},
		{"i16", "int", 2},
		{"i32", "int", 4},
		{"i64", "int64", 8},
		{"f32", "float", 4},
		{"f64", "float", 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &model.Field{Name: "Value", Attr: &model.BasicFieldAttribute{Type: tc.name}}
			for _, little := range []bool{false, true} {
				m.Config.LittleEndian = little
				reader := tc.reader
				if little {
					reader = "le_" + reader
				}
				assert.Equal(t, fmt.Sprintf("local value = buf(offset, %d):%s()", tc.size, reader), g.decodeFieldForLocal(f))
			}
		})
	}
}
