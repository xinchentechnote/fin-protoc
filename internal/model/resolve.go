package model

import (
	"math"
	"strings"
)

// Match keys contain only digits, so a signed field only admits the
// non-negative half of its range.
var integerLimits = map[string]uint64{
	"u8": math.MaxUint8, "u16": math.MaxUint16, "u32": math.MaxUint32, "u64": math.MaxUint64,
	"i8": math.MaxInt8, "i16": math.MaxInt16, "i32": math.MaxInt32, "i64": math.MaxInt64,
}

// ResolveDependencies links references after all top-level packets are known.
// Only inline declarations introduce a scope to visit recursively.
func (m *BinaryModel) ResolveDependencies() {
	m.Config = NewConfiguration(m.Options)
	for _, packet := range m.Packets {
		m.resolvePacket(packet)
	}
	m.resolvePacketOrder()
}

func (m *BinaryModel) fieldError(field *Field, message string) {
	m.AddSyntaxError(&SyntaxError{Line: field.Line, Column: field.Column, Msg: message})
}

func (m *BinaryModel) resolvePacket(packet *Packet) {
	packet.FieldMap = make(map[string]*Field, len(packet.Fields))
	packet.MatchFields = make(map[string][]MatchPair)
	packet.LengthField = nil
	for _, field := range packet.Fields {
		if _, exists := packet.FieldMap[field.Name]; exists {
			m.fieldError(field, "Duplicate field "+field.Name+" in packet "+packet.Name)
			continue
		}
		switch attr := field.Attr.(type) {
		case *ObjectFieldAttribute:
			if attr.IsIner {
				m.resolvePacket(attr.RefPacket)
			} else if ref, ok := m.PacketsMap[attr.PacketName]; ok {
				attr.RefPacket = ref
			} else {
				m.fieldError(field, "Unknown packet type "+attr.PacketName+" for field "+field.Name)
			}
		case *MatchFieldAttribute:
			m.resolveMatch(packet, field, attr)
		case *CheckSumFieldAttribute:
			m.validateChecksum(field, attr)
		case *LengthFieldAttribute:
			switch {
			case !packet.IsRoot:
				m.fieldError(field, "LengthOfField can only be declared in the root packet")
			case packet.LengthField != nil:
				m.fieldError(field, "Duplicate LengthOfField declaration")
			case attr.TargetField == nil:
				m.fieldError(field, "Missing @lengthOf target")
			case attr.TargetField.Name == field.Name || packet.FieldMap[attr.TargetField.Name] != nil:
				m.fieldError(field, "@lengthOf must refer to a following field: "+attr.TargetField.Name)
			default:
				packet.LengthField = field
			}
		}
		packet.FieldMap[field.Name] = field
	}

	// A length prefix refers forward, so link it after collecting the fields.
	if length := packet.LengthField; length != nil {
		attr := length.Attr.(*LengthFieldAttribute)
		target, ok := packet.FieldMap[attr.TargetField.Name]
		if !ok {
			m.fieldError(length, "Unknown @lengthOf target "+attr.TargetField.Name)
			return
		}
		if _, ok := integerLimits[attr.GetType()]; !ok {
			m.fieldError(length, "@lengthOf requires an integer length field")
			return
		}
		attr.LengthType = attr.GetType()
		attr.TargetField = target
		length.LenAttr = &LengthOfAttribute{LengthField: length}
		target.LenAttr = attr
	}
}

// The bundled checksum services return a specific integer type. Custom
// services can choose their own integer width.
func (m *BinaryModel) validateChecksum(field *Field, attr *CheckSumFieldAttribute) {
	if _, ok := integerLimits[attr.GetType()]; !ok {
		m.fieldError(field, "@calculatedFrom requires an integer checksum field")
		return
	}
	algorithm := strings.Trim(attr.CheckSumType, `"`)
	var required string
	switch algorithm {
	case "CRC16":
		required = "u16"
	case "CRC32", "SSE_BIN":
		required = "u32"
	case "SZSE_BIN":
		required = "i32"
	default:
		return
	}
	if attr.GetType() != required {
		m.fieldError(field, algorithm+" requires "+required+" for checksum field "+field.Name)
	}
}
