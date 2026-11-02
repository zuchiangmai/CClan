# 聲明格式參考

一個聯邦倉庫裡有兩種聲明文件：根目錄的 `cclan.toml` 描述聯邦本身與公地，`cities/<name>.toml` 每個文件描述一個城邦。兩者都是 TOML，日期寫成字串（`"2027-01-10"`），未知的鍵一律視為錯誤並會提示最接近的正確鍵名，所有錯誤都帶文件與行號。下面的表格列出每個鍵的類型、預設值與含義；完整的可運行範例在 `examples/zuzalu/`。

## cclan.toml

### [federation]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `name` | 字串 | 必填 | 聯邦名稱，也是 clan 的 `meta.name` 與公地機器名稱的前綴；小寫字母、數字與連字號 |
| `display` | 字串 | `name` | 顯示名稱 |
| `domain` | 字串 | 必填 | 公地的公開網域：入口頁、registry 與預設的 `plc.<domain>` |
| `infra_domain` | 字串 | `infra.<domain>` | clan 的 `meta.domain`，每台機器的名稱是 `<機器 ID>.<infra_domain>` |
| `summary` | 字串 | 空 | 一句話介紹，顯示在入口頁與 registry |
| `acme_email` | 字串 | `hostmaster@<domain>` | Caddy 申請證書時使用的帳號郵箱 |

### [identity]

這一節描述所有城邦共同加入的 AT Protocol 網絡。省略時預設加入公開的 Bluesky 網絡；擁有自己目錄的聯邦（例如以 did:zu 運行的 Zuzalu）在這裡填自己的服務。

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `did_method` | 字串 | `plc` | DID 方法；不是 `plc` 時需要能簽發該方法的 PDS 構建 |
| `plc` | URL | `https://plc.directory` | PLC 目錄 |
| `appview` | URL | `https://api.bsky.app` | PDS 代理讀取請求的 AppView |
| `appview_did` | DID | `did:web:api.bsky.app` | AppView 的 DID |
| `report_service` | URL | `https://mod.bsky.app` | 檢舉服務 |
| `report_service_did` | DID | Bluesky 檢舉服務的 DID | 檢舉服務的 DID |
| `crawlers` | 字串列表 | `["https://bsky.network"]` | PDS 有新內容時通知的 relay |

### [secrets]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `store` | `age` 或 `sops` | `age` | clan vars 的秘密後端；只有 age 後端的接收者由 CClan 自動管理 |

### [[operators]]

每個操作員一個 `[[operators]]` 表，至少要有一個。操作員擁有所有機器的 root SSH 權限，也能解密所有秘密。

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `name` | 字串 | 必填 | 名稱，在同一張表內唯一 |
| `ssh` | SSH 公鑰 | 必填 | 登入用的公鑰；未填 `age` 時也是 age 接收者，此時只接受 ssh-ed25519 或 ssh-rsa |
| `age` | age 接收者 | 空 | 選填，例如硬體金鑰的接收者；填了就以它為準 |
| `email` | 字串 | 空 | 聯絡方式 |

### [commons]

公地用 `[commons.machines.<名稱>]` 聲明機器，用 `[commons.blocks.*]` 聲明塊。機器與塊的鍵和城邦相同（見下文），另外有幾個只屬於公地的塊。公地機器的 clan 名稱是 `<聯邦名稱>-<機器名稱>`，例如 `zuzalu-hub`。

| 塊 | 鍵 | 說明 |
| --- | --- | --- |
| `[commons.blocks.portal]` | `machine`、`hostname`（預設聯邦網域）、`root`、`redirect` | 聯邦入口頁，列出所有城邦，並在 `/.well-known/cclan/registry.json` 發布 registry |
| `[commons.blocks.plc]` | `machine`、`image`（必填）、`hostname`（預設 `plc.<domain>`）、`port`（預設 2582） | PLC 目錄，容器運行並配本機 PostgreSQL |
| `[commons.blocks.backup]` | `machine`、`start_at`（預設 `*-*-* 03:00:00`） | borgbackup 金庫；所有城邦機器預設每晚備份到這裡 |
| `[commons.blocks.monitoring]` | `machine`、`grafana`（預設 true） | clan 的監控服務端；所有機器都是客戶端 |
| `[commons.blocks.mesh]` | `controllers`（預設所有有公網地址的公地機器）、`port`（預設 51820） | WireGuard mesh；啟用後備份走私有網絡 |
| `[commons.blocks.app.<名稱>]` | 同城邦的 app 塊 | 公地自己的容器服務，例如 relay |

## cities/\<name\>.toml

### [city]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `name` | 字串 | 文件名 | 必須與文件名一致；`commons`、`cclan`、`all`、`nixos`、`darwin` 與聯邦名稱保留 |
| `display` | 字串 | `name` | 顯示名稱 |
| `domain` | 字串 | 必填 | 城邦網域；在聯邦內唯一；快閃城市可以用聯邦網域的子網域 |
| `kind` | `permanent` 或 `popup` | `permanent` | 常設或快閃 |
| `status` | `active` 或 `archived` | `active` | 歸檔後機器離開 inventory，城邦仍留在 registry |
| `timezone` | IANA 時區 | `UTC` | 機器的時區，也是開放窗口的計算基準 |
| `location` | 字串 | 空 | 所在地 |
| `locales` | 字串列表 | `["en"]` | 語言標籤 |
| `summary` | 字串 | 空 | 一句話介紹 |

### [city.window]

只有快閃城市有窗口，而且必須同時有開放與關閉日期，關閉日不能早於開放日。也可以寫成行內表 `window = { opens = "...", closes = "..." }`。

| 鍵 | 類型 | 說明 |
| --- | --- | --- |
| `opens` | 日期字串 | 開放的第一天，當地零點起算 |
| `closes` | 日期字串 | 開放的最後一天，當地午夜結束 |

### [[stewards]]

鍵與 `[[operators]]` 相同。管家只擁有本城邦機器的 root SSH 權限，只能解密本城邦機器的秘密。

### [machines.\<name\>]

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `host` | IP 或網域 | 空 | 公開地址；留空表示只能經 iroh 觸及，這樣的機器不能承載公開服務 |
| `ipv6` | IPv6 位址 | 空 | 另外寫入 AAAA 記錄 |
| `user` | 字串 | `root` | 部署用的 SSH 使用者 |
| `port` | 整數 | 22 | SSH 端口 |
| `system` | `x86_64-linux` 或 `aarch64-linux` | `x86_64-linux` | 在 nixos-facter 回報之前使用的平台 |
| `provider`、`region` | 字串 | 空 | 會變成 `provider-*`、`region-*` 標籤，例如可以 `clan machines update --tags region-ap-sin` |
| `disk` | 路徑 | 空 | 安裝目標磁碟，`cclan up --install` 需要它 |
| `build_host` | SSH 地址 | 空 | 在別的機器上構建 |
| `tags` | 字串列表 | 空 | 額外的 clan 標籤；`cclan`、`city-`、`region-`、`provider-` 開頭的保留給 CClan |

機器的 clan 名稱是 `<城邦>-<機器>`，例如 `4seas-pol`，長度不能超過 63 個字元。

### 塊

城邦只有一台機器時，所有塊的 `machine` 都可以省略；有多台時必須寫明。

`[blocks.pds]` 是城邦居民的 PDS。

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `machine` | 字串 | 唯一的機器 | 承載的機器，必須有 `host` |
| `hostname` | 網域 | `pol.<domain>` | PDS 的主機名 |
| `handles` | 字串列表 | `[".<domain>"]` | handle 後綴，在聯邦內唯一；每個後綴需要一條萬用 DNS 記錄 |
| `invites` | `required` 或 `open` | `required` | 註冊是否需要邀請碼 |
| `contact` | 郵箱 | 空 | PDS 公開的聯絡郵箱 |
| `port` | 整數 | 3000 | 本機監聽端口 |
| `blob_limit_mb` | 整數 | nixpkgs 預設 | 單個附件的大小上限 |

`[blocks.portal]` 是城邦的入口頁。`root` 指向倉庫裡的一個靜態網站目錄（例如以 git submodule 引入的首頁倉庫），`redirect` 把所有請求轉到別處，兩者都不填時根據 `[city]` 生成一個頁面。`hostname` 預設是城邦網域本身。

`[blocks.backup]` 只用於調整備份：`enable = false` 讓本城邦不備份，`start_at` 改變每晚的時間（systemd 日曆格式）。

`[blocks.app.<name>]` 運行任何 OCI 映像，是把現有的 docker compose 服務遷移進來的橋。

| 鍵 | 類型 | 預設 | 說明 |
| --- | --- | --- | --- |
| `image` | 字串 | 必填 | 映像 |
| `port` | 整數 | 無 | app 在主機網路上監聽的端口；設了 `hostname` 時必填 |
| `hostname` | 網域 | 空 | 公開主機名，由 Caddy 代理並自動申請證書 |
| `health` | 路徑 | `/` | `cclan status` 探測的路徑 |
| `env` | 表 | 空 | 明文環境變數 |
| `secrets` | 字串列表 | 空 | 由 clan vars 生成 32 字節隨機十六進位值的環境變數 |
| `prompts` | 字串列表 | 空 | 第一次 `clan vars generate` 時詢問一次、加密保存的環境變數，用於外部憑據 |
| `volumes` | 字串列表 | 空 | 容器內需要持久化的路徑，對應到主機的 `/var/lib/cclan/<實例>/...` 並納入備份 |
| `postgres` | 布林 | false | 建立本機資料庫並注入 `DATABASE_URL`，備份前自動 dump |
| `postgres_scheme` | 字串 | `postgresql` | `DATABASE_URL` 的協議，例如 SQLAlchemy 需要 `postgresql+psycopg` |
| `cmd` | 字串列表 | 映像預設 | 覆寫容器命令 |

容器使用主機網路，因此能經 `127.0.0.1` 連到 PostgreSQL，而防火牆只開放 22、80、443，app 的端口不會直接暴露。同一台機器上的端口（包括 22、80、443 與各個塊）不能衝突，同一個名稱不能同時出現在 `env`、`secrets` 與 `prompts` 中的兩處。

## 生成的文件

`cclan gen --write` 寫出三個文件，它們和聲明一起提交。`cclan/clan.json` 是一個 clan 模組，由 `clan.nix` 匯入；`cclan/registry.json` 是聯邦的公開目錄，內容與公地入口頁發布的相同；`cclan/dns.txt` 以 zone 文件的格式列出每個公開名稱需要的記錄。三者都是確定性的，不含任何與時間有關的內容，所以相同的聲明永遠得到相同的位元組，`git diff` 就是變更的全貌。`cclan check` 在它們與聲明不同步時以非零碼退出。
