package cppgen

import (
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
