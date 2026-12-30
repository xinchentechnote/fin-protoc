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
