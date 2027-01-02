//go:build js

package mygo

import (
	"github.com/VaalaCat/mygo/internal/platform"
	"github.com/VaalaCat/mygo/internal/web"
)

func newBackend() platform.Backend { return web.New() }

func systemFileManager() platform.FileManager { return nil }
