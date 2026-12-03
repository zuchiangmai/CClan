# CLI 參考

`cclan` 的介面一律是英文：命令、說明、表格、錯誤與提示都是英文，文檔是繁體中文。交互審美取自 [pico.sh](https://pico.sh/)：不帶參數執行時，它像 pico 的首頁一樣先印一行提示符，再是一頁 man page：DESCRIPTION、一條命令接一個 `# =>` 結果的用法、COMMANDS 表、方括號裡的 SEE ALSO。訊息一律小寫，主體放在括號裡，例如 `(tokyo) city written to cities/tokyo.toml`；任何會改變東西的命令預設只顯示它將做什麼，結尾附上 `NOTICE: changes not committed, use --write to save operation`，加上 `--write` 才執行。配色沿用 pico TUI：紫底黑字的標籤，綠色是正常與上線，紅色是失敗，橙色是提醒，品紅色是可以照抄的命令，灰色是次要資訊。輸出不是終端機時不上色，`NO_COLOR` 也會關掉顏色。每個命令都接受 `-h` 與 `--json`；給腳本與 agent 的約定見下面「給腳本與 agent」一節，資料存在哪裡、誰讀得到見 [privacy.md](privacy.md)。

## 全域旗標

| 旗標 | 說明 |
| --- | --- |
| `-C 目錄` | 在指定目錄下執行，向上尋找 `cclan.toml` |
| `--json` | stdout 只有一份 JSON 文件；人讀的輸出、提醒與錯誤（每行一個 JSON 物件）都去 stderr |
| `--offline` | 拒絕一切網路請求與一切 clan、ssh 命令（也可設 `CCLAN_OFFLINE=1`） |
| `--no-input` | 絕不等人：會向人要輸入的一步不執行，改以退出碼 3 結束（也可設 `CCLAN_NO_INPUT=1`） |
| `--no-color` | 不上色 |
| `--write` | 執行會改變東西的操作；對唯讀命令使用會報錯 |
| `--now 日期` | 假設今天是某一天，用來預覽快閃城市在某天的階段 |

## 城

`cclan city new <子網域>` 聲明一座城。常用旗標：`--name`（社區名稱）、`--about`、`--lang`、`--plan gathering|village|minimal`、`--apps +sola,-tape`（在方案上增減，或直接給完整列表）、`--services ai,stt`（城要開的主機服務，預設是所選應用用得到的那些，`none` 表示都不開）、`--admit manual|open`（由主理人逐一放行，或任何人都能入城）、`--handles`（為居民開放 `<名字>.<網域>` 的個人短名）、`--coordinator did:zu:...`（逗號分隔，可給多位）、`--contact`、`--popup --opens --closes`、`--timezone`、`--location`。共享託管時按 `--region` 放在還有空位、城最少的機器上，或用 `--node` 指定；`--dedicated --host <ip> [--disk]` 則聲明一臺自己的機器，你的 SSH 公鑰成為第一位管家。`--from <文件>` 或 `--from -` 讀 zuzalu.ink 送出的申請 JSON，命令列上的旗標優先；申請裡舊的 `founder` 欄位會被當作主理人並提醒一次。寫入前用新文件校驗整個聯邦。

`cclan city ls` 列出每座城的 stage、機器、階段、窗口、網域與方案。`cclan city show <城>` 顯示申請、機器、兩個埠、資料目錄、入城方式、主機服務與它們需要的 API 鑰匙、是否開放短名、主理人、城的 DID，以及下一步該由誰做什麼；`--json` 給出它在 registry 裡的條目（不含聯絡方式）。

`cclan city coordinator <城> <did>` 為城加一位主理人，`--remove` 撤下；主機在建城時任命這些主理人（pol 的 `cities.appoint`），之後的任免在城裡進行。`cclan city found <城>` 在主機生成城的 DID 之後記下它：問城的網域 `/.well-known/pol-city`，把答到的 DID 寫進 `city.did`；`--did` 直接給出。記下之後，下一次 `cclan up` 起主機不再在缺少金鑰文件時建城，還原出錯時會報錯，而不是悄悄生出第二座城。

## 機器

`cclan node ls` 列出共享機器與獨立機器，以及它們的 clan 機器名、機房、城數與剩餘空位。`cclan node show <機器>` 列出這臺機器上的每座城：網域、http 埠與中繼埠、資料目錄、開的服務與要問的鑰匙；`--json` 給出每座城的主機啟動時讀的 layer，與 `cclan/clan.json` 裡的完全相同。

## 編譯與部署

`cclan check` 校驗所有聲明並確認 `cclan/` 是最新的，有問題時以「位置、問題」的表列出並以 1 退出；提醒（不影響退出碼）包括進入 sunset 的快閃城市與還沒有主理人的城。適合放在每個 PR 的 CI 裡。`cclan gen` 重新生成 `cclan/` 下的三個文件。`cclan plan [城...]` 顯示聲明相對於磁碟上的 `cclan/clan.json`（或 `--against <git 版本>`）會讓 clan 的 inventory 發生什麼變化、需要重新部署哪些機器；選一座共享的城時，它所在的機器也算在內。`--diff` 另外印出行級差異。

`cclan up [城...]` 依序：重新生成；帶 `--install` 時為尚未安裝的機器偵測硬體、寫入磁碟佈局並安裝；`clan vars generate`（第一次部署開了服務的城時，它會以隱藏輸入問一次每把 API 鑰匙，留空表示暫時不開，之後加密保存在倉庫裡）；`clan machines update`。選一座城就部署它所在的機器，以及入口頁所在的機器（registry 寫著每座城的 stage，zuzalu.ink 的進度頁讀它）。`commons` 代表公地的機器。已歸檔與沒有機器的城會被略過，已經關閉的快閃城市需要 `--force`；本地分支落後上游時也需要 `--force`。結尾列出每座城的地址，還沒記下 DID 的城附上 `cclan city found` 這一步。

## 網頁

`cclan web` 在 127.0.0.1:8484（`--listen` 可改）起一個頁面，印出帶令牌的網址。頁面右邊是 cclan 的終端，跑的是同一套命令與同樣的輸出，命令可以點擊重跑；左邊是「設計社區」的表單，即時拼出它代表的 `cclan city new` 命令並以預覽方式執行。預設只跑唯讀命令（`check`、`plan`、`city ls/show`、`node ls/show`、`registry`、`dns`、`status`，以及不帶 `--write` 的 `up` 與 `sunset`）；加上 `--allow-write` 後，`city new`、`city coordinator`、`city found` 與 `gen` 可以寫入倉庫。每個請求都要帶令牌（`--token` 可指定運營者的，預設隨機），`-C` 被拒絕，命令逐條排隊執行，60 秒逾時。`--grant tokyo,seoul:deploy` 為每座城的主理人各發一把令牌，只能跑點名自己那座城的命令（以及公開的 `city ls`、`registry`）。加上 `--allow-deploy` 後，運營者與帶 `:deploy` 的授權可以從頁面部署一座城：先跑 `up <城>` 看計劃，再按計劃底下的 Deploy 按鈕；伺服器重算計劃並比對雜湊，一致才在背景執行 `cclan up <城> --write --no-input`，頁面即時顯示日誌。鑰匙永遠不經過頁面：clan vars 還有鑰匙要問時不提供部署，請運營者在終端上跑一次。每次寫入與部署都記在 `cclan web` 的終端上。

`go generate ./internal/cli` 之後（Nix 套件會自動做），`cclan web` 帶著 cclan 自己的 WebAssembly 版本（`GOOS=js GOARCH=wasm`，gzip 後約 4 MB）。運營者的頁面把它載入一個 Web Worker，從 `GET /api/fs` 拿到倉庫的快照（不含 `.git`、`vars/` 的內容與大於 512 KB 的檔案），放進 Worker 的記憶體檔案系統；之後讀取類的命令都在瀏覽器裡跑，通常幾十毫秒。會寫、會連網或要用機器的命令，終端照 `cclan --json` 的 `write`、`network`、`input` 交給伺服器的 `/api/run`，寫完重新載入快照。`clan`、`git`、`nix --version` 經 `POST /api/exec` 在伺服器上執行並以 JSON 行串流回來，只接受讀取的子命令（`clan --version`、`machines list`、`show`、`vars check`、`backups list`；`git log`、`status`、`diff`、`show` 等），拒絕改機器、碰鑰匙或讀到倉庫之外的參數，只對運營者開放。`up <城> --write` 在能部署的頁面上會先顯示伺服器算出的計劃，再要求在命令列上打出城名確認。主理人的頁面不拿快照，命令都在伺服器上跑。沒有 WebAssembly 版本時，頁面照舊把每條命令交給伺服器。同一組檔案（`index.html` 與 `app/worker.js`、`app/wasm_exec.js`、`app/cclan.wasm.gz`，外加可選的 `seed.json`）放在任何靜態網站上，就是一個只在瀏覽器裡、以 `--offline` 執行的 cclan，資料存在該瀏覽器的 IndexedDB。沒有主機可用時（靜態頁面，或主機不跑的子命令），終端裡的 `clan` 與 `nix` 由瀏覽器裡的 cclan 回答：`clan show`、`machines list [--tags]`、`vars check`、`vars list` 讀 `cclan/clan.json` 與 `vars/` 底下的目錄名稱，`nix flake metadata` 讀 `flake.nix` 與 `flake.lock`；需要 Nix、鑰匙或機器的子命令說明它在哪裡跑並列出要打的命令，以 1 退出。終端的按鍵與內建命令見 `help`。

`cclan site <目錄>` 把同一個頁面寫成靜態網站：`index.html`（帶著 CSP 的 meta）、`app/` 下的 Worker、`wasm_exec.js` 與 `cclan.wasm.gz`、`seed.json`，以及一個 `sw.js`。訪客第一次打開時瀏覽器下載這些檔案（約 4 MB），Service Worker 把它們留在瀏覽器裡，之後立即開啟、斷網也能用；`sw.js` 的名字帶著所有檔案的雜湊，網站更新後的下一次造訪就換成新版。`seed.json` 是 `-C` 所在的聯邦，和運營者頁面拿到的快照一樣不含 `.git` 與 `vars/`，另外拿掉每座城的 `contact`；`--empty` 不放聯邦。目錄裡已有 `cclan.toml` 時拒絕寫入，寫在聯邦裡的網站不會進它自己的 `seed.json`。cclan 沒有帶 WebAssembly（沒跑過 `go generate ./internal/cli`）時，這條命令會說明並停下。`nix build .#site` 以範例聯邦做出同一個網站。

## 運維

`cclan status [城...]` 問每座城每個網域的 `/.well-known/pol-city` 與 `/.well-known/zu-svc`、入口頁的 registry 與每個 app 的健康路徑，報告主機答出的城 DID 是否與 `city.did` 相同、服務是否在答、證書剩餘天數；任何一項 fail 或 mismatch 時以 1 退出。`cclan dns [城...]` 列出每個公開名稱需要的記錄（開了短名的城另有 `*.<網域>`）並即時查驗，`--zone` 改為輸出 zone 文件。`cclan registry` 印出入口頁發布的 registry。

`cclan sunset <城>` 為關閉後的快閃城市收尾：統計居民、最後一次備份它的資料目錄、標為已歸檔、重新生成，最後提示要部署什麼。`cclan doctor` 檢查工具鏈、你的身份、倉庫的完整性，以及 pol 的鎖定版本是否在 `origin/main` 上。`cclan ssh <城>[/<機器>]` 經 clan 打開一個 shell：共享的城打開它所在的機器，`commons/hub` 打開公地的機器。`cclan version` 顯示版本。

## 給腳本與 agent

cclan 的使用者是社區，但真正敲命令的常常是運營者的腳本，或替主理人辦事的 agent，所以每條命令對機器的承諾和對人的一樣重要，而且寫成可以檢查的規則。第一條是命令會自我描述：`cclan --json` 印出整棵命令樹，包括每條命令的參數、旗標（名稱、型別、說明、預設值）、是否接受 `--write`、會連到網路上的哪裡（`network`）、會不會等人輸入（`input`），以及全域旗標、環境變數、退出碼的含義，還有資料地圖（每種資料存在哪裡、誰讀得到）；`cclan <命令> -h --json` 只印那一條。agent 應該從這份描述學會 cclan，而不是去解析說明文字。

第二條是 `--json` 時 stdout 永遠恰好是一份 JSON 文件。本來就有 JSON 輸出的命令（`check`、`plan`、`gen`、`city ls`、`city show`、`node ls`、`node show`、`registry`、`dns`、`status`、`doctor`、`version`）照舊；其餘命令，包括會寫東西的 `city new`、`city coordinator`、`city found`、`up`、`sunset`、`init`，結尾印出一份信封 `{"command", "ok", "exit", "write", "error"?, ...}`，再加上命令自己記下的欄位：`city new` 給出 `file`、`node`、`url` 與將寫入的 `content`，`up` 給出 `steps`（每一步的命令與原因）、`notes`、`endpoints`，以及 clan vars 將要詢問的 `prompts`（每項只有機器、城、生成器與鑰匙名稱，絕不含值），`city found` 給出 `did` 與它的來源。用法錯誤也一樣是一份信封。人讀的輸出改去 stderr，提醒與錯誤在 stderr 上是每行一個 `{"level":"warn"|"error","message":...}`，clan 自己的輸出也被導到 stderr，所以 `cclan --json up tokyo | jq .steps` 總是可行。

第三條是不加 `--write` 永遠不改任何東西，而且同一條命令的預覽與執行給出同樣的計劃，所以 agent 可以先預覽、交給人看、再加 `--write` 執行。第四條是退出碼穩定（見下表），其中 3 專門表示「這一步需要一個人」：加上 `--no-input`（或設 `CCLAN_NO_INPUT=1`）時，`cclan up --write` 若會讓 clan vars 詢問新城的 API 鑰匙，就在執行任何一步之前以 3 結束，並說明要在終端上親自跑一次；`ssh`、`web` 也以 3 結束。第五條是 `--offline`（或 `CCLAN_OFFLINE=1`）讓 cclan 不碰網路：HTTP 請求與 DNS 查詢被拒絕，clan 與 ssh 不會被執行，只做本地的 git 讀取；會部署的 `up --write` 與 `sunset --write` 在第一步之前就拒絕，不會做一半。校驗、計劃、生成、`city new`、`city found --did` 這些純本地的事在離線時照常可用，適合在沙盒裡的 agent 或 CI 裡跑。

一個典型的 agent 流程是：`cclan --json` 讀命令樹；`cclan --json city new seoul --from order.json` 預覽並把 `content` 給人看；人同意後加 `--write`；`cclan --json check` 確認 `ok`；`cclan --json --no-input up seoul --write` 部署，若退出碼是 3，就把 `prompts` 列出的鑰匙名稱告訴運營者，請對方在自己的終端上跑一次，鑰匙從頭到尾不經過 agent。

## 一個完整的例子

```bash
cclan init zuzalu --domain zuzalu.ink --pol git+file://$HOME/src/pol --write
```

```bash
cd zuzalu && git init && git add -A
```

在 `cclan.toml` 裡聲明公地的機器、入口頁、備份與一臺共享機器 `[nodes.sg1]`，然後：

```bash
cclan up commons --install --write
```

```bash
cclan web --allow-write    # 主理人在頁面上設計社區並寫出 cities/tokyo.toml
cclan web --allow-deploy --grant tokyo:deploy    # 運營者與 tokyo 的主理人可以從頁面部署 tokyo
```

```bash
cclan plan tokyo && cclan up tokyo --write
```

主機第一次啟動時生成城的 DID 並任命主理人；主理人打開 `https://tokyo.zuzalu.ink` 用自己的 did:zu 登入。然後：

```bash
cclan city found tokyo --write && cclan up tokyo --write
```

```bash
cclan status tokyo
```

## 退出碼

| 碼 | 含義 |
| --- | --- |
| 0 | 成功；不加 `--write` 的命令顯示了計劃，什麼都沒改 |
| 1 | 命令執行了但發現問題：聲明無效、產物過期、檢查失敗、DNS 不符、外部命令失敗，或離線時被拒絕 |
| 2 | 用法錯誤：未知命令、旗標錯誤、對唯讀命令使用 `--write`；什麼都沒執行 |
| 3 | 需要一個人：在 `--no-input` 下，某一步會要人輸入（API 鑰匙的提示、互動 shell、瀏覽器）；什麼都沒執行 |

## 環境變數

| 變數 | 說明 |
| --- | --- |
| `CCLAN_CLAN` | clan 可執行文件的路徑，預設是 PATH 裡的 `clan` |
| `CCLAN_POL` | pol 檢出的路徑，優先於 `pol.checkout` |
| `CCLAN_OFFLINE` | 等同 `--offline` |
| `CCLAN_NO_INPUT` | 等同 `--no-input` |
| `NO_COLOR`、`CLICOLOR_FORCE` | 關閉或強制顏色 |
| `AGE_KEY`、`AGE_KEYFILE` | clan 的 age 身份；都未設定、常見位置也沒有身份文件時，cclan 把 `~/.ssh/id_ed25519` 作為 `AGE_KEYFILE` 傳給 clan |
