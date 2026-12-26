package ui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
