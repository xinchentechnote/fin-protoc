// Package codegen defines the generator contract and shared model operations.
package codegen

import (
	"fmt"
	"iter"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/xinchentechnote/fin-protoc/internal/model"
)

// Generator emits files for the model passed to its constructor.
type Generator interface {
	Generate() (map[string][]byte, error)
}

// Context binds a generator to one model for the lifetime of the generator.
type Context struct {
	binModel *model.BinaryModel
}

func NewContext(m *model.BinaryModel) Context {
	return Context{binModel: m}
}

func (g Context) Model() *model.BinaryModel {
	return g.binModel
}

func (g Context) GetConfig() *model.Configuration {
	return g.binModel.Config
}

// ValidateFlatNames checks the names emitted by backends where inline and
// top-level packets share a namespace.
func ValidateFlatNames(m *model.BinaryModel, emittedName func(string) string) error {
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

// Padding resolves overrides without exposing the model to changes
// made while rendering a target language's character literals.
func Padding(config *model.Configuration, field *model.Field, nulLiteral string) *model.Padding {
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

// ModuleFields includes inline definitions emitted into the same source
// file. A separately declared packet manages its own imports and helpers.
func ModuleFields(pkt *model.Packet) iter.Seq[*model.Field] {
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

// ReferencedPackets returns sorted, distinct external types.
func ReferencedPackets(fields iter.Seq[*model.Field]) []string {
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

type MatchGroup struct {
	Packet string
	Keys   []string
}

// GroupMatchKeys collects the keys for each packet in a C or Zig string switch.
// It preserves both first-seen packet order and key order within a group.
func GroupMatchKeys(pairs []model.MatchPair) []MatchGroup {
	var groups []MatchGroup
	indices := make(map[string]int)
	for _, pair := range pairs {
		i, ok := indices[pair.Value]
		if !ok {
			i = len(groups)
			indices[pair.Value] = i
			groups = append(groups, MatchGroup{Packet: pair.Value})
		}
		groups[i].Keys = append(groups[i].Keys, pair.Key)
	}
	return groups
}

// IsStringLiteral distinguishes quoted match keys from numeric keys after validation.
func IsStringLiteral(key string) bool {
	return len(key) >= 2 && key[0] == '"' && key[len(key)-1] == '"'
}

// CMatchLiteral adds the unsigned suffix required by C and C++ above INT64_MAX.
func CMatchLiteral(key string) string {
	if n, err := strconv.ParseUint(key, 10, 64); err == nil && n > math.MaxInt64 {
		return key + "ULL"
	}
	return key
}
