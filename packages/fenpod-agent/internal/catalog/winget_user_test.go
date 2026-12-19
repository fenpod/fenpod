package catalog

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/consolesession"
)

func TestUserWingetPath(t *testing.T) {
	want := `C:\Users\dev\AppData\Local\Microsoft\WindowsApps\winget.exe`
	for _, profile := range []string{`C:\Users\dev`, `C:\Users\dev\`} {
		if got := userWingetPath(profile); got != want {
			t.Fatalf("profile %q: got %s", profile, got)
		}
	}
}

func TestPerUserMessagesNameThePackageAndTheFix(t *testing.T) {
	msg := perUserNoConsoleMessage("Postman.Postman")
	for _, want := range []string{"Postman.Postman", "per-user installer", "Sign in", "apply again"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("no-console message lacks %q: %s", want, msg)
		}
	}
	msg = perUserNoWingetMessage("Postman.Postman", "dev", `C:\x\winget.exe`)
	for _, want := range []string{"Postman.Postman", "dev", `C:\x\winget.exe`, "apply again"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("no-winget message lacks %q: %s", want, msg)
		}
	}
}

func TestSafeFileToken(t *testing.T) {
	cases := map[string]string{
		"Postman.Postman":     "Postman.Postman",
		"Notepad++.Notepad++": "Notepad__.Notepad__",
		`..\..\evil`:          ".._.._evil",
		"":                    "package",
	}
	for in, want := range cases {
		if got := safeFileToken(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestWingetOutputLinesDropsProgressNoise(t *testing.T) {
	raw := "\ufeff   -\r   \\\r   |\r   /\rFound Postman [Postman.Postman] Version 12.4.1\r\n" +
		"Downloading https://dl.pstmn.io/download/version/12.4.1/windows_64\r\n" +
		"  \u2588\u2588\u2588\u2592\u2592\u2592  1024 KB / 2048 KB\r  \u2588\u2588\u2588\u2588\u2588\u2588  2048 KB / 2048 KB\r\n" +
		"Successfully verified installer hash\r\n\r\nStarting package install...\r\nStarting package install...\r\nSuccessfully installed\r\n"
	got := wingetOutputLines(raw, 0)
	want := []string{
		"Found Postman [Postman.Postman] Version 12.4.1",
		"Downloading https://dl.pstmn.io/download/version/12.4.1/windows_64",
		"Successfully verified installer hash",
		"Starting package install...",
		"Successfully installed",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v", got)
	}
}

func TestWingetOutputLinesKeepsTheTail(t *testing.T) {
	raw := "one\ntwo\nthree\nfour\n"
	if got := wingetOutputLines(raw, 2); !reflect.DeepEqual(got, []string{"three", "four"}) {
		t.Fatalf("got %#v", got)
	}
	if got := wingetOutputLines("", 5); len(got) != 0 {
		t.Fatalf("empty input: %#v", got)
	}
}

func TestWaitPerUserWinget(t *testing.T) {
	dev := consolesession.User{Name: "dev", ProfileDir: `C:\Users\dev`}
	other := errors.New("access denied")
	cases := []struct {
		name      string
		users     []error // per poll: nil = dev signed in, else the error
		aliasFrom int     // poll index from which the alias exists (-1 never)
		wantErr   string
		wantPolls int
	}{
		{"ready at once", []error{nil}, 0, "", 1},
		{"autologon late", []error{consolesession.ErrNoConsole, consolesession.ErrNoConsole, nil}, 0, "", 3},
		{"alias late", []error{nil}, 2, "", 3},
		{"nobody ever", []error{consolesession.ErrNoConsole}, 0, "nobody is signed in", 4},
		{"alias never", []error{nil}, -1, "sign out and back in", 4},
		{"lookup error", []error{other}, 0, "could not be determined", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Unix(0, 0)
			polls := 0
			d := perUserWaitDeps{
				currentUser: func() (consolesession.User, error) {
					err := tc.users[min(polls, len(tc.users)-1)]
					polls++
					if err != nil {
						return consolesession.User{}, err
					}
					return dev, nil
				},
				aliasExists: func(string) bool { return tc.aliasFrom >= 0 && polls-1 >= tc.aliasFrom },
				sleep:       func(context.Context, time.Duration) error { now = now.Add(time.Minute); return nil },
				now:         func() time.Time { return now },
				budget:      3 * time.Minute,
				interval:    time.Minute,
			}
			user, exe, err := waitPerUserWinget(context.Background(), "Postman.Postman", d)
			if tc.wantErr == "" {
				if err != nil || user.Name != "dev" || !strings.HasSuffix(exe, `WindowsApps\winget.exe`) {
					t.Fatalf("got %v %q %v", user, exe, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error with %q, got %v", tc.wantErr, err)
			}
			if polls != tc.wantPolls {
				t.Fatalf("polls=%d want %d", polls, tc.wantPolls)
			}
		})
	}
}

func TestWaitPerUserWingetRemembersNoConsole(t *testing.T) {
	now := time.Unix(0, 0)
	polls := 0
	signedIn := false
	memo := &noConsoleMemo{}
	d := perUserWaitDeps{
		currentUser: func() (consolesession.User, error) {
			polls++
			if signedIn {
				return consolesession.User{Name: "dev", ProfileDir: `C:\Users\dev`}, nil
			}
			return consolesession.User{}, consolesession.ErrNoConsole
		},
		aliasExists: func(string) bool { return true },
		sleep:       func(context.Context, time.Duration) error { now = now.Add(time.Minute); return nil },
		now:         func() time.Time { return now },
		budget:      3 * time.Minute,
		interval:    time.Minute,
		noConsole:   memo,
	}
	steps := []struct {
		name      string
		signedIn  bool
		advance   time.Duration
		wantErr   bool
		wantPolls int
	}{
		{"first package waits the budget", false, 0, true, 4},
		{"second package fails at once", false, 0, true, 1},
		{"after the window it waits again", false, noConsoleMemoWindow, true, 4},
		{"a sign-in is still seen at once", true, 0, false, 1},
		{"success clears the memo", false, 0, true, 4},
	}
	for _, s := range steps {
		polls, signedIn = 0, s.signedIn
		now = now.Add(s.advance)
		_, _, err := waitPerUserWinget(context.Background(), "Postman.Postman", d)
		if (err != nil) != s.wantErr || polls != s.wantPolls {
			t.Fatalf("%s: err=%v polls=%d want err=%v polls=%d", s.name, err, polls, s.wantErr, s.wantPolls)
		}
	}
}
