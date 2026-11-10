# 聲明格式參考

聯邦倉庫裡有兩種聲明文件：根目錄的 `cclan.toml` 描述聯邦、公地、共享節點與對等節點；`cities/<名稱>.toml` 每個文件是一座城邦，也就是一張 zuzalu.ink 的申請。兩者都是 TOML，頂層寫 `version = 2`，日期寫成字串（`"2027-01-10"`），未知的鍵一律視為錯誤並提示最接近的正確鍵名，所有錯誤都帶文件與行號。完整的可運行範例在 `examples/zuzalu/`。

## 從版本 1 遷移

版本 1 把城邦描述成 AT Protocol 的 PDS（`[identity]`、`[blocks.pds]`、`[blocks.plc]`、城邦的 `[blocks.portal]`）。版本 2 的城邦住在 sibian-os 節點上：刪掉這些表，`summary` 改名 `about`，`locales` 改成一個 `lang`，再為城邦加上 `[hosting]`。`cclan check` 會逐一指出要改的地方。

## cclan.toml

### [federation]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `name` | 字串 | 必填 | 聯邦名稱，也是 clan 的 `meta.name` 與公地機器名稱的前綴 |
| `display` | 字串 | `name` | 顯示名稱 |
| `domain` | 字串 | 必填 | 下單臺的網域，也是城邦子網域的父網域：`<城>.<domain>` |
| `infra_domain` | 字串 | `infra.<domain>` | clan 的 `meta.domain`，機器的名稱是 `<機器 ID>.<infra_domain>` |
| `summary` | 字串 | 空 | 一句話介紹 |
| `acme_email` | 字串 | `hostmaster@<domain>` | Caddy 申請證書的帳號郵箱 |
| `reserved` | 字串列表 | 空 | 任何城邦都不能用作子網域的名稱；也寫進每個節點的 `reserved.txt`，短名同樣不能用 |
| `blocked` | 字串列表 | 空 | 身份號或帳號（16 位十六進位），每個節點的 `blocked.txt`：這些人的園地關閉 |

### [sibian]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `input` | 字串 | `sibian-os` | 聯邦 flake 裡提供 sibian-os 原始碼的輸入名稱 |
| `npm_deps_hash` | SRI 雜湊 | 空 | sibian-os 的 npm 依賴雜湊（`fetchNpmDeps`）；沒寫時第一次構建會失敗並印出正確的值。sibian-os 改了 `package-lock.json` 就要更新 |
| `checkout` | 路徑 | 空 | 本機的 sibian-os 檢出（可用 `~`，相對路徑相對於倉庫）；`cclan status` 用它算出應有的程式碼指紋，`cclan audit` 跑其中的 `audit.py`。也可以用環境變數 `CCLAN_SIBIAN` |

### [witness]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `quorum` | 整數 | 1 | 每個節點的每個檢查點要求幾份其他節點的連署；節點不夠時取能有的最大值 |

每個節點自動見證其他每個節點與每個對等節點，並把它們列為自己的見證人，不需要另外配置。

### [secrets]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `store` | `age` 或 `sops` | `age` | clan vars 的秘密後端；只有 age 後端的接收者由 CClan 自動管理 |

### [[operators]]

至少一個。操作員擁有所有機器的 root SSH 權限，也能解密所有秘密。

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `name` | 字串 | 必填 | 名稱，在同一張表內唯一 |
| `ssh` | SSH 公鑰 | 必填 | 登入用的公鑰；未填 `age` 時也是 age 接收者，此時只接受 ssh-ed25519 或 ssh-rsa |
| `age` | age 接收者 | 空 | 選填，例如硬體金鑰的接收者 |
| `email` | 字串 | 空 | 聯絡方式 |

### [commons]

`[commons.machines.<名稱>]` 聲明公地的機器（鍵見下文「機器」），clan 名稱是 `<聯邦名稱>-<機器名稱>`。`[commons.blocks.*]` 聲明公地的服務：

| 塊 | 鍵 | 說明 |
| --- | --- | --- |
| `portal` | `machine`、`hostname`（預設聯邦網域）、`root`、`redirect`、`api` | 聯邦的入口：`root` 是倉庫裡的靜態站目錄（例如下單向導），兩者都不填時生成城邦目錄頁；總是發布 `/.well-known/cclan/registry.json`（允許跨域）；`api` 是一個 app 塊的名稱，`/api/*` 轉給它（訂單後端） |
| `backup` | `machine`、`start_at`（預設 `*-*-* 03:00:00`） | borgbackup 金庫；每個節點的 hub-data 每晚備份到這裡 |
| `monitoring` | `machine`、`grafana`（預設 true） | clan 的監控服務端 |
| `mesh` | `controllers`、`port`（預設 51820） | WireGuard mesh；啟用後備份走私有網絡 |
| `app.<名稱>` | 見下文「app 塊」 | 公地自己的容器服務 |

### [nodes.\<名稱\>]

一個共享節點：在公地的一臺機器上跑 `serve.py`，承載多個城邦，每座城在自己的網域上。

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `machine` | 字串 | 節點名稱 | 公地的哪臺機器；必須有公網地址；一臺機器只能有一個節點 |
| `domain` | 網域 | `<名稱>.<聯邦網域>` | 節點自己的網域，是門口（`base.txt`） |
| `region` | 字串 | 空 | zuzalu.ink 的機房代號；`cclan city new --region` 按它放置 |
| `capacity` | 整數 | 0（不限） | 最多放幾座城 |
| `home` | 城邦名稱 | 空 | 這臺伺服器歸哪座城：建城後城號寫進 `home.txt`，沒有城的人打開節點網域就落在這座城。sibian-os 只讓這座城的居民在這臺伺服器上發布園地與代碼網站、佔用短名（`server/city.py` 的 `hosts_home`），同一節點上的其他城沒有這三樣，`cclan check` 會逐城提醒 |
| 共同的鍵 | | | 見下文「節點的共同鍵」 |

### [peers.\<名稱\>]

不在本倉庫管理的 sibian 節點。`cclan peer add <url> --write` 從它的 `/log/key` 寫出這三個鍵，並印出對方運營者要加進 `tlog/watch.json` 的幾行。

| 鍵 | 類型 | 說明 |
| --- | --- | --- |
| `url` | https 地址 | 節點的地址 |
| `log` | vkey | 日誌的驗證鑰匙，`<origin>+<id>+<key>` |
| `witness` | vkey | 它當見證人用的鑰匙 |

## cities/\<名稱\>.toml

文件名就是子網域：3 到 30 個小寫字母、數字與單個連字號，頭尾不能是連字號，與 zuzalu.ink 的規則相同；不能與 `reserved`、節點名稱或其他城邦衝突。

### [city]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `name` | 字串 | 文件名 | 必須與文件名一致 |
| `display` | 字串 | `name` | 社區名稱，例如 Zuzalu Tokyo |
| `about` | 字串 | 空 | 一句話介紹 |
| `lang` | 語言標籤 | `en` | 社區的主要語言 |
| `domain` | 網域 | `<name>.<聯邦網域>` | 城邦的地址；可以是自己的網域 |
| `aliases` | 網域列表 | 空 | 也能打開這座城的網域，Caddy 同樣服務並自動申請證書 |
| `kind` | `permanent` 或 `popup` | `permanent` | 常設或快閃 |
| `status` | `active` 或 `archived` | `active` | 歸檔後網域離開節點，獨立城邦的機器離開 inventory |
| `timezone` | IANA 時區 | `UTC` | 機器的時區，也是開放窗口的計算基準 |
| `location` | 字串 | 空 | 所在地 |
| `plan` | `gathering`、`village`、`minimal`、`custom` | `gathering` | 部署方案；給了 `apps` 時由它推算 |
| `apps` | 應用列表 | 方案的應用 | 可選應用（見下表）；自帶的與規劃中的不能列 |
| `founders` | 身份號列表 | 空 | 能在節點上建這座城的人（`founders.txt`）；城號記下後自動從節點上撤下 |
| `id` | 城號 | 空 | 城邦建立後由 `cclan city found` 寫入 |
| `order` | 字串 | 空 | zuzalu.ink 的訂單號，進度頁憑它找到城邦 |
| `contact` | 字串 | 空 | 主理人的郵箱或 Telegram；只留在倉庫裡，不進 registry |
| `note` | 字串 | 空 | 備註 |

可選應用（zuzalu.ink 的 `catalog.js`）：`garden` 園地、`events` 活動、`curate` 策展、`live` 現場、`tape` 錄製、`archive` 檔案館、`echo` 回聲、`sola` Social Layer、`friends` 友人、`local` 在地傳輸、`aide` 助手。自帶：身份、護照、大使館、市政廳、日誌、集市。規劃中：`pay`、`booking`。

住在共享節點上、又不是節點 `home` 的城，選了 `garden` 也發布不了園地：一臺 sibian-os 伺服器只替它所歸的那座城存園地。`cclan check` 對這樣的城給出提醒（不算錯誤）；要園地，就讓它成為節點的 `home`，或給它獨立節點。

### [city.window]

只有快閃城市有，必須同時有 `opens` 與 `closes`（日期字串），關閉日不能早於開放日。也可以寫成行內表 `window = { opens = "...", closes = "..." }`。

### [hosting]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `mode` | `shared` 或 `dedicated` | `shared` | 共享節點，或自己的節點 |
| `node` | 節點名稱 | 必填（共享時） | 住在 `cclan.toml` 的哪個節點上 |
| `region` | 字串 | 節點的 region | 申請時選的機房 |

### [[stewards]]

鍵與 `[[operators]]` 相同。管家只擁有本城邦機器的 root SSH 權限，只能解密本城邦機器的秘密；共享城邦沒有自己的機器，管家在那裡沒有作用。

### [machines.\<名稱\>]（獨立城邦）

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `host` | IP 或網域 | 空 | 公開地址；節點必須有 |
| `ipv6` | IPv6 位址 | 空 | 另外寫入 AAAA 記錄 |
| `user` | 字串 | `root` | 部署用的 SSH 使用者 |
| `port` | 整數 | 22 | SSH 端口 |
| `system` | `x86_64-linux` 或 `aarch64-linux` | `x86_64-linux` | nixos-facter 回報之前使用的平臺 |
| `provider`、`region` | 字串 | 空 | 變成 `provider-*`、`region-*` 標籤 |
| `disk` | 路徑 | 空 | 安裝目標磁碟，`cclan up --install` 需要它 |
| `build_host` | SSH 地址 | 空 | 在別的機器上構建 |
| `tags` | 字串列表 | 空 | 額外的 clan 標籤；`cclan`、`city-`、`node-`、`region-`、`provider-` 開頭的保留 |

機器的 clan 名稱是 `<城邦>-<機器>`，例如 `chiangmai-node`，不超過 63 個字元。公地的機器鍵相同。

### [node]（獨立城邦）

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `machine` | 字串 | 唯一的機器 | 跑節點的機器 |
| 共同的鍵 | | | 見下文 |

獨立節點的網域就是城邦的網域，沒有 `base.txt`；城號記下後寫進 `home.txt`。

### 節點的共同鍵

`[nodes.<名稱>]` 與 `[node]` 都接受：

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `log_origin` | 字串 | `<網域>/log` | 透明日誌的來源；節點第一次啟動後永遠不變。搬入既有節點時寫它原來的來源 |
| `ai` | 列表 | 空 | 誰能用節點自己的 AI 鑰匙（`ai.txt`）：`*`、身份號或帳號；需要 `keys` 裡有 `deepseek` 或 `openrouter` |
| `stt` | 列表 | 空 | 誰能用節點自己的轉寫鑰匙（`stt.txt`）；需要 `soniox` |
| `keys` | 列表 | 空 | 節點自己的 API 鑰匙：`deepseek`、`openrouter`、`soniox`；第一次 `clan vars generate` 時詢問一次、加密保存。城邦通常在大使館配自己的鑰匙，這裡只是替沒配的城墊著 |
| `pages` | https 源 | 空 | 放代碼網站的網域（`pages.txt`），DNS 也會列出它 |
| `env` | 表 | 空 | `serve.py` 的 `SIBIAN_*` 設定，例如 `SIBIAN_QUOTA`；`SIBIAN_SITE`、`SIBIAN_LOG_ORIGIN`、`SIBIAN_IROH_RELAY` 由 CClan 設定 |
| `import` | SSH 地址 | 空 | 既有節點的位置，`cclan node import` 從這裡搬 hub-data |

### app 塊

`[blocks.app.<名稱>]`（城邦）或 `[commons.blocks.app.<名稱>]`（公地）運行任何 OCI 映像，例如 zuzalu.ink 的訂單後端或一個 Telegram bot。

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `image` | 字串 | 必填 | 映像 |
| `machine` | 字串 | 唯一的機器 | 承載的機器 |
| `port` | 整數 | 無 | 主機網路上的端口；設了 `hostname` 時必填；不能用節點佔的 8000 與 3340 |
| `hostname` | 網域 | 空 | 公開主機名，由 Caddy 代理 |
| `health` | 路徑 | `/` | `cclan status` 探測的路徑 |
| `env` | 表 | 空 | 明文環境變數 |
| `secrets` | 字串列表 | 空 | clan vars 生成的 32 字節隨機十六進位值 |
| `prompts` | 字串列表 | 空 | 第一次 `clan vars generate` 時詢問一次的外部憑據 |
| `volumes` | 字串列表 | 空 | 需要持久化並備份的容器內路徑 |
| `postgres` | 布林 | false | 建立本機資料庫並注入 `DATABASE_URL`，備份前自動 dump |
| `postgres_scheme` | 字串 | `postgresql` | `DATABASE_URL` 的協議 |
| `cmd` | 字串列表 | 映像預設 | 覆寫容器命令 |

## 生成的文件

`cclan gen --write` 寫出三個文件，與聲明一起提交，內容是確定性的：

- `cclan/clan.json`：clan 模組，由 `clan.nix` 匯入。每個節點的設定就是它的 hub-data 該有的樣子：`base`、`home`、`founders`、`reserved`、`witnesses`、`quorum`、`watch`、`hosts`。
- `cclan/registry.json`：聯邦的公開目錄，與入口頁發布的相同。`reserved`（聯邦的保留名，加上聯邦名稱與 CClan 自己保留的 `all`、`cclan`、`commons`、`darwin`、`nixos`）與 `taken`（城邦與共享節點的名稱）給 `/api/check`，它拒絕的正是 `cclan city new` 會拒絕的；每座城有 `stage`（`approved`、`deploying`、`ready`、`live`、`archived`）與 `order`，給進度頁；`nodes` 與 `peers` 帶著日誌鑰匙，任何人都能審計。
- `cclan/dns.txt`：每個公開名稱該指向哪裡：城邦網域與別名指向它所在節點的機器。

編譯器還讀兩樣 clan 自己放在倉庫裡的東西：`vars/per-machine/<機器>/sibian-log/{log,witness}.vkey/value`（節點的日誌鑰匙）與 `inventory.json` 的 `installedAt`（機器是否已安裝，決定 stage）。`cclan check` 在三個文件與聲明不同步時以非零碼退出。

## 錯誤與提醒

`cclan check` 把發現的事分兩種。**錯誤**讓聲明無效：表格裡每一行是「文件:行號、問題」，以 1 退出，任何會改變東西的命令也拒絕執行。**提醒**不擋部署，但主理人或操作員該在城開張前知道：進入 sunset 的快閃城市、還沒有日誌鑰匙的新節點，以及 sibian-os 會在節點上拒絕的事（例如上面說的共享節點上的園地）。提醒印在標準錯誤上，以 `warn:` 開頭；`cclan check --json` 把它們分別放在 `sunset`、`pending` 與 `warnings` 欄位裡。
