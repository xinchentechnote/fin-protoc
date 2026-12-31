package codegen_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/codegen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/gogen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/luagen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/pygen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/rustgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/ziggen"
	"github.com/xinchentechnote/fin-protoc/internal/testutil"
)

const nestedDSL = `
root packet Frame {
    u16 Kind, match Kind as Body { 5: Group, },
    repeat Trade Trades,
    u8 Tail,
}
packet Group { u16 Code, match Code as Body { 7: Trade, }, }
packet Trade { u32 Price, }
`

func TestInstanceTraversal(t *testing.T) {
	m := testutil.ParseDSL(t, nestedDSL)
	seq := codegen.NewContext(m).TestInstances(m.RootPacket, "original")
	for first := range seq {
		require.Equal(t, "Trade", first.Packet.Name)
		break
	}
	// A stopped traversal must not affect the next generation.
	items := slices.Collect(seq)
	require.Len(t, items, 4)
	require.Equal(t, items, slices.Collect(seq))
	trade, group, listItem, root := items[0], items[1], items[2], items[3]
	require.Same(t, trade.Packet, listItem.Packet)
	require.NotEqual(t, trade.Name, listItem.Name)
	require.Equal(t, trade.Name, group.Children[group.Packet.FieldMap["Body"]])
	require.Equal(t, group.Name, root.Children[root.Packet.FieldMap["Body"]])
	require.Equal(t, listItem.Name, root.Children[root.Packet.FieldMap["Trades"]])
	require.Equal(t, "original", root.Name)
}

func TestNestedMatchTestCode(t *testing.T) {
	m := testutil.ParseDSL(t, nestedDSL)
	goTest := generated(t, gogen.New(m), "frame_test.go")
	require.Contains(t, goTest, "child1 := &msg.Group{")
	require.Contains(t, goTest, "Code: 7,\n            Body: child2,")
	require.Contains(t, goTest, "Kind: 5,\n            Body: child1,")
	require.Contains(t, goTest, "[]*msg.Trade{child3}")
	py := generated(t, pygen.New(m), "frame_test.py")
	require.Contains(t, py, "child1.body = child2")
	require.Contains(t, py, "self.packet.body = child1")
	require.Contains(t, py, "self.packet.trades = [child3]")

	rust := generated(t, rustgen.New(m), "frame.rs")
	require.Contains(t, rust, "code: 7, body: crate::group::GroupBodyEnum::Trade(crate::trade::Trade")
	require.Contains(t, rust, "trades: vec![crate::trade::Trade { price: 123456 }]")
	zig := generated(t, ziggen.New(m), "frame.zig")
	require.Contains(t, zig, ".code = 7, .body = .{ .trade =")
	require.Contains(t, zig, ".trades = &.{ .{ .price = 123456 } }")
}

func TestMatchKeysInObjectTestValues(t *testing.T) {
	m := testutil.ParseDSL(t, `
		root packet Frame { Group Data, }
		packet Group {
			char Kind, match Kind as First { 65: Trade, },
			string Mode, match Mode as Second { "fast": Trade, },
		}
		packet Trade {}
	`)
	rust := generated(t, rustgen.New(m), "frame.rs")
	require.Contains(t, rust, `kind: '\u{41}', first: crate::group::GroupFirstEnum::Trade(crate::trade::Trade`)
	require.Contains(t, rust, `mode: "fast".to_string(), second: crate::group::GroupSecondEnum::Trade`)
	zig := generated(t, ziggen.New(m), "frame.zig")
	require.Contains(t, zig, ".kind = 65, .first = .{ .trade = .{} }")
	require.Contains(t, zig, `.mode = "fast", .second = .{ .trade = .{} }`)
}

func TestLuaChildDissectors(t *testing.T) {
	m := testutil.ParseDSL(t, nestedDSL)
	lua := generated(t, luagen.New(m), "frame.lua")
	require.Equal(t, 1, strings.Count(lua, "trade_price = ProtoField."))
	require.Equal(t, 1, strings.Count(lua, "local function dissect_trade("))
	group := strings.Index(lua, "local function dissect_group(")
	require.Greater(t, group, strings.Index(lua, "local function dissect_trade("))
	require.Contains(t, lua, "offset = dissect_trade(buf, pinfo, subtree, offset)")
	require.Contains(t, lua, "offset = dissect_group(buf, pinfo, tree, offset)")
	require.Contains(t, lua, "offset = dissect_trade(buf, pinfo, tree, offset)")
}
