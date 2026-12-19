package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBootstrapAlreadyDone(t *testing.T) {
	dir := t.TempDir()
	media := filepath.Join(dir, "media")
	work := filepath.Join(dir, "work")
	exe := writeFile(t, filepath.Join(media, "fenpod-agent.exe"), "agent 0.1.3")
	cfg := writeFile(t, filepath.Join(media, "config.json"), `{"listen":"0.0.0.0:8080"}`)
	tok := writeFile(t, filepath.Join(media, "token.txt"), "secret")
	installed := writeFile(t, filepath.Join(dir, "Program Files", "fenpod-agent.exe"), "agent 0.1.3")

	stamp, err := bootstrapStampOf(exe, cfg, tok)
	if err != nil {
		t.Fatal(err)
	}
	if stamp.Exe == "" || stamp.Config == "" || stamp.Token == "" || stamp.Exe == stamp.Config {
		t.Fatalf("stamp: %+v", stamp)
	}

	// Nothing installed yet.
	if bootstrapAlreadyDone(work, installed, stamp) {
		t.Fatal("no earlier bootstrap: must run")
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := saveBootstrapStamp(work, stamp); err != nil {
		t.Fatal(err)
	}
	// A bootstrap that wrote its stamp but did not finish.
	if bootstrapAlreadyDone(work, installed, stamp) {
		t.Fatal("earlier bootstrap did not finish (no ready.json): must run")
	}
	writeFile(t, filepath.Join(work, "ready.json"), `{"ready":true}`)
	if !bootstrapAlreadyDone(work, installed, stamp) {
		t.Fatal("same program, configuration and token: nothing to do")
	}

	// Each input that changes makes the bootstrap run again.
	for name, change := range map[string]func(){
		"config": func() { writeFile(t, cfg, `{"listen":"0.0.0.0:9090"}`) },
		"token":  func() { writeFile(t, tok, "another secret") },
		"exe":    func() { writeFile(t, exe, "agent 0.1.4") },
	} {
		change()
		changed, err := bootstrapStampOf(exe, cfg, tok)
		if err != nil {
			t.Fatal(err)
		}
		if bootstrapAlreadyDone(work, installed, changed) {
			t.Errorf("%s changed: must run", name)
		}
	}

	// The installed agent was upgraded since: the stamp no longer describes it.
	writeFile(t, installed, "agent 0.2.0")
	if bootstrapAlreadyDone(work, installed, stamp) {
		t.Error("installed agent differs from the stamp: must run")
	}
	// A damaged stamp is no stamp.
	writeFile(t, installed, "agent 0.1.3")
	writeFile(t, filepath.Join(work, bootstrapStampFile), "{not json")
	if bootstrapAlreadyDone(work, installed, stamp) {
		t.Error("unreadable stamp: must run")
	}
}

func TestBootstrapStampOfSkipsFilesNotGiven(t *testing.T) {
	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "fenpod-agent.exe"), "agent")
	stamp, err := bootstrapStampOf(exe, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if stamp.Exe == "" || stamp.Config != "" || stamp.Token != "" {
		t.Fatalf("stamp: %+v", stamp)
	}
	if _, err := bootstrapStampOf(filepath.Join(dir, "missing.exe"), "", ""); err == nil {
		t.Fatal("a missing program is an error")
	}
	// Without a program nothing can be told.
	if bootstrapAlreadyDone(dir, exe, bootstrapStamp{}) {
		t.Fatal("empty stamp: must run")
	}
}
