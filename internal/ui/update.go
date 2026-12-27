package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/lingqu-io/lingqu-setup/internal/store"
)

// RunUpdate replaces this program if the website's install script installs a
// newer one. The script does the work, as it did the first time: it downloads
// the program and checks it. There is nothing to ask, so there is no screen.
func RunUpdate(ctx context.Context, f *Flow, out io.Writer) error {
	say := func(key string, args ...any) { _, _ = fmt.Fprintln(out, f.t(key, args...)) }
	fail := func(key string, args ...any) error { return errors.New(f.t(key, args...)) }

	say("update.checking")
	name, installed := f.installer()
	script, latest, err := f.Gateway.Installer(ctx, name)
	if err != nil {
		return fail("update.offline", "error", err)
	}
	current := f.Gateway.Version
	if !newer(latest, current) {
		say("update.latest", "version", current)
		return nil
	}
	if !sameFile(f.System.Program, installed) {
		return fail("update.elsewhere", "version", latest, "program", f.short(f.System.Program), "path", f.short(installed))
	}
	say("update.running", "version", latest)
	if err := f.reinstall(name, script, installed); err != nil {
		return fail("update.failed", "error", err)
	}
	say("update.done", "from", current, "to", latest)
	return nil
}

// installer names the install script and the file it installs. That is always
// the same place: a program anywhere else would stay as it is and get a second
// one beside it.
func (f *Flow) installer() (script, installed string) {
	script, program := "setup.sh", "lingqu"
	if f.System.OS == "windows" {
		script, program = "setup.ps1", "lingqu.exe"
	}
	return script, filepath.Join(f.System.Home, ".local", "bin", program)
}

// newVersion looks for a version to offer. A slow answer is not waited for.
func (f *Flow) newVersion(ctx context.Context) string {
	name, installed := f.installer()
	if !sameFile(f.System.Program, installed) {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, latest, err := f.Gateway.Installer(ctx, name)
	if err != nil || !newer(latest, f.Gateway.Version) {
		return ""
	}
	return latest
}

// newer compares two release versions. A build without one is older than any.
func newer(a, b string) bool {
	numbers := func(version string) []int {
		n := make([]int, 3)
		if _, err := fmt.Sscanf(version, "%d.%d.%d", &n[0], &n[1], &n[2]); err != nil {
			return nil
		}
		return n
	}
	return slices.Compare(numbers(a), numbers(b)) > 0
}

func sameFile(a, b string) bool {
	x, errX := os.Stat(a)
	y, errY := os.Stat(b)
	return errX == nil && errY == nil && os.SameFile(x, y)
}

// reinstall runs the install script. Its output is collected, and without a
// terminal it does not start the wizard at the end.
func (f *Flow) reinstall(name string, script []byte, installed string) error {
	dir, err := os.MkdirTemp("", "lingqu-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, script, 0o600); err != nil {
		return err
	}
	cmd := exec.Command("sh", file)
	// With the folder on PATH the script has no startup file to edit.
	cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(installed)+string(os.PathListSeparator)+os.Getenv("PATH"))
	if f.System.OS == "windows" {
		cmd = exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", file)
		// PowerShell 7 hands down its own module folders, and Windows
		// PowerShell cannot load what is in them.
		cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
			return strings.HasPrefix(strings.ToUpper(v), "PSMODULEPATH=")
		})
	}

	// Ctrl+C stops the script. This program stays to put things back.
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	undo, err := store.SetAside(installed)
	if err != nil {
		return err
	}
	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if text := strings.TrimSpace(string(output)); text != "" {
		err = errors.New(text)
	}
	return errors.Join(err, undo())
}
