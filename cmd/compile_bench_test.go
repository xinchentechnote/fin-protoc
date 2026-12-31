package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xinchentechnote/fin-protoc/internal/model"
	"github.com/xinchentechnote/fin-protoc/internal/parser"
)

func benchmarkModel(b *testing.B) *model.BinaryModel {
	b.Helper()
	m, err := parser.ParseFile(filepath.Join("..", "internal", "parser", "testdata", "grammar_full.dsl"))
	if err != nil {
		b.Fatal(err)
	}
	if len(m.SyntaxErrors) != 0 {
		b.Fatal(m.SyntaxErrors)
	}
	return m
}

// BenchmarkGenerate measures all registered generators without parsing or disk I/O.
func BenchmarkGenerate(b *testing.B) {
	m := benchmarkModel(b)
	b.ReportAllocs()
	for b.Loop() {
		for _, target := range compileTargets {
			if _, err := target.newGenerator(m).Generate(); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// BenchmarkPublish includes path validation, staging and replacement. Alternate
// equally sized payloads to keep each iteration's change set identical.
func BenchmarkPublish(b *testing.B) {
	m := benchmarkModel(b)
	for _, scenario := range []string{"unchanged", "one", "all"} {
		b.Run(scenario, func(b *testing.B) {
			dir := b.TempDir()
			var outputs []generatedFiles
			for _, target := range compileTargets {
				files, err := target.newGenerator(m).Generate()
				if err != nil {
					b.Fatal(err)
				}
				outputs = append(outputs, generatedFiles{target.name, filepath.Join(dir, target.key), files})
			}
			plan, err := planOutputs("", outputs)
			if err != nil {
				b.Fatal(err)
			}
			if err := publishFiles(plan, os.Rename); err != nil {
				b.Fatal(err)
			}
			changed := plan
			switch scenario {
			case "unchanged":
				changed = nil
			case "one":
				changed = plan[:1]
			}
			writes := 0
			replace := func(from, to string) error {
				writes++
				return os.Rename(from, to)
			}
			b.ReportAllocs()
			for b.Loop() {
				for _, file := range changed {
					file.content[len(file.content)-1] ^= 1
				}
				batch, err := planOutputs("", outputs)
				if err != nil {
					b.Fatal(err)
				}
				if err := publishFiles(batch, replace); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(writes)/float64(b.N), "writes/op")
		})
	}
}
