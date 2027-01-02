package mygo

import "github.com/VaalaCat/mygo/internal/mobile"

func javaVM() uintptr { return mobile.JavaVM() }

func androidContext() uintptr { return mobile.AppContext() }
