//go:build android

package main

import (
	"context"
	"image/color"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/gioui-plugins/gio-plugins/hyperlink/giohyperlink"
	"github.com/gioui-plugins/gio-plugins/plugin/gioplugins"
	"github.com/gioui-plugins/gio-plugins/webviewer/giowebview"
	"github.com/guohuiyuan/go-novel-dl/internal/appshell"
)

type webTag struct{}

type desktopApp struct {
	window *app.Window
	ops    op.Ops
	tag    webTag

	bridgeInstalled         bool
	callbackRegistered      bool
	androidWebViewFocusOnce bool
	pendingInitialNav       bool
	pendingHistoryBack      bool
	pendingExternalOpenTo   *url.URL
	initialNav              <-chan initialNavigationResult
	initialNavURL           string
	initialNavReady         bool
	initialNavSentAt        time.Time
	initialNavAcked         bool
	navigationAttempts      int
	navigationFailed        bool
	lastWebViewState        string
	currentWebURL           string
}

const (
	appStateCallback        = "novelDlAppState"
	initialNavRetryInterval = 3 * time.Second
	initialNavMaxAttempts   = 5
)

type initialNavigationResult struct {
	URL string
	Err error
}

const historyBackScript = `(function () {
  if (typeof window.__novelDlNavigateBack === "function" && window.__novelDlNavigateBack()) {
    return;
  }
  if (window.history.length > 1) {
    window.history.back();
  }
})();`

func main() {
	dataDir, err := app.DataDir()
	if err != nil {
		log.Fatal(err)
	}
	if err := prepareDataDir(dataDir); err != nil {
		log.Fatal(err)
	}
	if err := os.Chdir(dataDir); err != nil {
		log.Fatalf("change to application data directory: %v", err)
	}
	os.Setenv("NOVEL_DL_SITE_DB", filepath.Join(dataDir, "data", "site_catalog.db"))
	configureLogging(dataDir)
	configureAppUpdates(dataDir)

	window := new(app.Window)
	initialNav := startInitialNavigation(appshell.DefaultPort, window.Invalidate)
	go func() {
		window.Option(
			app.Title("NovelDL"),
			app.StatusColor(color.NRGBA{R: 250, G: 244, B: 232, A: 255}),
			app.NavigationColor(color.NRGBA{R: 250, G: 244, B: 232, A: 255}),
		)
		if err := newDesktopApp(window, initialNav).run(); err != nil {
			log.Printf("NovelDL window stopped: %v", err)
		}
		os.Exit(0)
	}()
	app.Main()
}

func newDesktopApp(window *app.Window, initialNav <-chan initialNavigationResult) *desktopApp {
	return &desktopApp{
		window:     window,
		initialNav: initialNav,
	}
}

func (a *desktopApp) run() error {
	for {
		switch evt := gioplugins.Hijack(a.window).(type) {
		case app.DestroyEvent:
			return evt.Err
		case app.ViewEvent:
			a.requestAndroidWebViewFocus(evt)
		case app.FrameEvent:
			a.handleFrame(evt)
		}
	}
}

func (a *desktopApp) handleFrame(evt app.FrameEvent) {
	gtx := app.NewContext(&a.ops, evt)

	a.pendingHistoryBack = a.pendingHistoryBack || consumeBackShortcut(gtx)
	a.consumeWebViewEvents(gtx)
	a.consumeInitialNavigationResult()
	a.layoutWebView(gtx)
	evt.Frame(gtx.Ops)

	a.ensureBridge(gtx)
	a.handlePendingNavigation(gtx)
	a.handleInitialNavigationRecovery(gtx)
	if !a.initialNavAcked && !a.navigationFailed && !a.initialNavSentAt.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: a.initialNavSentAt.Add(initialNavRetryInterval)})
	}
	a.handlePendingHistoryBack(gtx)
	a.handlePendingExternalOpen(gtx)
}

func (a *desktopApp) layoutWebView(gtx layout.Context) {
	size := gtx.Constraints.Max
	stack := giowebview.WebViewOp{Tag: &a.tag}.Push(gtx.Ops)
	giowebview.RectOp{Size: f32.Point{X: float32(size.X), Y: float32(size.Y)}}.Add(gtx.Ops)
	stack.Pop(gtx.Ops)
}

func (a *desktopApp) ensureBridge(gtx layout.Context) {
	if !a.bridgeInstalled {
		gioplugins.Execute(gtx, giowebview.InstallJavascriptCmd{
			View:   &a.tag,
			Script: bridgeScript,
		})
		a.bridgeInstalled = true
	}
	if !a.callbackRegistered {
		gioplugins.Execute(gtx, giowebview.MessageReceiverCmd{
			View: &a.tag,
			Tag:  &a.tag,
			Name: appStateCallback,
		})
		a.callbackRegistered = true
		a.pendingInitialNav = true
		a.window.Invalidate()
	}
}

func (a *desktopApp) consumeInitialNavigationResult() {
	if a.initialNavReady {
		return
	}
	if a.initialNav == nil {
		a.initialNavURL = appshell.AppURL(appshell.DefaultPort)
		a.initialNavReady = true
		return
	}

	select {
	case result := <-a.initialNav:
		if result.URL == "" {
			result.URL = appshell.AppURL(appshell.DefaultPort)
		}
		if result.Err != nil {
			log.Printf("embedded server startup probe failed: %v", result.Err)
		}
		a.initialNavURL = result.URL
		a.initialNavReady = true
		if a.callbackRegistered {
			a.pendingInitialNav = true
		}
		if a.window != nil {
			a.window.Invalidate()
		}
	default:
	}
}

func (a *desktopApp) handlePendingNavigation(gtx layout.Context) {
	if !a.pendingInitialNav || !a.initialNavReady {
		return
	}
	a.startNavigation(gtx, a.navigationTarget())
	a.pendingInitialNav = false
}

func (a *desktopApp) handleInitialNavigationRecovery(gtx layout.Context) {
	switch a.navigationRecoveryAction(time.Now()) {
	case navigationRecoveryWait:
		return
	case navigationRecoveryShowDiagnostic:
		a.navigationFailed = true
		log.Printf("WebView did not acknowledge after %d attempts (state=%q url=%s)", a.navigationAttempts, a.lastWebViewState, a.navigationTarget())
		a.navigateTo(gtx, navigationDiagnosticDataURL(
			a.navigationTarget(),
			a.navigationAttempts,
			a.lastWebViewState,
		))
		return
	}

	log.Printf("WebView load not acknowledged yet, retrying (%d/%d)", a.navigationAttempts+1, initialNavMaxAttempts)
	gioplugins.Execute(gtx, giowebview.InstallJavascriptCmd{
		View:   &a.tag,
		Script: bridgeScript,
	})
	gioplugins.Execute(gtx, giowebview.MessageReceiverCmd{
		View: &a.tag,
		Tag:  &a.tag,
		Name: appStateCallback,
	})
	a.startNavigation(gtx, a.navigationTarget())
}

type navigationRecoveryResult uint8

const (
	navigationRecoveryWait navigationRecoveryResult = iota
	navigationRecoveryRetry
	navigationRecoveryShowDiagnostic
)

func (a *desktopApp) navigationRecoveryAction(now time.Time) navigationRecoveryResult {
	if !a.initialNavReady || !a.callbackRegistered || a.pendingInitialNav || a.initialNavAcked || a.navigationFailed {
		return navigationRecoveryWait
	}
	if a.initialNavSentAt.IsZero() || now.Sub(a.initialNavSentAt) < initialNavRetryInterval {
		return navigationRecoveryWait
	}
	if a.navigationAttempts >= initialNavMaxAttempts {
		return navigationRecoveryShowDiagnostic
	}
	return navigationRecoveryRetry
}

func (a *desktopApp) startNavigation(gtx layout.Context, rawURL string) {
	if strings.TrimSpace(rawURL) == "" {
		return
	}
	a.navigationAttempts++
	a.navigationFailed = false
	a.navigateTo(gtx, rawURL)
}

func (a *desktopApp) navigateTo(gtx layout.Context, rawURL string) {
	if strings.TrimSpace(rawURL) == "" {
		return
	}
	gioplugins.Execute(gtx, giowebview.NavigateCmd{
		URL:  rawURL,
		View: &a.tag,
	})
	a.initialNavSentAt = time.Now()
	a.initialNavAcked = false
}

func (a *desktopApp) navigationTarget() string {
	if a.currentWebURL != "" {
		return a.currentWebURL
	}
	return a.initialNavURL
}

func (a *desktopApp) handlePendingHistoryBack(gtx layout.Context) {
	if !a.pendingHistoryBack || !a.bridgeInstalled || a.pendingInitialNav {
		return
	}
	gioplugins.Execute(gtx, giowebview.ExecuteJavascriptCmd{
		View:   &a.tag,
		Script: historyBackScript,
	})
	a.pendingHistoryBack = false
}

func (a *desktopApp) handlePendingExternalOpen(gtx layout.Context) {
	if a.pendingExternalOpenTo == nil {
		return
	}
	gioplugins.Execute(gtx, giohyperlink.OpenCmd{
		Tag: &a.tag,
		URI: a.pendingExternalOpenTo,
	})
	log.Printf("opened download URL in system browser: %s", a.pendingExternalOpenTo)
	a.pendingExternalOpenTo = nil
}

func (a *desktopApp) consumeWebViewEvents(gtx layout.Context) {
	for {
		evt, ok := gioplugins.Event(gtx, giowebview.Filter{Target: &a.tag})
		if !ok {
			return
		}
		switch evt := evt.(type) {
		case giowebview.MessageEvent:
			a.handleWebViewMessage(evt.Message)
		case giowebview.NavigationEvent:
			a.handleNavigationEvent(evt.URL)
		}
	}
}

func (a *desktopApp) handleWebViewMessage(raw string) {
	switch {
	case strings.HasPrefix(raw, "state:"):
		a.handleWebViewState(strings.TrimPrefix(raw, "state:"))
	case strings.HasPrefix(raw, "url:"):
		if value := strings.TrimSpace(strings.TrimPrefix(raw, "url:")); value != "" {
			a.currentWebURL = value
		}
	case strings.HasPrefix(raw, "bars:"):
		a.applySystemBarColors(strings.TrimPrefix(raw, "bars:"))
	case raw == "update:ipa":
		target, _ := url.Parse("https://github.com/guohuiyuan/go-novel-dl/releases/latest/download/novel-dl-ios-unsigned.ipa")
		a.pendingExternalOpenTo = target
		a.window.Invalidate()
	case strings.HasPrefix(raw, "download:"):
		rawURL := strings.TrimSpace(strings.TrimPrefix(raw, "download:"))
		target, err := parseDownloadURL(rawURL)
		if err != nil {
			log.Printf("rejected WebView download URL: %v", err)
			return
		}
		a.pendingExternalOpenTo = target
		a.window.Invalidate()
	default:
		log.Printf("ignored unknown WebView message")
	}
}

func (a *desktopApp) applySystemBarColors(raw string) {
	parts := strings.SplitN(strings.TrimSpace(raw), "|", 2)
	status := parseThemeColor(parts[0], color.NRGBA{R: 247, G: 248, B: 251, A: 255})
	navigation := status
	if len(parts) > 1 {
		navigation = parseThemeColor(parts[1], status)
	}
	if a.window == nil {
		return
	}
	go a.window.Option(
		app.StatusColor(status),
		app.NavigationColor(navigation),
	)
}

func parseThemeColor(value string, fallback color.NRGBA) color.NRGBA {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "#")
	if len(value) == 3 {
		value = strings.Repeat(string(value[0]), 2) +
			strings.Repeat(string(value[1]), 2) +
			strings.Repeat(string(value[2]), 2)
	}
	if len(value) != 6 {
		return fallback
	}
	parsed, err := strconv.ParseUint(value, 16, 32)
	if err != nil {
		return fallback
	}
	return color.NRGBA{
		R: uint8(parsed >> 16),
		G: uint8(parsed >> 8),
		B: uint8(parsed),
		A: 255,
	}
}

func (a *desktopApp) handleNavigationEvent(rawURL string) {
	if rawURL != "" {
		a.currentWebURL = rawURL
	}
	if strings.HasPrefix(rawURL, "data:") {
		a.initialNavAcked = true
		a.navigationAttempts = 0
		return
	}
	if a.navigationFailed {
		a.navigationFailed = false
		a.navigationAttempts = 1
		a.initialNavSentAt = time.Now()
		a.initialNavAcked = false
	}
}

func (a *desktopApp) handleWebViewState(state string) {
	state = strings.TrimSpace(state)
	a.lastWebViewState = state
	if state == "bridge" || state == "loaded" {
		a.initialNavAcked = true
		a.navigationAttempts = 0
		a.navigationFailed = false
	}
}

func parseDownloadURL(raw string) (*url.URL, error) {
	target, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return nil, &url.Error{Op: "parse", URL: raw, Err: errInvalidDownloadURL}
	}
	host := strings.ToLower(target.Hostname())
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return nil, &url.Error{Op: "parse", URL: raw, Err: errInvalidDownloadURL}
	}
	if !strings.HasPrefix(target.Path, "/novel/api/download-file") {
		return nil, &url.Error{Op: "parse", URL: raw, Err: errInvalidDownloadURL}
	}
	return target, nil
}

var errInvalidDownloadURL = &downloadURLError{}

type downloadURLError struct{}

func (*downloadURLError) Error() string {
	return "download URL must point to the embedded NovelDL server"
}

func consumeBackShortcut(gtx layout.Context) bool {
	handled := false
	for {
		evt, ok := gtx.Event(
			key.Filter{Name: key.NameBack},
			key.Filter{Name: key.NameLeftArrow, Required: key.ModAlt},
		)
		if !ok {
			return handled
		}
		ke, ok := evt.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		handled = true
	}
}

func startInitialNavigation(port string, wake func()) <-chan initialNavigationResult {
	ch := make(chan initialNavigationResult, 1)
	go func() {
		// Wake an idle window after the buffered result is available.
		defer wake()
		ctx, cancel := context.WithTimeout(context.Background(), appshell.ReadyTimeout)
		defer cancel()

		target, err := appshell.StartDesktopServerAndWait(ctx, port)
		if err != nil {
			ch <- initialNavigationResult{
				URL: appshell.StartupErrorDataURL(err.Error(), target),
				Err: err,
			}
			return
		}
		ch <- initialNavigationResult{URL: target}
	}()
	return ch
}
