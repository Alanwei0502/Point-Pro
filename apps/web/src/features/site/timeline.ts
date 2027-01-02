// 首頁兩段示範的劇本。每一格是一個完整的畫面狀態，播放就是依序換格，
// 所以暫停、跳到某一步、從頭循環都只是改變目前是第幾格。

export type Dish = "beef" | "chicken" | "clams" | "cabbage" | "rice";

export const prices: Record<Dish, number> = { beef: 195, chicken: 250, clams: 250, cabbage: 135, rice: 20 };

export type Line = { dish: Dish; quantity: number; served: number; mild?: boolean };
export type Ticket = { number: number; table: string; at: string; lines: Line[]; fresh?: boolean; done?: boolean };

export const pendingOf = (lines: Line[]) => lines.reduce((sum, l) => sum + l.quantity - l.served, 0);
export const totalOf = (lines: Line[]) => lines.reduce((sum, l) => sum + l.quantity * prices[l.dish], 0);

// 示範裡沒有時鐘，要寫等了幾分鐘時用「18:41」這樣的文字算。
export function minuteOfDay(at: string) {
  const [hour, minute] = at.split(":").map(Number);
  return hour * 60 + minute;
}

const serve = (lines: Line[], dish: Dish, served: number) =>
  lines.map((l) => (l.dish === dish ? { ...l, served } : l));

// ---- 平板：店員從帶位到結帳，服務 B2 這一桌 ----

export const steps = ["seat", "order", "serve", "pay"] as const;
export type Step = (typeof steps)[number];

// 其他桌的客人，示範的過程中不會變。state 是座位圖上的狀態。未上的份數和待出餐的訂單要一致。
export const otherTables = [
  { name: "A1", x: 1, y: 3, people: 2, at: "18:30", minutes: 8, pending: 1, state: "waiting" },
  { name: "A2", x: 6, y: 3, people: 0, at: "", minutes: 0, pending: 0, state: undefined },
  { name: "B1", x: 11, y: 3, people: 4, at: "18:05", minutes: 33, pending: 0, state: "served" },
  { name: "A3", x: 1, y: 7, people: 0, at: "", minutes: 0, pending: 0, state: undefined },
  { name: "A4", x: 6, y: 7, people: 3, at: "18:12", minutes: 26, pending: 0, state: "served" },
  { name: "G1", x: 18, y: 4, people: 8, at: "17:50", minutes: 48, pending: 0, state: "paid" },
] as const;
export const otherTickets: Ticket[] = [
  { number: 21, table: "A1", at: "18:32", lines: [{ dish: "beef", quantity: 1, served: 0 }] },
];

export type TabletFrame = {
  step: Step;
  screen: "floor" | "seat" | "visit" | "orders";
  dialog?: "qr" | "cash" | "end";
  seated: boolean;
  lines: Line[]; // B2 點的餐，還沒點是空的
  received: string; // 結帳時輸入的金額
  paid: boolean;
  change?: boolean; // 找零的提示還在畫面上
  justServed?: Dish; // 剛按下上菜的是哪一道
  phone?: "menu" | "options" | "cart" | "sent"; // 顧客的手機
  cart: Line[]; // 手機上的購物車
  tap?: string; // 這一格的最後，手指按哪裡（對應畫面上的 data-tap）
  hold: number; // 按下去之前（沒有要按就是換格之前）停多久，毫秒
};

const ordered: Line[] = [
  { dish: "chicken", quantity: 1, served: 0, mild: true },
  { dish: "cabbage", quantity: 1, served: 0 },
  { dish: "rice", quantity: 2, served: 0 },
];
const afterChicken = serve(ordered, "chicken", 1);
const afterCabbage = serve(afterChicken, "cabbage", 1);
const afterRice = serve(afterCabbage, "rice", 2);

// 每一格只寫和前一格不同的地方。
function build<T>(start: T, changes: Partial<T>[]): T[] {
  const frames = [start];
  for (const change of changes) {
    frames.push({ ...frames[frames.length - 1], ...change });
  }
  return frames;
}

export const tabletFrames: TabletFrame[] = build<TabletFrame>(
  { step: "seat", screen: "floor", seated: false, lines: [], cart: [], received: "", paid: false, tap: "table", hold: 1100 },
  [
    { screen: "seat", tap: "seat", hold: 700 },
    { step: "order", screen: "visit", seated: true, tap: "qr", hold: 600 },
    { dialog: "qr", tap: undefined, hold: 900 },
    { phone: "menu", tap: "close", hold: 900 },
    { dialog: undefined, phone: "options", tap: undefined, hold: 1500 },
    { phone: "cart", cart: ordered.slice(0, 1), hold: 900 },
    { cart: ordered.slice(0, 2), hold: 600 },
    { cart: ordered, hold: 1200 },
    { phone: "sent", lines: ordered, cart: [], hold: 1800 },
    { phone: undefined, tap: "orders", hold: 300 },
    { step: "serve", screen: "orders", tap: "serve-chicken", hold: 700 },
    { lines: afterChicken, justServed: "chicken", tap: "serve-cabbage", hold: 250 },
    { lines: afterCabbage, justServed: "cabbage", tap: "serve-rice", hold: 250 },
    { lines: afterRice, justServed: "rice", tap: "floor", hold: 900 },
    { screen: "floor", tap: "table", hold: 700 },
    { step: "pay", screen: "visit", tap: "checkout", hold: 800 },
    { dialog: "cash", tap: "received", hold: 1100 },
    { received: "500", tap: "confirm", hold: 900 },
    { dialog: undefined, paid: true, change: true, tap: "change-done", hold: 1500 },
    { change: false, tap: "end", hold: 500 },
    { dialog: "end", tap: "end-confirm", hold: 500 },
    { screen: "floor", dialog: undefined, seated: false, tap: undefined, hold: 1500 },
  ],
);

export const firstFrameOf = (step: Step) => tabletFrames.findIndex((f) => f.step === step);

// ---- 內場：廚房的畫面跟著訂單與出餐更新 ----

export type KitchenEvent =
  | { type: "new" | "done"; number: number; table: string }
  | { type: "served"; table: string; dish: Dish; served: number; ordered: number };

export type KitchenFrame = {
  tickets: Ticket[];
  event?: KitchenEvent;
  changed?: number; // 剛更新的是哪一張訂單
  hold: number;
};

const kitchenStart: KitchenFrame = {
  tickets: [
    { number: 21, table: "A1", at: "18:32", lines: [{ dish: "beef", quantity: 1, served: 0 }, { dish: "rice", quantity: 2, served: 0 }] },
    { number: 22, table: "G1", at: "18:35", lines: [{ dish: "chicken", quantity: 2, served: 1 }, { dish: "clams", quantity: 2, served: 0 }] },
  ],
  hold: 1400,
};

type KitchenAction = Omit<Ticket, "fresh" | "done"> | { serve: number; dish: Dish; served: number };

// 上完的訂單先顯示完成，下一格才移走，看的人才知道是哪一張消失了。
function playKitchen(start: KitchenFrame, actions: KitchenAction[]): KitchenFrame[] {
  const frames = [start];
  for (const action of actions) {
    const tickets = frames[frames.length - 1].tickets.map((t): Ticket => ({ ...t, fresh: false }));
    if (!("serve" in action)) {
      frames.push({
        tickets: [...tickets, { ...action, fresh: true }],
        event: { type: "new", number: action.number, table: action.table },
        changed: action.number,
        hold: 2000,
      });
      continue;
    }
    const target = tickets.find((t) => t.number === action.serve)!;
    target.lines = serve(target.lines, action.dish, action.served);
    const { quantity } = target.lines.find((l) => l.dish === action.dish)!;
    frames.push({
      tickets,
      event: { type: "served", table: target.table, dish: action.dish, served: action.served, ordered: quantity },
      changed: target.number,
      hold: 1500,
    });
    if (pendingOf(target.lines) === 0) {
      frames.push(
        {
          tickets: tickets.map((t) => (t === target ? { ...t, done: true } : t)),
          event: { type: "done", number: target.number, table: target.table },
          changed: target.number,
          hold: 1100,
        },
        { tickets: tickets.filter((t) => t !== target), hold: 900 },
      );
    }
  }
  return frames;
}

export const kitchenFrames = playKitchen(kitchenStart, [
  { number: 23, table: "B2", at: "18:41", lines: ordered.slice(0, 2) },
  { serve: 21, dish: "beef", served: 1 },
  { serve: 21, dish: "rice", served: 2 },
  { serve: 22, dish: "clams", served: 1 },
  { number: 24, table: "A3", at: "18:44", lines: [{ dish: "beef", quantity: 1, served: 0 }, { dish: "cabbage", quantity: 1, served: 0 }] },
  { serve: 22, dish: "chicken", served: 2 },
  { serve: 23, dish: "chicken", served: 1 },
  { serve: 22, dish: "clams", served: 2 },
  { serve: 23, dish: "cabbage", served: 1 },
]);
