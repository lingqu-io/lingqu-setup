package client

import (
	"os"
	"path/filepath"
	"regexp"

	"github.com/lingqu-io/lingqu-setup/internal/gateway"
	"github.com/lingqu-io/lingqu-setup/internal/store"
)

// ClaudeCode is Anthropic's client, for both Claude groups.
var ClaudeCode = Client{
	ID: "claude", Name: "Claude Code", Command: "claude",
	dirs: func(System) []string { return nil },
	install: map[string]string{
		"sh":         "curl -fsSL https://claude.ai/install.sh | bash",
		"powershell": "irm https://claude.ai/install.ps1 | iex",
	},
	npm: &npmPackage{
		name: "@anthropic-ai/claude-code",
		build: func(s System, version string) (string, string) {
			name := "@anthropic-ai/claude-code-" + npmPlatform(s)
			if alpine, _ := filepath.Glob("/lib/libc.musl-*.so.1"); s.OS == "linux" && len(alpine) > 0 {
				name += "-musl"
			}
			return name, version
		},
		folder: func(s System) string { return filepath.Join(s.Home, ".local", "share", "claude") },
		place:  placeClaude,
	},
	App: App{
		Name: "Claude", bundles: []string{"Claude.app"}, id: "com.anthropic.claudefordesktop",
		windows: []string{"Packages/Claude_*", "AnthropicClaude/claude.exe"}, Import: true,
	},
	changes: claudeChanges,
	saved: func(s System) string {
		if store.Value(claudeSettings(s), store.JSON, "env.ANTHROPIC_BASE_URL") != gateway.API {
			return ""
		}
		return store.Value(claudeSettings(s), store.JSON, "env.ANTHROPIC_AUTH_TOKEN")
	},
	model: func(s System) string {
		model := store.Value(claudeSettings(s), store.JSON, "env.ANTHROPIC_MODEL")
		if model == store.Value(claudeSettings(s), store.JSON, "env.ANTHROPIC_DEFAULT_HAIKU_MODEL") {
			// Setup.Fable pins both alike. That was a way around a locked
			// account, not the user's choice, and is worked out anew each time.
			return ""
		}
		return model
	},
	try: func(model string) []string {
		args := []string{"-p", Prompt, "--permission-mode", "default"}
		if model != "" {
			args = append(args, "--model", model)
		}
		return args
	},
}

// placeClaude keeps the program by version and links the command to it.
// Windows has the program itself in the command's place.
func placeClaude(s System, version, files string) error {
	bin := filepath.Join(s.Home, ".local", "bin")
	versions := filepath.Join(s.Home, ".local", "share", "claude", "versions")
	for _, dir := range []string{bin, versions} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if s.OS == "windows" {
		return os.Rename(filepath.Join(files, "claude.exe"), filepath.Join(bin, "claude.exe"))
	}
	program := filepath.Join(versions, version)
	if err := os.Rename(filepath.Join(files, "claude"), program); err != nil {
		return err
	}
	if err := os.Chmod(program, 0o755); err != nil {
		return err
	}
	return link(program, filepath.Join(bin, "claude"))
}

func claudeSettings(s System) string {
	return filepath.Join(home(s, "CLAUDE_CONFIG_DIR", ".claude"), "settings.json")
}

// claudeConflicts would send requests elsewhere, pin another provider's
// models, or make auto mode run its own classifier requests through the
// gateway instead of the server-side check.
var claudeConflicts = []string{
	"ANTHROPIC_CUSTOM_HEADERS", "ANTHROPIC_SMALL_FAST_MODEL",
	"ANTHROPIC_DEFAULT_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL",
	"ANTHROPIC_DEFAULT_FABLE_MODEL", "CLAUDE_CODE_SUBAGENT_MODEL", "CLAUDE_CODE_OAUTH_TOKEN",
	"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
	"CLAUDE_CODE_AUTO_MODE_SERVER", "CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS",
}

var claudeModel = regexp.MustCompile(`^(claude-[a-z0-9-]+|opus|sonnet|haiku|fable|opusplan|default)(\[1m\])?$`)

func claudeChanges(s System, setup Setup) []store.Change {
	ops := []store.Op{
		store.Set("env.ANTHROPIC_BASE_URL", store.Quote(gateway.API)),
		store.Set("env.ANTHROPIC_AUTH_TOKEN", store.Quote(setup.Key)),
		// Claude Code sends this key along with the token. Empty, it hides one the
		// user has set in the terminal, which must not reach Lingqu.
		store.Set("env.ANTHROPIC_API_KEY", `""`),
		// /model then lists what the key can use.
		store.Set("env.CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY", `"1"`),
		store.Set("disableAutoMode", `"disable"`),
	}
	mode := "default"
	if setup.SkipPermissions {
		mode = "bypassPermissions"
	}
	ops = append(ops, store.Set("permissions.defaultMode", store.Quote(mode)))
	pin := func(name string, on bool) {
		if on {
			ops = append(ops, store.Set("env."+name, store.Quote(setup.Model)))
		} else {
			ops = append(ops, store.Remove("env."+name))
		}
	}
	pin("ANTHROPIC_MODEL", setup.Model != "")
	pin("ANTHROPIC_DEFAULT_HAIKU_MODEL", setup.Fable)
	for _, name := range claudeConflicts {
		ops = append(ops, store.Remove("env."+name))
	}
	for _, key := range []string{"apiKeyHelper", "modelOverrides"} {
		ops = append(ops, store.Remove(key))
	}
	// Keep a preference such as "opus"; drop a model the gateway cannot serve.
	if model := store.Value(claudeSettings(s), store.JSON, "model"); setup.Model != "" || !claudeModel.MatchString(model) {
		ops = append(ops, store.Remove("model"))
	}
	return []store.Change{{Path: claudeSettings(s), Format: store.JSON, Private: true, Ops: ops}}
}
