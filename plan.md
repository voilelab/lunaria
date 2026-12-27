# Lunaria Desktop 實作計畫

把 Lunaria 網站做成 macOS App。使用者選的 Vault 資料夾是唯一資料來源，Obsidian 也能直接讀寫。

- **平台**：macOS，Apple Silicon 優先。
- **框架**：Wails v3.1.0 + Vue 3 + TypeScript。
- **畫面**：沿用現有網站的 CSS 視覺，`motion.js` 的 canvas 動畫移植成獨立模組。

## Vault 範例

標「新增」的欄位或檔案不在原本的範例 Vault 裡，是這份計畫補的。

### 資料夾結構

```text
Lunaria-Vault/
├─ 00-從這裡開始.md                      # kind: index，可手動整理
├─ 日誌/
│  └─ 2026/12/
│     ├─ 2026-12-25 210000 冥想放空.md    # kind: entry，一次執行一篇
│     └─ 2026-12-26 073000 一日一牌.md
├─ 儀式/                                 # kind: ritual
│  ├─ 基本/
│  │  ├─ 塔羅抽牌.md
│  │  └─ 冥想放空儀式.md
│  └─ 日常練習/
│     └─ 日課/一日一牌.md               # 首頁「每日課程」只列日課
├─ 牌組/
│  └─ 偉特塔羅/
│     ├─ 偉特塔羅.md                     # kind: deck，說明與導航
│     ├─ 大阿卡納/08-力量.md             # kind: card
│     ├─ 權杖/  聖杯/  寶劍/  錢幣/
│     └─ 牌圖/08-力量.webp
├─ 牌陣/                                 # kind: spread
│  ├─ 過去-現在-未來.md
│  ├─ 二選一牌陣.md
│  └─ 背景/                              # 自訂背景圖，有用到才建立
├─ 選牌規則/大阿卡納.md                  # kind: rule
├─ 設定/                                 # kind: preference
│  ├─ 全域偏好.md
│  ├─ 日常練習 系列.md
│  └─ 一日一牌 偏好.md
├─ 動畫/五芒星.json                      # 講解動畫
└─ 範本/儀式日誌.md                      # kind: template
```

資料夾和檔名只供整理。App 用 frontmatter 的 `kind` 和 `id` 辨認物件，所以可以改名和搬移。

索引和縮圖快取放在 `~/Library/Caches`，不寫進 Vault，刪掉可重建。

### 日誌：已完成

`日誌/2026/12/2026-12-26 073000 一日一牌.md`

```markdown
---
schema: 1
kind: entry
id: 928aaa81-20ea-5594-8897-12a85d821b79
title: 一日一牌
example: true
tags:
- 範例
started_at: '2026-12-26T07:30:00+08:00'
ritual_id: daily-card
status: completed
duration_seconds: 270
mood_before: 分心
mood_after: 平靜
weather: 多雲
moon_phase: 虧凸月
deck_id: rws
deck_name: 偉特塔羅
rule_id: major-arcana
eligible_keys:
- fool
- magician
# …其餘略，實際檔案會完整列出當時的牌池
- star
- world
spread_id: spread-1
spread_name: 一張
allow_reversed: false
observe_seconds: 90
spread_slots:
- 1 / 指引 / 50 / 44 / 0
spread_ratio: 2
card_width_pct: 24
---

# 一日一牌

[一日一牌](../../../儀式/日常練習/日課/一日一牌.md) · 示範資料

## 意圖

今天想留意自己最先看見的圖像。

## 執行紀錄

完成放鬆後抽一張牌。這次將觀想時間改成 90 秒。

## 抽牌結果

| 順序 | 牌位 | 卡牌 | 方向 | 牌身分 |
|---:|---|---|---|---|
| 1 | 指引 | [星星](../../../牌組/偉特塔羅/大阿卡納/17-星星.md) | 正位 | star |

## 當下感受

先注意到水流，再注意到天空。

## 後續回顧

### 2026-12-26 20:00

傍晚散步時又注意到河面上的反光。

## 執行快照

| 步驟 | 秒數 | 觀察 |
|---|---:|---|
| 坐好 | 30 | 調整坐姿 |
| 看這張牌 | 90 | 留意水流 |
```

牌組名稱、牌池、牌陣座標都是當次快照。日後修改牌組或規則，舊日誌不變。

### 日誌：抽牌中（新增範例）

第一張已翻開，另外兩張還沒。App 此時關掉，重開後可從這裡接續。

```markdown
---
schema: 1
kind: entry
id: 0b0f3c52-6a0e-4c53-9d0c-5f7f2f1f8a11
title: 晚間三牌
started_at: '2026-12-27T21:10:00+08:00'
ritual_id: ritual-1
status: in_progress
deck_id: rws
deck_name: 偉特塔羅
rule_id: enabled
spread_id: spread-2
spread_name: 過去・現在・未來
allow_reversed: true
revealed_slots:
- 1
spread_slots:
- 1 / 過去 / 21 / 44 / 0
- 2 / 現在 / 50 / 44 / 0
- 3 / 未來 / 79 / 44 / 0
# eligible_keys 等快照欄位略
---

# 晚間三牌

## 抽牌結果

| 順序 | 牌位 | 卡牌 | 方向 | 牌身分 |
|---:|---|---|---|---|
| 1 | 過去 | [力量](../../../牌組/偉特塔羅/大阿卡納/08-力量.md) | 逆位 | strength |
| 2 | 現在 | 牌背 |  |  |
| 3 | 未來 | 牌背 |  |  |

<!-- lunaria-hidden [{"slot":2,"card_key":"star","reversed":false},{"slot":3,"card_key":"hermit","reversed":true}] -->
```

翻牌時，結果從註解移進表格。註解只防誤看，看原始碼仍讀得到。

### 儀式

`儀式/日常練習/日課/一日一牌.md`（節錄）

```markdown
---
schema: 1
kind: ritual
id: daily-card
title: 一日一牌
series_id: daily
deck_id: rws        # 新增：綁定的牌組
---

# 一日一牌

早上用一張牌開始

## 1. 坐好

<!-- lunaria-step {"kind":"text","action":"rest"} -->

文字引導

把手機放遠一點，找個舒服的姿勢坐好。

## 4. 抽一張牌

[大阿卡納](../../../選牌規則/大阿卡納.md) · [一張](../../../牌陣/一張.md) · 僅正位

<!-- lunaria-step {"kind":"tarot","action":"deal","rule_id":"major-arcana","spread_id":"spread-1","allow_reversed":false} -->

塔羅抽牌

想著今天，抽一張牌。先不查牌義。

## 5. 看這張牌

<!-- lunaria-step {"kind":"timer","seconds":120,"action":"card","limit":true,"art":true} -->

倒數計時 · 120 秒

找出三個你原本沒注意到的小地方。
```

每個 H2 是一步，註解放機器參數。手寫步驟沒有註解時，當作文字步驟、手動前進。

#### 儀式與牌組

有抽牌步驟的儀式用 `deck_id` 綁定牌組，每個儀式最多抽一次牌。

- **不可覆寫**：偏好和本次設定都不能換牌組。規則、牌陣、逆位和秒數仍可覆寫。
- **逆位預設**：牌組可寫 `allow_reversed`，儀式與偏好都沒指定時採用。只是預設，仍可覆寫。
- **想用別副牌**：複製儀式再改綁，兩者各有自己的 `id`。
- **沒有 `deck_id`**：開始時才選牌組。內建的「塔羅抽牌」用這個方式保留自由抽牌。
- **牌組不見了**：儀式不能開始，要先重新綁定。刪除牌組前會列出綁定它的儀式。
- **開始前檢查**：規則要求的牌缺少、停用或重複，或可抽的牌少於牌位，都會列出並擋下。

### 儀式與講解動畫

步驟的 `action` 指定講解動畫。動畫存成 `動畫/` 裡的 JSON，因為內容只有座標和時間，不適合用 Markdown。Vault 沒有該檔案或檔案有誤時，改用 App 內建的版本。

| `action` | 動畫內容 | 額外參數 |
|---|---|---|
| `rest`、`scan` | 放鬆、金光由腳到頭掃描 | |
| `breathing` | 盤坐呼吸，與計時同步 | |
| `cross` | 卡巴拉十字的手位與光軸 | |
| `star` | 五芒星筆順、步法、轉向羅盤 | `direction` |
| `hex` | 六芒星兩個三角形的筆順、步法、轉向 | `direction` |
| `angel` | 四方大天使依序出現 | |
| `arms`、`lvx`、`light` | INRI、LVX、IAO 的姿勢與降光 | |
| `axis`、`fade` | 中柱光球逐一點亮、淡出 | `axis` 用 `point` |
| `lr`、`fb`、`spiral` | 光體左右、前後、螺旋循環 | |
| `deal`、`card`、`ink` | 抽牌、凝視牌面、寫日誌的小動畫 | |
| `off` | 不顯示 | |

方位和中柱位置寫在步驟參數，不從標題判斷，所以標題可以隨意改：

```markdown
## 5. 五芒星 · 南 · Adonai

<!-- lunaria-step {"kind":"star","action":"star","direction":"south"} -->
```

- `direction`：`east`、`south`、`west`、`north`。
- `point`：`crown`、`neck`、`solar`、`pelvis`、`feet`。沒有指定時依序示範全部。
- 舊檔沒有參數時，先從標題或原本的 `hex` 編號判斷方位。判斷不出來就提示補上。

`動畫/五芒星.json`（節錄）：

```json
{
  "schema": 1,
  "kind": "motion",
  "id": "star",
  "seconds": 19,
  "param": "direction",
  "variants": {
    "south": { "name": "南", "next": "西", "word": "Adonai", "turn": [78, 97] }
  },
  "captions": [
    { "at": 9, "text": "從左下起筆，跟著光點描繪" }
  ],
  "layers": [
    { "type": "trace", "time": [0, 46], "x": 189, "y": 133, "draw": [9, 43], "color": "blue",
      "shapes": [[[-57, 65], [0, -72], [57, 65]]] },
    { "type": "text", "time": [46, 78], "x": 167, "y": 26, "text": "{word}" }
  ]
}
```

- `variants`：每個參數值的差異，`{名稱}` 可在文字和設定中引用。
- `captions`：動畫下方的說明文字。
- `layers`：由下往上疊的元件，座標以 600 × 280 的畫布為準。時間一律是進度百分比。
- 會移動的值寫成 `{"from": …, "moves": [{"time": [a, b], "to": …}]}`。
- 文字、時間、位置、筆順可以自由改。人物、羅盤和大天使是內建元件。

播放行為：可暫停、拖曳進度、重播；計時暫停時動畫也停；系統開啟「減少動態效果」時預設不播放。

### 觀想提示

講解動畫說明「怎麼做」，觀想提示說明「想什麼」。提示寫在儀式的步驟裡，不寫在動畫裡，因為同一個動畫用在不同儀式時，要想的內容可能不同。

```markdown
## 1. 冥想放空

<!-- lunaria-step {"kind":"breath","seconds":600,"action":"breathing"} -->

讓呼吸自然流動。

### 觀想提示

- 0:00 感受身體與地面接觸的地方
- 1:00 念頭浮現時，輕輕把注意力帶回呼吸
- 50% 留意呼吸之間的停頓
- -0:30 慢慢感覺手指和腳趾，準備結束
```

- **時間**：依步驟的時間走，跟動畫循環無關。`1:00` 從步驟開始算，`-0:30` 從結束往回算，`50%` 隨總長縮放。
- **沒有計時的步驟**：只用從開始算的時間，最後一則停留到按下一步。
- **不寫時間**：整個步驟都顯示。
- **暫停**：計時暫停時，提示也停。
- **配合抽到的牌**：卡牌筆記可加「觀想」段落，看牌的步驟會一併顯示。
- **設定**：新增偏好 `show_prompts`、`prompt_bell`。閉眼時可用提示音得知有新提示。
- **語音朗讀**：先不做，格式不需為此改動。

### 卡牌

`牌組/偉特塔羅/大阿卡納/08-力量.md`

```markdown
---
schema: 1
kind: card
id: rws-strength
title: 力量
deck_id: rws
card_key: strength
deck_order: 8
arcana: major
enabled: true
---

# 力量

[偉特塔羅](../偉特塔羅.md) · 大阿卡納

![力量](../牌圖/08-力量.webp)

## 正位

以耐心和溫柔安撫本能

## 逆位

自我懷疑消耗了勇氣

## 我的筆記
```

`card_key` 是跨牌組的牌身分，選牌規則用它找牌。有些牌組的力量排在第 11 張，但 `card_key` 同樣是 `strength`。

### 牌陣

`牌陣/二選一牌陣.md`

```markdown
---
schema: 1
kind: spread
id: spread-6
title: 二選一牌陣
aspect_ratio: 1.8
card_width_pct: 13
guide: choice        # 新增，選填：牌位之間的連線圖
---

# 二選一牌陣

| 順序 | 牌位 | X | Y | 角度 |
|---:|---|---:|---:|---:|
| 1 | 主牌 | 50 | 78 | 0 |
| 2 | A 近期 | 30 | 50 | 0 |
| 3 | B 近期 | 70 | 50 | 0 |
| 4 | A 遠期 | 10 | 22 | 0 |
| 5 | B 遠期 | 90 | 22 | 0 |
```

### 選牌規則

`選牌規則/大阿卡納.md`（節錄）

```markdown
---
schema: 1
kind: rule
id: major-arcana
title: 大阿卡納
include_keys:
- fool
- magician
# …其餘略
- world
---

# 大阿卡納

以標準牌身分比對已啟用的大阿卡納。每個身分都應恰好對應一張牌。
```

### 設定

每層一篇，只寫要覆寫的欄位。牌組不在這裡設定，由儀式綁定。優先順序是本次 → 個別儀式 → 系列 → 全域 → 儀式步驟 → 牌組（只有逆位）→ 流程內建。

```markdown
---
schema: 1
kind: preference
id: preference-1
title: 全域偏好
scope: global
target_id: all
animate: true
details: true
bell: false
show_clock: true      # 新增
auto_advance: false   # 新增
---
```

```markdown
---
schema: 1
kind: preference
id: preference-3
title: 一日一牌 偏好
scope: ritual
target_id: daily-card
observe_seconds: 60
relax_seconds: 60     # 新增
---
```

冥想儀式另有新增欄位 `meditate_seconds`。

讀到舊 Vault 時，偏好裡的 `deck_id` 只當作選牌組時的預選。

## 內容包

內容包是一個獨立維護的資料夾，通常是另一個 git repo。它可以匯入 Vault，之後也能更新已匯入的內容，不覆蓋使用者的修改。

舊站資料的遷移是另一件事，見第 6 階段。

### 來源格式

```text
example-lessons/
├─ lunaria-pack.json
├─ 儀式/範例課程/日課/晨間.md
├─ 牌組/範例牌組/                 # 牌組、卡牌與牌圖
└─ 選牌規則/範例牌池.md
```

```json
{
  "schema": 1,
  "id": "example-lessons",
  "title": "範例課程",
  "version": "1.2.0",
  "requires": [{ "kind": "deck", "id": "rws" }, { "kind": "spread", "id": "spread-1" }]
}
```

- 筆記格式與 Vault 相同，資料夾結構就是匯入後的位置。
- `id` 發布後不能改。更新、日誌和偏好都靠它對應。新內容的 `id` 加上內容包名稱，避免相撞。
- `version` 只供顯示。有沒有更新看檔案內容，所以改完不升版也能匯入。
- `requires` 列出內容包以外需要的物件，可加 `title` 作為顯示名稱。Vault 缺少時提醒，但仍可匯入。
- 可收儀式、選牌規則、牌陣、牌組和卡牌，其他種類略過並在預覽列出。日誌與偏好屬於使用者，永遠不收。
- 圖片只收筆記引用的，不必另外列出。找不到的圖片會提醒，但仍可匯入。
- 圖片的身分是來源內的路徑，發布後改名等於換一張圖。
- 根目錄的 README 等沒有 `kind` 的檔案會略過。

### 來源位置

第一版只讀本機資料夾：使用者自己 `git pull`，再到 App 按「檢查更新」。App 不連網，也不必保管私人 repo 的憑證。

### 匯入紀錄

```text
Lunaria-Vault/.lunaria/packs/example-lessons/
├─ installed.json      # 名稱、版本、匯入過的 kind + id；圖片另記位置與雜湊
└─ base/               # 上次匯入的原文，每篇筆記一份
```

- `base/` 用來分辨是誰改了內容，也留給日後的三方合併。
- 紀錄放在 Vault，換電腦也能接著更新。來源資料夾的路徑因電腦而異，放 App 的 `config.json`。

### 更新規則

以 `kind + id` 找到 Vault 裡的檔案，所以使用者改名或搬移後仍能更新。比較三份內容：上次匯入（base）、來源、Vault。由上往下，符合第一條就停：

| 狀況 | 處理 |
|---|---|
| Vault 與來源相同 | 不動檔案，只更新紀錄 |
| 沒有 base，Vault 也沒有 | 新增 |
| 沒有 base，Vault 已有同 ID 但內容不同 | 衝突 |
| 使用者已刪除 | 不加回來，可手動選擇還原 |
| 來源已移除 | 沒改過，也沒有日誌、儀式或偏好使用：移到 `.trash`；否則保留，不再追蹤 |
| 只有來源改過 | 更新 |
| 只有使用者改過 | 保留 |
| 兩邊都改過 | 衝突 |

- **衝突**：逐項選「保留我的」或「採用新版」，預設保留。採用新版時，舊內容先移到 `.trash`。
- **保留我的**：base 仍更新為這次的來源，來源再次改動前不會重問。
- **接管既有內容**：Vault 原本就有相同內容時，第一條規則會直接納入追蹤，不必刪掉重匯。
- **路徑被占用**：新增時若同路徑已有別的檔案，檔名加編號。
- **圖片**：同一張表，以路徑對應，以雜湊代替 base。同路徑已有別的圖時算衝突，不加編號，否則連結會指到別張圖。
- **搬過的牌組**：依筆記現在的位置換算圖片位置，新圖才會放對地方。單獨搬走圖片則視為刪除。
- **刪除過的牌組**：來源之後加的新牌與新圖也不自動加入。
- **移除牌組**：有日誌、儀式、改過的牌或自己加的牌時，整副保留，不拆散。圖片要等沒有筆記引用才移除。
- **搬移的代價**：Obsidian 搬移檔案時會改寫相對連結，這會算成使用者的修改。
- **自訂的建議做法**：秒數等用偏好覆寫，流程用複製儀式。兩者都不碰匯入的檔案，不會衝突。

### 套用

1. **檢查**：只讀不寫，產生變更清單。
2. **預覽**：分成新增、更新、衝突、移除，衝突顯示差異，圖片並列比較。整副牌太長時收合。
3. **套用**：先寫 Vault 檔案，再寫 `base/` 和 `installed.json`。檔案在預覽後又被改過就跳過並回報。

中途失敗時重跑即可：已寫入的檔案與來源相同，會套用第一條規則。

來源視為不可信：不跟隨符號連結，限制檔案大小，略過 `.` 開頭的項目。來源內 ID 重複、筆記無法解析、圖片內容不符或 `schema` 較新時，整包不匯入並列出原因。

### 程式

- `internal/pack/`：讀取來源、產生變更清單、套用。不依賴 Wails。
- `lunavault`：以原文寫入物件，沿用既有的版本核對；另提供 `.lunaria/` 的讀寫。
- `internal/desktop`：選資料夾、檢查、套用。
- 畫面：「設定」的「內容包」區塊，有匯入、檢查更新和預覽。

測試逐條涵蓋更新規則，另測中途失敗後重跑、搬移後更新，以及預覽後檔案被改。

### 之後再做

- 逐行三方合併，與第 5 階段共用 `lunavault/merge`。
- 講解動畫。目前同一個 `action` 全 Vault 共用一份，內容包自帶會影響其他儀式。
- 從 zip 或網址匯入。
- 移除整個內容包。

## Package 切分

```text
lunaria/
├─ main.go               # 只做組裝
├─ lunavault/            # 不依賴 Wails，可單獨測試或給 CLI 用
│  ├─ *.go               # 開啟、掃描、索引、各 kind 讀寫、監看、回收區
│  └─ merge/             # 三方合併
├─ motion/               # 動畫 JSON 的讀取、檢查與內建版本備援
├─ util/
│  ├─ mdnote/            # 無損 Markdown：frontmatter、區塊、表格的局部替換
│  └─ safefs/            # 限制路徑、原子寫入
├─ internal/
│  ├─ practice/          # 設定繼承、選牌規則、抽牌、執行狀態
│  ├─ importer/          # 舊站資料包 → Vault
│  ├─ pack/              # 內容包的匯入與更新
│  └─ desktop/           # Wails service，薄轉接層
├─ starter/              # 內嵌的初始 Vault
├─ scripts/              # 測試腳本
└─ frontend/             # Vue + 自動產生的 TS bindings
```

依賴方向是 `desktop → practice / importer / pack → lunavault`，`desktop` 也可直接用 `lunavault`。`motion` 只用標準函式庫，`lunavault` 掃描時用它找出 Vault 內的動畫。`util` 放與 Lunaria 無關的共用套件，不依賴其他套件。測試會檢查 `lunavault` 沒有 import Wails 或 `internal`。

## 關鍵做法

- **無損寫回**：YAML 套件只用來讀。寫入時依原文範圍替換，未知欄位、註解、順序和自由段落都保留。
- **安全寫入**：用 `os.Root` 擋路徑穿越和符號連結逃逸。寫入先到暫存檔，刷新後核對版本，再替換原檔。
- **抽牌**：在 Go 端用 `crypto/rand` 抽，先寫入 `in_progress` 才回傳前端。未翻開的牌只回傳牌背，每次翻牌都等存檔成功。
- **牌圖**：由 Wails 的 asset handler 從 Vault 讀取，不走 base64。
- **講解動畫**：繪圖元件放在 `frontend/src/motion/`，由動畫 JSON 組合。同一個進度永遠畫出同一張圖。
- **進度**：開始練習時就建立日誌，換步驟、暫停和固定間隔都會存檔。目前步驟記在 `current_step`，結束後移除。
- **月相**：沿用前端的 astronomy 函式庫，算好後交給 Go 寫入。
- **索引**：啟動掃描加記憶體索引，先不用 SQLite。

## 測試

先以 Linux 為主，每次修改都跑。

| 層 | 做法 | 測什麼 |
|---|---|---|
| 核心 | Go 測試 | `lunavault`、`practice` |
| 畫面流程 | Wails server 模式 + Playwright | 操作完整流程，檢查寫出的 Markdown |
| 講解動畫 | 轉換時與現有網站逐張比對；之後測試每個動畫都能播放 | 姿勢、方位、筆順和說明文字 |
| 原生視窗 | Linux 版 App（WebKitGTK）+ Xvfb，操作並截圖 | 啟動、WebKit 畫面、選資料夾、關閉後接續 |
| Mac 編譯 | 用 `purego` 從 Linux 產生 Mac 執行檔 | 提早發現 Mac 編譯錯誤 |

Linux 版只用於測試，不發行。

WebKitGTK 和 Mac 的 WKWebView 是同系列引擎，但不完全相同。以下項目 Linux 測不到，打包前要在 macOS 上驗證：

- Mac 的檔案對話框與資料夾權限
- 選單、快捷鍵、睡眠喚醒
- 字型與 WKWebView 的畫面差異
- `.app` 與 DMG 的安裝和啟動

## 階段

每個階段一個 PR。

| 階段 | 內容 | 完成條件 |
|---|---|---|
| 1. lunavault 核心（完成） | 解析、索引、局部寫回、原子寫入 | 範例 Vault 讀入後原樣寫回，內容完全一致；改心情不動其他段落 |
| 2. 桌面骨架（完成） | Wails + Vue、選擇或建立 Vault、首頁、瀏覽；測試流程一併建好 | Linux 測試版能開啟範例 Vault，牌圖離線可讀；Mac 版可編譯 |
| 3. 練習主流程（完成） | 準備、引導、計時、動畫、觀想提示、抽牌翻牌、日誌、回顧 | 中途關閉 App 後可接續 |
| 4. 管理與統計（完成） | 編輯牌組、牌陣、規則、儀式、偏好；月曆、搜尋、統計 | 對齊現有網站功能 |
| 5. 外部修改（暫緩） | 監看 Obsidian 改動、合併、衝突副本、回收區 | 通過設計稿的改名、搬移、衝突案例 |
| 6. 遷移（暫緩） | 舊站匯出器、App 匯入器、比對報告 | 重複匯入不會新增重複資料；儀式依舊站設定綁好牌組 |
| 7. 打包（暫緩） | `.app` 與 DMG、macOS 驗證 | Mac 能安裝並開啟，上述 macOS 項目通過 |
| 8. 內容包（完成） | 匯入與更新、變更預覽、衝突選擇 | 來源更新後能帶進 Vault，使用者改過的內容不被覆蓋；重複匯入沒有變更 |

簽章和公證需要 Apple Developer 憑證，先不含。

## 待確認

- [ ] 打包前的 macOS 驗證用哪一台？不影響前面的階段。
- [ ] 舊站資料何時遷移？預設第 6 階段，也可提前到第 3 階段之後，或不做。
- [ ] 舊站能否更新？匯出器必須在原網址執行；不能更新的話，改成在瀏覽器 console 貼上腳本。
