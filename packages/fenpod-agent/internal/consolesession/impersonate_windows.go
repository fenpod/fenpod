//go:build windows

package consolesession

import (
	"fmt"
	"runtime"

	"golang.org/x/sys/windows"
)

var procImpersonateLoggedOnUser = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateLoggedOnUser")

// AsUser runs fn on one OS thread that impersonates the user signed in at the
// console, so files fn opens are opened with that user's rights: a junction or
// link the user placed in their own profile cannot lead the service anywhere the
// user could not write. fn must not start goroutines that touch files.
func AsUser(fn func() error) error {
	token, _, err := consoleUserToken()
	if err != nil {
		return err
	}
	defer token.Close()

	runtime.LockOSThread()
	if r, _, callErr := procImpersonateLoggedOnUser.Call(uintptr(token)); r == 0 {
		runtime.UnlockOSThread()
		return fmt.Errorf("%w: impersonate the console user: %v", ErrLaunch, callErr)
	}
	reverted := false
	defer func() {
		if reverted {
			runtime.UnlockOSThread()
		}
		// Otherwise the thread stays locked and ends with this goroutine, so no
		// other code ever runs on a thread that still carries the user's token.
	}()
	fnErr := fn()
	if err := windows.RevertToSelf(); err != nil {
		return fmt.Errorf("%w: stop impersonating the console user: %v", ErrLaunch, err)
	}
	reverted = true
	return fnErr
}
