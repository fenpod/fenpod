module github.com/fenpod/fenpod/packages/fenpod-agent

go 1.25

require (
	github.com/fenpod/fenpod/packages/fenpod-core v0.0.0
	golang.org/x/sys v0.28.0
)

replace github.com/fenpod/fenpod/packages/fenpod-core => ../fenpod-core
