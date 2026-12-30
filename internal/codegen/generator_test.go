package codegen_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xinchentechnote/fin-protoc/internal/codegen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/cgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/cppgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/gogen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/javagen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/luagen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/pygen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/rustgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/ziggen"
	"github.com/xinchentechnote/fin-protoc/internal/model"
	"github.com/xinchentechnote/fin-protoc/internal/testutil"
)

func generated(t *testing.T, gen codegen.Generator, name string) string {
	t.Helper()
	files, err := gen.Generate()
	require.NoError(t, err)
	require.Contains(t, files, name)
	return string(files[name])
}

func TestSingleFileGeneratorsAreReusable(t *testing.T) {
	// The same child is reachable by a forward reference, an inline object,
	// a repeat and several keys. Factory order must follow match declarations.
	m := testutil.ParseDSL(t, `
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
		gen                codegen.Generator
	}{
		{"C++", "include/frame.hpp", "struct ", cppgen.New(m)},
		{"Python", "frame.py", "class ", pygen.New(m)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, err := tc.gen.Generate()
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
			again, err := tc.gen.Generate()
			require.NoError(t, err)
			for file, content := range first {
				require.Equal(t, string(content), string(again[file]), "second call changed %s", file)
			}
		})
	}
}

func TestNestedPacketImports(t *testing.T) {
	m := testutil.ParseDSL(t, `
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
	rust := generated(t, rustgen.New(m), "frame.rs")
	zig := generated(t, ziggen.New(m), "frame.zig")
	require.NotContains(t, rust, "use crate::indirect")
	require.NotContains(t, zig, "indirect.zig")
	require.Contains(t, rust, "use crate::alpha::*;\nuse crate::detail::*;\nuse crate::zulu::*;\n")
	require.Contains(t, zig, `const Alpha = @import("alpha.zig").Alpha;
const Detail = @import("detail.zig").Detail;
const Zulu = @import("zulu.zig").Zulu;

`)
}

func TestMatchAliasesKeepAllDecodeKeys(t *testing.T) {
	m := testutil.ParseDSL(t, `
		packet Event { u8 Id, } packet Stop { u8 Reason, }
		root packet Frame {
			u8 Kind, match Kind as Body { 2: Event, 1: Stop, [3,4]: Event },
			string Mode, match Mode as Action { "x": Stop, "y": Event, ["z","w"]: Stop },
		}
	`)
	c := cgen.New(m)
	header := generated(t, c, "frame.h")
	require.Equal(t, 1, strings.Count(header, "FRAME_BODY_EVENT,"))
	source := generated(t, c, "frame.c")
	for _, method := range []string{"encode", "eql", "free"} {
		_, tail, ok := strings.Cut(source, "frame_frame_"+method+"(")
		require.True(t, ok, method)
		body, _, ok := strings.Cut(tail, "\n}")
		require.True(t, ok, method)
		require.Equal(t, 1, strings.Count(body, "case FRAME_BODY_EVENT:"), method)
	}
	require.Contains(t, source, `fc_streq_lit(out->mode, "x") || fc_streq_lit(out->mode, "z") || fc_streq_lit(out->mode, "w")`)
	zig := generated(t, ziggen.New(m), "frame.zig")
	require.Contains(t, zig, `std.mem.eql(u8, mode, "x") or std.mem.eql(u8, mode, "z") or std.mem.eql(u8, mode, "w")`)
	require.Equal(t, 2, strings.Count(zig, "event: Event,"))
	rust := generated(t, rustgen.New(m), "frame.rs")
	require.Equal(t, 1, strings.Count(rust, "FrameBodyEnum::Event(msg) =>"))
	require.Equal(t, 2, strings.Count(rust, "Event(Event),"))
	require.Equal(t, 2, strings.Count(rust, "Event(EventRef<'a>),"))
	for _, key := range []string{"2", "3", "4"} {
		require.Contains(t, source, "case "+key+":")
		require.Contains(t, zig, key+" => .{ .event =")
		require.Contains(t, rust, key+" => FrameBodyEnum::Event(")
		require.Contains(t, rust, key+" => FrameBodyRefEnum::Event(")
		require.Contains(t, rust, key+" => match &mut out.body")
	}
}

func TestModuleFieldsAndImports(t *testing.T) {
	m := testutil.ParseDSL(t, `
		root packet Frame {
			A One,
			Inner { B Two, Nested { C Three, repeat char[3] Names, }, },
			u16 Kind, match Kind as Body { [1,2]: A, 3: B },
		}
		packet C {} packet B {} packet A { D Other, } packet D {}
	`)
	fields := codegen.ModuleFields(m.RootPacket)
	var names []string
	for f := range fields {
		names = append(names, f.Name)
		if f.Name == "Three" {
			break
		}
	}
	require.Equal(t, []string{"One", "Inner", "Two", "Nested", "Three"}, names)
	require.Equal(t, []string{"A", "B", "C"}, codegen.ReferencedPackets(fields))
	require.Equal(t, []string{"A", "B"}, codegen.ReferencedPackets(slices.Values(m.RootPacket.Fields)))
	frame := generated(t, rustgen.New(m), "frame.rs")
	other := generated(t, rustgen.New(m), "a.rs")
	for _, helper := range []string{"fn put_fixed_string_field(", "fn put_fixed_string_list_field<"} {
		require.Contains(t, frame, helper)
		require.NotContains(t, other, helper)
	}
}

func TestGroupMatchKeys(t *testing.T) {
	require.Empty(t, codegen.GroupMatchKeys(nil))
	pairs := []model.MatchPair{
		{Key: `"c"`, Value: "Z"},
		{Key: `"d"`, Value: "A"},
		{Key: `"a"`, Value: "Z"},
		{Key: `"b"`, Value: "A"},
	}
	require.Equal(t, []codegen.MatchGroup{
		{Packet: "Z", Keys: []string{`"c"`, `"a"`}},
		{Packet: "A", Keys: []string{`"d"`, `"b"`}},
	}, codegen.GroupMatchKeys(pairs))
}

func TestSingleFileGeneratorNameValidation(t *testing.T) {
	t.Run("missing root", func(t *testing.T) {
		m := testutil.ParseDSL(t, "packet Entry { u8 Id, }")
		for _, g := range []codegen.Generator{pygen.New(m), cppgen.New(m), luagen.New(m)} {
			files, err := g.Generate()
			require.ErrorContains(t, err, "requires a root packet")
			require.Empty(t, files)
		}
	})
	t.Run("target spelling", func(t *testing.T) {
		m := testutil.ParseDSL(t, "packet TradeInfo { u32 Id, } root packet Frame { Trade_Info { u8 Code, }, }")
		files, err := pygen.New(m).Generate()
		require.ErrorContains(t, err, "conflicting packet name TradeInfo")
		require.Empty(t, files)
		files, err = cppgen.New(m).Generate()
		require.NoError(t, err)
		require.Contains(t, string(files["include/frame.hpp"]), "struct Trade_Info :")
		require.Contains(t, string(files["include/frame.hpp"]), "struct TradeInfo :")
	})
}

func TestGeneratorsLeavePaddingUnchanged(t *testing.T) {
	m := testutil.ParseDSL(t, `options { FixedStringPadChar = '\x00'; }
		packet Example { char[4] Default, zchar[4] Explicit, }`)
	for _, tc := range []struct {
		name    string
		padding func(*model.Field) *model.Padding
		nul     string
	}{
		{"Python", pygen.New(m).GetPadding, `'\x00'`},
		{"Go", gogen.New(m).GetPadding, `'\x00'`},
		{"Rust", rustgen.New(m).GetPadding, `'\0'`},
		{"Java", javagen.New(m).GetPadding, `'\0'`},
		{"C++", cppgen.New(m).GetPadding, `'\0'`},
		{"C", cgen.New(m).GetPadding, `'\0'`},
		{"Zig", ziggen.New(m).GetPadding, `'\x00'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, field := range m.Packets[0].Fields {
				got := tc.padding(field)
				require.NotNil(t, got)
				assert.Equal(t, tc.nul, got.PadChar)
				got.PadChar = "'0'"
			}
			assert.Equal(t, "'\x00'", m.Config.Padding.PadChar)
			assert.Equal(t, "'\x00'", m.Packets[0].FieldMap["Explicit"].Attr.(*model.FixedStringFieldAttribute).Padding.PadChar)
		})
	}
}

func TestIsStringLiteral(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{`"quoted"`, true},
		{`notquoted`, false},
		{`"partial`, false},
		{`partial"`, false},
		{`""`, true},
		{`"`, false},
		{``, false},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := codegen.IsStringLiteral(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}
