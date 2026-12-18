//go:build fenpod_pro

package main

import (
	_ "github.com/fenpod/fenpod/packages/fenpod/pro/register"

	"github.com/fenpod/fenpod/packages/fenpod-core/license"
	"github.com/fenpod/fenpod/packages/fenpod/internal/ext"
)

func init() {
	// Extra Pro CLI verbs that still live in this package until fully peeled.
	// Gate on the same license check as pro/register (Evaluate is cached).
	if !license.Enabled() {
		return
	}
	ext.RegisterHostCLI("vm-input", cmdVMInput)
}
