# Go 後端按領域分 package，只在外部服務邊界使用 port 介面

後端依領域切 package（`menu`、`reservation`、`ordering`、`payment` 等），package 內部再分 handler / service / store；只有付款金流（LINE Pay）與通知（寄信、即時推播）這類外部依賴用 hexagonal 的 port 介面隔開。全面套用 ports & adapters 在這個規模太重，而「只在真的需要替換或在測試中假造的邊界上抽象」能讓這個模式的價值最清楚。

## Considered Options

- **全域分層（handler → service → repository 三個頂層資料夾）**：同一個領域的程式碼散在三處，修改一個功能要跳很多地方。
- **全面 hexagonal**：每個領域都要定義 port 與 adapter，樣板程式碼多、收益小。
