# 公開示範

<https://alanwei0502.github.io/takotable/demo/>：可以逛的「ABC熱炒」。每一頁都是系統真正輸出的畫面，存成靜態檔放在 GitHub Pages，沒有伺服器，所以不用錢、不會停機，也沒有人能弄亂資料。

```bash
make showcase demo   # 產生 apps/web/out，需要 Docker
make test-demo       # 用真的 Chrome 檢查，紀錄在 apps/web/demo-record.html
node apps/web/demo/serve.ts   # 在 http://localhost:4173/takotable/ 看結果
```

`main` 有變動時由 [pages.yml](../../../.github/workflows/pages.yml) 產生並發布；PR 改到示範時也會試著產生，但不發布。

## 怎麼產生

1. `apps/api/cmd/demo` 在用完就丟的資料庫建立 60 天的營業紀錄與「今晚」的所有情境。全部經由真正的 API，不直接寫資料表，所以畫面不會出現系統做不到的狀態。LINE Pay、Stripe、出單機與登入用的是開發環境的模擬器。
2. `export.ts` 啟動正式版本的網頁，從幾個起點沿著連結讀完每一頁（中文與英文），換成靜態檔的網址。
3. `runtime.ts` 在瀏覽器裡最先執行，把會找伺服器的動作換掉：換頁前往靜態檔、送出時說明這是示範、即時更新永遠沒有變動。對話框、購物車與搜尋是原本的程式，照常可以用。

產品的程式不知道有示範存在，只有 `next.config.ts` 的 `assetPrefix` 與 `i18n/request.ts` 的時區可以從外面設定。

## 改東西時要注意

- **時間永遠是晚餐時間。** 產生的時候可能是早上，所以挑一個「現在是晚上 7 點多」的時區給門市，再把畫面上的時區名稱換回台北。瀏覽器的時鐘也從產生的那一刻開始走，「等了幾分鐘」才會對。
- **新增情境**：在 `apps/api/internal/demo` 建立資料，需要固定連結的頁面放進 `Manifest.Pages`，再加到 `src/features/site/scenarios.ts` 與兩份翻譯的 `Demo.groups`。清單裡的頁面不存在時，產生會失敗。
- **資料都是虛構的。** 客人的電話一律是 `0900-000-xxx`，email 用 `example.com`。
- **餐點照片預設不放。** `abc.json` 裡的照片沿用自舊版，還沒確認使用權，不能公開。在本機看有照片的樣子用 `WITH_PHOTOS=1 make demo`，照片會下載到 `demo/.photos`（不進 git）。
- **不用真實的店名與商標**，包含飲料的品牌。
