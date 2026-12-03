# AGENTS.md

這份說明寫給兩種 agent：在這個倉庫裡改 cclan 的，以及在一個聯邦倉庫裡用 cclan 替社區辦事的。人讀的文檔從 [README.md](README.md) 開始。

## 用 cclan 辦事

先跑 `cclan --json`，它會給出整棵命令樹，包括每條命令的旗標，以及它會不會寫東西（`write`）、會連到哪裡（`network`）、會不會等人（`input`）。退出碼的含義和資料地圖也在裡面。不要去解析人讀的說明文字。之後的每條命令都加 `--json`：stdout 恰好是一份 JSON 文件，提醒與錯誤會以每行一個 JSON 物件的形式出現在 stderr。

會改變東西的命令一律先不加 `--write` 預覽，把預覽結果（例如 `city new` 的 `content`、`up` 的 `steps`）交給人看，得到同意後才加 `--write`。部署時加 `--no-input`：退出碼 3 表示有一步需要一個人，通常是 clan vars 要詢問 API 鑰匙，這時把 `prompts` 裡的鑰匙名稱轉告運營者，請對方在自己的終端上跑一次。永遠不要向人索取鑰匙的值，也不要把鑰匙寫進命令列、文件或對話；cclan 的設計本來就不經手鑰匙。在沙盒或 CI 裡加 `--offline`，cclan 就不會連網，也不會執行 clan 或 ssh。

退出碼的含義：0 是成功（沒加 `--write` 時只表示計劃已顯示），1 是發現了問題，2 是用法錯誤，3 是需要人。詳細的約定見 [docs/cli.md](docs/cli.md) 的「給腳本與 agent」一節，資料存在哪裡、誰讀得到見 [docs/privacy.md](docs/privacy.md)。

## 改 cclan

改完之後要通過 `gofmt -l .`（必須沒有輸出）、`go vet ./...`、`go test ./...`、`go run ./cmd/cclan -C examples/zuzalu check`，以及 `GOOS=js GOARCH=wasm go vet ./cmd/cclan ./internal/...`，CI 跑的就是這幾項。`cclan web` 的頁面在 `internal/cli/web/`：`index.html` 是表單與終端，`worker.js` 是在瀏覽器裡跑 cclan 的 Worker（記憶體檔案系統與常駐的 Go 程式），`go generate ./internal/cli` 生成的 `cclan.wasm.gz` 與 `wasm_exec.js` 不進 git；改了頁面就用 `tests/web-shots.js` 重拍 `docs/img/web/` 的截圖。`cclan site` 把同一組檔案寫成靜態網站，`sw.js` 由 `internal/cli/cmd_site.go` 生成。發布流程在 `.github/workflows/`：`release.yml`（標籤 `v<版本>`，版本必須等於 `nix/package.nix` 的 `version`）、`pages.yml` 與 `nix.yml`（以提交的 `flake.lock` 在三個平台上構建 `.#cclan` 與 `.#site`，設了 `CACHIX_NAME` 後推上 Cachix）；`.github/dependabot.yml` 每月更新 action 的版本；`install.sh` 從 Releases 安裝，私有倉庫經使用者自己的 `gh` 登入下載。沒有主機時，終端裡 clan 與 nix 的讀取命令由 `internal/cli/browser_prog.go` 在瀏覽器裡回答（讀 `cclan/clan.json`、`vars/` 的目錄名與 `flake.lock`），會建構或部署的子命令只說明在哪裡跑；`examples/zuzalu/flake.nix` 與 `clan.nix` 必須與聯邦模板相同。瀏覽器裡的 cclan 啟動不了的程式（clan、git、ssh）經 `internal/clan/host_js.go` 交給 `cclan web` 的 `/api/exec`，那裡的允許清單只放讀取的子命令。範例的 `cclan/` 和聯邦模板是 golden 文件，改了編譯器之後用 `go test ./internal/compile -update` 與 `go test ./internal/scaffold -update` 重寫它們，並看一下 diff。Nix 模組用 `nix-instantiate --eval --strict --json -E 'import ./tests/pol-module.nix {}'` 求值，一座城的 layer 用 `tests/pol-host.sh <城>` 交給真的 pol 主機跑；完整的驗證流程見 [docs/walkthrough.md](docs/walkthrough.md)。

CLI 介面一律用英文，文檔用繁體中文。新命令要在命令樹裡填好 `summary`、`about`、`example`；凡是會改變東西的命令都要設 `write: true`，而且不加 `--write` 時必須什麼都不改。會連網或會等人的命令，要在 `internal/cli/meta.go` 的 `init` 裡寫明 `network` 與 `input`。沒有自己 JSON 輸出的命令，用 `c.Result` 記下結果欄位。命令不能自己提示輸入，需要人的事交給 clan，並在 `--no-input` 下以退出碼 3 停下。cclan 不得讀取、記錄或傳送任何密鑰的值，也不加遙測。
