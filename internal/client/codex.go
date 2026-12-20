package client

import (
	"path/filepath"
	"strings"

	"github.com/lingqu-io/lingqu-setup/internal/gateway"
	"github.com/lingqu-io/lingqu-setup/internal/store"
)

// Codex is OpenAI's client.
var Codex = Client{
	ID: "codex", Name: "Codex", Command: "codex",
	dirs: func(s System) []string {
		return []string{s.Env("CODEX_INSTALL_DIR"), filepath.Join(s.Env("LOCALAPPDATA"), "Programs", "OpenAI", "Codex", "bin")}
	},
	install: map[string]string{
		"sh":         "curl -fsSL https://chatgpt.com/codex/install.sh | sh",
		"powershell": "irm https://chatgpt.com/codex/install.ps1 | iex",
	},
	changes: codexChanges,
	saved:   func(s System) string { return store.Value(codexKey(s), store.Raw, "") },
	try: func(model string) []string {
		args := []string{"exec", "--skip-git-repo-check", "--sandbox", "read-only"}
		if model != "" {
			args = append(args, "--model", model)
		}
		return append(args, Prompt)
	},
}

func codexKey(s System) string { return filepath.Join(s.State, "keys", "openai.key") }

func codexChanges(s System, setup Setup) []store.Change {
	// Codex asks this command for the key, so the key stays out of config.toml
	// and needs no environment variable.
	command, args := "/bin/cat", []string{codexKey(s)}
	if s.OS == "windows" {
		command, args = "cmd", []string{"/d", "/c", "type", codexKey(s)}
	}
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = store.Quote(arg)
	}
	provider := strings.Join([]string{
		"[model_providers.lingqu]",
		`name = "Lingqu"`,
		"base_url = " + store.Quote(gateway.API+"/v1"),
		`wire_api = "responses"`,
		"",
		"[model_providers.lingqu.auth]",
		"command = " + store.Quote(command),
		"args = [" + strings.Join(quoted, ", ") + "]",
		"",
	}, "\n")
	ops := []store.Op{
		store.Set("model_provider", `"lingqu"`),
		store.Set("model", store.Quote(setup.Model)),
		// Approvals come to the user, not to an extra model request.
		store.Set("approvals_reviewer", `"user"`),
		store.Set("[model_providers.lingqu]", provider),
	}
	return []store.Change{
		{Path: codexKey(s), Format: store.Raw, Private: true, Ops: []store.Op{store.Set("", setup.Key)}},
		{Path: filepath.Join(home(s, "CODEX_HOME", ".codex"), "config.toml"), Format: store.TOML, Ops: ops},
	}
}
