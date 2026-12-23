//go:build android || ios

package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
)

// bridgeScript keeps browser history and SPA URL changes in sync with the
// native shell. File downloads are opened outside the embedded WebView because
// Android and iOS have platform-specific download workflows.
const bridgeScript = `(function () {
  if (window.__novelDlMobileBridgeInstalled) {
    return;
  }
  window.__novelDlMobileBridgeInstalled = true;

  function notify(message) {
    if (globalThis.callback && typeof globalThis.callback.novelDlAppState === "function") {
      globalThis.callback.novelDlAppState(message);
    }
  }

  function notifyURL() {
    notify("url:" + String(window.location.href));
  }

  function syncSystemBars(status, navigation) {
    status = status || navigation || "#f8f2e6";
    navigation = navigation || status;
    notify("bars:" + String(status) + "|" + String(navigation));
  }
  window.__novelDlSetSystemBars = syncSystemBars;
  function syncSystemBarsFromCSS() {
    var color = "";
    try {
      color = getComputedStyle(document.documentElement).getPropertyValue("--app-bar-color").trim();
    } catch (_) {}
    if (color) syncSystemBars(color, color);
  }
  window.setTimeout(syncSystemBarsFromCSS, 0);

  document.addEventListener("keydown", function (event) {
    if (event.defaultPrevented || event.isComposing) {
      return;
    }
    if (event.key === "BrowserBack" || (event.altKey && !event.ctrlKey && !event.metaKey && event.key === "ArrowLeft")) {
      event.preventDefault();
      if (typeof window.__novelDlNavigateBack === "function" && window.__novelDlNavigateBack()) {
        return;
      }
      window.history.back();
    }
  }, true);

  var nativePushState = history.pushState;
  history.pushState = function () {
    nativePushState.apply(history, arguments);
    notifyURL();
  };
  var nativeReplaceState = history.replaceState;
  history.replaceState = function () {
    nativeReplaceState.apply(history, arguments);
    notifyURL();
  };

  document.addEventListener("click", function (event) {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    var link = event.target && event.target.closest ? event.target.closest("a[href*='/api/download-file']") : null;
    if (!link || !link.href) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    notify("download:" + String(link.href));
  }, true);

  notify("state:bridge");
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", function () {
      notify("state:loaded");
    }, { once: true });
  } else {
    notify("state:loaded");
  }
})();`

func prepareDataDir(dataDir string) error {
	for _, path := range []string{
		dataDir,
		filepath.Join(dataDir, "data"),
		filepath.Join(dataDir, "data", "downloads"),
		filepath.Join(dataDir, "data", "logs"),
		filepath.Join(dataDir, "data", "novel_cache"),
		filepath.Join(dataDir, "data", "raw_data"),
	} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func configureLogging(dataDir string) {
	file, err := os.OpenFile(filepath.Join(dataDir, "mobile.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, file))
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
}
