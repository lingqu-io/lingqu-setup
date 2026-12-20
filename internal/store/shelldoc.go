package store

import "strings"

// shellMark starts every line this program switched off in a startup file. The
// colon does nothing in sh, bash, zsh and fish alike; without it, commenting
// out the only line of an if block or a function would be a syntax error.
const shellMark = ": # lingqu-setup: "

// shellDoc treats whole lines as keys.
type shellDoc struct{ src string }

func (d *shellDoc) bytes() []byte { return []byte(d.src) }

func (d *shellDoc) swap(from, to string) bool {
	lines := strings.SplitAfter(d.src, "\n")
	found := false
	for i, line := range lines {
		text := strings.TrimRight(line, "\r\n")
		if text == from {
			lines[i] = to + line[len(text):]
			found = true
		}
	}
	d.src = strings.Join(lines, "")
	return found
}

func (d *shellDoc) get(key string) (string, bool) {
	for line := range strings.Lines(d.src) {
		if strings.TrimRight(line, "\r\n") == key {
			return key, true
		}
	}
	return "", false
}

// set brings a switched-off line back. A line the user has since deleted
// stays deleted.
func (d *shellDoc) set(key, _ string) error {
	d.swap(shellMark+key, key)
	return nil
}

func (d *shellDoc) del(key string) error {
	d.swap(key, shellMark+key)
	return nil
}

// rawDoc is a file written as a whole.
type rawDoc struct {
	data    []byte
	present bool
}

func (d *rawDoc) bytes() []byte             { return d.data }
func (d *rawDoc) get(string) (string, bool) { return string(d.data), d.present }
func (d *rawDoc) set(_, raw string) error   { d.data, d.present = []byte(raw), true; return nil }
func (d *rawDoc) del(string) error          { d.data, d.present = nil, false; return nil }
