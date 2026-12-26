package client

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/lingqu-io/lingqu-setup/internal/gateway"
	"github.com/lingqu-io/lingqu-setup/internal/store"
)

// App is a vendor's desktop application. ChatGPT, which contains Codex, and
// Antigravity read the settings of the command-line client. Claude keeps its
// own and takes a new connection only from a file the user imports.
type App struct {
	Name    string
	bundles []string // in the Applications folder
	id      string   // bundle identifier; another app may have the same name
	windows []string // patterns below LOCALAPPDATA
	Import  bool
}

// HasApp reports whether the client's desktop application is installed.
func (c *Client) HasApp(s System) bool {
	switch s.OS {
	case "darwin":
		for _, dir := range []string{s.Apps, filepath.Join(s.Home, "Applications")} {
			for _, name := range c.App.bundles {
				info, err := os.ReadFile(filepath.Join(dir, name, "Contents", "Info.plist"))
				if err == nil && bytes.Contains(info, []byte(c.App.id)) {
					return true
				}
			}
		}
	case "windows":
		local := s.Env("LOCALAPPDATA")
		if !filepath.IsAbs(local) {
			return false
		}
		for _, pattern := range c.App.windows {
			if found, _ := filepath.Glob(filepath.Join(local, filepath.FromSlash(pattern))); len(found) > 0 {
				return true
			}
		}
	}
	return false
}

// ImportFile is the configuration for the user to import into Claude.
func ImportFile(s System) string { return filepath.Join(s.State, "claude-desktop.json") }

// importChange writes it, in the flat form that Claude exports itself.
func importChange(s System, setup Setup) store.Change {
	return store.Change{Path: ImportFile(s), Format: store.JSON, Private: true, Ops: []store.Op{
		store.Set("inferenceProvider", `"gateway"`),
		store.Set("inferenceCredentialKind", `"static"`),
		store.Set("inferenceGatewayBaseUrl", store.Quote(gateway.API)),
		store.Set("inferenceGatewayApiKey", store.Quote(setup.Key)),
		store.Set("inferenceGatewayAuthScheme", `"bearer"`),
	}}
}
