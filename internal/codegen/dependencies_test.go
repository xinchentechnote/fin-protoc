package codegen_test

import (
	"go/build"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The CLI composes the parser and backends. Only tests need to import both.
func TestProductionPackageBoundaries(t *testing.T) {
	const internal = "github.com/xinchentechnote/fin-protoc/internal/"
	const generators = internal + "codegen"
	files, err := filepath.Glob("*/generator.go")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	dirs := []string{".", "../parser"}
	for _, file := range files {
		dirs = append(dirs, filepath.Dir(file))
	}
	for _, dir := range dirs {
		t.Run(dir, func(t *testing.T) {
			pkg, err := build.Default.ImportDir(dir, 0)
			require.NoError(t, err)
			// Imports excludes both in-package and external test files.
			for _, dep := range pkg.Imports {
				switch {
				case dep == internal+"testutil":
					t.Errorf("%s imports test helpers", pkg.Name)
				case strings.HasPrefix(dep, generators+"/"):
					t.Errorf("%s depends on a language backend %s", pkg.Name, dep)
				case dir == "../parser":
					require.NotEqual(t, generators, dep)
				case dep == internal+"parser", dep == internal+"grammar", strings.HasPrefix(dep, "github.com/antlr4-go/"):
					t.Errorf("%s imports the parsing layer %s", pkg.Name, dep)
				}
			}
		})
	}
}
