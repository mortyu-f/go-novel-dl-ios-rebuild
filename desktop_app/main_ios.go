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
void DLShowStartupStep(int step);
*/
import "C"

import (
	"context"
	"fmt"
	"log"
	"os"
	"runtime"
	"time"
	"unsafe"

	"github.com/guohuiyuan/go-novel-dl/internal/appshell"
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
		target, err := startIOSServer()
		if err != nil {
			log.Printf("NovelDL startup: %v", err)
			target = appshell.StartupErrorDataURL(err.Error(), target)
		}
		result := C.CString(target)
		C.DLShowStartupResult(result)
		C.free(unsafe.Pointer(result))
	}()
}

func showStartupStep(step C.int) {
	C.DLShowStartupStep(step)
	// Keep each phase visible long enough to identify it if the process exits.
	time.Sleep(1500 * time.Millisecond)
}

func startIOSServer() (string, error) {
	home := appshell.AppURL(appshell.DefaultPort)
	showStartupStep(1)
	path := C.DLCopyApplicationSupportPath()
	if path == nil {
		return home, fmt.Errorf("iOS did not provide an Application Support directory")
	}
	dataDir := C.GoString(path)
	C.free(unsafe.Pointer(path))
	showStartupStep(2)
	if err := prepareDataDir(dataDir); err != nil {
		return home, fmt.Errorf("prepare application data: %w", err)
	}
	configureLogging(dataDir)
	if err := os.Chdir(dataDir); err != nil {
		return home, fmt.Errorf("change to application data directory: %w", err)
	}
	// The catalog already defaults to data/site_catalog.db relative to dataDir.
	showStartupStep(3)

	ctx, cancel := context.WithTimeout(context.Background(), appshell.ReadyTimeout)
	defer cancel()
	return appshell.StartDesktopServerAndWait(ctx, appshell.DefaultPort)
}
