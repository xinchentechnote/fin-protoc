package model

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolvePacketOrder(t *testing.T) {
	// The inline and top-level declarations intentionally share a name.
	leaf := &Packet{Name: "Item"}
	inline := &Packet{Name: "Item", Fields: []*Field{
		{Name: "Child", Attr: &ObjectFieldAttribute{PacketName: leaf.Name}},
	}}
	root := &Packet{Name: "Frame", IsRoot: true, Fields: []*Field{
		{Name: "Nested", Attr: &ObjectFieldAttribute{IsIner: true, RefPacket: inline}},
		{Name: "List", Attr: &ObjectFieldAttribute{PacketName: leaf.Name}, IsRepeat: true},
	}}
	other := &Packet{Name: "Other"}
	m := NewBinaryModel()
	for _, pkt := range []*Packet{root, other, leaf} {
		m.AddPacket(pkt)
	}
	for range 2 {
		m.ResolveDependencies()
		require.Empty(t, m.SyntaxErrors)
		require.True(t, slices.Equal([]*Packet{other, leaf, inline, root}, m.DependencyOrder))
		require.True(t, slices.Equal([]*Packet{root, other, leaf}, m.Packets), "source order changed")
	}
	// A packet that depends on the root must follow it.
	other.Fields = []*Field{{Name: "Header", Attr: &ObjectFieldAttribute{PacketName: "Frame"}}}
	m.ResolveDependencies()
	require.Empty(t, m.SyntaxErrors)
	require.True(t, slices.Equal([]*Packet{leaf, inline, root, other}, m.DependencyOrder))
}

func TestMatchTargetsPreserveFirstOccurrence(t *testing.T) {
	pairs := []MatchPair{
		{Key: "2", Value: "Z", Line: 5, Column: 3},
		{Key: "1", Value: "A", Line: 6, Column: 4},
		{Key: "3", Value: "Z", Line: 7, Column: 3},
	}
	first := &MatchFieldAttribute{MatchPairs: slices.Clone(pairs)}
	second := &MatchFieldAttribute{}
	packet := &Packet{Fields: []*Field{
		{Attr: &BasicFieldAttribute{Type: "u8"}}, {Attr: first}, {Attr: second},
	}}
	require.True(t, slices.Equal([]*MatchFieldAttribute{first, second}, slices.Collect(packet.Matches())))
	require.Empty(t, slices.Collect(second.Targets()))
	for match := range packet.Matches() {
		require.Same(t, first, match)
		for target := range match.Targets() {
			require.Equal(t, pairs[0], target)
			break
		}
		break
	}
	require.Equal(t, pairs[:2], slices.Collect(first.Targets()))
	require.Equal(t, pairs, first.MatchPairs)
}

func TestResolvePacketOrderReportsCycleOnce(t *testing.T) {
	m := NewBinaryModel()
	m.AddPacket(&Packet{Name: "A", Fields: []*Field{
		{Name: "Header", Attr: &ObjectFieldAttribute{PacketName: "B"}},
	}})
	m.AddPacket(&Packet{Name: "B", Fields: []*Field{
		{Name: "Tag", Attr: &BasicFieldAttribute{Type: "u8"}},
		{Name: "Body", Attr: &MatchFieldAttribute{
			MatchKeyField: &Field{Name: "Tag"},
			MatchPairs: []MatchPair{
				{Key: "1", Value: "A", Line: 8, Column: 2},
				{Key: "2", Value: "A", Line: 9, Column: 2},
			},
		}},
	}})
	m.ResolveDependencies()
	require.Len(t, m.SyntaxErrors, 1)
	require.Equal(t, &SyntaxError{Line: 8, Column: 2, Msg: "Cyclic packet reference: A -> B -> A"}, m.SyntaxErrors[0])
}
