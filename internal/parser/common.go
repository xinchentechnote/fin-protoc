package parser

import (
	"bytes"
	"fmt"
	"os"
	filepathpkg "path/filepath"
	"strings"
	"text/template"
	"unicode/utf8"

	"github.com/antlr4-go/antlr/v4"
	gen "github.com/xinchentechnote/fin-protoc/internal/grammar"
	"github.com/xinchentechnote/fin-protoc/internal/model"
)

// SyntaxErrorListener implements antlr.ErrorListener to collect syntax errors
type SyntaxErrorListener struct {
	Errors []model.SyntaxError
}

// NewSyntaxErrorListener creates a new SyntaxErrorListener
func NewSyntaxErrorListener() *SyntaxErrorListener {
	return &SyntaxErrorListener{
		Errors: make([]model.SyntaxError, 0),
	}
}

// ReportAmbiguity implements antlr.ErrorListener
func (s *SyntaxErrorListener) ReportAmbiguity(recognizer antlr.Parser, dfa *antlr.DFA, startIndex int, stopIndex int, exact bool, ambigAlts *antlr.BitSet, configs *antlr.ATNConfigSet) {
	// Typically you might want to ignore this in production parsers
	// but you could log it if needed
}

// ReportAttemptingFullContext implements antlr.ErrorListener
func (s *SyntaxErrorListener) ReportAttemptingFullContext(recognizer antlr.Parser, dfa *antlr.DFA, startIndex int, stopIndex int, conflictingAlts *antlr.BitSet, configs *antlr.ATNConfigSet) {
	// Typically you might want to ignore this in production parsers
}

// ReportContextSensitivity implements antlr.ErrorListener
func (s *SyntaxErrorListener) ReportContextSensitivity(recognizer antlr.Parser, dfa *antlr.DFA, startIndex int, stopIndex int, prediction int, configs *antlr.ATNConfigSet) {
	// Typically you might want to ignore this in production parsers
}

// SyntaxError implements antlr.ErrorListener
func (s *SyntaxErrorListener) SyntaxError(recognizer antlr.Recognizer, offendingSymbol interface{}, line int, column int, msg string, e antlr.RecognitionException) {
	s.Errors = append(s.Errors, model.SyntaxError{
		Line:            line,
		Column:          column,
		Msg:             msg,
		OffendingSymbol: offendingSymbol,
	})
}

// HasErrors returns true if any syntax errors were collected
func (s *SyntaxErrorListener) HasErrors() bool {
	return len(s.Errors) > 0
}

// Error returns a formatted string containing all syntax errors
func (s *SyntaxErrorListener) Error() string {
	if !s.HasErrors() {
		return ""
	}

	var builder strings.Builder
	for _, err := range s.Errors {
		builder.WriteString(fmt.Sprintf("line %d:%d %s\n", err.Line, err.Column, err.Msg))
	}
	return builder.String()
}

// AddIndent4ln adds 4-space indent and a newline (similar to fmt.Println)
func AddIndent4ln(s string) string {
	return AddIndent4(s) + "\n"
}

// AddIndent4 add 4 Indent bydefault
func AddIndent4(s string) string {
	return AddIndent(s, 4)
}

// AddIndent add Indent
func AddIndent(s string, spaces int) string {
	indent := strings.Repeat(" ", spaces)
	return indent + strings.ReplaceAll(s, "\n", "\n"+indent)
}

// ReadFileToString reads the content of a file and returns it as a string.
func ReadFileToString(filename string) (string, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// NewPacketDslParserByFile creates a new PacketDslParser instance from a file.
func NewPacketDslParserByFile(filename string) (*gen.PacketDslParser, *antlr.CommonTokenStream, error) {
	data, err := ReadFileToString(filename)
	if err != nil {
		return nil, nil, fmt.Errorf("could not read file: %v", err)
	}
	return NewPacketDslParserByContent(data)
}

// NewPacketDslParserByContent creates a new PacketDslParser instance from a string.
func NewPacketDslParserByContent(data string) (*gen.PacketDslParser, *antlr.CommonTokenStream, error) {
	if !utf8.ValidString(data) {
		return nil, nil, fmt.Errorf("DSL input is not valid UTF-8")
	}
	input := antlr.NewInputStream(data)

	lexer := gen.NewPacketDslLexer(input)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	parser := gen.NewPacketDslParser(stream)
	return parser, stream, nil
}

// parseDocument rejects recovery by either ANTLR stage before a visitor can
// generate code or write a formatted prefix back to disk.
func parseDocument(parser *gen.PacketDslParser) (gen.IPacketContext, error) {
	listener := NewSyntaxErrorListener()
	lexer := parser.GetTokenStream().GetTokenSource().(antlr.Lexer)
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(listener)
	parser.RemoveErrorListeners()
	parser.AddErrorListener(listener)
	tree := parser.Packet()
	if listener.HasErrors() {
		return nil, fmt.Errorf("syntax errors found: %s", strings.TrimSpace(listener.Error()))
	}
	return tree, nil
}

// RenderToString render tmpl
func RenderToString(tmpl string, lang string, data interface{}) (string, error) {
	t := template.Must(template.New(lang).Parse(tmpl))

	var buf bytes.Buffer
	err := t.Execute(&buf, data) // Directly pass data instead of wrapping it
	if err != nil {
		return "", fmt.Errorf("template execution failed: %w", err)
	}

	return buf.String(), nil
}

// WriteCodeToFile write code to file
func WriteCodeToFile(path string, codeMap map[string][]byte) error {
	for name, datas := range codeMap {
		filepath := path + "/" + name
		dir := filepathpkg.Dir(filepath)
		err := os.MkdirAll(dir, 0755)
		if nil != err {
			return fmt.Errorf("create directory fail:%w", err)
		}
		f, err := os.Create(filepath)
		if nil != err {
			return fmt.Errorf("create file fail:%w", err)
		}
		defer func() {
			if f != nil {
				_ = f.Close()
			}
		}()

		_, err = f.Write(datas)
		if nil != err {
			_ = f.Close()
			_ = os.Remove(filepath)
			return fmt.Errorf("write file fail:%w", err)
		}

		if err = f.Close(); nil != err {
			return fmt.Errorf("close file fail:%w", err)
		}
		f = nil
		fmt.Println("Generated code for packet:", filepath)
	}
	return nil
}
