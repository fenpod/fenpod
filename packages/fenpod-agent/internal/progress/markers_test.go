package progress

import "testing"

func TestParseMarker(t *testing.T) {
	cases := []struct {
		line    string
		percent int
		message string
		ok      bool
	}{
		{`::progress percent=50 message="Installing"`, 50, "Installing", true},
		{`::progress percent=40 message="Copy WebApp publish tree to IIS"`, 40, "Copy WebApp publish tree to IIS", true},
		{`  ::progress message="Only a message" `, -1, "Only a message", true},
		{`::progress percent=100`, 100, "", true},
		{`::progress message=bare percent=7`, 7, "bare", true},
		{`::progress message="unterminated quote`, -1, "unterminated quote", true},
		{`::progress nothing useful`, 0, "", false},
		{"not a marker", 0, "", false},
		{`echo ::progress percent=1`, 0, "", false},
	}
	for _, c := range cases {
		pct, msg, ok := ParseMarker(c.line)
		if ok != c.ok || (ok && (pct != c.percent || msg != c.message)) {
			t.Errorf("ParseMarker(%q) = %d, %q, %v; want %d, %q, %v", c.line, pct, msg, ok, c.percent, c.message, c.ok)
		}
	}
}
