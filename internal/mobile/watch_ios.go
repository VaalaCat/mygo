//go:build ios

package mobile

import (
	"github.com/VaalaCat/mygo/internal/kqueue"
	"github.com/VaalaCat/mygo/internal/platform"
)

func (*Backend) NewFileWatch(notify func(platform.FileWatchNotice)) (platform.FileWatch, error) {
	return kqueue.New(notify)
}
