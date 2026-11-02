# CLI 參考

`cclan` 的交互審美取自 [pico.sh](https://pico.sh/)。不帶參數執行時，它先用 setext 風格的標題介紹自己，給出兩行就能走完的工作流程與 `# =>` 標註的結果，再用一張兩空格對齊、表頭下劃 `===` 的表列出全部命令；訊息一律小寫，把主體放在括號裡，例如 `(lanna) city written to cities/lanna.toml`；任何會改變東西的命令預設只顯示它將做什麼，結尾附上 `NOTICE: changes not committed, use --write to save operation`，加上 `--write` 才真正執行。配色沿用 pico TUI 的調色盤：紫底黑字的 logo 標籤，綠色表示正常與上線，紅色表示失敗，橙色表示提醒，品紅色標示使用者可以照抄的命令，灰色是次要資訊。輸出不是終端機時自動不上色，`NO_COLOR` 也會關掉顏色；大多數命令支援 `--json`，供腳本與 CI 使用。每個命令都接受 `-h`，說明用途、例子與旗標。

## 全域旗標

| 旗標 | 說明 |
| --- | --- |
| `-C 目錄` | 在指定目錄下執行，向上尋找 `cclan.toml` |
| `--json` | 以 JSON 輸出 |
| `--no-color` | 不上色 |
| `--write` | 執行會改變東西的操作；對唯讀命令使用會報錯 |
| `--now 日期` | 假設今天是某一天，用來預覽快閃城市在某天的階段 |

## 命令

`cclan init [目錄] --domain <網域> [--name <名稱>]` 建立一個聯邦倉庫：`flake.nix`（引入 clan-core 與 cclan）、`clan.nix`（匯入生成的文件）、`cclan.toml`、`cities/` 與已生成的 `cclan/`。你的 `~/.ssh/id_ed25519.pub` 會成為第一位操作員，可用 `--ssh` 與 `--operator` 指定。

`cclan city ls` 列出公地與每個城邦的類型、階段、窗口、網域、機器數與塊。`cclan city show <城邦>` 以鍵值對顯示一個城邦的全部資訊，包括它的 clan 標籤與備份去向。`cclan city new <名稱> --domain <網域>` 聲明一個城邦，常用的旗標有 `--host`（同時聲明第一台機器與 pds、portal 兩個塊）、`--popup --opens --closes`、`--timezone`、`--invites`，你的 SSH 公鑰預設成為第一位管家；寫入前會用新文件校驗整個聯邦。

`cclan check` 校驗所有聲明並確認 `cclan/` 是最新的，有問題時以一張「位置、問題」的表列出並以 1 退出，適合放在每個 PR 的 CI 裡。`cclan gen` 重新生成 `cclan/` 下的三個文件。`cclan plan [城邦...]` 顯示聲明相對於磁碟上的 `cclan/clan.json`（或用 `--against <git 版本>` 相對於某次提交）會讓 clan 的 inventory 發生什麼變化、需要重新部署哪些機器，`--diff` 另外印出每個文件的行級差異。

`cclan up [城邦...]` 依序重新生成、（帶 `--install` 時）為尚未安裝的機器偵測硬體、寫入磁碟佈局並安裝，然後對其餘機器執行 `clan vars generate` 與 `clan machines update`。參數 `commons` 代表公地的機器。已歸檔與尚無機器的城邦會被略過，已經關閉的快閃城市需要 `--force`。

`cclan status [城邦...]` 對每個公開端點做 HTTPS 探測，報告狀態碼、延遲與證書剩餘天數，任何端點失敗時以 1 退出。`cclan dns [城邦...]` 列出每個公開名稱需要的記錄並即時查驗，`--zone` 改為輸出可貼進 DNS 服務商的 zone 文件。`cclan invite <城邦> --count <數量>` 在城邦的 PDS 上建立邀請碼。`cclan registry` 印出公地入口頁發布的 registry。

`cclan sunset <城邦>` 為關閉後的快閃城市收尾：統計帳號、最後一次備份、把城邦標為已歸檔、重新生成。`cclan doctor` 檢查工具鏈、你的身份與倉庫的完整性。`cclan ssh <城邦>[/<機器>]` 經 clan 打開一個 shell，例如 `cclan ssh lanna/venue` 或 `cclan ssh commons/hub`。`cclan version` 顯示版本。

## 一個完整的例子

```bash
cclan init zuzalu --name zuzalu --domain zuzalu.ink --write
```

```bash
cd zuzalu && git init && git add -A
```

```bash
cclan city new lanna --domain lanna.zuzalu.ink --popup --opens 2027-01-10 --closes 2027-03-10 --host 192.0.2.44 --timezone Asia/Bangkok --write
```

```bash
cclan plan lanna
```

```bash
cclan up lanna --install --write
```

```bash
cclan dns lanna
```

```bash
cclan invite lanna --count 20 --write
```

## 退出碼

| 碼 | 含義 |
| --- | --- |
| 0 | 成功 |
| 1 | 命令執行了但發現問題：聲明無效、產物過期、端點失敗、DNS 不符、clan 命令失敗 |
| 2 | 用法錯誤：未知命令、旗標錯誤、對唯讀命令使用 `--write` |

## 環境變數

| 變數 | 說明 |
| --- | --- |
| `CCLAN_CLAN` | clan 可執行文件的路徑，預設是 PATH 裡的 `clan` |
| `NO_COLOR`、`CLICOLOR_FORCE` | 關閉或強制顏色 |
| `AGE_KEY`、`AGE_KEYFILE` | clan 的 age 身份；兩者都未設定、常見位置也沒有身份文件時，cclan 把 `~/.ssh/id_ed25519` 作為 `AGE_KEYFILE` 傳給 clan |
