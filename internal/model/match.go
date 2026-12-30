package model

import (
	"fmt"
	"iter"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (m *BinaryModel) resolveMatch(packet *Packet, field *Field, attr *MatchFieldAttribute) {
	// A decoder needs the discriminator before it can read the match field.
	name := attr.MatchKeyField.Name
	key := packet.FieldMap[name]
	switch {
	case key == nil:
		m.fieldError(field, "Unknown match key field "+name+" (must be declared before "+field.Name+")")
	case packet.MatchFields[name] != nil:
		// The factory is indexed by the discriminator, not by the body name.
		m.fieldError(field, "Duplicate match for field "+name)
	default:
		attr.MatchKeyField = key
		m.validateMatchKeys(field, attr)
		packet.MatchFields[name] = attr.MatchPairs
	}
	for _, pair := range attr.MatchPairs {
		if _, exists := m.PacketsMap[pair.Value]; !exists {
			m.AddSyntaxError(&SyntaxError{Line: pair.Line, Column: pair.Column, Msg: "Unknown match packet " + pair.Value})
		}
	}
}

func (m *BinaryModel) validateMatchKeys(field *Field, attr *MatchFieldAttribute) {
	key := attr.MatchKeyField
	var limit uint64
	var numeric, valid bool
	switch t := key.Attr.(type) {
	case *BasicFieldAttribute:
		limit, valid = integerLimits[t.GetType()]
		if t.GetType() == "char" {
			limit, valid = integerLimits["u8"], true
		}
		numeric = true
	case *FixedStringFieldAttribute:
		limit, valid = uint64(t.Length), true
	case *DynamicStringFieldAttribute:
		limit, valid = integerLimits[m.Config.StringLenPrefixLenType]
	}
	if !valid || key.IsRepeat {
		m.fieldError(field, "Invalid match key field "+key.Name+": expected a single integer, char or string")
		return
	}

	seen := make(map[string]bool, len(attr.MatchPairs))
	for i, pair := range attr.MatchPairs {
		literal, err := canonicalMatchKey(pair.Key, key, numeric, limit)
		if err != nil {
			m.AddSyntaxError(&SyntaxError{Line: pair.Line, Column: pair.Column, Msg: err.Error()})
			continue
		}
		if seen[literal] {
			m.AddSyntaxError(&SyntaxError{Line: pair.Line, Column: pair.Column, Msg: "Duplicate match key: " + literal})
		}
		seen[literal] = true
		attr.MatchPairs[i].Key = literal
	}
}

// DSL digits are decimal. Passing a leading zero to a backend can silently
// select an octal value in one language and fail compilation in another.
func canonicalMatchKey(literal string, field *Field, numeric bool, limit uint64) (string, error) {
	quoted := strings.HasPrefix(literal, `"`)
	if numeric {
		if quoted {
			return "", fmt.Errorf("match field %s requires a numeric key, got %s", field.Name, literal)
		}
		value, err := strconv.ParseUint(literal, 10, 64)
		if err != nil || value > limit {
			return "", fmt.Errorf("match key %s out of range for %s", literal, field.GetType())
		}
		return strconv.FormatUint(value, 10), nil
	}
	if !quoted {
		return "", fmt.Errorf("match field %s requires a quoted string, got %s", field.Name, literal)
	}
	value, err := strconv.Unquote(literal)
	if err != nil || !utf8.ValidString(value) {
		return "", fmt.Errorf("invalid string match key %s", literal)
	}
	if uint64(len(value)) > limit {
		return "", fmt.Errorf("match key %s occupies %d bytes, %s allows at most %d", literal, len(value), field.Name, limit)
	}
	return strconv.Quote(value), nil
}

// Targets yields the first pair for each distinct packet, preserving the
// declaration order and source position. Decoders still need all MatchPairs.
func (a *MatchFieldAttribute) Targets() iter.Seq[MatchPair] {
	return func(yield func(MatchPair) bool) {
		seen := make(map[string]bool)
		for _, pair := range a.MatchPairs {
			if seen[pair.Value] {
				continue
			}
			seen[pair.Value] = true
			if !yield(pair) {
				return
			}
		}
	}
}

// Matches walks match declarations in source order. MatchFields is only
// an index for lookups by discriminator.
func (p *Packet) Matches() iter.Seq[*MatchFieldAttribute] {
	return func(yield func(*MatchFieldAttribute) bool) {
		for _, field := range p.Fields {
			if match, ok := field.Attr.(*MatchFieldAttribute); ok && !yield(match) {
				return
			}
		}
	}
}
