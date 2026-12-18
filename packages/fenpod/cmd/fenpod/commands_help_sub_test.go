package main

import "testing"

func TestWantsGenericHelpSubcommand(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"project", "--help"}, true},
		{[]string{"project", "up", "--help"}, true},
		{[]string{"project", "up", "-h"}, true},
		{[]string{"project", "up", "x", "--help"}, false},
		{[]string{"project", "--dry-run", "--help"}, false},
		{[]string{"project", "up"}, false},
	}
	for _, c := range cases {
		if got := wantsGenericHelp(c.args); got != c.want {
			t.Errorf("wantsGenericHelp(%v) = %v, want %v", c.args, got, c.want)
		}
	}
	if _, ok := lookupCommandDoc("project-up"); !ok {
		t.Fatal("project-up doc missing")
	}
}
