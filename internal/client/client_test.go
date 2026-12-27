package client

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lingqu-io/lingqu-setup/internal/gateway"
	"github.com/lingqu-io/lingqu-setup/internal/store"
)

const key = "sk-test-0123456789abcdef"

func system(t *testing.T, files map[string]string) (System, store.Store) {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := System{OS: "linux", Home: dir, State: filepath.Join(dir, "state"), Env: func(string) string { return "" }}
	return s, store.Store{Dir: s.State}
}

func apply(t *testing.T, s System, st store.Store, c *Client, setup Setup) {
	t.Helper()
	setup.Key = key
	if err := st.Apply(c.Changes(s, setup), nil); err != nil {
		t.Fatal(err)
	}
	if got := c.SavedKey(s); got != key {
		t.Errorf("%s: saved key = %q", c.ID, got)
	}
}

// Settings left by another switcher must not survive: AUTO_MODE_SERVER=0 in
// particular makes Claude Code send its own classifier requests.
func TestClaudeCodeReplacesAnotherProvider(t *testing.T) {
	s, st := system(t, map[string]string{".claude/settings.json": `{"model":"deepseek-v4","env":{"ANTHROPIC_BASE_URL":"https://other.example","ANTHROPIC_API_KEY":"sk-old","CLAUDE_CODE_AUTO_MODE_SERVER":"0","CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS":"1","ANTHROPIC_DEFAULT_OPUS_MODEL":"deepseek-v4","HTTPS_PROXY":"http://127.0.0.1:7890"},"permissions":{"deny":["Read(.env)"]}}`})
	if got := ClaudeCode.SavedKey(s); got != "" {
		t.Errorf("took another provider's key: %q", got)
	}
	apply(t, s, st, &ClaudeCode, Setup{SkipPermissions: true})
	value := func(name string) string { return store.Value(claudeSettings(s), store.JSON, name) }
	for name, want := range map[string]string{
		"env.ANTHROPIC_BASE_URL": gateway.API, "env.HTTPS_PROXY": "http://127.0.0.1:7890", "disableAutoMode": "disable",
		"permissions.defaultMode": "bypassPermissions", "permissions.deny": `["Read(.env)"]`, "model": "",
		"env.ANTHROPIC_API_KEY": "", "env.CLAUDE_CODE_AUTO_MODE_SERVER": "", "env.CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS": "",
		"env.ANTHROPIC_DEFAULT_OPUS_MODEL": "", "env.ANTHROPIC_MODEL": "",
	} {
		if got := value(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	apply(t, s, st, &ClaudeCode, Setup{Model: "claude-fable-5-2", Fable: true})
	if value("env.ANTHROPIC_MODEL") != "claude-fable-5-2" || value("env.ANTHROPIC_DEFAULT_HAIKU_MODEL") != "claude-fable-5-2" || value("permissions.defaultMode") != "default" {
		t.Error("the Fable setup did not pin both models")
	}
	// Unlocked later: both pins go away again.
	apply(t, s, st, &ClaudeCode, Setup{})
	if value("env.ANTHROPIC_MODEL")+value("env.ANTHROPIC_DEFAULT_HAIKU_MODEL") != "" {
		t.Error("the Fable pins stayed")
	}
}

// Claude Code sends ANTHROPIC_API_KEY next to the token. Only an empty value in
// the settings hides the one a terminal has; removing it does not.
func TestClaudeCodeHidesTheUsersOwnKey(t *testing.T) {
	for name, original := range map[string]string{"none": `{}`, "in settings": `{"env":{"ANTHROPIC_API_KEY":"sk-old"}}`} {
		s, st := system(t, map[string]string{".claude/settings.json": original})
		apply(t, s, st, &ClaudeCode, Setup{})
		var got struct{ Env map[string]string }
		data, err := os.ReadFile(claudeSettings(s))
		if err == nil {
			err = json.Unmarshal(data, &got)
		}
		if value, set := got.Env["ANTHROPIC_API_KEY"]; err != nil || !set || value != "" {
			t.Errorf("%s: %s, %v", name, data, err)
		}
		if _, err := st.Restore(); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(claudeSettings(s)); string(data) != original {
			t.Errorf("%s: restored to %s", name, data)
		}
	}
}

func TestClaudeCodeKeepsAModelPreference(t *testing.T) {
	s, st := system(t, map[string]string{".claude/settings.json": `{"model":"opus[1m]"}`})
	apply(t, s, st, &ClaudeCode, Setup{})
	if got := store.Value(claudeSettings(s), store.JSON, "model"); got != "opus[1m]" {
		t.Errorf("model = %q", got)
	}
}

func TestCodexKeepsTheKeyOutOfItsConfig(t *testing.T) {
	config := "approval_policy = \"never\"\nsandbox_mode = \"danger-full-access\"\n"
	s, st := system(t, map[string]string{".codex/config.toml": config, ".codex/auth.json": "{}"})
	apply(t, s, st, &Codex, Setup{Model: "gpt-6.2-sol"})
	data, err := os.ReadFile(filepath.Join(s.Home, ".codex", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), key) || !strings.HasPrefix(string(data), config) || !strings.Contains(string(data), store.Quote(codexKey(s))) {
		t.Errorf("config.toml:\n%s", data)
	}
	if auth, _ := os.ReadFile(filepath.Join(s.Home, ".codex", "auth.json")); string(auth) != "{}" {
		t.Errorf("auth.json was changed: %s", auth)
	}
	s.OS, s.State = "windows", `C:\Users\Some One\AppData\Roaming\lingqu`
	if got := codexChanges(s, Setup{Model: "m"})[1].Ops[3]; !strings.Contains(*got.Value, `command = "cmd"`) || !strings.Contains(*got.Value, `C:\\Users\\Some One`) {
		t.Errorf("Windows provider:\n%s", *got.Value)
	}
}

func TestCodexSwitchBackToDefault(t *testing.T) {
	const profile = "[profiles.work]\nmodel = \"profile-model\"\n"
	const original = "model = \"previous\" # my preference\n\n" + profile
	s, st := system(t, map[string]string{".codex/config.toml": original})
	path := filepath.Join(s.Home, ".codex", "config.toml")
	apply(t, s, st, &Codex, Setup{Model: "gpt-6.2-sol"})
	if got := store.Value(path, store.TOML, "model"); got != "gpt-6.2-sol" {
		t.Fatalf("model = %q", got)
	}

	apply(t, s, st, &Codex, Setup{})
	data, err := os.ReadFile(path)
	if err != nil || strings.Count(string(data), "model =") != 1 || !strings.Contains(string(data), profile) {
		t.Errorf("only the profile should still have a model: %s, %v", data, err)
	}
	if _, err := st.Restore(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != original {
		t.Errorf("restored config = %q, %v", data, err)
	}
}

// agy refuses to start when it does not know the mode's name.
func TestAgyAsksBeforeActing(t *testing.T) {
	s, st := system(t, nil)
	apply(t, s, st, &Agy, Setup{})
	data, err := os.ReadFile(filepath.Join(s.Home, ".gemini", "antigravity-cli", "settings.json"))
	if err != nil || !strings.Contains(string(data), `"agentMode": ""`) || !strings.Contains(string(data), `"toolPermission": "request-review"`) {
		t.Errorf("settings = %s, %v", data, err)
	}
	// agy adds keys of its own; restoring then removes ours and what held them.
	config := agyConfig(s)
	data, _ = os.ReadFile(config)
	if err := os.WriteFile(config, []byte(strings.TrimSuffix(strings.TrimSpace(string(data)), "}")+`,"plugins":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Restore(); err != nil {
		t.Fatal(err)
	}
	if data, _ = os.ReadFile(config); strings.Contains(string(data), "gateway") || !strings.Contains(string(data), "plugins") {
		t.Errorf("after restoring: %s", data)
	}
}

func TestConflicts(t *testing.T) {
	s, st := system(t, map[string]string{
		".zshrc": strings.Join([]string{
			"export ANTHROPIC_MODEL=deepseek-v4 # old",
			"export ANTHROPIC_API_KEY=sk-for-my-own-script",
			`export CLAUDE_CODE_AUTO_MODE_SERVER="0"`,
			"export ANTHROPIC_SMALL_FAST_MODEL=a && echo hi",
			"# export ANTHROPIC_DEFAULT_OPUS_MODEL=x",
			"echo ANTHROPIC_MODEL=1",
			`export A=1 \\`,
			"  ANTHROPIC_MODEL=part-of-the-line-above", "",
		}, "\n"),
		".config/fish/config.fish": "set -gx CLAUDE_CODE_USE_BEDROCK 1\n",
	})
	found := ClaudeCode.Conflicts(s)
	var names []string
	for _, c := range found {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, " "); got != "ANTHROPIC_MODEL CLAUDE_CODE_AUTO_MODE_SERVER CLAUDE_CODE_USE_BEDROCK" {
		t.Errorf("found %s", got)
	}
	if len(Codex.Conflicts(s)) != 0 {
		t.Error("Codex has no conflicting variables")
	}
	if err := st.Apply(Disable(found), nil); err != nil {
		t.Fatal(err)
	}
	if left := ClaudeCode.Conflicts(s); len(left) != 0 {
		t.Errorf("still set: %v", left)
	}
}

func TestConflictsInMovedStartupFiles(t *testing.T) {
	const line = "export ANTHROPIC_MODEL=x\n"
	s, _ := system(t, map[string]string{".zshrc": line, "zsh/.zshrc": line, "xdg/fish/config.fish": "set -gx ANTHROPIC_MODEL x\n"})
	if got := ClaudeCode.Conflicts(s); len(got) != 1 {
		t.Errorf("usual places: %v", got)
	}
	s.Env = func(name string) string {
		return map[string]string{"ZDOTDIR": filepath.Join(s.Home, "zsh"), "XDG_CONFIG_HOME": filepath.Join(s.Home, "xdg")}[name]
	}
	if got := ClaudeCode.Conflicts(s); len(got) != 3 {
		t.Errorf("moved places: %v", got)
	}
	s.Env = func(name string) string { return map[string]string{"ZDOTDIR": s.Home}[name] }
	if got := ClaudeCode.Conflicts(s); len(got) != 1 {
		t.Errorf("one file counted twice: %v", got)
	}
}

// Right after an installation the terminal's PATH does not have the new
// program yet, so the installers' own folders are searched too.
func TestFindAFreshInstallation(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	s, _ := system(t, map[string]string{
		".local/bin/claude.exe":                             "",
		"AppData/Local/Programs/OpenAI/Codex/bin/codex.exe": "",
		"AppData/Local/agy/bin/agy.exe":                     "",
	})
	for _, c := range []*Client{&ClaudeCode, &Codex, &Agy} {
		if path, found := c.Find(s); found {
			t.Errorf("%s found at %s without its Windows name", c.ID, path)
		}
	}
	s.OS = "windows"
	s.Env = func(name string) string {
		return map[string]string{"LOCALAPPDATA": filepath.Join(s.Home, "AppData", "Local")}[name]
	}
	for _, c := range []*Client{&ClaudeCode, &Codex, &Agy} {
		if _, found := c.Find(s); !found || c.OnPath() {
			t.Errorf("%s: found = %v, on PATH = %v", c.ID, found, c.OnPath())
		}
	}
}

func TestTrialOutput(t *testing.T) {
	trial := failed("a\n\nERROR: Reconnecting... 5/5\nERROR: 402 x\nERROR: 402 x\r\n")
	long := failed("API Error: 502 {\"type\":\"" + strings.Repeat("长", 500) + "\"}")
	if !long.Unavailable() || len([]rune(long.Output)) != 201 {
		t.Errorf("long trial = %+v", long)
	}
	if failed("listening on port 5020, took 502 ms").Unavailable() {
		t.Error("a number in passing counts as a gateway error")
	}
	agy := failed("error: no capacity\nAGY_ERROR: {\"short_error\":\"api_error (code 503): no capacity\"}\n")
	if agy.Output != "error: no capacity" || !agy.Unavailable() || agy.PaymentRequired() || trial.Unavailable() {
		t.Errorf("agy trial = %+v", agy)
	}
	for output, want := range map[string]bool{
		"API Error: 402 {}": true, "unexpected status 402 Payment Required: x": true, "HTTP 402": true, `error code: 402`: true,
		"dial tcp 10.1.14.402:443: refused": false, "request id 4021402": false, "took 402 ms": false, "Error: dial tcp 1.2.3.4:402": false,
	} {
		if got := failed(output).PaymentRequired(); got != want {
			t.Errorf("PaymentRequired(%q) = %v", output, got)
		}
	}
	if trial.Output != "a\nERROR: 402 x" || !trial.PaymentRequired() || (Trial{OK: true, full: "HTTP 402"}).PaymentRequired() {
		t.Errorf("trial = %+v", trial)
	}
}

func TestHasApp(t *testing.T) {
	for _, c := range []struct {
		name, os, file, content string
		client                  *Client
		want                    bool
	}{
		{"shared folder", "darwin", "Apps/ChatGPT.app/Contents/Info.plist", "com.openai.codex", &Codex, true},
		{"own folder", "darwin", "Applications/Antigravity.app/Contents/Info.plist", "com.google.antigravity", &Agy, true},
		{"the older ChatGPT app", "darwin", "Apps/ChatGPT.app/Contents/Info.plist", "com.openai.chat", &Codex, false},
		{"Store package", "windows", "Local/Packages/OpenAI.Codex_2p2nqsd0c76g0/x", "", &Codex, true},
		{"Claude package", "windows", "Local/Packages/Claude_pzs8sxrjxfjjc/x", "", &ClaudeCode, true},
		{"installer", "windows", "Local/Programs/antigravity/Antigravity.exe", "", &Agy, true},
		{"another client's app", "windows", "Local/Packages/Claude_pzs8sxrjxfjjc/x", "", &Codex, false},
		{"unknown system", "linux", "Apps/ChatGPT.app/Contents/Info.plist", "com.openai.codex", &Codex, false},
	} {
		s, _ := system(t, map[string]string{c.file: c.content})
		s.OS, s.Apps = c.os, filepath.Join(s.Home, "Apps")
		s.Env = func(name string) string {
			if name == "LOCALAPPDATA" {
				return filepath.Join(s.Home, "Local")
			}
			return ""
		}
		if got := c.client.HasApp(s); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// A model counts as the user's only while the client points at Lingqu.
func TestSavedModel(t *testing.T) {
	for _, c := range []*Client{&ClaudeCode, &Codex, &Agy} {
		s, st := system(t, nil)
		if got := c.SavedModel(s); got != "" {
			t.Errorf("%s: %q before anything is set up", c.ID, got)
		}
		apply(t, s, st, c, Setup{Model: "some-model"})
		if got := c.SavedModel(s); got != "some-model" {
			t.Errorf("%s: model = %q", c.ID, got)
		}
		apply(t, s, st, c, Setup{})
		if got := c.SavedModel(s); got != "" {
			t.Errorf("%s: %q after going back to the default", c.ID, got)
		}
	}
	for name, elsewhere := range map[string]struct {
		c          *Client
		path, data string
	}{
		"claude": {&ClaudeCode, ".claude/settings.json", `{"env":{"ANTHROPIC_BASE_URL":"https://other.example","ANTHROPIC_AUTH_TOKEN":"sk-x","ANTHROPIC_MODEL":"m"}}`},
		"codex":  {&Codex, ".codex/config.toml", "model_provider = \"other\"\nmodel = \"m\"\n"},
		"agy":    {&Agy, ".gemini/config/config.json", `{"gateway":{"url":"https://other.example","apiKey":"sk-x"},"models":{"defaultModelId":"m"}}`},
	} {
		s, _ := system(t, map[string]string{elsewhere.path: elsewhere.data, "state/keys/openai.key": key})
		if got := elsewhere.c.SavedModel(s); got != "" {
			t.Errorf("%s: took another provider's model: %q", name, got)
		}
	}

	// Both pins alike are the wizard's own; a different second one is not.
	s, st := system(t, nil)
	apply(t, s, st, &ClaudeCode, Setup{Model: "claude-fable-5-2", Fable: true})
	if got := ClaudeCode.SavedModel(s); got != "" {
		t.Errorf("took the way around a locked account for a choice: %q", got)
	}
	s, _ = system(t, map[string]string{".claude/settings.json": `{"env":{"ANTHROPIC_BASE_URL":"` + gateway.API + `","ANTHROPIC_AUTH_TOKEN":"` + key + `","ANTHROPIC_MODEL":"claude-opus-5-5","ANTHROPIC_DEFAULT_HAIKU_MODEL":"claude-haiku-5-5"}}`})
	if got := ClaudeCode.SavedModel(s); got != "claude-opus-5-5" {
		t.Errorf("model = %q", got)
	}
}
