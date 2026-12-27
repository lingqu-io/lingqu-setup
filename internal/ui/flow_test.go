package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/lingqu-io/lingqu-setup/internal/client"
	"github.com/lingqu-io/lingqu-setup/internal/gateway"
	"github.com/lingqu-io/lingqu-setup/internal/store"
)

const (
	claudeKey = "sk-claude-0123456789abcdef"
	openaiKey = "sk-openai-0123456789abcdef"
	kiroKey   = "sk-kiro-000123456789abcdef"
)

// rig is a machine with stand-ins for the gateway and the official clients.
type rig struct {
	*Flow
	t      *testing.T
	home   string
	opened []string
	china  bool   // what the website says about the connection
	script string // the install script on the website
}

func newRig(t *testing.T, locked bool) *rig {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in clients are shell scripts")
	}
	rig := &rig{t: t, home: t.TempDir()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/site-config" {
			_, _ = fmt.Fprintf(w, `{"mainland_china":%v}`, rig.china)
			return
		}
		if r.URL.Path == "/setup.sh" && rig.script != "" {
			_, _ = w.Write([]byte(rig.script))
			return
		}
		models := map[string]string{
			claudeKey: `{"id":"claude-opus-5-5","supported_endpoint_types":["anthropic"]},{"id":"claude-fable-5-2","supported_endpoint_types":["anthropic"]}`,
			kiroKey:   `{"id":"claude-opus-5-5","supported_endpoint_types":["anthropic"]},{"id":"claude-sonnet-4-5","supported_endpoint_types":["anthropic"]}`,
			openaiKey: `{"id":"gpt-6.1-sol","supported_endpoint_types":["openai-response"]},{"id":"gpt-6.2-sol","supported_endpoint_types":["openai-response"]}`,
		}
		if r.URL.Path == "/api/model-prices" {
			_, _ = w.Write([]byte(`{"models":[{"model":"claude-opus-5-5","market_group":"Claude (官方)","input_micros_per_million":1200000,"output_micros_per_million":6000000},{"model":"claude-fable-5-2","market_group":"Claude (官方)"},{"model":"claude-opus-5-5","market_group":"Claude (Kiro)"},{"model":"claude-sonnet-4-5","market_group":"Claude (Kiro)"}]}`))
			return
		}
		list, ok := models[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":[` + list + `]}`))
	}))
	t.Cleanup(srv.Close)
	r := rig
	bin := filepath.Join(r.home, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	claude := "#!/bin/sh\necho OK\n"
	if locked {
		claude = "#!/bin/sh\ncase \"$*\" in *fable*) echo OK;; *) echo 'API Error: 402 locked'; exit 1;; esac\n"
	}
	for name, script := range map[string]string{"claude": claude, "codex": "#!/bin/sh\necho OK\n"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	system := client.System{OS: "linux", Home: r.home, State: filepath.Join(r.home, "state"), Program: filepath.Join(r.home, ".local", "bin", "lingqu"), Env: func(string) string { return "" }}
	if err := os.MkdirAll(filepath.Dir(system.Program), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(system.Program, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	r.Flow = NewFlow(system, &gateway.Client{API: srv.URL, Site: srv.URL, HTTP: srv.Client()}, func(url string) bool { r.opened = append(r.opened, url); return true }, "zh")
	return r
}

// answer submits and runs everything that follows from it. On the group screen
// an empty answer is Enter without moving the cursor.
func (r *rig) answer(want string, answer string) {
	r.t.Helper()
	if got := r.Screen().ID; got != want {
		r.t.Fatalf("on screen %q, expected %q (%s)", got, want, r.Screen().Fail)
	}
	if s := r.Screen(); want == "groups" && answer == "" {
		answer = s.Options[s.Cursor].ID
	}
	for job := r.Submit(answer); job != nil; {
		if job.Cmd != nil {
			r.t.Fatalf("wanted to run %v", job.Cmd.Args)
		}
		job = job.Run(context.Background())()
	}
}

func (r *rig) settings() map[string]any {
	r.t.Helper()
	data, err := os.ReadFile(filepath.Join(r.home, ".claude", "settings.json"))
	if err != nil {
		r.t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		r.t.Fatal(err)
	}
	return out
}

func TestWholeWizardThenRestore(t *testing.T) {
	r := newRig(t, false)
	s := r.Screen()
	for i, want := range []Option{{Label: "Claude", Tag: "推荐"}, {Label: "Codex", Tag: "推荐"}, {Label: "Antigravity (Gemini)"}, {Label: "Claude (Kiro)"}} {
		if o := s.Options[i]; s.Cursor != 0 || o.On || o.Label != want.Label || o.Tag != want.Tag {
			t.Errorf("cursor on %d, option %d = %+v", s.Cursor, i, o)
		}
	}
	r.Toggle("claude")
	r.Toggle("openai")
	r.answer("groups", "")
	r.answer("account:0", "register")
	if len(r.opened) != 1 || !strings.Contains(r.opened[0], "/register?utm_source=setup") {
		t.Errorf("opened %v", r.opened)
	}
	r.answer("key:0", "short")
	r.answer("key:0", "sk-unknown-0123456789")
	if r.Screen().Fail != r.t2("key.denied") {
		t.Errorf("fail = %q", r.Screen().Fail)
	}
	r.answer("key:0", openaiKey)
	if fail := r.Screen().Fail; !strings.Contains(fail, "OpenAI (官方)") {
		t.Errorf("the wrong group is not named: %q", fail)
	}
	r.answer("key:0", "  "+claudeKey+"\n")
	r.answer("model:0", "")
	r.answer("account:1", "paste")
	r.answer("key:1", openaiKey)
	s = r.Screen()
	want := r.Flow.t("model.default", "client", client.Codex.Name)
	if o := s.Options[s.Cursor]; s.Cursor != 0 || o.ID != "" || o.Label != want || o.Tag != r.t2("recommended") {
		t.Errorf("suggested Codex model = %+v", o)
	}
	r.answer("model:1", s.Options[s.Cursor].ID)
	r.answer("perm", "skip")
	review := strings.Join(r.Screen().Rows, "\n")
	if strings.Contains(review, claudeKey) || strings.Contains(review, openaiKey) || !strings.Contains(review, "bypassPermissions") {
		t.Errorf("review:\n%s", review)
	}
	r.answer("review", "try")
	if !r.Ended() || !r.ok || strings.Count(r.Summary(), "✓") != 2 {
		t.Fatalf("summary:\n%s", r.Summary())
	}
	if got := r.settings(); got["disableAutoMode"] != "disable" || got["permissions"].(map[string]any)["defaultMode"] != "bypassPermissions" {
		t.Errorf("settings = %v", got)
	}
	if config, err := os.ReadFile(filepath.Join(r.home, ".codex", "config.toml")); err != nil || strings.Contains(string(config), "model =") {
		t.Errorf("expected Codex to choose its own model: %s, %v", config, err)
	}

	// The next run starts at the menu and can undo everything.
	again := NewFlow(r.System, r.Gateway, r.Open, "en")
	if again.Screen().ID != "menu" || len(again.configured()) != 2 {
		t.Fatalf("second run: %s %v", again.Screen().ID, again.configured())
	}
	r.Flow = again
	r.answer("menu", "check")
	if !r.ok {
		t.Errorf("check:\n%s", r.Summary())
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "en")
	r.answer("menu", "restore")
	r.answer("restore", "yes")
	for _, path := range []string{".claude/settings.json", ".codex/config.toml", "state"} {
		if _, err := os.Stat(filepath.Join(r.home, path)); !os.IsNotExist(err) {
			t.Errorf("%s is still there after restoring", path)
		}
	}
}

func (r *rig) t2(key string) string { return r.Flow.t(key) }

func (r *rig) exists(path string) bool {
	_, err := os.Stat(filepath.Join(r.home, path))
	return err == nil
}

func TestUninstall(t *testing.T) {
	r := newRig(t, false)
	for _, a := range [][2]string{{"groups", ""}, {"account:0", "paste"}, {"key:0", claudeKey}, {"model:0", ""}, {"perm", "ask"}, {"review", "write"}} {
		r.answer(a[0], a[1])
	}
	// Somebody else's files in the same folder are not ours to delete.
	if err := os.WriteFile(filepath.Join(r.home, "state", "other.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(r.home, ".claude", "settings.json")

	// Only the program can restore the settings, so it outlives a failure.
	if err := os.Chmod(settings, 0o400); err != nil {
		t.Fatal(err)
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	r.StartUninstall()
	if s := r.Screen(); r.Prices() != nil || r.Back() || !strings.Contains(s.Text, "~/.local/bin/lingqu") || s.Options[1].ID != "quit" {
		t.Errorf("screen = %+v", s)
	}
	r.answer("uninstall", "yes")
	if r.ok || !r.exists(".local/bin/lingqu") || !r.exists("state/state.json") || !strings.Contains(r.Summary(), " uninstall") {
		t.Fatalf("after a failed restore:\n%s", r.Summary())
	}

	if err := os.Chmod(settings, 0o600); err != nil {
		t.Fatal(err)
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	r.StartUninstall()
	r.answer("uninstall", "yes")
	if !r.ok || r.exists(".local/bin/lingqu") || r.exists(".claude/settings.json") || r.exists("state/state.json") || r.exists("state/backups") || !r.exists("state/other.txt") {
		t.Errorf("summary:\n%s", r.Summary())
	}
}

func TestUninstallWithNothingToRestore(t *testing.T) {
	r := newRig(t, false)
	r.StartUninstall()
	r.answer("uninstall", "yes")
	if !r.ok || r.exists(".local/bin/lingqu") || strings.Contains(r.Summary(), r.t2("restored.ok")) {
		t.Errorf("summary:\n%s", r.Summary())
	}
	r.StartUninstall()
	r.answer("uninstall", "yes") // there is no file to delete any more
	if r.ok || !strings.Contains(r.Summary(), "✗") {
		t.Errorf("summary:\n%s", r.Summary())
	}
}

// Setting up a second client later must not make the menu forget the first.
func TestLaterRunsRememberEarlierClients(t *testing.T) {
	r := newRig(t, false)
	for _, a := range [][2]string{{"groups", ""}, {"account:0", "paste"}, {"key:0", claudeKey}, {"model:0", ""}, {"perm", "ask"}, {"review", "write"}} {
		r.answer(a[0], a[1])
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "en")
	for _, a := range [][2]string{{"menu", "change"}, {"groups", "openai"}, {"account:0", "paste"}, {"key:0", openaiKey}, {"model:0", "gpt-6.2-sol"}, {"review", "write"}} {
		r.answer(a[0], a[1])
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "en")
	r.answer("menu", "check")
	if !r.ok || strings.Count(r.Summary(), "✓") != 2 {
		t.Errorf("summary:\n%s", r.Summary())
	}
}

func TestCodexDefaultWhenSolIsOutOfStock(t *testing.T) {
	r := newRig(t, false)
	r.catalog = gateway.Catalog{
		Stock: map[gateway.Group]map[string]bool{
			gateway.OpenAI: {"gpt-6.2-sol": false, "gpt-6.1-sol": true},
		},
	}
	r.answer("groups", "openai")
	r.answer("account:0", "paste")
	r.answer("key:0", openaiKey)
	s := r.Screen()
	if s.Cursor != 0 || len(s.Options) != 3 || s.Options[0].ID != "" || s.Options[0].Tag != r.t2("recommended") ||
		s.Options[1].ID != "gpt-6.2-sol" || s.Options[1].Tag != r.t2("restock") || s.Options[2].ID != "gpt-6.1-sol" {
		t.Fatalf("Codex model choices = %+v", s)
	}
	r.answer("model:0", s.Options[2].ID)
	r.answer("review", "write")
	if got := store.Value(filepath.Join(r.home, ".codex", "config.toml"), store.TOML, "model"); got != "gpt-6.1-sol" {
		t.Errorf("explicit choice = %q", got)
	}
}

// The two Claude groups share a client but not their keys or prices.
func TestSwitchingClaudeGroupNeedsItsOwnKey(t *testing.T) {
	r := newRig(t, false)
	for _, a := range [][2]string{{"groups", ""}, {"account:0", "paste"}, {"key:0", kiroKey}} {
		r.answer(a[0], a[1])
	}
	if s := r.Screen(); s.ID != "key:0" || !strings.Contains(s.Fail, "Claude (Kiro)") {
		t.Fatalf("a Kiro key passed for Claude (官方): %s %q", s.ID, s.Fail)
	}
	for _, a := range [][2]string{{"key:0", claudeKey}, {"model:0", ""}, {"perm", "ask"}, {"review", "write"}} {
		r.answer(a[0], a[1])
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	r.answer("menu", "change")
	r.Toggle("kiro")
	r.answer("groups", "")
	if s := r.Screen(); s.ID != "account:0" || s.Options[0].ID != "paste" {
		t.Fatalf("offered the other group's key: %+v", s.Options)
	}
	for _, a := range [][2]string{{"account:0", "paste"}, {"key:0", kiroKey}, {"model:0", ""}, {"perm", "ask"}, {"review", "write"}} {
		r.answer(a[0], a[1])
	}
	if env := r.settings()["env"].(map[string]any); env["ANTHROPIC_AUTH_TOKEN"] != kiroKey {
		t.Errorf("env = %v", env)
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	r.answer("menu", "key")
	if s := r.Screen(); s.Options[0].ID != "saved" {
		t.Errorf("the group's own key is no longer offered: %+v", s.Options)
	}
}

func TestOutOfStock(t *testing.T) {
	stock := gateway.Catalog{
		Default: map[gateway.Group]string{gateway.Claude: "claude-opus-5-5", gateway.Kiro: "claude-opus-5-5"},
		Stock: map[gateway.Group]map[string]bool{
			gateway.Claude: {"claude-opus-5-5": false, "claude-fable-5-2": true},
			gateway.Kiro:   {"claude-opus-5-5": false, "claude-sonnet-4-5": false},
		}}
	r := newRig(t, false)
	r.catalog = stock
	if s := r.Screen(); s.Options[0].Tag != "推荐" || s.Options[3].Tag != "等待补货" {
		t.Errorf("groups: %+v", s.Options)
	}
	r.answer("groups", "")
	r.answer("account:0", "paste")
	r.answer("key:0", claudeKey)
	if s := r.Screen(); s.Options[0].Tag != "等待补货" || s.Options[s.Cursor].ID != "claude-fable-5-2" || s.Options[s.Cursor].Tag != "推荐" || !strings.Contains(s.Text, "claude-opus-5-5") {
		t.Errorf("models: %+v", s)
	}

	// A group without any stock can be set up, but is not sent a request.
	if err := os.WriteFile(filepath.Join(r.home, "bin", "claude"), []byte("#!/bin/sh\necho called; exit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	r.catalog = stock
	r.Toggle("kiro")
	for _, a := range [][2]string{{"groups", ""}, {"account:0", "paste"}, {"key:0", kiroKey}, {"model:0", ""}, {"perm", "ask"}} {
		r.answer(a[0], a[1])
	}
	if s := r.Screen(); s.Options[0].ID != "write" {
		t.Errorf("a trial is offered: %+v", s.Options)
	}
	r.answer("review", "write")
	written := r.Summary()
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	r.catalog = stock
	r.answer("menu", "check")
	for _, summary := range []string{written, r.Summary()} {
		if !strings.Contains(summary, "Claude (Kiro) 正在等待补货") || strings.Contains(summary, "✗") {
			t.Errorf("summary:\n%s", summary)
		}
	}

	// The suggestion moves on to a group that has stock. The price list tells,
	// which arrives when the question is already on screen.
	stock.Stock[gateway.Claude]["claude-fable-5-2"] = false
	for keys, want := range map[string]string{"": "openai", "down": "openai", "down down": "antigravity", "space": "claude"} {
		r := newRig(t, false)
		m := r.openTUI()
		m.press(strings.Fields(keys)...)
		m.Update(pricesMsg(func() *Job { r.catalog = stock; return nil }))
		if s := r.Screen(); s.Options[m.cursor].ID != want || s.Options[0].Tag != "等待补货" || s.Options[1].Tag != "推荐" {
			t.Errorf("after %q on option %d of %+v", keys, m.cursor, s.Options)
		}
	}
	// Antigravity is never suggested in their place.
	stock.Stock[gateway.OpenAI] = map[string]bool{"gpt-6.2-sol": false}
	r = newRig(t, false)
	r.catalog = stock
	if s := r.Screen(); s.Cursor != 0 || s.Options[2].Tag != "" {
		t.Errorf("suggested option %d of %+v", s.Cursor, s.Options)
	}
}

func TestLockedAccountGetsFable(t *testing.T) {
	r := newRig(t, true)
	r.answer("groups", "")
	r.answer("account:0", "paste")
	r.answer("key:0", claudeKey)
	r.answer("model:0", "")
	r.answer("perm", "ask")
	r.answer("review", "try")
	env := r.settings()["env"].(map[string]any)
	if !r.ok || env["ANTHROPIC_MODEL"] != "claude-fable-5-2" || env["ANTHROPIC_DEFAULT_HAIKU_MODEL"] != "claude-fable-5-2" {
		t.Errorf("env = %v\n%s", env, r.Summary())
	}
}

// The check must not report on a client that points somewhere else by now.
// Only visitors from mainland China install from the mirror, and only what the
// mirror has.
func TestMirrorIsForChina(t *testing.T) {
	for _, china := range []bool{false, true} {
		r := newRig(t, false)
		r.china = china
		if err := os.RemoveAll(filepath.Join(r.home, "bin")); err != nil {
			t.Fatal(err)
		}
		asked := 0
		mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			asked++
			w.WriteHeader(http.StatusBadGateway)
		}))
		defer mirror.Close()
		r.Mirror = client.Mirror{Registry: mirror.URL, HTTP: mirror.Client()}
		r.Prices().Run(context.Background())()
		for _, a := range [][2]string{{"groups", ""}, {"account:0", "paste"}, {"key:0", claudeKey}, {"model:0", ""}, {"perm", "ask"}} {
			r.answer(a[0], a[1])
		}
		rows, job := strings.Join(r.Screen().Rows, "\n"), r.Submit("write")
		if official := job.Cmd != nil; official == china || strings.Contains(rows, "npm: @anthropic-ai/claude-code") != china || strings.Contains(rows, "claude.ai/install") == china {
			t.Errorf("china %v: official installer %v\n%s", china, official, rows)
		}
		if china {
			job.Run(context.Background())()
			if fail := r.Screen().Fail; asked != 1 || !strings.Contains(fail, "@anthropic-ai/claude-code/latest: HTTP 502") || strings.Contains(fail, mirror.URL) || !strings.Contains(fail, "claude.ai/install") {
				t.Errorf("asked %d times: %q", asked, fail)
			}
			if r.exists(filepath.Join(r.home, ".claude", "settings.json")) {
				t.Error("settings were written without the client")
			}
		}
		r.parts[0].client = &client.Agy
		if job := r.install(0, false); job.Cmd == nil {
			t.Errorf("china %v: Antigravity CLI is not on the mirror", china)
		}
	}
}

func TestCheckWithoutAKey(t *testing.T) {
	r := newRig(t, false)
	for _, a := range [][2]string{{"groups", ""}, {"account:0", "paste"}, {"key:0", claudeKey}, {"model:0", ""}, {"perm", "ask"}, {"review", "write"}} {
		r.answer(a[0], a[1])
	}
	_ = os.WriteFile(filepath.Join(r.home, ".claude", "settings.json"), []byte(`{"env":{"ANTHROPIC_BASE_URL":"https://other.example"}}`), 0o600)
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "en")
	r.answer("menu", "check")
	if r.ok || !strings.Contains(r.Summary(), r.t2("try.nokey")) || strings.Contains(r.Summary(), "••••") {
		t.Errorf("summary:\n%s", r.Summary())
	}
}

// The price list may arrive, or fail to, while something else is running.
func TestPricesDoNotEndOtherWork(t *testing.T) {
	r := newRig(t, false)
	m := &tui{flow: r.Flow, ctx: context.Background(), cancel: func() {}, dark: true, busy: "checking"}
	for _, prices := range []func() *Job{func() *Job { return nil }, func() *Job { r.catalog.Prices = map[gateway.Group]gateway.Price{}; return nil }} {
		if m.Update(pricesMsg(prices)); m.busy == "" {
			t.Fatal("the running job was taken for finished")
		}
	}
}

func TestProgressRenewsTheLabel(t *testing.T) {
	m := &tui{flow: newRig(t, false).Flow, ctx: context.Background(), cancel: func() {}}
	loaded := 0
	m.start(&Job{Label: "installing", Run: func(context.Context) func() *Job { return func() *Job { return nil } }, Progress: func() string {
		loaded++
		return fmt.Sprintf("installing %d", loaded)
	}})
	m.jobs.Wait()
	for _, want := range []string{"installing 1", "installing 2"} {
		if m.Update(tickMsg{}); m.busy != want {
			t.Errorf("label %q, expected %q", m.busy, want)
		}
	}
	if m.start(nil); m.busy != "" || m.progress != nil {
		t.Error("the label outlived the job")
	}
}

func TestBrokenSettingsStopTheWizard(t *testing.T) {
	r := newRig(t, false)
	path := filepath.Join(r.home, ".claude", "settings.json")
	_ = os.Mkdir(filepath.Dir(path), 0o755)
	_ = os.WriteFile(path, []byte("{ broken"), 0o600)
	r.answer("groups", "")
	r.answer("account:0", "paste")
	r.answer("key:0", claudeKey)
	r.answer("model:0", "")
	r.answer("perm", "skip")
	if s := r.Screen(); s.Fail == "" || len(s.Options) != 1 {
		t.Errorf("review = %+v", s)
	}
	if data, _ := os.ReadFile(path); string(data) != "{ broken" {
		t.Errorf("file changed: %s", data)
	}
}

func TestFailedWriteIsExplained(t *testing.T) {
	r := newRig(t, false)
	whole, partly := r.notWritten(errors.New("x")), r.notWritten(fmt.Errorf("%w: file", store.ErrNotUndone))
	if !strings.Contains(whole, "原文件保持不变") || strings.Contains(partly, "原文件保持不变") || !strings.Contains(partly, " restore") {
		t.Errorf("messages: %q, %q", whole, partly)
	}
}

func TestClaudeGroupsExcludeEachOther(t *testing.T) {
	r := newRig(t, false)
	r.Toggle("claude")
	r.Toggle("kiro")
	if !slices.Equal(r.groups, []gateway.Group{gateway.Kiro}) {
		t.Errorf("groups = %v", r.groups)
	}
	r.System.IsRoot = true
	r.answer("groups", "")
	r.answer("account:0", "paste")
	r.answer("key:0", kiroKey)
	r.answer("model:0", "")
	if s := r.Screen(); len(s.Options) != 1 || s.Options[0].ID != "ask" || s.Warn == "" {
		t.Errorf("root is offered %+v", s.Options)
	}
}

// installApps puts the vendors' desktop apps on the machine.
func (r *rig) installApps() {
	r.t.Helper()
	r.System.OS, r.System.Apps = "darwin", filepath.Join(r.home, "Apps")
	for name, id := range map[string]string{"Claude.app": "com.anthropic.claudefordesktop", "ChatGPT.app": "com.openai.codex"} {
		dir := filepath.Join(r.System.Apps, name, "Contents")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "Info.plist"), []byte("<string>"+id+"</string>"), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *rig) removeCommands() {
	r.t.Helper()
	if err := os.RemoveAll(filepath.Join(r.home, "bin")); err != nil {
		r.t.Fatal(err)
	}
}

func TestDesktopAppsNeedNoCommand(t *testing.T) {
	r := newRig(t, false)
	r.installApps()
	r.removeCommands()
	r.Toggle("claude")
	r.Toggle("openai")
	for _, a := range [][2]string{{"groups", ""}, {"account:0", "paste"}, {"key:0", claudeKey}, {"model:0", ""}, {"app:0", "app"}, {"account:1", "paste"}, {"key:1", openaiKey}, {"model:1", ""}, {"app:1", "app"}} {
		r.answer(a[0], a[1])
	}
	s := r.Screen()
	if rows := strings.Join(s.Rows, "\n"); s.ID != "review" || s.Options[0].ID != "write" || strings.Contains(rows, "install.sh") || strings.Contains(rows, claudeKey) || !strings.Contains(rows, "claude-desktop.json") {
		t.Errorf("%s %+v\n%s", s.ID, s.Options, rows)
	}
	r.answer("review", "write") // fails if it wants to run an installer
	file := client.ImportFile(r.System)
	if sum := r.Summary(); r.ok || !strings.Contains(sum, file) || !strings.Contains(sum, r.Flow.t("done.app", "app", "ChatGPT")) || strings.Contains(sum, "downloads.claude.ai") {
		t.Errorf("summary:\n%s", sum)
	}
	if got := r.settings()["permissions"].(map[string]any)["defaultMode"]; got != "default" {
		t.Errorf("permissions = %v without having asked", got)
	}
	data, err := os.ReadFile(file)
	var got map[string]string
	if err != nil || json.Unmarshal(data, &got) != nil || got["inferenceGatewayApiKey"] != claudeKey || got["inferenceGatewayBaseUrl"] != gateway.API {
		t.Errorf("import file = %s, %v", data, err)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("others can read the import file: %v, %v", info.Mode(), err)
	}

	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "en")
	r.china = true
	r.Prices().Run(context.Background())()
	r.answer("menu", "check")
	if sum := r.Summary(); strings.Contains(sum, "✗") || !strings.Contains(sum, "downloads.claude.ai") {
		t.Errorf("check:\n%s", sum)
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "en")
	r.answer("menu", "restore")
	r.answer("restore", "yes")
	if r.exists(file) || !strings.Contains(r.Summary(), r.Flow.t("restored.import", "app", "Claude")) {
		t.Errorf("after restoring:\n%s", r.Summary())
	}
}

func TestDesktopAppsBesideCommands(t *testing.T) {
	r := newRig(t, false)
	r.installApps()
	r.Toggle("claude")
	r.Toggle("openai")
	for _, a := range [][2]string{{"groups", ""}, {"account:0", "paste"}, {"key:0", claudeKey}, {"model:0", ""}, {"account:1", "paste"}, {"key:1", openaiKey}, {"model:1", ""}, {"perm", "skip"}, {"review", "try"}} {
		r.answer(a[0], a[1])
	}
	if sum := r.Summary(); !r.ok || strings.Count(sum, "✓") != 2 || !strings.Contains(sum, client.ImportFile(r.System)) || !strings.Contains(sum, r.Flow.t("done.shared", "app", "ChatGPT")) {
		t.Errorf("summary:\n%s", sum)
	}

	// Asked for as well, the command is installed as before.
	r = newRig(t, false)
	r.installApps()
	r.removeCommands()
	for _, a := range [][2]string{{"groups", ""}, {"account:0", "paste"}, {"key:0", claudeKey}, {"model:0", ""}, {"app:0", "both"}, {"perm", "ask"}} {
		r.answer(a[0], a[1])
	}
	if s := r.Screen(); s.ID != "review" {
		t.Fatalf("on screen %q", s.ID)
	}
	if job := r.Submit("write"); job == nil || job.Cmd == nil {
		t.Error("Claude Code is not installed")
	}
}

func TestLanguagesMatch(t *testing.T) {
	place := regexp.MustCompile(`\{\w+\}`)
	for _, lang := range languages[1:] {
		if len(texts[lang]) != len(texts["zh"]) {
			t.Errorf("%s has %d texts, zh has %d", lang, len(texts[lang]), len(texts["zh"]))
		}
		for key, zh := range texts["zh"] {
			got, ok := texts[lang][key]
			if !ok || (got == "") != (zh == "") {
				t.Errorf("%s: %s is missing", lang, key)
			}
			a, b := place.FindAllString(zh, -1), place.FindAllString(got, -1)
			slices.Sort(a)
			slices.Sort(b)
			if !slices.Equal(a, b) {
				t.Errorf("%s: %s has places %v, zh has %v", lang, key, b, a)
			}
		}
	}
	used := regexp.MustCompile(`\b(?:t|say|fail)\("([a-z.]+)"`)
	for _, file := range []string{"flow.go", "tui.go", "plain.go", "update.go"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range used.FindAllStringSubmatch(string(data), -1) {
			if _, ok := texts["zh"][m[1]]; !ok && !strings.HasSuffix(m[1], ".") {
				t.Errorf("%s uses unknown text %q", file, m[1])
			}
		}
	}
}

// Every screen must fit the window at the sizes people actually use, with the
// warnings and the notes about cost shown whole.
func TestScreensFit(t *testing.T) {
	squeeze := func(text string) string { return strings.Join(strings.Fields(ansi.Strip(text)), "") }
	for _, size := range [][2]int{{80, 24}, {60, 20}, {40, 14}} {
		for i := range 2 * len(languages) {
			lang, apps := languages[i/2], i%2 == 1
			r := newRig(t, false)
			r.lang = lang
			if apps {
				r.installApps()
				r.removeCommands()
				r.china = true
			}
			m := &tui{flow: r.Flow, ctx: context.Background(), cancel: func() {}, dark: true}
			m.enter()
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			check := func() {
				t.Helper()
				view, s := m.draw(), r.Screen()
				lines := strings.Split(view, "\n")
				if len(lines) > size[1] {
					t.Errorf("%v %s %s: %d lines", size, lang, r.screen, len(lines))
				}
				for _, line := range lines {
					if w := ansi.StringWidth(line); w > size[0] {
						t.Errorf("%v %s %s: line is %d wide: %s", size, lang, r.screen, w, ansi.Strip(line))
					}
				}
				if s.ID == "model:1" && !strings.Contains(squeeze(view), squeeze("❯ "+s.Options[0].Label)) {
					t.Errorf("%v %s: Codex default is hidden:\n%s", size, lang, ansi.Strip(view))
				}
				if size[0] < 60 && s.ID != "model:1" && s.ID != "groups" {
					return
				}
				want := []string{s.Title, s.Text, s.Warn, s.Fail}
				if len(s.Options) > 0 {
					want = append(want, "❯", s.Options[m.cursor].Hint)
				}
				for _, text := range want {
					if !strings.Contains(squeeze(view), squeeze(text)) {
						t.Errorf("%v %s %s: not shown whole: %s\n%s", size, lang, r.screen, text, ansi.Strip(view))
					}
				}
			}
			for _, a := range [][2]string{{"groups", ""}, {"account:0", "register"}, {"key:0", openaiKey}, {"key:0", claudeKey}, {"model:0", ""}, {"account:1", "create"}, {"key:1", openaiKey}, {"model:1", "gpt-6.2-sol"}, {"perm", "skip"}, {"review", "write"}} {
				if a[0] == "groups" {
					check()
					r.Toggle("claude")
					r.Toggle("openai")
					check()
					r.catalog.Prices = map[gateway.Group]gateway.Price{gateway.OpenAI: {Model: "gpt-6.2-sol", Input: 0.4, Output: 2}}
					m.cursor = 1
				}
				if apps && a[0] == "perm" {
					continue // about the command only
				}
				check()
				r.answer(a[0], a[1])
				m.enter()
				if strings.HasPrefix(r.screen, "app:") {
					check()
					r.answer(r.screen, "app")
					m.enter()
				}
			}
			check()
			r.screen, r.latest = "update", "10.20.30"
			m.enter()
			check()
			r.StartUninstall()
			m.enter()
			check()
			r.answer("uninstall", "yes")
			m.enter()
			check()
		}
	}
}

func TestWrapped(t *testing.T) {
	for _, c := range []struct {
		text  string
		width int
		want  string
	}{
		{"Claude Code 会直接运行命令。", 18, "Claude Code 会直接|运行命令。"},
		{"请只在信任的项目里用，并先", 20, "请只在信任的项目里|用，并先"},
		{"  long words wrap", 12, "  long words|  wrap"},
		{"  https://lingqu.io/register", 12, "  https://li|  ngqu.io/re|  gister"},
		{"a\nb", 10, "a|b"},
	} {
		if got := strings.Join(wrapped(c.text, c.width), "|"); got != c.want {
			t.Errorf("wrapped(%q, %d) = %q, want %q", c.text, c.width, got, c.want)
		}
	}
}

// press sends keys to the interface and runs the work they start to its end.
func (m *tui) press(keys ...string) {
	for _, key := range keys {
		msg := map[string]tea.KeyPressMsg{
			"enter": {Code: tea.KeyEnter}, "up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "esc": {Code: tea.KeyEscape}, "space": {Code: tea.KeySpace, Text: " "},
		}[key]
		if msg.Code == 0 {
			msg = tea.KeyPressMsg{Code: rune(key[0]), Text: key}
		}
		_, cmd := m.Update(msg)
		for cmd != nil {
			switch out := cmd().(type) {
			case tea.BatchMsg:
				cmd = out[0]
			case doneMsg:
				_, cmd = m.Update(out)
			default:
				cmd = nil
			}
		}
	}
}

// openTUI starts the interface in an 80 by 24 window.
func (r *rig) openTUI() *tui {
	m := &tui{flow: r.Flow, ctx: context.Background(), cancel: func() {}, dark: true}
	m.enter()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return m
}

// The next screen must be about the group the user went to, whether they press
// Enter on it or tick it first.
func TestGroupUnderTheCursorIsChosen(t *testing.T) {
	r := newRig(t, false)
	m := r.openTUI()
	chosen := func(want ...gateway.Group) {
		t.Helper()
		var got []gateway.Group
		for _, p := range r.parts {
			got = append(got, p.group)
		}
		if s := r.Screen(); s.ID != "account:0" || !slices.Equal(got, want) || !strings.Contains(s.Title, r.groupName(want[0])) {
			t.Errorf("%s %q is about %v, expected %v", s.ID, s.Title, got, want)
		}
	}
	m.press("down", "down", "enter")
	chosen(gateway.Antigravity)
	m.press("esc", "enter") // the cursor is still there
	chosen(gateway.Antigravity)
	m.press("esc", "up", "enter")
	chosen(gateway.OpenAI)
	m.press("esc", "down", "space", "enter")
	chosen(gateway.Antigravity)
	m.press("esc", "up", "up", "space", "enter")
	chosen(gateway.Claude, gateway.Antigravity)
}

// Looking at the groups and going back must not change what the menu is about.
func TestMenuKeepsToConfiguredGroups(t *testing.T) {
	r := newRig(t, false)
	for _, a := range [][2]string{{"groups", "openai"}, {"account:0", "paste"}, {"key:0", openaiKey}, {"model:0", ""}, {"review", "write"}} {
		r.answer(a[0], a[1])
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	r.answer("menu", "change")
	r.Toggle("claude")
	r.Back()
	r.answer("menu", "key")
	if s := r.Screen(); len(r.parts) != 1 || !strings.Contains(s.Title, "OpenAI (官方)") {
		t.Errorf("%d parts, %q", len(r.parts), s.Title)
	}
}

// enter answers the current screen the way Enter does, without moving.
func (r *rig) enter(want string) {
	r.t.Helper()
	s := r.Screen()
	r.answer(want, s.Options[s.Cursor].ID)
}

// twoClients sets up Claude Code and Codex, each with a model of its own.
func (r *rig) twoClients() {
	r.t.Helper()
	r.Toggle("claude")
	r.Toggle("openai")
	for _, a := range [][2]string{{"groups", ""}, {"account:0", "paste"}, {"key:0", claudeKey}, {"model:0", "claude-fable-5-2"}, {"account:1", "paste"}, {"key:1", openaiKey}, {"model:1", "gpt-6.1-sol"}, {"perm", "ask"}, {"review", "write"}} {
		r.answer(a[0], a[1])
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
}

// models are the ones Claude Code and Codex are set to.
func (r *rig) models() [2]string {
	return [2]string{client.ClaudeCode.SavedModel(r.System), client.Codex.SavedModel(r.System)}
}

// Pressing Enter all the way through a later run changes nothing.
func TestLaterRunsKeepTheModel(t *testing.T) {
	r := newRig(t, false)
	r.twoClients()
	want := [2]string{"claude-fable-5-2", "gpt-6.1-sol"}
	if got := r.models(); got != want {
		t.Fatalf("models = %v", got)
	}
	r.answer("menu", "change")
	r.Toggle("claude")
	r.Toggle("openai")
	for _, screen := range []string{"groups", "account:0", "model:0", "account:1", "model:1", "perm"} {
		r.enter(screen)
	}
	if rows := r.Screen().Rows; !slices.Equal(rows, []string{r.t2("review.same")}) {
		t.Errorf("about to change %q", rows)
	}
	r.answer("review", "write")
	if got := r.models(); got != want {
		t.Errorf("models = %v", got)
	}

	// The default can still be chosen, and is remembered on the way back.
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	for _, a := range [][2]string{{"menu", "change"}, {"groups", "openai"}, {"account:0", "saved"}, {"model:0", ""}} {
		r.answer(a[0], a[1])
	}
	r.Back()
	if s := r.Screen(); s.ID != "model:0" || s.Cursor != 0 {
		t.Errorf("back on %s, option %d", s.ID, s.Cursor)
	}

	// The model goes with the group: the other Claude group has its own prices.
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	for _, a := range [][2]string{{"menu", "change"}, {"groups", "kiro"}} {
		r.answer(a[0], a[1])
	}
	if r.parts[0].model != nil {
		t.Errorf("took %q over to another group", *r.parts[0].model)
	}
}

// Fable for a locked account is a way out, not the user's choice.
func TestLockedAccountGoesBackToTheDefault(t *testing.T) {
	r := newRig(t, true)
	for _, a := range [][2]string{{"groups", ""}, {"account:0", "paste"}, {"key:0", claudeKey}, {"model:0", ""}, {"perm", "ask"}, {"review", "try"}} {
		r.answer(a[0], a[1])
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	r.answer("menu", "key")
	r.answer("account:0", "saved")
	if s := r.Screen(); s.ID != "model:0" || s.Options[s.Cursor].ID != "" {
		t.Errorf("%s suggests %+v", s.ID, s.Options[s.Cursor])
	}
}

func TestChangeOneKeyOfSeveral(t *testing.T) {
	r := newRig(t, false)
	r.twoClients()
	m := r.openTUI()
	m.press("down", "enter")
	if s := r.Screen(); s.ID != "which" || len(s.Options) != 2 || s.Text == "" {
		t.Fatalf("screen = %+v", s)
	}
	m.press("down", "enter")
	s := r.Screen()
	if s.ID != "account:0" || len(r.parts) != 1 || !strings.Contains(s.Title, "OpenAI (官方)") || s.Options[s.Cursor].ID != "paste" {
		t.Fatalf("screen = %+v", s)
	}
	m.press("esc")
	if s := r.Screen(); s.ID != "which" || s.Options[m.cursor].ID != "openai" {
		t.Errorf("back on %s, option %d", s.ID, m.cursor)
	}
	r.Toggle("claude")
	r.Toggle("openai")
	r.answer("which", "")
	if len(r.parts) != 2 {
		t.Errorf("ticked two groups, got %d", len(r.parts))
	}

	// The group left alone is still set up afterwards.
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	for _, a := range [][2]string{{"menu", "key"}, {"which", "openai"}, {"account:0", "paste"}, {"key:0", openaiKey}} {
		r.answer(a[0], a[1])
	}
	r.enter("model:0")
	r.answer("review", "write")
	if got := r.configured(); !slices.Equal(got, []gateway.Group{gateway.Claude, gateway.OpenAI}) || r.models() != [2]string{"claude-fable-5-2", "gpt-6.1-sol"} {
		t.Errorf("groups %v, models %v", got, r.models())
	}
}

// Going back shows the answer that was given, not the usual suggestion.
func TestBackKeepsTheAnswer(t *testing.T) {
	r := newRig(t, false)
	if err := os.WriteFile(filepath.Join(r.home, ".zshrc"), []byte("export ANTHROPIC_MODEL=x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.installApps()
	r.removeCommands()
	answers := [][2]string{{"groups", "claude"}, {"account:0", "create"}, {"key:0", claudeKey}, {"model:0", "claude-fable-5-2"}, {"app:0", "both"}, {"perm", "ask"}, {"env", "keep"}}
	for _, a := range answers {
		r.answer(a[0], a[1])
	}
	for _, a := range slices.Backward(answers) {
		r.Back()
		if s := r.Screen(); s.ID != a[0] || s.Kind != Secret && s.Options[s.Cursor].ID != a[1] {
			t.Errorf("back on %s, option %d, expected %v", s.ID, s.Cursor, a)
		}
	}
}

// Without the record nothing can be written. The menu says so at once.
func TestBrokenRecord(t *testing.T) {
	r := newRig(t, false)
	r.twoClients()
	record := filepath.Join(r.home, "state", "state.json")
	if err := os.WriteFile(record, []byte(`{"version":`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, lang := range languages {
		for _, answer := range []string{"change", "key", "check"} {
			r.Flow = NewFlow(r.System, r.Gateway, r.Open, lang)
			m := r.openTUI()
			r.answer("menu", answer)
			if s := r.Screen(); s.ID != "menu" || !strings.Contains(s.Fail, record) || !strings.Contains(s.Fail, "~/state/backups") {
				t.Errorf("%s %s: %s %q", lang, answer, s.ID, s.Fail)
			}
			if view := ansi.Strip(m.draw()); strings.Contains(view, r.t2("small")) || !strings.Contains(view, "❯") {
				t.Errorf("%s: does not fit:\n%s", lang, view)
			}
		}
	}
	r.answer("menu", "restore")
	r.answer("restore", "yes")
	if r.ok || !strings.Contains(r.Summary(), record) {
		t.Errorf("summary:\n%s", r.Summary())
	}

	// Moving the file away, as advised, gives a fresh start.
	if err := os.Rename(record, record+".old"); err != nil {
		t.Fatal(err)
	}
	r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
	for _, a := range [][2]string{{"groups", "openai"}, {"account:0", "saved"}, {"model:0", ""}, {"review", "write"}} {
		r.answer(a[0], a[1])
	}
	if !r.Ended() || r.Store.Check() != nil {
		t.Errorf("on %s: %v", r.Screen().ID, r.Store.Check())
	}
}

func TestKeyboard(t *testing.T) {
	r := newRig(t, false)
	m := r.openTUI()
	m.press("space", "down", "space", "enter", "enter")
	if r.screen != "key:0" {
		t.Fatalf("screen = %s", r.screen)
	}
	m.Update(tea.PasteMsg{Content: claudeKey + "\r\n"})
	if view := m.draw(); strings.Contains(view, "sk-") || m.secret != claudeKey {
		t.Errorf("the key shows on screen or was read wrong:\n%s", view)
	}
	m.press("enter")
	if r.screen != "model:0" || m.busy != "" {
		t.Fatalf("screen = %s, busy = %q, fail = %s", r.screen, m.busy, r.fail)
	}
	m.press("esc", "esc", "esc", "l")
	if r.screen != "groups" || r.lang != "en" || m.secret != "" {
		t.Errorf("screen = %s, language = %s", r.screen, r.lang)
	}
}

func TestPlainMode(t *testing.T) {
	r := newRig(t, false)
	in, err := os.CreateTemp(t.TempDir(), "answers")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = in.WriteString("9\n1\n1\n" + claudeKey + "\n1\n1\n2\n")
	_, _ = in.Seek(0, 0)
	var out strings.Builder
	if err := RunPlain(context.Background(), r.Flow, in, &out); err != nil {
		t.Fatal(err)
	}
	if !r.Ended() || strings.Contains(out.String(), claudeKey) {
		t.Errorf("stopped at %s:\n%s", r.screen, out.String())
	}
}
