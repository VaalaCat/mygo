//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"github.com/VaalaCat/mygo/internal/inotify"
	"github.com/VaalaCat/mygo/internal/platform"
)

func (*Backend) NewFileWatch(notify func(platform.FileWatchNotice)) (platform.FileWatch, error) {
	return inotify.New(notify)
}
