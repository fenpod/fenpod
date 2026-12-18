package ui

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/catalog"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/deploymeta"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/jobs"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/logs"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/observability"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/progress"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/setup"
	"github.com/fenpod/fenpod/packages/fenpod-agent/internal/taskhistory"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/*
var staticFS embed.FS

type Data struct {
	Version      string
	BuildTime    string
	GitCommit    string
	Deploy       deploymeta.Info
	Name         string
	Profile      string
	Listen       string
	Workdir      string
	ProgressURL  string
	ArtifactBase string
	StartedAt    time.Time
	Jobs         *jobs.Manager
	Progress     *progress.Reporter
	Obs          *observability.Tracker
}

type page struct {
	Title     string
	ActiveNav string
	Data
	JobRows         []jobRow
	HistoryRows     []historyRow
	Job             *jobs.Job
	Stdout          string
	Stderr          string
	Command         string
	JobPersisted    bool
	HistoryEntry    *taskhistory.Entry
	JobLogHints     []jobLogHint
	Markers         []markerRow
	LogRows         []logViewRow
	LogViewID       string
	LogViewText     string
	LogViewPath     string
	LogViewEmpty    bool
	ProgressRows    []progress.Event
	Uptime          string
	Ready           string
	SetupPhase      string
	HandoffHint     string
	CurrentActivity observability.ActivityState
	RunningJobs     []runningJobRow
	HTTPRows        []httpRow
	CatalogPlans    []catalogPlanRow
}

type jobRow struct {
	ID      string
	Status  string
	Command string
	Started string
	Session string
}

type runningJobRow struct {
	ID, Status, Command, TaskType, Started, Error string
}

type catalogPlanRow struct {
	ID, Name, Path, Role, Outcome string
	Steps                         []catalogStepRow
}

type catalogStepRow struct {
	Index                                          int
	PackageID, Provider, WingetID, Status, Message string
}

type httpRow struct {
	TS, Method, Path, Detail string
	Status, DurationMs       int
}

type jobLogHint struct {
	Label, LogID string
}

type historyRow struct {
	ID       string
	Status   string
	Command  string
	Started  string
	ExitCode int
	Error    string
}

type markerRow struct {
	Path    string
	Exists  bool
	Preview string
}

type logViewRow struct {
	ID     string
	Name   string
	Path   string
	Exists bool
	Bytes  int64
	Size   string
}

// StaticHandler serves embedded CSS/assets (public; used by login and debug UI).
func StaticHandler() http.Handler {
	root, err := fs.Sub(staticFS, "static")
	if err != nil {
		return http.NotFoundHandler()
	}
	return http.StripPrefix("/static/", http.FileServer(http.FS(root)))
}

func Handler(data Data) http.Handler {
	tmpl := template.Must(template.New("ui").Funcs(templateFuncs()).ParseFS(templateFS, "templates/*.html"))
	mux := http.NewServeMux()
	mux.Handle("/static/", StaticHandler())
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		st := setup.Inspect(setup.Options{Workdir: data.Workdir, Profile: data.Profile})
		ready := "false"
		if st.Ready {
			ready = "true"
		}
		tr := data.Obs
		if tr == nil {
			tr = observability.Default()
		}
		render(w, tmpl, "dashboard", page{
			Title:           "Dashboard",
			Data:            data,
			Uptime:          time.Since(data.StartedAt).Round(time.Second).String(),
			Ready:           ready,
			SetupPhase:      st.SetupPhase,
			HandoffHint:     st.InstallHandoffHint,
			CurrentActivity: tr.Current(),
		})
	})
	mux.HandleFunc("/jobs", func(w http.ResponseWriter, r *http.Request) {
		rows := sessionJobRows(data.Jobs.List())
		history := historyJobRows(data.Workdir)
		render(w, tmpl, "jobs", page{Title: "Jobs", Data: data, JobRows: rows, HistoryRows: history})
	})
	mux.HandleFunc("/jobs/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/jobs/")
		if id == "" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		if job, ok := data.Jobs.Get(id); ok {
			stdout, _ := data.Jobs.Stdout(id)
			stderr, _ := data.Jobs.Stderr(id)
			render(w, tmpl, "job_detail", page{
				Title: "Job " + id, ActiveNav: "jobs", Data: data, Job: job,
				Stdout: stdout, Stderr: stderr, Command: strings.Join(job.Command, " "),
			})
			return
		}
		if entry, ok := taskhistory.Lookup(data.Workdir, id); ok {
			persistedOnly := entry.Stdout == "" && entry.Stderr == ""
			render(w, tmpl, "job_detail", page{
				Title: "Job " + id, ActiveNav: "jobs", Data: data, JobPersisted: persistedOnly,
				HistoryEntry: &entry, Command: taskhistory.EntryCommand(entry),
				Stdout: entry.Stdout, Stderr: entry.Stderr,
				JobLogHints: jobLogHints(entry.TaskType),
			})
			return
		}
		http.Error(w, "not found", http.StatusNotFound)
	})
	mux.HandleFunc("/logs", func(w http.ResponseWriter, r *http.Request) {
		rows := make([]logViewRow, 0)
		for _, e := range logs.ListViews(data.Workdir) {
			rows = append(rows, logViewRow{
				ID: e.ID, Name: e.Name, Path: e.Path, Exists: e.Exists, Bytes: e.Bytes,
				Size: formatBytes(e.Bytes, e.Exists),
			})
		}
		render(w, tmpl, "logs", page{Title: "Logs", Data: data, LogRows: rows})
	})
	mux.HandleFunc("/logs/view", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		text := ""
		path := ""
		empty := false
		if id != "" {
			if resolved, err := logs.Resolve(data.Workdir, id); err == nil {
				path = resolved
				text, _ = logs.Tail(resolved, 128*1024)
				if strings.TrimSpace(text) == "" {
					if st, err := os.Stat(resolved); err != nil || st.Size() == 0 {
						empty = true
					}
				}
			}
		}
		render(w, tmpl, "log_view", page{Title: "Log " + id, ActiveNav: "logs", Data: data, LogViewID: id, LogViewText: text, LogViewPath: path, LogViewEmpty: empty})
	})
	mux.HandleFunc("/progress", func(w http.ResponseWriter, r *http.Request) {
		rows, _ := progress.ReadRecentFromWorkdir(data.Workdir, 100)
		tr := data.Obs
		if tr == nil {
			tr = observability.Default()
		}
		render(w, tmpl, "progress", page{
			Title: "Progress", Data: data, ProgressRows: rows,
			CurrentActivity: tr.Current(),
		})
	})

	mux.HandleFunc("/catalog", func(w http.ResponseWriter, r *http.Request) {
		render(w, tmpl, "catalog", buildCatalogPage(data))
	})
	mux.HandleFunc("/activity", func(w http.ResponseWriter, r *http.Request) {
		render(w, tmpl, "activity", buildActivityPage(data))
	})
	mux.HandleFunc("/provision", func(w http.ResponseWriter, r *http.Request) {
		paths := []string{
			filepath.Join(data.Workdir, "ready.json"),
			filepath.Join(data.Workdir, "agent-deploy.json"),
			filepath.Join(data.Workdir, "logs", "bootstrap.log"),
			`C:\Provisioning\fenpod\setupcomplete.log`,
			`C:\Provisioning\fenpod\setupcomplete.ok`,
		}
		markers := make([]markerRow, 0, len(paths))
		for _, p := range paths {
			row := markerRow{Path: p}
			b, err := os.ReadFile(p)
			if err == nil {
				row.Exists = true
				preview := string(b)
				if len(preview) > 500 {
					preview = preview[:500] + "..."
				}
				row.Preview = preview
			}
			markers = append(markers, row)
		}
		render(w, tmpl, "provision", page{Title: "Provision markers", Data: data, Markers: markers})
	})
	return http.StripPrefix("/ui", mux)
}

func sessionJobRows(jobs []*jobs.Job) []jobRow {
	rows := make([]jobRow, 0, len(jobs))
	for _, j := range jobs {
		rows = append(rows, jobRow{
			ID: j.ID, Status: string(j.Status), Command: strings.Join(j.Command, " "),
			Started: j.StartedAt.Format(time.RFC3339), Session: "current",
		})
	}
	return rows
}

func historyJobRows(workdir string) []historyRow {
	entries, err := taskhistory.RecentUnique(workdir, 50)
	if err != nil {
		return nil
	}
	rows := make([]historyRow, 0, len(entries))
	for _, e := range entries {
		started := e.TS
		if e.StartedAt != "" {
			started = e.StartedAt
		}
		rows = append(rows, historyRow{
			ID: e.JobID, Status: string(e.Status), Command: taskhistory.EntryCommand(e),
			Started: started, ExitCode: e.ExitCode, Error: e.Error,
		})
	}
	return rows
}

func formatBytes(n int64, exists bool) string {
	if !exists {
		return "missing"
	}
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
}

func render(w http.ResponseWriter, tmpl *template.Template, name string, p page) {
	if p.ActiveNav == "" {
		p.ActiveNav = name
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, name, p); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"statusBadge":      func(status any) string { return statusBadgeClass(fmt.Sprint(status)) },
		"httpStatusBadge":  httpStatusBadgeClass,
		"catalogStepBadge": catalogStepBadgeClass,
	}
}

func statusBadgeClass(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "running":
		return "badge-running"
	case "queued":
		return "badge-queued"
	case "succeeded", "success", "completed", "ok", "done":
		return "badge-ok"
	case "failed", "error", "cancelled", "canceled":
		return "badge-err"
	default:
		return "badge-neutral"
	}
}

func catalogStepBadgeClass(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "running":
		return "badge-running"
	case "succeeded", "ok":
		return "badge-ok"
	case "failed", "error":
		return "badge-err"
	case "skipped":
		return "badge-neutral"
	default:
		return "badge-neutral"
	}
}

func httpStatusBadgeClass(code int) string {
	switch {
	case code >= 200 && code < 300:
		return "badge-http-2xx"
	case code >= 400 && code < 500:
		return "badge-http-4xx"
	case code >= 500:
		return "badge-http-5xx"
	default:
		return "badge-neutral"
	}
}

func buildCatalogPage(data Data) page {
	snap := catalog.BuildViewSnapshot(data.Workdir)
	plans := make([]catalogPlanRow, 0, len(snap.Plans))
	for _, p := range snap.Plans {
		row := catalogPlanRow{ID: p.ID, Name: p.Name, Path: p.Path, Role: p.Role, Outcome: p.Outcome}
		for _, s := range p.Steps {
			row.Steps = append(row.Steps, catalogStepRow{
				Index: s.Index, PackageID: s.PackageID, Provider: s.Provider,
				WingetID: s.WingetID, Status: s.Status, Message: s.Message,
			})
		}
		plans = append(plans, row)
	}
	return page{Title: "Catalog", Data: data, ActiveNav: "catalog", CatalogPlans: plans}
}

func buildActivityPage(data Data) page {
	tr := data.Obs
	if tr == nil {
		tr = observability.Default()
	}
	cur := tr.Current()
	running := make([]runningJobRow, 0)
	if data.Jobs != nil {
		for _, j := range data.Jobs.List() {
			if j.Status != jobs.StatusRunning && j.Status != jobs.StatusQueued {
				continue
			}
			running = append(running, runningJobRow{
				ID: j.ID, Status: string(j.Status), Command: strings.Join(j.Command, " "),
				TaskType: j.TaskType, Started: j.StartedAt.Format(time.RFC3339), Error: j.Error,
			})
		}
	}
	httpRows := make([]httpRow, 0)
	for _, h := range tr.RecentHTTP(40) {
		status := h.Status
		httpRows = append(httpRows, httpRow{
			TS: h.TS, Method: h.Method, Path: h.Path, Status: status,
			DurationMs: int(h.DurationMs), Detail: h.Detail,
		})
	}
	return page{
		Title: "Live activity", Data: data,
		CurrentActivity: cur, RunningJobs: running, HTTPRows: httpRows,
	}
}

func jobLogHints(taskType string) []jobLogHint {
	switch strings.TrimSpace(taskType) {
	case "fenpod.catalog-plan":
		return []jobLogHint{{"Catalog install log", "catalog-plan"}, {"Catalog status", ""}, {"Progress", ""}}
	case "fenpod.agent-upgrade":
		return []jobLogHint{{"Upgrade log", "upgrade"}}
	default:
		return nil
	}
}
