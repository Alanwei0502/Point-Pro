# 餐廳現場的情境清單

餐廳與 POS 系統會遇到的情境，以及章魚小二怎麼處理。新增或修改行為時，先看有沒有相關的情境，並一起更新這份清單。

- **測試**欄是 `apps/api/internal/<領域>/` 裡的測試；E2E 在 `apps/web/e2e/`，單元測試在 `apps/web/src/`。
- 還沒處理的情況在「[已知的限制](#已知的限制)」，目前不支援的功能在「[不支援的情境](#不支援的情境)」。

## 訂位

測試在 `reservation`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 兩位顧客同時訂最後一張桌子 | 只有一位成功，另一位看到客滿 | `TestLastTableGoesToOneGuest`、`TestBookingTogether`、E2E `guest-booking` |
| 小組客人訂位 | 分配坐得下的最小桌位，不浪費大桌 | `TestAssign`、`TestGuestReservation` |
| 人數超過任何一張桌子 | 自動併桌，選座位圖上靠得最近的桌子，不看桌號 | `TestAssign`、`TestAssignNearestTables`、`TestCombineNearestTables`、`TestGuestReservation` |
| 訂位途中時段被別人訂走 | 顯示客滿，時段變成不能選 | E2E `guest-booking` |
| 送出訂位時斷線，不知道有沒有成功就再送一次 | 得到同一筆，不會多佔一張桌子或多寄一封信；店員代訂也一樣 | `TestGuestResends`、`TestStaffResends`、`TestSentTwiceTogether`、`src/lib/request-id.test.ts`、E2E `guest-booking` |
| 重送之前改了時間或人數 | 不會多一筆，也不會偷偷改掉原本的，說明第一次已經成立 | `TestGuestResends`、`TestStaffResends` |
| 訂在營業時間外、午休或快打烊 | 不能訂；用餐時間不會超過打烊 | `TestSlotsOn`、`TestIsSlot`、`TestOpeningHoursChange` |
| 日光節約時間換日 | 時段仍然正確 | `TestSlotsOnDaylightSavingDay` |
| 太晚訂、訂太遠、人數太多 | 不能線上訂，請顧客聯絡門市 | `TestOnlineBookable`、`TestGuestInput` |
| 有人大量佔位 | 限制每個 email 與 IP 的次數 | `TestGuestBookingLimits` |
| 確認信寄不出去 | 訂位仍然成立 | `TestBookingWhenMailIsDown` |
| 顧客自己取消 | 桌位立刻釋出；開始時間過了就不能取消 | `TestGuestReservation`、`TestGuestCancelsTooLate` |
| 顧客與門市同時取消 | 只取消一次 | `TestCancelTogether` |
| 客人打電話改時間、人數或桌子 | 店員修改；改不成時原本的桌子還在 | `TestUpdateReservation`、`TestUpdateReservationMail` |
| 店員指定桌子（例如包廂） | 可以自己選桌 | `TestStaffChoosesTables` |
| 用電話或姓名找訂位 | 可以搜尋，也看得到過去的紀錄 | `TestSearchReservations`、`TestGuestHistory` |
| 臨時公休 | 不能再訂；原本的訂位保留，由店員逐筆處理 | `TestOpeningHoursChange` |
| 用餐時間改短 | 已經訂好的不變，新的照新規則 | `TestOpeningHoursChange` |
| 客人遲到或沒來 | 開始之後可以標記未到，釋出桌子 | `TestStaffManagesReservations`、`TestReservationArrives`（`visit`） |
| 遲到的客人想換到剛空出來的桌子 | 只要從現在到結束都空著就能換；訂位的時間不變 | `TestLateGuestMovesToFreedTable`、`TestLateGuestCannotTakeBusyTable`、`src/features/reservations/day.test.ts` |
| 移除還有訂位或客人的桌子 | 不能移除 | `TestRemoveTableInUse` |
| 新增桌子 | 馬上可以訂 | `TestMoreTables` |
| 顧客的個資保留太久 | 到期自動清除 | `TestAnonymize` |
| 備註或取消原因寫到顧客的名字、過敏 | 滿 12 個月清空，包含操作紀錄與沒有印出來的單子；訂單、帳單與營業額不變 | `TestNotesExpire`、`TestNotesTooRecent`（`takeout`） |

## 入座與桌位

測試在 `visit`，另外標示的除外。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 外場很忙，要知道先去哪一桌 | 座位圖用顏色與文字分出未點餐、等餐、已上齊、已結帳，並顯示坐了幾分鐘；進到那一桌，下一步的按鈕最顯眼 | `src/lib/floor.test.ts`、E2E `floor-states` |
| 兩位店員同時把客人帶到同一張桌子 | 只有一組坐下 | `TestSeatingTogether` |
| 併桌時其中一張剛被坐走 | 整組都不成立，不會只佔一半 | `TestSeatingTogether` |
| 同一筆訂位按兩次入座 | 只成立一組來客 | `TestSeatingTogether` |
| 加椅子，人數比座位多 | 可以 | `TestPartySize` |
| 有訂位的客人提早到，或人數不同 | 可以直接入座，用實際人數 | `TestReservationArrives` |
| 訂位時間到了，上一組還沒走 | 換一張桌子坐，上一組不受影響 | `TestReservationArrives` |
| 現場客想坐即將有訂位的桌子 | 只能坐到下一筆訂位開始；保留中的桌子不能坐 | `TestSeatingAroundReservations` |
| 空桌接下來的訂位在明天以後 | 座位圖與選桌不寫，只寫門市當地今天的訂位與正在進行中的 | `TestFloorShowsTodaysReservations` |
| 快到午夜，午夜後馬上有訂位（營業時間分成兩天設定的門市） | 一組客人的用餐時間內就要開始的也會寫；現場客只能坐到那時候 | `TestFloorShowsTodaysReservations` |
| 點完餐後想換桌、加一張或還一張桌子 | 可以；訂單、帳單與點餐 QR code 跟著客人，預計離開的時間不變 | `TestMoveTables`、`TestMoveKeepsExpectedEnd`、E2E `moving-tables` |
| 想換的桌子有人坐，或正保留給訂位 | 不能換，留在原本的桌子 | `TestMoveRejected` |
| 兩組客人同時換到同一張桌子 | 只有一組成功 | `TestMovingTogether` |
| 客人坐很久，或忘記按離席 | 這段期間不接受那張桌子的訂位，更晚的時段不受影響 | `TestOverdueTableIsNotBookable`（`reservation`） |
| 兩個人同時改座位圖 | 後儲存的人要重新整理，不會蓋掉前一位 | `TestFloorPlan`（`reservation`） |

## 候位

客滿時，店員登記在等的客人，或由客人掃門口的 QR code 自己登記，有空桌時叫號帶位。測試在 `waitlist`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 客滿時有人來 | 登記稱呼與人數（電話選填），給一個號碼；所有門市裝置都看得到等了多久 | `TestWaitlist`、E2E `waitlist` |
| 空出來的桌子坐不下第一組 | 不強制照順序，可以先帶後面的客人 | `TestSeatFromWaitlist`、E2E `waitlist` |
| 叫了一次沒有回應 | 可以再叫一次，重新計算過了幾分鐘；不會自動過號 | `TestWaitlist` |
| 帶位時桌子剛被別人坐走 | 換一張桌子再帶一次，這一組仍然在候位 | `TestSeatFromWaitlist` |
| 客人不等了，或叫了沒來 | 店員移除；要再等就重新登記 | `TestWaitlist`、E2E `waitlist` |
| 沒有收到回應再送一次 | 同一組，不會變兩組；改過內容會提示先前已經登記 | `TestWaitlist`、`TestWaitlistTogether` |
| 兩台平板同時登記 | 號碼不重複 | `TestWaitlistTogether` |
| 兩台平板同時帶同一組入座，或一台移除、一台入座 | 只有一邊成功 | `TestWaitlistTogether` |
| 打烊時忘了移除 | 超過 12 小時就不列；中間沒有人候位的話，號碼從 1 開始 | `TestWaitlistExpires` |
| 客人的稱呼與電話 | 入座或移除時馬上清除；忘記處理的由每天的清除工作處理 | `TestSeatFromWaitlist`、`TestAnonymize`（`reservation`） |
| 品牌被停用 | 店員只能看，不能登記；顧客頁暫停 | `TestWaitlist`、`TestGuestCannotJoin` |
| 客滿時店員忙不過來 | 店員開放客人自己候位，門口的 QR code 掃了就能登記；預設關閉，開關寫進操作紀錄 | `TestGuestJoins`、E2E `waitlist` |
| 客人想知道還要等多久 | 手機看得到自己的號碼與前面幾組，叫號時變成「輪到你了」，自動更新 | `TestGuestProgress`、E2E `waitlist` |
| 客人不想等了 | 自己取消，店員的清單馬上更新；重複取消也成功，已經入座就不能取消 | `TestGuestCancels`、`TestGuestTogether`、E2E `waitlist` |
| 同一支電話登記兩次，例如一家人各自掃碼 | 只收一組，電話寫法不同也認得出來 | `TestGuestJoins`、`TestGuestTogether`、E2E `waitlist` |
| 店員停止開放 | 不再收新的，已經在等的不受影響 | `TestGuestJoins` |
| 店裡斷網 | 不收新的登記：店員看不到，客人會白等 | `TestGuestCannotJoin` |
| 店門口的人共用店裡的 Wi-Fi | 每個 IP 每小時 60 次，不和線上訂位的 10 次共用 | `TestGuestCannotJoin` |

## 點餐

測試在 `order`，另外標示的除外。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 同桌的人各自用手機同時點餐 | 每一張都成立，號碼不重複 | `TestOrderingTogether`、E2E `order-to-checkout` |
| 網路不穩，重複送出 | 只成立一張 | `TestGuestOrders`、`TestOrderingTogether` |
| 同桌的人點餐、上菜、換桌、結帳，或店家改價、售完 | 開著的手機 15 秒內自動更新；別桌與別家門市的變動不會讓它重新讀取 | `TestGuestPageVersion`（`visit`）、E2E `order-to-checkout`、`service-to-closing` |
| 顧客看菜單時手機斷線 | 菜單與購物車都還在，恢復後繼續自動更新 | E2E `offline`、`src/lib/changed.test.ts` |
| 店裡對外斷網，客人用行動網路送單 | 斷網超過 60 秒就不收單，請客人直接找店員；購物車還在，恢復後可以再送。平板休眠不算斷網。斷網後的前 60 秒仍然會收單，恢復時廚房會自動更新 | `TestGuestOrderWhileOffline`、`src/lib/presence.test.ts`、E2E `offline` |
| 送單時 Wi-Fi 斷線 | 購物車還在，恢復後可以再送 | E2E `service-to-closing`、`src/lib/reply.test.ts` |
| 點餐到一半餐點售完 | 整張訂單都不成立，請顧客修改 | `TestOrderRejected`、E2E `service-to-closing` |
| 點餐到一半價格或選項改了 | 不會用舊價格成立，要重新確認金額 | `TestGuestOrders`、`TestPrice` |
| 餐點在購物車裡時店家改價 | 購物車自動更新金額，並標出原本的價格；店員代點的畫面也一樣 | `src/lib/cart.test.ts`、`TestEveryOperationIsAnnounced`、E2E `service-to-closing` |
| 點完之後菜單改名、改價或刪除 | 訂單保留下單當時的內容 | `TestOrderKeepsWhatWasOrdered` |
| 必選沒選、選太多 | 不能送出 | `TestPrice`、`src/lib/cart.test.ts` |
| 惡作劇點一百份 | 份數、備註與行數都有上限 | `TestOrderRejected` |
| 客人把 QR code 帶走，之後再點 | 離席後失效，也點不到下一組的桌上 | `TestOrderRejected`、`TestGuestLink`（`visit`） |
| 有人拍下 QR code，在別的地方一直送單 | 每組來客 10 分鐘內最多自己送 30 張，超過的廚房不會收到；店員仍然可以代點 | `TestGuestOrdersTooFast` |
| 有人用程式大量呼叫不用登入的 API | 每個 IP 每分鐘最多 600 次；店員的操作不受影響，顧客的畫面維持原狀 | `TestPublicRequestLimit`（`httpserver`）、`version/route.test.ts` |
| 一天超過 999 張訂單 | 號碼從 1 重新開始，先點的仍然在前面 | `TestOrderNumbers` |
| 店員在櫃檯機或橫拿的平板上點很多道菜 | 點單固定在右側，不會蓋住菜單；標題寫明是哪一桌 | E2E `ordering-layout` |
| 用手機或手持機點很多道菜 | 購物車收成底部的一條，點開才看內容；有改價或售完時自動展開 | E2E `ordering-layout`、`service-to-closing` |
| 菜單很長，店員要快點找到 | 可以用簡稱搜尋，例如「宮雞」；沒有選項的按一下就加入 | `src/lib/menu-search.test.ts`、E2E `ordering-layout` |
| 加入之後才說不要蔥，或要換辣度 | 點購物車裡的那一行修改，不用刪掉重點 | `src/lib/cart.test.ts`、E2E `ordering-layout` |
| 重新整理或關掉頁面 | 購物車還在 | `src/lib/cart.test.ts` |

## 暫停點餐

廚房忙不過來時，店員在「待出餐」或「供應狀態」暫停 15、30 或 60 分鐘。測試在 `order`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 顧客送單 | 說明幾點之後才能送，購物車留著；點餐頁上方也會先說明 | `TestPauseOrdering`、E2E `pause-ordering` |
| 忘記恢復 | 時間到自動恢復，不用有人按 | `TestPauseOrdering` |
| 提早忙完，或要改時間 | 按「現在恢復」；要改時間就恢復後再選一次 | `TestPauseOrdering`、E2E `pause-ordering` |
| 店員代點、外帶 | 不受影響 | `TestPauseOrdering`、E2E `pause-ordering` |
| 暫停前送出、沒收到回應又重送 | 回傳原本的訂單，不會說不能點 | `TestPauseOrdering` |
| 別人在另一台裝置按了暫停 | 每一台的每一頁都顯示「顧客點餐暫停到幾點」，不用重新整理 | `TestEveryOperationIsAnnounced`、E2E `pause-ordering` |
| 別家門市 | 不受影響 | `TestPauseOrderingRefused` |

## 呼叫店員

客人在自己的點餐頁按「需要服務」或「要結帳」，只是通知，不改變訂單與帳單。測試在 `visit`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 客人要結帳，店員在別的畫面 | 導覽列的「現場」出現數字，「現場」列出桌號、要什麼、等了多久，不用重新整理 | `TestCallStaff`、`TestEveryOperationIsAnnounced`、E2E `call-staff` |
| 同桌好幾個人都按 | 只有一筆，從第一次按的時間開始算；每支手機都顯示「已經通知店員」 | `TestCallStaff`、`TestCallTogether` |
| 店員處理完 | 按「已處理」就消失，客人可以再按一次；兩位店員同時按也沒關係 | `TestCallStaff`、E2E `call-staff` |
| 忘了按「已處理」 | 結帳或離席時自動結束，下一組客人看不到 | `TestCallStaff`、`TestCallEndsAtCheckout` |
| 結完帳還坐著 | 可以按「需要服務」，不能再按「要結帳」 | `TestCallEndsAtCheckout` |
| 店裡的網路斷了 | 請客人直接找店員，不會讓他以為已經通知到了 | `TestCallStaffRefused` |
| 店家不希望客人用手機叫人 | 店長在「設定」關閉；已經在等的仍然留在「現場」 | `TestCallStaffRefused`、E2E `call-staff` |
| 離席後用舊的網址，或別家門市想處理 | 拒絕 | `TestCallStaff`、`TestCallStaffRefused` |

## 出餐與外帶

測試在 `order`，另外標示的除外。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 一道餐點分批上 | 記錄上了幾份，全部上完才離開清單 | `TestOrderProgress` |
| 按錯上菜 | 可以退回 | `TestServing` |
| 兩位店員同時按上菜或取消 | 只算一次 | `TestServing` |
| 廚房上菜的同時，外場取消 | 只有一邊成功 | `TestServing` |
| 已經上的餐點要取消 | 不能；要先退回 | `TestOrderProgress`、`TestServing` |
| 餐點還沒上完客人就走了 | 離席前提醒；離席後不再出餐 | `TestKitchenStopsWhenGuestsLeave`、E2E `service-to-closing` |
| 廚房很忙，沒有一直盯著畫面 | 新訂單自動出現並發出提示音（每台裝置自己開關）；畫面不會自動休眠 | `src/lib/kitchen.test.ts`、E2E `kitchen` |
| 隔著爐台看平板，或戴著手套按 | 菜名至少 24px，按鈕至少 48px；10、20 分鐘時整條標題變色。牆上的大螢幕再放大 20% | E2E `kitchen` |
| 訂單多到一個畫面放不下 | 由上往下、再往右排，先點的在最前面；寫出前後各還有幾張沒看到，按了就過去 | E2E `kitchen` |
| 外場也要看哪一桌等最久 | 待出餐和廚房用同樣的時間與顏色，上完的不再催；每分鐘更新一次 | E2E `terminal-layout` |
| 有訂單等太久 | 每張顯示等了幾分鐘，10 分鐘變黃、20 分鐘變紅；以伺服器的時間計算，平板時間不準也不影響 | `src/lib/kitchen.test.ts`、E2E `kitchen` |
| 廚房按錯上菜，訂單已經離開畫面 | 按「復原」（在工具列，不會蓋住訂單）回到原本的份數；這段時間有別人改過就不會蓋掉 | `src/lib/kitchen.test.ts`、E2E `kitchen` |
| 做到一半被外場取消 | 廚房的訂單上標出「取消 1」，不會繼續做 | `src/lib/kitchen.test.ts` |
| 店裡的網路斷掉一陣子 | 門市的畫面提示連線中斷，並說明停在幾點的內容；恢復後自動更新 | `src/lib/live.test.ts`、E2E `offline` |
| Wi-Fi 還在但對外斷線，或平板休眠後醒來 | 一段時間沒收到伺服器的訊號就自己重新連線，不會默默停住 | `TestHeartbeat`、`src/lib/live.test.ts` |
| 廚房的平板斷線，或剛打開畫面就有新訂單 | 連上後自己更新，不會漏單 | E2E `service-to-closing` |
| 廚房的平板斷線、沒電、休眠，或停在輸入 PIN 的畫面，客人還在點餐 | 超過 60 秒，而且還有餐點要做時，每一台門市裝置的每一頁都提醒是哪一台（給客人看的叫號看板除外）；那一台重新打開「廚房」就自己消失。還沒到時間或已經取消的線上外帶不算 | `TestKitchenScreenMissing`、`TestKitchenScreenMissingForTakeout`（`takeout`）、E2E `kitchen-screen` |
| 打烊後關掉廚房的平板，或只有一台平板，在廚房與現場之間切換 | 不提醒 | `TestKitchenScreenMissing`、`src/lib/presence.test.ts` |
| 廚房的平板壞了，改用別台 | 店員按「不用再提醒」；那一台之後又打開「廚房」才重新開始算 | `TestDismissKitchenScreen`、E2E `kitchen-screen` |
| 上菜或結帳的請求卡住，一直沒有回應 | 30 秒後放棄並說明沒有收到回應，這段期間的新訂單接著出現；不會一直停在舊的內容 | `src/lib/action-timeout.test.ts`、E2E `offline` |
| 系統重新啟動的那幾秒按了上菜或結帳 | 原本的畫面與填到一半的內容都還在，說明錯誤，可以再按一次；上菜與結帳都只會算一次 | `src/lib/api/attempt.test.ts`、`TestServing`、`TestCheckoutTogether`（`bill`） |
| 系統出錯，門市裝置變成錯誤頁 | 每 5 秒自己再試，恢復後回到原本的畫面，不用有人按；斷網時先不試，避免變成瀏覽器的錯誤頁 | `src/lib/recover.test.ts` |
| 送出訂單、結帳或離席後按上一頁 | 重新讀取那一頁，看到最新的內容 | E2E `back-button` |
| 外帶先付款、後取餐，或相反 | 付清而且給完餐才離開清單 | `TestTakeout`、`TestCheckoutTakeout`（`bill`） |
| 外帶的客人沒來拿 | 全部取消後離開清單，不用付錢 | `TestTakeout` |
| 外帶過了好幾天還沒結帳 | 一直留在清單並標出日期，可以收錢或取消 | `TestUnpaidTakeoutStays`、`src/lib/date.test.ts` |

### 外帶叫號

店長在門市設定打開後，門市裝置的「待出餐」可以打開叫號看板，放在店裡給客人看。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 沒有使用叫號的店 | 和之前一樣：店員點的外帶付清而且做完就離開待出餐 | `TestPickupBoard` |
| 先付款的外帶做好了 | 從「準備中」移到「可以取餐」並發出提示音；留在待出餐，按「已取餐」才離開 | `TestPickupBoard`、`src/lib/pickup-board.test.ts`、E2E `pickup-board` |
| 先取餐、後付款 | 號碼消失，訂單留在待出餐直到付清 | `TestPickupBoard` |
| 客人看得到這個畫面 | 只有單號，沒有稱呼、電話與餐點，頁面的資料裡也沒有 | `src/lib/pickup-board.test.ts`、E2E `pickup-board` |
| 有人走過去碰看板 | 沒有店員的選單；按「離開」要重新輸入 PIN | E2E `pickup-board` |
| 內用的訂單 | 不叫號 | `src/lib/pickup-board.test.ts`、E2E `pickup-board` |
| 好幾張同時好了 | 剛好的在最前面、字最大，其他的順序不變 | `src/lib/pickup-board.test.ts`、E2E `pickup-board` |
| 按錯退回一份，之後又做好 | 回到「準備中」，做好時再叫一次 | `src/lib/pickup-board.test.ts`、E2E `pickup-board` |
| 取消一份 | 剩下的做好仍然叫號；整張取消就消失 | `TestPickupBoard`、E2E `pickup-board` |
| 線上外帶晚一點才要拿 | 到了該開始做的時間才出現；提早做好就馬上叫號 | `src/lib/pickup-board.test.ts` |
| 忘了按「已取餐」 | 過了 12 小時不再叫號，待出餐仍然找得到 | `src/lib/pickup-board.test.ts` |
| 營業中打開或關閉 | 只影響之後成立的訂單 | `TestPickupBoard` |
| 兩位店員同時按「已取餐」 | 都成功，只算一次 | `TestPickupBoard` |
| 看板斷線 | 和其他門市裝置相同，顯示畫面停在幾點；恢復後自動更新 | E2E `pickup-board` |

## 結帳與離席

測試在 `bill`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 結完帳才要拿零錢 | 找零留在畫面上，換頁也還在，按「知道了」才消失 | E2E `order-to-checkout` |
| 客人拿大鈔 | 直接按可能收到的金額，不用打字 | `src/lib/cash.test.ts`、E2E `order-to-checkout` |
| 兩個櫃台同時結同一桌 | 只收一次錢 | `TestCheckoutTogether` |
| 收錢的同時客人又加點 | 只有一邊成功，不會漏收 | `TestCheckoutTogether` |
| 客人付完錢繼續坐 | 可以；離席是另一個動作 | `TestCheckoutVisit` |
| 只看菜單就走，或全部是招待 | 不用結帳 | `TestNothingOwed` |
| 沒付錢就跑了 | 店長核准「未付款離開」，留下紀錄 | `TestLeaveUnpaid` |
| 已經付清卻按到未付款離開 | 不會留下未付款的紀錄 | `TestNothingOwed` |
| 算錯或按錯付款方式 | 店長核准作廢，再重新結帳 | `TestCheckoutVisit`、`TestCheckoutByCard` |
| 打烊對帳時才發現記錯，客人已經走了 | 一樣可以作廢並重新結帳 | `TestVoidAfterLeaving`、E2E `service-to-closing` |
| 半夜 12 點前後結帳 | 用門市當地的日期分日 | `TestDailyBills` |
| 隔天才作廢 | 只影響原本那一天 | `TestDailyBills` |
| 隔天才作廢並重新結帳 | 算在原本那一天，並標出真正結帳的日期與時間 | `TestCheckoutAgainOnAnotherDay` |
| 斷網時先用紙本記帳、收了錢，恢復後才補登 | 結帳時勾選「補登」並填實際收款的時間，算在那一天；帳單上看得到實際收款與補登的時間，操作紀錄留下誰、金額與時間。內用與外帶都可以，不用店長核准 | `TestBackdatedCheckout`、`TestBackdatedTakeout`、E2E `backdate` |
| 補登時忘了填時間 | 作廢後重新結帳並填上；之後再作廢重結也維持補登的那一天 | `TestBackdatedAfterVoid` |
| 補登填了未來、超過七天前或不存在的時間 | 拒絕，不會結帳 | `TestBackdatedRefused`、E2E `backdate` |
| 收銀的店員離職 | 帳單仍然看得到是誰收的 | `TestDailyBills` |
| 店員想自己核准作廢，或找別家店長 | 只有這家門市的店長以上可以 | `TestApproval` |

## 離線收銀

店裡對外的網路斷掉時，用店長指定的那一台裝置看帳。為什麼這樣做見 [ADR-0009](adr/0009-offline-register-event-log.md)。測試在 `offline`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 斷網時重新整理，或打開任何一個門市頁面 | 變成離線收銀的畫面，看得到每一桌點了什麼、要付多少，以及資料是幾點的。我們的網站故障時也一樣 | E2E `offline-register` |
| 店裡剛有新的訂單就斷網 | 店裡有變動時幾秒內就存起來，沒有變動時每 30 秒存一次 | E2E `offline-register` |
| 剛指定、還沒準備好就斷網 | 說明沒有準備好的資料，請改用紙本 | E2E `offline-register` |
| 平常想確認準備好了沒有 | 在那一台打開 `/pos/offline`，寫出準備好了沒有、資料是幾點的 | E2E `offline-register` |
| 改用另一台，或兩個人同時指定不同的裝置 | 一家門市永遠只有一台，後面的取代前面的；舊的那一台把資料刪掉 | `TestChooseOfflineRegister`、E2E `offline-register` |
| 那一台壞了、遺失而撤銷 | 回到沒有指定，可以再指定別台 | `TestChooseOfflineRegister` |
| 店員想自己指定 | 不能，要店長在後台指定 | `TestChooseOfflineRegister` |
| 套用了折扣、改過服務費、拆帳或已經付清 | 和平常的金額相同，並標示拆帳中或已結帳 | `TestOfflineData`、`src/lib/offline/charge.test.ts` |
| 平板上存了客人的資料 | 只有外帶的取餐稱呼；訂位與線上外帶的姓名、電話都不存 | `TestOfflineData` |
| 網站更新過 | 畫面整份換成新的；換到一半斷線時，留下的仍然是完整的舊版 | `src/lib/offline/shell.test.ts` |

斷網時在那一台點餐與收現金。每做一件事就先存進平板，存進去才算成立：

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 斷線的提示出現 | 離線收銀機的提示後面有「開始離線收銀」。連得上時不能用，避免拿舊的資料收錢 | E2E `offline-register` |
| 開始操作 | 選自己的名字，不輸入 PIN | E2E `offline-sales` |
| 現場客入座、點餐 | 送出後顯示一張給廚房看的單子，因為廚房的平板與出單機看不到 | E2E `offline-sales` |
| 斷網前點過，離線又加點 | 金額是兩次的合計，含原本的折扣與服務費 | `src/lib/offline/board.test.ts`、E2E `offline-sales` |
| 點錯了 | 收錢之前可以取消離線時點的；斷網前點的與收錢之後都不行 | `src/lib/offline/board.test.ts`、E2E `offline-sales` |
| 客人給的錢不夠 | 不能按確認。夠的話顯示要找多少 | E2E `offline-sales` |
| 這一桌正在拆帳 | 不能加點或結帳，請用紙本記下 | `src/lib/offline/board.test.ts` |
| 平板存不進去，例如空間滿了 | 說明沒有成立，不會當成已經收錢 | E2E `offline-sales` |
| 重新整理、關掉分頁或平板重新開機 | 做過的都還在 | E2E `offline-sales` |
| 同一台開了兩個分頁 | 兩邊看到相同的內容。同時替同一桌收錢時只有一邊成功，也只上傳一次 | `src/lib/offline/board.test.ts`、E2E `offline-sales` |
| 恢復連線 | 依序自動上傳，店員不用做任何事；提醒可以回到平常的畫面 | E2E `offline-sales` |
| 上傳到一半又斷線，或沒收到回應 | 恢復後從沒有傳完的繼續，不會重複 | `src/lib/offline/sync.test.ts`、E2E `offline-sales` |
| 上傳完、還沒拿到新資料又斷線 | 離線點的餐仍然在畫面上 | `src/lib/offline/sync.test.ts`、`src/lib/offline/board.test.ts` |
| 有一筆系統不收 | 不擋住後面的。那一台的門市頁面上方會提醒，並寫出內容讓人補登 | `src/lib/offline/sync.test.ts` |
| 還沒傳完，裝置就被撤銷或品牌停用 | 紀錄留在平板上，說明原因並列出內容 | `src/lib/offline/sync.test.ts`、E2E `offline-sales` |

平常就能練習，斷網時才不會第一次用。在離線收銀機打開 `/pos/offline`，按「練習」：

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 練習入座、點餐、收現金 | 畫面與操作和真的相同，全程標示「練習中」。不上傳，桌位、帳單與營業額都沒有變 | E2E `offline-practice` |
| 練習到一半重新整理 | 仍然在練習，不會變成真的 | E2E `offline-practice` |
| 還有沒上傳的真的紀錄 | 練習存在另外一份，兩邊不會混在一起 | E2E `offline-practice` |
| 練習到一半真的斷網 | 不能繼續練習，要先按「結束練習，開始離線收銀」，避免真的錢被當成練習清掉 | E2E `offline-practice` |
| 太久沒有練習 | 後台的「團隊」寫出上次練習的時間，沒有練習過或超過 30 天就提醒。收過一次現金才算練習過；換了離線收銀機要重新練習 | `TestOfflinePractice`、`src/lib/offline/practice.test.ts` |

恢復連線之後，離線時做的事會一筆一筆補傳。**已經收的錢一定收下**，對不上的標成待確認：

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 入座、點餐、收現金、離席依序補傳 | 和平常一樣有來客、訂單與帳單，時間是當時實際的時間 | `TestUploadOfflineRecords` |
| 同一筆重送，或兩個分頁同時上傳 | 只成立一次 | `TestUploadOfflineRecords` |
| 斷網時改過價格、餐點售完或刪除 | 照離線時的內容與價格成立 | `TestUploadOfflineRecords` |
| 廚房已經用紙本做完 | 補傳的餐點算已上菜，不印廚房單，外帶不叫號 | `TestUploadOfflineRecords` |
| 取消離線時點的 | 和平常一樣留下操作紀錄，名字後面寫「離線」，因為沒有驗證過 PIN | `TestUploadOfflineRecords` |
| 斷網時客人同時用手機付了 LINE Pay | 待確認「已經付過」。現金不成立第二張帳單，營業額不會算兩次 | `TestUploadMismatches` |
| 收的錢和應付金額不同，例如客人自己又點了 | 照收到的金額成立帳單，待確認並記下應付多少 | `TestUploadMismatches` |
| 桌子已經有別組客人、訂位，或被移除 | 來客照樣成立，只是沒有桌子，待確認 | `TestUploadMismatches` |
| 點餐時，那一組在系統上已經離席 | 訂單照樣成立，待確認 | `TestUploadMismatches` |
| 離席時系統上還有沒付的 | 不離席，待確認，由店員照平常的方式處理 | `TestUploadMismatches` |
| 拆帳到一半斷網 | 還沒有人付就取消拆帳、整桌結帳；有人付過就是「已經付過」 | `TestUploadMismatches` |
| LINE Pay 正在扣款 | 結果還不知道，稍後再傳 | `TestUploadRefused` |
| 有對不上的紀錄 | 每一台門市裝置的每一頁上方都提醒。清單寫出哪一桌、誰、什麼時候、收了多少、該怎麼處理；那一組還在時可以直接過去換桌或結帳 | `TestReviewOfflineRecords`、E2E `offline-review` |
| 處理完要從清單移除 | 要主管授權，店員不行。兩個人同時按只記錄一次；紀錄保留，操作紀錄寫出誰處理、誰核准 | `TestReviewOfflineRecords`、E2E `offline-review` |
| 對帳時想知道哪幾張是離線收的 | 「帳單」與匯出的 CSV 都有標示 | `TestReviewOfflineRecords`、E2E `offline-review` |
| 離線收銀機還沒連回來就要清點現金 | 提醒先讓它連上再清點，不擋住。平常關掉螢幕的不會提醒 | `TestMissingRegister` |
| 重複收的現金還在錢櫃裡就要清點 | 寫出金額，說明不會算在應有的金額裡 | E2E `offline-review` |
| 超過七天才恢復 | 仍然收下，算在收錢的那一天；現金算在下一次清點 | `TestUploadTiming` |
| 平板的時鐘不準 | 用上傳當下的時間差修正。修正後仍然不合理時當作現在 | `TestUploadTiming`、`TestHappenedAt` |
| 已經改用別台、裝置撤銷、品牌停用 | 改用別台仍然可以上傳；撤銷或停用時拒絕，紀錄留在平板上 | `TestUploadRefused` |

## 拆帳

內用的客人要分開付時，店員在這一桌按「拆帳」。測試在 `bill` 的 `split_test.go`，金額怎麼分在 `order`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 大家平均分 | 分成 2 到 20 份，送出前就看得到每份多少錢；除不盡的元數放在第一份 | `TestSplitEvenlyAndPay`、E2E `split-bill` |
| 各付各的 | 決定每一份有哪些餐點，同一道點了幾份也可以分給不同人；沒分完不能送出 | `TestSplitByItemsWithDiscountAndServiceCharge`、`src/lib/split.test.ts`、E2E `split-bill` |
| 有折扣或服務費 | 依每一份的小計比例分攤，除不盡的從第一份起各補 1 元，加起來一定等於整桌的金額 | `TestSplitByItemsWithDiscountAndServiceCharge`、E2E `split-bill` |
| 有人付現、有人刷卡 | 每一份是一張帳單，各有自己的付款方式與明細；清點現金只算付現的那幾份 | `TestSplitEvenlyAndPay`、`TestShareReceipts` |
| 只有一部分的人付了 | 座位圖顯示「部分已付」，還不能離席 | `TestSplitEvenlyAndPay`、`src/lib/floor.test.ts`、E2E `split-bill` |
| 有人付了之後才想加點、取消餐點、改折扣或重拆 | 拒絕；先作廢付過的帳單才能改 | `TestSplitEvenlyAndPay` |
| 還沒有人付，又加點或改了折扣 | 拆帳自動取消，再拆一次，不會漏收新加的餐點 | `TestSplitDroppedByChanges`、E2E `split-bill` |
| 收錢的同時又加點 | 只有一邊成功 | `TestSharePaidWhileOrdering` |
| 兩個櫃台同時收同一份，或各收一份 | 同一份只收一次；不同的兩份都成功 | `TestSplitAtTheSameTime` |
| 一份收錯付款方式 | 只作廢那一份並重新收，客人離席後也可以 | `TestSplitEvenlyAndPay`、E2E `split-bill` |
| 每一份都作廢，改成一個人付 | 可以取消拆帳，整桌一起結 | `TestVoidEveryShareThenPayTogether` |
| 付了一部分就有人跑掉 | 店長核准「未付款離開」，只記下沒付的金額 | `TestLeaveAfterPartlyPaid` |
| 顧客想用手機付 | 拆帳後不能用 LINE Pay 付整桌，畫面請客人直接向店員付款；LINE Pay 正在確認時也不能拆 | `TestSplitAndLinePay`、E2E `split-bill` |
| 拆帳後的營業額與熱銷餐點 | 營業額不變，筆數是帳單張數；餐點只算一次 | `TestSplitEvenlyAndPay`、E2E `split-bill` |

## 服務費

每家門市在「設定」填百分比，只收內用。測試在 `bill`，計算在 `order`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 內用加收一成 | 店員、顧客、座位圖與帳單都是同一個金額，並列出小計與服務費 | `TestCharge`、`TestServiceCharge`、E2E `charges` |
| 顧客結帳才發現要加收 | 點餐頁一開始就說明 | E2E `charges` |
| 用餐中店長改了費率 | 已經入座的客人不變，之後入座的才用新的；作廢後重新結帳也沿用原本的 | `TestServiceChargeSetWhileDining` |
| LINE Pay 扣款到一半時改費率 | 帳單仍然是扣款當時的金額 | `TestServiceChargeByLinePay` |
| 外帶，或沒有點餐就離開 | 不收服務費 | `TestServiceChargeNotOwed` |

## 折扣

店長在「設定」建立（打掉百分之幾，或折多少元），店員結帳前選一個。測試在 `bill`，計算在 `order`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 套用、更換或取消 | 內用與外帶都可以；店員、顧客與座位圖都是折扣後的金額，服務費也用折扣後的金額計算 | `TestDiscount`、`TestDiscountOnTakeout`、E2E `charges` |
| 套用之後又加點 | 用新的小計重新計算 | `TestDiscount` |
| 折抵超過小計 | 折到 0 元為止。仍然要結帳，留下 $0 的帳單；不能用 LINE Pay | `TestCharge`、`TestDiscountToZero`、E2E `charges` |
| 套用之後店長刪除折扣 | 已經套用的不變，之後不能再選 | `TestDiscount` |
| 顧客看到的是折扣前的金額就付款 | 不扣款，請他重新確認金額 | `TestDiscountDuringLinePay` |
| LINE Pay 正在扣款，或已經結帳 | 不能改折扣 | `TestDiscountDuringLinePay`、`TestDiscount` |
| 店員想自己加折扣 | 不行，只有店長以上可以新增與刪除 | `TestDiscountSettings` |
| 事後想查誰打了折 | 帳單寫出折扣名稱與金額，操作紀錄有套用與取消的人 | `TestDiscount`、`TestDiscountSettings` |

## 自訂付款方式

店長在「設定」新增現金、信用卡與 LINE Pay 以外的付款方式，例如街口支付、轉帳、禮券。只留下紀錄，不會扣款。測試在 `bill`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 客人用街口支付 | 店員確認收到錢後選它結帳，內用與外帶都可以；帳單、當天的小計與營業額都顯示「街口支付」 | `TestCustomPaymentMethod`、E2E `payment-methods` |
| 一天有好幾種付款方式 | 各自分開列，加起來等於實收 | `TestCustomPaymentMethod`、`src/lib/bills.test.ts` |
| 清點現金 | 不算進應有的金額 | `TestCustomPaymentMethod` |
| 店長刪除後查看以前的帳單 | 名稱還在；結帳時不能再選 | `TestCustomPaymentMethod`、E2E `payment-methods` |
| 結帳畫面開著時，店長剛好刪除 | 拒絕並請店員重新選，不會結帳 | `TestCustomPaymentMethod` |
| 作廢用它付的帳單 | 提醒店員自己退款，系統不會退 | E2E `payment-methods` |
| 名稱重複，或超過 10 個 | 拒絕並說明原因；同時新增也只有一個成功 | `TestPaymentMethodSettings` |
| 店員想自己新增，或想用別家門市的 | 不行 | `TestPaymentMethodSettings` |

## 清點現金

店員打烊時在門市裝置數錢櫃，系統算出應有的金額：上次留下的錢＋之後收的現金−之後作廢退還的現金。測試在 `bill`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 清點 | 送出之後才顯示應有的金額與差額，並說明要取出多少、留多少零用金 | `TestCashCount`、E2E `cash-count` |
| 第一次清點 | 從當天 00:00（門市時間）開始算，原本的錢用零用金代替 | `TestCashCount` |
| 清點過的帳單才作廢，或改成刷卡 | 退還的現金算在下一次清點 | `TestCashCount` |
| 已經清點過，才補登之前收的現金 | 算在下一次清點。**先補登再清點**，當天的差額才會對 | `TestBackdatedCheckout` |
| 錢比零用金少 | 全部留在錢櫃，下一次從實際留下的金額開始算 | `TestCashCount` |
| 數錯了 | 重新清點取代最近一次，從同一個時間開始算；舊的留著，標示為已重新清點 | `TestCashCountAgain`、E2E `cash-count` |
| 兩個人同時清點，或沒收到回應又送一次 | 第二次不存，請他先看最近的紀錄 | `TestCashCountAgain` |
| 清點的同時有人結帳或作廢 | 每一筆現金剛好算在一次清點裡 | `TestCashCountWhileCheckingOut` |
| 有差額 | 不擋任何操作，可以事後寫備註；店長在後台看最近 30 次 | `TestCashCountRecords`、E2E `cash-count` |

## 營業額與熱銷餐點

店長與管理者在後台的「總覽」看。測試在 `bill`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 想知道最近賣了多少 | 今天、最近 7 天或 30 天的營業額、筆數、平均每筆與付款方式 | `TestSales`、E2E `service-to-closing` |
| 公休或沒有生意的日子 | 顯示 $0，不會從圖上消失 | `TestSales` |
| 作廢，或改天才重新結帳 | 和「帳單」頁一致：作廢的不算，重新結帳的算在原本那一天 | `TestSales`、`TestSalesAfterCheckoutAgain` |
| 今天還沒過完就和之前比較 | 前一段期間只算到同一個時間 | `TestSalesComparedWithSameTime`、`src/lib/sales.test.ts` |
| 餐點改過名字、加價或取消幾份 | 合併成一列；金額含加價，取消的不算 | `TestSalesItems` |
| 店員想看營業額統計 | 不行；店員不進後台 | `TestSalesRefused`、`TestExportRefused` |
| 要把帳單交給會計 | 下載 CSV，一列一張，最長 92 天；Excel 開啟中文不會變成亂碼 | `TestExportSales`、E2E `service-to-closing` |
| 下載的加總和畫面對帳 | 沒有作廢的總額等於營業額，補登與重新結帳的也算在同一天；作廢的列出並標示 | `TestExportMatchesSales` |
| 折扣名稱、桌號或店員名稱像公式或日期 | 開啟後顯示原本的文字，不會計算，`1-2` 桌也不會變成 1 月 2 日 | `TestExportColumns` |
| 客人的個資 | 不在下載的檔案裡，外帶只寫號碼 | `TestExportColumns` |

## LINE Pay

測試在 `bill`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 顧客用自己的手機付款 | 付清後店員畫面自動更新 | `TestGuestPaysByLinePay`、E2E `order-to-checkout` |
| 同桌兩個人同時付款，或重複按確認 | 只扣一次 | `TestLinePayAtTheTable`、`TestLinePayConfirmedOnce` |
| 授權之後訂單的金額變了 | 不扣款 | `TestLinePayAtTheTable`、`TestLinePayNotChargedWhenOutdated` |
| 扣款時連線中斷，不知道有沒有成功 | 向 LINE Pay 查詢，確定之前不能改收現金 | `TestLinePayUnknownResult` |
| 顧客在 LINE Pay 按取消 | 可以重新付款或改付現金 | `TestLinePayUnknownResult` |
| 作廢 LINE Pay 的帳單 | 自動全額退款，失敗會重試 | `TestTakeoutLinePayRefundIsRetried` |
| 門市填錯 LINE Pay 的密鑰 | 不能付款，重新填寫就好；密鑰加密保存，存好之後也不再顯示 | `TestLinePaySettings` |

## 線上外帶

測試在 `takeout`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 門市沒有設定 LINE Pay，就要開放 | 不行，顧客一律先付款。其他設定可以先存 | `TestTakeoutSetting` |
| 開放之後移除 LINE Pay | 顧客看不到線上外帶；重新設定就恢復 | `TestTakeoutSetting` |
| 有哪些取餐時間 | 依營業時間，每 15 分鐘一個，只有當天，以門市當地的時間為準 | `TestTimes` |
| 最早幾點可以取餐 | 現在與開店時間較晚的那一個，加上準備時間，往後進位到整格。最晚是打烊的時候 | `TestTimes`、`TestTakeoutTimes` |
| 公休日，或來不及在打烊前準備好 | 今天不接單 | `TestTimes`、`TestTakeoutTimes` |
| 日光節約時間切換的那天 | 仍然從當地的營業時間算起 | `TestTimesOnDaylightSavingDay` |
| 顧客送出之後還沒付款 | 保留取餐時間 15 分鐘；店家完全看不到 | `TestOrderStandsOncePaid`、E2E `online-takeout` |
| 付款成功 | 訂單成立、取號、印廚房單，帳單是 LINE Pay | `TestOrderStandsOncePaid`、E2E `online-takeout` |
| 兩個人同時要同一個時間的最後一張 | 只有一個人成功，另一個人要換時間 | `TestPickupTimeFull` |
| 超過 15 分鐘才付款 | 名額還在就照常成立；被別人訂走或已經來不及，就不扣款 | `TestPayingAfterTheHold` |
| 付款期間售完、改價、刪除餐點、暫停接單、停止線上外帶、移除 LINE Pay 或店裡斷網 | 不扣款，說明原因，請顧客重新點 | `TestNotChargedWhenTheShopChanged` |
| 不知道有沒有扣款 | 取餐時間不釋放，也不能再付一次。查明後才成立或釋放 | `TestUnknownPaymentKeepsThePickupTime` |
| 扣款之後、成立之前，餐點改名、改價或刪除 | 照扣款時的內容成立 | `TestUnknownPaymentKeepsThePickupTime` |
| 在 LINE Pay 按取消或上一頁，再付一次 | 可以；兩筆都授權了也只扣一次 | `TestPaidOnce`、E2E `online-takeout` |
| 送出時斷線，再送一次 | 得到同一張。內容改了就拒絕，不會默默成立舊的 | `TestResentTakeout` |
| 在 LINE 裡付款，回來時換了瀏覽器 | 付款的連結也看得到訂單 | `TestOrderStandsOncePaid` |
| 有人一直點但不付款，想佔滿取餐時間 | 每個 IP 每小時最多 10 次 | `TestTakeoutLimitPerAddress` |
| 付款花了幾分鐘，選的時間已經來不及準備 | 還在保留期間就照常成立 | `TestPayingAfterTheHold` |
| 早上點、傍晚才要拿 | 待出餐馬上看得到；廚房到了「取餐時間減準備時間」才出現、印單並發出提示音 | `TestKitchenStartsInTime`、`kitchen.test.ts`、E2E `online-takeout` |
| 成立時已經該開始做了 | 馬上出現並印單 | `TestKitchenStartsInTime` |
| 店長改了準備時間 | 已經收的單不受影響 | `TestKitchenStartsInTime` |
| 伺服器在該印單的時候重新啟動 | 恢復後補印，不會重複；超過一天的不印 | `TestKitchenStartsInTime` |
| 廚房畫面的等候時間 | 從該開始做的時間算起，不是點餐的時間 | `kitchen.test.ts` |
| 全部上菜 | 顧客的訂單頁顯示可以取餐，訂單留在待出餐 | `TestPickUp`、E2E `online-takeout` |
| 按錯退回一道 | 顧客的訂單頁回到準備中 | `TestPickUp` |
| 還沒做完就按已取餐 | 拒絕 | `TestPickUp` |
| 兩位店員同時按已取餐 | 都成功，只算一次 | `TestPickUp` |
| 一直沒有人來拿 | 留在待出餐，並標出日期 | `TestPickUp` |
| 店家臨時做不出來 | 店員取消整張並全額退款，不用店長核准；顧客的訂單頁顯示原因與退款，取餐時間空出來 | `TestCancelTakeout`、E2E `online-takeout` |
| 取消時廚房已經拿到單子 | 印一張取消單；還沒印的就不會再印 | `TestCancelTakeout` |
| 已經上了一道才要取消 | 拒絕，要退款請店長作廢帳單 | `TestCancelTakeout` |
| 廚房正在上菜，同時有人取消 | 只有一邊成功 | `TestCancelTakeout` |
| 兩位店員同時取消 | 只退一次 | `TestCancelTakeout` |
| 退款時 LINE Pay 連不上 | 訂單仍然取消，背景重試到成功 | `TestCancelTakeout` |
| 想只取消其中一道，或取消之後改收現金 | 拒絕：錢已經付清，只能整張退 | `TestCancelTakeout` |
| 店長在帳單頁作廢線上外帶的帳單 | 和取消相同：退款、離開待出餐，取消單只列還沒上的 | `TestVoidOnlineTakeout` |

## 菜單與供應狀態

測試在 `menu`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 某家門市賣完 | 只有那家標示售完，其他門市不受影響 | `TestAvailabilityAndShopMenu`、`TestListAvailability` |
| 尖峰時要馬上停賣一道 | 每道菜旁邊直接有「供應中、售完、不供應」，按一下就儲存；沒有網路時變回原本的狀態並說明 | E2E `terminal-layout` |
| 某家門市不賣某道餐點 | 顧客看不到 | `TestAvailabilityAndShopMenu` |
| 很多餐點有同樣的選項（辣度、甜度） | 存成常用群組重複使用 | `TestOptionGroupPresets` |
| 刪除還有餐點的分類 | 不能刪除 | `TestMenuEditing` |
| 事後想查誰改了價格 | 操作紀錄寫出餐點、選項或套餐裡的加價由多少改成多少，以及新增、刪除與改名；沒有變的不記 | `TestMenuChangesAreLogged` |
| 換掉餐點照片 | 舊的照片自動刪除 | `TestUnusedImagesAreDeleted` |
| 改價、售完、改名或停用品牌之後，顧客打開公開菜單 | 馬上看到新的內容；公開菜單平常用快取 | E2E `public-menu`、`team-and-suspension` |
| 上傳手機拍的大照片 | 上傳前先縮小，顧客開菜單時不用下載原檔 | `src/lib/shrink-image.test.ts`、E2E `menu-image` |

## 套餐

測試在 `menu` 與 `order` 的 `set_test.go`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 設定「主餐＋飲料任選 2 杯」 | 分成幾組，每一組列出可以選的餐點、選幾個、加多少錢；兩杯可以選一樣的 | `TestSetMeals`、E2E `set-meals` |
| 套餐裡放了另一個套餐，或同一組列了兩次 | 不能儲存；已經在套餐裡的餐點也不能改成套餐 | `TestSetMeals` |
| 刪除還在套餐裡的餐點 | 不能刪除，說明是哪個套餐 | `TestSetMeals`、E2E `set-meals` |
| 某一組少選、多選，或牛排沒選熟度 | 不能送出 | `TestOrderSetMeal`、`src/lib/cart.test.ts`、E2E `set-meals` |
| 選了要加價的飲料，又加珍珠 | 套餐價加上加價與選項；不算餐點原本的價格 | `TestOrderSetMeal`、`src/lib/cart.test.ts`、E2E `set-meals` |
| 紅茶賣完 | 套餐裡不能選紅茶，選別的還可以點；整組都賣完時，整份套餐顯示售完 | `TestSetMeals`、E2E `set-meals` |
| 選好之後飲料剛售完 | 整張訂單都不成立，請顧客重選 | `TestOrderSetMeal`、`src/lib/cart.test.ts` |
| 送出後套餐改名、改價或改內容 | 訂單保留下單當時的內容 | `TestOrderSetMeal` |
| 牛排在熱食、紅茶在吧台 | 各自印到自己的出餐區，寫出是哪份套餐；備註每一張都有 | `TestSetMealInKitchen`、`src/lib/kitchen.test.ts` |
| 只上了其中一道 | 每一道分開記錄，全部上了才算上完一份 | `TestSetMealInKitchen`、E2E `set-meals` |
| 兩個出餐區同時上菜 | 兩邊都成功，套餐的進度正確 | `TestSetMealAtTheSameTime` |
| 客人要取消套餐裡的其中一道 | 不行，只能整份取消 | `TestSetMealInKitchen` |
| 已經上了一道才要取消整份 | 不行，要先退回；點兩份時，還沒開始上的那一份可以取消 | `TestSetMealInKitchen`、`src/lib/order-item.test.ts`、E2E `set-meals` |
| 取消的同時廚房上了其中一道 | 只有一邊成功 | `TestSetMealAtTheSameTime` |
| 拆帳、折扣與熱銷餐點 | 套餐算一項，金額都在套餐上，裡面的餐點不另外計算 | `TestSetMealSales`（`bill`）、E2E `set-meals` |

## 店員、裝置與權限

測試在 `device`，另外標示的除外。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 幾位店員輪流用同一台裝置 | 換人後前一位的操作權限失效 | `TestOperatorSession` |
| 同一位店員在兩台裝置上 | 互不影響 | `TestTwoDevices` |
| 忙的時候頻繁換人 | 點自己的名字、按 6 位 PIN 就進去；只列出在這台裝置上輸入過正確 PIN 的人，不會洩漏其他員工 | `src/lib/recent-operators.test.ts`、E2E `operator-switch` |
| 店員走開，忘了換人 | 10 分鐘沒有人碰就要重新輸入 PIN，平板休眠後醒來也一樣；廚房的畫面不鎖定 | `src/lib/idle.test.ts`、E2E `operator-switch` |
| 站著、隔一段距離看平板，或手忙腳亂時按 | 桌號、要做的菜名、份數與合計至少 20px，單品的價格 18px；座位圖的桌子小，狀態與時間是 14～16px，用顏色分辨。按鈕至少 44px。用滑鼠也一樣，因為櫃檯的觸控機有時會回報成滑鼠；後台維持一般大小 | E2E `terminal-layout` |
| 平板橫拿，上方還有缺紙之類的提醒 | 現場、入座、換桌與訂位的座位圖縮放到剩下的高度，不用往下捲；來客頁的合計與結帳固定在右側 | E2E `terminal-layout`、`floor-states` |
| 用手機當門市裝置 | 每一頁都不會左右超出畫面 | E2E `terminal-layout` |
| 有人猜 PIN | 錯 5 次鎖 15 分鐘；同時送出也繞不過 | `TestPINLockout`、`TestGuessingTogether` |
| 店員忘記 PIN | 店長重設，同時解除鎖定 | `TestPINLockout` |
| 店長或管理者離職 | 立刻失去權限；7 天後不屬於任何品牌的話，刪除登入帳號 | `TestRemoveLogin`（`member`） |
| 移除錯人 | 7 天內重新邀請就好，不必重新註冊 | `TestRemoveLogin`（`member`） |
| 同一個人還在別的品牌，或是平台管理者 | 不刪除登入帳號 | `TestRemoveLogin`（`member`）、`TestRemove`（`platform/cognito`） |
| 刪除登入帳號時 Cognito 連不上 | 隔天再試，不影響其他人 | `TestRemoveLogin`（`member`） |
| 登入帳號已經刪除，還開著的頁面去接受邀請或建立品牌 | 要求重新登入，邀請不會被用掉；同時發生時只有一邊成功 | `TestRemovedLoginCannotJoin`、`TestJoinWhileRemovingLogin`（`member`） |
| 店員離職、平板遺失 | 移除後立刻失效 | `TestOperatorSession` |
| 店長調到別家門市 | 立刻不能操作原本的門市 | `TestManagerTransferred` |
| 店員想改價格、座位圖或收款設定 | 不能 | `TestStaffWorksTheShift` |
| 邀請店長 | 連結只能用一次，也會過期 | `TestInvitationFlow`（`member`）、E2E `team-and-suspension` |
| 兩位管理者同時把對方降級 | 至少留下一位 | `TestManageMembers`（`member`） |
| 想看別家餐廳的資料 | 每張資料表都擋下 | `TestBrandIsolation`（`platform/database`） |
| 很多台裝置同時看同一家門市 | 任何操作都會通知其他裝置 | `TestEveryOperationIsAnnounced`（`live`） |

## 出單機

出單機自己來問有沒有工作、取走、印完回報。測試在 `printer`，圖片在 `ticket`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 新增出單機 | 網址含有憑證，只顯示一次；門市裝置與別的品牌不能新增 | `TestPrinters`、E2E `printers` |
| 移除出單機 | 網址立刻失效，還沒印的不再印 | `TestPrinters` |
| 印完但回報失敗 | 再給同一件，編號相同，看得出是同一張 | `TestPrinters` |
| 缺紙、上蓋開啟 | 工作留著，門市裝置顯示原因，恢復後印出 | `TestPrinters`、E2E `printers` |
| 出單機說這張圖片它印不出來 | 記錄錯誤並跳過，不擋住後面的 | `TestPrinters` |
| 超過 2 分鐘沒有連線 | 門市裝置顯示提醒，不擋任何操作；恢復後依序印出 | `TestPrinters` |
| 關機好幾天才打開 | 超過一天的單子不再印 | `TestPrinters` |
| 一台壞掉，指定另一台代印 | 還沒印的與之後的都由那一台印；取消後新的回到原本那一台，印過的不再印 | `TestSubstitutePrinter` |
| 兩個人同時把 A 交給 B、把 B 交給 A | 只有一個成功，才不會兩台的工作都沒有人印 | `TestSubstituteTogether` |
| 品名太長 | 換行，不會切掉 | `TestPNG` |

### 廚房單

送出訂單時，每個出餐區各印一張。測試在 `order`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 沒有設定出單機 | 不印，點餐照常 | `TestKitchenTickets` |
| 一張訂單有兩區的餐點 | 各印一張，只有自己的餐點；同一台印兩區時也是兩張 | `TestKitchenTickets`、E2E `kitchen-tickets` |
| 手機重送、同時重送同一張訂單 | 只印一張 | `TestKitchenTickets`、`TestKitchenTicketsTogether` |
| 同桌的人同時送出兩張訂單 | 兩張都印 | `TestKitchenTicketsTogether` |
| 訂單被拒絕，例如有餐點售完 | 不印 | `TestKitchenTickets` |
| 取消幾份 | 印「取消」單，只有取消的份數 | `TestKitchenTickets`、E2E `kitchen-tickets` |
| 兩個店員同時取消，或取消被拒絕 | 只有成功的那一次會印 | `TestKitchenTicketsTogether`、`TestKitchenTicketsEdgeCases` |
| 單子弄丟了 | 在「待出餐」補印，標示「補印」，只有沒取消的餐點；全部取消時說明沒有可以印的 | `TestKitchenTickets`、`TestKitchenTicketsEdgeCases` |
| 換桌、併桌 | 不重印；之後補印的是現在的桌號，併桌時全部列出 | `TestKitchenTicketsEdgeCases` |
| 下單之後，分類換到別的出餐區 | 取消單仍然印到下單時的那一區，那裡正在做 | `TestKitchenTickets` |
| 下單之後，出餐區被刪除 | 餐點算在不分區，不會消失 | `TestKitchenTickets`、`src/lib/kitchen.test.ts` |
| 出單機被移除或換成另一台 | 移除後不印；換成另一台時，已經送出的留在原本那一台 | `TestKitchenTickets`、`TestKitchenTicketsEdgeCases` |
| 兩個店長同時儲存設定 | 後來的整組取代前面的 | `TestKitchenTicketsTogether` |
| 用別家門市或別的品牌的出單機、店員改設定 | 拒絕 | `TestKitchenTickets`、`TestKitchenTicketsEdgeCases` |
| 廚房的平板只看一區 | 只有那一區的新訂單會響；切換時原本就有的不算新訂單；重新打開仍然記得 | E2E `kitchen-tickets` |

### 結帳明細與錢櫃

門市設定一台出單機印明細，錢櫃也接在那一台。測試在 `bill`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 收現金 | 錢櫃打開一次；刷卡、LINE Pay 與自訂付款方式不開 | `TestCashDrawer`、E2E `receipts` |
| 客人要明細 | 結帳時勾選，預設不印；之後可以在「帳單」補印，不開錢櫃 | `TestReceipt`、E2E `receipts` |
| 有折扣、服務費或取消的餐點 | 金額和帳單完全相同，取消的不列 | `TestReceipt` |
| 作廢現金帳單 | 打開錢櫃退錢；作廢後不能再補印，因為訂單可能改過 | `TestCashDrawer`、`TestReceipt` |
| 兩個人同時結同一桌 | 只有成功的那一次會印、會開 | `TestCashDrawer` |
| 補登，或折到 0 元 | 不開錢櫃，沒有錢要放進去 | `TestCashDrawer` |
| 出單機離線超過 1 分鐘才恢復 | 補印明細，不開錢櫃，避免沒有人在場時彈開 | `TestCashDrawer` |
| 印完但回報失敗 | 明細可能重複印，錢櫃不會再開 | `TestCashDrawer` |
| 出單機由另一台代印 | 明細與錢櫃都由那一台處理，錢櫃的線也要換過去 | `TestCashDrawer` |
| 換零錢 | 店員在「帳單」或「清點現金」按「開錢櫃」，記在操作紀錄 | `TestOpenCashDrawer`、E2E `receipts` |
| 出單機離線時按「開錢櫃」 | 說明要用鑰匙開，不留紀錄 | `TestOpenCashDrawer` |
| 沒有設定，或出單機已經移除 | 結帳照常；門市裝置看不到列印與開錢櫃的按鈕 | `TestReceipt`、E2E `receipts` |

### 點餐 QR code

門市選一台出單機印點餐 QR code，入座時可以自動印一張給客人帶到桌上。測試在 `visit`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 入座時自動印 | 印門市名稱、桌號、QR code 與「離席後失效」；訂位的客人入座也印 | `TestPrintOnSeating`、E2E `seating-qr` |
| 沒有開啟自動印 | 不印，來客頁仍然可以手動印 | `TestPrintOnSeating` |
| 兩位店員同時帶到同一張桌子 | 只有成功的那一組會印 | `TestPrintOnSeating` |
| 晚到的朋友也要，或紙弄丟了 | 可以一直補印，新舊與螢幕上的都有效 | `TestReprintOrderLink`、E2E `seating-qr` |
| 換桌 | 不重印，原本的仍然有效 | `TestPrintOnSeating` |
| 離席 | 紙上的失效，也不能再補印 | `TestReprintOrderLink`、E2E `seating-qr` |
| 出單機恢復時客人已經離席 | 不再印，不會把失效的 QR code 拿給下一組客人 | `TestReprintOrderLink` |
| 選的出單機被移除 | 當作沒有設定，入座照常 | `TestPrintOnSeating`、`TestReprintOrderLink` |
| 開啟自動印但沒有選出單機 | 不能儲存，說明要先選一台 | `TestQRPrintingSettings`、E2E `seating-qr` |

## 開店檢查清單

門市總覽列出開始營業前還缺什麼：餐點、桌子、營業時間、有 PIN 的人、綁定的裝置、錢櫃零用金。測試在 `brand`。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 剛建立的品牌 | 列出六項，每一項連到設定的頁面；只是提醒，不擋任何操作 | `TestSetupChecklist`、E2E `setup-checklist` |
| 設定好一項 | 那一項消失；全部完成就不顯示 | `TestSetupChecklist`、E2E `setup-checklist` |
| 之後又拿掉，例如撤銷最後一台裝置 | 再出現：由目前的資料算出來，不另外記錄「已完成」 | `TestSetupChecklist` |
| 有餐點，但全部售完或不供應 | 提醒至少讓一道供應中 | `TestSetupChecklist` |
| 開了第二家門市 | 各自計算；菜單是共用的，管理者的 PIN 每一家都能用 | `TestSetupChecklist` |
| 店員 | 看不到 | `TestSetupChecklist` |

## 顧客要求查詢或刪除個資

程式在 `reservation`，測試在 `takeout`（`guest_data_test.go`），因為要先準備好付清的線上外帶。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 顧客不記得去過哪一家、電話怎麼寫的 | 管理者用電話搜尋整個品牌，只比對數字的最後九碼 | `TestEraseGuestData`、E2E `guest-data` |
| 顧客要求刪除 | 清空姓名、電話、email、備註、餐點備註與取消原因；訂單、帳單與營業額不變 | `TestEraseGuestData`、E2E `guest-data` |
| 店家取消外帶時，在原因寫到顧客 | 操作紀錄裡的原因一起清空；誰取消了哪一張、退款多少都留著，別人的不動 | `TestEraseCancelReasons` |
| 刪除之後要能證明處理過 | 操作紀錄寫下是誰刪除、刪了幾筆，不寫電話與姓名 | `TestEraseGuestData`、E2E `guest-data` |
| 還有沒結束的訂位、正在用餐、等待付款、還沒取餐或退款處理中 | 拒絕，一筆都不刪；取消或完成之後就可以 | `TestGuestStillActive`、E2E `guest-data` |
| 刪除之後，顧客才在 LINE Pay 按下付款 | 不扣款，訂單不會成立 | `TestGuestStillActive` |
| 重複刪除，或兩位管理者同時刪除 | 都成功，只留一筆操作紀錄 | `TestEraseGuestData`、`TestEraseGuestDataTogether` |
| 刪除之後同一支電話再訂位 | 可以，來過的次數從 0 開始 | `TestEraseGuestData` |
| 店長或其他品牌的人想查詢 | 拒絕 | `TestGuestDataAccess` |
| 電話只填符號 | 拒絕，不然會和所有清除過的資料相同 | `TestGuestDataAccess` |
| 品牌被停用 | 可以查詢，不能刪除 | `TestGuestDataAccess` |

## 匯出整個品牌的資料

程式在 `export`，測試在 `takeout`（`export_brand_test.go`），因為要先準備好付清的線上外帶。

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 店家想帶走全部資料 | 管理者下載一個 ZIP：每一類資料一個 CSV，包含所有門市，另外附一份說明 | `TestExportBrand`、E2E `export` |
| 想知道這張帳單點了什麼、怎麼付的 | 帳單、訂單、線上付款與外帶用「對照編號」連起來 | `TestExportBrand` |
| 顧客的個資已經清除 | 檔案裡是空白 | `TestExportBrand` |
| 電話的第一個 0、19 位數的交易編號、`1-2` 桌 | 當成文字，試算表不會改掉 | `TestText`（`platform/sheet`）、`TestExportBrand` |
| 下載途中有人改資料 | 所有檔案都是開始下載時的資料 | `TestExportWhileDownloading` |
| 同一個品牌同時下載兩份 | 第二份拒絕，等前一份完成；別的品牌不受影響 | `TestExportWhileDownloading` |
| 產生到一半失敗 | 中斷連線，瀏覽器顯示下載失敗，不會留下看起來完成的檔案 | `TestExportWhileDownloading` |
| 店長、其他品牌的人或沒有登入 | 拒絕，也不留紀錄 | `TestExportAccess` |
| 品牌被停用 | 仍然可以下載，也會寫進操作紀錄 | `TestExportAccess` |
| 剛開店，還沒有資料 | 每個檔案都在，只有標題 | `TestExportEmptyBrand` |
| 以後新增資料表，忘了決定要不要匯出 | 測試失敗 | `TestEveryTableIsExportedOrExcused` |

## 品牌與訂閱

| 情境 | 系統怎麼做 | 測試 |
|---|---|---|
| 營業中品牌被平台停用 | 只能查看；已經訂位的顧客仍然看得到訂位 | `TestSuspendedDuringService`（`bill`）、`TestReservationWhileSuspended`（`reservation`）、E2E `team-and-suspension` |
| 免費方案想開第二家門市 | 要先升級；同時新增也不會超過上限 | `TestSubscriptionLifecycle`、`TestConcurrentLocations`（`subscription`） |
| 訂閱取消或扣款失敗 | 現有的門市照常使用，不刪資料 | `TestSubscriptionLifecycle`（`subscription`） |
| Stripe 的通知重複、延遲或是偽造的 | 重新查詢目前的狀態；偽造的拒絕 | `TestEvents`、`TestWebhookRejectsForgery`（`subscription`） |

## 已知的限制

這些情況會發生，目前沒有特別處理：

- **真正的 LINE Pay**：只用模擬的服務測過，還沒有接 sandbox（申請步驟見 [payment-accounts.md](payment-accounts.md)）。
- **註冊了但從來沒有加入品牌的帳號**：不會自動刪除，因為可能正準備開店。
- **有些個資用電話找不到**：店員點的外帶只有稱呼、沒有電話；掃碼點餐的備註沒有連到某個人。這些不能依顧客的要求提早刪除，滿 12 個月才自動清除。
- **還不能真的收訂閱費**：Stripe 不支援台灣的商家，決定不使用，要換成台灣的金流。
- **廚房的平板換到其他頁面就忘了換回來**：不會提醒，因為分不出來是不是只有一台平板、正在切換。
- **門市太多時畫面會變慢**：在測試機器上 30 家門市同時全滿仍然順暢，再多就可能太慢；正式主機的 CPU 較舊，還沒有測過（見 [load-test.md](load-test.md)）。

## 不支援的情境

| 情境 | 原因 |
|---|---|
| 候位叫號時傳簡訊或 LINE、候位時先點餐 | 客人要開著自己的進度頁。規劃在[切片 21](roadmap.md#切片-21候位訂金與-line-提醒) |
| 先付一部分金額（訂金、儲值）、外帶拆帳 | 內用可以[拆帳](#拆帳)，但每一份都要付清；外帶請分開下單 |
| 部分退款 | 作廢整張再重新結帳，結果相同 |
| 刷卡機連線 | 各家銀行不同；店員刷完再記錄。規劃在[切片 15](roadmap.md#切片-15刷卡機連線) |
| 多個錢櫃、營業中從錢櫃拿錢的紀錄 | 一家門市一個錢櫃；拿錢的差額在清點時寫備註 |
| 電子發票 | 需要另外申請並串接加值中心。規劃在[切片 14](roadmap.md#切片-14電子發票) |
| 店員自己輸入折扣金額、單一餐點折扣、多個折扣疊加、折扣碼、限時折扣 | 只能從店長設定的清單選一個 |
| 營業中途放錢或拿錢的紀錄、多個錢櫃、按班別清點、連接收銀機 | 一家門市一個錢櫃；中途拿走的錢會變成差額，寫在備註 |
| 自動把單點湊成套餐、依時段販售的套餐、只在套餐裡賣而不能單點的餐點 | 不在目前的範圍 |
| 會員、點數、庫存 | 不在目前的範圍 |
| 預估要等多久、自動過號 | 店家自己也抓不準，寫錯比不寫更容易有爭執；過號由店員決定 |
| 兩組客人直接對調桌子 | 先把一組換到空桌，再換另一組 |
| 把兩組客人合併成一組 | 訂單與帳單要合併；可以換到相鄰的桌子，各自結帳 |
| 外送 | 規劃在[切片 23](roadmap.md#切片-23外送平台) |
| 線上外帶預訂明天以後、貨到付款、折扣、簡訊或 LINE 通知 | 只接當天，一律先用 LINE Pay 付款 |
| 營業到隔天凌晨 | 營業時間只能在同一天內 |
