package model

import (
	"math"
	"strings"
)

// Scalar describes a fixed-width DSL primitive. Size is measured in bytes.
type Scalar struct {
	Name string
	Size int
	Kind ScalarKind
}

type ScalarKind uint8

const (
	ScalarSigned ScalarKind = iota + 1
	ScalarUnsigned
	ScalarFloat
	ScalarChar
)

// ScalarOf accepts short and long DSL spellings. Non-scalars return the zero value.
func ScalarOf(name string) Scalar {
	switch strings.ToLower(name) {
	case "i8", "int8":
		return Scalar{"i8", 1, ScalarSigned}
	case "i16", "int16":
		return Scalar{"i16", 2, ScalarSigned}
	case "i32", "int32":
		return Scalar{"i32", 4, ScalarSigned}
	case "i64", "int64":
		return Scalar{"i64", 8, ScalarSigned}
	case "u8", "uint8":
		return Scalar{"u8", 1, ScalarUnsigned}
	case "u16", "uint16":
		return Scalar{"u16", 2, ScalarUnsigned}
	case "u32", "uint32":
		return Scalar{"u32", 4, ScalarUnsigned}
	case "u64", "uint64":
		return Scalar{"u64", 8, ScalarUnsigned}
	case "f32", "float32":
		return Scalar{"f32", 4, ScalarFloat}
	case "f64", "float64":
		return Scalar{"f64", 8, ScalarFloat}
	case "char":
		return Scalar{"char", 1, ScalarChar}
	default:
		return Scalar{}
	}
}

func (s Scalar) IsInteger() bool {
	return s.Kind == ScalarSigned || s.Kind == ScalarUnsigned
}

// Match keys are non-negative decimal values. A char matches its byte value,
// but is not an integer type for length fields or checksums.
func (s Scalar) matchLimit() (uint64, bool) {
	bits := s.Size * 8
	switch s.Kind {
	case ScalarSigned:
		bits--
	case ScalarUnsigned, ScalarChar:
	default:
		return 0, false
	}
	return uint64(math.MaxUint64) >> (64 - bits), true
}

func getBasicType(name string) string {
	if s := ScalarOf(name); s.Name != "" {
		return s.Name
	}
	switch strings.ToLower(name) {
	case "string", "char[]":
		return "string"
	default:
		return name
	}
}
