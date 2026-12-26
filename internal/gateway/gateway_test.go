package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func ids(models []Model) (out []string) {
	for _, m := range models {
		out = append(out, m.ID)
	}
	return out
}

func TestForGroupAndDetect(t *testing.T) {
	model := func(id string, endpoints ...string) Model { return Model{ID: id, Endpoints: endpoints} }
	lists := map[Group][]Model{
		Claude:      {model("claude-opus-4-5-20251101", "anthropic"), model("claude-opus-5-5", "anthropic"), model("claude-fable-5-1", "anthropic"), model("claude-fable-5-2", "anthropic")},
		OpenAI:      {model("gpt-5.6-sol", "openai-response"), model("gpt-6.2-sol", "openai-response"), model("gpt-image-2", "image-generation")},
		Antigravity: {model("claude-opus-5-5", "openai", "anthropic", "gemini"), model("gemini-4-carbon", "openai", "anthropic", "gemini"), model("gemini-nano-banana-3", "gemini")},
	}
	for want, list := range lists {
		if got, ok := Detect(list); !ok || got != want {
			t.Errorf("Detect(%v) = %v", ids(list), got)
		}
		for _, g := range []Group{Claude, OpenAI, Antigravity} {
			if got := ForGroup(g, list); (len(got) > 0) != (g == want) {
				t.Errorf("ForGroup(%s) of a %s key = %v", g, want, ids(got))
			}
		}
	}
	if got := ForGroup(Claude, lists[Claude]); got[0].ID != "claude-opus-5-5" || got[len(got)-1].ID != "claude-opus-4-5-20251101" {
		t.Errorf("order = %v", ids(got))
	}
	if m, ok := Newest("fable", lists[Claude]); !ok || m.ID != "claude-fable-5-2" {
		t.Errorf("newest fable = %v", m)
	}
	if m, ok := Newest("sol", lists[OpenAI]); !ok || m.ID != "gpt-6.2-sol" {
		t.Errorf("newest sol = %v", m)
	}
}

// Programs already installed read the version out of these scripts to update
// themselves, so the line must keep its form.
func TestInstallScriptsNameTheirVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := os.ReadFile("../../scripts" + r.URL.Path)
		if err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(strings.ReplaceAll(string(data), "@VERSION@", "12.3.45")))
	}))
	defer srv.Close()
	c := Client{Site: srv.URL, HTTP: srv.Client()}
	for _, name := range []string{"setup.sh", "setup.ps1"} {
		if script, version, err := c.Installer(context.Background(), name); err != nil || version != "12.3.45" || len(script) == 0 {
			t.Errorf("%s: version %q, %v", name, version, err)
		}
	}
}

func TestKeyNeverFollowsARedirect(t *testing.T) {
	var reached bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer other.Close()
	answers := map[string]http.HandlerFunc{
		"redirect": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, http.StatusFound) },
		"denied":   func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) },
		"empty":    func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"data":[]}`)) },
	}
	for name, answer := range answers {
		srv := httptest.NewServer(answer)
		c := Client{API: srv.URL, Site: srv.URL, HTTP: srv.Client()}
		_, err := c.Models(context.Background(), "sk-x")
		if err == nil || (name == "denied") != errors.Is(err, ErrKey) {
			t.Errorf("%s: err = %v", name, err)
		}
		srv.Close()
	}
	if reached {
		t.Error("the request followed the redirect")
	}
}

func TestOwnerTellsTheClaudeGroupsApart(t *testing.T) {
	c := Catalog{Stock: map[Group]map[string]bool{
		Claude: {"claude-opus-5-5": true, "claude-fable-5-2": true}, Kiro: {"claude-opus-5-5": true, "claude-sonnet-4-5": false}}}
	for _, test := range []struct {
		models string
		want   Group
	}{
		{"claude-opus-5-5 claude-fable-5-2", Claude},
		{"claude-opus-5-5 claude-sonnet-4-5", Kiro},
		{"claude-opus-5-5", ""},                    // both groups sell it
		{"claude-fable-5-2 claude-sonnet-4-5", ""}, // a key for every group
		{"claude-new-9", ""},                       // not on the price list yet
	} {
		var models []Model
		for _, id := range strings.Fields(test.models) {
			models = append(models, Model{ID: id})
		}
		if got, ok := c.Owner(models); got != test.want || ok != (test.want != "") {
			t.Errorf("Owner(%s) = %q, %v", test.models, got, ok)
		}
	}
}

func TestPrices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the public price list was asked for with a key")
		}
		_, _ = w.Write([]byte(`{"models":[
			{"model":"claude-opus-4-5-20251101","market_group":"Claude (官方)","input_micros_per_million":9000000,"output_micros_per_million":1},
			{"model":"claude-opus-5-5","market_group":"Claude (官方)","input_micros_per_million":1200000,"output_micros_per_million":6000000},
			{"model":"gemini-3.1-flash-image","market_group":"Antigravity (官方)","input_micros_per_million":1,"output_micros_per_million":1},
			{"model":"gemini-4-carbon","market_group":"Antigravity (官方)","input_micros_per_million":800000,"output_micros_per_million":4000000,"availability":"quota_exhausted"},
			{"model":"gemini-4-neon","market_group":"Antigravity (官方)","input_micros_per_million":600000,"output_micros_per_million":3000000,"availability":"quota_exhausted"},
			{"model":"gemini-4-hydrogen","market_group":"Antigravity (官方)","input_micros_per_million":300000,"output_micros_per_million":1500000},
			{"model":"claude-opus-5-5","market_group":"Claude (Kiro)","input_micros_per_million":400000,"output_micros_per_million":2000000,"availability":"quota_exhausted"},
			{"model":"gpt-6.2-sol","path":"/v1/responses","market_group":"OpenAI (官方)","input_micros_per_million":400000,"output_micros_per_million":2000000},
			{"model":"gpt-6.2-sol","path":"/v1/chat/completions","market_group":"OpenAI (官方)","input_micros_per_million":400000,"output_micros_per_million":2000000,"availability":"quota_exhausted"},
			{"model":"x","market_group":"Another group","input_micros_per_million":1,"output_micros_per_million":1}]}`))
	}))
	defer srv.Close()
	got, err := (&Client{Site: srv.URL, HTTP: srv.Client()}).Catalog(context.Background())
	if err != nil || len(got.Prices) != 4 || got.Prices[Claude] != (Price{"claude-opus-5-5", 1.2, 6}) || got.Prices[Antigravity] != (Price{"gemini-4-hydrogen", 0.3, 1.5}) || got.Prices[Kiro].Model != "claude-opus-5-5" {
		t.Errorf("prices = %v, %v", got, err)
	}
	if got.Default[Antigravity] != "gemini-4-carbon" || !got.Out(Antigravity, "gemini-4-carbon") || got.Out(Antigravity, "gemini-9") || got.Out(OpenAI, "gpt-6.2-sol") {
		t.Errorf("stock = %v, default = %v", got.Stock, got.Default)
	}
	if got.Prices[OpenAI].Model != "gpt-6.2-sol" || got.Default[OpenAI] != "" {
		t.Errorf("Codex price = %+v, inferred default = %q", got.Prices[OpenAI], got.Default[OpenAI])
	}
	if !got.SoldOut(Kiro) || got.SoldOut(Antigravity) || got.SoldOut(Claude) || (Catalog{}).SoldOut(Claude) {
		t.Errorf("sold out: %v", got.Stock)
	}
	key := []Model{{ID: "claude-opus-5-5"}, {ID: "gemini-4-carbon"}, {ID: "gemini-4-hydrogen"}}
	if s := got.Suggest(Antigravity, key); s != "gemini-4-hydrogen" {
		t.Errorf("suggested %q", s)
	}
	if s := got.Suggest(Kiro, key[:1]); s != "" {
		t.Errorf("suggested %q from a group without stock", s)
	}
}
