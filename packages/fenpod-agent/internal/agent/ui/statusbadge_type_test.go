package ui

import (
	"bytes"
	"html/template"
	"testing"

	coreprogress "github.com/fenpod/fenpod/packages/fenpod-core/progress"
)

// The progress page passes a progress.Status (a named string type) to statusBadge;
// a func(string) made the template fail with "wrong type for value".
func TestStatusBadgeAcceptsNamedStatus(t *testing.T) {
	tpl := template.Must(template.New("t").Funcs(templateFuncs()).Parse(`{{statusBadge .}}`))
	var b bytes.Buffer
	if err := tpl.Execute(&b, coreprogress.StatusRunning); err != nil {
		t.Fatal(err)
	}
	if b.String() != "badge-running" {
		t.Fatalf("got %q", b.String())
	}
}
