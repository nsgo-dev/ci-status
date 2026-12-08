package main

import (
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

// viewState is the last observatory snapshot and the load error, if any.
type viewState struct {
	snapshot *Snapshot
	err      string
}

func main() {
	nsgo.Run(func(cx *core.Scope) core.Node {
		return GameRoot(cx, NewHTTPClient(apiBaseURL()))
	}, nsgo.WindowSize(1440, 900))
}
