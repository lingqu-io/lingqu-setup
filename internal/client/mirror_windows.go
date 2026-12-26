package client

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// link makes the folder path a junction to target. Unlike a symbolic link, a
// junction needs no special rights. An earlier junction is replaced; a folder
// with files in it is not, and the error says so.
func link(target, path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	system, err := windows.GetSystemDirectory() // PATH may lack it
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(system, "cmd.exe"))
	// Quoted by hand: cmd has its own rules, and a folder name may contain "&".
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: fmt.Sprintf(`cmd /d /s /c "mklink /J "%s" "%s""`, path, target)}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("mklink: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
