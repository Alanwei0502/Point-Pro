const STORAGE_KEY = "pos-last-activity";

// localStorage 可能被瀏覽器設定擋掉，那就只在這一頁裡記著。
let fallback = 0;

// 門市裝置最後一次有人碰的時間，同一台裝置的分頁共用。還沒有紀錄時是 0。
export const lastActivity = {
  read(): number {
    try {
      return Number(localStorage.getItem(STORAGE_KEY)) || 0;
    } catch {
      return fallback;
    }
  },
  write(at: number) {
    fallback = at;
    try {
      localStorage.setItem(STORAGE_KEY, String(at));
    } catch {}
  },
  // 換人時清掉，不能用前一位的時間判斷下一位。
  clear() {
    fallback = 0;
    try {
      localStorage.removeItem(STORAGE_KEY);
    } catch {}
  },
};
