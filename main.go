// Command lingqu sets up Claude Code, Codex and Antigravity CLI for Lingqu.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/lingqu-io/lingqu-setup/internal/client"
	"github.com/lingqu-io/lingqu-setup/internal/gateway"
	"github.com/lingqu-io/lingqu-setup/internal/ui"
)

// version is set by the release build.
var version = "dev"

// The program is handed out on its own, so it carries its terms.
var (
	//go:embed LICENSE
	license string
	//go:embed THIRD-PARTY-NOTICES.txt
	notices string
)

const usage = `Usage:
  lingqu            set up or change Claude Code, Codex and Antigravity CLI
  lingqu --plain    the same, as numbered questions without a full-screen interface
  lingqu restore    put back the settings you had before
  lingqu update     update this program
  lingqu uninstall  put back the settings you had before and delete this program
  lingqu version    print the version
  lingqu license    print the license and the third-party notices
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "lingqu:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	plain, command := false, ""
	for _, arg := range args {
		switch arg {
		case "--plain":
			plain = true
		case "restore", "update", "uninstall":
			command = arg
		case "version", "--version":
			fmt.Println("lingqu", version)
			return nil
		case "license":
			fmt.Print(license, "\n\n", notices)
			return nil
		case "help", "--help", "-h":
			fmt.Print(usage)
			return nil
		default:
			fmt.Fprint(os.Stderr, usage)
			return fmt.Errorf("unknown argument %q", arg)
		}
	}
	system, err := client.ThisSystem()
	if err != nil {
		return err
	}
	ctx := context.Background()
	lang := ui.MatchLanguage(locale())
	flow := ui.NewFlow(system, &gateway.Client{API: gateway.API, Site: gateway.Site, Version: version, HTTP: http.DefaultClient}, openBrowser, lang)
	switch command {
	case "update":
		return ui.RunUpdate(ctx, flow, os.Stdout)
	case "uninstall":
		flow.StartUninstall()
	case "restore":
		if !flow.StartRestore() {
			fmt.Println(ui.Text(lang, "restored.nothing"))
			return nil
		}
	}
	if plain || os.Getenv("TERM") == "dumb" {
		err = ui.RunPlain(ctx, flow, os.Stdin, os.Stdout)
	} else if !term.IsTerminal(os.Stdout.Fd()) {
		return fmt.Errorf("%s", ui.Text(lang, "plain.notty"))
	} else {
		err = ui.RunTUI(ctx, flow)
	}
	if text := flow.Summary(); text != "" {
		fmt.Println("\n" + text)
	}
	if err != nil || !flow.Updating() {
		return err
	}
	if err := ui.RunUpdate(ctx, flow, os.Stdout); err != nil {
		return err
	}
	return restart(system.Program, plain)
}

// restart opens the wizard again after an update, as the new version.
func restart(program string, plain bool) error {
	cmd := exec.Command(program)
	if plain {
		cmd.Args = append(cmd.Args, "--plain")
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		os.Exit(max(1, exit.ExitCode())) // it has said why
	}
	return err
}

// locale asks the system which language the user reads. macOS terminals often
// leave LANG at English whatever the system language is.
func locale() string {
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
			return strings.Trim(string(out), "( \n\"")
		}
	}
	if runtime.GOOS == "windows" {
		return windowsLocale()
	}
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(name); v != "" {
			return v
		}
	}
	return ""
}

func openBrowser(url string) bool {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return false // a server: the address is on screen
		}
		cmd = exec.Command("xdg-open", url)
	}
	if cmd.Start() != nil {
		return false
	}
	go func() { _ = cmd.Wait() }()
	return true
}
