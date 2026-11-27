# CClan 架構設計

> **本文的第 5 到 7 節、第 9 節與第 13 節描述的是 V0.2（sibian-os）的節點**：`serve.py`、hub-data、透明日誌與聯邦見證、一臺伺服器歸一座城。pol V0.3 之後（規格版本 3）這些都已改變：一個 pol 主機進程跑一座城，cclan 在同一臺機器上為每座城起一個主機與一個 iroh 中繼，各有自己的用戶與資料目錄；城的 did:zu 由主機在第一次啟動時生成，`cclan city found` 記下它；主理人是 `coordinators` 裡的 did:zu，由主機在建城時任命；城選的主機服務需要的 API 鑰匙是 clan vars 的提示；見證與日誌鑰匙不再由 cclan 管理。第 1 到 4 節、第 8 節（clan 原語的對應）與第 10、11 節仍然適用。新設計的細節見 [spec.md](spec.md) 與 [../nix/services/README.md](../nix/services/README.md)。

CClan（Community Clan）讓許多城邦（社區）以聲明式的方式自動部署到許多伺服器上。一個聯邦倉庫描述整個網絡：`cclan.toml` 寫聯邦的公地與共享節點，`cities/<名稱>.toml` 每個文件是一張 zuzalu.ink 的建城申請。CClan 把它們編譯成 [clan](https://clan.lol/) 原生的 inventory，生成秘密、安裝系統、更新機器、備份與聯網都交給 clan。本文說明這套設計的依據、分層、每個決定的理由，以及它如何對應到 pol 與 clan。

## 1. 從三個網站讀出來的需求

**zuzalu.ink 是下單臺，不是城邦本身。** 它的首頁與 `/new` 向導（`catalog.js`、`new.js`）說得很清楚：主理人填社區名稱、子網域（`/api/check?sub=` 即時查是否被佔用或保留）、一句話介紹、主要語言，選一個部署方案（活動社群 gathering、駐留社區 village、精簡 minimal，或自己增減應用），選託管方式（共享節點：幾個社區共用一臺；獨立伺服器：一個社區一臺）與機房，填建城的人的城邦身份號（64 位十六進位，或「部署後再填寫」），留聯絡方式，提交。進度頁 `/o/<id>` 依次顯示 已提交、已通過、部署中、待建城、運行中。首頁的「三步上線」寫明分工：主理人配置，**託管方用 NixOS 與 clan 聲明式部署**，主理人打開社區地址、在大使館親手建城。CClan 就是那第二步的自動化。

**zuchiangmai.com 是一個 pol 節點。** 它的 `/.well-known/sibian` 與 `/_node` 回答得很直接：`software.name` 是 pol，`door.home` 是 4Seas 的城（Zuzalu ChiangMai，58 位居民），規範地址是 `zuchiangmai.com`，`pol.4seas.xyz` 與 `sibian-os.exe.xyz` 是別名。原始碼在 `~/src/sibian-os`：一個節點就是 `serve.py` 加上旁邊的 `server/` 套件、Vite 構建的頁面、一個 iroh 中繼、前面的 Caddy，以及落盤目錄 `~/hub-data`。今天它由 `scripts/node/setup.sh` 以命令式的方式裝在 Debian 上，上線流程寫在 `CLAUDE.md` 裡：只上線 `rad/main` 上的提交、上線前看別人有沒有剛部署、手工備份、rsync、冒煙。

這一點推翻了上一版設計的前提。上一版沒能打開這兩個網站，從公開倉庫推斷 zuzalu.ink 是 AT Protocol 網絡、pol.4seas.xyz 是 PDS，於是圍繞 PDS、PLC 目錄與 handle 設計。實際上城邦的身份是每個人自己的 Ed25519 鑰匙（`did:webvh`），城是一條由建城的人簽名的 `polis/found` 記錄，伺服器只替人存簽過名的記錄、不擁有它們。所以這一版把領域模型整個換成 pol 的節點。

**clan.lol 是一切部署的底座。** 統一的 inventory、自動生成並加密的秘密（vars）、像安裝應用一樣安裝服務（clanServices）、自動備份、點對點網絡、經 SSH 覆蓋已有系統。CClan 不另起爐灶，只把城邦的語言翻譯成 clan 的語言。

**pico.sh 是互動的樣子。** 一頁像 man page 的說明（DESCRIPTION、方括號連結），一條命令、一個結果（「rsync and you're live」），全部在終端裡完成。

## 2. 名詞

| 名詞 | 意思 |
| --- | --- |
| 聯邦 | 一個網絡及其公地，例如 Zuzalu，網域 `zuzalu.ink` |
| 公地 | 聯邦自己運營的機器與服務：下單臺（入口頁與 registry）、備份金庫、監控、mesh |
| 節點 | 一個 pol 伺服器：`serve.py`、頁面、iroh 中繼、Caddy、`hub-data` |
| 共享節點 | `cclan.toml` 裡的 `[nodes.<名稱>]`，在公地機器上，承載多個城邦；自己的網域是「門口」（`base.txt`） |
| 獨立節點 | 城邦文件裡的 `[node]`，在城邦自己的機器上；網域歸這座城（`home.txt`） |
| 對等節點 | `[peers.<名稱>]`：不在本倉庫管理、但互相見證的 pol 節點（例如還跑在 exe.dev 上的那幾臺） |
| 城邦 | 一張申請：名稱、子網域、應用、託管方式、建城的人；常設或快閃 |
| 城號 | 城邦建立後的指紋（`polis/found` 記錄的 SHA-256），`cclan city found` 記下它 |
| 身份號 | 一個人的 64 位十六進位身份，寫進 `founders.txt` 才能在節點上建城 |
| 操作員 | 能登入所有機器、解密所有秘密的人（託管方） |
| 管家 | 只能登入本城邦機器、只能解密本城邦秘密的人（獨立城邦才有） |

**用詞。** pol 取自 polis。這個詞在古希臘語（πόλις）裡原指高處的城堡，後來才指一城的公民共同體；英語 city 的演變正好相反，從一群人變成一個地方。CClan 的文檔沿用 pol 的用法：城邦是公民共同體（一張申請、一個 `cities/<名稱>.toml`），節點與網域才是它落腳的地方。命令與設定裡的 `city` 指前者。

## 3. 分層

```
  ┌──────────────────────────────────────────────────────────────────┐
  │ L5  zuzalu.ink        下單向導、/api/check、/o/<id> 進度頁        │  主理人
  ├──────────────────────────────────────────────────────────────────┤
  │ L4  cclan CLI         city new --from / up / city found / status │  操作員與 CI
  ├──────────────────────────────────────────────────────────────────┤
  │ L3  聲明              cclan.toml + cities/*.toml                  │  唯一事實來源，進 git
  ├──────────────────────────────────────────────────────────────────┤
  │ L2  編譯              cclan/clan.json  registry.json  dns.txt     │  確定性輸出，進 git
  ├──────────────────────────────────────────────────────────────────┤
  │ L1  clan              inventory、vars、machines install/update、   │  真正做事的引擎
  │                       borgbackup、monitoring、sshd、iroh、mesh     │
  │     @cclan/sibian     serve.py、頁面、iroh-relay、Caddy、hub-data   │
  ├──────────────────────────────────────────────────────────────────┤
  │ L0  NixOS             任何雲或實體機，經 nixos-anywhere 安裝        │
  └──────────────────────────────────────────────────────────────────┘
```

最重要的一條線在 L2 與 L1 之間：CClan 只產出普通的 JSON，由聯邦倉庫的 `clan.nix` 匯入；之後部署的一切都是 clan 的事。每個會改變外部世界的動作都是一條印在螢幕上的命令，使用者可以自己複製重跑。L5 與 L3 之間的契約是 `registry.json`：zuzalu.ink 讀它回答子網域是否可用、顯示訂單進度，CClan 從不需要 zuzalu.ink 的後端程式碼。

## 4. 從申請到建城：zuzalu.ink 的流程怎麼自動化

zuzalu.ink 的五個狀態一一對應到倉庫裡可以算出來的事實，所以 registry 是確定性的，不需要誰手工改狀態：

| 進度頁 | CClan 的 stage | 由什麼決定 | 誰推進到下一步 |
| --- | --- | --- | --- |
| 已提交 | （PR） | 申請成了 `cities/<子網域>.toml` 的一個 PR | 審查者合併 |
| 已通過 | `approved` | 文件在主幹上，但還沒有可部署的節點（獨立城邦尚未聲明機器） | 操作員補上機器 |
| 部署中 | `deploying` | 節點所在機器 clan 還沒裝過（`inventory.json` 無 `installedAt`） | `cclan up --install --write` |
| 待建城 | `ready` | 節點在跑，城號還沒記下 | 主理人建城；`cclan city found` |
| 運行中 | `live` | 城邦文件裡有 `id`（城號） | — |

**提交。** 向導送出的 JSON 就是 `cclan city new --from` 的輸入，欄位一一對應（`sub` 是文件名與子網域，`name` 是顯示名，`plan`/`apps`、`hosting`、`region`、`founder`/`later`、`contact`、`note`）。`cclan city new --from <申請.json> --write` 寫出城邦文件（也可從標準輸入讀）；CI 跑 `cclan check`，審查者看 `cclan plan --against origin/main`。CLI 在寫入之前先用新文件校驗整個聯邦：子網域規則（3 到 30 個小寫字母、數字與單個連字號，與向導相同）、`reserved` 名單、與其他城邦、節點、別名的網域衝突、應用是否在目錄裡、身份號格式。

**放置。** 共享託管的城邦放在它所選機房（`region`）裡還有空位（`capacity`）的節點上，取城邦最少的那個，也可以 `--node` 指定。放置的結果直接寫進文件（`hosting.node = "sg1"`），編譯器從不隱式放置，所以 diff 永遠說明一座城住在哪裡。

**部署。** `cclan up tokyo --write` 會部署 tokyo 所在的共享節點：Caddy 多一個虛擬主機 `tokyo.zuzalu.ink`，`founders.txt` 多一行主理人的身份號。同時更新入口頁所在的機器，因為它發布的 registry 多了一座城，而 zuzalu.ink 的進度頁讀的就是那裡的 stage；入口頁的機器只會被更新，不會因此被安裝。獨立城邦則是先 `--install` 一臺新機器。剛從零裝好的機器，日誌鑰匙與 `installedAt` 都是安裝時才有的，所以等它重啟上線後再跑一次 `cclan up --write`：新的 stage 發布出去，其他節點也開始見證它。

**建城。** 只有主理人自己能建城，因為建城記錄要用主理人的鑰匙簽名，CClan 拿不到也不該拿到那把鑰匙。`cclan city show` 與 `up` 的結尾印出交接步驟：打開城邦地址，用自己的帳號登入；大使館 › 建城；大使館 › 議事 › 城的根基 › 伺服器 › 添加 城邦自己的地址（簽一條 `polis/home`，節點靠它認出這個網域是哪座城，居民的記錄也靠它送到這臺）。之後 `cclan city found tokyo --write` 先問城邦網域的 `/hub/_door`，認得出就記下城號；還認不出時經 ssh 在節點上跑 `sibian-cities`，列出驗得過簽名的 `polis/found`，按 `founders` 找出這座城。記下城號以後，下一次 `cclan up` 會把它寫進獨立節點的 `home.txt`（沒有城的新人打開這個網域就落在這座城；共享節點只有 `home` 指向的那座城才寫），並把主理人從 `founders.txt` 拿掉：建城的權限只用一次。同一次 `up` 也更新入口頁，registry 裡這座城的 stage 變成 `live`。

**部署後再填寫。** 向導允許先不給身份號。這時城邦的 stage 停在 `ready`，`cclan city show` 第一條提示就是 `cclan city founder <城> <身份號> --write`。

## 5. 一個節點在 NixOS 上是什麼

`@cclan/sibian` 把 `setup.sh` 與 `install.sh` 做的事寫成 NixOS 配置：

- **程式碼**：pol 是聯邦 flake 的一個輸入（預設指向 `github:zuchiangmai/pol`，也可以 `git+file://` 指向本機檢出）。`nix/sibian/package.nix` 用 `buildNpmPackage` 跑 `npm run build`，npm 依賴由 `fetchNpmDeps` 照 `package-lock.json` 下載，包括 rollup 與 esbuild 的 Linux 原生二進位（`importNpmLock` 會略過這些平台可選包，實際構建時 Vite 因此失敗，所以不用它）；依賴的雜湊寫在 `cclan.toml` 的 `[sibian] npm_deps_hash`，pol 換了依賴時構建會失敗並印出新的雜湊，抄回去即可。產物的布局與節點上的一樣：`serve.py` 與 `server/` 並列、頁面在 `site/`，`scripts/node/` 留在倉庫裡的位置（`audit.py` 從上兩層引入 `server/`）。`nix flake update pol` 就是讓所有節點在下次 `cclan up` 換到新版本；回滾是 NixOS 的上一代，而不是 `cp -al` 的手工備份。
- **服務**：`sibian.service` 是 `Type=notify`（`serve.py` 讀完盤才發 `READY=1`），沿用 `site.service` 的全部加固項；`SIBIAN_SITE` 指向商店裡的頁面，`--keep /var/lib/sibian/hub-data`。iroh 中繼的版本從 pol 的 `wasm/near/Cargo.toml` 讀出，下載官方靜態發布並核對 `install.sh` 寫死的同一組 SHA-256。Caddy 是唯一監聽 80/443 的程式，為節點網域、每座城的網域與別名各開一個虛擬主機，預設行為正是 `serve.py` 需要的（WebSocket 原樣轉、長輪詢不設超時）。
- **hub-data 的運營者文件**：啟動前 `prepare.py` 從配置寫出 `base.txt`、`home.txt`、`founders.txt`、`reserved.txt`、`blocked.txt`、`ai.txt`、`stt.txt`、`pages.txt`、`tlog/witnesses.json`、`tlog/watch.json` 與伺服器自己的 API 鑰匙，規格裡沒有的就刪掉。記錄、網站、錄音、城的鑰匙與日誌的葉子一概不碰，它們屬於簽了名的人。唯一不覆蓋的是 `tlog/log.json`：只在還沒有時從 clan vars 放一份進去。
- **備份**：`hub-data` 登記為 `clan.core.state.sibian`，每晚經 borgbackup 送到公地的金庫。
- **工具**：節點上有 `sibian-cities`（這臺上建立過的城）、`sibian-status` 與 `sibian-audit`（pol 自己的 `status.py` 與 `audit.py`）。

## 6. 日誌鏈與聯邦見證

每臺 pol 節點有一條透明日誌（`server/tlog.py`，照 RFC 6962 與 C2SP 的 signed-note、tlog-checkpoint、tlog-witness），可以請別的伺服器替它的檢查點連署：伺服器若給不同的人看不同的歷史，見證人只會為其中一條連署，分叉就藏不住。今天線上兩臺節點的見證數都是 0（`/log/key` 的 `witnesses: []`），因為見證人要運營者一臺一臺手寫進 `witnesses.json` 與 `watch.json`，或等兩座城的協調者互相建交。

CClan 把它變成聯邦的預設：**每個節點見證其他每個節點與每個對等節點，並請它們見證自己**，每個節點要求 `witness.quorum` 份連署。做到這一點的關鍵是讓日誌的鑰匙在節點啟動之前就存在。clan vars 生成器 `sibian-log` 用與 `tlog.py` 完全相同的公式生成 `log.json`（秘密）與 `log.vkey`、`witness.vkey`（公開，提交在 `vars/per-machine/<機器>/sibian-log/`）。編譯器讀這些公開值，把每個節點的見證名單編進其他節點的設定；新節點第一次 `clan vars generate` 之後，`cclan up` 會再編譯一次，於是所有節點在切換之前就知道新來的是誰。pol 自己也認這條路：`server/tlog.py` 的 `tlog_open` 寫明部署器可以在第一次開機前寫好鑰匙（「clan 的 vars」），`log.json` 裡還沒有 `opened`、盤上還沒有葉子時照常打開，第一片葉子落盤後才記下 `opened`。Docker 驗證裡，每個節點都用 clan vars 真實生成的 `log.json` 從 Nix 商店啟動 `serve.py`：`/log/key` 正是 vars 裡公開的那把，而且兩個節點在幾秒內互相連署了對方的檢查點（見第 12 節）。

日誌的來源（origin）一旦定下就不能變，變了就是另一條日誌。所以生成器的 `validation` 只綁定 origin，`cclan doctor` 會在規格的 `log_origin` 與 vars 裡的鑰匙不一致時報錯，`cclan status` 會在節點實際的 `/log/key` 與 vars 不一致時報 `mismatch`。

## 7. 搬入既有節點

4Seas 今天跑在 exe.dev 的虛擬機上，日誌的來源是 `sibian-os.exe.xyz/log`，已經有一萬五千多片葉子。搬進 clan 時不能讓它變成一條新日誌：

1. 城邦文件寫 `log_origin = "sibian-os.exe.xyz/log"`、`import = "sibian-os.exe.xyz"`（範例的 `chiangmai.toml` 就是這樣）。
2. `cclan up chiangmai --install --write` 裝好新機器。
3. `cclan node import chiangmai --write`：經 ssh 讀舊節點的 `tlog/log.json`，在 Go 裡用同一套公式算出 vkey 並核對 origin，把三個值放進 clan vars；停下新節點的 `serve.py`，經 tar over ssh 搬 `hub-data`，再啟動。
4. 把網域指向新機器（`cclan dns`），`cclan gen --write && cclan up --write`：其他節點從此見證的就是這條舊日誌。

## 8. 對應到 clan 的原語

| CClan 概念 | clan 機制 |
| --- | --- |
| 聯邦 | `meta.name`、`meta.domain` = `infra_domain`（機器全名 `<機器>.<infra_domain>`） |
| 機器 | `inventory.machines.<id>`：公地 `<聯邦>-<機器>`，城邦 `<城>-<機器>`；標籤 `cclan`、`cclan-commons`/`cclan-city`、`city-<城>`、`cclan-node`、`provider-*`、`region-*` |
| 節點 | 一個 `@cclan/sibian` 實例 `cclan-sibian`，角色 `node`，每臺節點機器一份設定 |
| 日誌鑰匙 | vars 生成器 `sibian-log`：秘密 `log.json`，公開 `log.vkey`、`witness.vkey` |
| 伺服器的 AI 鑰匙 | vars 生成器 `sibian-keys`，prompt 一次、加密保存（城邦通常在大使館配自己的） |
| 下單臺與 registry | `@cclan/portal`：靜態站或目錄頁，發布 `/.well-known/cclan/registry.json`，可把 `/api/*` 轉給訂單後端 |
| 操作員與管家的 SSH | clan-core `sshd`：操作員在角色層，管家在 `tags."city-<城>"` |
| 秘密的解密權 | `vars.settings.recipients.hosts.<機器>` = 操作員加該城邦管家 |
| 部署目標 | `deploy.targetHost`、clan-core `internet`；沒有公網地址的機器走 `p2p-ssh-iroh` |
| 備份與監控 | clan-core `borgbackup`、`monitoring`，`hub-data` 是 `clan.core.state` |

CClan 在 clan 之上真正新增的只有三樣：城邦與節點的領域模型及其生命週期、按城邦切分的多租戶規則、以及聯邦範圍的見證拓撲。

## 9. 多租戶

共享節點是公地的機器，只有操作員能登入與解密；城邦的居民、協調者與這臺機器毫無關係，這些人的權限都在簽了名的記錄裡，由 `serve.py` 自己按記錄算。獨立城邦可以有管家：管家的 SSH 公鑰經 per-tag settings 只下發到這座城的機器，同一把鑰匙也是這些機器秘密的 age 接收者，所以 4Seas 的管家拿不到任何共享節點或別的城邦的秘密。`cclan`、`city-`、`node-`、`region-`、`provider-` 這幾個標籤前綴保留給編譯器，城邦文件不能自己貼。

多租戶還有一條來自 pol 自己的邊界：**一臺伺服器歸一座城**。`home.txt` 寫著它歸哪座城，只有那座城的居民（加上它還空著的待領簽證）能在這臺伺服器上發布園地與代碼網站、佔用短名、取鏈接卡片（`server/city.py` 的 `hosts_home` 與 `lives_home`，`hub.py`、`did.py`、`link.py`、`podplat.py` 都照它把關）；沒寫 `home.txt` 的伺服器誰都不給。記錄、活動、入城與見證不受影響。所以共享節點上，只有 `[nodes.<名稱>] home` 指向的那座城有園地；其他城選了 `garden`，`cclan check` 會逐城提醒，並建議讓它成為節點的 home 或給它獨立節點。這是 pol 多城架構還沒有回答的問題（一臺伺服器怎樣同時替幾座城存園地與短名），CClan 只把它說清楚，不繞過它。

## 10. 為什麼是「編譯器加指揮者」

計劃必須可審查：輸出不含任何與時間有關的內容（快閃城市的階段由 CLI 執行時算，registry 只寫窗口），所以 `cclan gen --write` 之後的 `git diff` 就是 clan 層面的精確變更。城邦文件要讓不寫 Nix 的人也能讀寫：TOML 帶註釋，自帶的解析器記住行號，錯誤總能指到 `cities/tokyo.toml:12`，拼錯的鍵會建議正確的名字。生成物對 clan 完全原生，`clan.nix` 一行匯入，人仍可在下面寫任何 clan 理解的東西（例如讓某個節點跑 pol 的另一個分支：`cclan.sibian.package = inputs.cclan.lib.sibian pkgs inputs.sibian-next`）。

`cclan plan` 做精確的影響分析：`@cclan/sibian` 只讀本機的設定，所以只有設定真的變了的機器才需要重新部署。在共享節點上加一座城，只影響那個節點（Caddy 與 founders.txt）和入口頁（registry）；加一個新節點，則會影響所有節點，因為每個節點的見證名單都多了一個，這正是想要的結果。

## 11. 運維

- `cclan status`：每個節點的 `/_node`（跑的是哪份 `serve.py`，與 flake 鎖定的 pol 版本算出的程式碼指紋比對；運行時間、日誌大小、讀到的見證人數與應有的數目）、`/log/key`（是否就是 vars 裡的鑰匙）、`/log/checkpoint?cosigned=1`（最新的檢查點實際有幾份連署：見證人寫進了設定不等於真的在連署，這一項才說明聯邦見證在運轉）、每座城每個網域的 `/hub/_door`（是不是記錄裡的那座城），以及證書剩餘天數。任何一項失敗以 1 退出，可以放進 cron。
- `cclan audit`：用本機的 pol 檢出跑它自己的 `audit.py`，對每個節點帶上每座已建城邦的 `--tag polis:<城號前 16 位>`：檢查點簽名、整棵 Merkle 樹、每個見證人的連署、與上次審計的一致性、每座城的記錄全在日誌裡。它不信任任何節點，包括 CClan 自己部署的。
- `cclan doctor`：工具鏈、身份、flake 是否有 `cclan` 與 `pol` 輸入、鎖定的 pol 版本是否在 `rad/main` 上（pol 的規矩：只上線推上 `rad/main` 的提交）、日誌來源是否漂移。
- `cclan up` 在本地分支落後上游時拒絕執行：兩個操作員從不同的檢出部署會互相覆蓋，倉庫是唯一要對齊的地方。這是 pol「上線前先看一眼別人」那條規矩的聲明式版本。
- `cclan sunset`：快閃城市關閉後，統計居民（居民的簽證、紀念章與園地是自己手裡的簽名記錄）、最後一次備份節點、把城邦標為歸檔、重新生成。共享節點上它的網域從 Caddy 拿掉，記錄留在原處；友城的伺服器本來就保有它的鏡像。

## 12. 驗證

Go 部分只依賴標準庫，`go test ./...` 覆蓋 TOML 解析、規格校驗（每種錯誤都斷言文件與行號）、提醒、編譯輸出（`examples/zuzalu/cclan/` 與聯邦模板的 `cclan/` 都是 golden 文件）、生命週期與 stage、見證拓撲、計劃的影響分析（包括一座城帶上入口頁），以及每條命令的端到端行為（以記錄器代替 clan 與 ssh、以假的 HTTP 代替網絡，`status` 的連署計數也在其中）。`node import` 的測試用 `logkey.py` 生成的真實 `log.json` 斷言 Go 算出的 vkey 與 `tlog.py` 相同。

CClan 對 pol 的每個假設都對照 `rad/main` 的原始碼核對過：`log.json` 的欄位與 `opened` 規則、`witnesses.json` 與 `watch.json` 的格式、`/log/key`、`/_node` 與 `code_rev` 的公式、`/hub/_door`、`record.py` 的 `fingerprint` 與 `intact`、hub-data 裡每個運營者文件的含義、`serve.py` 的參數與 `SIBIAN_*` 環境變數、`site.service` 的加固項、iroh 中繼的版本與 SHA-256。組出的每條 `clan` 命令（`vars generate`、`vars get`、`vars set`、`machines init-hardware-config`、`templates apply disk`、`machines install`、`machines update`、`backups create`、`ssh`）也都對照當前 clan-cli 的參數核對過，`installedAt` 確實是 `clan machines install` 寫進 `inventory.json` 的。

`tests/eval.sh` 把範例聯邦交給真實的 clan-core：用 pol 的一個提交作為輸入，跑完所有 vars 生成器，再把每臺機器求值到 `system.build.toplevel`，並印出每臺機器的 root 授權金鑰、`serve.py` 的啟動命令與 Caddy 的虛擬主機。`BUILD=1` 時再走到運行：構建 pol（`npm run build`）與 iroh 中繼，像真機器那樣啟動範例的每個節點（clan vars 生成的 `log.json`、`prepare.py` 寫的 hub-data、Nix 商店裡的 `serve.py`，見證人的地址換成 127.0.0.1），檢查每個節點的 `/log/key` 就是 vars 裡公開的那把，等到每個節點最新的檢查點都有它要求的連署，再用包裡的 `audit.py` 審計每個節點、用 `sibian-cities` 讀它的 hub-data。`tests/docker-eval.sh` 在沒有 Nix 的機器上於 Docker 裡做同一件事，預設測 pol 的 `rad/main`。

Docker 驗證的當前狀態：範例的三臺機器都求值到完整的 NixOS 系統；構建與運行這一段尚未跑通（見 walkthrough 第 7 節），所以節點互相連署目前只有設計與單元測試，沒有實測。

## 13. 已知限制與下一步

- 範例的城號、建城者與日誌鑰匙是公開資料；機器地址與 tokyo 的身份號是虛構的。
- 一臺 pol 伺服器歸一座城（第 9 節）：共享節點上只有 `home` 那座城能發布園地與代碼網站、佔用短名，其他城選了 `garden` 也用不了，`cclan check` 會提醒。要讓幾座城真正共用一臺伺服器，需要 pol 自己的多城設計。
- 城邦選的應用（`plan`、`apps`）目前只進 registry，pol 的伺服器還沒有讀取「預設安裝哪些應用」的介面；建城後由協調者在集市裡安裝。pol 一旦提供（例如一份 `apps.txt`），只需在 `prepare.py` 多寫一個文件。
- pol 的「只做城的伺服器」（`setup.sh --city-only` 與 `app.txt`：不出頁面、不跑 iroh 中繼、首頁轉去別處）CClan 還沒有建模，每個節點都是全功能節點。
- `cclan city found` 的 ssh 退路需要機器有公網地址；只經 iroh 觸及的機器請用 `--id`。
- 還沒有在真實伺服器上 `clan machines install` 過；節點之間的互相連署是在 Docker 裡經 127.0.0.1 驗證的，沒有經過公網、DNS 與 Caddy 的證書。
- 下一步最值得做的是 pico 式的 SSH 入口：讓 zuzalu.ink 的後端（或主理人自己）以 `ssh apply.zuzalu.ink new < order.json` 提交申請，服務端以 `cclan city new --from -` 寫出文件並開 PR，把 zuzalu.ink 的「部署中」也交給機器推進。
