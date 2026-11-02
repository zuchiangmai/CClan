# CClan 架構設計

CClan（Community Clan）是一套讓多個城邦（社區）以聲明式方式自動部署的系統。一個聯邦倉庫描述整個網絡：聯邦共享的公地服務寫在 `cclan.toml`，每個城邦一個文件 `cities/<name>.toml`。CClan 把這些聲明編譯成 [clan](https://clan.lol/) 原生的 inventory，然後由 clan 完成生成秘密、安裝系統、更新機器、備份與聯網的全部工作。本文說明這套設計的出發點、分層、每一個決定背後的理由，以及它如何對應到 clan 的原語。

## 1. 出發點：從一個城邦到一個聯邦

4Seas 目前的單城邦實現由幾個彼此獨立的部分拼成：Community Account System（帳戶、積分、簽到，FastAPI 加 PostgreSQL）、CommunityOS（場地、活動、成員，Next.js 跑在 Cloudflare Pages 與 D1 上）、coliving 應用、Telegram bot 與首頁。翻看 CommunityOS 的部署文檔就能看到成本所在：D1 綁定要用 API 手動 PATCH 到 Pages 項目上，秘密散落在幾個開發者本機的 `.env` 裡，管理員要靠一條手寫的 SQL 提權，遷移、灌數據、驗證都是逐條命令。這些步驟對一個城邦來說是可以忍受的手工勞動，但每多一個城邦，同樣的勞動就要再做一遍，而且每一遍都依賴某個人的記憶。

另一方面，Zuzalu 的身份層已經是聯邦形態。4seas-community 維護的 `did-method-zu` 是 `did:plc` 換了方法名與目錄的分支，目錄就在 `plc.zuzalu.ink`。這意味著 zuzalu.ink 背後是一個 AT Protocol 網絡：身份（DID）在共享的 PLC 目錄裡，每個人的數據住在某個 PDS 上，前端與索引服務從 relay 讀取全網的事件流。在這個圖景裡，一個城邦最核心的基礎設施就是它自己的 PDS（本文推斷 `pol.4seas.xyz` 即 4Seas 這一角色的實例，`pol` 取自 polis），城邦居民的 handle 掛在城邦自己的網域下，例如 `alice.4seas.xyz`，而 DID 由聯邦共享的目錄簽發。

所以 CClan 要解決的問題可以用一句話說清楚：讓「再開一個城邦」從一連串需要專人記憶的手工操作，變成在倉庫裡新增一個文件、審查一個計劃、執行一條命令；讓快閃城市（pop-up city）的開張與收尾都是有日期、可預期、可重放的流程；並且所有這些都建立在 clan 之上，而不是另起爐灶。

## 2. 名詞

聯邦（federation）是一個網絡及其公地，例如 Zuzalu，網域 `zuzalu.ink`。公地（commons）是聯邦自己運營的機器與服務：PLC 目錄、聯邦入口頁、registry、relay、備份金庫、監控、mesh 控制器。城邦（city）是一個社區，可以是常設的（permanent，例如 4Seas），也可以是快閃的（popup，有開放與關閉日期）。機器（machine）是一台伺服器，歸屬於且僅歸屬於一個城邦或公地。塊（block）是一個可部署的服務單元，例如 pds、portal、plc 或任意容器 app。操作員（operator）是聯邦層面的運維者，能登入所有機器、解密所有秘密；管家（steward）是某個城邦的運維者，只能登入本城邦的機器、只能解密本城邦的秘密。公民（citizen）是在城邦 PDS 上擁有帳號的人。

## 3. 分層

```
  ┌──────────────────────────────────────────────────────────────────┐
  │ L4  cclan CLI         plan / up / status / dns / invite / sunset │  人與 CI 的介面
  ├──────────────────────────────────────────────────────────────────┤
  │ L3  聲明              cclan.toml + cities/*.toml                  │  唯一事實來源，進 git
  ├──────────────────────────────────────────────────────────────────┤
  │ L2  編譯              cclan/clan.json  registry.json  dns.txt     │  確定性輸出，進 git
  ├──────────────────────────────────────────────────────────────────┤
  │ L1  clan              inventory、clanServices、vars、exports、     │  真正做事的引擎
  │                       networking、machines install/update、backups │
  │     @cclan/*          base、pds、portal、plc、app 五個 clanService  │
  ├──────────────────────────────────────────────────────────────────┤
  │ L0  NixOS             任何雲或實體機，經 nixos-anywhere 安裝        │
  └──────────────────────────────────────────────────────────────────┘
```

這個分層裡最重要的一條線畫在 L2 與 L1 之間：CClan 只負責把城邦的語言翻譯成 clan 的語言，翻譯的產物是普通的 JSON 文件，由聯邦倉庫的 `clan.nix` 匯入；從那一刻起，部署相關的一切都是 clan 的事。CClan 從不自己連線到機器、從不自己加密任何秘密、從不自己執行 `nixos-rebuild`。每一個會改變外部世界的動作都是一條印在螢幕上的 `clan` 命令，使用者隨時可以自己複製出來重跑。這樣做的好處是，clan 的每一項改進（更安全的更新、iroh 打洞、證書化的主機金鑰）都會自動惠及 CClan，而 CClan 的程式碼只需要關心城邦本身的語義。

## 4. 為什麼是「編譯器加指揮者」

設計時考慮過兩條路。第一條是把城邦模型寫成 clan 之上的 Nix 模組，在求值時展開；第二條是把模型寫在一個獨立的聲明格式裡，由 CLI 編譯成 clan 的 inventory。最後選了第二條，理由有三個。

第一，計劃必須可審查。CClan 的編譯輸出是確定性的，不包含任何與時間有關的內容（城邦處於什麼階段是 CLI 在執行時算出來的，從不寫進產物），所以 `cclan gen --write` 之後的 `git diff` 就是一份精確的 clan 層面變更清單。一個城邦的創辦者提交 PR，審查者在 diff 裡看到的就是 clan 將要做的事：多了哪台機器、哪個實例的設定變了、誰能解密哪台機器的秘密。若把展開放在 Nix 求值裡，這些變化就藏在求值結果中，只能靠另外的工具去挖。

第二，城邦的聲明應該讓不寫 Nix 的人也能讀寫。快閃城市的組織者需要表達的是名字、網域、日期、伺服器地址和要跑哪些服務，TOML 足以表達這些，而且能寫註釋。CClan 自帶一個只依賴 Go 標準庫的 TOML 解析器，它記住每個鍵所在的行，因此校驗錯誤總能指到 `cities/4seas.toml:12` 這樣的位置，並對拼錯的鍵給出建議（「did you mean city.timezone?」）。同樣的文件 Nix 的 `builtins.fromTOML` 也能讀，日期一律寫成字串，避開 Nix 對 TOML 日期的限制。

第三，生成的產物對 clan 是完全原生的。`cclan/clan.json` 的結構就是 `clan.nix` 本身的結構（`meta`、`vars.settings`、`inventory.machines`、`inventory.instances`），聯邦倉庫的 `clan.nix` 只需一行 `imports = [ (builtins.fromJSON (builtins.readFile ./cclan/clan.json)) ]`。人可以在 `clan.nix` 裡繼續寫任何 clan 理解的東西，例如給某台機器覆寫 PDS 套件，它會和生成的內容在 Nix 模組系統中合併。clan 自己的 GUI 與 API 寫入的 `inventory.json`（例如安裝時間 `installedAt`）也照常合併，互不覆蓋。

## 5. 對應到 clan 的原語

下表是 CClan 每個概念落到 clan 上的具體機制。表中的名稱都是真實的 clan-core 服務與選項，已經用 clan-core 的最新版本完整求值驗證過（見第 13 節）。

| CClan 概念 | clan 機制 |
| --- | --- |
| 聯邦 | `meta.name` = 聯邦名稱，`meta.domain` = `infra_domain`（機器的完整名稱是 `<機器>.<infra_domain>`，sshd 的主機證書也簽給這個名字） |
| 機器歸屬 | `inventory.machines.<id>`，ID 為 `<城邦>-<機器>`，並帶上 `cclan`、`cclan-city`／`cclan-commons`、`city-<城邦>`、`provider-*`、`region-*` 標籤 |
| 部署目標 | `deploy.targetHost`，加上 clan-core 的 `internet` 服務；沒有公網地址的機器（例如快閃城市場地裡的小主機）走 `p2p-ssh-iroh` 打洞 |
| 操作員與管家的 SSH 權限 | clan-core 的 `sshd` 服務：操作員的金鑰放在角色層 settings，管家的金鑰放在 `tags."city-<城邦>".settings`，於是只會下發到該城邦的機器 |
| 秘密的解密權 | `vars.settings.recipients.default` = 操作員，`recipients.hosts.<機器>` = 操作員加該城邦管家；age 後端原生接受 ssh-ed25519 公鑰作為接收者 |
| root 密碼 | clan-core 的 `users` 服務，`prompt = false`，隨機生成，用 `clan vars get` 讀取 |
| 城邦的服務 | `@cclan/pds`、`@cclan/portal`、`@cclan/app` 的實例，名稱為 `<城邦>-<塊>` |
| 公地的服務 | `@cclan/plc`、`@cclan/portal`、`@cclan/app`，加上 clan-core 的 `borgbackup`、`monitoring`、`wireguard` |
| 服務的秘密 | 每個服務自帶 clan vars 生成器（`cclan-pds`、`cclan-plc`、`cclan-<實例>`），隨機秘密由腳本生成，外部憑據用 prompt 讓人輸入一次後加密保存 |
| 資料庫與備份 | `clan.core.postgresql`（建庫建用戶、備份前自動 `pg_dump`、還原時停服務）與 `clan.core.state`（卷目錄），`clan backups create` 統一處理 |
| 服務發現 | 每個 @cclan 服務經 `mkExports` 輸出 `endpoints.hosts`，clan 的 `pki` 等服務可以直接消費 |

這張表也說明了 CClan 在 clan 之上真正新增的只有三樣東西：城邦與聯邦的領域模型及其生命週期、按城邦切分的多租戶規則、以及面向社區的操作體驗。其餘全部是 clan 已有的能力。

## 6. 多租戶與「SSH 金鑰即身份」

pico.sh 的理念是你的 SSH 金鑰就是你的身份，CClan 把這一點貫徹到底。一個管家在城邦文件裡只聲明一把 SSH 公鑰，這把鑰匙同時決定兩件事：它被寫進本城邦每台機器的 root `authorized_keys`，也被寫進本城邦每台機器的 age 接收者名單。clan 的 age 後端對每個接收者執行 `age -r`，而 age 原生接受 `ssh-ed25519` 與 `ssh-rsa` 公鑰，所以管家用自己的 `~/.ssh/id_ed25519` 就能解密本城邦的秘密；當本機沒有其他 age 身份時，`cclan up` 會自動以 `AGE_KEYFILE` 指向這把私鑰傳給 clan。需要硬體金鑰的人可以另外填 `age`，此時以 age 接收者為準。

隔離是結構性的。clan 的 age 後端採用金鑰間接：每台機器有自己的 age 金鑰對，機器私鑰被加密給該機器的接收者名單，秘密則加密給機器公鑰。CClan 為每台城邦機器生成獨立的 `recipients.hosts` 條目，內容是操作員加上該城邦的管家，於是 4Seas 的管家拿不到 Lanna 任何機器的私鑰，自然也解不開 Lanna 的任何秘密。SSH 這一側靠的是 clan inventory 的 per-tag settings：只有帶著 `city-4seas` 標籤的機器才會合併到 4Seas 管家的金鑰。為了不讓某個城邦在自己的文件裡給機器貼上別人的標籤來竊取設定，`cclan`、`city-`、`region-`、`provider-` 這幾個前綴是保留的，校驗器會直接拒絕。同理，每台機器只能屬於一個城邦或公地，機器名稱全域唯一，主機名、handle 網域、同一台機器上的端口都做了衝突檢查。

## 7. 身份層與 AT Protocol

聯邦的 `[identity]` 描述所有城邦共同加入的 AT Protocol 網絡：DID 方法（Zuzalu 是 `zu`）、PLC 目錄的地址、AppView、檢舉服務以及 relay。這些值被編譯進每個城邦 PDS 的設定，所以一個城邦的 PDS 天生就知道該向哪個目錄註冊身份、該通知哪個 relay 來抓取。

`@cclan/pds` 基於 nixpkgs 的 `services.bluesky-pds`。PDS 的三個秘密（JWT 秘鑰、管理員密碼、secp256k1 輪換私鑰）由 clan vars 生成器產生，輪換私鑰的提取方式與上游安裝腳本相同，是從 DER 編碼中取出 32 字節的純私鑰並轉成十六進位。PDS 主機名（預設 `pol.<城邦網域>`）拿普通證書；每個 handle 子網域（例如 `alice.4seas.xyz`）則由 Caddy 的 on-demand TLS 在首次握手時申請，申請前先問 PDS 的 `/tls-check` 這個 handle 是否真的存在，這也是上游 PDS 官方部署的做法。PDS 的數據目錄登記為 `clan.core.state`，進入每晚的備份。

這裡有一個必須誠實說明的地方：nixpkgs 裡的 PDS 只會簽發 `did:plc`，而 `plc.zuzalu.ink` 會拒絕任何不是 `did:zu` 的識別符。因此 did:zu 聯邦需要一個能簽發 `did:zu` 的 PDS 構建。`@cclan/pds` 在這種情況下會在求值時發出明確的警告，提示把 `services.bluesky-pds.package` 指向對應的構建；替換方式是在 `clan.nix` 裡給那台機器加一行設定，不需要改動 CClan。PLC 目錄本身（`@cclan/plc`）以容器運行 did-method-plc 的伺服器映像，資料庫憑據以 `DB_CREDS_JSON` 的 JSON 形式注入並在啟動時遷移，這正是該伺服器 `service/index.js` 的介面。

聯邦的 registry 是城邦與外界之間的契約。它列出聯邦的身份參數、公地的端點，以及每個城邦的網域、類型、狀態、開放窗口、PDS 地址、handle 網域、是否需要邀請碼和公開的 app。公地的 portal 把它發布在 `/.well-known/cclan/registry.json` 並允許跨域讀取。前端在註冊流程裡從這裡列出可選的城邦，relay 從這裡知道該抓取哪些 PDS。registry 裡刻意沒有「當前階段」這種會隨時間變化的欄位，消費者用開放窗口與狀態自行推導，這樣它和其他產物一樣是確定性的。

## 8. 生命週期

城邦的階段由聲明與日期共同決定。沒有機器的城邦是 draft；快閃城市在開放日之前是 upcoming，窗口之內是 live，關閉日之後若尚未歸檔就是 sunset；常設城市一旦有機器就是 live；聲明了 `status = "archived"` 的城邦是 archived。時間邊界按城邦自己的時區計算：開放日當地零點開始，關閉日當地午夜結束。

階段直接決定 CLI 的行為。`cclan up` 會略過 archived 與 draft 的城邦；對已經關閉的快閃城市，如果被點名部署會直接拒絕，並提示執行 `cclan sunset` 或明確加上 `--force`。`cclan check` 會對進入 sunset 的城邦發出提醒。`cclan sunset <城邦>` 是收尾流程：先統計該城邦 PDS 上的帳號數量，提醒想留在聯邦的公民先把帳號遷移到另一個城邦的 PDS（AT Protocol 的帳號遷移會保留同一個 DID，只改變 PDS 與 handle），然後對每台機器做最後一次 `clan backups create`，把城邦文件裡的狀態改成 archived，再重新生成。歸檔的城邦從 inventory 消失，機器可以在服務商那裡刪除，但它仍留在 registry 裡，聯邦的歷史因此保持可讀。範例中的 `montenegro` 就是第一個 Zuzalu 的歸檔記錄。

## 9. 把 zuzalu.ink 的流程自動化

現有前端的流程可以拆成兩條。一條是「開城」：有人想在某地辦一個 Zu 城邦，需要網域、伺服器、帳戶系統、活動系統、入口頁，然後由懂行的人一步步搭起來。另一條是「入籍」：居民在前端選擇城邦、註冊帳號、得到 handle。CClan 把兩條都改成了聲明驅動。

開城流程對應的是倉庫裡的一次 PR。創辦者執行 `cclan city new lanna --domain lanna.zuzalu.ink --popup --opens 2027-01-10 --closes 2027-03-10 --host 192.0.2.44`，CLI 在寫入之前就用新文件校驗整個聯邦（網域、主機名、handle 網域是否與其他城邦衝突），預設把創辦者自己的 SSH 公鑰設為第一位管家；加上 `--write` 才真正寫入。快閃城市可以直接借用聯邦網域的子網域，所以連網域都不必買。PR 的 CI 只需跑 `cclan check`，它在任何問題或產物過期時都以非零碼退出；審查者用 `cclan plan --against origin/main` 看到這個 PR 會給 clan inventory 帶來的全部變化，以及合併後需要重新部署哪些機器。合併後，`cclan up lanna --install --write` 依序執行硬體偵測、磁碟佈局、安裝（由 clan 調用 nixos-anywhere）；之後的每次變更都是 `clan vars generate` 加 `clan machines update`。`cclan dns lanna` 列出每個公開名稱需要的記錄並即時查驗（這是 pico 的 `dns-check` 的對應物），`cclan status` 對每個端點做 HTTPS 探測並報告證書剩餘天數。

對照 CommunityOS 的手工部署，可以看到每一步去了哪裡：手動建立 D1 並 PATCH 綁定，變成了 `postgres = true` 一個欄位，由 `clan.core.postgresql` 建庫並納入備份；散落在本機 `.env` 的秘密，變成了加密後進 git 的 clan vars，隨機值由生成器產生，外部憑據（例如 Telegram bot token、SMTP 密碼）在第一次 `clan vars generate` 時詢問一次；健康檢查清單變成了 `cclan status`；DNS 與 TLS 變成了 `cclan dns` 和 Caddy 的自動證書。

入籍流程則由 registry 與邀請碼驅動。城邦上線後，它的 PDS 自動出現在聯邦 registry 裡，前端無需任何人工配置就能列出它；`invites = "required"` 的城邦由管家執行 `cclan invite <城邦> --count 20 --write` 生成邀請碼，CLI 透過 `clan vars get` 讀出 PDS 管理員密碼（因此只有該城邦的管家與操作員能做到），再呼叫 `com.atproto.server.createInviteCodes`。

## 10. 網關、網路與 DNS

每台 CClan 機器上只有 Caddy 監聽 80 與 443。這是一條刻意的規則：web 類的塊都把自己登記為 Caddy 的虛擬主機，而 clan-core 裡自帶 nginx 的服務（例如 monitoring 的服務端）會被 `@cclan/base` 自動移到 `127.0.0.1:8080`，它的每個虛擬主機名再由 Caddy 反向代理過去，monitoring 的客戶端因此改用 HTTPS 上報。這讓公地只用一台 hub 機器就能同時運行入口頁、PLC 目錄、relay 與監控，而所有名稱都有自動證書。

可達性有三層。有公網地址的機器直接以 `deploy.targetHost` 部署；`p2p-ssh-iroh` 對所有機器開啟，沒有公網地址或位於 NAT 之後的機器（快閃城市場地裡的小主機很常見）也能被 `clan machines update` 觸及，無需端口轉發；可選的 WireGuard mesh 以公地機器為控制器，把所有城邦機器連成私有網絡，啟用後備份流量改走 mesh。`cclan/dns.txt` 列出聯邦需要的全部公開記錄：每個服務主機名、每個 handle 網域的萬用記錄、以及每台機器在 `infra_domain` 下的名稱（sshd 的主機證書與監控上報都用它）。機器的 `host` 是網域名稱而非 IP 時，記錄改為 CNAME，在網域頂點則改為 ALIAS。

## 11. 部署管線與計劃

`cclan up` 的步驟是固定的：若生成的產物過期就先重新生成；帶 `--install` 時，對 clan 從未安裝過的機器依次執行 `clan machines init-hardware-config`、以 `clan templates apply disk ext4-single-disk` 寫入磁碟佈局、`clan machines install`；最後對所有已安裝的機器執行 `clan vars generate` 與 `clan machines update`。是否已安裝以 clan 在 `inventory.json` 裡記錄的 `installedAt` 為準。不帶 `--write` 時只印出這張步驟表；帶上之後每一步執行前都會印出完整命令，任何一步失敗就停下，修好後重跑同一條命令即可，已完成的步驟要嘛被略過，要嘛重做也無害。

`cclan plan` 的價值在於讓人相信它。它在結構層面比較新舊兩份 `clan.json`，列出新增、刪除或變更的機器、實例與秘密範圍，並推導需要重新部署哪些機器。推導刻意做得精確：大多數服務（CClan 自己的五個服務，以及 `users`、`internet`、`p2p-ssh-iroh`、`sshd`）只讀取機器自身的設定，因此只有「這台機器在該實例中看到的角色、角色設定、標籤設定與機器設定」發生變化時，它才被列入；`borgbackup` 與 `monitoring` 的服務端知道所有客戶端，所以成員變動時連帶服務端；WireGuard 這類成員彼此可見的服務，以及任何 CClan 不認識的服務，則保守地把全部成員列入。於是在一個有幾十個城邦的聯邦裡新增一個城邦，計劃只會要求部署那個新城邦的機器與確實受影響的公地機器，而不是整個網絡。

## 12. 運維

日常運維都落在少數幾條命令上。`cclan status` 適合放進 cron，任何端點失敗都以非零碼退出；證書剩餘不足兩週時會被標記。`cclan dns` 在換伺服器或新增 handle 網域後確認記錄生效。備份由 clan 的 borgbackup 服務負責，每台城邦機器每晚把狀態送到公地的金庫，PostgreSQL 在備份前自動 `pg_dump`，還原用 `clan backups restore`。監控由 clan 的 monitoring 服務提供，所有機器都是客戶端。`cclan doctor` 檢查 Nix、clan、git、SSH 金鑰是否屬於某個操作員或管家、age 身份是否可用、以及 flake 是否帶有 `cclan` 輸入、`clan.nix` 是否匯入了生成的文件。`cclan ssh 4seas`、`cclan ssh lanna/venue`、`cclan ssh commons/hub` 透過 clan 開一個 shell。

## 13. 驗證

這套設計的每一層都經過實際驗證，而不只是紙上推演。Go 部分只依賴標準庫，`go test ./...` 覆蓋了 TOML 解析的語義與錯誤、規格校驗（每種錯誤都斷言了文件與行號）、編譯輸出（倉庫裡提交的 `examples/zuzalu/cclan/` 就是 golden 文件，與編譯器不同步時測試失敗）、生命週期的日期邊界、計劃的影響分析，以及每條 CLI 命令的端到端行為（用記錄器代替 clan、用假的 HTTP 傳輸代替網路）。CClan 的 flake 以 `buildGoModule` 在 nixpkgs 的 Go 上構建並在構建時跑完全部測試。

最關鍵的是 `tests/eval.sh`：它把範例聯邦複製到臨時目錄，接上本地的 CClan 與 clan-core，生成一把一次性的 age 金鑰，用真實的 `clan vars generate` 跑完所有生成器（包括 PDS 的輪換私鑰、PLC 與 app 的資料庫憑據、帶 prompt 的外部憑據、sshd 的主機證書、WireGuard 的網段），然後對每一台機器求值到完整的 NixOS 系統 derivation。範例中的四台機器（公地 hub、4Seas 的 pol、Lanna 的 edge 與 venue）全部通過。腳本同時輸出每台機器最終的 root 授權金鑰，多租戶規則因此是在真實的系統配置上被檢驗的，而不只是在生成的 JSON 上：`4seas-pol` 只接受操作員 alice 與 4Seas 的管家 bob，`lanna-edge` 與 `lanna-venue` 只接受 alice 與 Lanna 的管家 carol，公地的 `zuzalu-hub` 只接受 alice。clan 目前聲明了 `--fake-prompts` 但尚未實作，腳本因此透過 clan 自己的測試鉤子自動回答 prompt。

## 14. 已知限制與下一步

did:zu 需要一個能簽發 `did:zu` 的 PDS 構建，CClan 已為此留好替換位置並在求值時提示，但構建本身屬於 Zuzalu 的 PDS 分支，不在本倉庫內。AppView 目前沒有專門的塊，可以先以 `app` 塊的容器形式運行。備份金庫與監控服務端只能放在公地，城邦不能各自擁有；sops 後端可以選用，但管家與操作員的 sops 使用者仍需按 clan 的方式手動加入，CClan 只為 age 後端自動管理接收者。

下一步最值得做的是兩件事。其一是主權城邦：讓一個城邦擁有自己的倉庫與 clan，只匯入聯邦的 registry 與 CClan 的服務，聯邦倉庫則透過 registry 把它列進網絡，這樣城邦就不必把機器交給聯邦的操作員。其二是 pico 式的 SSH 入口：讓不裝 Nix 的城邦創辦者也能 `ssh apply.zuzalu.ink city new lanna --domain ...`，用自己的 SSH 金鑰作為身份，由服務端代為開出 PR，把開城流程的門檻降到一條 ssh 命令。這兩件事都只需要在現有的編譯器與 registry 之上增加入口，不需要改動分層。
