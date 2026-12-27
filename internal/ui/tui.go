package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// tui draws the flow full screen.
type tui struct {
	flow   *Flow
	ctx    context.Context
	cancel context.CancelFunc

	width, height int
	dark          bool
	id            string // the screen cursor and scroll belong to
	cursor        int
	scroll, page  int
	secret        string
	busy          string
	progress      func() string // renews busy
	jobs          sync.WaitGroup
	frame         int
}

type (
	doneMsg   func() *Job
	pricesMsg func() *Job
	execMsg   struct {
		job *Job
		err error
	}
	tickMsg struct{}
)

// RunTUI shows the wizard and returns when the user leaves it.
func RunTUI(ctx context.Context, f *Flow) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := &tui{flow: f, ctx: ctx, cancel: cancel, dark: true}
	m.enter()
	_, err := tea.NewProgram(m).Run()
	// Let a client that is being tried stop and a file that is being written
	// finish.
	cancel()
	m.jobs.Wait()
	return err
}

func (m *tui) Init() tea.Cmd {
	job := m.flow.Prices()
	if job == nil {
		return tea.RequestBackgroundColor
	}
	prices := m.background(job)
	return tea.Batch(tea.RequestBackgroundColor, func() tea.Msg { return pricesMsg(prices().(doneMsg)) })
}

// enter resets the cursor when the flow has moved to another screen.
func (m *tui) enter() {
	if s := m.flow.Screen(); s.ID != m.id {
		m.id, m.cursor, m.scroll, m.secret = s.ID, s.Cursor, 0, ""
	}
}

func (m *tui) background(job *Job) tea.Cmd {
	result := make(chan func() *Job, 1)
	m.jobs.Go(func() { result <- job.Run(m.ctx) })
	return func() tea.Msg { return doneMsg(<-result) }
}

// start runs a job while the screen shows its label.
func (m *tui) start(job *Job) tea.Cmd {
	if job == nil {
		m.busy, m.progress = "", nil
		if m.flow.Updating() {
			return tea.Quit
		}
		m.enter()
		return nil
	}
	idle := m.busy == ""
	m.busy, m.progress = job.Label, job.Progress
	if job.Cmd != nil {
		return tea.ExecProcess(job.Cmd, func(err error) tea.Msg { return execMsg{job, err} })
	}
	if idle {
		return tea.Batch(m.background(job), tick())
	}
	return m.background(job)
}

func tick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *tui) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.dark = msg.IsDark()
	case tickMsg:
		if m.busy != "" {
			m.frame++
			if m.progress != nil {
				m.busy = m.progress()
			}
			return m, tick()
		}
	case doneMsg:
		return m, m.start(msg())
	case pricesMsg:
		before := m.flow.Screen().Cursor
		msg()
		if m.cursor == before && len(m.flow.groups) == 0 {
			m.cursor = m.flow.Screen().Cursor // the suggestion may have changed
		}
	case execMsg:
		return m, m.start(msg.job.After(msg.err))
	case tea.PasteMsg:
		if m.busy == "" && m.flow.Screen().Kind == Secret {
			m.secret += printable(msg.Content)
		}
	case tea.KeyPressMsg:
		return m.key(msg)
	}
	return m, nil
}

func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, text)
}

func (m *tui) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		m.cancel()
		return m, tea.Quit
	}
	if m.busy != "" {
		return m, nil
	}
	s := m.flow.Screen()
	switch key {
	case "esc":
		if !m.flow.Back() {
			return m, tea.Quit
		}
		m.enter()
		return m, nil
	case "pgdown", "right":
		m.scroll += max(1, m.page-1)
		return m, nil
	case "pgup", "left":
		m.scroll = max(0, m.scroll-max(1, m.page-1))
		return m, nil
	}
	if s.Kind == Secret {
		switch key {
		case "enter":
			return m, m.start(m.flow.Submit(m.secret))
		case "ctrl+u":
			m.secret = ""
		case "backspace":
			if r := []rune(m.secret); len(r) > 0 {
				m.secret = string(r[:len(r)-1])
			}
		default:
			m.secret += printable(msg.Text)
		}
		return m, nil
	}
	switch key {
	case "l", "L", "shift+l":
		m.flow.NextLanguage()
	case "q":
		return m, tea.Quit
	case "up", "k":
		m.cursor = (m.cursor + len(s.Options) - 1) % max(1, len(s.Options))
	case "down", "j":
		m.cursor = (m.cursor + 1) % max(1, len(s.Options))
	case "space":
		if s.Kind == Pick {
			m.flow.Toggle(s.Options[m.cursor].ID)
		}
	case "enter":
		if s.Kind == Finish {
			return m, tea.Quit
		}
		id := s.Options[m.cursor].ID
		if id == "quit" {
			return m, tea.Quit
		}
		return m, m.start(m.flow.Submit(id))
	}
	return m, nil
}

const (
	maxWidth  = 78
	minWidth  = 36
	minHeight = 12
)

// styles follow Lingqu's black-and-white look; only problems get a colour.
type styles struct{ strong, plain, soft, bad lipgloss.Style }

func (m *tui) styles() styles {
	pick := lipgloss.LightDark(m.dark)
	return styles{
		strong: lipgloss.NewStyle().Bold(true),
		plain:  lipgloss.NewStyle(),
		soft:   lipgloss.NewStyle().Foreground(pick(lipgloss.Color("#6b6b70"), lipgloss.Color("#9b9ba1"))),
		bad:    lipgloss.NewStyle().Foreground(pick(lipgloss.Color("#b91c1c"), lipgloss.Color("#f87171"))),
	}
}

func (m *tui) View() tea.View {
	v := tea.NewView(m.draw())
	v.AltScreen = true
	v.WindowTitle = m.flow.t("app")
	return v
}

// draw lays the screen out between a header and a footer. A long list of rows
// and a long list of options scroll; everything else is always shown whole, or
// the footer says that the window is too small.
func (m *tui) draw() string {
	if m.width == 0 {
		return ""
	}
	if m.width < minWidth || m.height < minHeight {
		return strings.Join(wrapped(m.flow.t("small"), m.width), "\n")
	}
	st := m.styles()
	s := m.flow.Screen()
	width := min(m.width, maxWidth) - 2
	paint := func(style lipgloss.Style, text string) (out []string) {
		for _, line := range wrapped(text, width) {
			out = append(out, style.Render(line))
		}
		return out
	}

	head := st.strong.Render(m.flow.t("app"))
	if s.Step > 0 {
		side := st.soft.Render(fmt.Sprintf("%d/%d  %s", s.Step, Steps, s.StepName))
		if gap := width - ansi.StringWidth(head) - ansi.StringWidth(side); gap > 0 {
			head += strings.Repeat(" ", gap) + side
		}
	}
	rule := st.soft.Render(strings.Repeat("─", width))
	help := m.flow.t(map[Kind]string{Choose: "keys.choose", Pick: "keys.pick", Secret: "keys.secret", Finish: "keys.done"}[s.Kind])
	if s.Kind == Pick && slices.ContainsFunc(s.Options, func(o Option) bool { return o.On }) {
		help = m.flow.t("keys.ticked")
	}

	var top, rows, notes, options, hint []string
	if m.busy != "" {
		dots := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
		top = []string{"", string(dots[m.frame%len(dots)]) + " " + m.busy}
		help = m.flow.t("keys.busy")
	} else {
		if s.Title != "" {
			top = append(append(paint(st.strong, s.Title), paint(st.soft, s.Text)...), "")
		}
		if s.Kind == Secret {
			field := st.soft.Render(m.flow.t("secret.empty"))
			if n := len([]rune(m.secret)); n > 0 {
				field = strings.Repeat("•", min(n, 24)) + "  " + st.soft.Render(m.flow.t("secret.size", "count", n))
			}
			top = append(top, "❯ "+field, "")
		}
		rows = m.rows(s, st, paint)
		if s.Fail != "" {
			notes = append(paint(st.bad, s.Fail), "")
		}
		if s.Warn != "" {
			notes = append(append(notes, paint(st.soft, s.Warn)...), "")
		}
		if len(s.Options) > 0 {
			m.cursor = min(m.cursor, len(s.Options)-1)
			options = m.options(s, st, width)
			if text := s.Options[m.cursor].Hint; text != "" {
				hint = append(hint, "")
				for _, line := range wrapped(text, width-2) {
					hint = append(hint, "  "+st.soft.Render(line))
				}
			}
		}
	}

	foot := paint(st.soft, help)
	room := m.height - 3 - len(foot) // between the two rules
	fixed := len(top) + len(notes) + len(hint)
	if len(options) > 0 && fixed >= room {
		// Drop the spacers before they push the selected option off screen.
		blank := func(line string) bool { return line == "" }
		top = slices.DeleteFunc(top, blank)
		notes = slices.DeleteFunc(notes, blank)
		hint = slices.DeleteFunc(hint, blank)
		fixed = len(top) + len(notes) + len(hint)
	}
	if len(rows) > 0 {
		if space := room - fixed - len(options) - 1; len(rows) > space {
			foot = paint(st.soft, help+"   "+m.flow.t("keys.scroll"))
			room = m.height - 3 - len(foot)
			m.page = max(3, room-fixed-len(options)-1)
			m.scroll = max(0, min(m.scroll, len(rows)-m.page))
			rows = rows[m.scroll:min(len(rows), m.scroll+m.page)]
		}
		rows = append(rows, "")
		fixed += len(rows)
	}
	if visible := max(1, room-fixed); len(options) > visible {
		first := max(0, min(m.cursor-visible/2, len(options)-visible))
		options = options[first : first+visible]
	}
	body := slices.Concat(top, rows, notes, options, hint)
	if len(body) > room {
		foot = paint(st.bad, m.flow.t("small"))
		body = body[:max(0, m.height-3-len(foot))]
	} else if len(body) < room {
		body = append(body, "")
	}
	return " " + strings.Join(slices.Concat([]string{head, rule}, body, []string{rule}, foot), "\n ")
}

func (m *tui) rows(s Screen, st styles, paint func(lipgloss.Style, string) []string) (out []string) {
	for i, row := range s.Rows {
		style := st.plain
		switch {
		case s.Kind == Finish && i == 0:
			style = st.strong
		case s.Kind != Finish && strings.HasPrefix(row, "  "):
			style = st.soft
		}
		if row == "" {
			out = append(out, "")
		}
		out = append(out, paint(style, row)...)
	}
	return out
}

func (m *tui) options(s Screen, st styles, width int) (out []string) {
	column, rest := 0, 0
	for _, o := range s.Options {
		if o.Side+o.Tag != "" {
			column = max(column, ansi.StringWidth(o.Label))
			rest = max(rest, ansi.StringWidth(o.Side+o.Tag))
		}
	}
	aligned := column+rest+10 <= width // otherwise the tag matters more
	for i, o := range s.Options {
		style, line := st.plain, "  "
		if i == m.cursor {
			style, line = st.strong, "❯ "
		}
		if s.Kind == Pick {
			line += map[bool]string{true: "◉ ", false: "○ "}[o.On]
		}
		line = style.Render(line + o.Label)
		if o.Side+o.Tag != "" && aligned {
			line += strings.Repeat(" ", column-ansi.StringWidth(o.Label))
		}
		if o.Side != "" && aligned {
			line += "   " + st.soft.Render(o.Side)
		}
		if o.Tag != "" {
			line += "   " + st.soft.Render(o.Tag)
		}
		out = append(out, ansi.Truncate(line, width, "…"))
	}
	return out
}
