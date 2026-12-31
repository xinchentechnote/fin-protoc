package pygen

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/testutil"
)

func TestPythonGeneratorGenerate(t *testing.T) {
	binModel := testutil.ParseDSL(t, testutil.SmokeDSL)

	output, err := New(binModel).Generate()
	require.NoError(t, err)

	assert.Contains(t, output, "sample_binary.py")
	assert.Contains(t, output, "sample_binary_test.py")

	rootCode := string(output["sample_binary.py"])
	assert.Contains(t, rootCode, "class SampleBinary")
	assert.Contains(t, rootCode, "def encode")
	assert.Contains(t, rootCode, "def decode")
}

func TestPythonPacketOrderAndSpacing(t *testing.T) {
	m := testutil.ParseDSL(t, "root packet Frame { Entry Detail, } packet Entry { u32 Qty, }")
	files, err := New(m).Generate()
	require.NoError(t, err)

	// Definitions follow dependencies, but tests follow declaration order.
	code := string(files["frame.py"])
	require.Contains(t, code, "from codec import *\n\nclass Entry(BinaryCodec):")
	require.Contains(t, code, "    def encode(self, buffer: ByteBuf):\n        buffer.write_u32(self.qty)")
	require.Contains(t, code, "\n\n\nclass Frame(BinaryCodec):")
	tests := string(files["frame_test.py"])
	require.Contains(t, tests, "from frame import *\n\nclass TestFrame(")
	require.Contains(t, tests, "    def setUp(self):\n        detail = Entry()\n        detail.qty = 4")
	require.Contains(t, tests, "self.assertEqual(decoded_packet, self.packet)\n\n\n\nclass TestEntry(")
	require.Contains(t, tests, "\n\n\n\nif __name__ == '__main__':\n    unittest.main()\n")
}

func TestPythonListBodyDoesNotIndentNextField(t *testing.T) {
	m := testutil.ParseDSL(t, "root packet Frame { u16 Id, repeat u32 Items, string Name, }")
	files, err := New(m).Generate()
	require.NoError(t, err)
	code := string(files["frame.py"])
	require.Contains(t, code, "        for i in range(size):\n"+
		"            buffer.write_u32(self.items[i])\n        \n"+
		"        write_string(buffer, self.name, 'u16')\n")
	require.Contains(t, code, "        for i in range(size):\n"+
		"            self.items.append(buffer.read_u32())\n        \n"+
		"        self.name = read_string(buffer,'u16')\n")
}
