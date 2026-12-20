package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// doc is a configuration file that can be changed one key at a time while
// every other byte stays as the user left it.
type doc interface {
	// get returns the source text of the value at key.
	get(key string) (string, bool)
	set(key, raw string) error
	del(key string) error
	bytes() []byte
}

// jsonDoc edits JSON text in place. Keys are dotted paths of object members,
// such as "env.ANTHROPIC_BASE_URL".
type jsonDoc struct {
	bom     bool
	src     []byte
	newline string
	indent  string
}

var utf8BOM = []byte("\xef\xbb\xbf")

func newJSONDoc(src []byte) (*jsonDoc, error) {
	d := &jsonDoc{newline: "\n", indent: "  "}
	if bytes.HasPrefix(src, utf8BOM) {
		d.bom, src = true, src[len(utf8BOM):]
	}
	if len(bytes.TrimSpace(src)) == 0 {
		src = []byte("{}\n")
	}
	if bytes.Contains(src, []byte("\r\n")) {
		d.newline = "\r\n"
	}
	var root map[string]any
	if err := json.Unmarshal(src, &root); err != nil || root == nil {
		if err == nil {
			err = errors.New("the top level is not an object")
		}
		return nil, fmt.Errorf("not valid JSON: %w", err)
	}
	d.src = bytes.Clone(src)
	if pad, ok := firstIndent(d.src); ok {
		d.indent = pad
	}
	return d, nil
}

// firstIndent is the indentation of the first member on a line of its own.
func firstIndent(src []byte) (string, bool) {
	for _, line := range strings.Split(string(src), "\n")[1:] {
		body := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(body, `"`) && len(body) < len(line) {
			return line[:len(line)-len(body)], true
		}
	}
	return "", false
}

func (d *jsonDoc) bytes() []byte {
	if d.bom {
		return append(bytes.Clone(utf8BOM), d.src...)
	}
	return bytes.Clone(d.src)
}

// member is one "name": value pair, as offsets into the source.
type member struct {
	name               string
	start              int // of the quoted name
	valStart, valEnd   int
	commaPos, precedes int // the comma after it (-1 if last), and the one before it (-1 if first)
}

func skipSpace(s []byte, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	return i
}

func skipString(s []byte, i int) int {
	for i++; s[i] != '"'; i++ {
		if s[i] == '\\' {
			i++
		}
	}
	return i + 1
}

// skipValue returns the offset just past the value at i. The source is known
// to be valid JSON, so it only has to find the matching end.
func skipValue(s []byte, i int) int {
	switch s[i] {
	case '"':
		return skipString(s, i)
	case '{', '[':
		depth := 0
		for ; ; i++ {
			switch s[i] {
			case '"':
				i = skipString(s, i) - 1
			case '{', '[':
				depth++
			case '}', ']':
				if depth--; depth == 0 {
					return i + 1
				}
			}
		}
	}
	for i < len(s) && !bytes.ContainsRune([]byte(" \t\r\n,]}"), rune(s[i])) {
		i++
	}
	return i
}

// members lists the members of the object at open ('{') and returns the
// offset of its closing brace.
func members(s []byte, open int) ([]member, int) {
	var list []member
	prev := -1
	i := skipSpace(s, open+1)
	for s[i] != '}' {
		m := member{start: i, commaPos: -1, precedes: prev}
		end := skipString(s, i)
		_ = json.Unmarshal(s[i:end], &m.name)
		i = skipSpace(s, end)
		m.valStart = skipSpace(s, i+1)
		m.valEnd = skipValue(s, m.valStart)
		i = skipSpace(s, m.valEnd)
		if s[i] == ',' {
			m.commaPos, prev = i, i
			i = skipSpace(s, i+1)
		}
		list = append(list, m)
	}
	return list, i
}

// find returns the object that holds the last part of path, and the member
// itself. JSON readers take the last of repeated names, so does find.
func (d *jsonDoc) find(path []string) (open int, m *member, ok bool) {
	open = skipSpace(d.src, 0)
	for depth, name := range path {
		list, _ := members(d.src, open)
		m = nil
		for i := range list {
			if list[i].name == name {
				m = &list[i]
			}
		}
		if depth == len(path)-1 {
			return open, m, m != nil
		}
		if m == nil || d.src[m.valStart] != '{' {
			return open, nil, false
		}
		open = m.valStart
	}
	return open, nil, false
}

func (d *jsonDoc) get(key string) (string, bool) {
	_, m, ok := d.find(strings.Split(key, "."))
	if !ok {
		return "", false
	}
	return string(d.src[m.valStart:m.valEnd]), true
}

func (d *jsonDoc) splice(from, to int, text string) {
	d.src = append(append(bytes.Clone(d.src[:from]), text...), d.src[to:]...)
}

func (d *jsonDoc) set(key, raw string) error {
	if !json.Valid([]byte(raw)) {
		return fmt.Errorf("%s: invalid value", key)
	}
	path := strings.Split(key, ".")
	for depth := 1; depth < len(path); depth++ {
		parent := strings.Join(path[:depth], ".")
		value, ok := d.get(parent)
		if ok && value[0] != '{' {
			if value != "null" {
				return fmt.Errorf("%s is not an object", parent)
			}
			ok = false
		}
		if !ok {
			if err := d.put(path[:depth], "{}"); err != nil {
				return err
			}
		}
	}
	return d.put(path, raw)
}

func (d *jsonDoc) put(path []string, raw string) error {
	open, m, ok := d.find(path)
	if ok {
		d.splice(m.valStart, m.valEnd, raw)
		return nil
	}
	name, _ := json.Marshal(path[len(path)-1])
	list, closing := members(d.src, open)
	pair := string(name) + ": " + raw
	pad := strings.Repeat(d.indent, len(path))
	if len(list) == 0 {
		d.splice(open, closing+1, "{"+d.newline+pad+pair+d.newline+strings.Repeat(d.indent, len(path)-1)+"}")
		return nil
	}
	last := list[len(list)-1]
	if bytes.ContainsRune(d.src[open:last.start], '\n') {
		// Line up with the last member, whatever indentation it has.
		line := bytes.LastIndexByte(d.src[:last.start], '\n') + 1
		if lead := d.src[line:last.start]; len(bytes.TrimSpace(lead)) == 0 {
			pad = string(lead)
		}
		d.splice(last.valEnd, last.valEnd, ","+d.newline+pad+pair)
		return nil
	}
	d.splice(last.valEnd, last.valEnd, ", "+pair)
	return nil
}

func (d *jsonDoc) del(key string) error {
	path := strings.Split(key, ".")
	for {
		open, m, ok := d.find(path)
		if !ok {
			return nil
		}
		switch {
		case m.commaPos >= 0:
			// Keep what follows where this member started.
			d.splice(m.start, skipSpace(d.src, m.commaPos+1), "")
		case m.precedes >= 0:
			d.splice(m.precedes, m.valEnd, "")
		default:
			_, closing := members(d.src, open)
			d.splice(open, closing+1, "{}")
		}
	}
}

// jsonMeaning is the parsed content, used to check that an edit changed the
// intended keys and nothing else.
func jsonMeaning(src []byte) (map[string]any, error) {
	src = bytes.TrimPrefix(src, utf8BOM)
	out := map[string]any{}
	if len(bytes.TrimSpace(src)) == 0 {
		return out, nil
	}
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.UseNumber()
	err := dec.Decode(&out)
	return out, err
}

// sameJSON reports whether two JSON values mean the same.
func sameJSON(a, b string) bool {
	var x, y any
	return json.Unmarshal([]byte(a), &x) == nil && json.Unmarshal([]byte(b), &y) == nil && reflect.DeepEqual(x, y)
}
