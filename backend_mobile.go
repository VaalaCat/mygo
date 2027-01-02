//go:build ios || android

package mygo

import (
	"github.com/VaalaCat/mygo/internal/mobile"
	"github.com/VaalaCat/mygo/internal/platform"
)

func newBackend() platform.Backend { return mobile.New() }

func systemFileManager() platform.FileManager { return nil }
