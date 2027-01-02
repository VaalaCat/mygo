//go:build darwin

package ui

import (
	"errors"

	"github.com/VaalaCat/mygo/internal/gpu/metal"
	"github.com/VaalaCat/mygo/internal/platform"
)

func newGPURenderer(n platform.SurfaceNative) (gpuRenderer, error) {
	if n.Layer == 0 {
		return nil, errors.New("the surface has no layer")
	}
	return metal.New(n.Layer)
}
