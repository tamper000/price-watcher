//go:build linux

package tray

/*
#cgo pkg-config: ayatana-appindicator3-0.1
#include <stdlib.h>
#include "tray.h"
*/
import "C"

import (
	"sync"
	"unsafe"
)

type Handlers struct {
	Open    func()
	Collect func()
	Quit    func()
}

var (
	mu       sync.RWMutex
	handlers Handlers
)

func Init(iconDir string, h Handlers) {
	mu.Lock()
	handlers = h
	mu.Unlock()
	dir := C.CString(iconDir)
	defer C.free(unsafe.Pointer(dir))
	C.tray_init(dir)
}

func SetStatus(text string) {
	value := C.CString(text)
	defer C.free(unsafe.Pointer(value))
	C.tray_set_status(value)
}

func Close() {
	C.tray_destroy()
}

//export goTrayOpen
func goTrayOpen() {
	mu.RLock()
	handler := handlers.Open
	mu.RUnlock()
	if handler != nil {
		handler()
	}
}

//export goTrayCollect
func goTrayCollect() {
	mu.RLock()
	handler := handlers.Collect
	mu.RUnlock()
	if handler != nil {
		handler()
	}
}

//export goTrayQuit
func goTrayQuit() {
	mu.RLock()
	handler := handlers.Quit
	mu.RUnlock()
	if handler != nil {
		handler()
	}
}
