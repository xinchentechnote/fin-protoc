package cppgen

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/testutil"
)

func TestCppGeneratorGenerate(t *testing.T) {
	binModel := testutil.ParseDSL(t, testutil.SmokeDSL)

	output, err := New(binModel).Generate()
	require.NoError(t, err)

	assert.Contains(t, output, "include/sample_binary.hpp")
	assert.Contains(t, output, "test/sample_binary_test.cpp")

	hppCode := string(output["include/sample_binary.hpp"])
	assert.Contains(t, hppCode, "struct SampleBinary : public codec::BinaryCodec")
	assert.Contains(t, hppCode, "void encode")
	assert.Contains(t, hppCode, "void decode")
}

func TestCppPacketOrderAndSpacing(t *testing.T) {
	m := testutil.ParseDSL(t, "root packet Frame { Entry Detail, } packet Entry { u32 Qty, }")
	files, err := New(m).Generate()
	require.NoError(t, err)

	// Definitions follow dependencies, but tests follow declaration order.
	header := string(files["include/frame.hpp"])
	require.Contains(t, header, "#include \"message_factory.hpp\"\n\nstruct Entry :")
	require.Contains(t, header, "return os << pkt.toString();\n}\n\n\nstruct Frame :")
	require.Contains(t, header, "    void encode(ByteBuf& buf) const override {\n        buf.write_u32(qty);")
	tests := string(files["test/frame_test.cpp"])
	require.Contains(t, tests, "#include <gtest/gtest.h>\n\nTEST(FrameTest,")
	require.Contains(t, tests, "    Entry detail;\n    detail.qty = 4;")
	require.Contains(t, tests, "EXPECT_TRUE(original == decoded);\n}\n\nTEST(EntryTest,")
}

func TestCppScalarListAndStringFields(t *testing.T) {
	m := testutil.ParseDSL(t, "root packet Frame { u16 Id, repeat u32 Items, string Name, }")
	files, err := New(m).Generate()
	require.NoError(t, err)
	code := string(files["include/frame.hpp"])
	require.Contains(t, code, "        buf.write_u16(id);\n"+
		"        codec::write_basic_type<uint16_t,uint32_t>(buf,items);\n"+
		"        codec::write_string<uint16_t>(buf, name);\n")
	require.Contains(t, code, "        id = buf.read_u16();\n"+
		"        items = codec::read_basic_type<uint16_t,uint32_t>(buf);\n"+
		"        name = codec::read_string<uint16_t>(buf);\n")
	require.Contains(t, string(files["test/frame_test.cpp"]), "    original.items = {4};\n    original.name = \"hello\";")
}

func TestNestedMatchTestInstances(t *testing.T) {
	m := testutil.ParseDSL(t, `packet Trade { u32 Price, }
		packet Group { u16 Code, match Code as Detail { 7: Trade, }, }
		root packet Nested { u16 Kind, match Kind as Body { 5: Group, }, }`)
	files, err := New(m).Generate()
	require.NoError(t, err)
	_, test, found := strings.Cut(string(files["test/nested_test.cpp"]), "TEST(NestedTest,")
	require.True(t, found)
	require.Contains(t, test, "auto body_detail = std::make_unique<Trade>();")
	require.Contains(t, test, "body->code = 7;\n    body->detail = std::move(body_detail);")
	require.Equal(t, 1, strings.Count(test, "body->code ="))
	require.Contains(t, test, "original.kind = 5;\n    original.body = std::move(body);")
}
