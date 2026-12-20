package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// resolve follows symbolic links so that a linked dotfile keeps its link and
// the file behind it is the one replaced.
func resolve(path string) string {
	for range 40 {
		target, err := os.Readlink(path)
		if err != nil {
			return path
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = target
	}
	return path
}

func readFile(path string) (data []byte, existed bool, err error) {
	data, err = os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	return data, err == nil, err
}

// permissions returns the mode of the file behind path, or 0 if there is none.
// A file made read-only is usually managed by another tool, so it is refused
// instead of being replaced.
func permissions(path string) (fs.FileMode, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if info.Mode()&0o200 == 0 {
		return 0, errors.New("the file is read-only")
	}
	return info.Mode().Perm(), nil
}

// readableByOthers reports whether other users can read a file its owner may
// change. Windows has no such mode; there the folder's access applies.
func readableByOthers(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !onWindows && info.Mode()&0o200 != 0 && info.Mode()&0o077 != 0
}

// writeFile replaces path in one step: readers see the old file or the new
// one, never half of it. Files that hold a key are readable by their owner
// only. Otherwise the file gets mode, or keeps the one it has if mode is 0.
func writeFile(path string, data []byte, private bool, mode fs.FileMode) (err error) {
	path = resolve(path)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if private {
		mode = 0o600
	} else if mode == 0 {
		mode = 0o644
		if info, err := os.Stat(path); err == nil {
			mode = info.Mode().Perm()
		}
	}
	tmp, err := os.CreateTemp(dir, ".lingqu-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if private {
		if err = restrict(tmp.Name()); err != nil {
			return err
		}
	}
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Chmod(mode); err != nil && !onWindows {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return replace(tmp.Name(), path)
}
