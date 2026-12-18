package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/agent"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/paths"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/platform"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/powerpolicy"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/tray"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/version"
	"github.com/fenpod/fenpod/packages/fenpod-core/edition"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version":
		cmdVersion()
	case "serve":
		cmdServe(os.Args[2:])
	case "bootstrap":
		cmdBootstrap(os.Args[2:])
	case "setupcomplete":
		cmdSetupComplete(os.Args[2:])
	case "upgrade":
		cmdUpgrade(os.Args[2:])
	case "stage":
		cmdStage(os.Args[2:])
	case "install-service":
		cmdInstallService(os.Args[2:])
	case "uninstall-service":
		cmdUninstallService(os.Args[2:])
	case "watch-setup":
		cmdWatchSetup(os.Args[2:])
	case "run-service":
		cmdRunService(os.Args[2:])
	case "tray":
		cmdTray(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `fenpod-agent %s

Usage:
  fenpod-agent version
  fenpod-agent serve [--config PATH]
  fenpod-agent bootstrap [--config PATH]
  fenpod-agent setupcomplete [--provisioning-root DIR]
  fenpod-agent upgrade [--source PATH] [--config PATH] [--service-name NAME] [--token PATH] [--provisioning-root DIR] [--install-service] [--service-name NAME]
  fenpod-agent stage --from DIR --to DIR
  fenpod-agent install-service [--service-name NAME] [--config PATH]
  fenpod-agent uninstall-service [--service-name NAME]
  fenpod-agent watch-setup [--config PATH] [--interval SEC]
  fenpod-agent run-service [--config PATH]
  fenpod-agent tray [--port N]        (per-user status icon; started by the service)

`, version.Version)
}

func cmdVersion() {
	fmt.Printf("%s %s\n", version.Name, version.Version)
}

func cmdServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	configPath := fs.String("config", "", "path to config.json")
	_ = fs.Parse(args)

	cfg, token, err := loadRuntime(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(cfg.Workdir, 0o755); err != nil {
		log.Fatal(err)
	}

	srv, err := agent.NewServer(cfg, token)
	if err != nil {
		log.Fatal(err)
	}
	defer srv.Close()
	srv.StartSetupReporter(15 * time.Second)
	srv.StartDeployProgressPoller()
	log.Printf("listening on %s", cfg.Listen)
	if err := http.ListenAndServe(cfg.Listen, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}

func cmdUpgrade(args []string) {
	fs := flag.NewFlagSet("upgrade", flag.ExitOnError)
	source := fs.String("source", "", "replacement binary path (default: this executable)")
	configPath := fs.String("config", "", "path to config.json")
	serviceName := fs.String("service-name", paths.DefaultServiceName, "Windows service name")
	_ = fs.Parse(args)
	if err := platform.Upgrade(platform.UpgradeOptions{
		SourcePath:  *source,
		ConfigPath:  *configPath,
		ServiceName: *serviceName,
	}); err != nil {
		log.Fatal(err)
	}
	fmt.Println("upgrade ok")
}

func cmdBootstrap(args []string) {
	fs := flag.NewFlagSet("bootstrap", flag.ExitOnError)
	configPath := fs.String("config", "", "path to config.json")
	tokenPath := fs.String("token", "", "path to token.txt")
	provisioningRoot := fs.String("provisioning-root", "", "provisioning ISO mount root (runs native SetupComplete)")
	installService := fs.Bool("install-service", false, "install Windows service")
	serviceName := fs.String("service-name", paths.DefaultServiceName, "Windows service name")
	_ = fs.Parse(args)

	if err := platform.Bootstrap(platform.BootstrapOptions{
		ConfigPath:       *configPath,
		TokenPath:        *tokenPath,
		ProvisioningRoot: *provisioningRoot,
		InstallService:   *installService,
		ServiceName:      *serviceName,
	}); err != nil {
		log.Fatal(err)
	}
	fmt.Println("bootstrap ok")
}

func cmdSetupComplete(args []string) {
	fs := flag.NewFlagSet("setupcomplete", flag.ExitOnError)
	provisioningRoot := fs.String("provisioning-root", `C:\Provisioning\fenpod`, "provisioning ISO payload root")
	_ = fs.Parse(args)
	if err := setup.RunSetupComplete(setup.SetupCompleteOptions{
		ProvisioningRoot: *provisioningRoot,
	}); err != nil {
		log.Fatal(err)
	}
	fmt.Println("setupcomplete ok")
}

func cmdStage(args []string) {
	fs := flag.NewFlagSet("stage", flag.ExitOnError)
	from := fs.String("from", "", "source directory")
	to := fs.String("to", "", "destination directory")
	_ = fs.Parse(args)
	if *from == "" || *to == "" {
		log.Fatal("stage requires --from and --to")
	}
	if err := platform.Stage(*from, *to); err != nil {
		log.Fatal(err)
	}
	fmt.Println("stage ok")
}

func cmdInstallService(args []string) {
	fs := flag.NewFlagSet("install-service", flag.ExitOnError)
	serviceName := fs.String("service-name", paths.DefaultServiceName, "Windows service name")
	configPath := fs.String("config", "", "path to config.json")
	_ = fs.Parse(args)
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	cfgPath := *configPath
	if cfgPath == "" {
		cfgPath = platform.ServiceConfigPath()
	}
	if err := platform.InstallService(*serviceName, exe, cfgPath); err != nil {
		log.Fatal(err)
	}
	fmt.Println("install-service ok")
}

func cmdUninstallService(args []string) {
	fs := flag.NewFlagSet("uninstall-service", flag.ExitOnError)
	serviceName := fs.String("service-name", paths.DefaultServiceName, "Windows service name")
	_ = fs.Parse(args)
	if err := platform.UninstallService(*serviceName); err != nil {
		log.Fatal(err)
	}
	fmt.Println("uninstall-service ok")
}

func cmdWatchSetup(args []string) {
	fs := flag.NewFlagSet("watch-setup", flag.ExitOnError)
	configPath := fs.String("config", "", "path to config.json")
	interval := fs.Duration("interval", 15*time.Second, "poll interval")
	_ = fs.Parse(args)

	cfg, _, err := loadRuntime(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	stop := make(chan struct{})
	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		close(stop)
	}()
	opts := setup.Options{Workdir: cfg.Workdir, Profile: cfg.Profile, ServiceName: cfg.ServiceName}
	setup.RunWatchSetup(opts, cfg.ArtifactHTTPBase, cfg.ProgressURL, "", *interval, stop)
	fmt.Println("watch-setup stopped")
}

func cmdRunService(args []string) {
	fs := flag.NewFlagSet("run-service", flag.ExitOnError)
	configPath := fs.String("config", "", "path to config.json")
	serviceName := fs.String("service-name", paths.DefaultServiceName, "Windows service name")
	_ = fs.Parse(args)

	serve := func() error {
		cfg, token, err := loadRuntime(*configPath)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(cfg.Workdir, 0o755); err != nil {
			return err
		}
		srv, err := agent.NewServer(cfg, token)
		if err != nil {
			return err
		}
		defer srv.Close()
		srv.StartSetupReporter(15 * time.Second)
		srv.StartDeployProgressPoller()
		go keepTrayRunning(listenPort(cfg.Listen))
		go keepGuestAwake(cfg.AllowSleep)
		// Start sampling now, so "idle for N seconds" covers the time since boot and
		// not only the time since the host first asked.
		setup.InspectQuiescence()
		log.Printf("listening on %s", cfg.Listen)
		return http.ListenAndServe(cfg.Listen, srv.Handler())
	}

	if err := platform.RunService(*serviceName, serve); err != nil {
		log.Fatal(err)
	}
}

func loadRuntime(configPath string) (agent.Config, string, error) {
	cfg := agent.DefaultConfig()
	if configPath != "" {
		loaded, err := agent.LoadConfig(configPath)
		if err != nil {
			return cfg, "", err
		}
		cfg = loaded
	}
	token, err := agent.LoadToken(cfg.TokenFile)
	if err != nil {
		return cfg, "", err
	}
	return cfg, token, nil
}

// keepGuestAwake stops a Fenpod VM from blanking its display or going to sleep while
// nobody touches it. allowSleep (config "allowSleep": true) turns this off.
func keepGuestAwake(allowSleep bool) {
	if allowSleep {
		log.Printf("power policy: left unchanged (allowSleep)")
		return
	}
	res := powerpolicy.KeepAwake(context.Background())
	switch {
	case !res.Applied:
		log.Printf("power policy: left unchanged: %s", res.Reason)
	case len(res.Errors) > 0:
		log.Printf("power policy: keep-awake applied with errors: %s", strings.Join(res.Errors, "; "))
	default:
		log.Printf("power policy: display, sleep and hibernation timeouts turned off (keep-awake)")
	}
}

// listenPort extracts the port of a listen address such as "0.0.0.0:8080".
func listenPort(listen string) string {
	if _, port, err := net.SplitHostPort(strings.TrimSpace(listen)); err == nil && port != "" {
		return port
	}
	return "8080"
}

// keepTrayRunning starts the tray in the logged-on user's session and restarts it after a
// logoff/logon or an agent upgrade. FENPOD_AGENT_TRAY=0 disables it.
func keepTrayRunning(port string) {
	// Tray polish is a Pro-binary default; Community opts in with FENPOD_AGENT_TRAY=1.
	// Use ProBinary (linked overlay), not IsPro (license-enabled): guests rarely have a
	// host license.json / FENPOD_PRO_DEV, and tray should still show on Pro builds.
	v := strings.ToLower(strings.TrimSpace(os.Getenv("FENPOD_AGENT_TRAY")))
	switch {
	case v == "0" || v == "false" || v == "off":
		return
	case v == "1" || v == "true" || v == "on":
		// explicit on
	case edition.ProBinary():
		// Pro-capable agent: tray on even when license falls back to Community
	default:
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	lastErr := ""
	for {
		if started, err := tray.EnsureRunningInActiveSession(exe, port); err != nil {
			if err.Error() != lastErr {
				log.Printf("tray: %v", err)
				lastErr = err.Error()
			}
		} else if started {
			log.Printf("tray: started in the console session")
			lastErr = ""
		}
		time.Sleep(15 * time.Second)
	}
}

func cmdTray(args []string) {
	fs := flag.NewFlagSet("tray", flag.ExitOnError)
	port := fs.String("port", "", "agent HTTP port on this machine (default: from config, else 8080)")
	configPath := fs.String("config", "", "path to config.json")
	watch := fs.String("watch", "", "agent binary to watch; the tray exits when it changes (upgrade)")
	_ = fs.Parse(args)
	p := strings.TrimSpace(*port)
	if p == "" {
		p = "8080"
		// The service passes --port; a manual start falls back to the config when readable.
		if *configPath != "" {
			if cfg, err := agent.LoadConfig(*configPath); err == nil {
				p = listenPort(cfg.Listen)
			}
		}
	}
	base := "http://127.0.0.1:" + p
	if err := tray.Run(tray.Options{
		StatusURL: base + "/local/status",
		UIURL:     base + "/local/",
		LogsDir:   paths.LegacyFenpodRoot + `\logs`,
		WatchPath: strings.TrimSpace(*watch),
	}); err != nil {
		log.Fatal(err)
	}
}
