# CLI 參考

`cclan` 的介面一律是英文：命令、說明、表格、錯誤與提示都是英文，文檔是繁體中文。交互審美取自 [pico.sh](https://pico.sh/)：不帶參數執行時，它像 pico 的首頁一樣先印一行提示符，再是一頁 man page：DESCRIPTION、一條命令接一個 `# =>` 結果的用法、COMMANDS 表、方括號裡的 SEE ALSO。訊息一律小寫，主體放在括號裡，例如 `(tokyo) city written to cities/tokyo.toml`；任何會改變東西的命令預設只顯示它將做什麼，結尾附上 `NOTICE: changes not committed, use --write to save operation`，加上 `--write` 才執行。配色沿用 pico TUI：紫底黑字的標籤，綠色是正常與上線，紅色是失敗，橙色是提醒，品紅色是可以照抄的命令，灰色是次要資訊。輸出不是終端機時不上色，`NO_COLOR` 也會關掉顏色；大多數命令支援 `--json`。每個命令都接受 `-h`。

## 全域旗標

| 旗標 | 說明 |
| --- | --- |
| `-C 目錄` | 在指定目錄下執行，向上尋找 `cclan.toml` |
| `--json` | 以 JSON 輸出 |
| `--no-color` | 不上色 |
| `--write` | 執行會改變東西的操作；對唯讀命令使用會報錯 |
| `--now 日期` | 假設今天是某一天，用來預覽快閃城市在某天的階段 |

## 城邦

`cclan city new <子網域>` 聲明一座城邦。常用旗標：`--name`（社區名稱）、`--about`、`--lang`、`--plan gathering|village|minimal`、`--apps +sola,-tape`（在方案上增減，或直接給完整列表）、`--founder <身份號>`、`--contact`、`--popup --opens --closes`、`--timezone`、`--location`。共享託管時按 `--region` 放在還有空位、城邦最少的節點上，或用 `--node` 指定；`--dedicated --host <ip> [--disk]` 則聲明一臺自己的機器，你的 SSH 公鑰成為第一位管家。`--from <文件>` 或 `--from -` 讀 zuzalu.ink 送出的申請 JSON，命令列上的旗標優先。寫入前用新文件校驗整個聯邦。

`cclan city ls` 列出每座城的 stage、節點、階段、窗口、網域與方案。`cclan city show <城>` 顯示申請、節點、日誌、下一步該由誰做什麼，以及這座城的提醒（例如共享節點上的園地）；`--json` 給出它在 registry 裡的條目（不含聯絡方式）。

`cclan city founder <城> <身份號>` 為「部署後再填寫」的申請補上建城的人。`cclan city found <城>` 在主理人建城後記下城號：先問城邦網域的 `/hub/_door`（主理人在 大使館 › 議事 › 城的根基 › 伺服器 加上這個網域之後，它就認得這座城），認不出時經 ssh 在節點上跑 `sibian-cities`，按 `founders` 找出這座城；`--id` 直接給出城號。

## 節點與對等節點

`cclan node ls` 列出共享節點、獨立節點與對等節點，以及它們的機器、機房、城邦數與日誌鑰匙（尚未生成的標為 pending）。`cclan node show <節點>` 顯示這個節點的 hub-data 會寫成什麼：`base.txt`、`home.txt`、`founders.txt`、`reserved.txt`、`blocked.txt`、`ai.txt`、`stt.txt`、`pages.txt`、見證人與它見證的日誌。

`cclan node import <節點> [--from <ssh 主機>] [--dir <hub-data>]` 把一臺既有節點（例如 exe.dev 上的）連同日誌搬到已安裝的 clan 機器上：日誌鑰匙進 clan vars；停下新節點，把它自己的 hub-data 挪到 `hub-data.before-import-<時間>`；經 ssh 搬舊的 hub-data；再啟動。舊日誌的來源必須與節點的 `log_origin` 一致，否則它會告訴你該寫什麼。搬完把網域指向新機器，再停掉舊節點。

`cclan peer add <url>` 從一個外部節點的 `/log/key` 取得它的鑰匙，寫成 `[peers.<名稱>]`，並印出對方運營者要加進 `tlog/watch.json` 的幾行。

## 編譯與部署

`cclan check` 校驗所有聲明並確認 `cclan/` 是最新的，有問題時以「位置、問題」的表列出並以 1 退出；提醒（不影響退出碼）包括進入 sunset 的快閃城市、還沒有日誌鑰匙的節點，以及 sibian-os 會在節點上拒絕的事，例如共享節點上不是節點 `home` 的城發布不了園地。適合放在每個 PR 的 CI 裡。`cclan gen` 重新生成 `cclan/` 下的三個文件。`cclan plan [城...]` 顯示聲明相對於磁碟上的 `cclan/clan.json`（或 `--against <git 版本>`）會讓 clan 的 inventory 發生什麼變化、需要重新部署哪些機器；選一座共享城邦時，它所在的節點也算在內。`--diff` 另外印出行級差異。

`cclan up [城...]` 依序：重新生成；帶 `--install` 時為尚未安裝的機器偵測硬體、寫入磁碟佈局並安裝；`clan vars generate`；再生成一次（新節點的日誌鑰匙交給其他節點）；`clan machines update`。選一座城就部署它所在的節點，以及入口頁所在的機器：registry 寫著每座城的 stage，zuzalu.ink 的進度頁讀它（入口頁的機器只更新、不會因此被安裝）。`commons` 代表公地的機器。剛從零安裝的機器，安裝時才生成日誌鑰匙並記下 `installedAt`，等它重啟上線後再跑一次 `cclan up --write`，新的 stage 才會發布、其他節點才會見證它；`up` 會在計劃裡提醒這一點。已歸檔與沒有節點的城邦會被略過，已經關閉的快閃城市需要 `--force`；本地分支落後上游時也需要 `--force`。結尾列出每座城的地址，還在等建城的城邦附上交接步驟。

## 運維

`cclan status [城...]` 問每個節點的 `/_node`、`/log/key` 與 `/log/checkpoint?cosigned=1`、每座城每個網域的 `/hub/_door`、入口頁的 registry 與每個 app 的健康路徑，報告程式碼指紋是否與鎖定的 sibian-os 版本相同、節點讀到了幾個見證人（`witnesses 2/2`）、最新的檢查點實際有幾份連署（`cosigned 1/1`，少於 quorum 時是 warn）、日誌是否就是 clan vars 裡的那條、城號是否相符、證書剩餘天數；任何一項 fail 或 mismatch 時以 1 退出。`cclan audit [節點...]` 以本機的 sibian-os 檢出跑 `audit.py`，對每座已建城邦帶上 `--tag polis:<城號前 16 位>`。`cclan dns [城...]` 列出每個公開名稱需要的記錄並即時查驗，`--zone` 改為輸出 zone 文件。`cclan registry` 印出入口頁發布的 registry。

`cclan sunset <城>` 為關閉後的快閃城市收尾：統計居民、最後一次備份它所在的節點、標為已歸檔、重新生成，最後提示要部署什麼（共享城邦是 `cclan up commons --write`，獨立城邦是 `cclan up --write`：其他節點不再見證它的日誌）。`cclan doctor` 檢查工具鏈、你的身份、倉庫的完整性、sibian-os 的鎖定版本是否在 `rad/main` 上、日誌來源是否漂移。`cclan ssh <城>[/<機器>]` 經 clan 打開一個 shell：共享城邦打開它所在的節點，`commons/hub` 打開公地的機器。`cclan version` 顯示版本。

## 一個完整的例子

```bash
cclan init zuzalu --domain zuzalu.ink --sibian git+file://$HOME/src/sibian-os --write
```

```bash
cd zuzalu && git init && git add -A
```

在 `cclan.toml` 裡聲明公地的機器、入口頁、備份與一個共享節點 `[nodes.sg1]`，然後：

```bash
cclan up commons --install --write
```

```bash
cclan city new --from order.json --write   # zuzalu.ink 送出的申請 JSON
```

```bash
cclan plan tokyo && cclan up tokyo --write
```

主理人打開 `https://tokyo.zuzalu.ink`，在大使館建城，再到 大使館 › 議事 › 城的根基 › 伺服器 加上這個地址：

```bash
cclan city found tokyo --write && cclan up tokyo --write
```

```bash
cclan status tokyo && cclan audit sg1
```

## 退出碼

| 碼 | 含義 |
| --- | --- |
| 0 | 成功 |
| 1 | 命令執行了但發現問題：聲明無效、產物過期、檢查失敗、DNS 不符、外部命令失敗 |
| 2 | 用法錯誤：未知命令、旗標錯誤、對唯讀命令使用 `--write` |

## 環境變數

| 變數 | 說明 |
| --- | --- |
| `CCLAN_CLAN` | clan 可執行文件的路徑，預設是 PATH 裡的 `clan` |
| `CCLAN_SIBIAN` | sibian-os 檢出的路徑，優先於 `sibian.checkout` |
| `CCLAN_PYTHON` | `cclan audit` 用的 Python（需要 cryptography），預設 `python3` |
| `NO_COLOR`、`CLICOLOR_FORCE` | 關閉或強制顏色 |
| `AGE_KEY`、`AGE_KEYFILE` | clan 的 age 身份；都未設定、常見位置也沒有身份文件時，cclan 把 `~/.ssh/id_ed25519` 作為 `AGE_KEYFILE` 傳給 clan |
