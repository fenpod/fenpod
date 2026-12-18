//go:build !windows

package dotnetbuild

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeDotnet writes a script standing in for dotnet: it records its arguments and, unless
// told to fail, creates App.exe in the --output directory.
func fakeDotnet(t *testing.T, fail bool) (exe, argsFile string) {
	t.Helper()
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args.txt")
	exe = filepath.Join(dir, "dotnet")
	body := "#!/bin/sh\necho \"$@\" >> " + argsFile + "\n"
	if fail {
		body += "echo 'error CS1002: ; expected'\nexit 1\n"
	} else {
		body += "out=\nwhile [ $# -gt 0 ]; do [ \"$1\" = --output ] && out=\"$2\"; shift; done\nmkdir -p \"$out\" && : > \"$out/App.exe\"\n"
	}
	if err := os.WriteFile(exe, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe, argsFile
}

func request(t *testing.T, dotnet string) Request {
	t.Helper()
	root := t.TempDir()
	project := filepath.Join(root, "src", "App.csproj")
	if err := os.MkdirAll(filepath.Dir(project), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(project, []byte("<Project/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "repo.sha256")
	if err := os.WriteFile(source, []byte("aaaa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return Request{
		Project: project, OutputDir: filepath.Join(root, "publish"), Runtime: "win-x64",
		ExtraArgs: []string{"-warnAsMessage:CS1591"}, SourceStampPath: source,
		StampPath: filepath.Join(root, "build.stamp"), ExpectFile: "App.exe",
		LogPath: filepath.Join(root, "logs", "publish.log"), DotnetExe: dotnet,
	}
}

func TestPublishBuildsThenSkipsUnchangedSource(t *testing.T) {
	dotnet, argsFile := fakeDotnet(t, false)
	req := request(t, dotnet)

	res, err := Publish(context.Background(), req)
	if err != nil || res.Status != "built" {
		t.Fatalf("first publish: %+v err=%v", res, err)
	}
	args, _ := os.ReadFile(argsFile)
	for _, want := range []string{"publish " + req.Project, "--runtime win-x64", "--configuration Release", "-warnAsMessage:CS1591"} {
		if !strings.Contains(string(args), want) {
			t.Fatalf("dotnet args %q missing %q", args, want)
		}
	}

	if res, err = Publish(context.Background(), req); err != nil || res.Status != "up-to-date" {
		t.Fatalf("unchanged source: %+v err=%v", res, err)
	}
	// A new source stamp (repo re-synced) triggers a rebuild.
	if err := os.WriteFile(req.SourceStampPath, []byte("bbbb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res, err = Publish(context.Background(), req); err != nil || res.Status != "built" {
		t.Fatalf("changed source: %+v err=%v", res, err)
	}
}

func TestPublishFailureReportsCompilerOutput(t *testing.T) {
	dotnet, _ := fakeDotnet(t, true)
	req := request(t, dotnet)
	_, err := Publish(context.Background(), req)
	if err == nil || !strings.Contains(err.Error(), "CS1002") {
		t.Fatalf("expected compiler output in error, got %v", err)
	}
	if _, statErr := os.Stat(req.StampPath); !os.IsNotExist(statErr) {
		t.Fatal("a failed build must not write the build stamp")
	}
	if log, _ := os.ReadFile(req.LogPath); !strings.Contains(string(log), "CS1002") {
		t.Fatalf("log not written: %q", log)
	}
}

func TestPublishRejectsNonSwitchArgs(t *testing.T) {
	dotnet, _ := fakeDotnet(t, false)
	req := request(t, dotnet)
	req.ExtraArgs = []string{"other.csproj"}
	if _, err := Publish(context.Background(), req); err == nil || !strings.Contains(err.Error(), "switch") {
		t.Fatalf("expected switch validation error, got %v", err)
	}
}
