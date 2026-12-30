package parser

import (
	"fmt"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	gen "github.com/xinchentechnote/fin-protoc/internal/grammar"
	"github.com/xinchentechnote/fin-protoc/internal/indent"
)

// FormatPacketDsl formats the packet DSL string.
func FormatPacketDsl(dsl string) (string, error) {
	parser, stream, err := NewPacketDslParserByContent(dsl)
	if err != nil {
		return dsl, err
	}
	tree, err := parseDocument(parser)
	if err != nil {
		return dsl, err
	}
	formatter := NewPacketDslFormattor(stream)
	draft := strings.Trim(tree.Accept(formatter).(string), "\n")
	return checkFormattedTokens(dsl, stream.GetAllTokens(), draft)
}

// Formatting may change whitespace and supply optional match commas, but it
// must never lose a token (including a hidden comment). Use the original text
// of multiline literals since indenting a block also indents embedded lines.
func checkFormattedTokens(original string, tokens []antlr.Token, draft string) (string, error) {
	input := antlr.NewInputStream(draft)
	lexer := gen.NewPacketDslLexer(input)
	listener := NewSyntaxErrorListener()
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(listener)

	var result strings.Builder
	start := 0
	for i, src := range tokens {
		dst := lexer.NextToken()
		if dst.GetTokenType() == gen.PacketDslParserCOMMA && src.GetTokenType() != gen.PacketDslParserCOMMA &&
			i > 0 && tokens[i-1].GetTokenType() == gen.PacketDslParserIDENTIFIER {
			dst = lexer.NextToken()
		}
		if listener.HasErrors() || dst.GetTokenType() != src.GetTokenType() {
			return original, fmt.Errorf("cannot preserve token at line %d:%d", src.GetLine(), src.GetColumn())
		}
		if dst.GetText() == src.GetText() {
			continue
		}
		switch src.GetTokenType() {
		case gen.PacketDslParserSTRING_LITERAL, gen.PacketDslParserSTRING:
			result.WriteString(input.GetText(start, dst.GetStart()-1))
			result.WriteString(src.GetText())
			start = dst.GetStop() + 1
		default:
			return original, fmt.Errorf("cannot preserve token at line %d:%d", src.GetLine(), src.GetColumn())
		}
	}
	if start == 0 {
		return draft, nil
	}
	result.WriteString(input.GetText(start, input.Size()-1))
	return result.String(), nil
}

// NewPacketDslFormattor creates a new instance of PacketDslFormattor.
func NewPacketDslFormattor(tokenStream *antlr.CommonTokenStream) *PacketDslFormattor {
	return &PacketDslFormattor{
		BasePacketDslVisitor: &gen.BasePacketDslVisitor{},
		tokenStream:          tokenStream,
		lineComments:         make(map[antlr.Token]struct{}),
	}
}

// PacketDslFormattor is a visitor for formatting packet DSL.
type PacketDslFormattor struct {
	*gen.BasePacketDslVisitor
	tokenStream  *antlr.CommonTokenStream
	lineComments map[antlr.Token]struct{}
}

func (v *PacketDslFormattor) getHiddenLeft(token antlr.Token) string {
	hidden := v.tokenStream.GetHiddenTokensToLeft(token.GetTokenIndex(), antlr.TokenHiddenChannel)
	if hidden == nil {
		return ""
	}
	var sb strings.Builder
	for _, t := range hidden {
		if t.GetTokenType() == gen.PacketDslParserLINE_COMMENT {
			if _, ok := v.lineComments[t]; ok {
				continue
			}
			v.lineComments[t] = struct{}{}
			sb.WriteString(t.GetText())
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

func (v *PacketDslFormattor) getHiddenRightAtSameLine(token antlr.Token) string {
	hidden := v.tokenStream.GetHiddenTokensToRight(token.GetTokenIndex(), antlr.TokenHiddenChannel)
	if hidden == nil {
		return ""
	}
	var sb strings.Builder
	for _, t := range hidden {
		if t.GetTokenType() == gen.PacketDslParserLINE_COMMENT {
			if _, ok := v.lineComments[t]; ok {
				continue
			}
			if t.GetLine() != token.GetLine() {
				continue
			}
			v.lineComments[t] = struct{}{}
			sb.WriteString(" ")
			sb.WriteString(t.GetText())
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

// VisitPacket overrides the default implementation for protocol definitions.
func (v *PacketDslFormattor) VisitPacket(ctx *gen.PacketContext) interface{} {
	var blocks []string
	for _, child := range ctx.GetChildren() {
		switch c := child.(type) {
		case *gen.PacketDefinitionContext:
			blocks = append(blocks, v.VisitPacketDefinition(c).(string))
		case *gen.MetaDataDefinitionContext:
			blocks = append(blocks, v.VisitMetaDataDefinition(c).(string))
		case *gen.OptionDefinitionContext:
			blocks = append(blocks, v.VisitOptionDefinition(c).(string))
		}
	}
	if trailing := v.getHiddenLeft(ctx.EOF().GetSymbol()); trailing != "" {
		blocks = append(blocks, trailing)
	}
	return strings.Join(blocks, "\n\n")
}

// Comments just before a closing brace have no following declaration.
func (v *PacketDslFormattor) closingComments(brace antlr.Token) string {
	if comments := v.getHiddenLeft(brace); comments != "" {
		return indent.Line(strings.TrimSuffix(comments, "\n"))
	}
	return ""
}

// VisitPacketDefinition overrides the default implementation for packet definitions.
func (v *PacketDslFormattor) VisitPacketDefinition(ctx *gen.PacketDefinitionContext) interface{} {
	var formattedDsl strings.Builder
	formattedDsl.WriteString(v.getHiddenLeft(ctx.GetStart()))
	if ctx.ROOT() != nil {
		formattedDsl.WriteString("root ")
	}

	// packet key world and name
	formattedDsl.WriteString("packet ")
	formattedDsl.WriteString(ctx.IDENTIFIER().GetText())
	formattedDsl.WriteString(" {\n")

	// iterate over all field definitions
	for _, fieldCtx := range ctx.AllFieldDefinitionWithAttribute() {
		if fc, ok := fieldCtx.(*gen.FieldDefinitionWithAttributeContext); ok {
			formatted := v.VisitFieldDefinitionWithAttribute(fc).(string)
			formattedDsl.WriteString(indent.Line(formatted))
		}
	}

	formattedDsl.WriteString(v.closingComments(ctx.GetStop()))
	formattedDsl.WriteString("}")
	formattedDsl.WriteString(v.getHiddenRightAtSameLine(ctx.GetStop()))
	return formattedDsl.String()
}

// VisitFieldDefinitionWithAttribute overrides the default implementation for field definitions with attributes.
func (v *PacketDslFormattor) VisitFieldDefinitionWithAttribute(ctx *gen.FieldDefinitionWithAttributeContext) interface{} {
	var formattedDsl strings.Builder
	if len(ctx.AllFieldAttribute()) > 0 {
		for _, fieldAttr := range ctx.AllFieldAttribute() {
			formattedDsl.WriteString(v.getHiddenLeft(fieldAttr.GetStart()))
			switch {
			case fieldAttr.CalculatedFromAttribute() != nil:
				formattedDsl.WriteString(v.VisitCalculatedFromAttribute(fieldAttr.CalculatedFromAttribute().(*gen.CalculatedFromAttributeContext)).(string))
			case fieldAttr.LengthOfAttribute() != nil:
				formattedDsl.WriteString(v.VisitLengthOfAttribute(fieldAttr.LengthOfAttribute().(*gen.LengthOfAttributeContext)).(string))
			case fieldAttr.PaddingAttribute() != nil:
				formattedDsl.WriteString(v.VisitPaddingAttribute(fieldAttr.PaddingAttribute().(*gen.PaddingAttributeContext)).(string))
			case fieldAttr.TagAttribute() != nil:
				tagValue := fieldAttr.TagAttribute().(*gen.TagAttributeContext).DIGITS().GetText()
				formattedDsl.WriteString(fmt.Sprintf("@tag(%s)", tagValue))
			default:
				formattedDsl.WriteString(fieldAttr.GetText())
			}
			formattedDsl.WriteString(v.getHiddenRightAtSameLine(fieldAttr.GetStop()))
			formattedDsl.WriteString("\n")
		}
	}
	formattedDsl.WriteString(v.VisitFieldDefinition(ctx.FieldDefinition()).(string))
	return formattedDsl.String()
}

// VisitLengthOfAttribute formats lengthOf attribute
func (v *PacketDslFormattor) VisitLengthOfAttribute(ctx *gen.LengthOfAttributeContext) interface{} {
	return fmt.Sprintf("@lengthOf(%s)", ctx.GetFrom().GetText())
}

// VisitCalculatedFromAttribute formats calculatedFrom attribute
func (v *PacketDslFormattor) VisitCalculatedFromAttribute(ctx *gen.CalculatedFromAttributeContext) interface{} {
	return fmt.Sprintf("@calculatedFrom(%s)", ctx.GetFrom().GetText())
}

// VisitPaddingAttribute formats padding attribute
func (v *PacketDslFormattor) VisitPaddingAttribute(ctx *gen.PaddingAttributeContext) interface{} {
	return ctx.GetText()
}

// VisitOptionDefinition overrides the default implementation for option definitions.
func (v *PacketDslFormattor) VisitOptionDefinition(ctx *gen.OptionDefinitionContext) interface{} {
	var formattedDsl strings.Builder
	formattedDsl.WriteString(v.getHiddenLeft(ctx.GetStart()))
	// format options
	formattedDsl.WriteString("options {\n")
	for _, decl := range ctx.AllOptionDeclaration() {
		if d, ok := decl.(*gen.OptionDeclarationContext); ok {
			formattedDsl.WriteString(indent.Line(v.VisitOptionDeclaration(d).(string)))
		}
	}
	formattedDsl.WriteString(v.closingComments(ctx.GetStop()))
	formattedDsl.WriteString("}")
	formattedDsl.WriteString(v.getHiddenRightAtSameLine(ctx.GetStop()))
	return formattedDsl.String()
}

// VisitOptionDeclaration overrides the default implementation for option declarations.
func (v *PacketDslFormattor) VisitOptionDeclaration(ctx *gen.OptionDeclarationContext) interface{} {
	var formattedDsl strings.Builder
	formattedDsl.WriteString(v.getHiddenLeft(ctx.GetStart()))
	optionName := ctx.IDENTIFIER().GetText()
	optionValue := ctx.Value().GetText()
	formattedDsl.WriteString(fmt.Sprintf("%s = %s", optionName, optionValue))
	if ctx.SEMICOLON() != nil {
		formattedDsl.WriteString(";")
	}
	formattedDsl.WriteString(v.getHiddenRightAtSameLine(ctx.GetStop()))
	return formattedDsl.String()
}

// VisitFieldDefinition overrides the default implementation for field definitions.
func (v *PacketDslFormattor) VisitFieldDefinition(ctx interface{}) interface{} {
	var b strings.Builder
	b.WriteString(v.getHiddenLeft(ctx.(antlr.ParserRuleContext).GetStart()))
	switch c := ctx.(type) {
	case *gen.ObjectFieldContext:
		field := ""
		if c.REPEAT() != nil {
			field = "repeat "
		}
		field += c.GetFtype().GetText()
		if c.GetFname() != nil {
			field += " " + c.GetFname().GetText()
		}
		if c.STRING_LITERAL() != nil {
			field += " " + c.STRING_LITERAL().GetText()
		}
		b.WriteString(field + ",")
	case *gen.InerObjectFieldContext:
		b.WriteString(v.VisitInerObjectField(c).(string))
	case *gen.LengthFieldContext:
		b.WriteString(v.VisitLengthFieldDeclaration(c.LengthFieldDeclaration().(*gen.LengthFieldDeclarationContext)).(string))
	case *gen.CheckSumFieldContext:
		b.WriteString(v.VisitCheckSumFieldDeclaration(c.CheckSumFieldDeclaration().(*gen.CheckSumFieldDeclarationContext)).(string))
	case *gen.MetaFieldContext:
		repeat := ""
		if c.REPEAT() != nil {
			repeat = "repeat "
		}
		b.WriteString(repeat + v.VisitMetaDataDeclaration(c.MetaDataDeclaration().(*gen.MetaDataDeclarationContext)).(string))
	case *gen.MatchFieldContext:
		code := v.VisitMatchFieldDeclaration(c.MatchFieldDeclaration().(*gen.MatchFieldDeclarationContext)).(string)
		if (ctx.(*gen.MatchFieldContext)).COMMA() != nil {
			code += ","
		}
		b.WriteString(code)
	default:
		return "error"
	}
	b.WriteString(v.getHiddenRightAtSameLine(ctx.(antlr.ParserRuleContext).GetStop()))
	return b.String()
}

// VisitInerObjectField overrides the default implementation for inner object fields.
func (v *PacketDslFormattor) VisitInerObjectField(ctx *gen.InerObjectFieldContext) interface{} {
	var formattedDsl strings.Builder
	inerObjectDeclaration := ctx.InerObjectDeclaration()
	if ctx.REPEAT() != nil {
		formattedDsl.WriteString("repeat ")
	}
	if nil != inerObjectDeclaration.IDENTIFIER() {
		formattedDsl.WriteString(inerObjectDeclaration.IDENTIFIER().GetText() + " ")
	}
	formattedDsl.WriteString("{\n")

	// iterate over all field definitions
	for _, decl := range inerObjectDeclaration.AllFieldDefinition() {
		result := v.VisitFieldDefinition(decl).(string)
		formattedDsl.WriteString(indent.Line(result))
	}

	formattedDsl.WriteString(v.closingComments(inerObjectDeclaration.GetStop()))
	formattedDsl.WriteString("},")
	return formattedDsl.String()
}

// VisitMetaDataDefinition overrides the default implementation for metadata definitions.
func (v *PacketDslFormattor) VisitMetaDataDefinition(ctx *gen.MetaDataDefinitionContext) interface{} {
	var formattedDsl strings.Builder
	formattedDsl.WriteString(v.getHiddenLeft(ctx.GetStart()))
	metaName := ctx.IDENTIFIER().GetText()
	formattedDsl.WriteString(fmt.Sprintf("MetaData %s {\n", metaName))

	for _, decl := range ctx.GetChildren() {
		switch c := decl.(type) {
		case *gen.RefMetaDataDeclarationContext, *gen.MetaDataDeclarationContext:
			rule := c.(antlr.ParserRuleContext)
			result := v.getHiddenLeft(rule.GetStart()) + rule.Accept(v).(string) + v.getHiddenRightAtSameLine(rule.GetStop())
			formattedDsl.WriteString(indent.Line(result))
		default:
			continue
		}
	}

	formattedDsl.WriteString(v.closingComments(ctx.GetStop()))
	formattedDsl.WriteString("}")
	formattedDsl.WriteString(v.getHiddenRightAtSameLine(ctx.GetStop()))
	return formattedDsl.String()
}

// VisitLengthFieldDeclaration format lengthof field
func (v *PacketDslFormattor) VisitLengthFieldDeclaration(ctx *gen.LengthFieldDeclarationContext) interface{} {
	desc := ""
	if ctx.STRING_LITERAL() != nil {
		desc = " " + ctx.STRING_LITERAL().GetText()
	}
	typ := ""
	if ctx.Type_() != nil {
		typ = ctx.Type_().GetText() + " "
	}
	lengthOfAttribute := ctx.LengthOfAttribute()
	return fmt.Sprintf("%s%s @lengthOf(%s)%s,", typ, ctx.GetName().GetText(), lengthOfAttribute.GetFrom().GetText(), desc)
}

// VisitCheckSumFieldDeclaration format check sum field
func (v *PacketDslFormattor) VisitCheckSumFieldDeclaration(ctx *gen.CheckSumFieldDeclarationContext) interface{} {
	desc := ""
	if ctx.STRING_LITERAL() != nil {
		desc = " " + ctx.STRING_LITERAL().GetText()
	}
	typ := ""
	if ctx.Type_() != nil {
		typ = ctx.Type_().GetText() + " "
	}
	checkSumAttribute := ctx.CalculatedFromAttribute()
	return fmt.Sprintf("%s%s @calculatedFrom(%s)%s,", typ, ctx.GetName().GetText(), checkSumAttribute.GetFrom().GetText(), desc)
}

// VisitMetaDataDeclaration for visiting metadata declarations.
func (v *PacketDslFormattor) VisitMetaDataDeclaration(ctx *gen.MetaDataDeclarationContext) interface{} {
	var formattedDsl strings.Builder
	typeName := ""
	if ctx.Type_() != nil {
		typeName = ctx.Type_().GetText()
	}
	fieldName := ctx.GetName().GetText()
	description := ""
	if ctx.STRING_LITERAL() != nil {
		description = ctx.STRING_LITERAL().GetText()
	}

	formattedDsl.WriteString(strings.TrimSpace(fmt.Sprintf("%s %s %s", typeName, fieldName, description)))
	if ctx.COMMA() != nil {
		formattedDsl.WriteString(",")
	}
	return formattedDsl.String()
}

// VisitRefMetaDataDeclaration for visiting referenced metadata declarations.
func (v *PacketDslFormattor) VisitRefMetaDataDeclaration(ctx *gen.RefMetaDataDeclarationContext) interface{} {
	var formattedDsl strings.Builder
	typeName := ctx.GetTyp().GetText()
	fieldName := ctx.GetName().GetText()
	description := ""
	if ctx.STRING_LITERAL() != nil {
		description = " " + ctx.STRING_LITERAL().GetText()
	}

	formattedDsl.WriteString(strings.TrimSpace(fmt.Sprintf("%s %s%s", typeName, fieldName, description)))
	if ctx.COMMA() != nil {
		formattedDsl.WriteString(",")
	}
	return formattedDsl.String()
}

// VisitMatchFieldDeclaration for visiting match fields.
func (v *PacketDslFormattor) VisitMatchFieldDeclaration(ctx *gen.MatchFieldDeclarationContext) interface{} {
	matchKey := ctx.GetMatchKey().GetText()
	matchName := ctx.GetMatchName().GetText()
	var formattedDsl strings.Builder
	formattedDsl.WriteString(fmt.Sprintf("match %s as %s {\n", matchKey, matchName))
	for _, pairCtx := range ctx.AllMatchPair() {
		lineComment := strings.TrimRight(v.getHiddenLeft(pairCtx.GetStart()), "\n")
		if lineComment != "" {
			formattedDsl.WriteString(indent.Line(lineComment))
		}
		key := ""
		switch {
		case pairCtx.STRING() != nil:
			key = pairCtx.STRING().GetText()
		case pairCtx.DIGITS() != nil:
			key = pairCtx.DIGITS().GetText()
		case pairCtx.List() != nil:
			items := []string{}
			for _, item := range matchKeys(pairCtx) {
				items = append(items, item.GetText())
			}
			key = formatStringList(items, 5)
		}

		value := pairCtx.IDENTIFIER().GetText() + "," + v.getHiddenRightAtSameLine(pairCtx.GetStop())
		formattedDsl.WriteString(indent.Line(fmt.Sprintf("%s : %s", key, value)))
	}
	formattedDsl.WriteString(v.closingComments(ctx.GetStop()))
	formattedDsl.WriteString("}")
	return formattedDsl.String()
}

func formatStringList(values []string, itemsPerLine int) string {
	var b strings.Builder
	if len(values) <= itemsPerLine {
		b.WriteString(strings.Join(values, ", "))
		return "[" + b.String() + "]"
	}
	for idx, value := range values {
		if idx != 0 && idx%itemsPerLine == 0 {
			b.WriteString("\n")
		}
		b.WriteString(value)
		if idx != len(values)-1 {
			b.WriteString(",")
			if (idx+1)%itemsPerLine != 0 {
				b.WriteString(" ")
			}
		}
	}
	return "[\n" + indent.Line(b.String()) + "]"
}
