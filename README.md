# CClan

CClan（Community Clan）讓許多城邦（社區）以聲明式的方式自動部署到許多伺服器上。每座城邦是一個 [sibian-os](https://sibian-os.exe.xyz)（城邦）站點，例如 [pol.4seas.xyz](https://pol.4seas.xyz)；每張 [zuzalu.ink](https://zuzalu.ink) 的建城申請是倉庫裡的一個文件 `cities/<子網域>.toml`；聯邦的公地與共享節點寫在 `cclan.toml`。`cclan` 把這些聲明編譯成 [clan](https://clan.lol/) 原生的 inventory，安裝系統、生成秘密、更新機器、備份與聯網全部交給 clan。

```
cclan@zuzalu: ~ $ cclan

DESCRIPTION
  Many city-states, one repository. Each city is a zuzalu.ink order in
  cities/<name>.toml; it lives on a sibian-os node, shared or its own.
  cclan compiles the federation into clan, and clan does the deploying.

ORDER A CITY
    cclan city new tokyo --name "Zuzalu Tokyo" --founder 733dcf... --write
    cclan up tokyo --write
    # => https://tokyo.zuzalu.ink

  The founder opens the address, founds the city in the Embassy, and then
    cclan city found tokyo --write
    # => city a53344a5... is live
```

## 快速開始

### 本機試用（只需要 Go，不需要 Nix 或伺服器）

在範例聯邦的副本上，把一張 zuzalu.ink 申請變成一座城邦，看 CClan 會讓 clan 做什麼。所有會改變機器的命令不加 `--write` 都只顯示計劃：

```bash
go build -o /tmp/cclan ./cmd/cclan
cp -r examples/zuzalu /tmp/zuzalu && cd /tmp/zuzalu
```

```bash
/tmp/cclan city new --from <倉庫>/examples/orders/seoul.json --write
/tmp/cclan plan seoul
/tmp/cclan up seoul
/tmp/cclan city show seoul
```

`examples/orders/seoul.json` 的欄位就是 zuzalu.ink 向導送出的那些（`new.js` 的 `values()`）。zuzalu.ink 讀取訂單的介面不在本倉庫裡，接上時把它的 JSON 交給 `cclan city new --from -` 即可。

### 完整驗證（需要 Docker）

在 Docker 裡裝好 Nix，用真實的 clan-core 生成範例的全部 vars、求值每臺機器，構建 sibian-os（`npm run build`）與 iroh 中繼，再像真機器那樣啟動範例的每個節點：用 clan vars 生成的 `log.json`、由 `prepare.py` 寫好的 hub-data、Nix 商店裡的 `serve.py`。它檢查每個節點打開的正是 clan vars 裡的那條日誌，並等到節點之間互相連署了對方的檢查點：

```bash
tests/docker-eval.sh                       # sibian-os 取 ~/src/sibian-os 的 rad/main
SIBIAN_REV=HEAD tests/docker-eval.sh       # 改用檢出當前所在的分支
SIBIAN=/path/to/sibian-os tests/docker-eval.sh
```

線上只跑推上 Radicle 的提交，所以預設測的就是 `rad/main`；只用已提交的內容，不碰檢出的工作區。

第一次要下載 clan-core、nixpkgs 與 sibian-os 的 npm 依賴，可能要一小時以上；Nix 商店存在 Docker 卷 `cclan-nix` 裡，之後幾分鐘就跑完（`docker volume rm cclan-nix` 可刪掉）。容器預設經 Docker Desktop 的內建代理上網，它跟隨系統代理；不需要時設 `PROXY=`。npm 依賴下載太慢時，可以加 `NPM_MIRROR=https://mirrors.cloud.tencent.com/npm`（要帶路徑的鏡像地址）：緩存鍵仍是 lockfile 裡的原網址、每個包照樣核對完整性，結果與 `npm_deps_hash` 都不變。已有 Nix 與 clan 的機器可以直接跑 `BUILD=1 tests/eval.sh`。

### 建立自己的聯邦（需要 Nix）

```bash
go run ./cmd/cclan init zuzalu --domain zuzalu.ink --sibian git+file://$HOME/src/sibian-os --write
cd zuzalu && git init && git add -A && nix develop
```

在 `cclan.toml` 聲明公地的機器與一個共享節點（見 `examples/zuzalu/cclan.toml`），把 sibian-os 的依賴雜湊寫進 `[sibian] npm_deps_hash`（不寫時第一次構建會失敗並印出正確的值），然後：

```bash
cclan city new tokyo --name "Zuzalu Tokyo" --founder <身份號> --write
cclan plan tokyo
cclan up commons --install --write    # 會清空並重裝 cclan.toml 裡的機器
cclan up tokyo --write
```

所有會改變東西的命令預設只顯示計劃，加上 `--write` 才執行；每一個實際動作都是一條印在螢幕上的命令。

## 它做什麼

**zuzalu.ink 的「部署」一步變成機器的事。** 申請 JSON 直接成為城邦文件；共享託管的城邦按機房放在還有空位的節點上，獨立託管的城邦得到自己的機器；`cclan/registry.json` 是 zuzalu.ink 的契約：`/api/check` 從 `taken` 與 `reserved` 回答子網域能否使用，進度頁 `/o/<id>` 憑 `order` 找到城邦並顯示 `approved`、`deploying`、`ready`、`live`，這些狀態都從倉庫的事實算出。建城仍然只能由主理人親手簽名；CClan 給出交接步驟，並用 `cclan city found` 記下城號，下一次部署把它寫進節點的 `home.txt`、把主理人從 `founders.txt` 撤下。

**一個節點是一份 NixOS 配置。** `@cclan/sibian` 把 sibian-os 的 `setup.sh` 寫成聲明：`serve.py` 與頁面（sibian-os 是 flake 輸入，換版本是 `nix flake update sibian-os`，回滾是上一代系統）、版本與 sibian-os 鎖定一致的 iroh 中繼、為每座城的網域與別名自動申請證書的 Caddy、`site.service` 的全部加固項，以及由規格生成的 `base.txt`、`home.txt`、`founders.txt`、`reserved.txt`；記錄與日誌不碰，hub-data 每晚備份到公地。

**節點互相見證。** sibian-os 的每臺伺服器有一條透明日誌，但今天線上的節點都沒有見證人。CClan 用 clan vars 預先生成每個節點的日誌鑰匙（公式與 `server/tlog.py` 逐位元相同，sibian-os 也明文支援部署器預先寫好鑰匙），讓聯邦裡每個節點見證其他每個節點與每個對等節點；`cclan status` 數每個節點最新的檢查點上實際有幾份連署，`cclan audit` 用 sibian-os 自己的 `audit.py` 從外面驗證每一臺。

**既有的城邦可以搬進來。** `cclan node import` 把 exe.dev 上的 4Seas 節點連同它的日誌搬到 clan 機器上，日誌保持原來的來源，見證從它已有的一萬多片葉子接著做。

## 倉庫結構

| 路徑 | 內容 |
| --- | --- |
| `cmd/cclan`、`internal/` | CLI：TOML 解析、規格與校驗、應用目錄、編譯器、與 clan 的介面、探測、pico 風格的輸出 |
| `nix/services/` | clanService：`@cclan/base`、`@cclan/sibian`、`@cclan/portal`、`@cclan/app` |
| `nix/sibian/` | sibian-os 的構建、iroh 中繼、節點端腳本（日誌鑰匙生成、hub-data 準備、列出已建的城） |
| `internal/scaffold/federation/` | 聯邦倉庫模板，`cclan init` 與 `nix flake init` 共用 |
| `examples/zuzalu/` | 完整範例：公地 hub、共享節點 sg1、獨立城邦 chiangmai（4Seas，自 exe.dev 搬入）、等待建城的 tokyo、快閃城市 lanna、已歸檔的 montenegro，以及生成的 `cclan/` |
| `tests/eval.sh` | 用真實的 clan 與 sibian-os 生成全部 vars，並對範例的每臺機器求值完整的 NixOS 系統；`BUILD=1` 時構建並啟動每個節點，驗證日誌鑰匙與互相連署 |
| `tests/docker-eval.sh` | 在沒有 Nix 的機器上，於 Docker 裡跑 `BUILD=1 tests/eval.sh` |
| `docs/` | 實現流程走查、架構設計、聲明格式參考、CLI 參考 |

## 文檔

三個參考網站讀出了什麼、為什麼這一版放棄了上一版的 AT Protocol 模型、分層、節點在 NixOS 上的樣子、聯邦見證、zuzalu.ink 的流程如何一步步自動化，都寫在 [docs/architecture.md](docs/architecture.md)。每個聲明鍵見 [docs/spec.md](docs/spec.md)，每條命令見 [docs/cli.md](docs/cli.md)。想先看它實際怎麼運作，從 [docs/walkthrough.md](docs/walkthrough.md) 開始：用範例聯邦把一張申請走到一座運行中的城邦，每一步都附實際輸出。

## 開發與驗證

`go test ./...` 覆蓋解析、校驗、編譯（範例的 `cclan/` 是 golden 文件，可用 `go test ./internal/compile -update` 重寫；聯邦模板的用 `go test ./internal/scaffold -update`）、生命週期、提醒、見證拓撲、計劃的影響分析，以及每條命令的端到端行為。CI 另外跑 `gofmt`、`go vet` 與範例的 `cclan check`。`nix build .#cclan` 在構建時跑同一套測試。`tests/eval.sh` 需要 nix、clan 與一份 sibian-os 檢出（`SIBIAN=~/src/sibian-os`），它把範例聯邦交給真實的 clan-core：生成全部 vars，再把每臺機器求值到 `system.build.toplevel`，什麼都不部署；`BUILD=1` 時再構建並啟動節點。每一層驗證了什麼、還有什麼沒驗證，見 [docs/walkthrough.md](docs/walkthrough.md) 的最後兩節。

## 授權

MIT
