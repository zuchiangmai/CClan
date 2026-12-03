# 驗證流程走查

這份文檔是一份可以從頭照著跑的驗證流程，對象是規格版本 3（pol V0.3 的城）。它用範例聯邦 `examples/zuzalu/` 的一份副本，把一位社區主理人從設計社區到城上線的每一步走一遍，每一步都說明要跑什麼、應該看到什麼、看到什麼才算過。流程越往後需要的東西越多：第 1 到 6 節只需要 Go 或 Nix，第 7 節另外需要一份 pol 檢出與 Node 22.18 以上，第 8 節需要 Docker（或 Nix 與 clan），第 9 節說明權限，第 10 節才碰真的伺服器。前九節都不會改變任何線上的東西，第 10 節的每條命令都要你加上 `--write` 才會執行。想先裝好工具、或從網站與二進位開始，見 [../getstarted.md](../getstarted.md)。文中的命令輸出是 2026-11-27 在範例上實際執行的結果，第 2 節的截圖在 2026-12-03 重拍，CLI 的介面是英文，關掉了顏色；DID、埠與天數會因時間與機器不同而不同，其餘應該逐字一致。每個鍵的定義見 [spec.md](spec.md)，每條命令見 [cli.md](cli.md)，`@cclan/pol` 在機器上做了什麼見 [../nix/services/README.md](../nix/services/README.md)，設計的來由見 [architecture.md](architecture.md)。

## 0. 準備

在 cclan 倉庫的根目錄建出 `cclan`，再把範例聯邦複製一份來玩，之後所有命令都在副本裡跑，倉庫本身保持乾淨。`go generate` 先把 cclan 編成 WebAssembly，讓第 2 節的頁面能在瀏覽器裡跑它；略過這一步，頁面會退回由伺服器執行每條命令。有 Nix 的話，`nix build .#cclan` 做的是同一件事，產物在 `result/bin/cclan`；已經從 Releases 安裝的 cclan 也帶著 WebAssembly。

```bash
go generate ./internal/cli
go build -o /tmp/cclan ./cmd/cclan
rm -rf /tmp/zuzalu && cp -r examples/zuzalu /tmp/zuzalu && cd /tmp/zuzalu
export CCLAN=$OLDPWD           # cclan 倉庫的位置，後面幾節要用
```

第 7 節要一份 pol 的檢出，預設位置是 `~/src/pol`（其他位置用 `POL=` 指定），並在裡面先裝好依賴：`cd ~/src/pol && npm ci`。第 8 節要 Docker 正在運行，第一次跑會下載 clan-core、nixpkgs 與 pol 的 npm 依賴，視網絡可能要一小時以上，可以先在背景開始（見第 8 節），回來再做前面幾節。

## 1. 範例聯邦的樣子

```
$ cclan city ls
Name        Stage     Node      Phase     Window                Domain                 Plan
====        =====     ====      =====     ======                ======                 ====
chiangmai   ready     own node  live      permanent             zuchiangmai.com        village
lanna       ready     node sg1  upcoming  opens in 44 days      lanna.zuzalu.ink       custom
montenegro  archived  node sg1  archived  closed 1282 days ago  montenegro.zuzalu.ink  minimal
tokyo       ready     node sg1  live      permanent             tokyo.zuzalu.ink       gathering

$ cclan node ls
Name       Hosting    Machine         Region  Cities  Names
====       =======    =======         ======  ======  =====
chiangmai  dedicated  chiangmai-node  th      1       chiangmai
sg1        shared     zuzalu-sg1      sg      2/20    lanna tokyo

$ cclan check
ok  zuzalu: 4 cities, 2 nodes, 3 machines, 9 clan instances
warn: cities/lanna.toml:9: (lanna) has no coordinators: the city starts with nobody who can admit residents or change its card; add city.coordinators (a did:zu)
```

範例是一個完整的聯邦倉庫：`cclan.toml` 與 `cities/*.toml` 是聲明，`cclan/` 是 cclan 編譯出的 inventory 與生成檔，`flake.nix` 與 `clan.nix` 和 `cclan init` 寫出的完全相同（有測試保證），把 clan-core、cclan 與 pol 接在一起。四座城各代表一種情況。chiangmai 獨立託管在自己的機器上，開放個人短名；tokyo 與 lanna 住在共享機器 sg1 上，同一臺機器會跑兩個 pol 主機；lanna 是快閃城市，入城方式是 `open`，也故意沒有主理人，所以 `check` 給出一條提醒；montenegro 已經歸檔，不會被部署。四座城都還沒有記下城的 DID，所以 stage 都停在 `ready`，等到第 6 節記下 DID 才會變成 `live`。這一節過關的條件是 `check` 以 `ok` 結束、退出碼是 0，提醒不影響退出碼。

## 2. 主理人在瀏覽器裡設計社區：`cclan web`

這一節的截圖都是在範例聯邦裡實際跑 `cclan web` 拍下的，桌面是 1440×900，手機是 iPhone 13 的 390px 寬。照著做的時候，畫面應該和截圖一致；不一致的地方就是值得回報的問題。

```
$ cclan web
 cclan  • web

(cclan.toml) /tmp/zuzalu, read only
    open http://127.0.0.1:8484/#t=3f9c...
ctrl-c stops it
```

打開印出來的網址。網址裡 `#t=` 後面是這次啟動才有的令牌，只放在網址的片段裡：瀏覽器不會把片段送進請求網址，頁面改用 `X-CClan-Token` 標頭帶著它。頁面左邊是「Design a community」表單，右邊是同一個 cclan 的終端，右上角標著 `read only`，表示這頁不能寫任何東西。

![cclan web 剛打開：左邊是設計表單，右邊是終端，右上角標著 read only](img/web/01-start.png)

先看終端上方的狀態列：`cclan dev in this browser · WebAssembly · ready in 170 ms`。右邊這個終端裡跑的 cclan 不在伺服器上，而是 cclan 本身編譯成的 WebAssembly，載入到瀏覽器的一個 Web Worker 裡，讀的是倉庫的一份副本（見下面「終端」一小節）。在提示符後面打 `node ls`，輸出應該和第 1 節一模一樣，只是有顏色；每條命令右邊標著它在哪裡跑（`browser` 或 `host`）與花了多久，讀取類的命令通常在幾十毫秒內完成。品紅色帶底線的命令可以點擊，它會被放到命令列上。兩欄各自捲動，整頁本身不會出現捲軸；按 ctrl-\ 或左上的 Design 可以把表單收起來，讓終端佔滿整個寬度。

![在終端裡跑 node ls：每臺機器的容量、城數與機房](img/web/02-terminal.png)

然後在左邊填一座新城。名稱填 `Zuzalu Seoul`，子網域填 `seoul`，語言 `ko`、時區 `Asia/Seoul`、地點 `Seoul, KR`，選一個方案，再從應用裡增減幾個。表單最上面的「Community」一段是社區自己的介紹，方案會決定預設帶哪些應用，勾掉或補上都只影響這座城。

![表單的 Community 一段：名稱、網域、介紹、語言與方案](img/web/03-design-community.png)

往下捲是主機服務、居民與託管。主機服務只勾 AI 與轉寫時，表單下方會提示 `clan vars will ask for DEEPSEEK_API_KEY, SONIOX_API_KEY`，意思是這兩把鑰匙之後由 clan vars 在運營者的終端上問一次，網頁從頭到尾不碰鑰匙。入城方式選「Coordinators admit」（也就是 manual），勾上個人短名，頁面會提醒這需要一筆萬用字元 DNS 記錄。主理人 DID 填 `did:zu:ewvi7nxzyoun6zhxrhs64oiz`（zu 規範裡的範例 DID），託管選 Shared node、機房讓它挑最近有空位的，聯絡方式填一個願意給運營者看的帳號。表單底下的品紅色命令列會隨著每次修改即時更新，它就是這張表單會執行的那一條 `cclan city new`，複製到終端裡跑結果完全相同。

![表單的居民與託管兩段：入城方式、個人短名、主理人 DID、託管方式與聯絡方式](img/web/04-design-residents-hosting.png)

按 Preview，右邊的終端就以預覽方式執行那條命令：先說這座城被放在哪臺機器（`placed on sg1: fewest cities`），再印出將要寫的 `cities/seoul.toml` 全文，每一段都附上註解說明它的作用，結尾是 `NOTICE: changes not committed`。這時「Create city file」按鈕是灰的，因為頁面以唯讀方式啟動。

![按 Preview 之後：終端印出將要寫的 cities/seoul.toml，什麼都沒有寫](img/web/05-preview.png)

頁面有幾道門，值得親手試一下。在終端裡輸入 `city new x --write`，會得到 `error: this page is read only; start it with cclan web --allow-write to create cities from it`；輸入 `up seoul --write`，會得到 ``error: `cclan up --write` runs on an operator's terminal: it deploys or archives``，即使加了 `--allow-write` 也一樣，部署要等運營者另外以 `--allow-deploy` 打開（見本節最後）；輸入 `-C / city ls`，會被拒絕，頁面只在啟動它的那個倉庫裡工作。

![三道門：唯讀頁面拒絕寫入、任何頁面都拒絕部署、拒絕換到別的倉庫](img/web/06-read-only-gates.png)

不帶令牌直接呼叫介面會得到 401：

```bash
curl -s -o /dev/null -w '%{http_code}\n' -d '{"line":"city ls"}' http://127.0.0.1:8484/api/run    # 401
```

確認完之後按 ctrl-c，改用 `cclan web --allow-write` 重新啟動，打開新印出的網址（令牌每次都不同）。右上角的標籤變成 `may write city files`。把同一座城再填一次，按「Create city file」，終端會印出 `(seoul) city written to cities/seoul.toml`，接著列出下一步該由誰做什麼：運營者跑 `cclan city found seoul --write` 記下主機生成的 DID，主理人打開 `https://seoul.zuzalu.ink` 用主理人身份登入。

![可寫的頁面按下 Create city file：檔案已寫入，並列出運營者與主理人的下一步](img/web/07-create.png)

寫好之後在終端裡跑 `city show seoul`，看這座城被解析成什麼：網址、方案帶來的應用、落在哪臺機器、主機與 relay 的連接埠、資料目錄、主機服務與 clan vars 要問的鑰匙名稱、主理人 DID。`city did` 還是 `-`，要等主機第一次啟動、運營者跑過 `city found` 才有。聯絡方式只在這裡給運營者看，不會進註冊表。

![city show seoul：這座城解析後的網址、機器、連接埠、服務與鑰匙名稱](img/web/08-city-show.png)

再跑 `plan seoul` 與 `up seoul`（不加 `--write`）。`plan` 列出 clan inventory 會有哪些變化、哪些生成檔過期；`up` 列出部署時會依序執行的三步（`cclan gen --write`、`clan vars generate`、`clan machines update`），以及 clan vars 將要詢問的每一把鑰匙、屬於哪座城、存在哪臺機器的哪個 generator 下。這張表只有鑰匙的名稱，沒有值。到這裡為止，網頁做得到的就是讓運營者在按下部署之前，把要發生的事看得一清二楚；真正的 `cclan up seoul --write` 留在第 3 節的終端裡做。

![plan seoul 與 up seoul 的預覽：inventory 變化、部署三步與 clan vars 要問的鑰匙](img/web/09-plan-up.png)

最後跑 `node show sg1`，看 Seoul 落在共用機器上之後，那臺機器的容量（`3 of 20 used`）、上面有哪些城，以及每座城各自的網域、主機與 relay 連接埠、服務與入城方式。每座城在機器上是自己的 systemd 單元 `pol-<城>` 與自己的資料目錄 `/var/lib/pol/<城>`。

![node show sg1：同一臺機器上的每座城各自隔開](img/web/10-node-show.png)

手機上也可以試。頁面在 390px 寬時左右兩欄會疊成上下，整頁不會出現橫向捲動；終端裡的表格保持原本的欄位對齊，太寬時只在終端那一塊裡左右滑動，而不是把一列折成好幾行。

<p>
<img src="img/web/11-phone-form.png" alt="手機上的表單" width="300">
<img src="img/web/12-phone-terminal.png" alt="手機上的終端，表格在終端內左右滑動" width="300">
</p>

手機鍵盤沒有 Tab、ctrl 與方向鍵，所以在觸控螢幕上，終端底下多一排按鍵：Tab、^C、↑、↓、←、→、^R、Esc。

### 終端：cclan 在瀏覽器裡跑

這個終端是一個小小的 shell（`ccsh`），裡面的 cclan 是真的 cclan：`go generate ./internal/cli` 把 `cmd/cclan` 以 `GOOS=js GOARCH=wasm` 編成 `cclan.wasm.gz`（約 4 MB），`cclan web` 把它嵌在自己裡面。頁面打開時，Worker 把它編譯一次、啟動一次 Go 執行環境，之後每一條命令只是對這個常駐程式的一次呼叫，不再起新的程序，所以從冷啟動到第一條命令可用不到半秒，之後每條讀取命令十幾到幾十毫秒。cclan 讀寫檔案時，Go 的系統呼叫落在 Worker 裡的一個記憶體檔案系統上，裡面是伺服器交給運營者頁面的倉庫快照（`GET /api/fs`）：城的文件、`cclan.toml`、`cclan/`，不含 `.git`，也不含 `vars/` 裡加密過的鑰匙，只帶 `vars/per-machine/<機器>/<生成器>` 這些目錄的名稱，讓 cclan 知道哪座城的鑰匙已經問過。

不是每條命令都在瀏覽器裡跑。終端依 `cclan --json` 描述的命令樹分派：會寫東西（`--write`）、會連網（`status`、`dns`、`city found`）或要用到機器（`doctor`、`ssh`）的命令，交給伺服器照原本的權限檢查執行；寫完之後，頁面重新載入快照，所以下一條在瀏覽器裡跑的命令看到的就是剛寫進倉庫的東西。`clan` 與 `git` 也能直接打：`clan machines list`、`clan vars check <機器>`、`git log --oneline` 由伺服器在倉庫裡執行，輸出一邊產生一邊流回終端，ctrl-c 會停下伺服器上的那個程序。這張清單很短，而且只有讀取：會改機器的 `clan machines update` 只能經過下面的部署確認，碰到鑰匙的 `clan vars get/set` 一律拒絕（`clan vars list` 改由瀏覽器只列名稱，見下文），帶 `--flake`、`--no-index`、`--output` 這類會讀出倉庫之外或寫檔的參數也拒絕；只有運營者的頁面能用。

shell 本身的操作和平常的終端一樣。Tab 補全命令、子命令、旗標（附上每個旗標的說明）、城名、節點名、方案、服務與檔案路徑，有多個候選時打開選單；打字時灰色的字是歷史裡最近一條以此開頭的命令，→ 或 ctrl-f 接受，alt-f 只接受一個詞；↑ ↓ 只翻以目前輸入開頭的歷史，ctrl-r 搜尋歷史；ctrl-a、ctrl-e、alt-b、alt-f、ctrl-w、ctrl-u、ctrl-k、ctrl-y 照 readline 的意思；ctrl-l 清畫面，ctrl-c 停下正在跑的命令。命令可以用 `|`、`;`、`&&`、`||` 串起來，`$?` 是上一條的退出碼，提示符在退出碼不是 0 時會標出來；接到管線後面的 cclan 不輸出顏色，就像輸出不是終端時一樣。內建的 `ls`、`cd`、`cat`（TOML 與 JSON 有顏色）、`tree`、`grep`、`head`、`tail`、`wc`、`edit`、`download`、`which`、`jobs` 都讀那份快照；`help` 列出全部。一條命令還在跑時可以繼續打字，按 Enter 的命令排在後面依序執行；一次貼上好幾行也是一行一行跑。

![Tab 打開的選單：city new 的旗標與每個旗標的說明；上面是管線與在伺服器上跑的 git log](img/web/18-completion.png)

![ctrl-r 搜尋歷史](img/web/19-history-search.png)

同一個頁面也能脫離伺服器使用。`cclan site /tmp/site --write` 把頁面、cclan 的 WebAssembly、一個 Service Worker 與這個聯邦的 `seed.json`（不含 `.git`、`vars/` 與每座城的 `contact`）寫進一個目錄，放在任何靜態網站上，打開它就是一個只活在瀏覽器裡的聯邦：右上角標著 `in this browser only`，cclan 以 `--offline` 執行，`city new --write`、`gen --write` 寫進瀏覽器的檔案系統並存在 IndexedDB 裡，重新整理之後還在；`up --write` 在第一步之前就以離線為由停下，什麼都不會做一半。第一次造訪之後 Service Worker 留著整個網站，再打開時不必重新下載，斷網也能開。`Open folder` 或把資料夾拖進終端，會把本機的一個聯邦讀進來（同樣略過 `.git` 與 `vars/`），`download` 把它打包成 `.tar` 帶走，`reset` 回到範例。

clan 與 Nix 不能在瀏覽器裡執行，但 clan 讀的東西可以。cclan 把聯邦編譯成 `cclan/clan.json`，`clan.nix` 原樣把它交給 clan，所以瀏覽器裡的 cclan 能照 clan 的方式回答它的讀取命令：`clan machines list`（含 `--tags`）、`clan show`、`clan vars check <機器>` 與 `clan vars list <機器>`，以及 Nix 的 `nix flake metadata`（讀 `flake.nix` 與 `flake.lock`）。每個回答的第一行灰字說明它從哪裡來，命令右邊標著 `browser`。`clan vars check` 依每座城的主機服務列出 clan vars 該有的生成器，再看 `vars/per-machine/` 底下有沒有那個目錄：缺的標成 `missing`，並寫出哪一條 `cclan up` 會讓 clan 去問；鑰匙只有名稱，值從來不在瀏覽器裡。會建構、部署或碰鑰匙的命令（`clan machines update`、`machines install`、`vars generate`、`nix build`）不假裝執行，而是說明它在哪裡跑，並列出在有 Nix 的電腦上、在這個聯邦裡要打的命令，例如 `clan machines update zuzalu-sg1` 會列出那臺機器上每座城的 `nix develop -c cclan up <城> --write`；`vars get` 與 `vars set` 直接拒絕。運營者的頁面上，`cclan web` 允許在主機上跑的那幾條（`clan machines list`、`vars check`、`nix --version`）仍然交給主機上真的 clan 與 nix，其餘的才在瀏覽器裡回答。

![靜態頁面上的 clan：vars check 標出缺少的鑰匙，machines update 列出在有 Nix 的電腦上要跑的命令](img/web/21-clan-in-browser.png)

![靜態頁面上的 clan machines list 與 nix flake metadata：都從聯邦的檔案回答，不需要 Nix](img/web/22-nix-in-browser.png)

![只在瀏覽器裡：city new 寫進瀏覽器的檔案系統，up --write 以離線為由在第一步之前停下](img/web/20-browser-only.png)

### 從網頁部署，以及主理人自己的頁面

頁面也能指揮部署，但這是運營者另外打開的權限，預設是關的。權限分兩層。運營者的令牌就是啟動時印出的那一個，能跑全部的唯讀命令；`--allow-write` 讓它寫城的文件，`--allow-deploy` 讓它部署。主理人不拿運營者的令牌，而是由運營者用 `--grant` 給每座城發一把自己的令牌：`--grant tokyo` 只能看、只能碰 tokyo，`--grant tokyo:deploy` 再加上部署 tokyo 的權利（仍然要運營者開了 `--allow-deploy` 才算數）。

```
$ cclan web --allow-write --allow-deploy --grant tokyo:deploy,lanna
 cclan  • web

(cclan.toml) /tmp/zuzalu

operator, may write city files, may deploy:
    open http://127.0.0.1:8484/#t=operator...
coordinators of (tokyo), only this city, may add coordinators, may deploy:
    open http://127.0.0.1:8484/#t=65ef...
coordinators of (lanna), only this city, may add coordinators:
    open http://127.0.0.1:8484/#t=1eab...

every write and deploy from the page is logged below; ctrl-c stops it
```

把每個網址交給對應的人。頁面只聽 127.0.0.1，主理人不在這臺電腦上時，用 ssh 轉發把它帶過去（`ssh -L 8484:127.0.0.1:8484 運營者的電腦`），不要把 `--listen` 開到公網。

部署一定從計劃開始。在運營者的頁面上跑 `up tokyo`，計劃底下會多出一個紅框：它說明接下來會跑哪幾步、以 `cclan up tokyo --write --no-input` 的形式在跑著 `cclan web` 的這臺電腦上執行，並附上這份計劃的雜湊。能部署的頁面上，一座城的 `up` 會交給伺服器去算，因為雜湊要由伺服器算出、日後由它核對。也可以直接打 `up tokyo --write`：終端先印出同一份計劃，再在命令列上問 `deploy (tokyo), 2 steps on the host? type tokyo to confirm:`，打對城名才部署，日誌接著流進同一個區塊；ctrl-c 只是不再跟著看，部署會在伺服器上繼續，`jobs` 可以再接回來。

![up tokyo 的計劃底下出現 Deploy 按鈕與計劃雜湊](img/web/13-deploy-offer.png)

按「Deploy tokyo」（或在上面的確認裡打出城名），伺服器會先把計劃重算一次，和按鈕帶著的雜湊比對：步驟、clan vars 要問的鑰匙、`cclan.toml` 與每個 `cities/*.toml` 的內容，只要有一樣在看過計劃之後變了，就拒絕部署。比對通過後，部署在背景執行，頁面不斷拉取日誌，clan 的輸出逐行出現，用 `\r` 改寫同一行的進度（例如 nix 的 `[3/3] copying paths`）會在原地更新而不是堆成很多行，結束時框線變綠（失敗是紅色），按鈕變成「Deployed」。部署可以跑得比一個請求久，關掉頁面也不會中斷，重新打開時頁面會接著顯示同一份日誌。部署進行時，頁面拒絕任何寫入，同一時間也只會有一個部署。這張截圖裡的 clan 是一個只會印字的替身，因為這裡沒有真的機器；換成真的 clan，日誌就是 clan 自己的輸出。

![部署的即時日誌：clan vars generate 與 clan machines update 逐步完成，結束於 exit 0](img/web/14-deploy-log.png)

計劃看過之後若有人改了城的文件，舊的按鈕就不再有效。截圖裡在 `up tokyo` 顯示之後，`cities/tokyo.toml` 被加了一行註解，再按那個按鈕，伺服器回答計劃已經變了，請重新跑 `up tokyo` 看一遍。

![看過計劃之後城的文件被改了：部署被拒絕](img/web/15-deploy-plan-changed.png)

主理人打開自己的網址，看到的不是設計表單，而是「Your city」：只有自己那座城的 `city show`、`plan`、`up`、`status`、`dns`，加上聯邦公開的 `city ls` 與 `registry`。試著看別的城（`city show lanna`）或機器（`node ls`）都會被拒絕。tokyo 的授權帶 `:deploy`，所以 `up tokyo` 的計劃底下同樣會有 Deploy 按鈕；lanna 的授權沒有，計劃照樣看得到，但沒有按鈕，伺服器也會拒絕它的部署請求。主理人的頁面拿不到倉庫的快照，因為倉庫裡有每座城的聯絡方式，所以這頁的狀態列寫著 `cclan on 127.0.0.1:8484`，每條命令都在伺服器上經過同樣的檢查才跑；`clan`、`git` 也不對主理人開放。

![tokyo 主理人的頁面：只能碰 tokyo，看別的城或機器都被拒絕](img/web/16-coordinator-page.png)

鑰匙永遠不經過瀏覽器。只要 clan vars 還有鑰匙要問，計劃底下就不是按鈕，而是一段說明：請運營者在自己的終端上跑一次 `cclan up lanna --write`，讓 clan vars 以隱藏輸入問完鑰匙；之後同一座城就能從頁面部署。

![clan vars 還有鑰匙要問：頁面不提供部署，請運營者在終端上跑一次](img/web/17-deploy-blocked.png)

每一次從頁面寫入或部署，都會記在跑著 `cclan web` 的那個終端裡，包括是誰（運營者，或哪座城的主理人）、哪份計劃、跑了哪些步驟、結果如何，以及被拒絕的嘗試：

```
2026-11-27 08:05:28 operator: deploy of (tokyo) started, plan ba3cba924db1c7c9, job 4d927b8bfb45: clan vars generate zuzalu-hub zuzalu-sg1; clan machines update zuzalu-hub zuzalu-sg1
2026-11-27 08:05:32 operator: deploy of (tokyo), job 4d927b8bfb45, finished with exit 0
2026-11-27 08:05:34 operator: deploy of (tokyo) refused: the plan changed since it was shown
```

有一點要先想清楚再發 `:deploy`：部署一座共用節點上的城，`clan machines update` 會把整臺機器更新到倉庫現在的樣子，也就是同一臺機器上其他城在倉庫裡的改動會一起上線，而且門戶機器也會一起更新。計劃的表格會列出這些機器；只在信任那位主理人按下按鈕的時機時，才給共用節點上的城 `:deploy`。之後若接上 did:zu 登入，授權可以從令牌換成主理人簽名的身份，這是下一步。

截圖可以用 `tests/web-shots.js` 與 `tests/web-shots-deploy.js` 重拍，兩個腳本開頭寫著該怎麼起伺服器；先跑一次 `go generate ./internal/cli`，否則頁面沒有 WebAssembly 可載入，所有命令會改在伺服器上跑，狀態列也會這樣寫。

## 3. 同一件事用命令列做，並看它會讓 clan 做什麼

如果第 2 節已經從頁面寫出了 `seoul`，先 `rm cities/seoul.toml` 再做這一節，或直接跳到 `plan`。zuzalu.ink 的向導送出的申請 JSON 也可以直接變成城的文件，命令列上的旗標優先於申請裡的值：

```
$ cclan city new --from $CCLAN/examples/orders/seoul.json --coordinator did:zu:ewvi7nxzyoun6zhxrhs64oiz --services ai,stt --handles --write
placed on sg1: region sg, fewest cities
(seoul) city written to cities/seoul.toml
(seoul) stage ready, on node sg1

next:
    cclan plan seoul
    cclan up seoul --write
    # => https://seoul.zuzalu.ink
```

`placed on sg1` 是自動分配：共享託管的城放在同一機房裡還有空位、城最少的機器上。接著看它對 clan 的 inventory 有什麼影響，以及部署時會跑哪些命令：

```
$ cclan plan seoul
Change  Kind      Name           Owner    Detail
======  ====      ====           =====    ======
~       instance  cclan-pol      commons  @cclan/pol
~       instance  zuzalu-portal  commons  @cclan/portal

files: cclan/clan.json changed, cclan/registry.json changed, cclan/dns.txt changed

(zuzalu-hub) is updated too: its portal publishes the registry with each city's stage
then `cclan up seoul --write` runs:
    cclan gen --write
    clan vars generate zuzalu-hub zuzalu-sg1
    clan machines update zuzalu-hub zuzalu-sg1

$ cclan up seoul
#  Run                                         Why
=  ===                                         ===
1  cclan gen --write                           cclan/clan.json, cclan/registry.json, cclan/dns.txt out of date
2  clan vars generate zuzalu-hub zuzalu-sg1    create missing secrets
3  clan machines update zuzalu-hub zuzalu-sg1  build and switch

NOTICE: changes not committed, use `--write` to save operation
```

這裡要確認三件事：新城沒有產生新的 clan 實例，只是 `cclan-pol` 實例在 sg1 上多了一座城；要更新的機器只有 sg1 與放入口頁的 hub，chiangmai 的機器不受影響；不加 `--write` 的 `up` 什麼都沒做。再看這座城的全貌：

```
$ cclan city show seoul
ports         host 127.0.0.1:26759  relay 127.0.0.1:36759
data          /var/lib/pol/seoul
admit         manual
services      ai stt
api keys      DEEPSEEK_API_KEY SONIOX_API_KEY  (clan vars prompts)
handles       <name>.seoul.zuzalu.ink
coordinators  did:zu:ewvi7nxzyoun6zhxrhs64oiz
city did      -

next:
  operator: cclan city found seoul --write   # records the DID the host made
  organizer: open https://seoul.zuzalu.ink and sign in with the coordinator identity
```

（上面省略了前面幾行申請資料。）埠是由城的名稱算出來的，同一個名稱永遠得到同一對埠，`cclan check` 會擋下同一臺機器上的任何衝突。

## 4. 一臺機器，許多座城：每座城的 layer

```
$ cclan gen --write
$ cclan node show sg1
City   Domain            Port   Relay  Services              Admit   DID
====   ======            ====   =====  ========              =====   ===
lanna  lanna.zuzalu.ink  24921  34921  ai stt link geo sola  open    -
seoul  seoul.zuzalu.ink  26759  36759  ai stt                manual  -
tokyo  tokyo.zuzalu.ink  25993  35993  ai stt link geo sola  manual  -

systemd units pol-<city> and pol-<city>-relay; data in /var/lib/pol/<city>; `cclan node show sg1 --json` prints every layer
```

sg1 上現在有三座城，每座城會成為兩個 systemd 單元與一個自己的資料目錄。`cclan node show sg1 --json` 印出每座城的主機啟動時讀的 layer，seoul 的是這樣（每行一個 patch）：

```
{"op": "config", "id": "http",    "config": {"hostname": "127.0.0.1", "origins": ["https://seoul.zuzalu.ink"], "port": 26759}}
{"op": "config", "id": "did",     "config": {"data": "/var/lib/pol/seoul", "dev": false, "directory": "https://plc.zuzalu.ink"}}
{"op": "config", "id": "records", "config": {"data": "/var/lib/pol/seoul"}}
{"op": "config", "id": "auth",    "config": {"loginPage": "https://seoul.zuzalu.ink/login"}}
{"op": "config", "id": "cities",  "config": {"admit": "manual", "appoint": ["did:zu:ewvi7nxzyoun6zhxrhs64oiz"], "create": true,
                                             "endpoint": "https://seoul.zuzalu.ink", "handle": "seoul.zuzalu.ink",
                                             "keyFile": "/var/lib/pol/seoul/city.json", "name": "Zuzalu Seoul"}}
{"op": "disabled", "id": "near", "disabled": false}
{"op": "disabled", "id": "ai",   "disabled": false}
{"op": "disabled", "id": "stt",  "disabled": false}
{"op": "config", "id": "garden",  "config": {"domain": "seoul.zuzalu.ink"}}
```

這就是 pol 自己的 layer 格式，與 pol 倉庫 `deploy/zuchiangmai.com/layer.json` 是同一種東西。要確認的是：`create` 是 true，因為還沒記下城的 DID；`appoint` 是主理人；只有 seoul 選的兩項服務被打開；`garden.domain` 只在開了短名時才設定。第 7 節會把這份 layer 原封不動地交給真的 pol 主機。

## 5. 主理人的 DID 與更多主理人

```bash
cclan city coordinator seoul did:zu:<另一位主理人> --write      # 加一位
cclan city coordinator seoul did:zu:<另一位主理人> --remove --write
cclan city show seoul | grep coordinators
```

主理人的 DID 必須是合法的 `did:zu:` 加 24 個 base32 字元（`did:plc:` 也接受），寫錯時 `cclan` 當場拒絕。這份名單只在建城時用一次：主機把他們任命為主理人，之後的任免在城裡依城的治理規則進行，改這份名單不會撤掉已經任命的人。

## 6. 記下城的 DID

城的 DID 由主機在第一次啟動時生成，部署之後由運營者記下。真實流程是 `cclan city found seoul --write`：它問 `https://seoul.zuzalu.ink/.well-known/pol-city`，把答到的 DID 寫進 `city.did`。本機沒有線上的城，所以用 `--did` 直接給一個（可以用第 7 節本機主機生成的那個）：

```
$ cclan city found seoul --did did:zu:l7tfn2jdwe4r4p7zi54zvhma --write
city DID from --did
(seoul) city DID did:zu:l7tfn2jdwe4r4p7zi54zvhma recorded

next:
    cclan up seoul --write

$ cclan city show seoul | grep -E 'stage|city did'
stage         live
city did      did:zu:l7tfn2jdwe4r4p7zi54zvhma
```

記下之後，`cclan node show sg1 --json` 裡 seoul 的 `create` 變成 false：主機以後在缺少金鑰文件時會報錯，而不是悄悄生出第二座城，這保護了「還原備份出錯」的情況。`cclan registry` 裡 seoul 的 `stage` 也變成 `live`，zuzalu.ink 的進度頁讀的就是這個值。

## 7. 用真的 pol 主機起這座城（需要 pol 檢出）

`tests/pol-host.sh` 把 cclan 為一座城編譯出的 layer，交給 pol 檢出裡真正的主機，就像機器上的 `pol-<城>.service` 那樣啟動它。它只改兩件事：資料目錄與埠移到一個臨時目錄；did:zu 目錄改用 pol 自帶的開發用目錄 `@pol/devdir/server`，只聽 127.0.0.1，所以不會向 https://plc.zuzalu.ink 登記任何東西。在 cclan 倉庫的根目錄跑：

```
$ tests/pol-host.sh tokyo
(tokyo) layer of zuzalu-sg1, keys DEEPSEEK_API_KEY SONIOX_API_KEY
[devdir] did:zu directory for development on http://127.0.0.1:41235
[http] listening on http://127.0.0.1:41234
[cities] made the city did:zu:j3rd66ky3h4dhym5rxjy6zhn; its keys are in /tmp/tmp.dXhhQpGiby/data/city.json
[cities] operating did:zu:j3rd66ky3h4dhym5rxjy6zhn (admission: manual)
[stt] no key in SONIOX_API_KEY: only coordinators see the service, to read its state
[ai] no key in DEEPSEEK_API_KEY: only coordinators see the service, to read its state
[cities] the city is called Zuzalu Tokyo
ok: /.well-known/pol-city {"did":"did:zu:j3rd66ky3h4dhym5rxjy6zhn","name":"Zuzalu Tokyo","listed":true}
ok: /.well-known/zu-svc 200 application/cbor
```

過關的條件是最後兩行 `ok`：主機自己生成了城的 DID（金鑰在城的資料目錄裡，從不經過倉庫），用的是 layer 裡的入城方式與名稱，並在兩個 well-known 端點正確回答。中間兩行說明沒有 API 鑰匙時服務照樣啟動，只是只有主理人看得到；這正是 clan vars 提示留空時機器上會發生的事。帶上鑰匙再跑一次，這兩行就會消失：`DEEPSEEK_API_KEY=sk-... tests/pol-host.sh tokyo`。換一座城試開放入城：`tests/pol-host.sh lanna` 應該印出 `admission: open`。也可以讓它起第 3 節在副本裡新建的城：`PORT=41300 tests/pol-host.sh seoul /tmp/zuzalu`。加上 `HOLD=1` 時主機會一直運行，直到你按 ctrl-c，期間可以自己 `curl http://127.0.0.1:41234/.well-known/pol-city`。

## 8. 真實 clan-core 求值、clan vars 與 Nix 構建 pol（需要 Docker，或 Nix 與 clan）

這一節回答兩個在雲端驗證不了的問題：範例聯邦交給真實的 clan-core 能不能把每臺機器求值成完整的 NixOS 系統，以及 pol 能不能用 Nix 構建出來並從 Nix 商店裡起一座城。它在 Docker 裡裝好 Nix，跑 `tests/eval.sh`；只用 pol 檢出裡已提交的內容（預設是 `origin/main`），不碰工作區：

```bash
tests/docker-eval.sh                      # 求值、生成 vars、構建 pol、起一座城
POL_REV=HEAD tests/docker-eval.sh         # 改用 pol 檢出當前所在的分支
BUILD= tests/docker-eval.sh               # 只求值，不構建
```

它依序做這幾件事，每一步失敗都會停下並印出原因。第一步把範例複製到臨時目錄、鎖定 flake 輸入（pol 指向你的檢出），生成一把臨時的 age 鑰匙，再跑真實的 `clan vars generate`：每一個需要人回答的提示，包括每座城的 API 鑰匙，都以 `cclan-test` 自動回答。第二步跑 `cclan gen` 與 `cclan check`，然後逐一檢查每座開了服務的城：用 `clan vars get` 讀出機器上 `pol-<城>-keys/env` 的內容，確認每把該問的鑰匙都在裡面。這一步應該印出這樣的行：

```
ok: chiangmai on chiangmai-node has DEEPSEEK_API_KEY SONIOX_API_KEY from clan vars
ok: lanna on zuzalu-sg1 has DEEPSEEK_API_KEY SONIOX_API_KEY from clan vars
ok: tokyo on zuzalu-sg1 has DEEPSEEK_API_KEY SONIOX_API_KEY from clan vars
```

第三步用 `nix eval` 把每臺機器求值到 `system.build.toplevel`，印出一份 JSON：每臺機器的系統 derivation、root 的 SSH 授權對象、有城的機器上的 pol 單元（`pol-lanna`、`pol-lanna-relay`、`pol-tokyo`……）、vars 生成器（`pol-lanna-keys`……）與 Caddy 服務的名稱。三臺機器都有 `system` 就是通過；sg1 的 `caddy` 裡應該有 `lanna.zuzalu.ink` 與 `tokyo.zuzalu.ink`；chiangmai-node 的是 `zuchiangmai.com, chiangmai.zuzalu.ink`（網域與別名共用一個站點）、個人短名的 `*.zuchiangmai.com`，以及只聽本機的 ask 端點 `http://127.0.0.1:19999`。第四步（`BUILD=1`，Docker 裡預設開著）先從 pol 的 `package-lock.json` 算出 npm 依賴雜湊並印出 `pol npm_deps_hash = sha256-...`，用它構建 pol（工坊應用與網頁）、iroh 中繼與第一臺有城的機器上每一個 pol 單元，然後從 Nix 商店裡起那臺機器的第一座城（按名稱排序是 chiangmai-node 上的 chiangmai），等它在 `/.well-known/pol-city` 回答：

```
ok: built pol and pol-chiangmai-relay.service pol-chiangmai.service on chiangmai-node
ok: /.well-known/pol-city {"did":"did:zu:...","name":"Zuzalu ChiangMai","listed":true}
ok: /.well-known/zu-svc 200 application/cbor
ok: chiangmai runs from the store
```

這最後一步走的是第 7 節同一個 `tests/pol-host.sh`，只是 pol 換成 Nix 商店裡構建出的那一份，目錄同樣是只聽本機的開發用目錄，不會向 https://plc.zuzalu.ink 登記任何東西。

第一次跑可能要一小時以上，之後 Nix 商店留在 Docker 卷 `cclan-nix` 裡，幾分鐘就跑完，`docker volume rm cclan-nix` 可以刪掉它。容器預設經 Docker Desktop 的內建代理上網（`PROXY=` 關掉）；npm 太慢時加 `NPM_MIRROR=https://mirrors.cloud.tencent.com/npm`，結果與雜湊都不變。想親手看 clan vars 生成了什麼，可以在已經有 Nix 與 clan 的機器上直接跑 `KEEP=1 tests/eval.sh`，它結束時印出保留下來的臨時聯邦與 age 鑰匙的位置，然後：

```bash
export AGE_KEY=$(cat <保留的目錄>/.age-key)
clan vars list zuzalu-sg1 --flake <保留的目錄>
clan vars get zuzalu-sg1 pol-tokyo-keys/env --flake <保留的目錄>   # DEEPSEEK_API_KEY=cclan-test ...
```

已加密的密鑰檔在保留目錄的 `vars/per-machine/zuzalu-sg1/pol-tokyo-keys/env/` 底下，不帶 age 鑰匙是讀不到內容的。

## 9. 三層權限

權限分三層，前兩層在第 8 節的求值輸出裡就看得到，第三層要在線上的城裡看。第一層是運營者：`cclan.toml` 的 `[[operators]]`，他們的 SSH 公鑰出現在每一臺機器 root 的授權名單裡，也是每份 clan vars 密鑰的 age 接收者（`tests/eval.sh` 為了能自動跑，把接收者換成了臨時鑰匙，所以這一點要在你自己的聯邦裡看 `cclan/clan.json` 的 `vars.settings.recipients`），只有他們能跑 `cclan up --write` 與登入機器。第二層是城的管家：獨立託管的城可以在自己的文件裡寫 `[[stewards]]`（範例的 chiangmai 有一位 bob），管家的公鑰只出現在那座城自己的機器上，也只是那些機器密鑰的接收者；在第 8 節的 JSON 裡，`chiangmai-node` 的 `root` 應該比 `zuzalu-sg1` 多出 bob，sg1 上則沒有任何管家，因為共享機器只屬於運營者。同一臺機器上的城之間也隔開了：每座城的主機以自己的系統用戶 `pol-<城>` 運行，資料目錄權限是 0700，API 鑰匙的環境文件只有該城的用戶讀得到。

第三層是城裡的人，它不在機器上，而在城的記錄裡，由 pol 主機按 Zu 協議的城治理規則判定。主理人打開 `https://<城>/` 並用自己的 did:zu 登入（登入頁就是 layer 裡的 `auth.loginPage`），申請入城；主機看到名單裡的主理人提出申請，就先放行、再把對方任命為主理人，主機日誌裡會出現 `the city made did:zu:... coordinator`（在機器上用 `journalctl -u pol-<城>` 看）。之後換一個不在名單裡的身份申請入城：`admit = "manual"` 的城（tokyo、seoul）會讓這個申請停在那裡，等主理人在城裡放行；`admit = "open"` 的城（lanna）會立刻放行。運營者在這一層沒有任何特權：機器上的 root 能停掉主機，但不能替任何人簽名。

## 10. 上真機（可選，會改變東西）

以上都通過之後，才輪到真的伺服器。這一節的每條命令都會改變機器，所以只在你準備好的聯邦倉庫裡跑，不要在範例上跑。先用 `cclan init` 建一個自己的聯邦（見 [../README.md](../README.md)），在 `cclan.toml` 寫好機器的地址、運營者的公鑰與 `[pol] npm_deps_hash`（可以用 `nix run nixpkgs#prefetch-npm-deps -- ~/src/pol/package-lock.json` 算出來），然後：

```bash
cclan up commons --install --write    # 會清空並重裝 cclan.toml 裡的機器
cclan city new tokyo --name "Zuzalu Tokyo" --coordinator did:zu:<主理人> --services ai,stt --write
cclan dns tokyo                       # 先把列出的記錄加到 DNS，再往下
cclan up tokyo --write                # clan vars 會以隱藏輸入問一次每把 API 鑰匙，留空表示暫時不開
cclan city found tokyo --write        # 記下主機生成的城 DID
cclan up tokyo --write                # 讓 create 變成 false、registry 變成 live
cclan status tokyo                    # DID 相符、服務在答、證書天數
```

主理人接著照第 9 節打開城、登入、申請入城，就會成為主理人。要在機器上親眼確認時，`cclan ssh tokyo` 打開 sg1 的 shell，`systemctl status pol-tokyo pol-tokyo-relay` 看兩個單元，`cat /etc/cclan/pol.json` 看這臺機器上有哪些城，`ls -ld /var/lib/pol/*` 看每座城的資料目錄屬於各自的用戶。

## 11. 每一層驗證到了哪裡

下表是每一層已經驗證到的程度（2026-12-03 更新），你照著跑完第 8 節之後，最後兩列就可以改成「通過」。

| 層 | 怎麼驗的 | 結果 |
| --- | --- | --- |
| CLI、規格與編譯器 | `go test ./...`、`gofmt`、`go vet`、範例的 `cclan check`，CI 在每個 PR 上跑 | 通過 |
| `cclan web` | 單元測試（允許清單、令牌、`-C`、主理人授權的範圍、部署的計劃比對與背景任務、clan vars 未問完時不部署、主機上 clan 與 git 的允許清單），Playwright 走過表單、預覽、寫出城文件、手機寬度、以替身 clan 從頁面部署，以及終端在主機與瀏覽器之間的分流 | 通過 |
| 瀏覽器裡的 cclan | WebAssembly 構建在 CI 上檢查；Playwright 在 Chromium 裡跑運營者頁面與靜態網站，含 Service Worker 接手後斷網重新整理；瀏覽器裡 clan 與 nix 的讀取命令有單元測試 | 通過 |
| Nix 構建與發布 | `nix` 流程以提交的 `flake.lock` 在 Linux x86_64、aarch64 與 macOS 上構建 `.#cclan` 與 `.#site`；`pages` 流程把網站發布到 GitHub Pages；`release` 的構建步驟與 `install.sh`（含經 `gh` 下載與校驗碼不符時拒絕）在本機模擬過 | 通過；第一次真正的發布待推送標籤 |
| `@cclan/pol` 模組 | `tests/pol-module.nix` 以樁替代 clan 選項求值兩臺範例機器；生成的 Caddy 設定經 `caddy validate`；ask 端點只對城網域下的一層名稱答 200 | 通過 |
| layer 交給真的 pol 主機 | 第 7 節的 `tests/pol-host.sh`，對 pol `main` 的檢出，以及對 Nix 構建出的 pol | 通過：建城、入城方式、兩個 well-known 端點 |
| Nix 構建 pol | `nix/pol/package.nix` 對 pol `main` 的檢出實際構建（這次修好了網頁輸出到錯誤目錄的問題） | 通過 |
| 真實 clan-core 求值與 clan vars | 第 8 節的 `tests/docker-eval.sh` | 待你在本機跑 |
| 主理人任命與入城 | 第 9、10 節，需要線上的城與瀏覽器 | 待真機 |

還沒有在真實伺服器上 `clan machines install` 過，Caddy 的按需證書也只驗證到設定與 ask 端點，沒有真的向 Let's Encrypt 申請過。zuzalu.ink 讀取訂單的介面不在本倉庫裡，目前用申請 JSON 文件代替，接上之後只需把它的輸出交給 `cclan city new --from -`。
