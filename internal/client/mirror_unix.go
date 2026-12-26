//go:build !windows

package client

import (
	"fmt"
	"os"
)

// link makes path point to target, replacing an earlier link in one step.
func link(target, path string) error {
	tmp := fmt.Sprintf("%s.lingqu-%d", path, os.Getpid())
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
