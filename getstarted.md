# 在有 Nix 的本機上開始

這份文件寫給手上有一臺裝了 Nix 的 Linux 或 macOS、想把 cclan 從原始碼跑起來並逐層驗證的人。它從最輕的一步開始，每一步都說明成功時會看到什麼，越往後需要的東西越多：前三節只要 Nix，第四節要一份 pol 檢出，第五節要 clan，第六節才碰得到真的機器。每一節都可以停下來，前面驗證過的東西不會因為後面沒做而失效。更完整的逐步驗證與截圖在 [docs/walkthrough.md](docs/walkthrough.md)，每條命令的說明在 [docs/cli.md](docs/cli.md)。

## 0. 準備 Nix 與倉庫

cclan 的 flake 需要 Nix 的 `nix-command` 與 `flakes` 兩個實驗功能。如果你的 `~/.config/nix/nix.conf` 或 `/etc/nix/nix.conf` 裡還沒有開，可以寫進去，也可以只在這次的 shell 裡用環境變數打開，下面所有命令都假設它已經開著：

```bash
export NIX_CONFIG="experimental-features = nix-command flakes"
```

然後取得這個分支。網頁終端以 WebAssembly 執行 cclan 的這一版還在 `claude/stoic-keller-aqf6m7` 分支上，`github:zuchiangmai/CClan` 上目前沒有，這一點在第五節建立自己的聯邦時很重要：

```bash
git clone -b claude/stoic-keller-aqf6m7 https://github.com/kurtpan666/CClan.git
```

```bash
cd CClan
```

倉庫裡提交了 `flake.lock`，它把 nixpkgs 鎖在一個固定的版本上。所有人構建時用的是同一份 nixpkgs，所以 Go 編譯器與 stdenv 這些工具鏈在你的機器上只下載一次（壓縮後兩百多 MB，解壓進 `/nix/store` 後約 1.5 GiB），之後的每次構建與 `nix develop` 都直接用商店裡的那一份，直到有人刻意跑 `nix flake update` 換版本為止。若專案設好了 Cachix（見第 1 節之前的「不想自己編譯」），連 cclan 本身也是下載現成的，工具鏈都不必下載。

萬一你的網路連不到 github.com，可以讓 nixpkgs 改從 NixOS 自己的伺服器下載同一個版本，並且不改動鎖檔。用陣列寫，在 bash 與 zsh 裡都一樣，每個 `nix` 命令後面加上 `"${O[@]}"` 即可：

```bash
O=(--override-input nixpkgs https://releases.nixos.org/nixos/unstable/nixos-27.05pre1133805.c555305170f8/nixexprs.tar.xz --no-write-lock-file)
```

```bash
nix build "${O[@]}" .#cclan
```

不要把它寫成一個字串再以 `$O` 引用：zsh 不會按空白切開未加引號的變數，nix 會把整串當成一個旗標而回報 `unrecognised flag`。

## 不想自己編譯

只想用 cclan、不改它的人，不需要 Nix 的工具鏈。每個版本標籤（例如 `v0.3.0`）會由 GitHub Actions 構建 Linux 與 macOS 的 amd64、arm64 四個二進位，連同 `SHA256SUMS` 發布在倉庫的 Releases 頁面上。每個二進位約 14 MB，裡面已經帶著網頁終端需要的 WebAssembly，下載完就能跑 `cclan web`，打開印出的網址，頁面會自動載入一切。一行安裝（它核對 `SHA256SUMS`，不符就拒絕安裝，預設裝到 `~/.local/bin`）：

```bash
curl -fsSL https://raw.githubusercontent.com/kurtpan666/CClan/main/install.sh | sh
```

這行要等打過第一個版本標籤之後才能用。倉庫是私有的時候，匿名下載拿不到 Releases，先裝 GitHub CLI 並 `gh auth login`，再改用 `gh api repos/kurtpan666/CClan/contents/install.sh -H 'Accept: application/vnd.github.raw' | sh`，腳本會經 `gh` 下載並核對 SHA256SUMS。在那之前，可以從本機的檢出直接跑 `sh install.sh`，用 `CCLAN_RELEASE=v0.3.0` 指定版本，或者用 `CCLAN_BASE` 指向一個放著同樣檔案的鏡像。

用 Nix 的人，專案設好 Cachix 之後只要信任那個快取一次，`nix run` 與 `nix build .#cclan` 就直接下載構建好的 cclan，不再在本機編譯：

```bash
nix run nixpkgs#cachix -- use <快取名稱>
```

`cachix use` 會把快取的網址與公鑰寫進 Nix 的設定，在多使用者安裝的 Nix 上需要你是 `trusted-users` 之一，或者用 sudo 跑。快取的名稱見 README。

不想安裝任何東西、只想設計一座城的主理人，打開專案的公開網站即可（GitHub Pages，網址見 README）。第一次打開時瀏覽器自動下載約 4 MB 的 cclan 與範例聯邦，並由 Service Worker 留在瀏覽器裡，之後再打開幾乎是立刻可用，斷網也能用。那裡的 cclan 以 `--offline` 執行，可以設計、預覽、寫出城的文件並打包下載給運營者，但不能部署。

## 1. 用 Nix 構建 cclan

```bash
nix build .#cclan
```

這一步用 `nix/package.nix` 裡的 `buildGoModule` 構建 cclan。構建前它先跑 `internal/cli/web/build.sh`，把 cclan 自己再編譯一次成 WebAssembly、壓成 `cclan.wasm.gz`，並從 Go 的工具鏈複製 `wasm_exec.js`，所以 Nix 構建出來的 cclan 本身就帶著網頁終端需要的一切。構建時會跑整套 `go test`，第一次大約一兩分鐘，之後若原始碼沒有變，Nix 直接從商店取用。成功之後倉庫根目錄多了一個 `result` 連結（它已被 `.gitignore` 忽略）：

```bash
./result/bin/cclan version
```

應該印出 `cclan 0.3.0`。接著讓它檢查範例聯邦：

```bash
./result/bin/cclan -C examples/zuzalu check
```

成功時第一行是 `ok  zuzalu: 4 cities, 2 nodes, 3 machines, 9 clan instances`，後面跟著一條關於 `lanna` 沒有主理人的提醒，這是範例故意留下的，用來展示提醒長什麼樣子。不想留 `result` 連結的話，`nix run . -- -C examples/zuzalu check` 做的是同一件事。

如果要改程式碼，`nix develop` 會給你一個有 Go 與 gopls 的 shell。在裡面跑 `go generate ./internal/cli` 生成 WebAssembly（生成的兩個檔案不進 git），然後就可以用 `go run ./cmd/cclan` 代替 `./result/bin/cclan`。提交前要通過的檢查和 CI 相同，寫在 [AGENTS.md](AGENTS.md) 裡：`gofmt -l .` 沒有輸出、`go vet ./...`、`go test ./...`、範例的 `check`，以及 `GOOS=js GOARCH=wasm go vet ./cmd/cclan ./internal/...`。

## 2. 在瀏覽器裡跑 cclan

`cclan web` 會在你指定的那個聯邦倉庫上開一個網頁，所以先把範例複製一份出來，免得在頁面上寫進去的城弄髒倉庫裡的範例。把它初始化成 git 倉庫，終端裡的 `git log` 與 `git status` 才有東西可看：

```bash
cp -r examples/zuzalu /tmp/zuzalu && git -C /tmp/zuzalu init -q && git -C /tmp/zuzalu add -A && git -C /tmp/zuzalu -c user.name=me -c user.email=me@localhost commit -qm start
```

```bash
./result/bin/cclan -C /tmp/zuzalu web
```

它只聽 127.0.0.1，啟動後印出一個帶 `#t=` 令牌的網址，打開那個網址即可；令牌每次啟動都不同，只放在網址的片段裡，不會送上網路。頁面右邊終端上方的狀態列應該寫著 `cclan 0.3.0 in this browser · WebAssembly · ready in ...`，表示瀏覽器的 Web Worker 已經把 cclan 的 WebAssembly 載入，正對著倉庫的一份副本執行。在提示符後打 `node ls`、`city show tokyo`、`plan`，這些讀取類命令在瀏覽器裡跑，幾十毫秒就回來，每條命令右邊標著 `browser`。打 `clan machines list` 或 `git log --oneline`，這些交給 `cclan web` 在本機執行並即時串流回來，右邊標著 `host`；本機沒有 clan 時，`clan` 那一條會清楚地說找不到它，其他的照常運作。Tab 會補全命令、旗標、城名與檔案，ctrl-r 搜尋歷史，`help` 列出終端自己的內建命令。

預設的頁面是唯讀的，`city new ... --write` 會被拒絕。想從表單真的寫出一座城，用 `--allow-write` 重新啟動；想試部署流程，加 `--allow-deploy`，但部署會真的動到機器，留到第六節再說。頁面上每一處的預期樣子都有截圖，見 [docs/walkthrough.md](docs/walkthrough.md) 第 2 節，畫面和截圖不一致就是值得回報的問題。

同一個頁面也能脫離伺服器，成為一個靜態網站。`cclan site` 把頁面、cclan 的 WebAssembly、一個 Service Worker 與你的聯邦（`seed.json`）寫進一個目錄，那個目錄放在任何靜態主機上都能用。和其他會改變東西的命令一樣，先不加 `--write` 看它要寫什麼：

```bash
./result/bin/cclan -C examples/zuzalu site /tmp/site
```

```bash
./result/bin/cclan -C examples/zuzalu site /tmp/site --write && python3 -m http.server -d /tmp/site 8000
```

打開 http://localhost:8000 ，狀態列寫著 `in this browser · WebAssembly · ... · offline`。重新整理一次之後，Service Worker 已經接手，這時就算停掉 `http.server` 或斷網，頁面照樣打開、照樣能跑 `city ls`。`seed.json` 不含 `.git`、`vars/`，也不含每座城的 `contact`（那是只給運營者看的），預覽的最後一行會說它略過了幾個聯絡方式；除此之外的內容在網站公開之後就是公開的。`nix build .#site` 用範例聯邦做出同一個網站，GitHub Actions 的 `pages` 流程發布的就是它。

## 3. 求值 pol 的 NixOS 模組

這一步只需要 nixpkgs，不需要 clan，也不需要 pol 的原始碼（它用一個替身代替 pol 的套件），用來確認 `@cclan/pol` 這個 NixOS 模組在範例的 sg1 機器上會生成什麼：

```bash
nix-instantiate --eval --strict --json -I nixpkgs=https://channels.nixos.org/nixos-unstable/nixexprs.tar.xz -E 'import ./tests/pol-module.nix {}'
```

如果你的 `NIX_PATH` 裡已經有 `nixpkgs`，可以省掉 `-I` 那一段。幾秒之內它印出一份 JSON，裡面有 `caddy`（每個網域對應的 Caddy 設定，例如 `lanna.zuzalu.ink` 把 `/.well-known/*` 反向代理到這座城的主機埠）、每座城的 systemd 單元與 vars 生成器的名稱。能印出完整的 JSON 而沒有求值錯誤，就是這一步通過。

## 4. 用真的 pol 起一座城

這一步需要一份 pol V0.3 的檢出，而且已經裝好它的 npm 依賴。預設位置是 `~/src/pol`，放在別處就用 `POL` 指過去；npm 與 Node 可以從 Nix 取得，不必另外安裝：

```bash
git clone https://github.com/zuchiangmai/pol ~/src/pol
```

```bash
nix shell nixpkgs#nodejs -c sh -c 'cd ~/src/pol && npm ci'
```

```bash
nix shell nixpkgs#nodejs -c tests/pol-host.sh tokyo
```

`tests/pol-host.sh` 讀 cclan 為 tokyo 編譯出的 layer，以 `pol-tokyo.service` 在機器上啟動它的同一種方式在本機起一個真的 pol 主機，只是資料目錄與連接埠搬到臨時目錄，did:zu 目錄換成 pol 自己只聽本機的開發用目錄，所以不會向 https://plc.zuzalu.ink 登記任何東西。它確認主機生成了這座城的 DID、`/.well-known/pol-city` 與 `/.well-known/zu-svc` 有回答，最後印出 `ok` 的行。加上 `HOLD=1` 會讓主機一直跑到你按 ctrl-c，期間可以用瀏覽器打開它看看；連接埠被佔用時用 `PORT=` 換一個。沒有給 API 鑰匙時，AI 與轉寫服務只對主理人開放，這是預期的行為，不是錯誤。

## 5. 交給真實的 clan-core

這一步回答的是：範例聯邦交給真的 clan-core，每臺機器能不能被求值成完整的 NixOS 系統。它需要 `clan` 指令。clan-core 的 flake 提供 `clan-cli` 這個套件，可以這樣放進一個 shell（這一行是依 clan-core 的 flake 結構寫的，本文件撰寫時的環境連不到 git.clan.lol，沒有在這裡實際跑過）：

```bash
nix shell "https://git.clan.lol/clan/clan-core/archive/main.tar.gz#clan-cli"
```

在那個 shell 裡跑：

```bash
tests/eval.sh
```

它把範例複製到臨時目錄，把聯邦模板裡的 `cclan` 輸入改指向你這份檢出（`path:` 加上倉庫路徑），把 `pol` 指向 `$POL`，鎖定 flake 輸入，生成一把臨時的 age 鑰匙，然後跑真實的 `clan vars generate`：每一個需要人回答的提示都以 `cclan-test` 自動回答，你的真鑰匙從頭到尾不會出現。接著它用 Nix 構建 cclan、跑 `cclan gen` 與 `cclan check`，以 `clan vars get` 確認每座開了服務的城的鑰匙名稱都進了 clan vars（印出 `ok: tokyo on zuzalu-sg1 has DEEPSEEK_API_KEY SONIOX_API_KEY from clan vars` 這樣的行），最後把每臺機器求值到 `system.build.toplevel`，印出一份 JSON。三臺機器都有 `system` 欄位就是通過。整個過程不構建、不部署任何東西。

鎖定輸入時若 GitHub 很慢，可以把第 0 節的覆寫交給它：`NIX_FLAGS="--override-input nixpkgs https://channels.nixos.org/nixos-unstable/nixexprs.tar.xz" tests/eval.sh`。想親手翻看 clan vars 生成了什麼，加 `KEEP=1`，它結束時會印出保留的臨時聯邦與 age 鑰匙的位置，查看方式見 walkthrough 第 8 節。想更進一步用 Nix 真的構建 pol 並從 Nix 商店裡起一座城，加 `BUILD=1`；第一次跑時它會停在 pol 的 npm 依賴並印出 `pol npm_deps_hash = sha256-...`，把那個值以 `NPM_DEPS_HASH=sha256-... BUILD=1 tests/eval.sh` 再跑一次即可。那個雜湊也可以事先算好：`nix run nixpkgs#prefetch-npm-deps -- ~/src/pol/package-lock.json`。機器是 ARM 而沒有 x86_64 模擬時，加 `EVAL_SYSTEM=aarch64-linux` 讓每臺機器都按本機平台求值。沒有 Nix 但有 Docker 的人可以改跑 `tests/docker-eval.sh`，做的是同一件事。

## 6. 建立自己的聯邦，以及上真機

用這份檢出構建的 cclan 建立一個新的聯邦倉庫，`--pol` 可以指向你本機的 pol 檢出。和所有會改變東西的命令一樣，先不加 `--write` 看它要寫什麼，確認之後再加：

```bash
./result/bin/cclan init ~/my-federation --domain example.org --pol git+file://$HOME/src/pol
```

```bash
./result/bin/cclan init ~/my-federation --domain example.org --pol git+file://$HOME/src/pol --write
```

生成的 `flake.nix` 把 `cclan` 輸入寫成 `github:zuchiangmai/CClan`，那裡還沒有這個分支的內容，`@cclan/*` 這些 clan 服務因此會取自舊版。在本機測試時，把那一行改成指向你的檢出，例如 `cclan.url = "git+file:///home/me/CClan?ref=claude/stoic-keller-aqf6m7";`，或者不改檔案，只在鎖定時覆寫：`nix flake lock --override-input cclan path:/home/me/CClan`。之後 `nix develop` 進入這個聯邦的 shell，裡面有 clan 與 cclan，就可以照 [docs/walkthrough.md](docs/walkthrough.md) 第 3 節以後的流程用 `cclan city new`、`cclan plan`、`cclan up` 工作，也可以在這個倉庫上開 `cclan web`。

上真機會改變東西，請照 walkthrough 第 10 節一步一步做。`cclan up <城>` 不加 `--write` 只列出它將依序執行的三步與 clan vars 要問的鑰匙名稱；加上 `--write` 時，clan vars 會在你自己的終端上詢問 API 鑰匙，鑰匙只在那裡輸入，存進 clan vars 加密後的檔案裡，cclan 本身從不讀取、記錄或傳送鑰匙的值。

## 出問題時

`nix build` 卡在下載 nixpkgs 或回報 GitHub 的 403，多半是 API 的速率限制，用第 0 節的 `O`。構建在 `go test` 失敗時，`nix log` 加上它印出的 derivation 路徑可以看到完整的測試輸出，用 `nix develop -c go test ./...` 也能在本機重現。網頁終端的狀態列寫著 `cclan on 127.0.0.1:8484 · build the WebAssembly with go generate ./internal/cli ...` 而不是 `in this browser`，表示這個 cclan 是用 `go build` 或 `go run` 構建、事先沒有跑 `go generate ./internal/cli`，所以沒有帶 WebAssembly。頁面這時退回由伺服器執行每條命令，仍然可用，只是每條命令都標著 `host`；改用 Nix 構建的 `./result/bin/cclan`，或先跑 `go generate` 再構建即可。只有運營者的令牌會在瀏覽器裡跑，以 `--grant` 發給主理人的頁面一律由伺服器執行，這是設計如此。終端裡 `clan machines list` 說找不到 clan，就在有 clan 的 shell 裡啟動 `cclan web`（第五節的 `nix shell`，或聯邦倉庫的 `nix develop`）。`tests/pol-host.sh` 說找不到依賴，是 pol 檢出裡還沒跑 `npm ci`。`tests/eval.sh` 在鎖定輸入時失敗，先確認 `POL` 指向的是一個 git 倉庫（它以 `git+file://` 引用，只看已提交的內容），再確認連得到 git.clan.lol。
