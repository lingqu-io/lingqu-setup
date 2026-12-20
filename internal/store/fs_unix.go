//go:build !windows

package store

import "os"

const onWindows = false

// restrict is a no-op: os.CreateTemp already makes the file 0600.
func restrict(string) error { return nil }

func replace(from, to string) error { return os.Rename(from, to) }
