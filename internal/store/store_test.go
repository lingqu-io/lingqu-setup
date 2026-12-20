package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func text(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return string(data)
}

const codexBlock = "[model_providers.lingqu]\nname = \"Lingqu\"\n\n[model_providers.lingqu.auth]\ncommand = \"cat\"\n"

var jsonOps = []Op{
	Set("env.ANTHROPIC_BASE_URL", `"https://api.lingqu.io"`),
	Set("env.ANTHROPIC_AUTH_TOKEN", `"sk-new-0123456789abcdef"`),
	Set("disableAutoMode", `"disable"`),
	Set("permissions.defaultMode", `"bypassPermissions"`),
	Remove("env.ANTHROPIC_API_KEY"),
	Remove("env.CLAUDE_CODE_AUTO_MODE_SERVER"),
	Remove("apiKeyHelper"),
}

var tomlOps = []Op{
	Set("model_provider", `"lingqu"`),
	Set("model", `"gpt-6.2-sol"`),
	Set("approvals_reviewer", `"user"`),
	Set("[model_providers.lingqu]", codexBlock),
}

var jsonFiles = map[string]string{
	"empty file":     "",
	"empty object":   "{}",
	"one line":       `{"model":"opus","env":{"A":"1"},"x":[1,2,{"y":"}"}]}`,
	"spaces":         "{\n  \"model\": \"opus\",\n  \"permissions\": {\n    \"allow\": [\"Bash(ls:*)\"]\n  }\n}\n",
	"tabs, no eol":   "{\n\t\"env\": {\n\t\t\"KEEP\": \"a\\\"b\\\\\"\n\t},\n\t\"hooks\": {}\n}",
	"crlf and bom":   "\xef\xbb\xbf{\r\n  \"env\": {\r\n    \"KEEP\": \"1\"\r\n  }\r\n}\r\n",
	"null parent":    `{"env": null, "n": 12345678901234567890}`,
	"old switcher":   "{\n  \"env\": {\n    \"ANTHROPIC_API_KEY\": \"sk-old-0123456789abcdef\",\n    \"ANTHROPIC_BASE_URL\": \"https://other.example\",\n    \"CLAUDE_CODE_AUTO_MODE_SERVER\": \"0\"\n  },\n  \"apiKeyHelper\": \"~/k.sh\",\n  \"permissions\": {\n    \"defaultMode\": \"auto\",\n    \"deny\": [\"Read(.env)\"]\n  }\n}\n",
	"repeated name":  `{"apiKeyHelper": "a", "env": {}, "apiKeyHelper": "b"}`,
	"only to remove": "{\n  \"apiKeyHelper\": \"a\"\n}\n",
}

var tomlFiles = map[string]string{
	"empty":      "",
	"top only":   "model = \"old\" # keep me\napproval_policy = \"never\"",
	"tables":     "# my config\n\n[tui]\ntheme = \"x\" # y\n\n# providers below\n[model_providers.other]\nbase_url = \"https://other.example/v1\"\n",
	"old manual": "model_provider = \"lingqu\"\nmodel = \"gpt-5\"\n\n[model_providers.lingqu]\nname = \"Mine\"\nenv_key = \"LINGQU_API_KEY\"\n\n# trusted\n[projects.\"/a.b/c\"]\ntrust_level = \"trusted\"\n",
	"multi line": "notify = [\n  \"a]\", # ]\n  'b',\n]\ninstructions = \"\"\"\nmodel = \"fake\"\n[model_providers.lingqu]\n\"\"\"\"\nraw = '''\n[x]'''\n[features]\na = { b = [1, 2] }\n",
	"crlf":       "model = \"old\"\r\n\r\n[tui]\r\nx = 1\r\n",
	"split up":   "[model_providers.lingqu]\nname = \"Mine\"\n[tui]\nx = 1\n[model_providers.lingqu.auth]\ncommand = \"c\"\n[z]\n",
	"quoted":     "[model_providers.\"lingqu\"]\nname = \"Mine\"\n",
}

// Writing and restoring must give back the same bytes, and the edit in between
// must hold the new values (verify, inside Apply, checks the rest).
func TestApplyThenRestoreIsExact(t *testing.T) {
	run := func(name, file string, format Format, original string, ops []Op) {
		t.Run(string(format)+"/"+name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, file)
			must(t, os.WriteFile(path, []byte(original), 0o640))
			s := Store{Dir: filepath.Join(dir, "state")}
			c := []Change{{Path: path, Format: format, Private: true, Ops: ops}}
			must(t, s.Apply(c, nil))
			for _, op := range ops {
				got := Value(path, format, op.Key)
				if op.Value == nil && got != "" {
					t.Errorf("%s is still there: %q", op.Key, got)
				}
				if op.Value != nil && got == "" {
					t.Errorf("%s is missing", op.Key)
				}
			}
			once := text(t, path)
			must(t, s.Apply(c, nil))
			if again := text(t, path); again != once {
				t.Errorf("a second run changed the file:\n%s\n---\n%s", once, again)
			}
			if left, err := s.Preview(c); err != nil || len(left) != 0 {
				t.Errorf("preview after applying = %v, %v", left, err)
			}
			_, err := s.Restore()
			must(t, err)
			if got := text(t, path); got != original {
				t.Errorf("restored file differs:\n%q\nwant\n%q", got, original)
			}
			if _, err := os.Stat(s.Dir); !os.IsNotExist(err) {
				t.Errorf("state folder left behind: %v", err)
			}
		})
	}
	for name, original := range jsonFiles {
		run(name, "settings.json", JSON, original, jsonOps)
	}
	for name, original := range tomlFiles {
		run(name, "config.toml", TOML, original, tomlOps)
	}
}

func TestEditKeepsCommentsAndLayout(t *testing.T) {
	got, err := edit(Change{Format: TOML, Ops: tomlOps}, []byte(tomlFiles["tables"]))
	must(t, err)
	want := "model_provider = \"lingqu\"\nmodel = \"gpt-6.2-sol\"\napprovals_reviewer = \"user\"\n\n" + tomlFiles["tables"] + "\n" + codexBlock
	if strings.ReplaceAll(string(got), "\n\n", "\n") != strings.ReplaceAll(want, "\n\n", "\n") {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	got, err = edit(Change{Format: JSON, Ops: []Op{Set("env.B", `"2"`), Set("z", "true")}}, []byte("{\n    \"env\": {\n        \"A\": \"1\"\n    }\n}\n"))
	must(t, err)
	if want := "{\n    \"env\": {\n        \"A\": \"1\",\n        \"B\": \"2\"\n    },\n    \"z\": true\n}\n"; string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestBrokenFilesAreLeftAlone(t *testing.T) {
	for file, c := range map[string]Change{
		"{\"env\": {":                    {Format: JSON, Ops: jsonOps},
		"// comment\n{}":                 {Format: JSON, Ops: jsonOps},
		"[1]":                            {Format: JSON, Ops: jsonOps},
		`{"env": "text"}`:                {Format: JSON, Ops: jsonOps},
		"model = ":                       {Format: TOML, Ops: tomlOps},
		"model_providers.lingqu.a = 1\n": {Format: TOML, Ops: tomlOps},
		"model_providers = { x = {} }\n": {Format: TOML, Ops: tomlOps},
	} {
		dir := t.TempDir()
		c.Path = filepath.Join(dir, "file")
		must(t, os.WriteFile(c.Path, []byte(file), 0o600))
		other := filepath.Join(dir, "new")
		s := Store{Dir: filepath.Join(dir, "state")}
		if err := s.Apply([]Change{{Path: other, Format: Raw, Ops: []Op{Set("", "x")}}, c}, nil); err == nil {
			t.Errorf("%q: accepted", file)
		}
		if got := text(t, c.Path); got != file {
			t.Errorf("%q became %q", file, got)
		}
		if _, err := os.Stat(other); err == nil {
			t.Errorf("%q: another file was written although this one failed", file)
		}
	}
}

func TestRestoreKeepsLaterEdits(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	must(t, os.WriteFile(path, []byte(jsonFiles["old switcher"]), 0o600))
	s := Store{Dir: filepath.Join(dir, "state")}
	must(t, s.Apply([]Change{{Path: path, Format: JSON, Ops: jsonOps}}, nil))
	// The user then picks another mode and adds a setting of their own.
	must(t, os.WriteFile(path, []byte(strings.Replace(strings.Replace(text(t, path), "bypassPermissions", "plan", 1), "{", `{"mine": 1,`, 1)), 0o600))
	report, err := s.Restore()
	must(t, err)
	if len(report) != 1 || report[0].Exact || len(report[0].Kept) != 1 || report[0].Kept[0] != "permissions.defaultMode" {
		t.Errorf("report = %+v", report)
	}
	var got map[string]any
	must(t, json.Unmarshal([]byte(text(t, path)), &got))
	env := got["env"].(map[string]any)
	if got["mine"] != 1.0 || got["apiKeyHelper"] != "~/k.sh" || got["disableAutoMode"] != nil ||
		env["ANTHROPIC_BASE_URL"] != "https://other.example" || env["ANTHROPIC_AUTH_TOKEN"] != nil ||
		got["permissions"].(map[string]any)["defaultMode"] != "plan" {
		t.Errorf("restored to %v", got)
	}
}

// Running the wizard again after editing the file keeps the user's newer value
// as the one to go back to.
func TestSecondApplyRemembersTheRightOriginal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	must(t, os.WriteFile(path, []byte("model = \"first\"\n"), 0o600))
	s := Store{Dir: filepath.Join(dir, "state")}
	apply := func(model string) {
		must(t, s.Apply([]Change{{Path: path, Format: TOML, Ops: []Op{Set("model", Quote(model))}}}, map[string]string{"m": model}))
	}
	apply("ours-1")
	apply("ours-2")
	must(t, os.WriteFile(path, []byte("model = \"second\"\n"), 0o600))
	apply("ours-3")
	if s.Notes()["m"] != "ours-3" || !s.Configured() {
		t.Errorf("notes = %v", s.Notes())
	}
	_, err := s.Restore()
	must(t, err)
	if got := text(t, path); got != "model = \"second\"\n" {
		t.Errorf("restored %q", got)
	}
}

func TestShellLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".zshrc")
	original := "alias a=b\nexport ANTHROPIC_MODEL=x\n"
	must(t, os.WriteFile(path, []byte(original), 0o644))
	s := Store{Dir: filepath.Join(dir, "state")}
	must(t, s.Apply([]Change{{Path: path, Format: Shell, Ops: []Op{Remove("export ANTHROPIC_MODEL=x")}}}, nil))
	if got := text(t, path); got != "alias a=b\n: # lingqu-setup: export ANTHROPIC_MODEL=x\n" {
		t.Errorf("got %q", got)
	}
	must(t, os.WriteFile(path, []byte(text(t, path)+"alias c=d\n"), 0o644))
	_, err := s.Restore()
	must(t, err)
	if got := text(t, path); got != original+"alias c=d\n" {
		t.Errorf("restored %q", got)
	}
}

func TestLinkSurvivesAndKeysStayPrivate(t *testing.T) {
	if onWindows {
		t.Skip("needs POSIX links and modes")
	}
	dir := t.TempDir()
	must(t, os.Mkdir(filepath.Join(dir, "dotfiles"), 0o755))
	target, link := filepath.Join(dir, "dotfiles", "settings.json"), filepath.Join(dir, "settings.json")
	must(t, os.WriteFile(target, []byte("{}"), 0o644))
	must(t, os.Symlink("dotfiles/settings.json", link))
	s := Store{Dir: filepath.Join(dir, "state")}
	must(t, s.Apply([]Change{{Path: link, Format: JSON, Private: true, Ops: jsonOps}}, nil))
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v %v", info, err)
	}
	must(t, filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || path == link {
			return err
		}
		if info, _ := e.Info(); info.Mode().Perm() != 0o600 {
			t.Errorf("%s is %v", path, info.Mode())
		}
		return nil
	}))
}

// A failure partway through leaves every file as it was.
func TestApplyRollsBack(t *testing.T) {
	if onWindows || os.Getuid() == 0 {
		t.Skip("needs a folder the test cannot write to")
	}
	dir := t.TempDir()
	first, locked := filepath.Join(dir, "a.json"), filepath.Join(dir, "locked")
	must(t, os.WriteFile(first, []byte("{}"), 0o600))
	must(t, os.Mkdir(locked, 0o500))
	s := Store{Dir: filepath.Join(dir, "state")}
	err := s.Apply([]Change{{Path: first, Format: JSON, Ops: jsonOps}, {Path: filepath.Join(locked, "b.json"), Format: JSON, Ops: jsonOps}}, nil)
	if err == nil || text(t, first) != "{}" {
		t.Errorf("err = %v, file = %s", err, text(t, first))
	}
	_, err = s.Restore()
	must(t, err)
	if text(t, first) != "{}" {
		t.Errorf("restore after a failed run changed the file: %s", text(t, first))
	}
}

func TestPreviewHidesSecrets(t *testing.T) {
	dir := t.TempDir()
	settings, rc, key := filepath.Join(dir, "s.json"), filepath.Join(dir, ".zshrc"), filepath.Join(dir, "k")
	must(t, os.WriteFile(settings, []byte(jsonFiles["old switcher"]), 0o600))
	must(t, os.WriteFile(rc, []byte("export ANTHROPIC_AUTH_TOKEN=sk-shell-0123456789\n"), 0o600))
	diffs, err := Store{Dir: dir}.Preview([]Change{
		{Path: settings, Format: JSON, Ops: jsonOps},
		{Path: rc, Format: Shell, Ops: []Op{Remove("export ANTHROPIC_AUTH_TOKEN=sk-shell-0123456789")}},
		{Path: key, Format: Raw, Ops: []Op{Set("", "sk-file-0123456789abc")}},
	})
	must(t, err)
	for _, d := range diffs {
		for _, secret := range []string{"sk-new-0123", "sk-old-0123", "sk-shell-0123", "sk-file-0123"} {
			if strings.Contains(d.Old+d.New, secret) {
				t.Errorf("%s shows a key: %+v", d.Key, d)
			}
		}
	}
	if len(diffs) != 9 {
		t.Errorf("%d diffs: %+v", len(diffs), diffs)
	}
}
