// Package gateway reads from Lingqu: the models a key can use and the public
// price list. It never sends a model request; the official clients do that.
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrKey means the gateway did not accept the key.
var ErrKey = errors.New("key not accepted")

// Group is one of Lingqu's key groups. A key belongs to exactly one.
type Group string

const (
	Claude      Group = "claude"
	OpenAI      Group = "openai"
	Antigravity Group = "antigravity"
	Kiro        Group = "kiro"
)

// Groups lists them in display order.
var Groups = []Group{Claude, OpenAI, Antigravity, Kiro}

// publicNames are the group names in the public price list.
var publicNames = map[string]Group{
	"Claude (官方)":      Claude,
	"OpenAI (官方)":      OpenAI,
	"Antigravity (官方)": Antigravity,
	"Claude (Kiro)":    Kiro,
}

// endpoint is the native protocol the group's official client speaks.
func (g Group) endpoint() string {
	switch g {
	case OpenAI:
		return "openai-response"
	case Antigravity:
		return "gemini"
	}
	return "anthropic"
}

// Model is one entry of the key's model list.
type Model struct {
	ID        string   `json:"id"`
	Name      string   `json:"display_name"`
	Endpoints []string `json:"supported_endpoint_types"`
}

// Client talks to the two fixed addresses.
type Client struct {
	API, Site string
	Version   string
	HTTP      *http.Client
}

const maxBody = 8 << 20

func (c *Client) get(ctx context.Context, url, key string, out any) error {
	body, err := c.fetch(ctx, url, key)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func (c *Client) fetch(ctx context.Context, url, key string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "lingqu-setup/"+c.Version)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := *c.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return errors.New("unexpected redirect") // a key must not follow one
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusUnauthorized {
		return nil, ErrKey
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return body, nil
}

// release is the line of the install scripts that names the version.
var release = regexp.MustCompile(`(?m)^\s*\$?version ?= ?'(\d+\.\d+\.\d+)'`)

// Installer fetches an install script from the website, setup.sh or setup.ps1,
// and reads which version it installs.
func (c *Client) Installer(ctx context.Context, name string) (script []byte, version string, err error) {
	script, err = c.fetch(ctx, c.Site+"/"+name, "")
	if err != nil {
		return nil, "", err
	}
	found := release.FindSubmatch(script)
	if found == nil {
		return nil, "", fmt.Errorf("%s names no version", name)
	}
	return script, string(found[1]), nil
}

// MainlandChina reports whether this connection comes from mainland China, as
// far as the website can tell. Without an answer it does not.
func (c *Client) MainlandChina(ctx context.Context) bool {
	var out struct {
		Mainland bool `json:"mainland_china"`
	}
	return c.get(ctx, c.Site+"/api/site-config", "", &out) == nil && out.Mainland
}

// Models lists what the key can use.
func (c *Client) Models(ctx context.Context, key string) ([]Model, error) {
	var out struct{ Data []Model }
	if err := c.get(ctx, c.API+"/v1/models", key, &out); err != nil {
		return nil, err
	}
	if len(out.Data) == 0 {
		return nil, errors.New("the model list is empty")
	}
	return out.Data, nil
}

var imageModel = regexp.MustCompile(`image|banana`)

// ForGroup keeps the models the group's official client can talk to, newest
// first. An empty result means the key belongs to another group.
func ForGroup(g Group, models []Model) []Model {
	var out []Model
	for _, m := range models {
		if !slices.Contains(m.Endpoints, g.endpoint()) || imageModel.MatchString(m.ID) {
			continue
		}
		// Antigravity also lists Claude models; a Claude key lists nothing
		// for Gemini and an OpenAI key nothing for either.
		if g != Antigravity && slices.Contains(m.Endpoints, Antigravity.endpoint()) {
			continue
		}
		out = append(out, m)
	}
	slices.SortStableFunc(out, func(a, b Model) int { return compareVersions(b.ID, a.ID) })
	return out
}

// Detect names the group a key looks like it belongs to. The two Claude groups
// cannot be told apart here; both report Claude. See Catalog.Owner.
func Detect(models []Model) (Group, bool) {
	for _, g := range []Group{Antigravity, Claude, OpenAI} {
		if len(ForGroup(g, models)) > 0 {
			return g, true
		}
	}
	return "", false
}

var number = regexp.MustCompile(`\d+`)

// version reads the version out of a model ID: 5.5 from claude-opus-5-5, 6.2
// from gpt-6.2-sol. A release date is not part of it.
func version(id string) []int {
	var v []int
	for _, text := range number.FindAllString(id, -1) {
		if n, _ := strconv.Atoi(text); len(text) < 6 {
			v = append(v, n)
		}
	}
	return v
}

func compareVersions(a, b string) int { return slices.Compare(version(a), version(b)) }

// Newest returns the newest model of a line ("fable", "sol").
func Newest(line string, models []Model) (Model, bool) {
	var best Model
	for _, m := range models {
		if slices.Contains(strings.Split(m.ID, "-"), line) && (best.ID == "" || compareVersions(m.ID, best.ID) > 0) {
			best = m
		}
	}
	return best, best.ID != ""
}

// Price is the public price of one model, in US dollars per million tokens.
type Price struct {
	Model         string
	Input, Output float64
}

// Catalog is the public price list. The zero Catalog, for when it cannot be
// read, takes everything to be in stock.
type Catalog struct {
	// Prices holds one representative price per group: its newest general
	// model, of those in stock if there are any.
	Prices map[Group]Price
	// Default estimates the client's default when known, even if out of stock.
	Default map[Group]string
	// Stock lists every model a group sells and whether it is in stock.
	Stock map[Group]map[string]bool
}

// Out reports whether the group sells the model but has none left for now.
func (c Catalog) Out(g Group, model string) bool {
	in, sold := c.Stock[g][model]
	return sold && !in
}

// SoldOut reports whether all the group's general models are out of stock.
func (c Catalog) SoldOut(g Group) bool {
	any := false
	for model, in := range c.Stock[g] {
		if imageModel.MatchString(model) {
			continue
		}
		if in {
			return false
		}
		any = true
	}
	return any
}

// Suggest names a model in stock for a key that lists these models, newest
// first. It is empty when there is none.
func (c Catalog) Suggest(g Group, models []Model) string {
	best := c.Prices[g].Model
	if !c.Out(g, best) && slices.ContainsFunc(models, func(m Model) bool { return m.ID == best }) {
		return best
	}
	for _, m := range models {
		if !c.Out(g, m.ID) {
			return m.ID
		}
	}
	return ""
}

// Owner names the group a key belongs to, judging by models that only one group
// sells. It tells the two Claude groups apart, which Detect cannot. It gives no
// answer when there is no such model or they disagree.
func (c Catalog) Owner(models []Model) (Group, bool) {
	var owner Group
	for _, m := range models {
		var sellers []Group
		for _, g := range Groups {
			if _, sold := c.Stock[g][m.ID]; sold {
				sellers = append(sellers, g)
			}
		}
		if len(sellers) != 1 {
			continue
		}
		if owner != "" && owner != sellers[0] {
			return "", false
		}
		owner = sellers[0]
	}
	return owner, owner != ""
}

// Catalog reads the public price list.
func (c *Client) Catalog(ctx context.Context) (Catalog, error) {
	var out struct {
		Models []struct {
			Model  string  `json:"model"`
			Group  string  `json:"market_group"`
			Stock  string  `json:"availability"`
			Input  float64 `json:"input_micros_per_million"`
			Output float64 `json:"output_micros_per_million"`
		}
	}
	if err := c.get(ctx, c.Site+"/api/model-prices", "", &out); err != nil {
		return Catalog{}, err
	}
	lines := map[Group]*regexp.Regexp{
		Claude: regexp.MustCompile(`opus`), Kiro: regexp.MustCompile(`opus`),
		OpenAI: regexp.MustCompile(`-sol$`), Antigravity: regexp.MustCompile(`^gemini-\d+-`),
	}
	list := Catalog{Prices: map[Group]Price{}, Default: map[Group]string{}, Stock: map[Group]map[string]bool{}}
	flagship := map[Group]Price{}
	// newer prefers the later version, and of two alike the larger model.
	newer := func(a, b Price) bool {
		v := compareVersions(a.Model, b.Model)
		return b.Model == "" || v > 0 || v == 0 && a.Input > b.Input
	}
	for _, m := range out.Models {
		g, ok := publicNames[m.Group]
		if !ok {
			continue
		}
		if list.Stock[g] == nil {
			list.Stock[g] = map[string]bool{}
		}
		in := m.Stock != "quota_exhausted"
		list.Stock[g][m.Model] = list.Stock[g][m.Model] || in // one row per protocol
		if !lines[g].MatchString(m.Model) || imageModel.MatchString(m.Model) || m.Input <= 0 {
			continue
		}
		price := Price{m.Model, m.Input / 1e6, m.Output / 1e6}
		if newer(price, flagship[g]) {
			flagship[g] = price
		}
		if in && newer(price, list.Prices[g]) {
			list.Prices[g] = price
		}
	}
	for g, price := range flagship {
		// Sol is a price example. It doesn't tell us which model Codex will use.
		if g != OpenAI {
			list.Default[g] = price.Model
		}
		if _, ok := list.Prices[g]; !ok {
			list.Prices[g] = price
		}
	}
	return list, nil
}
