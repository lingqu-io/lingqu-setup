package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// wrapped breaks text to width and keeps its own line breaks and indentation.
// Chinese text breaks between any two characters, but punctuation does not
// start a line.
func wrapped(text string, width int) []string {
	if text == "" {
		return nil
	}
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
		current := indent
		flush := func() {
			out = append(out, strings.TrimRight(current, " "))
			current = indent
		}
		for _, unit := range units(line[len(indent):]) {
			size := ansi.StringWidth(strings.TrimRight(unit, " "))
			if ansi.StringWidth(current)+size > width && strings.TrimSpace(current) != "" {
				flush()
			}
			for ansi.StringWidth(current)+ansi.StringWidth(strings.TrimRight(unit, " ")) > width {
				head := ansi.Truncate(unit, max(1, width-ansi.StringWidth(current)), "")
				if head == "" {
					break
				}
				current += head
				unit = unit[len(head):]
				flush()
			}
			current += unit
		}
		flush()
	}
	return out
}

// units splits a line into pieces that stay together: a word or one Chinese
// character, each with the spaces and punctuation that follow it.
func units(line string) []string {
	var out []string
	previous := ' '
	for _, r := range line {
		wide := func(r rune) bool { return ansi.StringWidth(string(r)) > 1 }
		joins := r == ' ' || strings.ContainsRune("，。、；：？！）」", r) || strings.ContainsRune("（「", previous) ||
			previous != ' ' && !wide(previous) && !wide(r)
		if joins && len(out) > 0 {
			out[len(out)-1] += string(r)
		} else {
			out = append(out, string(r))
		}
		previous = r
	}
	return out
}
