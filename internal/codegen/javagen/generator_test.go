package javagen

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/testutil"
)

func TestJavaGeneratorGenerate(t *testing.T) {
	binModel := testutil.ParseDSL(t, testutil.SmokeDSL)

	output, err := New(binModel).Generate()
	require.NoError(t, err)

	assert.Contains(t, output, "main/java/com/example/messages/SampleBinary.java")
	assert.Contains(t, output, "test/java/com/example/messages/SampleBinaryTest.java")
	assert.Contains(t, output, "main/java/com/example/messages/Logon.java")

	rootCode := string(output["main/java/com/example/messages/SampleBinary.java"])
	assert.Contains(t, rootCode, "class SampleBinary")
	assert.Contains(t, rootCode, "public void encode")
	assert.Contains(t, rootCode, "public void decode")
}

func TestJavaAccessorsKeepTypeNamesAndIndentation(t *testing.T) {
	m := testutil.ParseDSL(t, testutil.SmokeDSL)
	output, err := New(m).Generate()
	require.NoError(t, err)
	code := string(output["main/java/com/example/messages/SampleBinary.java"])
	assert.Contains(t, code, "    public List<String> getExtra() {\n"+
		"        return this.extra;\n"+
		"    }\n    \n    \n"+
		"    public void setExtra(List<String> extra) {\n"+
		"        this.extra = extra;\n"+
		"    }\n    \n")
	assert.Contains(t, code, "    public BinaryCodec getBody() {\n        return this.body;\n")
	assert.Contains(t, code, "    public void setMsgType(short msgType) {\n        this.msgType = msgType;\n")
}
