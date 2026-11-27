# 實現流程走查

> **這份走查記錄的是 V0.2（sibian-os）時期的流程**，命令輸出是 2026-11-10 的結果。2026-11-22 起 zuchiangmai.com 跑的是 pol V0.3，cclan 的規格也升到版本 3：節點上不再有 `serve.py`、hub-data、透明日誌與見證，城的身份是主機生成的 did:zu，主理人寫在 `coordinators`，城選的主機服務與 API 鑰匙交給 clan vars，一臺機器上每座城各跑一個 pol 主機。第 1、2、3、7 步的流程仍然一樣；第 4 到 6 步與第 4、5 節已被取代，以 [spec.md](spec.md)、[cli.md](cli.md) 與 [../nix/services/README.md](../nix/services/README.md) 為準。社區主理人現在也可以用 `cclan web` 在瀏覽器裡設計社區。

這份文檔用範例聯邦 `examples/zuzalu/` 走一遍 CClan 目前的完整流程：一張 zuzalu.ink 的建城申請，怎麼變成倉庫裡的一個文件，再變成 clan 要做的事、節點上的配置、主理人手上的交接步驟，最後回到 zuzalu.ink 的進度頁。每段命令輸出都是 2026-11-10 實際執行的結果（CLI 的介面是英文），解釋則放在輸出之後。設計的理由見 [architecture.md](architecture.md)，每個鍵的定義見 [spec.md](spec.md)，每條命令見 [cli.md](cli.md)。

## 1. 全景

```
 主理人                     CClan 倉庫（git）                    clan                  節點（pol）
 ──────                     ─────────────────                    ────                  ────────────────
 zuzalu.ink 向導 ──申請──▶  cities/seoul.toml
                             cclan check / plan     （PR 審查）
                             cclan up ───────────▶  vars generate ──▶ 日誌鑰匙
                                                     machines update ─▶ Caddy 多一個網域
                                                                         founders.txt 多一人
                                                                       入口頁的 registry 多一座城
 打開 seoul.zuzalu.ink ◀────────────────────────────────────────────── serve.py
 大使館 › 建城（親手簽名）──────────────────────────────────────────▶ polis/found
                             cclan city found  ◀──── /hub/_door 或 sibian-cities
                             cclan up ───────────▶  machines update ─▶ 撤下 founders.txt
 進度頁 /o/<id> ◀─ registry.json（stage = live）◀──────────────────── 入口頁
```

三個角色各做一件只有自己能做的事：主理人填申請與建城（建城記錄要用主理人自己的鑰匙簽），操作員審查並執行 `cclan up`，clan 真正去改機器。CClan 只在中間翻譯，並把每一步的狀態從倉庫裡算出來。

## 2. 範例聯邦的樣子

```
$ cclan city ls
Name        Stage     Node      Phase     Window                Domain                 Plan
====        =====     ====      =====     ======                ======                 ====
chiangmai   live      own node  live      permanent             zuchiangmai.com        village
lanna       ready     node sg1  upcoming  opens in 61 days      lanna.zuzalu.ink       custom
montenegro  archived  node sg1  archived  closed 1265 days ago  montenegro.zuzalu.ink  minimal
tokyo       ready     node sg1  live      permanent             tokyo.zuzalu.ink       gathering
```

四座城各代表一種情況：chiangmai 是 4Seas，有自己的節點，已經建城，是從 exe.dev 搬進來的；tokyo 與 lanna 住在共享節點 sg1 上，節點已在運行，等主理人建城；lanna 是快閃城市，窗口還沒開；montenegro 已歸檔。`Stage` 是訂單走到哪一步，`Phase` 是時間上的階段，兩者分開算。

```
$ cclan node ls
Name        Hosting    URL                              Machine         Region  Cities  Log key
====        =======    ===                              =======         ======  ======  =======
chiangmai   dedicated  https://zuchiangmai.com          chiangmai-node  th      1       23943add
sg1         shared     https://sg1.zuzalu.ink           zuzalu-sg1      sg      2/20    88f3d296
localfirst  peer       https://localfirst-city.exe.xyz  -               -       -       ac8e34f3
```

兩個節點由本倉庫管理，一個對等節點（Local-First）在倉庫之外，但會被互相見證。`Log key` 是各自透明日誌鑰匙的短 ID；chiangmai 的 `23943add` 正是線上 `sibian-os.exe.xyz` 現在的日誌鑰匙。

## 3. 一張申請到一座運行中的城邦

### 第 1 步：申請進倉庫

zuzalu.ink 的向導送出一份 JSON（欄位與 `new.js` 的 `values()` 一致），範例在 `examples/orders/seoul.json`：

```json
{ "id": "o_demo1", "name": "Zuzalu Seoul", "sub": "seoul", "lang": "ko",
  "plan": "gathering", "hosting": "shared", "region": "sg",
  "founder": "", "later": true, "contact": "@zuseoul", "note": "about 40 people", ... }
```

```
$ cclan city new --from examples/orders/seoul.json --write
placed on sg1: region sg, fewest cities
(seoul) city written to cities/seoul.toml
(seoul) stage ready, on node sg1

next:
    cclan plan seoul
    cclan up seoul --write
    # => https://seoul.zuzalu.ink
warn: (seoul) has garden, but the shared node sg1 has no home city: only a node's home city publishes gardens and takes short names there (home.txt); set nodes.sg1.home, or give seoul a node of its own
```

`sub` 成了文件名與子網域，`name` 成了顯示名。申請選了新加坡機房的共享託管，CClan 就在 `region = "sg"` 且還有空位的節點裡挑城邦最少的一個，並把結果明確寫進文件。編譯器從不在背後替城邦選節點，所以一座城住在哪裡永遠看得見。寫入之前，CLI 先用新文件校驗了整個聯邦：子網域規則、保留名、網域衝突、應用目錄、身份號格式。

最後一行是提醒，不是錯誤。pol 的一臺伺服器歸一座城（它的 `home.txt`），只有那座城的居民能在上面發布園地、佔用短名；sg1 沒有 `home`，所以 seoul 選的 `garden` 在這臺上用不了。要園地，就讓 seoul 成為 sg1 的 `home`（一個節點只能有一座），或給它一臺自己的節點。其他應用、入城、活動、見證都不受影響。詳見 [architecture.md](architecture.md) 第 9 節。

生成的文件：

```toml
version = 2

[city]
name = "seoul"
display = "Zuzalu Seoul"
about = "Builders and researchers in Seoul, monthly gatherings."
lang = "ko"
kind = "permanent"
timezone = "UTC"
plan = "gathering"
# founders = ["<64 hex: Town hall › Identity of the organizer>"]   # cclan city founder seoul <id>
order = "o_demo1"
contact = "@zuseoul"   # operators only, never in the registry
note = "about 40 people"

[hosting]
mode = "shared"
node = "sg1"
region = "sg"
```

申請勾了「部署後再填寫」，所以 `founders` 是一行註釋，提示之後用哪條命令補上。`contact` 只留在倉庫裡，不會出現在公開的 registry。

### 第 2 步：校驗與計劃

```
$ cclan check
stale  zuzalu: 5 cities, 2 nodes, 3 machines, 9 clan instances
warn: cities/lanna.toml:17: (lanna) has garden, but the shared node sg1 has no home city: only a node's home city publishes gardens and takes short names there (home.txt); set nodes.sg1.home, or give lanna a node of its own
warn: cities/seoul.toml:15: (seoul) has garden, but the shared node sg1 has no home city: only a node's home city publishes gardens and takes short names there (home.txt); set nodes.sg1.home, or give seoul a node of its own
warn: cities/tokyo.toml:16: (tokyo) has garden, but the shared node sg1 has no home city: only a node's home city publishes gardens and takes short names there (home.txt); set nodes.sg1.home, or give tokyo a node of its own
error: cclan/clan.json, cclan/registry.json, cclan/dns.txt out of date, run `cclan gen --write`
```

聲明變了而生成物還沒更新，`check` 以非零碼退出。CI 跑的就是它，PR 不會在生成物過期時被合併。三條 `warn:` 是同一個提醒落在 sg1 上的三座城，不影響退出碼。

```
$ cclan plan
Change  Kind      Name           Owner    Detail
======  ====      ====           =====    ======
~       instance  cclan-sibian   commons  @cclan/sibian
~       instance  zuzalu-portal  commons  @cclan/portal

files: cclan/clan.json changed, cclan/registry.json changed, cclan/dns.txt changed

then `cclan up --write` runs:
    cclan gen --write
    clan vars generate zuzalu-hub zuzalu-sg1
    cclan gen --write
    clan machines update zuzalu-hub zuzalu-sg1
```

計劃是精確的影響分析：多一座共享城邦，只改兩個實例，需要重新部署的也只有兩臺機器。sg1 因為 Caddy 要多一個網域，hub 因為入口頁發布的 registry 多了一座城。chiangmai 的節點完全不受影響。審查者在 PR 裡用 `cclan plan --against origin/main` 看到的就是這張表。

### 第 3 步：部署

```
$ cclan up seoul
 cclan  • up seoul

(zuzalu-hub) is updated too: its portal publishes the registry with each city's stage

#  Run                                         Why
=  ===                                         ===
1  cclan gen --write                           cclan/clan.json, cclan/registry.json, cclan/dns.txt out of date
2  clan vars generate zuzalu-hub zuzalu-sg1    create missing secrets
3  cclan gen --write                           pick up new node log keys
4  clan machines update zuzalu-hub zuzalu-sg1  build and switch

NOTICE: changes not committed, use `--write` to save operation
```

`up seoul` 部署的是 seoul 所在的共享節點：一座共享城邦沒有自己的機器，CClan 知道要去更新 `zuzalu-sg1`。它同時更新入口頁所在的 `zuzalu-hub`：zuzalu.ink 的進度頁讀的是入口頁發布的 registry，只部署節點的話，進度頁會停在舊的 stage。入口頁的機器只會被更新，不會因此被安裝。

第 3 步是為新節點準備的：新節點的日誌鑰匙在 `clan vars generate` 時才生成，再編譯一次，其他節點在切換之前就知道要見證它。不加 `--write` 只列出這張表；加了之後每一步執行前都會印出完整命令，任何一步失敗就停下，修好再跑同一條命令即可。本地分支落後上游時，`up` 會拒絕執行，避免兩個操作員從不同的檢出互相覆蓋。

### 第 4 步：節點上有什麼

```
$ cclan node show sg1
 cclan  • node sg1

url             https://sg1.zuzalu.ink
hosting         shared
machine         zuzalu-sg1  root@203.0.113.20
log origin      sg1.zuzalu.ink/log
log key         sg1.zuzalu.ink/log+88f3d296+Afhi4TXm3R4gIZzgyBAQP6QyChgrk0agy3G0HYrr3C4K
witness key     sg1.zuzalu.ink/witness+100097b4+BJeqIHdI2iG0N8YnrTXKPtn6WISWWthD3cJf98BR9Xwq
cities          lanna seoul tokyo
base.txt        sg1.zuzalu.ink
home.txt        (none)
founders.txt    5f2b8c0d9e1a4b3c…
reserved.txt    admin api app infra mail new o sibian www zuzalu
blocked.txt     (none)
ai.txt          (none)
stt.txt         (none)
pages.txt       (none)
witnesses.json  1 of sibian-os.exe.xyz/witness localfirst-city.exe.xyz/witness
watch.json      sibian-os.exe.xyz/log localfirst-city.exe.xyz/log
file            cclan.toml
```

這就是 sg1 的 `hub-data` 部署後的樣子。`serve.py` 啟動前，`prepare.py` 從配置寫出這些運營者文件，規格裡沒有的就刪掉；記錄、網站、錄音與日誌本身一概不碰。

- `base.txt` 是共享節點自己的網域，也就是門口。
- `home.txt` 是空的：sg1 不歸任何一座城，這正是第 1 步那條提醒的原因。
- `founders.txt` 目前只有 tokyo 的主理人，seoul 還沒給身份號，所以這臺上還沒人能建 seoul。
- `reserved.txt` 是聯邦統一的保留名。
- 見證名單是聯邦裡除自己以外的所有節點：chiangmai（它的日誌名仍是 `sibian-os.exe.xyz`）與對等節點 Local-First，要求 1 份連署。

同一份設定在 `cclan/clan.json` 裡是這樣的：

```json
{
  "base": ["sg1.zuzalu.ink"],
  "hosts": ["lanna.zuzalu.ink", "seoul.zuzalu.ink", "sg1.zuzalu.ink", "tokyo.zuzalu.ink"],
  "quorum": 1,
  "witnesses": [
    { "name": "sibian-os.exe.xyz/witness", "url": "https://zuchiangmai.com/log/witness", "vkey": "sibian-os.exe.xyz/witness+f984f0d7+…" },
    { "name": "localfirst-city.exe.xyz/witness", "url": "https://localfirst-city.exe.xyz/log/witness", "vkey": "localfirst-city.exe.xyz/witness+203c1c89+…" }
  ]
}
```

`hosts` 是 Caddy 要服務並自動申請證書的網域，已歸檔的 montenegro 不在其中。見證人的名字跟著日誌走（`sibian-os.exe.xyz`），地址跟著節點現在的網域走（`zuchiangmai.com`）：一臺節點搬了家，它的日誌與見證都不必重來。

### 第 5 步：交接給主理人

```
$ cclan city show seoul
 cclan  • seoul

display   Zuzalu Seoul
url       https://seoul.zuzalu.ink
...
stage     ready
hosting   node sg1
machine   zuzalu-sg1  root@203.0.113.20
log       sg1.zuzalu.ink/log
founders  -
city id   -
order     o_demo1
contact   @zuseoul
file      cities/seoul.toml

next:
  operator: cclan city founder seoul <identity number> --write
  founder:  open https://seoul.zuzalu.ink, sign in with your account (or create one, and save it)
  founder:  Embassy › Found a city
  founder:  Embassy › Council › Foundations › Server › Add https://seoul.zuzalu.ink
  operator: cclan city found seoul --write, then cclan up seoul --write
warn: (seoul) has garden, but the shared node sg1 has no home city: ...
```

節點在跑，但城還不存在。建城必須由主理人在瀏覽器裡用自己的帳號簽名，CClan 不可能也不應該代勞。所以 CClan 把剩下的事按「誰做」列出來：

- 操作員先補上身份號；
- 主理人打開地址、在大使館建城（介面上是「建城」），再到 大使館 › 議事 › 城的根基 › 伺服器 › 添加，把這個網域加為城自己的伺服器（簽一條 `polis/home`）。節點靠這一條認出網域屬於哪座城，居民的記錄也靠它送到這臺。

### 第 6 步：記下城號

```
$ cclan city founder seoul 733dcf9059c773ea9c902704980e1727d2dee7fe996ea7ad73d468c7bd99f7de --write
(seoul) founder 733dcf9059c773ea… may found the city

next:
    cclan up seoul --write
```

這一行會取代文件裡那行註釋。部署之後，sg1 的 `founders.txt` 多了這個人。主理人建城之後：

```
$ cclan city found seoul --id 9f1c3e0b7a5d4f2e8c6b1a0d9e7f5c3b2a1908f7e6d5c4b3a29180f7e6d5c4c2 --write
city number from --id
(seoul) city number 9f1c3e0b7a5d4f2e… recorded

next:
    cclan up seoul --write
```

範例裡沒有真的節點，所以這裡用 `--id` 直接給出城號（這個城號是虛構的）。在真實部署中不帶 `--id`，`city found` 會自己找，第一行就變成 `city number from https://seoul.zuzalu.ink/hub/_door` 或 `city number from ssh root@… sibian-cities`。它先問城邦網域的 `/hub/_door`，主理人把網域加為城的伺服器之後，它就會回答「這是哪座城」。還沒加的話，就經 ssh 在節點上跑 `sibian-cities`，列出所有驗得過簽名的建城記錄，再按 `founders` 認出這座城。

記下城號後再 `up` 一次：主理人從 `founders.txt` 撤下，因為建城權限只用一次；入口頁的 registry 裡，seoul 的 stage 變成 `live`。獨立城邦的節點還會在這時寫入 `home.txt`。

```
$ cclan up seoul
 cclan  • up seoul

(zuzalu-hub) is updated too: its portal publishes the registry with each city's stage

#  Run                                         Why
=  ===                                         ===
1  cclan gen --write                           cclan/clan.json, cclan/registry.json out of date
2  clan vars generate zuzalu-hub zuzalu-sg1    create missing secrets
3  cclan gen --write                           pick up new node log keys
4  clan machines update zuzalu-hub zuzalu-sg1  build and switch

NOTICE: changes not committed, use `--write` to save operation
```

這次 `dns.txt` 沒變（網域早已在節點上），變的是 sg1 的 `founders.txt` 與 registry。

### 第 7 步：進度回到 zuzalu.ink

```json
{ "reserved": ["admin", "all", "api", "app", "cclan", "commons", "darwin", "infra", "mail", "new", "nixos", "o", "sibian", "www", "zuzalu"],
  "taken": ["chiangmai", "lanna", "montenegro", "seoul", "sg1", "tokyo"] }
```

```json
{
  "name": "seoul",
  "display": "Zuzalu Seoul",
  "url": "https://seoul.zuzalu.ink",
  "hosting": "shared",
  "node": "sg1",
  "plan": "gathering",
  "apps": ["garden", "events", "curate", "live", "tape", "archive", "echo", "friends"],
  "order": "o_demo1",
  "stage": "live",
  "founders": ["733dcf9059c773ea9c902704980e1727d2dee7fe996ea7ad73d468c7bd99f7de"],
  "id": "9f1c3e0b7a5d4f2e8c6b1a0d9e7f5c3b2a1908f7e6d5c4b3a29180f7e6d5c4c2"
}
```

入口頁把 `registry.json` 發布在 `/.well-known/cclan/registry.json`。zuzalu.ink 的 `/api/check` 從 `taken` 與 `reserved` 回答子網域能不能用；`reserved` 除了聯邦自己的保留名，還有聯邦名稱與 CClan 保留的 `all`、`cclan`、`commons`、`darwin`、`nixos`，所以 `/api/check` 拒絕的正是 `cclan city new` 會拒絕的。進度頁 `/o/o_demo1` 憑 `order` 找到這座城，`stage` 對應它的五個狀態：

| 進度頁 | stage | 由倉庫裡的什麼決定 |
| --- | --- | --- |
| 已提交 | （PR） | 申請成了一個 PR |
| 已通過 | `approved` | 文件在主幹上，還沒有可部署的節點 |
| 部署中 | `deploying` | 節點的機器 clan 還沒裝過（`inventory.json` 無 `installedAt`） |
| 待建城 | `ready` | 節點在跑，還沒有城號 |
| 運行中 | `live` | 文件裡有 `id` |

stage 完全由倉庫的內容算出，不依賴時間，也不需要誰手工改狀態；同樣的倉庫永遠產生同樣的 registry。`installedAt` 是 `clan machines install` 自己寫進 `inventory.json` 的，所以一臺從零裝好的機器要等裝完、再 `cclan up --write` 一次，它上面的城才在 registry 裡變成 `ready`，`up --install` 會在計劃裡提醒這一點。

## 4. 節點之間的見證

每臺 pol 節點有一條透明日誌，可以請別的伺服器替它的檢查點連署：一臺伺服器若給不同的人看不同的歷史，見證人只會為其中一條連署，分叉就藏不住。線上兩臺節點目前的 `/log/key` 都是 `"witnesses": []`。

CClan 讓聯邦裡每個節點自動見證其他每個節點與每個對等節點。做法是讓日誌鑰匙在節點啟動之前就存在：clan vars 生成器 `sibian-log` 按 `server/tlog.py` 的公式生成鑰匙，公開的 vkey 提交在 `vars/per-machine/<機器>/sibian-log/`，編譯器把它們寫進其他節點的見證名單（上面第 4 步的 `witnesses`）。pol 自己也認這條路：`tlog_open` 寫明部署器可以在第一次開機前寫好鑰匙，`log.json` 沒有 `opened` 就照常打開。

部署之後，`cclan status` 對每個節點報兩個數：`witnesses 2/2` 是節點讀到了幾個見證人，`cosigned 1/1` 是它最新的檢查點上實際有幾份連署。前者說明設定到了，後者才說明見證在運轉。

## 5. 搬入既有節點：4Seas

4Seas 今天跑在 exe.dev 的虛擬機上，日誌已有一萬五千多片葉子。搬進來的時候不能讓它變成一條新日誌，所以 `cities/chiangmai.toml` 這樣寫：

```toml
[node]
log_origin = "sibian-os.exe.xyz/log"
import = "sibian-os.exe.xyz"
```

流程是：

1. `cclan up chiangmai --install --write` 裝好新機器。
2. `cclan node import chiangmai --write` 列出並執行這幾步：經 ssh 讀舊節點的 `tlog/log.json`，在 Go 裡算出 vkey、核對來源，放進 clan vars；停下新節點；把新節點自己的 hub-data 挪到 `hub-data.before-import-<時間>`；經 tar over ssh 搬舊的 `hub-data`；再啟動。
3. 改 DNS，`cclan gen --write && cclan up --write`，其他節點從此見證的就是這條舊日誌；確認無誤後停掉 exe.dev 上的舊節點。

舊日誌的來源若與 `log_origin` 不同，`node import` 會拒絕並告訴你該寫什麼。

## 6. 運維時看什麼

| 命令 | 看什麼 |
| --- | --- |
| `cclan status` | 每個節點的 `/_node`：跑的程式碼是否就是 flake 鎖定的 pol 版本（指紋由 CClan 從 git 算出，公式與 `server/node.py` 的 `code_rev` 相同），讀到了幾個見證人，`/log/key` 是否就是 vars 裡的鑰匙，`/log/checkpoint?cosigned=1` 上實際有幾份連署；每座城每個網域的 `/hub/_door` 是不是記錄裡的那座城；證書剩餘天數 |
| `cclan audit` | 用你本機的 pol 檢出跑它自己的 `audit.py`，對每座已建城邦帶 `--tag polis:<城號前 16 位>`，不信任任何節點 |
| `cclan doctor` | 工具鏈、身份、flake 是否有 `cclan` 與 `pol` 輸入、鎖定的 pol 版本是否在 `rad/main` 上、日誌來源有沒有漂移 |
| `cclan sunset` | 快閃城市關閉後：統計居民、最後備份、歸檔、把網域從節點拿掉 |

## 7. 驗證了什麼

| 層 | 怎麼驗的 | 結果 |
| --- | --- | --- |
| CLI 與編譯器 | `go test ./...`、`gofmt`、`go vet`、範例的 `cclan check` | 通過 |
| clan 命令 | 組出的每條 `clan` 命令對照當前 clan-cli 的參數 | 一致 |
| pol 的假設 | 對照 pol `rad/main` 的 `tlog.py`、`node.py`、`city.py`、`record.py`、`install.sh` | 一致 |
| Nix 求值 | `tests/docker-eval.sh`：真實 clan-core、範例的三臺機器、真實生成 vars | 三臺都求值到完整的 NixOS 系統 |

構建與運行（`BUILD=1`：構建 pol、啟動每個節點、驗證互相連署）在這一輪的 Docker 驗證裡沒有跑完：npm 依賴的下載經代理極慢，改用鏡像取到後，構建在 npm 安裝階段因 peer 依賴要連網而失敗；`nix/sibian/package.nix` 已加上 `--legacy-peer-deps`，尚未重跑確認。

## 8. 還沒有驗證的

- 構建與運行（上面最後一段）還沒有跑通；節點之間互相連署還沒有實際觀察到。
- 沒有在真實伺服器上 `clan machines install` 過。
- zuzalu.ink 讀取訂單的介面不在本倉庫裡；目前用申請 JSON 文件代替，接上之後只需把它的輸出交給 `cclan city new --from -`。
- 城邦選的應用目前只進 registry，pol 還沒有「新城預設安裝哪些應用」的伺服器端設定。

## 9. 自己跑一遍

只要 Go，大約一分鐘：

```bash
go build -o /tmp/cclan ./cmd/cclan
cp -r examples/zuzalu /tmp/zuzalu && cd /tmp/zuzalu
/tmp/cclan city new --from <倉庫>/examples/orders/seoul.json --write
/tmp/cclan plan && /tmp/cclan up seoul && /tmp/cclan city show seoul
```

要 Docker。第一次要下載 clan-core、nixpkgs 與 pol 的 npm 依賴，視網絡可能要一小時以上；Nix 商店存在 Docker 卷 `cclan-nix` 裡，之後幾分鐘就跑完：

```bash
tests/docker-eval.sh                      # pol 的 rad/main
SIBIAN_REV=HEAD tests/docker-eval.sh      # 檢出當前所在的分支
```
