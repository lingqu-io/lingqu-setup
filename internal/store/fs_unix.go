//go:build !windows

package store

import "os"

const onWindows = false

// restrict is a no-op: os.CreateTemp already makes the file 0600.
func restrict(string) error { return nil }

func replace(from, to string) error { return os.Rename(from, to) }

// RemoveProgram deletes this program's own file. On Windows the file may have
// to stay somewhere else; left is that place.
func RemoveProgram(path string) (left string, err error) { return "", os.Remove(path) }

// SetAside makes room for a new version of this program. Only Windows needs it.
func SetAside(string) (undo func() error, err error) { return func() error { return nil }, nil }
