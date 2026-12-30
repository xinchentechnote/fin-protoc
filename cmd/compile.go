package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/xinchentechnote/fin-protoc/internal/codegen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/cgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/cppgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/gogen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/javagen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/luagen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/pygen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/rustgen"
	"github.com/xinchentechnote/fin-protoc/internal/codegen/ziggen"
	"github.com/xinchentechnote/fin-protoc/internal/model"
	"github.com/xinchentechnote/fin-protoc/internal/parser"
)

type compileTarget struct {
	key, name, flag, short string
	newGenerator           func(*model.BinaryModel) codegen.Generator
}

// Keep the command-line flags and their generator in the same declaration.
func target[G codegen.Generator](key, name, flag, short string, newGenerator func(*model.BinaryModel) G) compileTarget {
	return compileTarget{key, name, flag, short, func(m *model.BinaryModel) codegen.Generator {
		return newGenerator(m)
	}}
}

var compileTargets = []compileTarget{
	target("lua", "Lua", "lua_output", "l", luagen.New),
	target("rust", "Rust", "rs_output", "r", rustgen.New),
	target("go", "Go", "go_output", "g", gogen.New),
	target("java", "Java", "java_output", "j", javagen.New),
	target("python", "Python", "py_output", "p", pygen.New),
	target("cpp", "C++", "cpp_output", "c", cppgen.New),
	target("zig", "Zig", "zig_output", "z", ziggen.New),
	target("c", "C", "c_output", "C", cgen.New),
}

// Compile DSL to code in various target languages
func Compile(input string, outputs map[string]string) error {
	binModel, err := parser.ParseFile(input)
	if err != nil {
		return fmt.Errorf("failed to parse file: %w", err)
	}

	if len(binModel.SyntaxErrors) > 0 {
		var diagnostics strings.Builder
		fmt.Fprintf(&diagnostics, "found %d syntax errors", len(binModel.SyntaxErrors))
		for _, issue := range binModel.SyntaxErrors {
			fmt.Fprintf(&diagnostics, "\n%s:%d:%d: %s", input, issue.Line, issue.Column, issue.Msg)
		}
		return errors.New(diagnostics.String())
	}

	// A target-specific error (for example, colliding inline types) must
	// not leave a mix of old and new files for other languages.
	type generatedFiles struct {
		lang, path string
		files      map[string][]byte
	}
	var outputsToWrite []generatedFiles
	for _, target := range compileTargets {
		path := outputs[target.key]
		if path == "" {
			continue
		}
		codeMap, err := target.newGenerator(binModel).Generate()
		if err != nil {
			return fmt.Errorf("%s: failed to generate %s code: %w", input, target.name, err)
		}
		outputsToWrite = append(outputsToWrite, generatedFiles{target.name, path, codeMap})
	}
	for _, output := range outputsToWrite {
		if err := writeGeneratedFiles(output.path, output.files); err != nil {
			return fmt.Errorf("write error for %s: %w", output.lang, err)
		}
	}
	return nil
}

func newCompileCommand() *cobra.Command {
	var input string
	paths := make([]string, len(compileTargets))
	cmd := &cobra.Command{
		Use:   "compile",
		Short: "Compile DSL into multiple target languages",
		RunE: func(cmd *cobra.Command, args []string) error {
			outputs := make(map[string]string, len(compileTargets))
			for i, target := range compileTargets {
				outputs[target.key] = paths[i]
			}
			return Compile(input, outputs)
		},
	}
	cmd.Flags().StringVarP(&input, "file", "f", "", "Path to the DSL file")
	for i, target := range compileTargets {
		cmd.Flags().StringVarP(&paths[i], target.flag, target.short, "", target.name+" output path")
	}
	return cmd
}

func init() {
	rootCmd.AddCommand(newCompileCommand())
}
