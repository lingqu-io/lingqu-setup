package client

import (
	"path/filepath"

	"github.com/lingqu-io/lingqu-setup/internal/gateway"
	"github.com/lingqu-io/lingqu-setup/internal/store"
)

// Agy is Google's Antigravity CLI.
var Agy = Client{
	ID: "agy", Name: "Antigravity CLI", Command: "agy",
	dirs: func(s System) []string {
		return []string{filepath.Join(s.Env("LOCALAPPDATA"), "agy", "bin"), filepath.Join(s.Home, ".gemini", "bin")}
	},
	install: map[string]string{
		"sh":         "curl -fsSL https://antigravity.google/cli/install.sh | bash",
		"powershell": "irm https://antigravity.google/cli/install.ps1 | iex",
	},
	App: App{
		Name: "Antigravity", bundles: []string{"Antigravity.app"}, id: "com.google.antigravity",
		windows: []string{"Programs/*ntigravity/Antigravity.exe"},
	},
	changes: agyChanges,
	saved: func(s System) string {
		if store.Value(agyConfig(s), store.JSON, "gateway.url") != gateway.API {
			return ""
		}
		return store.Value(agyConfig(s), store.JSON, "gateway.apiKey")
	},
	model: func(s System) string { return store.Value(agyConfig(s), store.JSON, "models.defaultModelId") },
	try: func(model string) []string {
		args := []string{"-p", Prompt}
		if model != "" {
			args = append(args, "--model", model)
		}
		return args
	},
}

func agyConfig(s System) string { return filepath.Join(s.Home, ".gemini", "config", "config.json") }

func agyChanges(s System, setup Setup) []store.Change {
	model := store.Remove("models.defaultModelId")
	if setup.Model != "" {
		model = store.Set("models.defaultModelId", store.Quote(setup.Model))
	}
	return []store.Change{
		{Path: agyConfig(s), Format: store.JSON, Private: true, Ops: []store.Op{
			store.Set("gateway.enabled", "true"),
			store.Set("gateway.url", store.Quote(gateway.API)),
			store.Set("gateway.apiKey", store.Quote(setup.Key)),
			store.Set("gateway.wireProtocol", `"genai"`),
			store.Remove("gateway.customHeaders"),
			model,
		}},
		{Path: filepath.Join(s.Home, ".gemini", "antigravity-cli", "settings.json"), Format: store.JSON, Ops: []store.Op{
			// Ask before acting. The empty string is the documented name of the
			// asking mode; without the key, agy starts in its automatic one.
			store.Set("toolPermission", `"request-review"`),
			store.Set("agentMode", `""`),
			store.Remove("modelProvider"),
			store.Remove("model"),
		}},
	}
}
