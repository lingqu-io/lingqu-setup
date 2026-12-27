// Package client knows the three official command-line clients: how to find and
// install them, which settings point them at Lingqu, and how to try them out.
package client

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/lingqu-io/lingqu-setup/internal/gateway"
	"github.com/lingqu-io/lingqu-setup/internal/store"
)

// System is the machine the wizard runs on. Tests substitute their own.
type System struct {
	OS      string // runtime.GOOS
	Arch    string // runtime.GOARCH
	Home    string
	Apps    string // the shared Applications folder of macOS
	State   string // this program's own folder
	Program string // this program's file
	Env     func(string) string
	IsRoot  bool
}

// ThisSystem describes the current machine.
func ThisSystem() (System, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return System{}, err
	}
	program, err := os.Executable()
	if err != nil {
		program = filepath.Join(home, ".local", "bin", "lingqu") // where the install script puts it
	}
	s := System{OS: runtime.GOOS, Arch: runtime.GOARCH, Home: home, Apps: "/Applications", State: filepath.Join(home, ".config", "lingqu"), Program: program, Env: os.Getenv, IsRoot: os.Geteuid() == 0}
	if s.OS == "windows" {
		s.IsRoot = false
		if dir := os.Getenv("APPDATA"); dir != "" {
			s.State = filepath.Join(dir, "lingqu")
		}
	}
	return s, nil
}

// Setup is what the user chose for one client.
type Setup struct {
	Group gateway.Group
	Key   string
	Model string // empty: the client's own default
	// Fable is set for accounts that may only call Fable so far: every request,
	// background ones included, then goes to Model.
	Fable bool
	// SkipPermissions turns off Claude Code's permission prompts.
	SkipPermissions bool
}

// Client is one official command-line client.
type Client struct {
	ID, Name, Command string
	dirs              func(System) []string // where installers put it
	install           map[string]string     // by shell: sh, powershell
	npm               *npmPackage           // nil: not published there
	App               App
	changes           func(System, Setup) []store.Change
	saved             func(System) string // the Lingqu key in its configuration
	model             func(System) string // the model pinned next to it
	try               func(model string) []string
}

// For returns the official client of a group.
func For(g gateway.Group) *Client {
	switch g {
	case gateway.OpenAI:
		return &Codex
	case gateway.Antigravity:
		return &Agy
	}
	return &ClaudeCode
}

// Changes lists the edits that point the client at Lingqu.
func (c *Client) Changes(s System, setup Setup) []store.Change {
	changes := c.changes(s, setup)
	if c.App.Import && c.HasApp(s) {
		changes = append(changes, importChange(s, setup))
	}
	return changes
}

// SavedKey returns the Lingqu key already in the client's configuration.
func (c *Client) SavedKey(s System) string { return c.saved(s) }

// SavedModel returns the model the client is set to use with Lingqu. It is
// empty when the client follows its own default.
func (c *Client) SavedModel(s System) string {
	if c.saved(s) == "" {
		return ""
	}
	return c.model(s)
}

// Find locates the installed program, also where a fresh installation puts it
// before the terminal has picked up the new PATH.
func (c *Client) Find(s System) (string, bool) {
	if path, err := exec.LookPath(c.Command); err == nil {
		return path, true
	}
	name := c.Command
	if s.OS == "windows" {
		name += ".exe"
	}
	for _, dir := range append(c.dirs(s), filepath.Join(s.Home, ".local", "bin")) {
		path := filepath.Join(dir, name)
		if !filepath.IsAbs(path) {
			continue // the variable it starts with is not set
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, true
		}
	}
	return "", false
}

// OnPath reports whether typing the command works in this terminal.
func (c *Client) OnPath() bool {
	_, err := exec.LookPath(c.Command)
	return err == nil
}

// InstallCommand is the vendor's own installer, as the user would type it.
func (c *Client) InstallCommand(s System) (shown string, cmd *exec.Cmd) {
	if s.OS == "windows" {
		shown = c.install["powershell"]
		return shown, exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", shown)
	}
	shown = c.install["sh"]
	return shown, exec.Command("sh", "-c", shown)
}

// Trial is the outcome of one short request sent by the official client.
type Trial struct {
	OK       bool
	TimedOut bool
	Output   string // the client's last words when it failed
	full     string
}

func failed(output string) Trial {
	output = ansi.ReplaceAllString(output, "")
	return Trial{Output: lastLines(output, 3), full: output}
}

// The status as the three clients print it. A bare number could be part of a
// port, a time or a request ID.
var (
	paymentRequired = regexp.MustCompile(`(?i)\b(error|status|code|http)\b[^\n0-9]{0,12}402\b|\b402\b[^\n0-9]{0,4}payment`)
	unavailable     = regexp.MustCompile(`(?i)\b(error|status|code|http)\b[^\n0-9]{0,12}5(0[0234]|2\d)\b|\b503\b[^\n0-9]{0,4}service`)
)

// PaymentRequired reports whether the gateway turned the request down over the
// account's credit.
func (t Trial) PaymentRequired() bool { return !t.OK && paymentRequired.MatchString(t.full) }

// Unavailable reports whether the request arrived but the model cannot answer at
// the moment.
func (t Trial) Unavailable() bool { return !t.OK && unavailable.MatchString(t.full) }

// Prompt is the whole trial request.
const Prompt = "Reply with only OK"

var ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

// Try runs the client once in an empty folder. Only the official client sends
// model requests; this program never does.
func (c *Client) Try(ctx context.Context, s System, model string) Trial {
	path, ok := c.Find(s)
	if !ok {
		return Trial{Output: c.Command + ": not found"}
	}
	dir, err := os.MkdirTemp("", "lingqu-try-")
	if err != nil {
		return Trial{Output: err.Error()}
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, c.try(model)...)
	cmd.Dir = dir
	// Left alone, Claude Code retries a gateway error ten times, a minute apart.
	cmd.Env = append(os.Environ(), "CLAUDE_CODE_MAX_RETRIES=1")
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	if err == nil {
		return Trial{OK: true}
	}
	if ctx.Err() != nil {
		return Trial{TimedOut: true}
	}
	return failed(string(out))
}

func lastLines(text string, n int) string {
	var lines []string
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "Reconnecting...") || strings.HasPrefix(line, "AGY_ERROR:") {
			continue // progress, and the error above once more as JSON
		}
		if r := []rune(line); len(r) > 200 {
			line = string(r[:200]) + "…" // an error page or JSON document
		}
		if line != "" && (len(lines) == 0 || lines[len(lines)-1] != line) {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

func home(s System, env string, parts ...string) string {
	if env != "" {
		if dir := s.Env(env); filepath.IsAbs(dir) {
			return dir
		}
	}
	return filepath.Join(append([]string{s.Home}, parts...)...)
}
