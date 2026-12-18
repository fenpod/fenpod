package setup

import (
	"log"
	"sync"
	"time"
)

// Reporter periodically publishes setup phase + handoff-safe events to the host.
type Reporter struct {
	opts        Options
	artifact    string
	progress    string
	vmHint      string
	interval    time.Duration
	lastPhase   string
	lastHandoff bool
	seq         int
	stop        chan struct{}
	wg          sync.WaitGroup
}

func NewReporter(opts Options, artifactBase, progressURL, vmHint string, interval time.Duration) *Reporter {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	return &Reporter{
		opts:     opts,
		artifact: artifactBase,
		progress: progressURL,
		vmHint:   vmHint,
		interval: interval,
		stop:     make(chan struct{}),
	}
}

func (r *Reporter) Start() {
	r.wg.Add(1)
	go r.loop()
}

func (r *Reporter) Stop() {
	close(r.stop)
	r.wg.Wait()
}

func (r *Reporter) loop() {
	defer r.wg.Done()
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	r.tick()
	for {
		select {
		case <-r.stop:
			return
		case <-ticker.C:
			r.tick()
		}
	}
}

func (r *Reporter) tick() {
	st := Inspect(r.opts)
	if st.SetupPhase != r.lastPhase {
		r.seq++
		msg := st.SetupPhase + ": " + st.InstallHandoffHint
		if err := PostPhaseProgress(r.progress, msg, "running", r.seq); err != nil {
			log.Printf("setup reporter: progress: %v", err)
		}
		r.lastPhase = st.SetupPhase
	}
	if st.HandoffSafe && !r.lastHandoff {
		if err := PostHandoffEvent(r.artifact, "handoff-safe", st, r.vmHint); err != nil {
			log.Printf("setup reporter: handoff-safe: %v", err)
		} else {
			r.lastHandoff = true
			r.seq++
			_ = PostPhaseProgress(r.progress, "install handoff safe (guest signal)", "ok", r.seq)
		}
	}
}

// RunWatchSetup blocks until ctx done, publishing setup visibility (CLI subcommand).
func RunWatchSetup(opts Options, artifactBase, progressURL, vmHint string, interval time.Duration, stop <-chan struct{}) {
	rep := NewReporter(opts, artifactBase, progressURL, vmHint, interval)
	rep.Start()
	<-stop
	rep.Stop()
}
