// Package indent formats multiline text for the DSL formatter and code generators.
package indent

import "strings"

// Line indents a block by four spaces and appends a newline.
func Line(s string) string {
	return Block(s) + "\n"
}

// Block indents a block by four spaces.
func Block(s string) string {
	return Spaces(s, 4)
}

// Spaces prefixes every line, including empty lines, with the requested spaces.
func Spaces(s string, spaces int) string {
	prefix := strings.Repeat(" ", spaces)
	return prefix + strings.ReplaceAll(s, "\n", "\n"+prefix)
}
