package store

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// tomlDoc edits TOML text in place. A key is either a top-level name
// ("model") whose value is a TOML literal, or "[a.b]": the table a.b with all
// its subtables, whose value is that source text, headers included.
type tomlDoc struct {
	bom     bool
	src     string
	newline string
}

// statement is one top-level piece of the file: a table header or a
// key/value pair, as offsets into the source.
type statement struct {
	start, end int      // whole lines, trailing comment and newline included
	header     []string // path of a table header; nil for a pair
	name       []string // path of the pair's key
	valStart   int
	valEnd     int
	table      []string // the table a pair belongs to
}

func newTOMLDoc(src []byte) (*tomlDoc, error) {
	d := &tomlDoc{newline: "\n"}
	if bytes.HasPrefix(src, utf8BOM) {
		d.bom, src = true, src[len(utf8BOM):]
	}
	d.src = string(src)
	if strings.Contains(d.src, "\r\n") {
		d.newline = "\r\n"
	}
	if _, err := tomlMeaning(src); err != nil {
		return nil, fmt.Errorf("not valid TOML: %w", err)
	}
	if _, err := d.statements(); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *tomlDoc) bytes() []byte {
	if d.bom {
		return append(bytes.Clone(utf8BOM), d.src...)
	}
	return []byte(d.src)
}

var errTOMLLayout = errors.New("this TOML layout is not supported")

// keyPath parses a dotted key by letting the TOML parser read it.
func keyPath(text string) ([]string, error) {
	var m map[string]any
	if err := toml.Unmarshal([]byte(text+" = 0"), &m); err != nil {
		return nil, errTOMLLayout
	}
	var path []string
	for {
		if len(m) != 1 {
			return nil, errTOMLLayout
		}
		for k, v := range m {
			path = append(path, k)
			next, ok := v.(map[string]any)
			if !ok {
				return path, nil
			}
			m = next
		}
	}
}

// tomlString returns the offset just past the string that starts at i.
func tomlString(s string, i int) int {
	quote := s[i : i+1]
	if triple := strings.Repeat(quote, 3); strings.HasPrefix(s[i:], triple) {
		for j := i + 3; j < len(s); j++ {
			if quote == `"` && s[j] == '\\' {
				j++
				continue
			}
			if strings.HasPrefix(s[j:], triple) {
				// Up to two quotes may sit right before the closing three.
				for j += 3; j < len(s) && s[j:j+1] == quote; j++ {
				}
				return j
			}
		}
		return len(s)
	}
	for j := i + 1; j < len(s) && s[j] != '\n'; j++ {
		if quote == `"` && s[j] == '\\' {
			j++
			continue
		}
		if s[j:j+1] == quote {
			return j + 1
		}
	}
	return len(s)
}

// until scans from i for any byte of stop outside strings, comments and
// brackets.
func until(s string, i int, stop string) int {
	depth := 0
	for i < len(s) {
		c := s[i]
		switch {
		case depth == 0 && strings.IndexByte(stop, c) >= 0:
			return i
		case c == '"' || c == '\'':
			i = tomlString(s, i)
			continue
		case c == '#':
			if n := strings.IndexByte(s[i:], '\n'); n >= 0 {
				i += n
			} else {
				i = len(s)
			}
			continue
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
		}
		i++
	}
	return i
}

func lineEnd(s string, i int) int {
	if n := strings.IndexByte(s[i:], '\n'); n >= 0 {
		return i + n + 1
	}
	return len(s)
}

func (d *tomlDoc) statements() ([]statement, error) {
	s := d.src
	var list []statement
	var table []string
	for i := 0; i < len(s); {
		start := i
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i == len(s) || s[i] == '\n' || s[i] == '\r' || s[i] == '#' {
			i = lineEnd(s, i)
			continue
		}
		st := statement{start: start}
		if s[i] == '[' {
			open := i + 1
			if strings.HasPrefix(s[i:], "[[") {
				open++
			}
			end := until(s, open, "]")
			path, err := keyPath(s[open:end])
			if err != nil {
				return nil, err
			}
			st.header, table = path, path
			i = lineEnd(s, end)
		} else {
			eq := until(s, i, "=\n")
			if eq == len(s) || s[eq] != '=' {
				return nil, errTOMLLayout
			}
			path, err := keyPath(s[i:eq])
			if err != nil {
				return nil, err
			}
			st.name, st.table = path, table
			st.valStart = eq + 1
			for st.valStart < len(s) && (s[st.valStart] == ' ' || s[st.valStart] == '\t') {
				st.valStart++
			}
			end := until(s, st.valStart, "#\r\n")
			st.valEnd = st.valStart + len(strings.TrimRight(s[st.valStart:end], " \t"))
			i = lineEnd(s, end)
		}
		st.end = i
		list = append(list, st)
	}
	return list, nil
}

func tableKey(key string) ([]string, bool) {
	if inner, ok := strings.CutPrefix(key, "["); ok {
		return strings.Split(strings.TrimSuffix(inner, "]"), "."), true
	}
	return nil, false
}

func hasPrefix(path, prefix []string) bool {
	if len(path) < len(prefix) {
		return false
	}
	for i := range prefix {
		if path[i] != prefix[i] {
			return false
		}
	}
	return true
}

// blocks returns the source ranges of a table and its subtables. A range runs
// to the next header, leaving comments that introduce that header alone.
func (d *tomlDoc) blocks(table []string) [][2]int {
	list, _ := d.statements()
	var out [][2]int
	for i, st := range list {
		if st.header == nil || !hasPrefix(st.header, table) {
			continue
		}
		end := st.end
		for _, next := range list[i+1:] {
			if next.header != nil {
				break
			}
			end = next.end
		}
		if n := len(out); n > 0 && strings.TrimSpace(d.src[out[n-1][1]:st.start]) == "" {
			out[n-1][1] = end
			continue
		}
		out = append(out, [2]int{st.start, end})
	}
	return out
}

func (d *tomlDoc) top(name string) *statement {
	list, _ := d.statements()
	for _, st := range list {
		if st.header != nil {
			return nil
		}
		if len(st.name) == 1 && st.name[0] == name {
			return &st
		}
	}
	return nil
}

func (d *tomlDoc) get(key string) (string, bool) {
	if table, ok := tableKey(key); ok {
		var text strings.Builder
		for _, b := range d.blocks(table) {
			text.WriteString(d.src[b[0]:b[1]])
		}
		return text.String(), text.Len() > 0
	}
	st := d.top(key)
	if st == nil {
		return "", false
	}
	return d.src[st.valStart:st.valEnd], true
}

func (d *tomlDoc) set(key, raw string) error {
	if table, ok := tableKey(key); ok {
		raw = strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\n", d.newline)
		if found := d.blocks(table); len(found) > 0 {
			for i := len(found) - 1; i > 0; i-- {
				d.src = d.src[:found[i][0]] + d.src[found[i][1]:]
			}
			d.src = d.src[:found[0][0]] + raw + d.src[found[0][1]:]
			return nil
		}
		switch {
		case d.src == "" || strings.HasSuffix(d.src, d.newline+d.newline):
		case strings.HasSuffix(d.src, "\n"):
			d.src += d.newline
		default:
			d.src += d.newline + d.newline
		}
		d.src += raw
		return nil
	}
	if st := d.top(key); st != nil {
		d.src = d.src[:st.valStart] + raw + d.src[st.valEnd:]
		return nil
	}
	line := key + " = " + raw + d.newline
	list, _ := d.statements()
	at := 0
	for _, st := range list {
		if st.header != nil {
			break
		}
		at = st.end
	}
	if at == 0 && len(list) > 0 {
		line += d.newline
	}
	if at > 0 && d.src[at-1] != '\n' {
		line = d.newline + line
	}
	d.src = d.src[:at] + line + d.src[at:]
	return nil
}

func (d *tomlDoc) del(key string) error {
	if table, ok := tableKey(key); ok {
		found := d.blocks(table)
		for i := len(found) - 1; i >= 0; i-- {
			d.src = d.src[:found[i][0]] + d.src[found[i][1]:]
		}
		return nil
	}
	if st := d.top(key); st != nil {
		d.src = d.src[:st.start] + d.src[st.end:]
	}
	return nil
}

func tomlMeaning(src []byte) (map[string]any, error) {
	out := map[string]any{}
	err := toml.Unmarshal(bytes.TrimPrefix(src, utf8BOM), &out)
	return out, err
}
