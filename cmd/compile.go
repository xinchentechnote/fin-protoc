package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/xinchentechnote/fin-protoc/internal/model"
	"github.com/xinchentechnote/fin-protoc/internal/parser"
)

var (
	luaOutput  string
	rsOutput   string
	goOutput   string
	javaOutput string
	pyOutput   string
	cppOutput  string
	zigOutput  string
	cOutput    string
)

// Compile DSL to code in various target languages
func Compile(input string, outputs map[string]string) error {
	result, err := parser.ParseFile(input)
	if err != nil {
		return fmt.Errorf("failed to parse file: %w", err)
	}

	binModel := result.(*model.BinaryModel)
	if len(binModel.SyntaxErrors) > 0 {
		var diagnostics strings.Builder
		fmt.Fprintf(&diagnostics, "found %d syntax errors", len(binModel.SyntaxErrors))
		for _, issue := range binModel.SyntaxErrors {
			fmt.Fprintf(&diagnostics, "\n%s:%d:%d: %s", input, issue.Line, issue.Column, issue.Msg)
		}
		return errors.New(diagnostics.String())
	}

	generators := []struct {
		lang, path string
		gen        parser.Generator
	}{
		{"Lua", outputs["lua"], parser.NewLuaWspGenerator(binModel)},
		{"Rust", outputs["rust"], parser.NewRustGenerator(binModel)},
		{"Go", outputs["go"], parser.NewGoGenerator(binModel)},
		{"Java", outputs["java"], parser.NewJavaGenerator(binModel)},
		{"Python", outputs["python"], parser.NewPythonGenerator(binModel)},
		{"C++", outputs["cpp"], parser.NewCppGenerator(binModel)},
		{"Zig", outputs["zig"], parser.NewZigGenerator(binModel)},
		{"C", outputs["c"], parser.NewCGenerator(binModel)},
	}

	// A target-specific error (for example, colliding inline types) must
	// not leave a mix of old and new files for other languages.
	type generatedFiles struct {
		lang, path string
		files      map[string][]byte
	}
	var outputsToWrite []generatedFiles
	for _, g := range generators {
		if g.path == "" {
			continue
		}
		codeMap, err := g.gen.Generate(binModel)
		if err != nil {
			return fmt.Errorf("%s: failed to generate %s code: %w", input, g.lang, err)
		}
		outputsToWrite = append(outputsToWrite, generatedFiles{g.lang, g.path, codeMap})
	}
	for _, output := range outputsToWrite {
		if err := parser.WriteCodeToFile(output.path, output.files); err != nil {
			return fmt.Errorf("write error for %s: %w", output.lang, err)
		}
	}
	return nil
}

var compileCmd = &cobra.Command{
	Use:   "compile",
	Short: "Compile DSL into multiple target languages",
	RunE: func(cmd *cobra.Command, args []string) error {
		outputs := map[string]string{
			"lua":    luaOutput,
			"rust":   rsOutput,
			"go":     goOutput,
			"java":   javaOutput,
			"python": pyOutput,
			"cpp":    cppOutput,
			"zig":    zigOutput,
			"c":      cOutput,
		}
		return Compile(file, outputs)
	},
}

func init() {
	compileCmd.Flags().StringVarP(&file, "file", "f", "", "Path to the DSL file")
	compileCmd.Flags().StringVarP(&rsOutput, "rs_output", "r", "", "Rust output path")
	compileCmd.Flags().StringVarP(&luaOutput, "lua_output", "l", "", "Lua output path")
	compileCmd.Flags().StringVarP(&javaOutput, "java_output", "j", "", "Java output path")
	compileCmd.Flags().StringVarP(&goOutput, "go_output", "g", "", "Go output path")
	compileCmd.Flags().StringVarP(&cppOutput, "cpp_output", "c", "", "C++ output path")
	compileCmd.Flags().StringVarP(&pyOutput, "py_output", "p", "", "Python output path")
	compileCmd.Flags().StringVarP(&zigOutput, "zig_output", "z", "", "Zig output path")
	compileCmd.Flags().StringVarP(&cOutput, "c_output", "C", "", "C output path")
	rootCmd.AddCommand(compileCmd)
}
