package codegen_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/codegen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/cgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/gogen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/rustgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/ziggen"
	"github.com/xinchentechnote/fin-protoc/internal/model"
	"github.com/xinchentechnote/fin-protoc/internal/testutil"
)

func TestGeneratedNameCollisions(t *testing.T) {
	aliases := testutil.ParseDSL(t, "packet TradeInfo {} root packet Trade_Info {}")
	root := testutil.ParseDSL(t, "root packet Root {}")
	for _, tc := range []struct {
		name, file, first, second string
		gen                       codegen.Generator
	}{
		{"go alias", "trade_info.go", "TradeInfo", "Trade_Info", gogen.New(aliases)},
		{"rust alias", "trade_info.rs", "TradeInfo", "Trade_Info", rustgen.New(aliases)},
		{"zig alias", "trade_info.zig", "TradeInfo", "Trade_Info", ziggen.New(aliases)},
		{"c alias", "trade_info.h", "TradeInfo", "Trade_Info", cgen.New(aliases)},
		{"go test", "trade_test.go", "tests for Trade", "packet TradeTest", gogen.New(testutil.ParseDSL(t, "packet Trade {} root packet TradeTest {}"))},
		{"c header", "root.h", "Root", "support code", cgen.New(root)},
		{"c tests", "tests.c", "Tests", "support code", cgen.New(testutil.ParseDSL(t, "packet Tests {}"))},
		{"zig root", "root.zig", "Root", "support code", ziggen.New(root)},
		{"rust library", "lib.rs", "Lib", "support code", rustgen.New(testutil.ParseDSL(t, "packet Lib {}"))},
		{"rust reader", "borrowed_reader.rs", "BorrowedReader", "support code", rustgen.New(testutil.ParseDSL(t, "packet BorrowedReader {}"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files, err := tc.gen.Generate()
			require.ErrorContains(t, err, tc.file)
			require.ErrorContains(t, err, tc.first)
			require.ErrorContains(t, err, tc.second)
			require.Nil(t, files)
		})
	}
}

func TestPacketFile(t *testing.T) {
	packets := []*model.Packet{{Name: "B"}, {Name: "A"}}
	var calls []string
	render := func(packet *model.Packet) string {
		calls = append(calls, packet.Name)
		return "报文 " + packet.Name + "\n"
	}
	require.Equal(t, "head\nend", string(codegen.PacketFile("head\n", "end", nil, render)))
	file := codegen.PacketFile("head\n", "end", packets, render)
	require.Equal(t, []string{"B", "A"}, calls)
	require.Equal(t, "head\n报文 B\n报文 A\nend", string(file))
	require.Equal(t, len(file), cap(file))
}
