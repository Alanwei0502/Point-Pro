# Logo 與網站圖示

章魚小二：綁著白毛巾、微笑的章魚。橘色和產品首頁的強調色（`--spark`）一致。輪廓都用曲線，不要照像素格線畫，在高解析度螢幕上會看到鋸齒。

| 原始檔 | 用在哪裡 |
|---|---|
| [`logo.svg`](../../apps/web/src/features/site/logo.svg) | 產品首頁左上角；`apple-icon.png`（180px，背景改成沒有圓角，由 iOS 自己裁切） |
| [`icon.svg`](../../apps/web/src/app/icon.svg) | 瀏覽器分頁；`favicon.ico`（16、32、48px，給不支援 SVG 圖示的瀏覽器） |

分頁的圖示只有 16px，所以 `icon.svg` 沒有微笑、眼睛比較大，其他和 `logo.svg` 相同。改了其中一個，另一個也要一起改。

`apple-icon.png` 和 `favicon.ico` 在 `apps/web/src/app/`，修改原始檔之後要重新輸出。
