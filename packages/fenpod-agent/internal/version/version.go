package version

const Name = "fenpod-agent"

// Version is the agent release version (bump with user-visible changes).
// 0.1.1: advertises fenpod-core/protocol registry on /v1/info and /v1/health.
// 0.1.3: POST /v1/shutdown (clean power-off), activity signals on /v1/info.
const Version = "0.1.3"

// BuildTime and GitCommit are injected at link time via -ldflags (see scripts/build.sh).
var (
	BuildTime = "unknown"
	GitCommit = "unknown"
)

// BuildSummary returns a single-line build identity for logs and UI.
func BuildSummary() string {
	if BuildTime == "unknown" && GitCommit == "unknown" {
		return Version
	}
	return Version + " (" + GitCommit + " @ " + BuildTime + ")"
}
