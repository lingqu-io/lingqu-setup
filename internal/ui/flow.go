// Package ui is the wizard: one flow of screens, drawn either as a full-screen
// terminal interface or as plain numbered questions.
package ui

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/lingqu-io/lingqu-setup/internal/client"
	"github.com/lingqu-io/lingqu-setup/internal/gateway"
	"github.com/lingqu-io/lingqu-setup/internal/store"
)

// Kind is how a screen takes its answer.
type Kind int

const (
	Choose Kind = iota // one of Options
	Pick               // any of Options
	Secret             // a pasted key
	Finish             // nothing left to answer
)

// Option is one line of a list.
type Option struct {
	ID, Label string
	Side      string // a second column
	Tag       string // "recommended"
	Hint      string // shown while the option is focused
	On        bool   // ticked, for Pick
}

// Screen is what the user sees at one moment.
type Screen struct {
	ID         string
	Step       int // 1 to Steps; 0 outside the numbered steps
	StepName   string
	Title      string
	Text       string
	Rows       []string // a longer list that may scroll
	Kind       Kind
	Options    []Option
	Cursor     int
	Warn, Fail string
}

// Steps is the number of numbered steps.
const Steps = 5

// Job is work between two screens. Cmd, if set, needs the terminal to itself.
type Job struct {
	Label string
	Run   func(context.Context) func() *Job // the returned function updates the flow
	// Progress, if set, replaces the label while Run is running. It is called
	// from the interface's goroutine.
	Progress func() string
	Cmd      *exec.Cmd
	After    func(error) *Job // for Cmd
}

// part is one client being set up.
type part struct {
	group   gateway.Group
	client  *client.Client
	setup   client.Setup
	models  []gateway.Model
	missing bool
	app     bool // the desktop app is installed
	appOnly bool // and the command is not wanted
	// Where the cursor starts on this part's screens: at the answer given
	// before going back, or at what is in use now.
	way   string  // to get a key
	model *string // nil: neither
	both  bool    // the app and the command
	trial *client.Trial
}

// Flow holds the answers and decides what comes next. Its methods are called
// from one goroutine; jobs touch it only through the function they return.
type Flow struct {
	System  client.System
	Store   store.Store
	Gateway *gateway.Client
	Open    func(url string) bool // opens a browser
	Mirror  client.Mirror

	lang    string
	screen  string
	history []string
	use     string
	groups  []gateway.Group // ticked; with none, the one under the cursor counts
	parts   []*part
	skip    bool // skip Claude Code's permission prompts
	env     []client.Conflict
	envOff  bool
	catalog gateway.Catalog
	china   bool   // install from the mirror
	latest  string // a newer version of this program, until the user has been asked
	held    string // the answer that waits meanwhile
	update  bool   // the user wants it
	fail    string
	opened  string // the page the last choice opened, for copying by hand
	result  []string
	ok      bool
}

// Links into the website. The campaign tags show up in Lingqu's own sign-up
// statistics; the tool itself reports nothing.
const (
	registerURL = gateway.Site + "/register?utm_source=setup&utm_medium=cli&utm_campaign=setup"
	keysURL     = gateway.Site + "/console#keys"
	walletURL   = gateway.Site + "/console#wallet"
	usageURL    = gateway.Site + "/console#usage"
	guideURL    = gateway.Site + "/guide"
)

// NewFlow starts at the menu if there is something to manage, otherwise at the
// first question.
func NewFlow(s client.System, g *gateway.Client, open func(string) bool, lang string) *Flow {
	f := &Flow{System: s, Store: store.Store{Dir: s.State}, Gateway: g, Open: open, Mirror: client.ChinaMirror, lang: lang, screen: "use", skip: !s.IsRoot, envOff: true}
	if f.Store.Configured() {
		f.screen = "menu"
		f.skip = f.skip && f.Store.Notes()["permissions"] != "ask"
	}
	return f
}

// configured lists the groups set up by earlier runs.
func (f *Flow) configured() []gateway.Group {
	var groups []gateway.Group
	for _, id := range strings.Fields(f.Store.Notes()["groups"]) {
		groups = append(groups, gateway.Group(id))
	}
	return groups
}

// StartRestore opens the wizard at the restore question. It reports false when
// there is nothing to restore.
func (f *Flow) StartRestore() bool {
	if !f.Store.Configured() {
		return false
	}
	f.history, f.screen = []string{f.screen}, "restore"
	return true
}

// StartUninstall opens the wizard at the uninstall question. There is nothing
// to go back to: declining ends the program.
func (f *Flow) StartUninstall() { f.history, f.screen = nil, "uninstall" }

func (f *Flow) t(key string, args ...any) string { return translate(f.lang, key, args...) }

// NextLanguage switches the interface language.
func (f *Flow) NextLanguage() {
	f.lang = languages[(slices.Index(languages, f.lang)+1)%len(languages)]
}

// Prices loads the public price list in the background, and asks whether to
// install from the mirror and whether there is a newer version of this program.
// Without an answer the group screen shows no prices, clients come from their
// vendors and nobody is asked to update. Uninstalling needs none of it.
func (f *Flow) Prices() *Job {
	if f.screen == "uninstall" {
		return nil
	}
	return &Job{Run: func(ctx context.Context) func() *Job {
		var china bool
		var latest string
		var wait sync.WaitGroup
		wait.Go(func() { china = f.Gateway.MainlandChina(ctx) })
		wait.Go(func() { latest = f.newVersion(ctx) })
		catalog, err := f.Gateway.Catalog(ctx)
		wait.Wait()
		return func() *Job {
			f.china, f.latest = china, latest
			if err == nil {
				f.catalog = catalog
			}
			return nil
		}
	}}
}

func (f *Flow) goTo(screen string) *Job {
	f.history = append(f.history, f.screen)
	f.screen, f.fail = screen, ""
	return nil
}

// Back returns to the previous screen, or reports that there is none.
func (f *Flow) Back() bool {
	if len(f.history) == 0 || f.screen == "done" {
		return false
	}
	f.screen, f.fail = f.history[len(f.history)-1], ""
	f.history = f.history[:len(f.history)-1]
	return true
}

// Updating reports whether the user has left the wizard to update it.
func (f *Flow) Updating() bool { return f.update }

// Ended reports whether the result is on screen.
func (f *Flow) Ended() bool { return f.screen == "done" }

// Summary is the result as plain text, to leave in the terminal.
func (f *Flow) Summary() string {
	if !f.Ended() {
		return ""
	}
	return strings.Join(f.result, "\n")
}

func (f *Flow) groupName(g gateway.Group) string { return f.t("group." + string(g)) }

// at splits a screen ID such as "key:1" into its name and the part it is about.
func (f *Flow) at() (string, int, *part) {
	name, number, found := strings.Cut(f.screen, ":")
	if !found {
		return name, 0, nil
	}
	i := int(number[0] - '0')
	return name, i, f.parts[i]
}

func recommended(use string) gateway.Group {
	switch use {
	case "frontend":
		return gateway.Antigravity
	case "budget":
		return gateway.OpenAI
	case "self":
		return ""
	}
	return gateway.Claude
}

// best is the group to suggest: the one for this use, or while that is out of
// stock the next one that is not.
func (f *Flow) best() gateway.Group {
	best := recommended(f.use)
	if best == "" || !f.catalog.SoldOut(best) {
		return best
	}
	for _, g := range []gateway.Group{gateway.Claude, gateway.OpenAI, gateway.Antigravity} {
		if !f.catalog.SoldOut(g) {
			return g
		}
	}
	return ""
}

// waiting names what the part's choice is waiting for: the group or the model
// that is out of stock. It is empty when there is nothing to wait for.
func (f *Flow) waiting(p *part) string {
	if f.catalog.SoldOut(p.group) {
		return f.groupName(p.group)
	}
	if f.catalog.Out(p.group, p.setup.Model) {
		return p.setup.Model
	}
	return ""
}

// Screen describes the current screen.
func (f *Flow) Screen() Screen {
	name, i, p := f.at()
	s := Screen{ID: f.screen, Title: f.t(name + ".title"), Text: f.t(name + ".text"), Fail: f.fail}
	step := func(n int, name string) { s.Step, s.StepName = n, f.t("step."+name) }
	add := func(ids ...string) {
		for _, id := range ids {
			s.Options = append(s.Options, Option{ID: id, Label: f.t(name + "." + id)})
		}
	}
	switch name {
	case "menu":
		add("change", "key", "check", "restore", "quit")
	case "update":
		s.Title = f.t("update.title", "version", f.latest)
		s.Text = f.t("update.text", "current", f.Gateway.Version)
		add("yes", "no")
	case "restore":
		add("yes", "no")
		s.Cursor = 1
	case "uninstall":
		s.Text = f.t("uninstall.text", "path", f.short(f.System.Program))
		add("yes", "quit")
	case "use":
		step(1, "use")
		add("daily", "complex", "frontend", "budget", "self")
		for j, o := range s.Options {
			if o.ID == f.use {
				s.Cursor = j
			}
		}
	case "groups":
		step(2, "groups")
		s.Kind = Pick
		best := f.best()
		// Nothing is ticked in advance: a tick the user did not make would be
		// set up along with, or instead of, the group they moved to.
		focus := best
		if now := f.configured(); best == "" && len(now) > 0 {
			focus = now[0]
		}
		if len(f.parts) > 0 {
			focus = f.parts[0].group // back from a later screen
		}
		for j, g := range gateway.Groups {
			o := Option{ID: string(g), Label: f.groupName(g), Side: client.For(g).Name, On: slices.Contains(f.groups, g), Hint: f.t("groups." + string(g))}
			if g == focus {
				s.Cursor = j
			}
			if g == best {
				o.Tag = f.t("recommended")
			}
			if price, ok := f.catalog.Prices[g]; ok {
				o.Hint += "\n" + f.t("groups.price", "model", price.Model, "input", dollars(price.Input), "output", dollars(price.Output))
			}
			if f.catalog.SoldOut(g) {
				o.Tag = f.t("restock")
				o.Hint += "\n" + f.t("restock.note")
			}
			s.Options = append(s.Options, o)
		}
	case "which":
		step(3, "key")
		s.Kind = Pick
		for j, g := range f.configured() {
			s.Options = append(s.Options, Option{ID: string(g), Label: f.groupName(g), Side: client.For(g).Name, On: slices.Contains(f.groups, g)})
			if len(f.parts) > 0 && f.parts[0].group == g {
				s.Cursor = j
			}
		}
	case "account":
		step(3, "key")
		s.Title = f.t("account.title", "group", f.groupName(p.group))
		if saved := p.client.SavedKey(f.System); saved != "" && !f.switched(p) {
			s.Options = append(s.Options, Option{ID: "saved", Label: f.t("account.saved", "key", store.Mask(saved))})
		}
		add("paste", "create")
		if i == 0 && len(s.Options) == 2 {
			add("register")
		}
		s.Cursor = max(0, slices.IndexFunc(s.Options, func(o Option) bool { return o.ID == p.way }))
	case "key":
		step(3, "key")
		s.Kind = Secret
		s.Title = f.t("key.title", "group", f.groupName(p.group))
		if f.opened != "" {
			s.Text = f.t("key.opened", "group", f.groupName(p.group), "url", strings.TrimSuffix(f.opened, "&utm_campaign=setup"))
		}
	case "model":
		step(4, "model")
		s.Title = f.t("model.title", "client", p.client.Name)
		s.Options = append(s.Options, Option{ID: "", Label: f.t("model.default", "client", p.client.Name)})
		if p.client == &client.Codex {
			s.Text, s.Warn = f.t("model.codex"), f.t("model.sessions")
		}
		suggest, usual := "", f.catalog.Default[p.group] // "" follows the client
		soldOut := f.catalog.SoldOut(p.group)
		switch {
		case soldOut:
			s.Text += "\n" + f.t("restock.note")
		case f.catalog.Out(p.group, usual):
			suggest = f.catalog.Suggest(p.group, p.models)
			s.Text += "\n" + f.t("model.out", "model", usual)
		}
		for _, m := range p.models {
			s.Options = append(s.Options, Option{ID: m.ID, Label: m.ID})
		}
		for j := range s.Options {
			o := &s.Options[j]
			model := o.ID
			if model == "" {
				model = usual
			}
			if o.ID == suggest {
				s.Cursor = j
			}
			if f.catalog.Out(p.group, model) {
				o.Tag = f.t("restock")
			} else if o.ID == suggest && !soldOut {
				o.Tag = f.t("recommended")
			}
		}
		for j, o := range s.Options {
			if p.model != nil && o.ID == *p.model {
				s.Cursor = j
			}
		}
	case "app":
		step(4, "model")
		s.Title = f.t("app.title", "app", p.client.App.Name)
		s.Text = f.t("app.text", "client", p.client.Name)
		s.Options = []Option{{ID: "app", Label: f.t("app.app")}, {ID: "both", Label: f.t("app.both", "client", p.client.Name)}}
		if p.both {
			s.Cursor = 1
		}
	case "perm":
		step(4, "model")
		if f.System.IsRoot {
			s.Warn = f.t("perm.root")
			add("ask")
			break
		}
		add("skip", "ask")
		s.Options[0].Tag = f.t("recommended")
		s.Options[0].Hint, s.Options[1].Hint = f.t("perm.skip.hint"), f.t("perm.ask.hint")
		if !f.skip {
			s.Cursor = 1
		}
	case "env":
		step(4, "model")
		for _, c := range f.env {
			where := c.File
			if where == "" {
				where = f.t("env.windows")
			}
			s.Rows = append(s.Rows, c.Name+"  "+f.short(where))
		}
		add("off", "keep")
		if !f.envOff {
			s.Cursor = 1
		}
	case "review":
		step(5, "review")
		rows, err := f.review()
		s.Rows = rows
		if err != nil {
			s.Fail = f.t("review.broken", "error", err.Error())
			add("back")
			break
		}
		if !slices.ContainsFunc(f.parts, func(p *part) bool { return f.testable(p) }) {
			add("write", "back") // a trial could only fail
			break
		}
		add("try", "write", "back")
		s.Options[0].Hint = f.t("review.try.hint")
	case "done":
		s.Kind = Finish
		s.Title, s.Text, s.Rows = "", "", f.result
	}
	return s
}

func dollars(v float64) string {
	return "$" + strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

// short writes a path the way people type it.
func (f *Flow) short(path string) string {
	if rest, ok := strings.CutPrefix(path, f.System.Home); ok {
		return "~" + rest
	}
	return path
}

// Toggle ticks or unticks a group. Both Claude groups configure Claude Code, so
// only one of them can be chosen.
func (f *Flow) Toggle(id string) {
	g := gateway.Group(id)
	if i := slices.Index(f.groups, g); i >= 0 {
		f.groups = slices.Delete(f.groups, i, i+1)
		return
	}
	f.groups = slices.DeleteFunc(f.groups, func(x gateway.Group) bool { return client.For(x) == client.For(g) })
	f.groups = append(f.groups, g)
}

// Submit takes the answer to the current screen: the chosen option's ID, or
// the pasted text.
func (f *Flow) Submit(answer string) *Job {
	name, i, p := f.at()
	f.fail = ""
	// Asked between two screens: a question that appeared by itself could take
	// an Enter that was meant for the screen before.
	if f.latest != "" && (name == "menu" && answer != "restore" || name == "use") {
		f.held = answer
		return f.goTo("update")
	}
	switch name {
	case "update":
		f.latest = ""
		if answer == "yes" {
			f.update = true
			return nil
		}
		f.Back()
		return f.Submit(f.held)
	case "menu":
		if answer == "restore" {
			return f.goTo("restore")
		}
		if err := f.Store.Check(); err != nil {
			f.fail = f.t("menu.broken", "error", err.Error(), "command", f.self(), "dir", f.short(f.System.State)+"/backups")
			return nil
		}
		f.groups, f.parts = nil, nil
		switch answer {
		case "change":
			return f.goTo("use")
		case "key":
			if groups := f.configured(); len(groups) == 1 {
				return f.changeKeys(groups)
			}
			return f.goTo("which")
		case "check":
			return f.check()
		}
	case "restore":
		if answer == "yes" {
			return f.restore()
		}
		f.Back()
	case "uninstall":
		return f.uninstall()
	case "use":
		if answer != f.use {
			f.use, f.groups, f.parts = answer, nil, nil
		}
		return f.goTo("groups")
	case "groups", "which":
		groups := f.groups
		if len(groups) == 0 {
			groups = []gateway.Group{gateway.Group(answer)}
		}
		if name == "which" {
			return f.changeKeys(groups)
		}
		f.begin(groups)
		return f.goTo("account:0")
	case "account":
		f.opened, p.way = "", answer
		switch answer {
		case "saved":
			return f.verify(p, p.client.SavedKey(f.System))
		case "create":
			f.opened = keysURL
		case "register":
			f.opened = registerURL
		}
		if f.opened != "" {
			f.Open(f.opened)
		}
		return f.goTo(fmt.Sprintf("key:%d", i))
	case "key":
		answer = strings.TrimSpace(answer)
		if len(answer) < 16 || strings.ContainsAny(answer, " \t\r\n\"'") {
			f.fail = f.t("key.shape")
			return nil
		}
		return f.verify(p, answer)
	case "model":
		p.setup.Model, p.model, p.appOnly = answer, &answer, false
		if _, found := p.client.Find(f.System); p.app && !found {
			return f.goTo(fmt.Sprintf("app:%d", i))
		}
		return f.afterPart(i)
	case "app":
		p.appOnly, p.both = answer == "app", answer == "both"
		return f.afterPart(i)
	case "perm":
		f.skip = answer == "skip"
		return f.afterPermissions()
	case "env":
		f.envOff = answer == "off"
		return f.goTo("review")
	case "review":
		switch answer {
		case "back":
			f.Back()
		case "try", "write":
			return f.install(0, answer == "try")
		}
	}
	return nil
}

// begin lines up one part per group, in display order.
func (f *Flow) begin(groups []gateway.Group) {
	f.parts = nil
	for _, g := range gateway.Groups {
		if slices.Contains(groups, g) {
			p := &part{group: g, client: client.For(g), setup: client.Setup{Group: g}, app: client.For(g).HasApp(f.System)}
			if model := p.client.SavedModel(f.System); model != "" && !f.switched(p) {
				p.model = &model
			}
			f.parts = append(f.parts, p)
		}
	}
}

// changeKeys goes through the groups with new keys in mind.
func (f *Flow) changeKeys(groups []gateway.Group) *Job {
	f.begin(groups)
	for _, p := range f.parts {
		p.way = "paste"
	}
	return f.goTo("account:0")
}

// switched reports whether the part's client is set up for the other Claude
// group. A key is tied to one group and would go on being billed there.
func (f *Flow) switched(p *part) bool {
	return slices.ContainsFunc(f.configured(), func(g gateway.Group) bool { return g != p.group && client.For(g) == p.client })
}

// verify asks the gateway for the key's models, which also shows whether the
// key belongs to the chosen group.
func (f *Flow) verify(p *part, key string) *Job {
	catalog := f.catalog
	return &Job{Label: f.t("key.checking"), Run: func(ctx context.Context) func() *Job {
		all, err := f.Gateway.Models(ctx, key)
		if err == nil && catalog.Stock == nil {
			catalog, _ = f.Gateway.Catalog(ctx) // without it, only Detect judges the key
		}
		return func() *Job {
			if errors.Is(err, gateway.ErrKey) {
				f.fail = f.t("key.denied")
				return nil
			}
			if err != nil {
				f.fail = f.t("key.offline", "error", strings.ReplaceAll(err.Error(), key, store.Mask(key)))
				return nil
			}
			f.catalog = catalog
			models := gateway.ForGroup(p.group, all)
			owner, known := catalog.Owner(all)
			if len(models) == 0 || known && owner != p.group {
				f.fail = f.t("key.group", "group", f.groupName(p.group))
				g, ok := owner, known
				if !ok {
					g, ok = gateway.Detect(all)
				}
				if ok {
					f.fail = f.t("key.other", "other", f.groupName(g), "group", f.groupName(p.group))
				}
				return nil
			}
			p.setup.Key, p.models = key, models
			return f.goTo("model:" + fmt.Sprint(slices.Index(f.parts, p)))
		}
	}}
}

// afterPart goes on to the next client, or to the questions about all of them.
func (f *Flow) afterPart(i int) *Job {
	if i+1 < len(f.parts) {
		return f.goTo(fmt.Sprintf("account:%d", i+1))
	}
	if slices.ContainsFunc(f.parts, func(p *part) bool { return p.client == &client.ClaudeCode && !p.appOnly }) {
		return f.goTo("perm")
	}
	return f.afterPermissions()
}

func (f *Flow) afterPermissions() *Job {
	f.env = nil
	for _, p := range f.parts {
		f.env = append(f.env, p.client.Conflicts(f.System)...)
	}
	if len(f.env) > 0 {
		return f.goTo("env")
	}
	return f.goTo("review")
}

func (f *Flow) changes() []store.Change {
	var out []store.Change
	for _, p := range f.parts {
		p.setup.SkipPermissions = f.skip && !f.System.IsRoot && !p.appOnly // not asked for the app
		out = append(out, p.client.Changes(f.System, p.setup)...)
	}
	if f.envOff {
		out = append(out, client.Disable(f.env)...)
	}
	return out
}

// review lists what is about to happen, file by file.
func (f *Flow) review() ([]string, error) {
	var rows []string
	for _, p := range f.parts {
		_, found := p.client.Find(f.System)
		if p.missing = !found && !p.appOnly; p.missing {
			shown, _ := p.client.InstallCommand(f.System)
			text := f.t("review.install", "client", p.client.Name)
			if f.mirrored(p.client) {
				shown, text = f.Mirror.Source(p.client), f.t("review.mirror", "client", p.client.Name)
			}
			rows = append(rows, text, "  "+shown, "")
		}
	}
	diffs, err := f.Store.Preview(f.changes())
	if err != nil {
		return rows, err
	}
	last := ""
	for _, d := range diffs {
		if d.Path != last {
			if last != "" {
				rows = append(rows, "")
			}
			rows = append(rows, f.short(d.Path))
			if d.Path == client.ImportFile(f.System) {
				rows = append(rows, "  + "+f.t("review.import", "app", client.ClaudeCode.App.Name))
			}
			last = d.Path
		}
		switch {
		case d.Path == client.ImportFile(f.System): // one line for the whole file
		case d.Format == store.Raw:
			rows = append(rows, "  + "+f.t("review.keyfile", "key", d.New))
		case d.Format == store.Shell:
			rows = append(rows, "  - "+d.Old)
		case d.Removed:
			rows = append(rows, "  - "+strings.TrimPrefix(d.Key, "env.")+" = "+d.Old)
		case strings.HasPrefix(d.Key, "["):
			rows = append(rows, "  + "+d.Key)
		default:
			rows = append(rows, "  + "+strings.TrimPrefix(d.Key, "env.")+" = "+d.New)
		}
	}
	if len(diffs) == 0 {
		return append(rows, f.t("review.same")), nil
	}
	return append(rows, "", f.t("review.backup", "dir", f.short(f.System.State)+"/backups")), nil
}

// testable reports whether a request through the client can succeed: a desktop
// app takes none from here.
func (f *Flow) testable(p *part) bool { return !p.appOnly && f.waiting(p) == "" }

// mirrored reports whether to install a client from the mirror. Only visitors
// from mainland China do; for everyone else the vendor's installer works.
func (f *Flow) mirrored(c *client.Client) bool { return f.china && c.Mirrored() }

// fromMirror installs one client from the mirror, then goes on with next.
func (f *Flow) fromMirror(p *part, next func() *Job) *Job {
	label := f.t("install.running", "client", p.client.Name)
	var done, total atomic.Int64
	return &Job{Label: label, Progress: func() string {
		if total.Load() <= 0 {
			return label
		}
		return f.t("install.progress", "client", p.client.Name, "done", done.Load()>>20, "total", total.Load()>>20)
	}, Run: func(ctx context.Context) func() *Job {
		err := f.Mirror.Install(ctx, p.client, f.System, func(d, t int64) { done.Store(d); total.Store(t) })
		return func() *Job {
			if err != nil {
				command, _ := p.client.InstallCommand(f.System)
				f.fail = f.t("install.mirror", "client", p.client.Name, "error", f.Mirror.Explain(err), "command", command)
				return nil
			}
			p.missing = false
			return next()
		}
	}}
}

// install runs the missing clients' own installers one after another, then
// writes the settings.
func (f *Flow) install(i int, try bool) *Job {
	for ; i < len(f.parts); i++ {
		p := f.parts[i]
		if !p.missing {
			continue
		}
		if f.mirrored(p.client) {
			return f.fromMirror(p, func() *Job { return f.install(i+1, try) })
		}
		_, cmd := p.client.InstallCommand(f.System)
		return &Job{Label: f.t("install.running", "client", p.client.Name), Cmd: cmd, After: func(err error) *Job {
			if _, found := p.client.Find(f.System); found {
				p.missing = false
			} else if err != nil {
				f.fail = f.t("install.failed", "client", p.client.Name, "error", err.Error())
				return nil
			}
			return f.install(i+1, try)
		}}
	}
	return f.apply(try)
}

// notes remembers the answers for the next run. Clients set up earlier and not
// touched this time still count.
func (f *Flow) notes() map[string]string {
	earlier := f.configured()
	var groups []string
	for _, g := range gateway.Groups {
		now := slices.ContainsFunc(f.parts, func(p *part) bool { return p.group == g })
		replaced := slices.ContainsFunc(f.parts, func(p *part) bool { return p.client == client.For(g) })
		if now || !replaced && slices.Contains(earlier, g) {
			groups = append(groups, string(g))
		}
	}
	permissions := "skip"
	if !f.skip {
		permissions = "ask"
	}
	return map[string]string{"groups": strings.Join(groups, " "), "permissions": permissions}
}

func (f *Flow) apply(try bool) *Job {
	changes, notes := f.changes(), f.notes()
	return &Job{Label: f.t("apply.writing"), Run: func(context.Context) func() *Job {
		err := f.Store.Apply(changes, notes)
		return func() *Job {
			if err != nil {
				f.fail = f.notWritten(err)
				return nil
			}
			if try {
				return f.try()
			}
			f.finish()
			return nil
		}
	}}
}

// notWritten explains a failed Apply, which normally leaves every file as it was.
func (f *Flow) notWritten(err error) string {
	if errors.Is(err, store.ErrNotUndone) {
		return f.t("apply.partly", "command", f.self(), "error", err.Error())
	}
	return f.t("apply.failed", "error", err.Error())
}

// try sends one short request through every client. An account that may only
// call Fable so far is refused Claude Code's default model; if Fable answers,
// the settings are rewritten to use it.
func (f *Flow) try() *Job {
	noKey := f.t("try.nokey")
	return &Job{Label: f.t("try.running"), Run: func(ctx context.Context) func() *Job {
		trials := make([]client.Trial, len(f.parts))
		fable := make([]string, len(f.parts))
		var wait sync.WaitGroup
		for i, p := range f.parts {
			if p.setup.Key == "" {
				// The client is set up for something else by now.
				trials[i] = client.Trial{Output: noKey}
				continue
			}
			if !f.testable(p) {
				continue // a request could only be refused
			}
			wait.Go(func() {
				trials[i] = p.client.Try(ctx, f.System, "")
				newest, ok := gateway.Newest("fable", p.models)
				if p.client != &client.ClaudeCode || !ok || !trials[i].PaymentRequired() {
					return
				}
				if again := p.client.Try(ctx, f.System, newest.ID); again.OK {
					trials[i], fable[i] = again, newest.ID
				}
			})
		}
		wait.Wait()
		return func() *Job {
			rewrite := false
			for i, p := range f.parts {
				if p.setup.Key == "" || f.testable(p) {
					p.trial = &trials[i]
				}
				if fable[i] != "" {
					p.setup.Model, p.setup.Fable, rewrite = fable[i], true, true
				}
			}
			if rewrite {
				if err := f.Store.Apply(f.changes(), f.notes()); err != nil {
					f.fail = f.notWritten(err)
					return nil
				}
			}
			f.finish()
			return nil
		}
	}}
}

// finish writes the result screen.
func (f *Flow) finish() {
	f.ok = true
	var rows, notes []string
	for _, p := range f.parts {
		switch {
		case p.missing:
			f.ok = false
			rows = append(rows, "! "+f.t("done.missing", "client", p.client.Name))
		case p.appOnly && p.trial == nil:
			if p.client.App.Import {
				f.ok = false // the user still has to import the file
				break
			}
			rows = append(rows, "✓ "+f.t("done.app", "app", p.client.App.Name))
			if what := f.waiting(p); what != "" {
				rows = append(rows, "  "+f.t("done.waiting", "what", what))
			}
		case p.trial == nil:
			rows = append(rows, "✓ "+f.t("done.written", "client", p.client.Name, "command", p.client.Command))
			if what := f.waiting(p); what != "" {
				rows = append(rows, "  "+f.t("done.waiting", "what", what))
			}
		case p.trial.OK:
			rows = append(rows, "✓ "+f.t("done.works", "client", p.client.Name, "command", p.client.Command))
			if p.setup.Fable {
				rows = append(rows, "  "+f.t("done.fable", "model", p.setup.Model, "url", walletURL))
			}
		default:
			f.ok = false
			rows = append(rows, "✗ "+f.t("done.refused", "client", p.client.Name))
			for line := range strings.Lines(p.trial.Output) {
				if p.setup.Key != "" {
					line = strings.ReplaceAll(line, p.setup.Key, store.Mask(p.setup.Key))
				}
				rows = append(rows, "  "+strings.TrimSpace(line))
			}
			if p.trial.PaymentRequired() {
				rows = append(rows, "  "+f.t("done.credit", "url", walletURL))
			}
			if p.trial.Unavailable() {
				rows = append(rows, "  "+f.t("done.busy"))
			}
			if p.trial.TimedOut {
				rows = append(rows, "  "+f.t("done.slow", "check", f.t("menu.check")))
			}
		}
		if p.app && !p.appOnly && !p.client.App.Import {
			rows = append(rows, "  "+f.t("done.shared", "app", p.client.App.Name))
		}
		if p.app && p.client.App.Import {
			rows = append(rows, f.importSteps(p)...)
		}
		if path, found := p.client.Find(f.System); found && !p.client.OnPath() {
			rows = append(rows, "  "+f.t("done.path", "command", p.client.Command, "path", f.short(path)))
		}
		if p.client == &client.ClaudeCode && p.setup.SkipPermissions {
			notes = append(notes, f.t("done.bypass"))
		}
	}
	title := f.t("done.ok")
	if !f.ok {
		title = f.t("done.partly")
	}
	notes = append(notes, f.t("done.restart"), f.t("done.again", "command", f.self()), f.t("done.usage", "url", usageURL))
	if !f.ok {
		notes = append(notes, f.t("done.guide", "url", guideURL))
	}
	f.result = append(append([]string{title, ""}, append(rows, "")...), notes...)
	f.screen, f.history = "done", nil
}

// importSteps tells how to bring the settings into Claude, which reads them
// from a file only when the user picks it.
func (f *Flow) importSteps(p *part) []string {
	path, pick := client.ImportFile(f.System), "import.pick"
	if f.System.OS == "windows" {
		pick = "import.pick.windows"
	}
	mark := "  "
	if p.appOnly {
		mark = "! " // nothing works before this
	}
	rows := []string{mark + f.t("import.title", "app", p.client.App.Name)}
	for i, step := range []string{f.t("import.developer"), f.t("import.open"), f.t(pick, "path", path), f.t("import.apply")} {
		rows = append(rows, fmt.Sprintf("  %d. %s", i+1, step))
	}
	rows = append(rows, "  "+f.t("import.mode", "app", p.client.App.Name))
	if f.china {
		rows = append(rows, "  "+f.t("import.china"))
	}
	return rows
}

// self is how to start this program from the current terminal.
func (f *Flow) self() string {
	if _, err := exec.LookPath("lingqu"); err != nil {
		return f.short(f.System.Program)
	}
	return "lingqu"
}

// check tries the clients set up earlier with the settings they have now.
func (f *Flow) check() *Job {
	f.begin(f.configured())
	for _, p := range f.parts {
		_, found := p.client.Find(f.System)
		p.appOnly = !found && p.app
		p.missing = !found && !p.app
		p.setup.Key = p.client.SavedKey(f.System)
	}
	return f.try()
}

func (f *Flow) restore() *Job {
	return &Job{Label: f.t("restore.running"), Run: func(context.Context) func() *Job {
		report, err := f.Store.Restore()
		return func() *Job {
			f.ok = err == nil
			f.result = append(f.restored(report, err), "", f.t("done.restart"))
			f.screen, f.history = "done", nil
			return nil
		}
	}}
}

// restored lists what happened to each file.
func (f *Flow) restored(report []store.Restored, err error) []string {
	rows := []string{f.t("restored.ok"), ""}
	if err != nil {
		rows = []string{f.t("restored.partly"), "", "✗ " + err.Error()}
	}
	for _, r := range report {
		rows = append(rows, "✓ "+f.short(r.Path))
		if r.Path == client.ImportFile(f.System) {
			rows = append(rows, "  "+f.t("restored.import", "app", client.ClaudeCode.App.Name))
		}
		if len(r.Kept) > 0 {
			rows = append(rows, "  "+f.t("restored.kept", "keys", strings.Join(r.Kept, ", ")))
		}
		if r.Backup != "" {
			rows = append(rows, "  "+f.t("restored.backup", "path", f.short(r.Backup)))
		}
	}
	return rows
}

// uninstall restores the settings and then deletes this program. If a file
// could not be restored the program stays, because only it can try again.
func (f *Flow) uninstall() *Job {
	return &Job{Label: f.t("uninstall.running"), Run: func(context.Context) func() *Job {
		report, failed := f.Store.Restore()
		var left string
		var stuck error
		if failed == nil {
			left, stuck = store.RemoveProgram(f.System.Program)
		}
		return func() *Job {
			f.ok = failed == nil && stuck == nil
			f.result = []string{f.t("uninstalled.ok"), ""}
			if !f.ok {
				f.result = []string{f.t("uninstalled.partly"), ""}
			}
			changed := len(report) > 0 || failed != nil
			if changed {
				f.result = append(append(f.result, f.restored(report, failed)...), "")
			}
			switch {
			case failed != nil:
				f.result = append(f.result, f.t("uninstalled.again", "command", f.self()))
			case stuck != nil:
				f.result = append(f.result, "✗ "+f.t("uninstalled.stuck", "error", stuck.Error()))
			case left != "":
				f.result = append(f.result, "✓ "+f.t("uninstalled.moved", "path", f.short(left)))
			default:
				f.result = append(f.result, "✓ "+f.t("uninstalled.deleted", "path", f.short(f.System.Program)))
			}
			if changed {
				f.result = append(f.result, "", f.t("done.restart"))
			}
			f.screen, f.history = "done", nil
			return nil
		}
	}}
}
