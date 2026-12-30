package parser

import (
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	gen "github.com/xinchentechnote/fin-protoc/internal/grammar"
	"github.com/xinchentechnote/fin-protoc/internal/model"
)

// ParseFile parses a complete DSL file and builds its binary model.
func ParseFile(filename string) (*model.BinaryModel, error) {
	// Create a new parser by reading the file
	parser, _, err := NewPacketDslParserByFile(filename)
	if err != nil {
		return nil, err
	}
	tree, err := parseDocument(parser)
	if err != nil {
		return nil, err
	}
	visitor := NewPacketDslVisitor()
	tree.Accept(visitor)
	return visitor.BinModel, nil
}

// PacketDslVisitorImpl visits parse tree nodes and constructs model.Packet and model.Field.
type PacketDslVisitorImpl struct {
	*gen.BasePacketDslVisitor
	BinModel *model.BinaryModel
}

// NewPacketDslVisitor returns a new PacketDslVisitorImpl.
func NewPacketDslVisitor() *PacketDslVisitorImpl {
	return &PacketDslVisitorImpl{
		BasePacketDslVisitor: &gen.BasePacketDslVisitor{},
		BinModel:             model.NewBinaryModel(),
	}
}

func description(node antlr.TerminalNode) string {
	if node == nil {
		return ""
	}
	return node.GetText()
}

func (v *PacketDslVisitorImpl) fieldAttribute(ctx *gen.MetaDataDeclarationContext) model.FieldAttribute {
	var attr model.FieldAttribute
	if ctx.Type_().BasicType() != nil {
		attr = &model.BasicFieldAttribute{
			Type: ctx.Type_().GetText(),
		}
	} else if ctx.Type_().FixedString() != nil {
		size, err := strconv.Atoi(ctx.Type_().FixedString().DIGITS().GetText())
		if err != nil {
			v.report(ctx.GetStart(), "Fixed string length out of range")
		}
		if strings.Contains(ctx.Type_().GetText(), "zchar") {
			attr = &model.FixedStringFieldAttribute{
				Length:  size,
				Padding: &model.Padding{PadChar: "'\x00'", PadLeft: false},
			}
		} else {
			attr = &model.FixedStringFieldAttribute{
				Length: size,
			}
		}
	} else if ctx.Type_().DynamicString() != nil {
		attr = &model.DynamicStringFieldAttribute{}
	}
	return attr
}

func (v *PacketDslVisitorImpl) report(token antlr.Token, msg string) {
	v.BinModel.AddSyntaxError(&model.SyntaxError{Line: token.GetLine(), Column: token.GetColumn(), Msg: msg})
}

func (v *PacketDslVisitorImpl) metaDataDeclarationToMetaData(ctx *gen.MetaDataDeclarationContext) model.MetaData {
	return model.MetaData{
		Name:        ctx.GetName().GetText(),
		Attr:        v.fieldAttribute(ctx),
		Description: description(ctx.STRING_LITERAL()),
		Line:        ctx.GetStart().GetLine(),
		Column:      ctx.GetStart().GetColumn(),
	}
}

// VisitPacket builds a model from the declarations in the document.
func (v *PacketDslVisitorImpl) VisitPacket(ctx *gen.PacketContext) interface{} {

	// MetaData map
	for _, metadataDefinition := range ctx.AllMetaDataDefinition() {
		for _, decl := range metadataDefinition.GetChildren() {
			switch c := decl.(type) {
			case *gen.RefMetaDataDeclarationContext:
				if result, ok := v.VisitRefMetaDataDeclaration(c).(model.MetaData); ok {
					v.BinModel.AddMetaData(result)
				}
			case *gen.MetaDataDeclarationContext:
				result := v.metaDataDeclarationToMetaData(c)
				v.BinModel.AddMetaData(result)
			default:
				continue
			}
		}
	}

	// Options map
	for _, optionDefinition := range ctx.AllOptionDefinition() {
		for _, option := range optionDefinition.AllOptionDeclaration() {
			name := option.IDENTIFIER().GetText()
			value := option.Value().GetText()
			if option.Value().STRING() != nil {
				value = strings.Trim(value, "\"")
			}
			if name == model.FixedStringPadChar && value == "'\\x00'" {
				value = "'\x00'"
			}
			// Store option in the map
			v.BinModel.AddOption(name, value, option.GetStart().GetLine(), option.GetStart().GetColumn())
		}
	}

	for _, def := range ctx.AllPacketDefinition() {
		packet := def.Accept(v).(*model.Packet)
		v.BinModel.AddPacket(packet) // Store in PacketMap
	}
	v.BinModel.ResolveDependencies()
	return v.BinModel
}

// VisitPacketDefinition collects fields. References are linked only after all
// packet definitions have been registered.
func (v *PacketDslVisitorImpl) VisitPacketDefinition(ctx *gen.PacketDefinitionContext) interface{} {
	packet := &model.Packet{
		Name:   ctx.IDENTIFIER().GetText(),
		IsRoot: ctx.ROOT() != nil,
		Line:   ctx.GetStart().GetLine(),
		Column: ctx.GetStart().GetColumn(),
	}
	for _, field := range ctx.AllFieldDefinitionWithAttribute() {
		if f, ok := field.Accept(v).(*model.Field); ok {
			packet.Fields = append(packet.Fields, f)
		}
	}
	return packet
}

// VisitFieldDefinitionWithAttribute visit field definition with attribute
func (v *PacketDslVisitorImpl) VisitFieldDefinitionWithAttribute(ctx *gen.FieldDefinitionWithAttributeContext) interface{} {

	f, ok := v.VisitFieldDefinition(ctx.FieldDefinition()).(*model.Field)
	if !ok {
		return nil
	}
	// Track explicit annotations separately from defaults (zchar has padding
	// even without an annotation, and zero is an explicit tag value).
	var hasPadding, hasTag bool
	for _, fieldAttr := range ctx.AllFieldAttribute() {
		switch {
		case fieldAttr.CalculatedFromAttribute() != nil || fieldAttr.LengthOfAttribute() != nil:
			v.applyComputedAttribute(f, fieldAttr)
		case fieldAttr.PaddingAttribute() != nil:
			if hasPadding {
				v.report(fieldAttr.GetStart(), "Duplicate padding attribute for field "+f.Name)
				continue
			}
			hasPadding = true
			fixed, ok := f.Attr.(*model.FixedStringFieldAttribute)
			if !ok {
				v.report(fieldAttr.GetStart(), fieldAttr.PaddingAttribute().PADDING_ATTR().GetText()+" requires a fixed-length string")
				continue
			}
			padChar := "' '"
			if fieldAttr.PaddingAttribute().PADDING_CHAR() != nil {
				padChar = fieldAttr.PaddingAttribute().PADDING_CHAR().GetText()
			}
			if padChar == "'\\x00'" {
				padChar = "'\x00'"
			}
			fixed.Padding = &model.Padding{
				PadChar: padChar,
				PadLeft: strings.Contains(fieldAttr.PaddingAttribute().PADDING_ATTR().GetText(), "left"),
			}
		case fieldAttr.TagAttribute() != nil:
			if hasTag {
				v.report(fieldAttr.GetStart(), "Duplicate @tag for field "+f.Name)
				continue
			}
			hasTag = true
			tagValue := fieldAttr.TagAttribute().DIGITS().GetText()
			tagInt, err := strconv.Atoi(tagValue)
			if err != nil {
				v.report(fieldAttr.GetStart(), "Tag value out of range")
				continue
			}
			f.Tag = tagInt
		}
	}
	return f
}

// A suffix has already been parsed when we apply prefix attributes. Treat
// both spellings alike and never silently replace a previous computation.
func (v *PacketDslVisitorImpl) applyComputedAttribute(f *model.Field, attr gen.IFieldAttributeContext) {
	var previous string
	switch f.Attr.(type) {
	case *model.LengthFieldAttribute:
		previous = "@lengthOf"
	case *model.CheckSumFieldAttribute:
		previous = "@calculatedFrom"
	}
	length := attr.LengthOfAttribute()
	if previous != "" {
		current := "@calculatedFrom"
		if length != nil {
			current = "@lengthOf"
		}
		if previous == current {
			v.report(attr.GetStart(), "Duplicate "+previous)
		} else {
			v.report(attr.GetStart(), "Conflicting computed field attributes: @lengthOf and @calculatedFrom")
		}
		return
	}
	if _, ok := f.Attr.(*model.BasicFieldAttribute); !ok || f.IsRepeat {
		v.report(attr.GetStart(), attr.GetText()+" requires a scalar numeric field")
		return
	}
	if length != nil {
		f.Attr = &model.LengthFieldAttribute{
			TargetField: &model.Field{Name: length.GetFrom().GetText()},
			LengthType:  f.GetType(),
		}
	} else {
		f.Attr = &model.CheckSumFieldAttribute{
			Type:         f.GetType(),
			CheckSumType: attr.CalculatedFromAttribute().GetFrom().GetText(),
		}
	}
}

// VisitFieldDefinition dispatches to specific handlers based on field type.
func (v *PacketDslVisitorImpl) VisitFieldDefinition(ctx gen.IFieldDefinitionContext) interface{} {
	switch c := ctx.(type) {
	// Basic object field: REPEAT? IDENTIFIER
	case *gen.ObjectFieldContext:
		typ := c.GetFtype().GetText()
		name := typ
		if c.GetFname() != nil {
			name = c.GetFname().GetText()
		}
		var attr model.FieldAttribute
		if meta, ok := v.BinModel.MetaDataMap[typ]; ok {
			attr = meta.NewFieldAttribute()
		} else {
			attr = &model.ObjectFieldAttribute{
				IsIner:     false,
				PacketName: typ,
			}
		}
		return &model.Field{
			Name:     name,
			Attr:     attr,
			IsRepeat: c.REPEAT() != nil,
			Line:     c.GetStart().GetLine(),
			Column:   c.GetStart().GetColumn(),
		}

	// Nested object field: REPEAT? IDENTIFIER '{' fieldDefinition+ '}'
	case *gen.InerObjectFieldContext:
		return v.VisitInerObjectField(c)
	case *gen.LengthFieldContext:
		return v.VisitLengthFieldDeclaration(c.LengthFieldDeclaration().(*gen.LengthFieldDeclarationContext))
	case *gen.CheckSumFieldContext:
		return v.VisitCheckSumFieldDeclaration(c.CheckSumFieldDeclaration().(*gen.CheckSumFieldDeclarationContext))
	// Metadata field: REPEAT? metaDataDeclaration
	case *gen.MetaFieldContext:
		mctx := c.MetaDataDeclaration().(*gen.MetaDataDeclarationContext)
		fld := v.metaDataDeclarationToField(mctx).(*model.Field)
		if c.REPEAT() != nil {
			fld.IsRepeat = true
		}
		return fld

	// Match field: match IDENTIFIER '{' matchPair+ '}'
	case *gen.MatchFieldContext:
		return v.VisitMatchFieldDeclaration(c.MatchFieldDeclaration().(*gen.MatchFieldDeclarationContext))
	default:
		v.report(ctx.GetStart(), "Unexpected field definition type")
	}
	return nil
}

// A suffix declaration can omit its type when the field name denotes
// metadata. An explicit type always wins over a same-named definition.
func (v *PacketDslVisitorImpl) computedFieldType(name string, typ gen.ITypeContext) string {
	if typ != nil {
		return typ.GetText()
	}
	if meta, ok := v.BinModel.MetaDataMap[name]; ok {
		return meta.Attr.GetType()
	}
	return ""
}

// VisitLengthFieldDeclaration parse lengthof field
func (v *PacketDslVisitorImpl) VisitLengthFieldDeclaration(ctx *gen.LengthFieldDeclarationContext) interface{} {
	desc := description(ctx.STRING_LITERAL())
	name := ctx.GetName().GetText()
	typ := v.computedFieldType(name, ctx.Type_())
	return &model.Field{
		Name:     name,
		IsRepeat: false,
		Attr: &model.LengthFieldAttribute{
			TargetField: &model.Field{Name: ctx.LengthOfAttribute().GetFrom().GetText()},
			LengthType:  typ,
		},
		Doc:    desc,
		Line:   ctx.GetStart().GetLine(),
		Column: ctx.GetStart().GetColumn(),
	}
}

// VisitCheckSumFieldDeclaration parse check sum field
func (v *PacketDslVisitorImpl) VisitCheckSumFieldDeclaration(ctx *gen.CheckSumFieldDeclarationContext) interface{} {
	desc := description(ctx.STRING_LITERAL())
	name := ctx.GetName().GetText()
	typ := v.computedFieldType(name, ctx.Type_())
	return &model.Field{
		Name:     name,
		IsRepeat: false,
		Attr: &model.CheckSumFieldAttribute{
			Type:         typ,
			CheckSumType: ctx.CalculatedFromAttribute().GetFrom().GetText(),
		},
		Doc:    desc,
		Line:   ctx.GetStart().GetLine(),
		Column: ctx.GetStart().GetColumn(),
	}
}

// VisitInerObjectField handles a nested object declaration and returns model.Field.
func (v *PacketDslVisitorImpl) VisitInerObjectField(ctx *gen.InerObjectFieldContext) interface{} {
	decl := ctx.InerObjectDeclaration()
	name := decl.IDENTIFIER().GetText()
	var subFields []*model.Field
	// Iterate all sub-field definitions inside the nested object
	for _, fctx := range decl.AllFieldDefinition() {
		fld := v.VisitFieldDefinition(fctx)
		if fld == nil {
			continue
		}
		f := fld.(*model.Field)
		subFields = append(subFields, f)
	}
	// Construct nested Packet model
	p := model.Packet{
		Name:   name,
		IsRoot: false,
		Fields: subFields,
		Line:   ctx.GetStart().GetLine(),
		Column: ctx.GetStart().GetColumn(),
	}
	return &model.Field{
		Name:     name,
		IsRepeat: ctx.REPEAT() != nil,
		Attr: &model.ObjectFieldAttribute{
			IsIner:     true,
			RefPacket:  &p,
			PacketName: p.Name,
		},
		Line:   ctx.GetStart().GetLine(),
		Column: ctx.GetStart().GetColumn(),
	}
}

func (v *PacketDslVisitorImpl) metaDataDeclarationToField(ctx *gen.MetaDataDeclarationContext) interface{} {
	// Field name
	name := ctx.GetName().GetText()
	attr := v.fieldAttribute(ctx)
	// Extract documentation string if present, by removing backticks
	var doc string
	if ctx.STRING_LITERAL() != nil {
		raw := ctx.STRING_LITERAL().GetText()
		doc = raw[1 : len(raw)-1]
	}
	return &model.Field{
		Name:     name,
		Attr:     attr,
		IsRepeat: false,
		Doc:      doc,
		Line:     ctx.GetStart().GetLine(),
		Column:   ctx.GetStart().GetColumn(),
	}
}

// VisitMatchFieldDeclaration handles match fields: match IDENTIFIER '{' matchPair+ '}'.
func (v *PacketDslVisitorImpl) VisitMatchFieldDeclaration(ctx *gen.MatchFieldDeclarationContext) interface{} {
	matchKey := ctx.GetMatchKey().GetText()
	matchName := ctx.GetMatchName().GetText()
	var pairs []model.MatchPair
	for _, pairCtx := range ctx.AllMatchPair() {
		mp := pairCtx.Accept(v).([]model.MatchPair)
		pairs = append(pairs, mp...)
	}
	return &model.Field{
		Name:     matchName,
		Line:     ctx.GetStart().GetLine(),
		Column:   ctx.GetStart().GetColumn(),
		IsRepeat: false,
		Attr: &model.MatchFieldAttribute{
			MatchKeyField: &model.Field{Name: matchKey},
			MatchPairs:    pairs,
		},
	}
}

// VisitMatchPair handles an individual match key-value: (DIGITS|STRING|list) ':' IDENTIFIER
func (v *PacketDslVisitorImpl) VisitMatchPair(ctx *gen.MatchPairContext) interface{} {
	var pairs []model.MatchPair
	for _, token := range matchKeys(ctx) {
		pairs = append(pairs, model.MatchPair{
			Key: token.GetText(), Value: ctx.IDENTIFIER().GetText(),
			Line: token.GetLine(), Column: token.GetColumn(),
		})
	}
	return pairs
}

// matchKeys preserves source order, including mixed digit and string lists.
func matchKeys(ctx gen.IMatchPairContext) []antlr.Token {
	if ctx.List() == nil {
		return []antlr.Token{ctx.GetStart()}
	}
	var keys []antlr.Token
	for _, item := range ctx.List().GetChildren() {
		if node, ok := item.(antlr.TerminalNode); ok {
			switch node.GetSymbol().GetTokenType() {
			case gen.PacketDslParserDIGITS, gen.PacketDslParserSTRING:
				keys = append(keys, node.GetSymbol())
			}
		}
	}
	return keys
}

// VisitRefMetaDataDeclaration aliases an earlier metadata definition.
func (v *PacketDslVisitorImpl) VisitRefMetaDataDeclaration(ctx *gen.RefMetaDataDeclarationContext) interface{} {
	typ := ctx.GetTyp()
	meta, ok := v.BinModel.MetaDataMap[typ.GetText()]
	if !ok {
		v.report(typ, "Unknown metadata type "+typ.GetText())
		return nil
	}
	return model.MetaData{
		Name:        ctx.GetName().GetText(),
		Attr:        meta.Attr,
		Description: description(ctx.STRING_LITERAL()),
		Line:        ctx.GetStart().GetLine(),
		Column:      ctx.GetStart().GetColumn(),
	}
}
