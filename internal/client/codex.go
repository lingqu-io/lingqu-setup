package client

import (
	"errors"
	"os"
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
	npm: &npmPackage{
		name: "@openai/codex",
		build: func(s System, version string) (string, string) {
			return "@openai/codex", version + "-" + npmPlatform(s)
		},
		folder: codexPrograms,
		place:  placeCodex,
	},
	App: App{
		Name: "ChatGPT", bundles: []string{"ChatGPT.app", "Codex.app"}, id: "com.openai.codex",
		windows: []string{"Packages/OpenAI.Codex_*"},
	},
	changes: codexChanges,
	saved:   func(s System) string { return store.Value(codexKey(s), store.Raw, "") },
	model: func(s System) string {
		if store.Value(codexConfig(s), store.TOML, "model_provider") != "lingqu" {
			return "" // the model is another provider's
		}
		return store.Value(codexConfig(s), store.TOML, "model")
	},
	try: func(model string) []string {
		args := []string{"exec", "--skip-git-repo-check", "--sandbox", "read-only"}
		if model != "" {
			args = append(args, "--model", model)
		}
		return append(args, Prompt)
	},
}

func codexPrograms(s System) string {
	return filepath.Join(home(s, "CODEX_HOME", ".codex"), "packages", "standalone")
}

// placeCodex keeps the program by version, points "current" at it and the
// command at "current", so that Codex's own updater recognizes the installation.
func placeCodex(s System, version, files string) error {
	found, _ := filepath.Glob(filepath.Join(files, "vendor", "*", "codex-package.json"))
	if len(found) != 1 {
		return errors.New("the Codex package is not laid out as expected")
	}
	unpacked := filepath.Dir(found[0])
	name := version + "-" + filepath.Base(unpacked)
	release := filepath.Join(codexPrograms(s), "releases", name)
	current := filepath.Join(codexPrograms(s), "current")
	bin := s.Env("CODEX_INSTALL_DIR")
	if !filepath.IsAbs(bin) {
		bin = filepath.Join(s.Home, ".local", "bin")
		if s.OS == "windows" {
			bin = filepath.Join(s.Env("LOCALAPPDATA"), "Programs", "OpenAI", "Codex", "bin")
		}
	}
	for _, dir := range []string{filepath.Dir(release), filepath.Dir(bin)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(release); err != nil { // left by an installation that was cut short
		return err
	}
	if err := os.Rename(unpacked, release); err != nil {
		return err
	}
	if err := link(release, current); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(codexPrograms(s), "auto-update-version"), []byte(name), 0o644); err != nil {
		return err
	}
	if s.OS == "windows" {
		if err := link(filepath.Join(current, "bin"), bin); err != nil {
			return err
		}
		return store.AddUserPath(bin)
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	if err := link(filepath.Join("bin", "codex"), filepath.Join(release, "codex")); err != nil {
		return err
	}
	commands := []string{"codex"}
	if s.OS == "darwin" {
		commands = append(commands, "codex-code-mode-host")
	}
	for _, command := range commands {
		if err := link(filepath.Join(current, "bin", command), filepath.Join(bin, command)); err != nil {
			return err
		}
	}
	return nil
}

func codexKey(s System) string { return filepath.Join(s.State, "keys", "openai.key") }

func codexConfig(s System) string {
	return filepath.Join(home(s, "CODEX_HOME", ".codex"), "config.toml")
}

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
	// The default is the absence of a model override, including on a rerun
	// after a previous setup pinned a model.
	model := store.Remove("model")
	if setup.Model != "" {
		model = store.Set("model", store.Quote(setup.Model))
	}
	ops := []store.Op{
		store.Set("model_provider", `"lingqu"`),
		model,
		// Approvals come to the user, not to an extra model request.
		store.Set("approvals_reviewer", `"user"`),
		store.Set("[model_providers.lingqu]", provider),
	}
	return []store.Change{
		{Path: codexKey(s), Format: store.Raw, Private: true, Ops: []store.Op{store.Set("", setup.Key)}},
		{Path: codexConfig(s), Format: store.TOML, Ops: ops},
	}
}
