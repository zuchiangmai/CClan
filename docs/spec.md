# 聲明格式參考

聯邦倉庫裡有兩種聲明文件：根目錄的 `cclan.toml` 描述聯邦、公地與共享節點；`cities/<名稱>.toml` 每個文件是一座城邦，也就是一張 zuzalu.ink 的申請。兩者都是 TOML，頂層寫 `version = 3`，日期寫成字串（`"2027-01-10"`），未知的鍵一律視為錯誤並提示最接近的正確鍵名，所有錯誤都帶文件與行號。完整的可運行範例在 `examples/zuzalu/`。

版本 3 以 [Zu 協議](https://github.com/zuchiangmai/zu) 為依據、以 pol V0.3 為實作：每座城是一個 pol host 程序（pol 一個程序只跑一座城），有自己的城邦 DID（did:zu，登記在 did:zu 目錄）、自己的網域、資料目錄、端口與 iroh 中繼。一臺機器可以跑很多座城；城的 API 鑰匙由 clan vars 詢問並加密保存，城自己的鑰匙由 host 第一次啟動時在自己的狀態目錄裡生成，從不經過倉庫。

## 從版本 2 遷移

版本 2 部署的是 V0.2（sibian-os）的 `serve.py` 節點。遷移時：`[sibian]` 改名 `[pol]`；刪掉 `[witness]`、`[peers]` 與 `federation.blocked`；節點表只留 `machine`、`region`、`capacity`（`domain`、`home`、`log_origin`、`ai`、`stt`、`keys`、`pages`、`env`、`import` 都已沒有對應）；城邦的 `founders` 換成 `coordinators`（主理人的 did:zu），`id`（64 位十六進位城號）換成 `did`（由 `cclan city found` 記下）；需要 AI 或轉寫的城，用 `services` 列出服務，鑰匙交給 clan vars。`cclan check` 會逐一指出要改的地方。V0.2 的城的歷史資料由 pol 的 `upgrade` 列讀取，不由 cclan 搬運。

## 從版本 1 遷移

版本 1 把城邦描述成 AT Protocol 的 PDS（`[identity]`、`[blocks.pds]`、`[blocks.plc]`、城邦的 `[blocks.portal]`）。刪掉這些表，`summary` 改名 `about`，`locales` 改成一個 `lang`，再為城邦加上 `[hosting]`，然後照上一節遷移到版本 3。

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
| `reserved` | 字串列表 | 空 | 任何城邦都不能用作子網域的名稱 |

### [pol]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `input` | 字串 | `pol` | 聯邦 flake 裡提供 pol V0.3 原始碼的輸入名稱 |
| `directory` | https 地址 | `https://plc.zuzalu.ink` | did:zu 目錄：每座城在這裡登記 DID，頁面也按它構建（`VITE_DIRECTORY`）。測試可用 `https://devplc.zuzalu.ink` |
| `npm_deps_hash` | SRI 雜湊 | 空 | pol 的 npm 依賴雜湊（`fetchNpmDeps`）；沒寫時第一次構建會失敗並印出正確的值。pol 改了 `package-lock.json` 就要更新 |
| `checkout` | 路徑 | 空 | 本機的 pol 檢出（可用 `~`，相對路徑相對於倉庫），`cclan doctor` 用它確認釘住的版本在 pol 的 main 上。也可以用環境變數 `CCLAN_POL` |

### [secrets]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `store` | `age` 或 `sops` | `age` | clan vars 的秘密後端；只有 age 後端的接收者由 CClan 自動管理 |

### [[operators]]

至少一個。操作員擁有所有機器的 root SSH 權限，也能解密所有秘密（包括每座城的 API 鑰匙）。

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
| `backup` | `machine`、`start_at`（預設 `*-*-* 03:00:00`） | borgbackup 金庫；每座城的 `/var/lib/pol/<城>`（紀錄、檔案與城的鑰匙）每晚備份到這裡 |
| `monitoring` | `machine`、`grafana`（預設 true） | clan 的監控服務端 |
| `mesh` | `controllers`、`port`（預設 51820） | WireGuard mesh；啟用後備份走私有網絡 |
| `app.<名稱>` | 見下文「app 塊」 | 公地自己的容器服務 |

### [nodes.\<名稱\>]

一個共享節點：公地的一臺機器，上面每座城各跑一個 pol host。

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `machine` | 字串 | 節點名稱 | 公地的哪臺機器；放了城就必須有公網地址；一臺機器只能是一個節點 |
| `region` | 字串 | 空 | zuzalu.ink 的機房代號；`cclan city new --region` 按它放置 |
| `capacity` | 整數 | 0（不限） | 最多放幾座城 |

## cities/\<名稱\>.toml

文件名就是子網域：3 到 30 個小寫字母、數字與單個連字號，頭尾不能是連字號，與 zuzalu.ink 的規則相同；不能與 `reserved`、節點名稱或其他城邦衝突。

### [city]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `name` | 字串 | 文件名 | 必須與文件名一致 |
| `display` | 字串 | `name` | 社區名稱，例如 Zuzalu Tokyo；也是城第一次啟動時名片上的名字（pol `cities.name`） |
| `about` | 字串 | 空 | 一句話介紹 |
| `lang` | 語言標籤 | `en` | 社區的主要語言 |
| `domain` | 網域 | `<name>.<聯邦網域>` | 城邦的地址，也是城 DID 的 handle；可以是自己的網域 |
| `aliases` | 網域列表 | 空 | 也能打開這座城的網域，Caddy 同樣服務並自動申請證書 |
| `kind` | `permanent` 或 `popup` | `permanent` | 常設或快閃 |
| `status` | `active` 或 `archived` | `active` | 歸檔後 host、中繼與網域離開節點，獨立城邦的機器離開 inventory |
| `timezone` | IANA 時區 | `UTC` | 機器的時區，也是開放窗口的計算基準 |
| `location` | 字串 | 空 | 所在地 |
| `plan` | `gathering`、`village`、`minimal`、`custom` | `gathering` | 部署方案；給了 `apps` 時由它推算 |
| `apps` | 應用列表 | 方案的應用 | 可選應用（見下表）；自帶的與規劃中的不能列 |
| `services` | 服務列表 | 由應用推算 | 這座城的 host 打開哪些服務，見下文「host 服務」；`near`（在地傳輸）總是打開 |
| `admit` | `manual` 或 `open` | `manual` | 誰能入城：協調人逐一接納，或有人申請就接納（pol `cities.admit`） |
| `handles` | 布林 | false | 居民的名字也是 `<名字>.<domain>`（pol `garden.domain`）；需要 `*.<domain>` 的 DNS，Caddy 按需為每個名字申請證書 |
| `coordinators` | DID 列表 | 空 | 城第一次啟動時任命的協調人（pol `cities.appoint`），did:zu 或 did:web；沒有協調人時 `cclan check` 會提醒 |
| `did` | DID | 空 | 城自己的 DID，由 `cclan city found` 從城的 `/.well-known/pol-city` 記下。記下之前 host 在沒有鑰匙文件時會建一座新城；記下之後缺鑰匙是錯誤，絕不建第二座 |
| `order` | 字串 | 空 | zuzalu.ink 的訂單號，進度頁憑它找到城邦 |
| `contact` | 字串 | 空 | 主理人的郵箱或 Telegram；只留在倉庫裡，不進 registry |
| `note` | 字串 | 空 | 備註 |

可選應用（zuzalu.ink 的 `catalog.js`）：`garden` 園地、`events` 活動、`curate` 策展、`live` 現場、`tape` 錄製、`archive` 檔案館、`echo` 回聲、`sola` Social Layer、`friends` 友人、`local` 在地、`aide` 助手。自帶：身份、護照、大使館、市政廳、日誌、集市。規劃中：`pay`、`booking`。

### host 服務

pol 的 host 組合包（`packages/bundle-host`）裡預設關閉、由城選擇打開的列。沒寫 `services` 時，cclan 按所選應用在 pol `market/*/src` 裡宣告要用的 `svc.*` 推算（`archive` 要 ai、link、stt；`echo`、`live` 要 ai；`events` 要 geo、link、sola；`garden` 要 link；`sola` 要 sola；`tape` 要 stt；`aide` 暫定為 ai），寫明了就以寫明的為準。

| 服務 | 鑰匙（環境變數） | 說明 |
| --- | --- | --- |
| `ai` | `DEEPSEEK_API_KEY` | AI 助手、整理、海報、紀要 |
| `stt` | `SONIOX_API_KEY` | 語音轉文字 |
| `art` | `OPENROUTER_API_KEY` | 圖片生成 |
| `link` | 無 | 連結卡片 |
| `geo` | 無 | 地點 |
| `social` | `NEYNAR_API_KEY`、`X_CLIENT_ID`、`X_CLIENT_SECRET`、`INS_APP_ID`、`INS_APP_SECRET` | 社交帳號 |
| `sola` | 無 | Social Layer 同步 |

鑰匙在第一次 `clan vars generate`（`cclan up` 會跑）時逐個詢問、隱藏輸入、可以留空，以該城的使用者身份加密保存為 EnvironmentFile；只有操作員與這座城的管家能解密。留空的鑰匙不寫入，服務照常載入但答「沒有鑰匙」，之後用 `clan vars generate --regenerate` 補上。

### [city.window]

只有快閃城市有，必須同時有 `opens` 與 `closes`（日期字串），關閉日不能早於開放日。也可以寫成行內表 `window = { opens = "...", closes = "..." }`。

### [hosting]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `mode` | `shared` 或 `dedicated` | `shared` | 共享節點，或自己的機器 |
| `node` | 節點名稱 | 必填（共享時） | 住在 `cclan.toml` 的哪個節點上 |
| `region` | 字串 | 節點的 region | 申請時選的機房 |
| `port` | 整數 | 由城名推算 | host 在 127.0.0.1 上的端口，iroh 中繼佔 `port + 10000`。預設是 `20000 + fnv32(城名) % 9000`，加城不會挪動別的城；同一臺機器上撞了，`cclan check` 會指出，給其中一座寫明端口即可 |

### [[stewards]]

鍵與 `[[operators]]` 相同。管家只擁有本城邦機器的 root SSH 權限，只能解密本城邦機器的秘密；共享城邦沒有自己的機器，管家在那裡沒有作用。這是三層權限的中間一層：操作員管所有機器，管家管自己城的機器，協調人（`coordinators`）管城內的人與名片，三者互不包含。

### [machines.\<名稱\>]（獨立城邦）

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `host` | IP 或網域 | 空 | 公開地址；跑城就必須有 |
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
| `machine` | 字串 | 唯一的機器 | 跑這座城的機器 |

### app 塊

`[blocks.app.<名稱>]`（城邦）或 `[commons.blocks.app.<名稱>]`（公地）運行任何 OCI 映像，例如 zuzalu.ink 的訂單後端或一個 Telegram bot。

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `image` | 字串 | 必填 | 映像 |
| `machine` | 字串 | 唯一的機器 | 承載的機器 |
| `port` | 整數 | 無 | 主機網路上的端口；設了 `hostname` 時必填；不能與城的端口、2019 或 19999 相撞 |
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

- `cclan/clan.json`：clan 模組，由 `clan.nix` 匯入。`cclan-pol` 實例在每臺跑城的機器上列出它的城：網域與別名、端口與中繼端口、要詢問的鑰匙名，以及 host 啟動用的 pol layer（與 pol 的 `deploy/zuchiangmai.com/layer.json` 同一格式：`http`、`did`、`records`、`auth`、`cities`、`garden` 的設定，加上打開的服務列）。`cclan node show <節點> --json` 印出每座城的 layer。
- `cclan/registry.json`：聯邦的公開目錄，與入口頁發布的相同。`reserved`（聯邦的保留名，加上聯邦名稱與 CClan 自己保留的 `all`、`cclan`、`commons`、`darwin`、`nixos`）與 `taken`（城邦與共享節點的名稱）給 `/api/check`，它拒絕的正是 `cclan city new` 會拒絕的；`directory` 是 did:zu 目錄；每座城有 `stage`（`approved`、`deploying`、`ready`、`live`、`archived`）、`order`、`admit` 與記下的 `did`，給進度頁與客戶端。協調人的 DID 與聯絡方式不進 registry。
- `cclan/dns.txt`：每個公開名稱該指向哪裡：城邦網域與別名指向它所在節點的機器，開了 handles 的城另有 `*.<domain>`。

編譯器還讀 clan 自己放在倉庫裡的 `inventory.json` 的 `installedAt`（機器是否已安裝，決定 stage）。`cclan check` 在三個文件與聲明不同步時以非零碼退出。

## 錯誤與提醒

`cclan check` 把發現的事分兩種。**錯誤**讓聲明無效：表格裡每一行是「文件:行號、問題」，以 1 退出，任何會改變東西的命令也拒絕執行。**提醒**不擋部署，但主理人或操作員該在城開張前知道：進入 sunset 的快閃城市，以及還沒有協調人的城（它開張後沒有人能接納居民或改名片）。提醒印在標準錯誤上，以 `warn:` 開頭；`cclan check --json` 把它們分別放在 `sunset` 與 `warnings` 欄位裡。
