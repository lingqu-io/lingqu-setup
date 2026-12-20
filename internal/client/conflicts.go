package client

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/lingqu-io/lingqu-setup/internal/store"
)

// Conflict is an environment variable, set outside the client's own settings,
// that would still change how the client behaves.
type Conflict struct {
	Name string
	File string // startup file, or empty for the Windows user environment
	line string
}

// shellConflicts leaves out variables the written settings already override,
// such as ANTHROPIC_BASE_URL and ANTHROPIC_API_KEY.
var shellConflicts = map[string][]string{
	"claude": {
		"ANTHROPIC_MODEL", "ANTHROPIC_DEFAULT_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL",
		"ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_DEFAULT_HAIKU_MODEL", "ANTHROPIC_DEFAULT_FABLE_MODEL",
		"ANTHROPIC_SMALL_FAST_MODEL", "ANTHROPIC_CUSTOM_HEADERS", "CLAUDE_CODE_SUBAGENT_MODEL",
		"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
		"CLAUDE_CODE_AUTO_MODE_SERVER", "CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS",
	},
	"agy": {
		"AGY_LLM_GATEWAY_URL", "AGY_LLM_GATEWAY_API_KEY", "AGY_LLM_GATEWAY_WIRE_PROTOCOL",
		"AGY_LLM_GATEWAY_MODELS", "AGY_LLM_GATEWAY_HEADERS",
	},
}

// assignment matches a line that does nothing but set one variable, in sh or
// fish syntax. Anything more complicated is left to the user.
var assignment = regexp.MustCompile(`^\s*(?:export\s+|set\s+(?:-\w+\s+)+)?([A-Z][A-Z0-9_]*)(?:=|\s+)(?:"[^"]*"|'[^']*'|[^\s"';&|]*)\s*(?:#.*)?$`)

// Conflicts looks through the startup files, or the Windows user environment.
func (c *Client) Conflicts(s System) []Conflict {
	names := shellConflicts[c.ID]
	if len(names) == 0 {
		return nil
	}
	var out []Conflict
	if s.OS == "windows" {
		for _, name := range names {
			if store.Value("", store.UserEnv, name) != "" {
				out = append(out, Conflict{Name: name})
			}
		}
		return out
	}
	for _, path := range startupFiles(s) {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		continued := false
		for line := range strings.Lines(string(data)) {
			line = strings.TrimRight(line, "\r\n")
			partial := continued || strings.HasSuffix(line, "\\")
			continued = strings.HasSuffix(line, "\\")
			if partial {
				continue // part of a longer command
			}
			if m := assignment.FindStringSubmatch(line); m != nil && slices.Contains(names, m[1]) {
				out = append(out, Conflict{Name: m[1], File: path, line: line})
			}
		}
	}
	return out
}

// startupFiles lists where shells read their settings. The usual places count
// even when ZDOTDIR is set: some terminals set it only for their own start.
func startupFiles(s System) []string {
	var out []string
	add := func(dir string, names ...string) {
		for _, name := range names {
			if path := filepath.Join(dir, name); !slices.Contains(out, path) {
				out = append(out, path)
			}
		}
	}
	for _, dir := range []string{s.Home, home(s, "ZDOTDIR")} {
		add(dir, ".zshrc", ".zshenv", ".zprofile")
	}
	add(s.Home, ".bashrc", ".bash_profile", ".bash_login", ".profile")
	add(filepath.Join(home(s, "XDG_CONFIG_HOME", ".config"), "fish"), "config.fish")
	return out
}

// Disable turns conflicts into changes: startup lines are commented out, user
// variables removed.
func Disable(conflicts []Conflict) []store.Change {
	var out []store.Change
	for _, c := range conflicts {
		path, format, key := c.File, store.Shell, c.line
		if path == "" {
			path, format, key = `HKCU\Environment`, store.UserEnv, c.Name
		}
		i := slices.IndexFunc(out, func(x store.Change) bool { return x.Path == path })
		if i < 0 {
			out = append(out, store.Change{Path: path, Format: format})
			i = len(out) - 1
		}
		out[i].Ops = append(out[i].Ops, store.Remove(key))
	}
	return out
}
