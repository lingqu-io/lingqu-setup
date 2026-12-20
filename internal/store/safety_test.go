package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

func TestDisabledLineKeepsTheScriptValid(t *testing.T) {
	const line = "  export ANTHROPIC_MODEL=opus"
	for name, script := range map[string]string{
		"if":       "if true; then\n" + line + "\nfi\n",
		"function": "f() {\n" + line + "\n}\n",
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "rc")
		must(t, os.WriteFile(path, []byte(script), 0o644))
		s := Store{Dir: filepath.Join(dir, "state")}
		must(t, s.Apply([]Change{{Path: path, Format: Shell, Ops: []Op{Remove(line)}}}, nil))
		if runtime.GOOS != "windows" {
			if out, err := exec.Command("sh", "-n", path).CombinedOutput(); err != nil {
				t.Errorf("%s: %s\n%s", name, out, text(t, path))
			}
		}
		_, err := s.Restore()
		must(t, err)
		if got := text(t, path); got != script {
			t.Errorf("%s: restored to %q", name, got)
		}
	}
}

// A failed Apply must leave the files, the record and the backups as they were.
func TestFailedApplyLeavesNothingBehind(t *testing.T) {
	dir := t.TempDir()
	s := Store{Dir: filepath.Join(dir, "state")}
	good, blocked := filepath.Join(dir, "good.json"), filepath.Join(dir, "file", "bad.json")
	original := `{"key": "mine"}`
	must(t, os.WriteFile(good, []byte(original), 0o640))
	must(t, os.WriteFile(filepath.Dir(blocked), nil, 0o600)) // a file where a folder is needed
	changes := func(value string) []Change {
		return []Change{{Path: good, Format: JSON, Private: true, Ops: []Op{Set("key", value)}}}
	}
	broken := func(value string) []Change {
		return append(changes(value), Change{Path: blocked, Format: JSON, Ops: []Op{Set("a", "1")}})
	}
	if s.Apply(broken(`"one"`), nil) == nil {
		t.Fatal("Apply did not fail")
	}
	if text(t, good) != original || exists(s.Dir) || s.Configured() {
		t.Errorf("left behind: %s, state folder %v", text(t, good), exists(s.Dir))
	}
	must(t, s.Apply(changes(`"one"`), map[string]string{"n": "1"}))
	record := text(t, s.statePath())
	if s.Apply(broken(`"two"`), map[string]string{"n": "2"}) == nil {
		t.Fatal("Apply did not fail")
	}
	if text(t, s.statePath()) != record {
		t.Error("the record changed")
	}
	restored, err := s.Restore()
	must(t, err)
	if text(t, good) != original || len(restored[0].Kept) != 0 {
		t.Errorf("restored to %s, kept %v", text(t, good), restored[0].Kept)
	}
	if info, _ := os.Stat(good); runtime.GOOS != "windows" && info.Mode().Perm() != 0o640 {
		t.Errorf("mode = %v", info.Mode())
	}
}

// A file that already holds the key, but that others can read, is closed to them
// although its content stays the same.
func TestKeyFileIsClosedToOthers(t *testing.T) {
	if onWindows {
		t.Skip("needs POSIX modes")
	}
	dir := t.TempDir()
	s := Store{Dir: filepath.Join(dir, "state")}
	path := filepath.Join(dir, "settings.json")
	mode := func() os.FileMode {
		info, err := os.Stat(path)
		must(t, err)
		return info.Mode().Perm()
	}
	must(t, os.WriteFile(path, []byte(`{"key":"sk"}`), 0o600))
	must(t, os.Chmod(path, 0o644))
	must(t, s.Apply([]Change{{Path: path, Format: JSON, Private: true, Ops: []Op{Set("key", `"sk"`)}}}, nil))
	if mode() != 0o600 || text(t, path) != `{"key":"sk"}` {
		t.Errorf("mode = %v, file = %s", mode(), text(t, path))
	}
	_, err := s.Restore()
	must(t, err)
	if mode() != 0o644 {
		t.Errorf("mode after restoring = %v", mode())
	}
}

func TestReadOnlyFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	s := Store{Dir: filepath.Join(dir, "state")}
	path := filepath.Join(dir, "settings.json")
	must(t, os.WriteFile(path, []byte("{}"), 0o400))
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
	change := []Change{{Path: path, Format: JSON, Private: true, Ops: []Op{Set("a", "1")}}}
	_, preview := s.Preview(change)
	if err := s.Apply(change, nil); err == nil || preview == nil || text(t, path) != "{}" || exists(s.Dir) {
		t.Errorf("preview: %v, apply: %v, file: %s", preview, err, text(t, path))
	}
}

func TestBackupStaysOnlyWhileItIsNeeded(t *testing.T) {
	for _, c := range []struct {
		name, edited string
		kept         bool
	}{
		{"another setting changed", `{"key":"ours","theme":"dark"}`, false},
		{"our setting changed", `{"key":"theirs"}`, true},
		{"file deleted", "", true},
	} {
		dir := t.TempDir()
		s := Store{Dir: filepath.Join(dir, "state")}
		path := filepath.Join(dir, "settings.json")
		must(t, os.WriteFile(path, []byte(`{"key":"old"}`), 0o600))
		must(t, s.Apply([]Change{{Path: path, Format: JSON, Ops: []Op{Set("key", `"ours"`)}}}, nil))
		if c.edited == "" {
			must(t, os.Remove(path))
		} else {
			must(t, os.WriteFile(path, []byte(c.edited), 0o600))
		}
		restored, err := s.Restore()
		must(t, err)
		if backup := restored[0].Backup; (backup != "") != c.kept || exists(s.Dir) != c.kept || c.kept && !strings.Contains(text(t, backup), "old") {
			t.Errorf("%s: backup = %q, folder left = %v", c.name, backup, exists(s.Dir))
		}
	}
}

func TestUnreadableRecordIsReported(t *testing.T) {
	for _, record := range []string{`{"version":1,"fil`, `{"version":2}`} {
		s := Store{Dir: t.TempDir()}
		must(t, os.WriteFile(s.statePath(), []byte(record), 0o600))
		if _, err := s.Restore(); !s.Configured() || err == nil || !strings.Contains(err.Error(), "state.json") {
			t.Errorf("%s: configured = %v, err = %v", record, s.Configured(), err)
		}
	}
}

func TestShellPreviewHidesValues(t *testing.T) {
	for line, want := range map[string]string{
		"export ANTHROPIC_MODEL=x # note":                       "export ANTHROPIC_MODEL=••••",
		"set -gx AGY_LLM_GATEWAY_API_KEY sk-secret":             "set -gx AGY_LLM_GATEWAY_API_KEY ••••",
		`set -gx ANTHROPIC_CUSTOM_HEADERS "X-Key: A=sk-secret"`: "set -gx ANTHROPIC_CUSTOM_HEADERS ••••",
		"sk-secret": "••••",
	} {
		if got := show(Shell, line, line); got != want {
			t.Errorf("show(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestPreviewShowsAnEmptyValue(t *testing.T) {
	if got := show(JSON, "env.ANTHROPIC_API_KEY", `""`); got != `""` {
		t.Errorf("an empty key is shown as %s", got)
	}
}

func TestNullParentComesBack(t *testing.T) {
	dir := t.TempDir()
	s := Store{Dir: filepath.Join(dir, "state")}
	path := filepath.Join(dir, "settings.json")
	must(t, os.WriteFile(path, []byte(`{"env": null}`), 0o600))
	must(t, s.Apply([]Change{{Path: path, Format: JSON, Ops: []Op{Set("env.A", `"1"`)}}}, nil))
	must(t, os.WriteFile(path, []byte(strings.Replace(text(t, path), "{", `{"theme":"dark",`, 1)), 0o600))
	_, err := s.Restore()
	must(t, err)
	if got := text(t, path); !strings.Contains(got, "null") {
		t.Errorf("restored to %s", got)
	}
}

func TestFileWithOnlyOurKeysIsRemoved(t *testing.T) {
	for format, files := range map[Format][2]string{JSON: {`{"a":1}`, `{"a": 1}`}, Raw: {"sk-1", "sk-1"}} {
		dir := t.TempDir()
		s := Store{Dir: filepath.Join(dir, "state")}
		path := filepath.Join(dir, "file")
		key, value := "a", "1"
		if format == Raw {
			key, value = "", files[0]
		}
		must(t, s.Apply([]Change{{Path: path, Format: format, Ops: []Op{Set(key, value)}}}, nil))
		must(t, os.WriteFile(path, []byte(files[1]+"\n\n"), 0o600)) // reformatted by someone
		_, err := s.Restore()
		must(t, err)
		if exists(path) {
			t.Errorf("%s: left %q", format, text(t, path))
		}
	}
}
