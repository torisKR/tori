# Tori：面向独立应用与游戏开发的 AI 智能体工作空间

[English](README.md) · [한국어](README.ko.md) · [日本語](README.ja.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru.md) · [Türkçe](README.tr.md) · [Tiếng Việt](README.vi.md)

Tori 是源自 [Alma](https://github.com/yetone/alma) 的独立开源项目。它保留实际的原生桌面端、后端和移动应用源码结构，而不是用独立机器人库来替代。当前重点是有界的房间逻辑准入、离线验证，以及透明的资源与用量状态。

> **这是开发源码快照，并非可安装的发行版。** Go 后端和原生 Go 桌面端已在 Linux（amd64）上通过编译。尚未启动或打包实际可执行文件。Node 打包、macOS/Windows/iOS/Android 构建、完整的运行时隔离以及实际 CPU/RAM 节省均未验证。

**目前尚未提供安装发行版。** GitHub Releases、Homebrew（macOS）和 WinGet（Windows）计划使用同一批经过验证的发行产物。[发行草案及验证条件](docs/TORI-DISTRIBUTION-DRAFT.md)。

## 快速开始：离线演示

在经过审查的源码检出根目录运行，需已安装 Go 1.26.0 或兼容的更新版本。无需第三方 Go 模块或凭据。

```sh
go run ./cmd/tori-demo --profile eco
go run ./cmd/tori-demo --profile eco --lang ko
go run ./cmd/tori-demo --profile balanced --json
```

独立 CLI 文本支持英语和韩语，与语言无关的 JSON 带有 `synthetic: true` 标记。演示使用固定的模拟角色检查提及计划和工作槽，不启动智能体或模型、不调用提供商、不读取私人项目、不修改 GitHub。它并非真实机器人运行报告、安全边界或应用性能基准。 [首次运行指南及预期输出](docs/DEMO.ko-en.md)。

## 应用源码

| 组件 | 源码目录 |
| --- | --- |
| 原生桌面客户端（Go/MyGo） | [`desktop-native/`](desktop-native/) |
| Go 后端与机器人编排源码 | [`server-go/`](server-go/) |
| Node 后端 / Sidecar | [`electron/`](electron/) |
| SwiftUI iPhone/iPad 客户端 | [`ios-native/`](ios-native/) |
| Kotlin/Compose Android 客户端 | [`android-native/`](android-native/) |
| 共享 API 契约与本地化资源 | [`shared/`](shared/) |
| 网站及独立服务源码 | [`website/`](website/), [`relay-server/`](relay-server/), [`share-server/`](share-server/) |

固定版本的 Alma 源码迁移修改了欢迎界面、Tori 自有的中性品牌素材、运行时标识及部分服务与打包边界。特意排除了受保护的音乐、上游品牌、未经审查的素材和测试夹具、运维工作流及服务标识。 [应用源码迁移与来源](docs/ALMA-APP-IMPORT.md)。

## 当前范围与限制

| 配置 | 并发思考槽 | 并发分类槽 |
| --- | ---: | ---: |
| `balanced` (上游默认) | 6 | 8 |
| `eco` | 2 | 2 |
| `focus` | 1 | 1 |

这些是独立的房间逻辑工作准入槽，并非 OS 进程数、CPU 或 RSS 上限。`TORI_BOT_PROFILE` 只在启动时读取，不支持运行时调整。后端未配置时使用 `balanced`，桌面源码预览配置默认选择 `eco`。实际房间队列把隐藏通道分配延迟至获准执行时；这里只确认了模拟验证。提及解析器只返回词法计划，而不是执行授权。 [房间队列与模拟验证](docs/ROOM-QUEUE.md)。

- Claude/Codex 控制器本地预览设置仅保存在内存中；不自动切换账号、不传输凭据、不改变提供商账号状态。继承的用量路径可能安排来源读取，不是纯被动的缓存读取；本预览不增加新的探测或轮询。缺失或陈旧的用量是未知而非零，报告服务器的汇总值不一定是单台设备的独占额度。观察到 Kiro 终端不代表确认了安装、登录或用量；配对设备额度不可用时不会进行替代查询。 [账号与用量预览限制](docs/TORI-ACCOUNT-PREFERENCES.md)。
- 独立的 Linux 资源采样器观察模拟测试负载。采样的 CPU/RSS 结果不是实际 Tori 应用的性能实测，也不保证资源限制。 [Linux 资源采样器](tools/resource-sampler/README.md)。
- 专项预检检查模拟 Linux 目录，不是启动器，也不证明隔离。**在文档所述的运行时隔离和构建要求得到独立验证之前，请勿启动实际原生应用、后端、预检可执行文件或继承的自测，也不要打包或发布。** 目前仅验证了独立离线演示和范围受限的模拟测试可以执行。切勿使用真实用户主目录进行测试，也不要复用 Alma 数据、凭据或服务标识。默认预览启动和打包别名仍禁用。 [源码预览预检](docs/TORI-PREVIEW-PREFLIGHT.md) · [源码预览边界](TORI_SOURCE_PREVIEW.md)。

## 源码验证

根 Go 模块与 Go 后端声明 Go 1.26.0，原生桌面端声明 Go 1.27.3。Node 与移动目标需要各自的工具。在仓库根目录运行根 Go 模块检查和源码清单校验。Go 命令不会测试嵌套的应用模块：

```sh
go test -race ./...
go vet ./...
python3 tools/verify_alma_app_import.py
```

导入校验器需要完整、经过审查的源码检出。现有 CI 也会编译实际 Linux Go 后端和原生桌面端，但不会启动它们。

## 来源与贡献

保留原始 Alma 版权和 MIT 许可证，适用的相邻第三方声明仍然有效。并非所有原始捆绑素材都存在，主题来源也尚未完全核实到可分发的程度。Tori 并非官方 Alma 产品，不表示存在关联或认可。本仓库未授权使用上游服务或发行配置。

[Alma 源码来源](docs/ALMA-APP-IMPORT.md) · [源码清单](docs/alma-import/summary.json) · [Tori 自有品牌素材](docs/ALMA-BRAND-ASSETS.md) · [主题声明](docs/theme-licenses/NOTICE.md) · [NOTICE](NOTICE) · [MIT 许可证](LICENSE)

提交 Issue 前请阅读贡献与安全政策。请勿发布凭据、私人日志或个人数据。

[贡献指南](CONTRIBUTING.md) · [安全政策](SECURITY.md) · [GitHub Issues](https://github.com/torisKR/tori/issues)
