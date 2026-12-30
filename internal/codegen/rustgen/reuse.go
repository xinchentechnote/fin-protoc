package rustgen

import (
	"fmt"
	"strings"

	"github.com/iancoleman/strcase"
	"github.com/xinchentechnote/fin-protoc/internal/codegen"
	"github.com/xinchentechnote/fin-protoc/internal/indent"
	"github.com/xinchentechnote/fin-protoc/internal/model"
)

func (g Generator) generateDynamicStringIntoHelperCode() string {
	return `#[inline]
fn get_string_field_into<L: LengthPrefix>(
    buf: &mut Bytes,
    value: &mut String,
    little_endian: bool,
) -> Option<()> {
    let len = L::read(buf, little_endian)?;
    if buf.remaining() < len {
        return None;
    }
    let bytes = buf.copy_to_bytes(len);
    let text = std::str::from_utf8(&bytes).ok()?;
    value.clear();
    value.push_str(text);
    Some(())
}
`
}

func (g Generator) hasReusableDynamicString(pkt *model.Packet) bool {
	if g.canGenerateBorrowed(pkt) {
		for _, f := range pkt.Fields {
			if _, ok := f.Attr.(*model.DynamicStringFieldAttribute); ok {
				return true
			}
		}
	}
	for _, f := range pkt.Fields {
		if object, ok := f.Attr.(*model.ObjectFieldAttribute); ok && object.IsIner {
			if g.hasReusableDynamicString(object.RefPacket) {
				return true
			}
		}
	}
	return false
}

func (g Generator) hasReusableFixedString(pkt *model.Packet) bool {
	if g.canGenerateBorrowed(pkt) {
		for _, f := range pkt.Fields {
			if _, ok := f.Attr.(*model.FixedStringFieldAttribute); ok {
				return true
			}
		}
	}
	for _, f := range pkt.Fields {
		if object, ok := f.Attr.(*model.ObjectFieldAttribute); ok && object.IsIner {
			if g.hasReusableFixedString(object.RefPacket) {
				return true
			}
		}
	}
	return false
}

func (g Generator) generateDecodeIntoCode(pkt *model.Packet) string {
	if !g.canGenerateBorrowed(pkt) {
		return ""
	}
	structName := strcase.ToCamel(pkt.Name)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("impl %s {\n", structName))
	b.WriteString(indent.Line("/// Decodes into an existing value, reusing owned string capacity."))
	b.WriteString(indent.Line("///"))
	b.WriteString(indent.Line("/// If decoding fails, `out` may have been partially updated. Only use it"))
	b.WriteString(indent.Line("/// after this method returns `Some(())`."))
	b.WriteString(indent.Line("#[inline]"))
	if len(pkt.Fields) == 0 {
		b.WriteString(indent.Line("pub fn decode_into(_buf: &mut Bytes, _out: &mut Self) -> Option<()> {"))
	} else {
		b.WriteString(indent.Line("pub fn decode_into(buf: &mut Bytes, out: &mut Self) -> Option<()> {"))
	}
	for _, f := range pkt.Fields {
		b.WriteString(indent.Line(indent.Block(g.decodeIntoField(structName, f))))
	}
	b.WriteString(indent.Line(indent.Block("Some(())")))
	b.WriteString(indent.Line("}"))
	b.WriteString("}\n")
	return b.String()
}

func (g Generator) decodeIntoField(parentName string, f *model.Field) string {
	name := g.getFieldName(f)
	padding := g.GetPadding(f)
	switch attr := f.Attr.(type) {
	case *model.FixedStringFieldAttribute:
		return fmt.Sprintf("get_fixed_string_field_into(buf, &mut out.%s, %d, b%s, %t)?;", name, attr.Length, padding.PadChar, padding.PadLeft)
	case *model.DynamicStringFieldAttribute:
		return fmt.Sprintf("get_string_field_into::<%s>(buf, &mut out.%s, %t)?;", g.GetConfig().StringLenPrefixLenType, name, g.GetConfig().LittleEndian)
	case *model.MatchFieldAttribute:
		return g.decodeIntoMatchField(parentName, f, attr)
	case *model.ObjectFieldAttribute:
		return fmt.Sprintf("%s::decode_into(buf, &mut out.%s)?;", strcase.ToCamel(attr.RefPacket.Name), name)
	}

	if read := g.scalarRead(f.GetType()); read != "" {
		return fmt.Sprintf("out.%s = %s;", name, read)
	}
	return fmt.Sprintf("// unknown type for decode_into: %s", f.GetType())
}

func (g Generator) decodeIntoMatchField(parentName string, f *model.Field, match *model.MatchFieldAttribute) string {
	matchKey := "out." + g.getFieldName(match.MatchKeyField)
	if len(match.MatchPairs) > 0 && codegen.IsStringLiteral(match.MatchPairs[0].Key) {
		matchKey += ".as_str()"
	}
	fieldName := g.getFieldName(f)
	enumName := parentName + f.Name + "Enum"
	var b strings.Builder
	b.WriteString(fmt.Sprintf("match %s {\n", matchKey))
	for _, pair := range match.MatchPairs {
		childName := strcase.ToCamel(pair.Value)
		b.WriteString(indent.Line(fmt.Sprintf("%s => match &mut out.%s {", rustMatchLiteral(match.MatchKeyField, pair.Key), fieldName)))
		b.WriteString(indent.Line(indent.Block(fmt.Sprintf("%s::%s(value) => %s::decode_into(buf, value)?,", enumName, pair.Value, childName))))
		b.WriteString(indent.Line(indent.Block(fmt.Sprintf("slot => *slot = %s::%s(%s::decode(buf)?),", enumName, pair.Value, childName))))
		b.WriteString(indent.Line("},"))
	}
	b.WriteString(indent.Line("_ => return None,"))
	b.WriteString("}")
	return b.String()
}
