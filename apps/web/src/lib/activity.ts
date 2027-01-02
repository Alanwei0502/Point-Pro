// 操作紀錄的說明需要的值。後端存的是當時的文字（apps/api/internal/audit 的 Detail），
// 金額要加上幣別，其他直接顯示。較早的紀錄可能沒有後來才加的欄位，所以每一個都有預設值：
// 少傳一個，next-intl 就會把整句換成訊息的代碼。
export function activityValues(detail: Record<string, string>, money: (amount: number) => string) {
  const text = (key: string) => detail[key] ?? "";
  const amount = (key: string) => money(Number(detail[key] ?? 0));
  return {
    member: text("member"),
    device: text("device"),
    location: text("location"),
    item: text("item"),
    quantity: text("quantity"),
    order: text("order"),
    subject: text("subject"),
    approver: text("approver"),
    channel: text("channel"),
    receivedAt: text("receivedAt"),
    name: text("name"),
    percent: text("percent"),
    enabled: text("enabled"),
    lead: text("lead"),
    perTime: text("perTime"),
    reason: text("reason") || "—",
    issue: text("issue"),
    reservations: text("reservations"),
    takeouts: text("takeouts"),
    total: amount("total"),
    amount: amount("amount"),
    counted: amount("counted"),
    difference: amount("difference"),
    before: amount("before"),
    after: amount("after"),
  };
}
