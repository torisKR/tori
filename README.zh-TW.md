# Tori：面向獨立應用程式與遊戲開發的 AI 代理工作空間

[English](README.md) · [한국어](README.ko.md) · [日本語](README.ja.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [Русский](README.ru.md) · [Türkçe](README.tr.md) · [Tiếng Việt](README.vi.md)

Tori 是源自 [Alma](https://github.com/yetone/alma) 的獨立開放原始碼專案。它保留實際的原生桌面端、後端與行動應用程式原始碼結構，而非以獨立機器人程式庫取代。目前重點是有界的房間邏輯工作准入、離線驗證，以及透明的資源與用量狀態。

> **這是開發原始碼快照，並非可安裝的發行版。** Go 後端與原生 Go 桌面端已在 Linux（amd64）上通過編譯。尚未啟動或封裝實際執行檔。Node 封裝、macOS/Windows/iOS/Android 建置、完整的執行時隔離以及實際 CPU/RAM 節省均未驗證。

**目前尚未提供安裝發行版。** GitHub Releases、Homebrew（macOS）及 WinGet（Windows）預計使用同一批經過驗證的發行產物。[發行草案及驗證條件](docs/TORI-DISTRIBUTION-DRAFT.md)。

## 快速開始：離線展示

從經過審查的原始碼檢出根目錄執行，需已安裝 Go 1.26.0 或相容的更新版本。無需第三方 Go 模組或憑證。

```sh
go run ./cmd/tori-demo --profile eco
go run ./cmd/tori-demo --profile eco --lang ko
go run ./cmd/tori-demo --profile balanced --json
```

獨立 CLI 文字支援英文與韓文，與語言無關的 JSON 帶有 `synthetic: true` 標記。展示使用固定的模擬角色檢查提及計畫與工作槽。不啟動代理或模型、不呼叫服務供應商、不讀取私人專案、不修改 GitHub。它並非真實機器人執行情況報告、安全邊界或應用程式效能基準。 [首次執行指南及預期輸出](docs/DEMO.ko-en.md)。

## 應用程式原始碼

| 元件 | 原始碼目錄 |
| --- | --- |
| 原生桌面用戶端（Go/MyGo） | [`desktop-native/`](desktop-native/) |
| Go 後端與機器人協調原始碼 | [`server-go/`](server-go/) |
| Node 後端 / Sidecar | [`electron/`](electron/) |
| SwiftUI iPhone/iPad 用戶端 | [`ios-native/`](ios-native/) |
| Kotlin/Compose Android 用戶端 | [`android-native/`](android-native/) |
| 共用 API 契約與語系資源 | [`shared/`](shared/) |
| 網站及獨立服務原始碼 | [`website/`](website/), [`relay-server/`](relay-server/), [`share-server/`](share-server/) |

固定版本的 Alma 原始碼移轉修改了歡迎畫面、Tori 自有的中性品牌素材、執行時識別碼及部分服務與封裝邊界。刻意排除受保護的音樂、上游品牌、未經審查的素材和測試夾具、營運工作流程及服務識別碼。 [應用程式原始碼移轉與來源](docs/ALMA-APP-IMPORT.md)。

## 目前範圍與限制

| 設定檔 | 同時思考槽 | 同時分類槽 |
| --- | ---: | ---: |
| `balanced` (上游預設) | 6 | 8 |
| `eco` | 2 | 2 |
| `focus` | 1 | 1 |

這些是獨立的房間邏輯工作准入槽，並非 OS 程序數、CPU 或 RSS 上限。`TORI_BOT_PROFILE` 僅在啟動時讀取，不支援執行時調整。後端未設定時使用 `balanced`，桌面原始碼預覽設定預設選擇 `eco`。實際房間佇列將隱藏通道配置延後至獲准執行時；此處僅確認模擬驗證。提及剖析器只傳回詞法計畫，而非執行授權。 [房間佇列與模擬驗證](docs/ROOM-QUEUE.md)。

- Claude/Codex 控制器本機預覽設定僅保存在記憶體中；不自動切換帳號、不傳輸憑證、不變更服務供應商帳號狀態。繼承的用量路徑可能安排來源讀取，而非純被動的快取讀取；本預覽不新增探測或輪詢。缺少或過期的用量是未知而非零，回報伺服器的彙總值不一定是單一裝置的獨佔額度。觀察到 Kiro 終端機並不代表已確認安裝、登入或用量；配對裝置額度無法取得時不會替代查詢。 [帳號與用量預覽限制](docs/TORI-ACCOUNT-PREFERENCES.md)。
- 獨立的 Linux 資源取樣器觀察模擬測試負載。取樣的 CPU/RSS 結果不是實際 Tori 應用程式的效能實測，也不保證資源限制。 [Linux 資源取樣器](tools/resource-sampler/README.md)。
- 專項預先檢查會檢視模擬 Linux 目錄，不是啟動器，也不證明隔離。**在文件所述的執行時隔離和建置要求獲得獨立驗證之前，請勿啟動實際原生應用程式、後端、預先檢查執行檔或繼承的自我測試，也不要封裝或發行。** 目前僅驗證了獨立離線展示和範圍受限的模擬測試可以執行。切勿使用真實使用者家目錄進行測試，也不要重複使用 Alma 資料、憑證或服務識別碼。預設預覽啟動與封裝別名仍停用。 [原始碼預覽預先檢查](docs/TORI-PREVIEW-PREFLIGHT.md) · [原始碼預覽邊界](TORI_SOURCE_PREVIEW.md)。

## 原始碼驗證

根 Go 模組與 Go 後端宣告 Go 1.26.0，原生桌面端宣告 Go 1.27.3。Node 與行動目標需要各自的工具。在儲存庫根目錄執行根 Go 模組檢查與原始碼清單驗證。Go 指令不會測試巢狀應用程式模組：

```sh
go test -race ./...
go vet ./...
python3 tools/verify_alma_app_import.py
```

匯入驗證器需要完整、經過審查的原始碼檢出。現有 CI 也會編譯實際 Linux Go 後端與原生桌面端，但不會啟動它們。

## 來源與貢獻

保留原始 Alma 版權和 MIT 授權條款，適用的相鄰第三方聲明仍有效。並非所有原始隨附素材皆存在，主題來源也尚未完全核實到可散佈的程度。Tori 並非官方 Alma 產品，不表示存在關聯或背書。本儲存庫未授權使用上游服務或發行設定。

[Alma 原始碼來源](docs/ALMA-APP-IMPORT.md) · [原始碼清單](docs/alma-import/summary.json) · [Tori 自有品牌素材](docs/ALMA-BRAND-ASSETS.md) · [主題聲明](docs/theme-licenses/NOTICE.md) · [NOTICE](NOTICE) · [MIT 授權條款](LICENSE)

開啟 Issue 前請閱讀貢獻與安全政策。請勿發布憑證、私人記錄或個人資料。

[貢獻指南](CONTRIBUTING.md) · [安全政策](SECURITY.md) · [GitHub Issues](https://github.com/torisKR/tori/issues)
