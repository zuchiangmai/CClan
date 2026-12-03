# CClan

CClan（Community Clan）讓許多社區以聲明式的方式自動部署到許多伺服器上。每個社區是一座 [pol](https://github.com/zuchiangmai/pol) V0.3 的城：它有自己的 did:zu、自己的網域與自己的資料，遵守 [Zu 協議](https://github.com/zuchiangmai/zu)；每張 [zuzalu.ink](https://zuzalu.ink) 的建城申請是倉庫裡的一個文件 `cities/<子網域>.toml`；聯邦的公地與共享機器寫在 `cclan.toml`。`cclan` 把這些聲明編譯成 [clan](https://clan.lol/) 原生的 inventory，安裝系統、生成與保管密鑰（clan vars）、更新機器、備份與聯網全部交給 clan。社區主理人可以在瀏覽器裡用 `cclan web` 設計自己的社區，也可以全程用命令列。

```
cclan@zuzalu: ~ $ cclan

DESCRIPTION
  Many communities, one repository. Each community is a zuzalu.ink order in
  cities/<name>.toml and runs as its own pol V0.3 city, with its own DID,
  domain and data, on a shared machine or its own. cclan compiles the
  federation into clan; clan deploys it and keeps its keys in clan vars.

CREATE A COMMUNITY
    cclan web
    # => design it in the browser, or:
    cclan city new tokyo --name "Zuzalu Tokyo" --coordinator did:zu:... --write
    cclan up tokyo --write
    # => https://tokyo.zuzalu.ink

  The host makes the city's DID on first start and appoints the coordinator;
    cclan city found tokyo --write
    # => city did:zu:... is live
```

## 快速開始

### 安裝與開啟

三種方式，從最省事的開始。只想設計一座城的主理人，打開專案的公開網站（GitHub Pages，由 `.github/workflows/pages.yml` 發布 `cclan site` 的產物）即可：第一次打開時瀏覽器自動下載約 4 MB 的 cclan 與範例聯邦，由 Service Worker 留在瀏覽器裡，之後幾乎立即開啟，斷網也能用，只是不能部署。運營者用一行命令安裝版本發布頁上的二進位（Linux 與 macOS，amd64 與 arm64，核對 SHA256SUMS），它本身就帶著網頁終端需要的 WebAssembly，安裝後 `cclan web` 打開的頁面立即可用：

```bash
curl -fsSL https://raw.githubusercontent.com/kurtpan666/CClan/main/install.sh | sh
```

倉庫是私有的時候，Releases 與 `install.sh` 都要登入才拿得到：裝好 GitHub CLI 並 `gh auth login` 之後，用下面這行代替上面那行，腳本會改經 `gh` 下載並同樣核對 SHA256SUMS。

```bash
gh api repos/kurtpan666/CClan/contents/install.sh -H 'Accept: application/vnd.github.raw' | sh
```

用 Nix 的人跑 `nix run github:kurtpan666/CClan -- web`（私有倉庫要先在 `~/.config/nix/nix.conf` 加一行 `access-tokens = github.com=<權杖>`，權杖只寫在你自己的設定裡）；倉庫提交了 `flake.lock`，工具鏈只下載一次，設好 Cachix 之後（`cachix use <快取名稱>`）連 cclan 本身都是下載構建好的。在有 Nix 的本機上從原始碼逐層驗證，見 [getstarted.md](getstarted.md)。發布流程在 `.github/workflows/`：`ci.yml` 跑 Go 的檢查與 WebAssembly 構建；`nix.yml` 在每個 PR 與 `main` 上以提交的 `flake.lock` 在 Linux（x86_64、aarch64）與 macOS 上構建 `.#cclan` 與 `.#site`，倉庫設了變數 `CACHIX_NAME` 與密鑰 `CACHIX_AUTH_TOKEN` 之後同時推上快取；`release.yml` 在推送 `v*` 標籤時構建並發布二進位與靜態網站；`pages.yml` 在 `main` 更新時發布網站（倉庫的 Settings 裡 Pages 的來源要選 GitHub Actions；私有倉庫要付費方案才能開 Pages）。`.github/dependabot.yml` 每月把這些 action 更新到 GitHub 支援的版本。

### 本機試用（只需要 Go，不需要 Nix 或伺服器）

在範例聯邦的副本上，把一張 zuzalu.ink 申請變成一座城，看 CClan 會讓 clan 做什麼。所有會改變機器的命令不加 `--write` 都只顯示計劃：

```bash
go generate ./internal/cli     # 把 cclan 編成 WebAssembly，讓 cclan web 在瀏覽器裡跑它（可略過）
go build -o /tmp/cclan ./cmd/cclan
cp -r examples/zuzalu /tmp/zuzalu && cd /tmp/zuzalu
```

```bash
/tmp/cclan web                 # 在瀏覽器裡設計社區，右邊是同一套命令的終端
/tmp/cclan city new --from <倉庫>/examples/orders/seoul.json --write
/tmp/cclan plan seoul
/tmp/cclan up seoul
/tmp/cclan city show seoul
```

`cclan web` 只聽 127.0.0.1，網址裡帶一次性的令牌；預設只能預覽與跑唯讀命令，加上 `--allow-write` 才能從頁面寫出城的文件，加上 `--allow-deploy` 才能在看過計劃後從頁面部署；`--grant tokyo:deploy` 為一座城的主理人發一把只碰得到那座城的令牌。頁面左邊是「設計社區」的表單（名稱、網域、方案與應用、主機服務、入城方式、主理人的 did:zu、託管方式），它即時拼出對應的 `cclan city new` 命令；右邊是一個 pico 風格的終端，跑的正是同一個 cclan：`go generate ./internal/cli` 之後，它是 cclan 自己編譯成的 WebAssembly，在瀏覽器的 Web Worker 裡對倉庫的一份副本執行，讀取類命令幾十毫秒就回來；寫入、部署、連網，以及直接打的 `clan machines list`、`clan vars check`、`git log`，交給 `cclan web` 在本機執行並把輸出即時串流回終端。終端有 Tab 補全（命令、旗標與說明、城名、節點、檔案）、灰字的歷史建議、ctrl-r、管線與 `&&`，在頁面上打 `up tokyo --write` 會先給計劃、再要求打出城名確認。同一組檔案放在靜態網站上，就是一個只在瀏覽器裡、離線執行的 cclan（見 [docs/walkthrough.md](docs/walkthrough.md) 第 2 節）。`examples/orders/seoul.json` 的欄位就是 zuzalu.ink 向導送出的那些，接上 zuzalu.ink 時把它的 JSON 交給 `cclan city new --from -` 即可。

### 建立自己的聯邦（需要 Nix）

```bash
go run ./cmd/cclan init zuzalu --domain zuzalu.ink --pol git+file://$HOME/src/pol --write
cd zuzalu && git init && git add -A && nix develop
```

在 `cclan.toml` 聲明公地的機器與一臺共享機器（見 `examples/zuzalu/cclan.toml`），把 pol 的依賴雜湊寫進 `[pol] npm_deps_hash`（不寫時第一次構建會失敗並印出正確的值），然後：

```bash
cclan city new tokyo --name "Zuzalu Tokyo" --coordinator did:zu:<主理人> --services ai,stt --write
cclan plan tokyo
cclan up commons --install --write    # 會清空並重裝 cclan.toml 裡的機器
cclan up tokyo --write                # clan vars 會問一次 tokyo 的 API 鑰匙
cclan city found tokyo --write        # 記下主機生成的城 DID
```

所有會改變東西的命令預設只顯示計劃，加上 `--write` 才執行；每一個實際動作都是一條印在螢幕上的命令。

## 它做什麼

**zuzalu.ink 的「部署」一步變成機器的事。** 申請 JSON 直接成為城的文件；共享託管的城按機房放在還有空位的機器上，獨立託管的城得到自己的機器；`cclan/registry.json` 是 zuzalu.ink 的契約：`/api/check` 從 `taken` 與 `reserved` 回答子網域能否使用，進度頁 `/o/<id>` 憑 `order` 找到城並顯示 `approved`、`deploying`、`ready`、`live`，這些狀態都從倉庫的事實算出。

**一臺機器，許多座城。** pol V0.3 一個主機進程跑一座城，所以 `@cclan/pol` 在同一臺機器上為每座城起一組自己的 systemd 單元：`pol-<城>` 以 `--profile host --patch` 讀 cclan 生成的 layer（http 埠、資料目錄、目錄伺服器、城的名稱、入城方式、要任命的主理人、要開的主機服務），`pol-<城>-relay` 是與 pol 鎖定一致的 iroh 中繼；每座城有自己的系統用戶、自己的 `/var/lib/pol/<城>`，彼此看不到對方的資料。Caddy 為每座城的網域與別名自動申請證書，開了 `handles` 的城另外以按需證書服務 `*.<網域>` 的個人短名。

**密鑰交給 clan vars。** 城的 did:zu 金鑰由 pol 主機在第一次啟動時自己生成，留在城的資料目錄裡，從不經過倉庫；城選的主機服務（AI、轉寫、生圖、社交）所需的 API 鑰匙，是 clan vars 生成器 `pol-<城>-keys` 的隱藏提示，只問一次、加密保存，部署時寫成只有該城的用戶讀得到的環境文件。資料目錄是 clan state，`clan backups create` 會把它備份到公地。

**權限分三層。** 聯邦的運營者管機器與倉庫；城的主理人（`coordinators` 裡的 did:zu）在城建好時由主機任命，在城裡管成員與應用；居民在城裡用自己的 did:zu 登入。運營者不碰城的記錄，主理人也不需要碰伺服器。

## 給開發者與 agent

cclan 從一開始就假設敲命令的可能是腳本或 agent。`cclan --json` 會描述自己的整棵命令樹，內容包括旗標、會不會寫東西、會連到哪裡、會不會等人，以及退出碼和資料地圖。加上 `--json` 之後，每條命令的 stdout 都恰好是一份 JSON 文件；不加 `--write` 時，命令永遠只預覽、不改任何東西。退出碼 3 表示「需要一個人」，配合 `--no-input` 使用，agent 遇到時就知道該停下，請運營者在終端上親自輸入 API 鑰匙。`--offline` 讓 cclan 完全不碰網路。鑰匙從頭到尾只經過 clan vars，cclan 只知道鑰匙的名稱，城的 did:zu 私鑰則在城自己的機器上生成。細節見 [docs/cli.md](docs/cli.md) 的「給腳本與 agent」一節、[docs/privacy.md](docs/privacy.md)，以及寫給 agent 的 [AGENTS.md](AGENTS.md)。

## 倉庫結構

| 路徑 | 內容 |
| --- | --- |
| `cmd/cclan`、`internal/` | CLI：TOML 解析、規格與校驗、應用與服務目錄、編譯器（每城的 pol layer）、與 clan 的介面、探測、pico 風格的輸出，以及 `cclan web` 的頁面 |
| `nix/services/` | clanService：`@cclan/base`、`@cclan/pol`、`@cclan/portal`、`@cclan/app` |
| `nix/pol/` | pol V0.3 的構建（工坊應用與網頁）與 iroh 中繼 |
| `internal/scaffold/federation/` | 聯邦倉庫模板，`cclan init` 與 `nix flake init` 共用 |
| `examples/zuzalu/` | 完整範例：公地 hub、共享機器 sg1、獨立託管並開放個人短名的 chiangmai、等待建城的 tokyo、開放入城的快閃城市 lanna、已歸檔的 montenegro，以及生成的 `cclan/` |
| `tests/eval.sh` | 用真實的 clan 與 pol 生成全部 vars 並檢查每座城的鑰匙，對範例的每臺機器求值完整的 NixOS 系統；`BUILD=1` 時另外構建 pol 並起一座城 |
| `tests/pol-module.nix` | 不需要 clan-core：以樁替代 clan 的選項，只用 nixpkgs 求值 `@cclan/pol` 的 NixOS 模組，輸出單元、用戶、vars 生成器與 Caddy 設定 |
| `tests/pol-host.sh` | 把一座城編譯出的 layer 交給真的 pol 主機（pol 檢出或 Nix 構建的那份），用 pol 的本機開發目錄起城，檢查建城與兩個 well-known 端點 |
| `tests/docker-eval.sh` | 在沒有 Nix 的機器上，於 Docker 裡跑 `BUILD=1 tests/eval.sh` |
| `docs/` | 驗證流程走查、架構設計、聲明格式參考、CLI 參考、數據主權與隱私 |
| `AGENTS.md` | 給在這裡改 cclan、或用 cclan 辦事的 agent |

## 文檔

每個聲明鍵（規格版本 3，以及從版本 2 遷移）見 [docs/spec.md](docs/spec.md)，每條命令見 [docs/cli.md](docs/cli.md)。在有 Nix 的本機上從原始碼跑起來，從 [getstarted.md](getstarted.md) 開始；[docs/walkthrough.md](docs/walkthrough.md) 是一份可以從頭照著跑的驗證流程。[docs/architecture.md](docs/architecture.md) 記錄的是 V0.2（sibian-os）時期的設計，開頭標明了哪些已被 pol V0.3 取代；分層、zuzalu.ink 的流程與 clan 原語的對應仍然適用。

## 開發與驗證

`go test ./...` 覆蓋解析、校驗、編譯（範例的 `cclan/` 是 golden 文件，可用 `go test ./internal/compile -update` 重寫；聯邦模板的用 `go test ./internal/scaffold -update`）、生命週期、提醒、埠的分配、每城 layer 的內容、計劃的影響分析、`cclan web` 的允許清單、令牌、倉庫快照與在主機上執行 clan 與 git 的清單，以及每條命令的端到端行為。CI 另外跑 `gofmt`、`go vet`、範例的 `cclan check`，以及 cclan 的 WebAssembly 構建。`nix build .#cclan` 在構建時跑同一套測試。`nix-instantiate --eval --strict --json -E 'import ./tests/pol-module.nix {}'` 只需要 nixpkgs，求值 `@cclan/pol` 在範例 sg1 上的樣子（`machine = "chiangmai-node"` 換成獨立機器）。`tests/eval.sh` 需要 nix、clan 與一份 pol 檢出（`POL=~/src/pol`），它把範例聯邦交給真實的 clan-core：生成全部 vars，再把每臺機器求值到 `system.build.toplevel`，什麼都不部署，並用 `clan vars get` 確認每座城的 API 鑰匙進了 clan vars；`BUILD=1` 時另外用 Nix 構建 pol 並從商店裡起一座城。完整的手工驗證流程見 [docs/walkthrough.md](docs/walkthrough.md)。

## 授權

MIT
