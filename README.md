# Lunaria

記錄儀式、抽牌與日誌的網頁 App，在 **[voilelab.github.io/lunaria](https://voilelab.github.io/lunaria/)** 直接使用，不必註冊。資料是 Markdown，放在資料夾時也能用 Obsidian 編輯。

可以依引導執行儀式、抽牌並寫成日誌，中途離開後能接續。牌組、牌陣、選牌規則與儀式都能在 App 內編輯，日誌可搜尋和統計。另一個 repo 維護的儀式與牌組可以做成內容包，從網址或 zip 匯入，之後更新不會蓋掉自己的修改。

| 今日 | 抽牌 |
|---|---|
| ![首頁：月相、儀式與月曆](docs/screenshots/today.webp) | ![三張牌的抽牌結果](docs/screenshots/tarot.webp) |
| **日誌** | **編輯牌陣** |
| ![日誌：月曆與一篇抽牌紀錄](docs/screenshots/journal.webp) | ![拖曳牌位的牌陣編輯畫面](docs/screenshots/spread.webp) |

## 使用

電腦與手機的瀏覽器都能用，也可以安裝成獨立視窗的 App。開過一次後離線也能用；還沒下載完的牌圖要等有網路時補齊。同時只能用一個分頁。

資料有兩種存放方式：

- **瀏覽器內**：第一次開啟時自動建立。清除網站資料時會一併刪除，可以在設定頁與 Dropbox 同步。
- **電腦上的資料夾**：需要支援 File System Access API 的瀏覽器（Chrome、Edge），在設定頁授權後直接讀寫。重新開啟瀏覽器後可能要再按一次允許。

### 內容包

內容包是含有 `lunaria-pack.json` 的資料夾，在設定頁匯入：

```json
{ "schema": 1, "id": "my-course", "title": "我的課程", "version": "1.0" }
```

- **網址**：公開的 GitHub repo，可以指定分支與資料夾（`https://github.com/使用者/repo/tree/main/資料夾`），或 zip 檔。App 會記住網址，開著時不定期連線檢查更新。網頁版只能讀取放在 GitHub repo 或 GitHub Pages 的 zip；Releases 的附件與其他網站要先下載再上傳。
- **上傳 zip**：說明檔放在最外層或第一層資料夾。更新時再上傳新版。
- **資料夾**：需要支援 File System Access API 的瀏覽器。

### Dropbox 同步

只用於瀏覽器內的資料，且只能存取「應用程式」資料夾中 Lunaria 自己的部分。檔案維持 Markdown，沒有另外加密。

登入資訊只放在記憶體，重新開啟網頁後第一次同步會再跳轉一次。之後網頁開著時自動同步：修改後幾秒內上傳，每 5 分鐘檢查一次雲端，練習與編輯時暫停，可以在設定頁關閉。兩邊都改過的檔案由使用者選擇要留哪一份。

### macOS 版

同一份程式也能建置成 macOS App，直接讀寫資料夾。目前以網頁版為主，macOS 版沒有提供下載，需要自行建置，也沒有 Dropbox 同步。

## 開發

需要 Go 與 Node.js。Wails CLI 的版本記在 `go.mod`，用 `go tool wails3` 執行，不必另外安裝。Linux 上若沒有 GTK 4 與 WebKitGTK 6，指令前要加 `CGO_ENABLED=0`（原生視窗測試除外）。

建置並測試網頁版，輸出在 `bin/web/`：

```bash
go tool wails3 task test:web
```

在 Mac 上建置並開啟 macOS 版：

```bash
go tool wails3 task run
```

跑 Go 測試與畫面流程測試：

```bash
go tool wails3 task test
```

在 Linux 開啟原生視窗測試，截圖放在 `bin/screenshots/`：

```bash
go tool wails3 task test:native
```

設定環境變數 `LUNARIA_VAULT` 可直接開啟指定的 Vault，不影響 App 記住的位置。只適用於 macOS 版與測試用的版本。

### 網頁版

同一份 Go 程式編譯成 WebAssembly，在瀏覽器中執行，不需要伺服器。瀏覽器內的 Vault 存在 IndexedDB，牌圖在進入畫面後於背景下載。圖示由 `build/icon.svg` 轉出，放在 `frontend/public-web/`。

發布到 GitHub Pages：在 Actions 頁選 **pages**，按 **Run workflow**。第一次發布前，先到 Settings → Pages 把 Source 設成 **GitHub Actions**。

## 結構

- `lunavault/`：讀寫 Vault，不依賴畫面框架。
- `motion/`：讀取與檢查動畫 JSON，不負責繪圖。
- `util/`：與 Lunaria 無關的共用套件。
  - `mdnote/`：解析與局部修改含 frontmatter 的 Markdown，其他內容原樣保留。
  - `safefs/`：限制路徑、偵測外部修改、原子寫入。
- `internal/practice/`：設定繼承、選牌規則、抽牌與統計。
- `internal/pack/`：匯入與更新另外維護的內容包。
  - `remote/`：從 GitHub repo 或 zip 的網址下載。網頁版可連線的網站列在 `frontend/vite.config.ts` 的 CSP。
- `internal/cloudsync/`：與雲端資料夾雙向同步的比對與執行。
  - `dropbox/`：呼叫 Dropbox API。
- `internal/desktop/`：提供給畫面的 API 與牌圖。
- `frontend/`：Vue 畫面。`bindings/` 由 Go 產生，不進版控。
  - `src/motion/`：把動畫 JSON 畫出來。
  - `src/web/`：網頁版的檔案系統、資料夾授權與啟動程式。
- `web/`：網頁版的 Go 進入點。
- `starter/`：內嵌的初始 Vault，其中的儀式、牌組、牌陣與選牌規則也是可更新的內容包。改了內容後執行 `go test ./starter -update`，並提交 `revisions/` 的新檔案。內建動畫在 `motions/`，不複製到 Vault；Vault 裡有相同 `id` 的動畫時優先使用。網頁版不內嵌牌圖，改為個別下載。

## 圖片來源

- **偉特塔羅**（`starter/Lunaria-Vault/牌組/偉特塔羅/牌圖/`）：Pamela Colman Smith 繪，1910 年 Pamela-A 版。取自 Wikimedia Commons 的「RWS Tarot 1910」系列（[範例](https://commons.wikimedia.org/wiki/File:RWS_Tarot_1910_-_00_The_Fool.png)），由 Missingdarling 上傳，標示為公有領域。這裡的版本縮小並轉成 WebP。
- **牌背與背景**（`frontend/src/assets/back.webp`、`sky.webp`）：AI 生成。

## 授權

程式碼與自編內容採用 [BSD-3-Clause](LICENSE)。偉特塔羅的牌圖是公有領域，不在授權範圍內。

建置時會收集所用套件的授權：網頁版放在 `THIRD_PARTY_NOTICES.txt`，macOS 版放在 `Contents/Resources/` 下的同名檔案。
