package store

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

const onWindows = true

// restrict gives the file to the current user alone and stops it inheriting
// wider access from its folder.
func restrict(path string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	acl, err := windows.ACLFromEntries([]windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_ALL,
		AccessMode:        windows.GRANT_ACCESS,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(user.User.Sid),
		},
	}}, nil)
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}

// replace retries for a moment: another program may have the file open.
func replace(from, to string) (err error) {
	for attempt := range 10 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(time.Duration(attempt+1) * 30 * time.Millisecond)
	}
	return err
}

// RemoveProgram deletes this program's own file. Windows does not delete a
// program that is running but lets it be moved, so the file then goes to the
// temporary folder; left is its new place.
func RemoveProgram(path string) (left string, err error) {
	if os.Remove(path) == nil {
		return "", nil
	}
	return moveOut(path)
}

// SetAside makes room for a new version of this program: a program that is
// running cannot be overwritten. undo puts it back.
func SetAside(path string) (undo func() error, err error) {
	left, err := moveOut(path)
	return func() error { return replace(left, path) }, err
}

// moveOut moves a program to the temporary folder and deletes the ones moved
// there earlier, except any that is still running.
func moveOut(path string) (left string, err error) {
	const name = "lingqu-removed-"
	earlier, _ := filepath.Glob(filepath.Join(os.TempDir(), name+"*.exe"))
	for _, file := range earlier {
		_ = os.Remove(file)
	}
	left = filepath.Join(os.TempDir(), fmt.Sprintf("%s%d.exe", name, os.Getpid()))
	return left, replace(path, left)
}
