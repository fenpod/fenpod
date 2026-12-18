package iissite

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeIIS records commands and answers appcmd "list" from its current state.
type fakeIIS struct {
	pools, sites map[string]bool
	rules        map[string]bool
	calls        []string
}

func newFakeIIS() *fakeIIS {
	return &fakeIIS{pools: map[string]bool{}, sites: map[string]bool{}, rules: map[string]bool{}}
}

func arg(args []string, prefix string) string {
	for _, a := range args {
		if strings.HasPrefix(a, prefix) {
			return strings.TrimPrefix(a, prefix)
		}
	}
	return ""
}

func (f *fakeIIS) Run(name string, args ...string) (int, string, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	switch {
	case name == "appcmd" && args[0] == "list" && args[1] == "apppool":
		if n := arg(args, "/name:"); f.pools[n] {
			return 0, `APPPOOL "` + n + `" (MgdVersion:,state:Started)`, nil
		}
		return 1, "", nil
	case name == "appcmd" && args[0] == "list" && args[1] == "site":
		if n := arg(args, "/name:"); f.sites[n] {
			return 0, `SITE "` + n + `" (id:2,bindings:http/*:1:,state:Started)`, nil
		}
		return 1, "", nil
	case name == "appcmd" && args[0] == "add" && args[1] == "apppool":
		f.pools[arg(args, "/name:")] = true
	case name == "appcmd" && args[0] == "add" && args[1] == "site":
		f.sites[arg(args, "/name:")] = true
	case name == "appcmd" && args[0] == "delete" && args[1] == "site":
		delete(f.sites, args[2])
	case name == "appcmd" && (args[0] == "stop" || args[0] == "start"):
		// Stopping something that does not exist yet fails, as in real IIS.
		if args[0] == "stop" {
			return 1, "ERROR ( message:Cannot find requested object. )", nil
		}
	case name == "netsh" && args[2] == "show":
		if f.rules[arg(args, "name=")] {
			return 0, "Rule Name: x", nil
		}
		return 1, "No rules match the specified criteria.", nil
	case name == "netsh" && args[2] == "add":
		f.rules[arg(args, "name=")] = true
	}
	return 0, "", nil
}

func (f *fakeIIS) count(substr string) int {
	n := 0
	for _, c := range f.calls {
		if strings.Contains(c, substr) {
			n++
		}
	}
	return n
}

var tools = Tools{AppCmd: "appcmd", Icacls: "icacls", Netsh: "netsh", Taskkill: "taskkill"}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func spec(t *testing.T) Spec {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(root, "publish")
	write(t, filepath.Join(src, "App.exe"), "bin")
	write(t, filepath.Join(src, "appsettings.json"), "\ufeff"+`{"Logging":{"Level":"Info"},"Proxy":{"Drug":{"Code":"402","Url":"http://prod:8080/drug"}}}`)
	noManaged, zero := "", 0
	return Spec{
		Name: "Tariffs.Example", PhysicalPath: filepath.Join(root, "Sites", "Tariffs"), Port: 52480,
		AppPool:        AppPool{ManagedRuntime: &noManaged, StartMode: "AlwaysRunning", IdleTimeoutMinutes: &zero, PeriodicRestartMinutes: &zero},
		PreloadEnabled: true, SourceDir: src, ExcludeDirs: []string{"logs"},
		Files:       map[string]string{"web.config": "<configuration/>"},
		JSONSet:     map[string]map[string]any{"appsettings.json": {"Proxy.Drug.Url": "http://localhost:34231/drug"}},
		GrantModify: []string{"logs"}, Firewall: true, StopProcesses: []string{"App.exe"},
	}
}

func TestApplyCreatesSiteAndIsIdempotent(t *testing.T) {
	s, iis := spec(t), newFakeIIS()
	res, err := Apply(s, tools, iis)
	if err != nil {
		t.Fatal(err)
	}
	if res.URL != "http://localhost:52480" || res.FilesCopied != 2 {
		t.Fatalf("result %+v", res)
	}
	if !iis.pools[s.Name] || !iis.sites[s.Name] {
		t.Fatalf("pool/site not created: %v %v", iis.pools, iis.sites)
	}
	poolSet := "set apppool /apppool.name:Tariffs.Example /managedRuntimeVersion: /startMode:AlwaysRunning /processModel.idleTimeout:00:00:00 /recycling.periodicRestart.time:00:00:00"
	if runtime.GOARCH == "arm64" {
		poolSet += " /enableEmulationOnWinArm64:false"
	}
	for _, want := range []string{
		poolSet,
		"add site /name:Tariffs.Example /bindings:http/*:52480: /physicalPath:" + s.PhysicalPath,
		"set app Tariffs.Example/ /applicationPool:Tariffs.Example /preloadEnabled:true",
		`/grant IIS AppPool\Tariffs.Example:(OI)(CI)M`,
		"add rule name=Fenpod Tariffs.Example (52480) dir=in action=allow protocol=TCP localport=52480",
		"taskkill /F /IM App.exe",
		"start site /site.name:Tariffs.Example",
	} {
		if iis.count(want) != 1 {
			t.Errorf("expected exactly one call containing %q\ncalls:\n%s", want, strings.Join(iis.calls, "\n"))
		}
	}

	// Config: the URL is retargeted, everything else (and the BOM-prefixed file) survives.
	raw, _ := os.ReadFile(filepath.Join(s.PhysicalPath, "appsettings.json"))
	for _, want := range []string{`"Url": "http://localhost:34231/drug"`, `"Code": "402"`, `"Level": "Info"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("appsettings.json missing %s:\n%s", want, raw)
		}
	}
	if web, _ := os.ReadFile(filepath.Join(s.PhysicalPath, "web.config")); string(web) != "<configuration/>" {
		t.Errorf("web.config = %q", web)
	}

	// Second run: existing site is replaced, pool and firewall rule are not duplicated,
	// logs survive the mirror, and files dropped from the source are removed.
	write(t, filepath.Join(s.PhysicalPath, "logs", "stdout.log"), "keep")
	write(t, filepath.Join(s.PhysicalPath, "stale.dll"), "old")
	if _, err := Apply(s, tools, iis); err != nil {
		t.Fatal(err)
	}
	if iis.count("add apppool") != 1 || iis.count("firewall add rule") != 1 {
		t.Errorf("pool/rule duplicated:\n%s", strings.Join(iis.calls, "\n"))
	}
	if iis.count("delete site Tariffs.Example") != 1 || iis.count("add site") != 2 {
		t.Errorf("site not recreated:\n%s", strings.Join(iis.calls, "\n"))
	}
	if _, err := os.Stat(filepath.Join(s.PhysicalPath, "logs", "stdout.log")); err != nil {
		t.Error("excluded logs dir must survive a redeploy")
	}
	if _, err := os.Stat(filepath.Join(s.PhysicalPath, "stale.dll")); !os.IsNotExist(err) {
		t.Error("files no longer in the publish tree must be removed")
	}
}

func TestApplyStopsOnFailedCommand(t *testing.T) {
	s := spec(t)
	iis := newFakeIIS()
	failing := runnerFunc(func(name string, args ...string) (int, string, error) {
		if name == "appcmd" && args[0] == "add" && args[1] == "site" {
			return 183, "ERROR ( message:Failed to add duplicate collection element )", nil
		}
		return iis.Run(name, args...)
	})
	_, err := Apply(s, tools, failing)
	if err == nil || !strings.Contains(err.Error(), "duplicate collection element") {
		t.Fatalf("expected appcmd failure to surface, got %v", err)
	}
	if iis.count("start site") != 0 {
		t.Fatal("must not start a site that failed to configure")
	}
}

type runnerFunc func(name string, args ...string) (int, string, error)

func (f runnerFunc) Run(name string, args ...string) (int, string, error) { return f(name, args...) }

func TestValidateRejectsUnsafePaths(t *testing.T) {
	for _, bad := range []string{"../web.config", `C:\Windows\x.json`, "/etc/passwd"} {
		s := Spec{Name: "S", PhysicalPath: "p", Port: 80, Files: map[string]string{bad: "x"}}
		if err := s.Validate(); err == nil {
			t.Errorf("files path %q must be rejected", bad)
		}
	}
	if err := (Spec{Name: "S", PhysicalPath: "p", Port: 0}).Validate(); err == nil {
		t.Error("port 0 must be rejected")
	}
}
