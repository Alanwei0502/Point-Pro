# 網站圖示

章魚小二：綁著白毛巾的章魚。橘色和產品首頁的強調色（`--spark`）一致。

| 原始檔 | 用在哪裡 |
|---|---|
| [`icon.svg`](icon.svg) | `favicon.ico` 的 32、48px；`apple-icon.png`（180px，背景改成沒有圓角，由 iOS 自己裁切） |
| [`icon-16.svg`](icon-16.svg) | `favicon.ico` 的 16px。大圖直接縮小會糊掉，所以照像素格線另外畫 |

輸出的檔案在 `apps/web/src/app/`。修改原始檔之後要重新輸出這兩個檔案。

不要在 `apps/web/src/app/` 放 `icon.svg`：瀏覽器會優先用它，16px 的版本就不會出現。
