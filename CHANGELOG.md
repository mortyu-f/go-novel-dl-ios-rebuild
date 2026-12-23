# Changelog / 更新说明

## 1.1.0 (310)

### English

- Kept the book detail Back button below the iOS status bar and visible while scrolling.
- Gave the chapter list a single scroll area and kept the results page locked when returning from the reader to book details.

### 中文

- 书籍详情页的返回按钮避开 iOS 状态栏，滚动时始终可见。
- 章节列表使用单独的滚动区域，从阅读页返回详情时继续锁住背景搜索结果页。

## 1.1.0 (309)

### English

- Fixed the LiveContainer startup crash when opening SQLite. The iOS app now uses the system SQLite library through CGO for configuration and chapter storage.
- Rebuilt the iOS shell around UIKit scenes and WKWebView. The app obtains its Application Support directory from iOS and opens the homepage once the embedded Web server is listening.
- Removed the temporary startup checkpoints and delays for the user build.
- The SQLite fix was confirmed on a device running iOS 27.3 with LiveContainer Nightly 3.8.14 in diagnostic build 308.

### 中文

- 修复 LiveContainer 中打开 SQLite 时的启动闪退。iOS 版通过 CGO 使用系统 SQLite 读写配置和章节数据。
- 使用 UIKit 场景和 WKWebView 重构 iOS 界面。应用通过系统获取 Application Support 目录，内置 Web 服务监听成功后打开首页。
- 正式包移除了临时启动排障标记和等待时间。
- SQLite 修复已随 308 诊断版在 iOS 27.3 和 LiveContainer Nightly 3.8.14 上通过真机验证。
