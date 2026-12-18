package catalog

import "testing"

func TestWingetArgsWithoutScope(t *testing.T) {
	args := []string{"install", "--id", "pkg", "--scope", "machine", "--silent"}
	if !wingetArgsHasScope(args) {
		t.Fatal("expected scope")
	}
	got := wingetArgsWithoutScope(args)
	want := []string{"install", "--id", "pkg", "--silent"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}
