package parser

import (
	"fmt"
	"iter"
	"maps"
	"slices"

	"github.com/xinchentechnote/fin-protoc/internal/model"
)

// Generator emits files for the model passed to its constructor.
type Generator interface {
	Generate() (map[string][]byte, error)
}

type generatorContext struct {
	binModel *model.BinaryModel
}

func (g generatorContext) GetConfig() *model.Configuration {
	return g.binModel.Config
}

// Single-file backends put inline declarations in the same namespace as
// top-level packets. Compare the names the target language actually emits.
func validateFlatNames(m *model.BinaryModel, emittedName func(string) string) error {
	if m.RootPacket == nil {
		return fmt.Errorf("code generation requires a root packet")
	}
	seen := make(map[string]*model.Packet, len(m.DependencyOrder))
	for _, packet := range m.DependencyOrder {
		name := emittedName(packet.Name)
		if first, ok := seen[name]; ok {
			return fmt.Errorf("conflicting packet name %s at %d:%d and %d:%d", name,
				first.Line, first.Column, packet.Line, packet.Column)
		}
		seen[name] = packet
	}
	return nil
}

// generatorPadding resolves overrides without exposing the model to changes
// made while rendering a target language's character literals.
func generatorPadding(config *model.Configuration, field *model.Field, nulLiteral string) *model.Padding {
	padding := config.Padding
	if fixed, ok := field.Attr.(*model.FixedStringFieldAttribute); ok && fixed.Padding != nil {
		padding = fixed.Padding
	}
	if padding == nil {
		return nil
	}
	result := *padding
	switch result.PadChar {
	case "'\x00'", `'\x00'`, `'\u0000'`, `'\0'`:
		result.PadChar = nulLiteral
	}
	return &result
}

// moduleFields includes inline definitions emitted into the same source
// file. A separately declared packet manages its own imports and helpers.
func moduleFields(pkt *model.Packet) iter.Seq[*model.Field] {
	return func(yield func(*model.Field) bool) {
		var walk func(*model.Packet) bool
		walk = func(p *model.Packet) bool {
			for _, field := range p.Fields {
				if !yield(field) {
					return false
				}
				if obj, ok := field.Attr.(*model.ObjectFieldAttribute); ok && obj.IsIner && obj.RefPacket != nil {
					if !walk(obj.RefPacket) {
						return false
					}
				}
			}
			return true
		}
		walk(pkt)
	}
}

// referencedPackets returns sorted, distinct external types.
func referencedPackets(fields iter.Seq[*model.Field]) []string {
	refs := make(map[string]struct{})
	for field := range fields {
		switch attr := field.Attr.(type) {
		case *model.ObjectFieldAttribute:
			if !attr.IsIner {
				refs[attr.PacketName] = struct{}{}
			}
		case *model.MatchFieldAttribute:
			for _, pair := range attr.MatchPairs {
				refs[pair.Value] = struct{}{}
			}
		}
	}
	return slices.Sorted(maps.Keys(refs))
}

type matchGroup struct {
	packet string
	keys   []string
}

// String switches in C and Zig emit one condition per target. Keep both
// first-seen target order and source order within each group.
func groupMatchKeys(pairs []model.MatchPair) []matchGroup {
	var groups []matchGroup
	indices := make(map[string]int)
	for _, pair := range pairs {
		i, ok := indices[pair.Value]
		if !ok {
			i = len(groups)
			indices[pair.Value] = i
			groups = append(groups, matchGroup{packet: pair.Value})
		}
		groups[i].keys = append(groups[i].keys, pair.Key)
	}
	return groups
}
