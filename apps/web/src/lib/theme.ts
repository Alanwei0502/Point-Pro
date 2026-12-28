// 深色與淺色主題。沒有選過就跟著系統設定；選過的記在 localStorage。
const STORAGE_KEY = "theme";
export const DARK_QUERY = "(prefers-color-scheme: dark)";

// 放在 <head> 執行，畫面出現前就套用，才不會先閃一下白色。
// 不能在伺服器讀偏好：根版面一讀 cookie，全站都不能預先產生靜態頁面。
// localStorage 可能被瀏覽器設定擋掉，那就跟著系統。
export const themeScript = `(function(){var t;try{t=localStorage.getItem("${STORAGE_KEY}")}catch(e){}document.documentElement.classList.toggle("dark",t?t==="dark":matchMedia("${DARK_QUERY}").matches)})()`;

// 和 themeScript 做同一件事，給 React 載入之後用。
export function applyTheme() {
  let stored: string | null = null;
  try {
    stored = localStorage.getItem(STORAGE_KEY);
  } catch {}
  const dark = stored ? stored === "dark" : matchMedia(DARK_QUERY).matches;
  document.documentElement.classList.toggle("dark", dark);
}

export function toggleTheme() {
  const dark = !document.documentElement.classList.contains("dark");
  try {
    if (dark === matchMedia(DARK_QUERY).matches) {
      // 換回和系統一樣，就恢復跟著系統，不需要另外一個「自動」選項。
      localStorage.removeItem(STORAGE_KEY);
    } else {
      localStorage.setItem(STORAGE_KEY, dark ? "dark" : "light");
    }
  } catch {}
  const root = document.documentElement;
  // 按鈕的顏色有漸變，整頁一起換時會參差不齊，所以換的瞬間先關掉。
  root.classList.toggle("switching-theme", true);
  root.classList.toggle("dark", dark);
  // 讀取樣式會讓瀏覽器立刻套用新的顏色，之後才恢復漸變。
  void getComputedStyle(root).color;
  root.classList.toggle("switching-theme", false);
}
