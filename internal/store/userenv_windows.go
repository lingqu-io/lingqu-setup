package store

import (
	"encoding/json"
	"errors"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// readUserEnv returns HKCU\Environment as a JSON object of strings.
func readUserEnv() ([]byte, bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	if err != nil {
		return nil, false, err
	}
	defer k.Close()
	names, err := k.ReadValueNames(0)
	if err != nil {
		return nil, false, err
	}
	vars := map[string]string{}
	for _, name := range names {
		if value, _, err := k.GetStringValue(name); err == nil {
			vars[name] = value
		}
	}
	data, err := json.Marshal(vars)
	return data, true, err
}

// writeUserEnv updates the recorded variables only.
func writeUserEnv(data []byte, keys map[string]keyRecord) error {
	var vars map[string]string
	if err := json.Unmarshal(data, &vars); err != nil {
		return err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name := range keys {
		value, ok := vars[name]
		if now, _, readErr := k.GetStringValue(name); ok && readErr == nil && now == value {
			continue
		}
		if ok && strings.Contains(value, "%") {
			err = k.SetExpandStringValue(name, value) // it refers to other variables
		} else if ok {
			err = k.SetStringValue(name, value)
		} else if err = k.DeleteValue(name); errors.Is(err, registry.ErrNotExist) {
			err = nil
		}
		if err != nil {
			return err
		}
	}
	announceEnv()
	return nil
}

// AddUserPath puts a folder first on the user's PATH unless it is there already.
func AddUserPath(dir string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	// The raw value: expanding it would freeze entries such as %USERPROFILE%.
	path, _, err := k.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	for _, entry := range strings.Split(path, ";") {
		if full, err := registry.ExpandString(entry); err == nil && strings.EqualFold(strings.TrimRight(full, `\`), dir) {
			return nil
		}
	}
	if path != "" {
		dir += ";" + path
	}
	if err := k.SetExpandStringValue("Path", dir); err != nil {
		return err
	}
	announceEnv()
	return nil
}

// announceEnv tells running programs, Explorer above all, to reread the
// environment so that new terminals see the change.
func announceEnv() {
	const broadcast, settingChange, abortIfHung = 0xffff, 0x001a, 0x0002
	name, _ := syscall.UTF16PtrFromString("Environment")
	send := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	_, _, _ = send.Call(broadcast, settingChange, 0, uintptr(unsafe.Pointer(name)), abortIfHung, 2000, 0)
}
