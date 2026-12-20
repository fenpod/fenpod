package catalog

const (
	// NetworkWaitSec is how long the guest waits, over a whole plan, for an internet
	// connection that went away. The host adds it to its own time limit.
	NetworkWaitSec = 1800
	// NetworkFailureText is part of every error for an install that failed because
	// the download servers could not be reached. The host recognises it.
	NetworkFailureText = "could not reach the download servers"
)
