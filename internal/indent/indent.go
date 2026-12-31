// Package indent formats multiline text for the DSL formatter and code generators.
package indent

import "strings"

// Line indents a block by four spaces and appends a newline.
func Line(s string) string {
	return format(s, "    ", "\n")
}

// WriteLine appends a block at the given four-space indentation depth and
// adds a newline. It writes directly into the caller's existing buffer.
func WriteLine(b *strings.Builder, depth int, s string) {
	writeBlock(b, s, strings.Repeat(" ", 4*depth))
	b.WriteByte('\n')
}

// Block indents a block by four spaces.
func Block(s string) string {
	return format(s, "    ", "")
}

// Spaces prefixes every line, including empty lines, with the requested spaces.
func Spaces(s string, spaces int) string {
	return format(s, strings.Repeat(" ", spaces), "")
}

func format(s, prefix, suffix string) string {
	if prefix == "" {
		return s + suffix
	}
	breaks := strings.Count(s, "\n")
	if breaks == 0 {
		return prefix + s + suffix
	}

	var b strings.Builder
	b.Grow(len(s) + (breaks+1)*len(prefix) + len(suffix))
	writeBlock(&b, s, prefix)
	b.WriteString(suffix)
	return b.String()
}

func writeBlock(b *strings.Builder, s, prefix string) {
	for {
		b.WriteString(prefix)
		line, rest, more := strings.Cut(s, "\n")
		b.WriteString(line)
		if !more {
			return
		}
		b.WriteByte('\n')
		s = rest
	}
}
