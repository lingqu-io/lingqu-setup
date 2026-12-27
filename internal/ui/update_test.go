package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestUpdate(t *testing.T) {
	const install = `echo new >"$HOME/.local/bin/lingqu"`
	for name, c := range map[string]struct {
		current, script string
		elsewhere       bool
		want            string // part of what the user reads
		fails, updated  bool
	}{
		"newer":     {current: "1.9.0", script: "version='1.10.0'\n" + install, want: "1.10.0", updated: true},
		"own build": {current: "dev", script: "version='1.0.0'\n" + install, want: "1.0.0", updated: true},
		"same":      {current: "1.10.0", script: "version='1.10.0'\n" + install, want: "已经是最新版"},
		// The program can be public before the scripts on the website are.
		"older":     {current: "1.10.0", script: "version='1.9.9'\n" + install, want: "已经是最新版"},
		"elsewhere": {current: "1.0.0", script: "version='1.1.0'\n" + install, elsewhere: true, want: "~/other/lingqu", fails: true},
		"refused":   {current: "1.0.0", script: "version='1.1.0'\necho 'no match' >&2; exit 1", want: "no match", fails: true},
		"no script": {current: "1.0.0", script: "<html>sorry</html>", want: "lingqu.io", fails: true},
		// Otherwise the script would add the folder to a startup file.
		"on PATH": {current: "1.0.0", script: "version='1.1.0'\ncase \":$PATH:\" in *\":$HOME/.local/bin:\"*) " + install + ";; esac", want: "1.1.0", updated: true},
		// Otherwise the script would start the wizard.
		"no terminal": {current: "1.0.0", script: "version='1.1.0'\n[ -t 1 ] || " + install, want: "1.1.0", updated: true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, false)
			t.Setenv("HOME", r.home)
			site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path != "/setup.sh" || req.Header.Get("Authorization") != "" {
					t.Errorf("asked for %s with %v", req.URL.Path, req.Header)
				}
				_, _ = w.Write([]byte(c.script))
			}))
			defer site.Close()
			r.Gateway.Site, r.Gateway.Version = site.URL, c.current
			if c.elsewhere {
				r.System.Program = filepath.Join(r.home, "other", "lingqu")
				if err := os.Mkdir(filepath.Dir(r.System.Program), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(r.System.Program, nil, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			var out strings.Builder
			err := RunUpdate(context.Background(), r.Flow, &out)
			if err != nil {
				out.WriteString(err.Error())
			}
			data, _ := os.ReadFile(filepath.Join(r.home, ".local", "bin", "lingqu"))
			if (err != nil) != c.fails || (string(data) == "new\n") != c.updated || !strings.Contains(out.String(), c.want) {
				t.Errorf("program %q, output:\n%s", data, out.String())
			}
		})
	}
}

func TestNewVersionIsOffered(t *testing.T) {
	r := newRig(t, false)
	start := func(current, latest string) *tui {
		r.script = "version='" + latest + "'\n"
		r.Flow = NewFlow(r.System, r.Gateway, r.Open, "zh")
		r.Gateway.Version = current
		m := r.openTUI()
		m.Update(pricesMsg(r.Prices().Run(context.Background())))
		return m
	}

	// The screen the user is on stays; the question comes after it.
	m := start("1.2.1", "1.3.0")
	if s := r.Screen(); s.ID != "groups" {
		t.Fatalf("on %s", s.ID)
	}
	m.press("down", "enter")
	s := r.Screen()
	if s.ID != "update" || !strings.Contains(s.Title, "1.3.0") || !strings.Contains(s.Text, "1.2.1") {
		t.Fatalf("screen = %+v", s)
	}
	// Skipping goes on with the answer given before, and does not ask again.
	m.press("esc") // back on the answer
	if s := r.Screen(); s.ID != "groups" || s.Options[m.cursor].ID != "openai" {
		t.Errorf("back on %s, option %d", s.ID, m.cursor)
	}
	m.press("enter", "down", "enter")
	if s := r.Screen(); s.ID != "account:0" || r.parts[0].group != "openai" || r.Updating() {
		t.Errorf("on %s", s.ID)
	}
	m.press("esc", "enter")
	if s := r.Screen(); s.ID != "account:0" {
		t.Errorf("asked again: %s", s.ID)
	}

	m = start("1.2.1", "1.3.0")
	m.press("enter")
	if _, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}); !r.Updating() || cmd == nil || cmd() != tea.Quit() {
		t.Error("agreeing does not leave the wizard to update it")
	}

	for _, latest := range []string{"1.2.1", "1.2.0"} {
		start("1.2.1", latest).press("enter")
		if s := r.Screen(); s.ID != "account:0" {
			t.Errorf("%s was offered to 1.2.1", latest)
		}
	}
	// The install script would not replace a program that is somewhere else.
	r.System.Program = filepath.Join(r.home, "bin", "claude")
	start("1.2.1", "1.3.0").press("enter")
	if s := r.Screen(); s.ID != "account:0" {
		t.Error("offered an update that cannot be done")
	}
}

// The menu asks as well, but not somebody who wants the old settings back.
func TestMenuOffersTheNewVersion(t *testing.T) {
	r := newRig(t, false)
	r.twoClients()
	r.latest = "1.3.0"
	r.answer("menu", "restore")
	r.answer("restore", "no")
	r.answer("menu", "key")
	r.answer("update", "no")
	if s := r.Screen(); s.ID != "which" {
		t.Errorf("on %s", s.ID)
	}
}
