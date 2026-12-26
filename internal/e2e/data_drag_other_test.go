//go:build !(darwin && !ios) && !(windows && (amd64 || arm64)) && !js

package e2e

import (
	"github.com/VaalaCat/mygo"
	"github.com/VaalaCat/mygo/transfer"
)

func dropNativeData(*mygo.Window, float64, float64, transfer.Data, transfer.Operation) (transfer.Operation, bool, bool) {
	return transfer.None, false, false
}
