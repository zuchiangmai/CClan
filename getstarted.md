# 開始使用 cclan

cclan 有三個入口，需要的東西一個比一個多。只想設計一座城的主理人，打開網站就能用，什麼都不必裝。管理機器的運營者，安裝一個二進位就能跑 `cclan web` 與命令列。想改 cclan、或想把每一層都驗證一遍的人，在有 Nix 的 Linux 或 macOS 上從原始碼構建，照第 1 節以後的步驟一層一層往下走：第 1 到 3 節只要 Nix，第 4 節要一份 pol 檢出，第 5 節要 clan，第 6 節才碰得到真的機器。每一節都可以停下來，前面驗證過的東西不會因為後面沒做而失效。頁面每一處的預期樣子與截圖在 [docs/walkthrough.md](docs/walkthrough.md)，每條命令的說明在 [docs/cli.md](docs/cli.md)，資料存在哪裡、誰讀得到在 [docs/privacy.md](docs/privacy.md)。

## 打開網站，什麼都不必裝

`main` 每次更新，GitHub Actions 的 `pages` 流程就用 `cclan site` 做出一個靜態網站並發布到 GitHub Pages（這個倉庫是 `https://kurtpan666.github.io/CClan/`）。第一次打開時，瀏覽器下載約 4 MB 的 cclan（編譯成 WebAssembly）與範例聯邦，由 Service Worker 留在瀏覽器裡；之後再打開幾乎立刻可用，斷網也能用。狀態列寫著 `cclan 0.3.0 in this browser · WebAssembly · ready in ... ms · offline`，右上角標著 `in this browser only`。

左邊的表單設計一座城，右邊是真的 cclan 的終端：`city ls`、`city show tokyo`、`plan`、`up tokyo` 都在瀏覽器裡跑，十幾毫秒就回來。`city new ... --write` 寫進瀏覽器自己的檔案系統，存在 IndexedDB 裡，重新整理之後還在；`download` 把整個聯邦打包成 `.tar`，交給運營者部署。`Open folder` 或把資料夾拖進終端，可以載入你本機的一個聯邦。clan 與 Nix 不能在瀏覽器裡執行，但它們的讀取命令可以照樣打：`clan machines list`、`clan vars check zuzalu-sg1`、`nix flake metadata` 由瀏覽器裡的 cclan 從聯邦的檔案回答；`clan machines update`、`nix build` 這類要建構或部署的命令，會說明它們在哪裡跑，並列出在有 Nix 的電腦上要打的命令。網站上的 cclan 以 `--offline` 執行，什麼都不會部署。

網站要倉庫的 Settings、Pages 把來源設成 GitHub Actions 才會發布；倉庫是私有的時候，GitHub 只在付費方案上提供 Pages。

同一個網站也可以掛在聯邦自己的網域上，例如 `cclan.zuzalu.ink`，不依賴 GitHub。flake 提供一個 NixOS 模組 `nixosModules.site`，任何 NixOS 機器（clan 管理的或不是）匯入它，Caddy 就在指定的網域上服務 `cclan site` 的輸出，並自動取得證書。在那臺機器的設定裡加上：

```nix
imports = [ inputs.cclan.nixosModules.site ];
services.cclan-site = { enable = true; hostName = "cclan.zuzalu.ink"; };
```

`inputs.cclan` 是這個倉庫（`github:kurtpan666/CClan`）作為設定 flake 的輸入。再把網域的 A 記錄（有 IPv6 也加 AAAA）指向機器，開放 80 與 443 埠，照平常的方式部署即可，clan 的機器是 `clan machines update <機器>`。網站完全在訪客的瀏覽器裡執行，機器上不執行任何命令、不持有鑰匙、也不存狀態，所以它和機器上原有的服務互不相干。預設的網站帶著範例聯邦，`services.cclan-site.package` 可以換成用你自己的聯邦做的網站。模組讓每次回訪都向伺服器確認有沒有新版，新版的 `sw.js` 會讓訪客在下一次打開時換上新的一份；`nix flake check` 裡的 `site-caddy` 驗證它寫出的 Caddy 設定。

## 安裝 cclan

推送 `v0.3.0` 這樣的標籤時，`release` 流程構建 Linux 與 macOS 的 amd64、arm64 四個二進位，連同靜態網站的壓縮檔與 `SHA256SUMS` 發布在 Releases。每個二進位約 14 MB，WebAssembly 已經在裡面，裝好後 `cclan web` 打開的頁面立即可用。安裝腳本核對 `SHA256SUMS`，不符就拒絕，預設裝到 `~/.local/bin`：

```bash
curl -fsSL https://raw.githubusercontent.com/kurtpan666/CClan/main/install.sh | sh
```

倉庫是私有的時候，匿名下載拿不到腳本與 Releases。先安裝 GitHub CLI 並登入（`gh auth login`），改用下面這行；腳本偵測到已登入的 `gh`，就改經 `gh release download` 下載，一樣核對校驗碼：

```bash
gh api repos/kurtpan666/CClan/contents/install.sh -H 'Accept: application/vnd.github.raw' | sh
```

`CCLAN_RELEASE=v0.3.0` 指定版本，`CCLAN_BIN` 指定安裝位置，`CCLAN_BASE` 指向一個放著同樣檔案的鏡像（例如網路連 GitHub 很慢時）。

用 Nix 的人不必安裝，直接 `nix run github:kurtpan666/CClan -- web`。私有倉庫要讓 Nix 帶著權杖去取，在你自己的 `~/.config/nix/nix.conf` 加一行 `access-tokens = github.com=<權杖>`，權杖只寫在你自己的設定裡。專案設好 Cachix 之後（見最後一節），信任那個快取一次，`nix run` 就直接下載構建好的 cclan，不在本機編譯：

```bash
nix run nixpkgs#cachix -- use <快取名稱>
```

`cachix use` 把快取的網址與公鑰寫進 Nix 的設定，在多使用者安裝的 Nix 上需要你是 `trusted-users` 之一，或者用 sudo 跑。

## 0. 準備 Nix 與倉庫

從這裡開始是從原始碼構建。cclan 的 flake 需要 Nix 的 `nix-command` 與 `flakes` 兩個實驗功能。你的 `~/.config/nix/nix.conf` 或 `/etc/nix/nix.conf` 裡還沒有開的話，可以寫進去，也可以只在這次的 shell 裡打開，下面所有命令都假設它開著：

```bash
export NIX_CONFIG="experimental-features = nix-command flakes"
```

```bash
git clone https://github.com/kurtpan666/CClan.git && cd CClan
```

私有倉庫的 clone 要先登入：`gh auth login` 之後用 `gh repo clone kurtpan666/CClan`，或者用你在 GitHub 上登記過的 SSH 鑰匙 clone `git@github.com:kurtpan666/CClan.git`。

倉庫提交了 `flake.lock`，把 nixpkgs 鎖在一個固定的版本上。所有人構建時用的是同一份 nixpkgs，所以 Go 編譯器與 stdenv 這些工具鏈在你的機器上只下載一次（壓縮後兩百多 MB，解壓進 `/nix/store` 後約 1.5 GiB），之後的每次構建與 `nix develop` 都直接用商店裡的那一份，直到有人刻意跑 `nix flake update` 換版本為止。

萬一你的網路連不到 github.com，可以讓 nixpkgs 改從 NixOS 自己的伺服器下載同一個版本，並且不改動鎖檔。用陣列寫，在 bash 與 zsh 裡都一樣，在每個 `nix` 命令後面加上 `"${O[@]}"`：

```bash
O=(--override-input nixpkgs https://releases.nixos.org/nixos/unstable/nixos-27.05pre1133805.c555305170f8/nixexprs.tar.xz --no-write-lock-file)
```

```bash
nix build "${O[@]}" .#cclan
```

不要寫成一個字串再以 `$O` 引用：zsh 不會按空白切開未加引號的變數，nix 會把整串當成一個旗標而回報 `unrecognised flag`。

## 1. 用 Nix 構建 cclan

```bash
nix build .#cclan
```

這一步用 `nix/package.nix` 裡的 `buildGoModule` 構建 cclan。構建前它先跑 `internal/cli/web/build.sh`，把 cclan 自己再編譯一次成 WebAssembly、壓成 `cclan.wasm.gz`，並從 Go 的工具鏈複製 `wasm_exec.js`，所以 Nix 構建出的 cclan 本身就帶著網頁終端需要的一切。構建時會跑整套 `go test`，第一次大約一兩分鐘；之後原始碼沒變，Nix 直接從商店取用。成功之後倉庫根目錄多了一個 `result` 連結（已被 `.gitignore` 忽略）：

```bash
./result/bin/cclan version
```

應該印出 `cclan 0.3.0`。接著讓它檢查範例聯邦：

```bash
./result/bin/cclan -C examples/zuzalu check
```

成功時第一行是 `ok  zuzalu: 4 cities, 2 nodes, 3 machines, 9 clan instances`，後面跟著一條 `lanna` 沒有主理人的提醒，這是範例故意留下的。不想留 `result` 連結的話，`nix run . -- -C examples/zuzalu check` 做的是同一件事。`nix build .#site` 做出和 GitHub Pages 上一樣的靜態網站。

要改程式碼時，`nix develop` 給你一個有 Go 與 gopls 的 shell。在裡面先跑 `go generate ./internal/cli` 生成 WebAssembly（生成的兩個檔案不進 git），之後就能用 `go run ./cmd/cclan` 代替 `./result/bin/cclan`；沒有這一步，`cclan web` 會退回由伺服器執行每條命令。提交前要通過的檢查和 CI 相同，寫在 [AGENTS.md](AGENTS.md) 裡：`gofmt -l .` 沒有輸出、`go vet ./...`、`go test ./...`、範例的 `check`，以及 `GOOS=js GOARCH=wasm go vet ./cmd/cclan ./internal/...`；改了頁面就用 `tests/web-shots.js` 重拍 `docs/img/web/` 的截圖。

## 2. 在瀏覽器裡跑 cclan

`cclan web` 在你指定的那個聯邦倉庫上開一個網頁，所以先把範例複製一份，免得在頁面上寫出的城弄髒倉庫裡的範例。初始化成 git 倉庫，終端裡的 `git log` 與 `git status` 才有東西可看：

```bash
cp -r examples/zuzalu /tmp/zuzalu && git -C /tmp/zuzalu init -q && git -C /tmp/zuzalu add -A && git -C /tmp/zuzalu -c user.name=me -c user.email=me@localhost commit -qm start
```

```bash
./result/bin/cclan -C /tmp/zuzalu web
```

它只聽 127.0.0.1，啟動後印出一個帶 `#t=` 令牌的網址，打開它即可；令牌每次啟動都不同，只放在網址的片段裡，不會送上網路。狀態列寫著 `cclan 0.3.0 in this browser · WebAssembly · ready in ... · host: 127.0.0.1:8484`：瀏覽器的 Web Worker 載入了 cclan，正對著倉庫的一份副本執行（不含 `.git`，也不含 `vars/` 裡的任何鑰匙）。`node ls`、`city show tokyo`、`plan` 這些讀取命令在瀏覽器裡跑，右邊標著 `browser`。會寫東西或連網的命令，以及 `git log`、`clan machines list`、`clan vars check`、`nix --version`，交給 `cclan web` 在你的電腦上執行並即時串流回來，右邊標著 `host`。本機的 clan 不跑的其他讀取命令（例如 `clan vars list zuzalu-sg1`、`nix flake metadata`）由瀏覽器裡的 cclan 從聯邦的檔案回答。Tab 補全命令、旗標、城名、機器與檔案，ctrl-r 搜尋歷史，`help` 列出終端自己的內建命令，`clan --help` 列出 clan 在這裡能做什麼。

預設的頁面是唯讀的，`city new ... --write` 會被拒絕。想從表單真的寫出一座城，用 `--allow-write` 重新啟動；想試部署流程，加 `--allow-deploy`，但部署會真的動到機器，留到第 6 節。

同一個頁面也能做成靜態網站，也就是第一節的那種。`cclan site` 把頁面、WebAssembly、Service Worker 與聯邦（`seed.json`）寫進一個目錄。和其他會改變東西的命令一樣，先不加 `--write` 看它要寫什麼：

```bash
./result/bin/cclan -C examples/zuzalu site /tmp/site
```

```bash
./result/bin/cclan -C examples/zuzalu site /tmp/site --write && python3 -m http.server -d /tmp/site 8000
```

打開 http://localhost:8000 。重新整理一次之後 Service Worker 接手，這時就算停掉 `http.server` 或斷網，頁面照樣打開、照樣能跑 `city ls` 與 `clan machines list`。`seed.json` 不含 `.git`、`vars/` 與每座城的 `contact`（只給運營者看），預覽的最後一行會說略過了幾個聯絡方式；其餘的內容在網站公開之後就是公開的，不想公開的聯邦用 `--empty`。

## 3. 求值 pol 的 NixOS 模組

這一步只需要 nixpkgs，不需要 clan，也不需要 pol 的原始碼（它用一個替身代替 pol 的套件），用來確認 `@cclan/pol` 這個 NixOS 模組在範例的 sg1 機器上會生成什麼：

```bash
nix-instantiate --eval --strict --json -I nixpkgs=https://channels.nixos.org/nixos-unstable/nixexprs.tar.xz -E 'import ./tests/pol-module.nix {}'
```

`NIX_PATH` 裡已經有 `nixpkgs` 的話，可以省掉 `-I` 那一段。幾秒之內它印出一份 JSON，裡面有 `caddy`（每個網域的 Caddy 設定，例如 `lanna.zuzalu.ink` 把 `/.well-known/*` 反向代理到這座城的主機埠）、每座城的 systemd 單元與 vars 生成器的名稱。印出完整的 JSON 而沒有求值錯誤，就是通過。

## 4. 用真的 pol 起一座城

這一步要一份 pol V0.3 的檢出，並裝好它的 npm 依賴。預設位置是 `~/src/pol`，放在別處就用 `POL` 指過去；Node 與 npm 從 Nix 取得即可：

```bash
git clone https://github.com/zuchiangmai/pol ~/src/pol
```

```bash
nix shell nixpkgs#nodejs -c sh -c 'cd ~/src/pol && npm ci'
```

```bash
nix shell nixpkgs#nodejs -c tests/pol-host.sh tokyo
```

`tests/pol-host.sh` 讀 cclan 為 tokyo 編譯出的 layer，以機器上 `pol-tokyo.service` 的同一種方式在本機起一個真的 pol 主機，只是資料目錄與連接埠搬到臨時目錄，did:zu 目錄換成 pol 自己只聽本機的開發用目錄，所以不會向 https://plc.zuzalu.ink 登記任何東西。它確認主機生成了城的 DID、`/.well-known/pol-city` 與 `/.well-known/zu-svc` 有回答，最後印出兩行 `ok`。`HOLD=1` 讓主機一直跑到你按 ctrl-c，期間可以用瀏覽器打開它；連接埠被佔用時用 `PORT=` 換一個。沒有給 API 鑰匙時，AI 與轉寫服務只對主理人開放，這是預期的行為。輸出的樣子見 walkthrough 第 7 節。

## 5. 交給真實的 clan-core

這一步回答：範例聯邦交給真的 clan-core，每臺機器能不能被求值成完整的 NixOS 系統。它需要 `clan` 指令，clan-core 的 flake 提供 `clan-cli` 這個套件（這一行依 clan-core 的 flake 結構寫成，撰寫時的環境連不到 git.clan.lol，沒有實際跑過）：

```bash
nix shell "https://git.clan.lol/clan/clan-core/archive/main.tar.gz#clan-cli"
```

在那個 shell 裡跑：

```bash
tests/eval.sh
```

它把範例複製到臨時目錄，把聯邦 flake 的 `cclan` 輸入改指向你這份檢出（`path:` 加上倉庫路徑），`pol` 指向 `$POL`，鎖定輸入，生成一把臨時的 age 鑰匙，然後跑真實的 `clan vars generate`：每個需要人回答的提示都以 `cclan-test` 自動回答，你的真鑰匙從頭到尾不會出現。接著跑 `cclan gen` 與 `cclan check`，以 `clan vars get` 確認每座開了服務的城的鑰匙都進了 clan vars（印出 `ok: tokyo on zuzalu-sg1 has DEEPSEEK_API_KEY SONIOX_API_KEY from clan vars` 這樣的行），最後把每臺機器求值到 `system.build.toplevel`，印出一份 JSON。三臺機器都有 `system` 欄位就是通過。整個過程不部署任何東西。

`KEEP=1` 保留臨時聯邦與 age 鑰匙，讓你翻看 clan vars 生成了什麼（見 walkthrough 第 8 節）。`BUILD=1` 另外用 Nix 構建 pol 並從商店裡起一座城；第一次跑會停在 pol 的 npm 依賴並印出 `pol npm_deps_hash = sha256-...`，把它以 `NPM_DEPS_HASH=sha256-... BUILD=1 tests/eval.sh` 再跑一次即可，那個雜湊也可以先用 `nix run nixpkgs#prefetch-npm-deps -- ~/src/pol/package-lock.json` 算好。機器是 ARM 而沒有 x86_64 模擬時加 `EVAL_SYSTEM=aarch64-linux`。連 GitHub 很慢時，把第 0 節的覆寫交給它：`NIX_FLAGS="--override-input nixpkgs https://channels.nixos.org/nixos-unstable/nixexprs.tar.xz" tests/eval.sh`。沒有 Nix 但有 Docker 的人改跑 `tests/docker-eval.sh`，做的是同一件事。

## 6. 建立自己的聯邦，以及上真機

用構建好的 cclan 建立一個新的聯邦倉庫，`--pol` 可以指向你本機的 pol 檢出。先不加 `--write` 看它要寫什麼，確認之後再加：

```bash
./result/bin/cclan init ~/my-federation --domain example.org --pol git+file://$HOME/src/pol
```

```bash
./result/bin/cclan init ~/my-federation --domain example.org --pol git+file://$HOME/src/pol --write
```

生成的 `flake.nix` 把 `cclan` 輸入寫成 `github:zuchiangmai/CClan`。`@cclan/*` 這些 clan 服務取自這個輸入，而目前最新的程式在 `kurtpan666/CClan`，還沒同步過去。在那之前，鎖定時把它指向這個倉庫或你本機的檢出：

```bash
cd ~/my-federation && git init -q && git add -A && nix flake lock --override-input cclan github:kurtpan666/CClan
```

本機檢出用 `--override-input cclan path:$HOME/CClan`。之後 `nix develop` 進入這個聯邦的 shell，裡面有 clan 與 cclan，照 [docs/walkthrough.md](docs/walkthrough.md) 第 3 節以後的流程用 `cclan city new`、`cclan plan`、`cclan up` 工作，也可以在這個倉庫上開 `cclan web`，或用 `cclan site` 給主理人一個只活在瀏覽器裡的版本。

上真機會改變東西，請照 walkthrough 第 10 節一步一步做。`cclan up <城>` 不加 `--write` 只列出它將依序執行的步驟與 clan vars 要問的鑰匙名稱；加上 `--write` 時，clan vars 在你自己的終端上詢問 API 鑰匙，鑰匙只在那裡輸入，存進 clan vars 加密後的檔案，cclan 本身從不讀取、記錄或傳送鑰匙的值。

## 維護這個倉庫：CI 與發布

`.github/workflows/` 裡有四個流程。`ci` 在每次推送與 PR 上跑 Go 的檢查與 WebAssembly 構建。`nix` 在每個 PR 與 `main` 上，以提交的 `flake.lock` 在 Linux x86_64、Linux aarch64 與 macOS 上構建 `.#cclan` 與 `.#site`；倉庫設了變數 `CACHIX_NAME`（快取名稱）與密鑰 `CACHIX_AUTH_TOKEN`（能推送的權杖）之後，非 PR 的構建同時推上 Cachix。`pages` 在 `main` 更新時發布網站。`release` 在推送 `v<版本>` 標籤時發布二進位，標籤必須等於 `nix/package.nix` 的 `version`，所以發布新版本時先改那裡、合併，再推標籤：

```bash
git tag v0.3.0 && git push origin v0.3.0
```

`.github/dependabot.yml` 每月把這些 action 更新到 GitHub 支援的版本，以 PR 的形式送來。

## 出問題時

`nix build` 卡在下載 nixpkgs，多半是連不到 GitHub，用第 0 節的 `O`。構建在 `go test` 失敗時，`nix log` 加上它印出的 derivation 路徑看完整的測試輸出，`nix develop -c go test ./...` 能在本機重現。網頁的狀態列寫著 `cclan on 127.0.0.1:8484 · build the WebAssembly with go generate ./internal/cli ...` 而不是 `in this browser`，表示這個 cclan 構建前沒有跑 `go generate ./internal/cli`，頁面退回由伺服器執行每條命令；改用 Nix 構建的 cclan 或 Releases 的二進位，或先跑 `go generate` 再構建。以 `--grant` 發給主理人的頁面一律由伺服器執行，這是設計如此：倉庫裡有聯絡方式，不給主理人副本。終端裡 `clan machines list` 說主機上找不到 clan，就在有 clan 的 shell 裡啟動 `cclan web`（第 5 節的 `nix shell`，或聯邦倉庫的 `nix develop`）。靜態網站更新後還顯示舊版，是 Service Worker 留著舊的那一份，再重新整理一次就會換上新版。`git push` 被拒絕並提到 `workflow` scope，是推送用的權杖沒有修改 `.github/workflows/` 的權限，用 `gh auth refresh -h github.com -s workflow` 補上。`tests/pol-host.sh` 說找不到依賴，是 pol 檢出裡還沒跑 `npm ci`。`tests/eval.sh` 在鎖定輸入時失敗，先確認 `POL` 指向一個 git 倉庫（它以 `git+file://` 引用，只看已提交的內容），再確認連得到 git.clan.lol。
