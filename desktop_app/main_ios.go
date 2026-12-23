//go:build ios && cgo

package main

/*
#cgo CFLAGS: -fobjc-arc -fblocks
#cgo LDFLAGS: -framework CoreGraphics -framework Foundation -framework UIKit -framework WebKit
#include <stdlib.h>

void DLRunApplication(void);
char *DLCopyApplicationSupportPath(void);
void DLSetHome(const char *home, const char *script);
void DLShowStartupResult(const char *target);
*/
import "C"

import (
	"fmt"
	"log"
	"net"
	"os"
	"runtime"
	"runtime/debug"
	"unsafe"

	"github.com/guohuiyuan/go-novel-dl/internal/appshell"
	"github.com/guohuiyuan/go-novel-dl/internal/web"
)

func init() {
	runtime.LockOSThread()
}

func main() {
	home := C.CString(appshell.AppURL(appshell.DefaultPort))
	script := C.CString(bridgeScript)
	C.DLSetHome(home, script)
	C.free(unsafe.Pointer(home))
	C.free(unsafe.Pointer(script))
	C.DLRunApplication()
}

//export DLStartServer
func DLStartServer() {
	go func() {
		home := appshell.AppURL(appshell.DefaultPort)
		defer func() {
			if value := recover(); value != nil {
				log.Printf("NovelDL startup panic: %v\n%s", value, debug.Stack())
				showStartupResult(appshell.StartupErrorDataURL(fmt.Sprint(value), home))
			}
		}()
		if err := startIOSServer(home); err != nil {
			log.Printf("NovelDL startup: %v", err)
			showStartupResult(appshell.StartupErrorDataURL(err.Error(), home))
		}
	}()
}

func showStartupResult(target string) {
	result := C.CString(target)
	C.DLShowStartupResult(result)
	C.free(unsafe.Pointer(result))
}

func startIOSServer(home string) error {
	path := C.DLCopyApplicationSupportPath()
	if path == nil {
		return fmt.Errorf("iOS did not provide an Application Support directory")
	}
	dataDir := C.GoString(path)
	C.free(unsafe.Pointer(path))
	if err := prepareDataDir(dataDir); err != nil {
		return fmt.Errorf("prepare application data: %w", err)
	}
	configureLogging(dataDir)
	if err := os.Chdir(dataDir); err != nil {
		return fmt.Errorf("change to application data directory: %w", err)
	}
	// The catalog already defaults to data/site_catalog.db relative to dataDir.
	address := net.JoinHostPort("127.0.0.1", appshell.DefaultPort)
	return web.StartEmbeddedAt(address, func() {
		showStartupResult(home)
	})
}
