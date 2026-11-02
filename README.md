# CClan

CClan（Community Clan）讓一個聯邦裡的許多城邦（社區）以聲明式的方式自動部署。一個倉庫描述整個網絡：聯邦共享的公地寫在 `cclan.toml`，每個城邦一個文件 `cities/<name>.toml`，寫明它的網域、管家、伺服器，以及要運行的服務（AT Protocol 的 PDS、入口頁、社區自己的容器應用）。`cclan` 把這些聲明編譯成 [clan](https://clan.lol/) 原生的 inventory，生成秘密、安裝系統、更新機器、備份與聯網則全部交給 clan 完成。

```
cclan
=====

Declarative deployment for a federation of city-states. One repo, one file
per city, your SSH key as your identity. clan does the deploying.

    cclan city new lanna --domain lanna.zuzalu.ink --host 192.0.2.44 --write
    cclan up lanna --write
    # => https://pol.lanna.zuzalu.ink

That's the entire workflow: declare a city, look at the plan, apply it.
```

## 快速開始

CClan 本身是一個只依賴 Go 標準庫的單一執行檔，也以 flake 形式提供。建立一個新的聯邦倉庫：

```bash
nix run github:kurtpan666/cclan -- init zuzalu --name zuzalu --domain zuzalu.ink --write
```

進入倉庫後，`nix develop` 會同時提供 `cclan` 與 `clan`：

```bash
cd zuzalu && git init && git add -A && nix develop
```

聲明一個快閃城市，先看計劃，再安裝並部署：

```bash
cclan city new lanna --domain lanna.zuzalu.ink --popup --opens 2027-01-10 --closes 2027-03-10 --host 192.0.2.44 --write
```

```bash
cclan plan lanna
```

```bash
cclan up lanna --install --write
```

所有會改變東西的命令預設只顯示計劃，加上 `--write` 才執行；每一個實際動作都是一條印在螢幕上的 `clan` 命令。已有的 clan 使用者也可以用 `nix flake init -t github:kurtpan666/cclan` 從模板開始。

## 它做什麼

一個城邦的管家只需要提供一把 SSH 公鑰。這把鑰匙既讓他登入本城邦的機器，也是本城邦秘密的 age 接收者，而且只對本城邦生效：CClan 用 clan inventory 的 per-tag settings 下發 SSH 金鑰，用 `vars.settings.recipients.hosts` 按機器限定誰能解密，城邦之間在結構上彼此隔離。城邦的 PDS 自動加入聯邦的身份網絡（例如 Zuzalu 的 `did:zu` 目錄 `plc.zuzalu.ink`），居民的 handle 掛在城邦網域下並由 Caddy 按需簽發證書；新城邦上線後自動出現在聯邦 registry 裡，前端無需配置就能在註冊流程中列出它。快閃城市有開放與關閉日期，關閉後 `cclan sunset` 會提醒居民遷移帳號、做最後一次備份並把城邦歸檔。現有的 docker compose 服務（例如 4Seas 的 Community Account System）可以作為 app 塊遷入，隨機秘密、需要人輸入一次的外部憑據、PostgreSQL 與備份都由 clan 管理。

## 倉庫結構

| 路徑 | 內容 |
| --- | --- |
| `cmd/cclan`、`internal/` | CLI：TOML 解析、規格與校驗、編譯器、與 clan 的介面、探測、pico 風格的輸出 |
| `nix/services/` | 五個 clanService：`@cclan/base`、`@cclan/pds`、`@cclan/portal`、`@cclan/plc`、`@cclan/app` |
| `internal/scaffold/federation/` | 聯邦倉庫模板，`cclan init` 與 `nix flake init` 共用 |
| `examples/zuzalu/` | 完整範例：公地 hub、常設城邦 4seas、快閃城市 lanna、已歸檔的 montenegro，以及生成的 `cclan/` |
| `tests/eval.sh` | 用真實的 clan 生成全部 vars，並對範例的每台機器求值完整的 NixOS 系統 |
| `docs/` | 架構設計、聲明格式參考、CLI 參考 |

## 文檔

設計的來龍去脈、分層、與 clan 原語的對應、多租戶模型、生命週期，以及 zuzalu.ink 的開城與入籍流程如何被自動化，都寫在 [docs/architecture.md](docs/architecture.md)。每個聲明鍵的類型、預設值與含義見 [docs/spec.md](docs/spec.md)，每條命令與 CLI 的設計原則見 [docs/cli.md](docs/cli.md)。

## 開發與驗證

`go test ./...` 覆蓋解析、校驗、編譯（範例的 `cclan/` 是 golden 文件，可用 `go test ./internal/compile -update` 重寫）、生命週期、計劃的影響分析，以及每條命令的端到端行為。`nix build .#cclan` 在構建時跑同一套測試。`tests/eval.sh` 需要 `clan` 與網路，它把範例聯邦交給真實的 clan-core：生成全部 vars，再把每台機器求值到 `system.build.toplevel`，什麼都不部署。

## 授權

MIT
