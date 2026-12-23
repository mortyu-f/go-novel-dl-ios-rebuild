# NovelDL iOS Rebuild

## English

The upstream NovelDL IPA opened when installed independently through SideStore, but exited at launch inside LiveContainer on the same device. During troubleshooting, the rebuilt app first failed to resolve its data directory because Go could not read `HOME`. After directory resolution was fixed, it still exited while GORM opened the SQLite database.

This arm64 IPA rebuild uses UIKit scenes and a native WKWebView, obtains the app data directory through Foundation, and uses the iOS system SQLite library through CGO. The homepage opens once the embedded Web server is listening. Build 308 successfully opened on iOS 27.3 with LiveContainer Nightly 3.8.14. Build 309 packages the same compatibility fixes for regular use.

NovelDL was originally written by **小锅饭 (guohuiyuan)** and the upstream contributors. The original software and its assets retain their upstream copyright. This repository is distributed under the **GNU Affero General Public License v3.0**. [Upstream project](https://github.com/guohuiyuan/go-novel-dl) · [LICENSE](LICENSE) · [Changelog](CHANGELOG.md)

## 中文

上游 NovelDL IPA 在同一台设备上经 SideStore 独立侧载可以打开，但在 LiveContainer 内冷启动时会闪退。排障时，重构版先因 Go 读不到 `HOME` 而无法定位应用数据目录。修复目录定位后，闪退进一步定位在 GORM 打开 SQLite 连接时。

本仓库提供 NovelDL arm64 IPA 重构版。iOS 界面使用 UIKit 场景和原生 WKWebView，通过 Foundation 获取应用数据目录，并通过 CGO 接入 iOS 系统 SQLite。内置 Web 服务监听成功后，应用会打开首页。308 诊断版已在 iOS 27.3 和 LiveContainer Nightly 3.8.14 上实测成功打开，309 将这些适配改动打包成日常使用版。

NovelDL 由 **小锅饭（guohuiyuan）** 和上游贡献者开发。原程序及资源的著作权归原权利人所有。本仓库遵循 **GNU Affero General Public License v3.0**。 [原项目](https://github.com/guohuiyuan/go-novel-dl) · [许可证](LICENSE) · [更新说明](CHANGELOG.md)
