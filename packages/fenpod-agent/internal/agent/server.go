package agent

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/agent/ui"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/bootdiag"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/deploymeta"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/logging"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/tasks"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/version"
)

type Server struct {
	cfg                    Config
	token                  string
	jobs                   *jobs.Manager
	executor               *tasks.Executor
	log                    *logging.Logger
	progress               progress.Config
	startedAt              time.Time
	reporter               *setup.Reporter
	obs                    *observability.Tracker
	deployPollOnce         sync.Once
	mu                     sync.Mutex
	lastDeployPollErr      string
	deployPollFailSince    time.Time
	deployPollEverSeen     bool
	deployPollLastTerminal bool
}

func NewServer(cfg Config, token string) (*Server, error) {
	logPath := filepath.Join(cfg.Workdir, "logs", "agent.log")
	lg, err := logging.New(logPath, cfg.LogLevel)
	if err != nil {
		return nil, err
	}
	tracker := observability.NewTracker(80)
	observability.SetDefault(tracker)
	jobMgr := jobs.NewManager(cfg.Workdir)
	prog := progress.Config{
		Workdir:          cfg.Workdir,
		ArtifactHTTPBase: cfg.ArtifactHTTPBase,
		ProgressURL:      cfg.ProgressURL,
	}
	_ = deploymeta.EnsurePresent(cfg.Workdir, resolveAgentBinaryPath())
	_ = deploymeta.TouchProcessStart(cfg.Workdir, time.Now().UTC())
	if cleared, err := setup.ReconcileRebootMarkerAfterBoot(cfg.Workdir, bootdiag.OSBootTime()); err != nil {
		lg.Warn("reboot marker reconcile", "err", err.Error())
	} else if cleared {
		lg.Info("reboot marker cleared after guest reboot")
	}
	lg.Info("agent started",
		"version", version.Version,
		"git", version.GitCommit,
		"listen", cfg.Listen,
		"workdir", cfg.Workdir,
		"profile", cfg.Profile,
	)
	return &Server{
		cfg:   cfg,
		token: token,
		jobs:  jobMgr,
		executor: tasks.NewExecutor(tasks.ExecutorConfig{
			Jobs:             jobMgr,
			Allowed:          cfg.AllowedTasks,
			Progress:         prog,
			Workdir:          cfg.Workdir,
			ArtifactHTTPBase: cfg.ArtifactHTTPBase,
		}),
		log:       lg,
		progress:  prog,
		startedAt: time.Now().UTC(),
		obs:       tracker,
	}, nil
}

func (s *Server) StartSetupReporter(interval time.Duration) {
	if s.reporter != nil {
		return
	}
	if raw := strings.TrimSpace(os.Getenv("FENPOD_AGENT_SETUP_REPORTER_INTERVAL")); raw != "" {
		if sec, err := strconv.ParseFloat(raw, 64); err == nil && sec > 0 {
			interval = time.Duration(sec * float64(time.Second))
		}
	}
	rep := setup.NewReporter(
		setup.Options{Workdir: s.cfg.Workdir, Profile: s.cfg.Profile, ServiceName: s.cfg.ServiceName},
		s.cfg.ArtifactHTTPBase,
		s.cfg.ProgressURL,
		"",
		interval,
	)
	rep.Start()
	s.reporter = rep
}

func (s *Server) Close() error {
	if s.reporter != nil {
		s.reporter.Stop()
	}
	if s.log != nil {
		s.log.Info("agent stopping")
		return s.log.Close()
	}
	return nil
}

func (s *Server) Jobs() *jobs.Manager {
	return s.jobs
}

func (s *Server) Handler() http.Handler {
	tr := s.obs
	if tr == nil {
		tr = observability.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", s.handleHealth)
	mux.HandleFunc("/local/status", s.handleLocalStatus)
	mux.HandleFunc("/local/", s.handleLocalPage)
	mux.Handle("/v1/", observability.HTTPMiddleware(tr, AuthMiddleware(s.token, http.HandlerFunc(s.handleV1))))
	mux.Handle("/ui/static/", http.StripPrefix("/ui", ui.StaticHandler()))
	mux.Handle("/ui/login", http.StripPrefix("/ui", LoginHandler(s.token)))
	mux.Handle("/ui/logout", http.StripPrefix("/ui", LoginHandler(s.token)))
	mux.Handle("/ui/", observability.HTTPMiddleware(tr, UIAuthMiddleware(s.token, ui.Handler(s.uiData()))))
	return mux
}

func (s *Server) uiData() ui.Data {
	return ui.Data{
		Version:      version.Version,
		BuildTime:    version.BuildTime,
		GitCommit:    version.GitCommit,
		Deploy:       loadDeployMeta(s.cfg.Workdir),
		Name:         version.Name,
		Profile:      s.cfg.Profile,
		Listen:       s.cfg.Listen,
		Workdir:      s.cfg.Workdir,
		ProgressURL:  s.cfg.ProgressURL,
		ArtifactBase: s.cfg.ArtifactHTTPBase,
		StartedAt:    s.startedAt,
		Jobs:         s.jobs,
		Progress:     progress.NewReporter(s.progress, nil),
		Obs:          s.obs,
	}
}

func resolveAgentBinaryPath() string {
	if runtime.GOOS == "windows" {
		return filepath.Join(`C:\Program Files\Fenpod Agent`, "fenpod-agent.exe")
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

func loadDeployMeta(workdir string) deploymeta.Info {
	info, err := deploymeta.Load(workdir)
	if err != nil {
		return deploymeta.Info{}
	}
	return info
}
