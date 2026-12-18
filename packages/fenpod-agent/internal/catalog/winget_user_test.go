package catalog

import (
	"reflect"
	"strings"
	"testing"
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
