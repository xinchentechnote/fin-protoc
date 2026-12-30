package parser

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/model"
)

func TestSingleFileGeneratorsAreReusable(t *testing.T) {
	// The same child is reachable by a forward reference, an inline object,
	// a repeat and several keys. Factory order must follow match declarations.
	m := parseDSL(t, `
		root packet Frame {
			u8 A, string Z,
			match Z as Text { "start": Event, "end": Stop, "resume": Event },
			match A as Code { [1, 2]: Event, 3: Stop },
		}
		packet Event { Group { Detail Part, }, }
		packet Stop { repeat Detail Parts, }
		packet Detail { u16 Value, }
	`)
	for _, tc := range []struct {
		name, file, prefix string
		gen                Generator
	}{
		{"C++", "include/frame.hpp", "struct ", NewCppGenerator(m)},
		{"Python", "frame.py", "class ", NewPythonGenerator(m)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, err := tc.gen.Generate(m)
			require.NoError(t, err)
			code := string(first[tc.file])
			last := -1
			for _, name := range []string{"Detail", "Group", "Event", "Stop", "Frame"} {
				marker := tc.prefix + name
				if tc.name == "Python" {
					marker += "(BinaryCodec)"
				} else {
					marker += " : public codec::BinaryCodec"
				}
				require.Equal(t, 1, strings.Count(code, marker), name)
				pos := strings.Index(code, marker)
				require.Greater(t, pos, last, name)
				last = pos
			}
			z, a := strings.Index(code, "FrameZMessageFactory"), strings.Index(code, "FrameAMessageFactory")
			require.NotEqual(t, -1, z)
			require.Greater(t, a, z)
			require.Less(t, a, last)
			require.Contains(t, code, `"resume", Event`)
			again, err := tc.gen.Generate(m)
			require.NoError(t, err)
			for file, content := range first {
				require.Equal(t, string(content), string(again[file]), "second call changed %s", file)
			}
		})
	}
}

func TestNestedPacketImports(t *testing.T) {
	m := parseDSL(t, `
		root packet Frame {
			Outer { repeat Inner { Detail D, }, },
			Zulu P, u8 Kind,
			match Kind as Body { 1: Zulu, [2,3]: Alpha },
		}
		packet Zulu { Indirect Extra, }
		packet Alpha {}
		packet Detail {}
		packet Indirect {}
	`)
	rust := NewRustGenerator(m).generateUseCode(m.RootPacket)
	zig := NewZigGenerator(m).generateImportCode(m.RootPacket)
	require.Equal(t, "use crate::alpha::*;\nuse crate::detail::*;\nuse crate::zulu::*;\n", rust)
	require.Equal(t, `const Alpha = @import("alpha.zig").Alpha;
const Detail = @import("detail.zig").Detail;
const Zulu = @import("zulu.zig").Zulu;

`, zig)
}

func TestMatchAliasesKeepAllDecodeKeys(t *testing.T) {
	m := parseDSL(t, `
		packet Event { u8 Id, } packet Stop { u8 Reason, }
		root packet Frame {
			u8 Kind, match Kind as Body { 2: Event, 1: Stop, [3,4]: Event },
			string Mode, match Mode as Action { "x": Stop, "y": Event, ["z","w"]: Stop },
		}
	`)
	p := m.RootPacket
	c := NewCGenerator(m)
	header := c.generatePacketHeader(p)
	require.Equal(t, 1, strings.Count(header, "FRAME_BODY_EVENT,"))
	for _, text := range []string{c.generateEncode(p), c.generateEql(p), c.generateFree(p)} {
		require.Equal(t, 1, strings.Count(text, "case FRAME_BODY_EVENT:"))
	}
	decode := c.generateDecode(p)
	require.Contains(t, decode, `fc_streq_lit(out->mode, "x") || fc_streq_lit(out->mode, "z") || fc_streq_lit(out->mode, "w")`)
	zig := NewZigGenerator(m).generateZigFileForPacket(p)
	require.Contains(t, zig, `std.mem.eql(u8, mode, "x") or std.mem.eql(u8, mode, "z") or std.mem.eql(u8, mode, "w")`)
	require.Equal(t, 2, strings.Count(zig, "event: Event,"))
	rust := NewRustGenerator(m).generateRustFileForPacket(p)
	require.Equal(t, 1, strings.Count(rust, "FrameBodyEnum::Event(msg) =>"))
	require.Equal(t, 2, strings.Count(rust, "Event(Event),"))
	require.Equal(t, 2, strings.Count(rust, "Event(EventRef<'a>),"))
	for _, key := range []string{"2", "3", "4"} {
		require.Contains(t, decode, "case "+key+":")
		require.Contains(t, zig, key+" => .{ .event =")
		require.Contains(t, rust, key+" => FrameBodyEnum::Event(")
		require.Contains(t, rust, key+" => FrameBodyRefEnum::Event(")
		require.Contains(t, rust, key+" => match &mut out.body")
	}
}

func TestModuleFieldsAndImports(t *testing.T) {
	m := parseDSL(t, `
		root packet Frame {
			A One,
			Inner { B Two, Nested { C Three, repeat char[3] Names, }, },
			u16 Kind, match Kind as Body { [1,2]: A, 3: B },
		}
		packet C {} packet B {} packet A { D Other, } packet D {}
	`)
	fields := moduleFields(m.RootPacket)
	var names []string
	for f := range fields {
		names = append(names, f.Name)
		if f.Name == "Three" {
			break
		}
	}
	require.Equal(t, []string{"One", "Inner", "Two", "Nested", "Three"}, names)
	require.Equal(t, []string{"A", "B", "C"}, referencedPackets(fields))
	require.Equal(t, []string{"A", "B"}, referencedPackets(slices.Values(m.RootPacket.Fields)))
	rust := NewRustGenerator(m)
	require.True(t, rust.hasFixedString(m.RootPacket))
	require.True(t, rust.hasRepeatedFixedString(m.RootPacket))
	require.False(t, rust.hasFixedString(m.PacketsMap["A"]))
	require.False(t, rust.hasRepeatedFixedString(m.PacketsMap["A"]))
}

func TestGroupMatchKeys(t *testing.T) {
	require.Empty(t, groupMatchKeys(nil))
	pairs := []model.MatchPair{
		{Key: `"c"`, Value: "Z"},
		{Key: `"d"`, Value: "A"},
		{Key: `"a"`, Value: "Z"},
		{Key: `"b"`, Value: "A"},
	}
	require.Equal(t, []matchGroup{
		{packet: "Z", keys: []string{`"c"`, `"a"`}},
		{packet: "A", keys: []string{`"d"`, `"b"`}},
	}, groupMatchKeys(pairs))
}

func TestSingleFileGeneratorNameValidation(t *testing.T) {
	t.Run("missing root", func(t *testing.T) {
		m := parseDSL(t, "packet Entry { u8 Id, }")
		for _, g := range []Generator{NewPythonGenerator(m), NewCppGenerator(m), NewLuaWspGenerator(m)} {
			files, err := g.Generate(m)
			require.ErrorContains(t, err, "requires a root packet")
			require.Empty(t, files)
		}
	})
	t.Run("target spelling", func(t *testing.T) {
		m := parseDSL(t, "packet TradeInfo { u32 Id, } root packet Frame { Trade_Info { u8 Code, }, }")
		files, err := NewPythonGenerator(m).Generate(m)
		require.ErrorContains(t, err, "conflicting packet name TradeInfo")
		require.Empty(t, files)
		files, err = NewCppGenerator(m).Generate(m)
		require.NoError(t, err)
		require.Contains(t, string(files["include/frame.hpp"]), "struct Trade_Info :")
		require.Contains(t, string(files["include/frame.hpp"]), "struct TradeInfo :")
	})
}
