# 和市面上 POS 系統的比較

比較五家台灣的餐飲 POS，用來決定 [roadmap](roadmap.md#給真正的餐廳使用) 要先補什麼。

內容整理自各家官網，查證於 2027-01-01，沒有實際試用。**「沒寫」代表讀過的頁面沒有提到，不代表沒有這個功能**。BearPOS 的頁面有些是 2018 年的內容，可能已經過時。

| | [iCHEF](https://www.ichefpos.com/zh-tw) | [Ushow](https://www.ushowpos.com/) | [飲食共和國](https://www.twroct.com/) | [BearPOS](https://www.bearpos.me/bearpos/) | [Cool-Bowl](https://cool-bowl.com/) | 章魚小二 |
|---|---|---|---|---|---|---|
| 主要裝置 | iPad | iPad、Android、Windows | Windows 主機、Android 手持與平板 | iPad、iPhone | 手機、平板、瀏覽器 | 瀏覽器 |
| 出單機 | 有 | 有 | 有 | 有 | 有 | **沒有** |
| 依出餐區分開 | 出單機 | 廚房螢幕 | 沒寫（有兩台出單機的方案） | 出單機 | 不支援 | **沒有** |
| 廚房螢幕 | 沒寫 | 有 | 沒寫 | 規劃中 | 有 | 有 |
| 菜單套餐 | 有 | 有 | 沒寫 | 有 | 有 | **沒有** |
| 拆帳 | 均分、依品項 | 沒寫 | 有 | 均分、依品項 | 依品項，發票分開 | **沒有** |
| 線上訂位 | 有 | 沒寫 | 有 | 有 | 有 | 有 |
| 訂金、候位 | 有 | 沒寫 | 沒寫 | 沒寫 | 有 | 沒有 |
| 掃碼點餐 | 有 | 有 | 有 | 有 | 有 | 有 |
| 顧客自己點外帶 | 有 | 有 | LINE 點餐 | 有 | 有 | **沒有** |
| 外送平台 | Uber Eats、foodpanda | Uber Eats | 沒寫 | Uber Eats | Uber Eats | 沒有 |
| 會員集點 | 有 | 有 | 有 | 有 | 有 | 沒有 |
| 電子發票 | 有 | 有 | 有 | 有 | 有，店家用自己的帳號 | **沒有** |
| 刷卡 | 金額帶入台新刷卡機 | 金額帶入刷卡機 | 手持機本身可刷 | 沒寫 | 只記錄 | 只記錄 |
| 斷網時 | 宣稱可點餐結帳 | 沒寫 | 沒寫 | 沒寫 | App 可點餐、收現金、印單 | **不能用** |
| 庫存、打卡 | 有 | 有 | 有 | 沒寫 | 有 | 沒有 |
| 費用（新台幣） | 月費 1,950 起，開通 990 | 沒寫 | 買斷 16,490 或年租 6,980，另加雲端年費 990 | 一次 39,900 起，另加年費 7,200（含發票 9,600） | 月費 399 到 2,199 | 一家門市免費 |

## 看出來的事

- **電子發票、掃碼點餐與會員集點五家都有**，已經是基本功能，不是賣點。
- **出單機是預設的工作方式**。iCHEF、BearPOS 與 Cool-Bowl 都用 Star mC-Print3。
- **斷網是雲端系統最大的弱點**，iCHEF 與 Cool-Bowl 都當成賣點。Cool-Bowl 說明只有安裝 App 才能緊急收銀，用 Safari 開網頁不行，而且出單機走店內網路，不經過雲端。
- **最像我們的是 Cool-Bowl**：同樣以網頁為主，店家用自己的 LINE Pay、綠界與發票帳號，平台不經手款項。單店月費 399 到 599 元，價格很難比它低。
- **我們已經有而且不輸的**：依座位圖自動分配與併桌、桌況與下一步提示、多人同時操作不會重複收錢、先數錢才顯示差額的現金清點、操作紀錄。**先找重視訂位與桌邊服務的小型餐廳**，不要和飲料店、零售方案競爭。

## 暫時不做

| 功能 | 原因 |
|---|---|
| 庫存、進銷存 | 要維護食材與配方，小店不一定用；先用售完標示 |
| 打卡、排班、薪資 | 是另一種產品，也牽涉勞動法規 |
| 自助點餐機 | 客人用自己的手機掃碼就能點 |
| 自己的外送派單、團訂 | 和訂位、桌邊服務的方向不同 |

## 讀過的主要頁面

- iCHEF：[價格](https://www.ichefpos.com/zh-tw/pricing)、[功能](https://www.ichefpos.com/zh-tw/technology-pos)、[硬體](https://www.ichefpos.com/zh-tw/hardware)、[支付](https://www.ichefpos.com/zh-tw/third-party-payment)、[拆單](https://support.ichefpos.com/?p=13114)、[併單](https://support.ichefpos.com/?p=13059)、[套餐](https://support.ichefpos.com/?p=14055)、[出單機分單](https://support.ichefpos.com/?p=14230)
- Ushow：[機種比較](https://www.ushowpos.com/pos-compare/)、[廚房螢幕](https://www.ushowpos.com/kds/)、[刷卡](https://www.ushowpos.com/payment/)、[電子發票](https://www.ushowpos.com/elecinvoice/)、[會員](https://www.ushowpos.com/member/)
- 飲食共和國：[方案](https://www.twroct.com/plans)、[功能](https://www.twroct.com/applications)、[周邊](https://www.twroct.com/accessories)
- BearPOS：[餐飲業](https://www.bearpos.me/bearpos/restaurants)、[選購](https://www.bearpos.me/bearpos/purchase)、[Uber Eats](https://www.bearpos.me/bearpos/ubereats)
- Cool-Bowl：[功能](https://cool-bowl.com/pos/features)、[價格](https://cool-bowl.com/pricing/pos)、[硬體](https://cool-bowl.com/pos/hardware)、[常見問題](https://cool-bowl.com/pos/faq)、[訂位](https://cool-bowl.com/pos/reservations)
