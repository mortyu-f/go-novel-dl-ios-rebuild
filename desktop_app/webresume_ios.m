//go:build ios && cgo

#import <UIKit/UIKit.h>
#import <WebKit/WebKit.h>
#import <math.h>
#import <stdlib.h>
#import <string.h>
#import "webresume.h"

extern void DLStartServer(void);

static NSURL *DLHome;
static NSString *DLBridgeScript;
static NSURL *DLStartupResult;

@interface DLWebController : UIViewController <WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler> {
    DLResume state;
}
@property(nonatomic, strong) WKWebView *web;
@property(nonatomic, strong) NSURL *lastPage;
@property(nonatomic) BOOL lightStatusBar;
- (void)showStartupResult:(NSURL *)target;
- (void)showStartupMessage:(NSString *)message;
- (void)enteredBackground;
- (void)becameActive;
- (void)performAction:(DLAction)action;
@end

static __weak DLWebController *DLCurrentController;

@implementation DLWebController

- (void)loadView {
    WKWebViewConfiguration *configuration = [WKWebViewConfiguration new];
    configuration.allowsInlineMediaPlayback = YES;
    configuration.mediaTypesRequiringUserActionForPlayback = WKAudiovisualMediaTypeNone;
    NSString *script = [@"window.callback = {novelDlAppState: function (value) {"
                         "window.webkit.messageHandlers.novelDlAppState.postMessage(value);"
                         "}};\n" stringByAppendingString:DLBridgeScript];
    WKUserScript *userScript = [[WKUserScript alloc] initWithSource:script
                                                    injectionTime:WKUserScriptInjectionTimeAtDocumentStart
                                                 forMainFrameOnly:YES];
    [configuration.userContentController addUserScript:userScript];
    [configuration.userContentController addScriptMessageHandler:self name:@"novelDlAppState"];

    self.web = [[WKWebView alloc] initWithFrame:CGRectZero configuration:configuration];
    self.web.navigationDelegate = self;
    self.web.UIDelegate = self;
    self.web.scrollView.contentInsetAdjustmentBehavior = UIScrollViewContentInsetAdjustmentNever;
    self.view = self.web;
}

- (void)showStartupResult:(NSURL *)target {
    [self loadViewIfNeeded];
    if (target) {
        [self.web loadRequest:[NSURLRequest requestWithURL:target]];
    } else {
        [self showStartupMessage:@"正在启动 NovelDL…"];
    }
}

- (void)showStartupMessage:(NSString *)message {
    NSString *page = [NSString stringWithFormat:
        @"<meta charset='utf-8'><meta name='viewport' content='width=device-width'>"
         "<p style='font: 17px system-ui; margin: 15vh 1.5rem'>%@</p>", message];
    [self.web loadHTMLString:page baseURL:nil];
}

- (BOOL)isLocalURL:(NSURL *)url {
    return [url.scheme isEqualToString:DLHome.scheme] &&
           [url.host isEqualToString:DLHome.host] &&
           [url.port isEqualToNumber:DLHome.port];
}

// The window can report safe-area insets even when the hosted WebView's
// CSS environment variables are zero.
- (void)updateWebSafeArea {
    if (![self isLocalURL:self.web.URL]) return;

    UIEdgeInsets insets = self.view.safeAreaInsets;
    NSString *script = [NSString stringWithFormat:
        @"(function () {"
         "const style = document.documentElement.style;"
         "style.setProperty('--native-safe-area-top', '%ldpx');"
         "style.setProperty('--native-safe-area-right', '%ldpx');"
         "style.setProperty('--native-safe-area-bottom', '%ldpx');"
         "style.setProperty('--native-safe-area-left', '%ldpx');"
         "})();",
        (long)ceil(insets.top), (long)ceil(insets.right),
        (long)ceil(insets.bottom), (long)ceil(insets.left)];
    [self.web evaluateJavaScript:script completionHandler:nil];
}

- (void)viewSafeAreaInsetsDidChange {
    [super viewSafeAreaInsetsDidChange];
    [self updateWebSafeArea];
}

- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation {
    [self updateWebSafeArea];
}

- (UIStatusBarStyle)preferredStatusBarStyle {
    return self.lightStatusBar ? UIStatusBarStyleLightContent : UIStatusBarStyleDarkContent;
}

- (void)updateStatusBar:(NSString *)value {
    NSString *hex = [value componentsSeparatedByString:@"|"].firstObject;
    if (![hex hasPrefix:@"#"] || hex.length != 7) return;
    NSScanner *scanner = [NSScanner scannerWithString:[hex substringFromIndex:1]];
    unsigned rgb;
    if (![scanner scanHexInt:&rgb] || !scanner.isAtEnd) return;

    unsigned red = rgb >> 16;
    unsigned green = (rgb >> 8) & 255;
    unsigned blue = rgb & 255;
    self.lightStatusBar = 299 * red + 587 * green + 114 * blue < 128000;
    [self setNeedsStatusBarAppearanceUpdate];
}

- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)message {
    if (![message.body isKindOfClass:NSString.class] || !message.frameInfo.mainFrame ||
        ![self isLocalURL:message.frameInfo.request.URL]) return;

    NSString *body = message.body;
    if ([body hasPrefix:@"download:"]) {
        NSURL *url = [NSURL URLWithString:[body substringFromIndex:9]];
        if ([self isLocalURL:url] && [url.path isEqualToString:@"/novel/api/download-file"]) {
            [UIApplication.sharedApplication openURL:url options:@{} completionHandler:nil];
        }
    } else if ([body hasPrefix:@"bars:"]) {
        [self updateStatusBar:[body substringFromIndex:5]];
    } else if ([body isEqualToString:@"update:ipa"]) {
        NSURL *url = [NSURL URLWithString:@"https://github.com/guohuiyuan/go-novel-dl/releases/latest/download/novel-dl-ios-unsigned.ipa"];
        [UIApplication.sharedApplication openURL:url options:@{} completionHandler:nil];
    }
}

- (WKWebView *)webView:(WKWebView *)webView createWebViewWithConfiguration:(WKWebViewConfiguration *)configuration
   forNavigationAction:(WKNavigationAction *)action windowFeatures:(WKWindowFeatures *)features {
    if (!action.targetFrame) {
        NSURL *url = action.request.URL;
        if ([self isLocalURL:url]) {
            [webView loadRequest:action.request];
        } else if ([url.scheme isEqualToString:@"https"] || [url.scheme isEqualToString:@"http"]) {
            [UIApplication.sharedApplication openURL:url options:@{} completionHandler:nil];
        }
    }
    return nil;
}

- (void)rememberPage {
    NSURL *url = self.web.URL;
    if ([self isLocalURL:url] && ![url.path containsString:@"/api/"]) self.lastPage = url;
}

- (void)enteredBackground {
    [self rememberPage];
    DLBackground(&state);
}

- (void)becameActive {
    [self performAction:DLActive(&state)];
}

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)webView {
    [self rememberPage];
    [self performAction:DLTerminated(&state)];
}

- (void)performAction:(DLAction)action {
    WKWebView *web = self.web;
    if (!web || !DLStartupResult || action == DLWait) return;
    if (action == DLExhausted) {
        NSLog(@"NovelDL WebView recovery exhausted");
        NSString *page = [NSString stringWithFormat:
            @"<meta charset='utf-8'><meta name='viewport' content='width=device-width'>"
             "<p>页面恢复失败，请稍后重试。</p><a href='%@'>重新打开首页</a>", DLHome.absoluteString];
        [web loadHTMLString:page baseURL:nil];
        return;
    }

    unsigned ticket = state.ticket;
    if (action == DLReload) {
        NSURL *target = state.reloads == 1 && self.lastPage ? self.lastPage : DLStartupResult;
        [web loadRequest:[NSURLRequest requestWithURL:target]];
    }

    NSTimeInterval delay = action == DLReload ? 3.0 : 0.4;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(delay * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
        if (ticket != self->state.ticket || web != self.web) return;
        NSString *probe = @"!!(document.body && document.body.childElementCount && "
                           "location.protocol !== 'about:' && location.protocol !== 'applewebdata:')";
        [web evaluateJavaScript:probe completionHandler:^(id value, NSError *error) {
            BOOL alive = !error && [value isKindOfClass:NSNumber.class] && [value boolValue];
            [self performAction:DLResult(&self->state, ticket, alive)];
        }];
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 3 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
            [self performAction:DLResult(&self->state, ticket, false)];
        });
    });
}

- (void)disconnect {
    DLBackground(&state);
    [self.web.configuration.userContentController removeScriptMessageHandlerForName:@"novelDlAppState"];
    [self.web stopLoading];
}

@end

@interface DLAppDelegate : UIResponder <UIApplicationDelegate>
@end

@implementation DLAppDelegate
@end

@interface DLSceneDelegate : UIResponder <UIWindowSceneDelegate>
@property(nonatomic, strong) UIWindow *window;
@end

@implementation DLSceneDelegate

- (void)scene:(UIScene *)scene willConnectToSession:(UISceneSession *)session
      options:(UISceneConnectionOptions *)options {
    if (![scene isKindOfClass:UIWindowScene.class]) return;

    DLWebController *controller = [DLWebController new];
    DLCurrentController = controller;
    self.window = [[UIWindow alloc] initWithWindowScene:(UIWindowScene *)scene];
    self.window.rootViewController = controller;
    [controller showStartupResult:DLStartupResult];
    [self.window makeKeyAndVisible];

    static dispatch_once_t startOnce;
    dispatch_once(&startOnce, ^{
        DLStartServer();
    });
}

- (void)sceneDidEnterBackground:(UIScene *)scene {
    [(DLWebController *)self.window.rootViewController enteredBackground];
}

- (void)sceneDidBecomeActive:(UIScene *)scene {
    [(DLWebController *)self.window.rootViewController becameActive];
}

- (void)sceneDidDisconnect:(UIScene *)scene {
    [(DLWebController *)self.window.rootViewController disconnect];
    self.window = nil;
}

@end

// Resolve the app data directory through Foundation. A hosted iOS app may
// have a usable data directory even when Go's environment does not contain HOME.
char *DLCopyApplicationSupportPath(void) {
    @autoreleasepool {
        NSURL *url = [NSFileManager.defaultManager URLsForDirectory:NSApplicationSupportDirectory
                                                        inDomains:NSUserDomainMask].firstObject;
        const char *path = url.fileSystemRepresentation;
        return path && *path ? strdup(path) : NULL;
    }
}

void DLSetHome(const char *home, const char *script) {
    @autoreleasepool {
        DLHome = [NSURL URLWithString:[NSString stringWithUTF8String:home]];
        DLBridgeScript = [NSString stringWithUTF8String:script];
    }
}

void DLShowStartupResult(const char *target) {
    @autoreleasepool {
        NSURL *url = [NSURL URLWithString:[NSString stringWithUTF8String:target]];
        dispatch_async(dispatch_get_main_queue(), ^{
            DLStartupResult = url;
            [DLCurrentController showStartupResult:url];
        });
    }
}

void DLRunApplication(void) {
    @autoreleasepool {
        const char *path = NSBundle.mainBundle.executablePath.fileSystemRepresentation;
        char *name = strdup(path ? path : "NovelDL");
        char *argv[] = {name, NULL};
        UIApplicationMain(1, argv, nil, NSStringFromClass(DLAppDelegate.class));
        free(name);
    }
}
