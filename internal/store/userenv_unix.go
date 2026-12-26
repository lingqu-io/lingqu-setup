//go:build !windows

package store

import "errors"

func readUserEnv() ([]byte, bool, error) { return nil, false, nil }

func writeUserEnv([]byte, map[string]keyRecord) error {
	return errors.New("the user environment is a Windows feature")
}

// AddUserPath is for Windows. Elsewhere the install script sees to PATH.
func AddUserPath(string) error { return nil }
