// Package indent formats multiline text for the DSL formatter and code generators.
package indent

import "strings"

// Line indents a block by four spaces and appends a newline.
func Line(s string) string {
	return format(s, "    ", "\n")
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
	for line := range strings.SplitSeq(s, "\n") {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(prefix)
		b.WriteString(line)
	}
	b.WriteString(suffix)
	return b.String()
}
