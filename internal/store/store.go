// Package store changes other programs' configuration files: it edits only the
// keys it is told to, keeps a copy of every original, and can put everything
// back.
package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/pelletier/go-toml/v2"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Format says how a file is edited.
type Format string

const (
	JSON  Format = "json"
	TOML  Format = "toml"
	Shell Format = "shell" // startup files: a key is a whole line, removing it comments it out
	Raw   Format = "raw"   // a file this program owns: the only key is ""
	// UserEnv is the Windows per-user environment, kept in the registry.
	UserEnv Format = "userenv"
)

// Op sets one key, or removes it when Value is nil. Value is source text in
// the file's own format.
type Op struct {
	Key   string
	Value *string
}

// Set and Remove build an Op.
func Set(key, raw string) Op { return Op{Key: key, Value: &raw} }
func Remove(key string) Op   { return Op{Key: key} }

// Quote renders a string as JSON, which is also a valid TOML basic string.
func Quote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

// Change is what should happen to one file.
type Change struct {
	Path    string
	Format  Format
	Private bool // holds a key: owner-only
	Ops     []Op
}

type keyRecord struct {
	Had    bool   `json:"had"`              // present before the first change
	Before string `json:"before,omitempty"` // its value then
	Set    bool   `json:"set"`              // present after our change
	Now    string `json:"now,omitempty"`    // the value we wrote
}

type fileRecord struct {
	Path    string               `json:"path"`
	Format  Format               `json:"format"`
	Private bool                 `json:"private"`
	Existed bool                 `json:"existed"`
	Mode    fs.FileMode          `json:"mode,omitempty"` // the original permissions
	Backup  string               `json:"backup,omitempty"`
	Written string               `json:"written"` // sha256 of what we left
	Exact   bool                 `json:"exact"`   // nobody else edited it between our writes
	Keys    map[string]keyRecord `json:"keys"`
}

type state struct {
	Version int               `json:"version"`
	Files   []*fileRecord     `json:"files"`
	Notes   map[string]string `json:"notes,omitempty"` // the wizard's own answers
}

// Store keeps the change records and backups in Dir.
type Store struct{ Dir string }

func (s Store) statePath() string { return filepath.Join(s.Dir, "state.json") }

func (s Store) load() (*state, error) {
	data, existed, err := readFile(s.statePath())
	if err != nil {
		return nil, err
	}
	st := &state{Version: 1}
	if !existed {
		return st, nil
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("%s: %w", s.statePath(), err)
	}
	if st.Version != 1 {
		return nil, fmt.Errorf("%s was written by a newer version", s.statePath())
	}
	return st, nil
}

func (s Store) save(st *state) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(s.statePath(), append(data, '\n'), true, 0)
}

// Configured reports whether a change of ours is on record. A record that
// cannot be read counts too: Restore then says what is wrong with it.
func (s Store) Configured() bool {
	st, err := s.load()
	return err != nil || len(st.Files) > 0
}

// Check reports what is wrong with the record, if it cannot be read. Nothing
// can be changed or restored then.
func (s Store) Check() error {
	_, err := s.load()
	return err
}

// Notes returns the answers saved with the last Apply.
func (s Store) Notes() map[string]string {
	st, err := s.load()
	if err != nil || st.Notes == nil {
		return map[string]string{}
	}
	return st.Notes
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func open(format Format, data []byte) (doc, error) {
	switch format {
	case JSON, UserEnv:
		return newJSONDoc(data)
	case TOML:
		return newTOMLDoc(data)
	case Shell:
		return &shellDoc{src: string(data)}, nil
	case Raw:
		return &rawDoc{data: data, present: len(data) > 0}, nil
	}
	return nil, fmt.Errorf("unknown format %q", format)
}

func read(path string, format Format) ([]byte, bool, error) {
	if format == UserEnv {
		return readUserEnv()
	}
	return readFile(path)
}

func (rec *fileRecord) write(data []byte, private bool, mode fs.FileMode) error {
	if rec.Format == UserEnv {
		return writeUserEnv(data, rec.Keys)
	}
	return writeFile(rec.Path, data, private, mode)
}

// draft is a change worked out but not written.
type draft struct {
	before, after []byte
	existed       bool
	mode          fs.FileMode
	exposed       bool // it is to hold a key, but others can read it
}

// changes reports whether the file has to be written at all.
func (d draft) changes() bool {
	return !d.existed || d.exposed || !bytes.Equal(d.before, d.after)
}

func prepare(c Change) (d draft, err error) {
	if d.before, d.existed, err = read(c.Path, c.Format); err == nil {
		d.after, err = edit(c, d.before)
	}
	if err == nil && c.Format != UserEnv {
		d.exposed = c.Private && readableByOthers(c.Path)
		if d.changes() {
			d.mode, err = permissions(c.Path)
		}
	}
	if err != nil {
		return d, fmt.Errorf("%s: %w", c.Path, err)
	}
	return d, nil
}

func equal(format Format, a, b string) bool {
	if format == JSON || format == UserEnv {
		return sameJSON(a, b)
	}
	lf := strings.NewReplacer("\r\n", "\n")
	return strings.TrimSpace(lf.Replace(a)) == strings.TrimSpace(lf.Replace(b))
}

// edit applies the operations and proves that nothing else changed.
func edit(c Change, before []byte) ([]byte, error) {
	d, err := open(c.Format, before)
	if err != nil {
		return nil, err
	}
	for _, op := range c.Ops {
		if op.Value == nil {
			err = d.del(op.Key)
		} else {
			err = d.set(op.Key, *op.Value)
		}
		if err != nil {
			return nil, err
		}
	}
	after := d.bytes()
	return after, verify(c, before, after)
}

func verify(c Change, before, after []byte) error {
	var want, got map[string]any
	var err, err2 error
	switch c.Format {
	case JSON, UserEnv:
		want, err = jsonMeaning(before)
		got, err2 = jsonMeaning(after)
	case TOML:
		want, err = tomlMeaning(before)
		got, err2 = tomlMeaning(after)
	default:
		return nil
	}
	if err := errors.Join(err, err2); err != nil {
		return fmt.Errorf("the edit would break this file: %w", err)
	}
	for _, op := range c.Ops {
		path := strings.Split(op.Key, ".")
		var value any
		if table, ok := tableKey(op.Key); ok {
			path = table
		}
		if op.Value != nil {
			if value, err = meaningOf(c.Format, op.Key, path, *op.Value); err != nil {
				return err
			}
		}
		put(want, path, value, op.Value != nil)
	}
	if !reflect.DeepEqual(prune(want), prune(got)) {
		return errors.New("the edit would change other settings in this file")
	}
	return nil
}

func meaningOf(format Format, key string, path []string, raw string) (any, error) {
	if format != TOML {
		m, err := jsonMeaning([]byte(`{"v":` + raw + `}`))
		return m["v"], err
	}
	var m map[string]any
	if _, ok := tableKey(key); !ok {
		err := toml.Unmarshal([]byte("v = "+raw), &m)
		return m["v"], err
	}
	if err := toml.Unmarshal([]byte(raw), &m); err != nil {
		return nil, err
	}
	var value any = m
	for _, name := range path {
		next, ok := value.(map[string]any)
		if !ok {
			return nil, errTOMLLayout
		}
		value = next[name]
	}
	return value, nil
}

func put(m map[string]any, path []string, value any, set bool) {
	for _, name := range path[:len(path)-1] {
		next, ok := m[name].(map[string]any)
		if !ok {
			if !set {
				return
			}
			next = map[string]any{}
			m[name] = next
		}
		m = next
	}
	if name := path[len(path)-1]; set {
		m[name] = value
	} else {
		delete(m, name)
	}
}

// prune drops empty objects, which mean the same as absent ones here.
func prune(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		if child, ok := v.(map[string]any); ok {
			if child = prune(child); len(child) == 0 {
				continue
			}
			v = child
		}
		out[k] = v
	}
	return out
}

// Diff is one line of the preview. Secrets are already masked.
type Diff struct {
	Path     string
	Format   Format
	Key      string
	Old, New string
	Removed  bool
}

// Preview lists what Apply would change, leaving out keys that already have
// the wanted value.
func (s Store) Preview(changes []Change) ([]Diff, error) {
	var out []Diff
	for _, c := range changes {
		draft, err := prepare(c)
		if err != nil {
			return nil, err
		}
		d, err := open(c.Format, draft.before)
		if err != nil {
			return nil, err
		}
		for _, op := range c.Ops {
			old, had := d.get(op.Key)
			if op.Value == nil && !had || op.Value != nil && had && equal(c.Format, old, *op.Value) {
				continue
			}
			diff := Diff{Path: c.Path, Format: c.Format, Key: op.Key, Old: show(c.Format, op.Key, old), Removed: op.Value == nil}
			if op.Value != nil {
				diff.New = show(c.Format, op.Key, *op.Value)
			}
			out = append(out, diff)
		}
	}
	return out, nil
}

// Apply makes every change or none: if a later file cannot be written, the
// earlier ones and the record are put back.
func (s Store) Apply(changes []Change, notes map[string]string) error {
	st, err := s.load()
	if err != nil {
		return err
	}
	previous, hadRecord, err := readFile(s.statePath())
	if err != nil {
		return err
	}
	var drafts []draft
	var recs, added []*fileRecord
	for _, c := range changes {
		d, err := prepare(c)
		if err != nil {
			return err
		}
		old, _ := open(c.Format, d.before)
		rec := st.file(c.Path)
		if rec == nil {
			rec = &fileRecord{Path: c.Path, Format: c.Format, Existed: d.existed, Mode: d.mode, Exact: c.Format != UserEnv, Keys: map[string]keyRecord{}}
			if d.existed && c.Format != UserEnv {
				rec.Backup = s.backupPath(c.Path)
				added = append(added, rec)
			}
			st.Files = append(st.Files, rec)
		} else if digest(d.before) != rec.Written {
			rec.Exact = false
		}
		if rec.Mode == 0 && rec.Existed {
			rec.Mode = d.mode
		}
		rec.Private = rec.Private || c.Private
		for _, op := range c.Ops {
			value, had := old.get(op.Key)
			k, known := rec.Keys[op.Key]
			if !known || had != k.Set || had && !equal(c.Format, value, k.Now) {
				// Not what we left there: this is the user's own value.
				k = keyRecord{Had: had, Before: value}
			}
			k.Set, k.Now = op.Value != nil, ""
			if op.Value != nil {
				k.Now = *op.Value
			}
			rec.Keys[op.Key] = k
		}
		rec.Written = digest(d.after)
		drafts, recs = append(drafts, d), append(recs, rec)
	}
	if st.Notes == nil {
		st.Notes = map[string]string{}
	}
	for k, v := range notes {
		st.Notes[k] = v
	}

	err = func() error {
		for _, rec := range added {
			i := slices.Index(recs, rec)
			if err := writeFile(rec.Backup, drafts[i].before, true, 0); err != nil {
				return err
			}
		}
		// The record goes before the files. If the computer stops in between,
		// restoring compares each file with it and leaves alone what was never
		// changed.
		if err := s.save(st); err != nil {
			return err
		}
		for i, d := range drafts {
			if !d.changes() {
				continue
			}
			if err := recs[i].write(d.after, recs[i].Private, 0); err != nil {
				err = fmt.Errorf("%s: %w", recs[i].Path, err)
				done := i
				if recs[i].Format == UserEnv {
					done++ // written one variable at a time, so some may be gone
				}
				return errors.Join(err, undo(recs[:done], drafts[:done]))
			}
		}
		return nil
	}()
	if err == nil || errors.Is(err, ErrNotUndone) {
		return err
	}
	for _, rec := range added {
		_ = os.Remove(rec.Backup)
	}
	if hadRecord {
		return errors.Join(err, writeFile(s.statePath(), previous, true, 0))
	}
	_ = os.Remove(s.statePath())
	s.tidy()
	return err
}

// ErrNotUndone means some files keep our changes, so the record must stay.
var ErrNotUndone = errors.New("could not put a file back")

func undo(recs []*fileRecord, drafts []draft) error {
	var errs []error
	for i, d := range drafts {
		var err error
		switch {
		case !d.existed:
			err = os.Remove(resolve(recs[i].Path))
		case d.changes():
			err = recs[i].write(d.before, false, d.mode)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %s: %w", ErrNotUndone, recs[i].Path, err))
		}
	}
	return errors.Join(errs...)
}

// tidy removes the folders of this store that are empty.
func (s Store) tidy() {
	for _, dir := range []string{"keys", "backups", ""} {
		_ = os.Remove(filepath.Join(s.Dir, dir))
	}
}

func (st *state) file(path string) *fileRecord {
	for _, f := range st.Files {
		if f.Path == path {
			return f
		}
	}
	return nil
}

func (s Store) backupPath(path string) string {
	name := fmt.Sprintf("%s-%s-%s", time.Now().Format("20060102-150405"), digest([]byte(path))[:8], filepath.Base(path))
	return filepath.Join(s.Dir, "backups", name)
}

// Restored says what happened to one file.
type Restored struct {
	Path   string
	Exact  bool     // identical to the original again
	Kept   []string // keys the user changed after us, left as they are
	Backup string   // the original file, if it still holds something the file does not
}

// Restore undoes every recorded change. A file nobody touched since gets its
// original bytes back; otherwise only the keys that still hold our value
// return to what they were.
func (s Store) Restore() ([]Restored, error) {
	st, err := s.load()
	if err != nil {
		return nil, err
	}
	var out []Restored
	var failed []*fileRecord
	var errs []error
	for _, rec := range st.Files {
		r, err := s.restoreFile(rec)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", rec.Path, err))
			failed = append(failed, rec)
			continue
		}
		if rec.Backup != "" {
			if _, err := os.Stat(resolve(rec.Path)); err != nil || len(r.Kept) > 0 {
				r.Backup = rec.Backup
			} else {
				_ = os.Remove(rec.Backup)
			}
		}
		out = append(out, r)
	}
	if len(failed) > 0 {
		st.Files = failed
		return out, errors.Join(append(errs, s.save(st))...)
	}
	_ = os.Remove(s.statePath())
	s.tidy()
	return out, nil
}

func (s Store) restoreFile(rec *fileRecord) (Restored, error) {
	r := Restored{Path: rec.Path}
	now, existed, err := read(rec.Path, rec.Format)
	if err != nil || !existed {
		return r, err
	}
	if rec.Format != UserEnv {
		if _, err := permissions(rec.Path); err != nil {
			return r, err
		}
	}
	if rec.Exact && digest(now) == rec.Written {
		r.Exact = true
		if !rec.Existed {
			return r, os.Remove(resolve(rec.Path))
		}
		original, found, err := readFile(rec.Backup)
		if err != nil {
			return r, err
		}
		if found {
			return r, writeFile(rec.Path, original, false, rec.Mode)
		}
		r.Exact = false
	}
	d, err := open(rec.Format, now)
	if err != nil {
		return r, err
	}
	c := Change{Path: rec.Path, Format: rec.Format}
	for key, k := range rec.Keys {
		value, has := d.get(key)
		if has != k.Set || has && !equal(rec.Format, value, k.Now) {
			if !k.same(rec.Format, value, has) {
				r.Kept = append(r.Kept, key)
			}
			continue
		}
		if k.Had {
			c.Ops = append(c.Ops, Set(key, k.Before))
		} else {
			c.Ops = append(c.Ops, Remove(key))
		}
	}
	after, err := edit(c, now)
	if err == nil && rec.Format == JSON {
		after, err = dropEmpty(rec, c.Ops, after)
	}
	if err != nil || bytes.Equal(now, after) {
		return r, err
	}
	if !rec.Existed && (len(after) == 0 || rec.Format == JSON && sameJSON(string(after), "{}")) {
		return r, os.Remove(resolve(rec.Path)) // nothing but our keys was in it
	}
	return r, rec.write(after, rec.Private && !rec.Existed, rec.Mode)
}

// dropEmpty removes the objects that were created to hold our keys and are
// empty now that the keys are gone.
func dropEmpty(rec *fileRecord, removed []Op, data []byte) ([]byte, error) {
	var original []byte
	if rec.Existed {
		var err error
		if original, _, err = readFile(rec.Backup); err != nil {
			return nil, err
		}
	}
	before, err := open(JSON, original)
	if err != nil {
		return nil, err
	}
	c := Change{Format: JSON}
	for _, op := range removed {
		for key := op.Key; ; {
			i := strings.LastIndex(key, ".")
			if i < 0 {
				break
			}
			key = key[:i]
			now, err := open(JSON, data)
			if err != nil {
				return nil, err
			}
			value, has := now.get(key)
			original, had := before.get(key)
			if !has || !sameJSON(value, "{}") || had && original != "null" {
				break
			}
			c.Ops = []Op{Remove(key)}
			if had {
				c.Ops = []Op{Set(key, original)}
			}
			if data, err = edit(c, data); err != nil {
				return nil, err
			}
		}
	}
	return data, nil
}

// same reports whether the key already holds its original value.
func (k keyRecord) same(format Format, value string, has bool) bool {
	return has == k.Had && (!has || equal(format, value, k.Before))
}

// Value reads one key of a file as it is now, unquoted if it is a string.
func Value(path string, format Format, key string) string {
	data, existed, err := read(path, format)
	if err != nil || !existed {
		return ""
	}
	d, err := open(format, data)
	if err != nil {
		return ""
	}
	raw, _ := d.get(key)
	var text string
	if json.Unmarshal([]byte(raw), &text) == nil {
		return text
	}
	return raw
}

// Mask shortens a secret to something its owner can recognise.
func Mask(secret string) string {
	if len(secret) < 16 {
		return "••••"
	}
	return secret[:3] + "••••" + secret[len(secret)-4:]
}

// shellName is a startup line up to its value, in sh or fish syntax.
var shellName = regexp.MustCompile(`^[^=]*?\b[A-Z][A-Z0-9_]*(=|\s+)`)

// show renders a value for the preview without giving a secret away.
func show(format Format, key, raw string) string {
	if raw == "" {
		return ""
	}
	if format == Raw {
		return Mask(strings.TrimSpace(raw))
	}
	if format == Shell {
		return shellName.FindString(strings.TrimSpace(raw)) + "••••"
	}
	if _, ok := tableKey(key); ok {
		return key
	}
	upper := strings.ToUpper(key)
	for _, word := range []string{"KEY", "TOKEN", "SECRET", "HEADERS", "PASSWORD", "AUTH"} {
		if strings.Contains(upper, word) {
			var text string
			if json.Unmarshal([]byte(raw), &text) != nil {
				return "••••"
			}
			if text == "" {
				return raw
			}
			return Mask(text)
		}
	}
	return raw
}
