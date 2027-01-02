// 在示範網站的每一頁最先執行，把需要伺服器的動作換掉。由 export.ts 和 places.ts 合成一個檔案（demo.js）。
//
// 頁面是真正的系統輸出的 HTML，React 會照常接手，所以對話框、購物車、搜尋都能用。
// 只有換頁、即時更新與送出會找伺服器：它們都經過 fetch 或 EventSource，在這裡攔下來就好，產品的程式不用改。
import { folderOf, placeOf, type Place } from "./places.ts";

type Page = { place: Place; now: number };
type Site = {
  base: string; // 示範網站的根目錄，結尾是 /
  brand: string;
  folders: string[]; // 有收錄的頁面
  text: Record<string, { notSaved: string; notIncluded: string; about: string; switchOperator: string }>;
};
declare const SITE: Site; // export.ts 填入

const page = (window as unknown as { demoPage: Page }).demoPage;
const text = SITE.text[page.place.locale];
const folders = new Set(SITE.folders);
const home = SITE.base + (page.place.locale === "en" ? "en/" : "");

// 時間從產生畫面的那一刻開始走，「等了幾分鐘」與可以訂位的日期才會和畫面一致。
const RealDate = Date;
const behind = RealDate.now() - page.now;
globalThis.Date = new Proxy(RealDate, {
  construct: (target, args, self) => Reflect.construct(target, args.length ? args : [RealDate.now() - behind], self),
  apply: () => new RealDate(RealDate.now() - behind).toString(),
  get: (target, key) => (key === "now" ? () => RealDate.now() - behind : Reflect.get(target, key)),
});

// 即時更新：保持連線，但永遠沒有變動。
class QuietEvents extends EventTarget {
  readonly CLOSED = 2;
  readyState = 1;
  #timer = setInterval(() => this.dispatchEvent(new Event("ping")), 15_000);
  close() {
    this.readyState = this.CLOSED;
    clearInterval(this.#timer);
  }
}
globalThis.EventSource = QuietEvents as unknown as typeof EventSource;

const never = new Promise<never>(() => {});

function go(place: Place): boolean {
  const folder = folderOf(place);
  if (!folders.has(folder)) {
    notify(text.notIncluded);
    return false;
  }
  location.assign(SITE.base + folder);
  return true;
}

const realFetch = globalThis.fetch;
globalThis.fetch = async (input, init) => {
  const request = new Request(input, init);
  const url = new URL(request.url);
  if (url.origin !== location.origin || url.pathname.startsWith(`${SITE.base}_next/`)) {
    return realFetch(input, init);
  }
  if (request.headers.has("next-action")) {
    return act();
  }
  if (!request.headers.has("rsc")) {
    // 確認連線、回報畫面還開著：一律當成連不到，畫面就不會重新讀取。
    return new Response(null, { status: 503 });
  }
  if (!request.headers.has("next-router-prefetch")) {
    url.searchParams.delete("_rsc");
    // 系統用網址列的路徑組出目的地，所以要先換回這一頁原本的路徑。
    const here = location.pathname.replace(/\/$/, "");
    const path = (url.pathname + url.search).replace(here, new URL(page.place.path, location.origin).pathname);
    const place = placeOf(path, page.place, SITE.brand);
    if (place && folderOf(place) !== folderOf(page.place)) {
      go(place);
    }
  }
  return never;
};

// 送出任何東西：不儲存，說明這是示範。輸入 PIN 與換人只是換頁，可以照常進行。
async function act(): Promise<Response> {
  if (!navigator.userActivation?.isActive) {
    throw new TypeError("demo"); // 閒置太久時自動鎖定，不是使用者按的
  }
  if (page.place.path === "/pos") {
    go({ ...page.place, path: "/pos/floor" });
    return never;
  }
  if (document.activeElement?.textContent?.includes(text.switchOperator)) {
    go({ ...page.place, path: "/pos" });
    return never;
  }
  await new Promise((resolve) => setTimeout(resolve, 300));
  notify(text.notSaved);
  throw new TypeError("demo");
}

// 要在 Next.js 的 <Link> 之前處理，否則它會先讀取新頁面的內容。
document.addEventListener(
  "click",
  (event) => {
    const link = (event.target as Element).closest?.("a[href]");
    const href = link?.getAttribute("href");
    if (!href || href.startsWith("#") || event.defaultPrevented) {
      return;
    }
    if (href.startsWith(SITE.base)) {
      event.stopPropagation(); // 輸出時已經換成靜態檔的網址，讓瀏覽器自己前往
      return;
    }
    const place = placeOf(href, page.place, SITE.brand);
    if (place) {
      event.preventDefault();
      event.stopPropagation();
      go(place);
    }
  },
  true,
);

// 瀏覽器自己送出的表單。最後才處理：React 處理過的（對話框、送出）已經取消預設動作。
window.addEventListener("submit", (event) => {
  const form = event.target as HTMLFormElement;
  if (event.defaultPrevented || form.method === "dialog") {
    return;
  }
  event.preventDefault();
  if (form.hasAttribute("action")) {
    notify(text.notIncluded); // 登出、下載報表
    return;
  }
  // 用網址帶條件，例如查詢訂位時段。
  const query = new URLSearchParams(new FormData(form) as unknown as Record<string, string>);
  go({ ...page.place, path: `${new URL(page.place.path, location.origin).pathname}?${query}` });
});

// ---- 示範的標示與提示。放在 <body> 外面的 shadow DOM，React 與系統的樣式都碰不到。 ----

// 這時 <body> 還沒出現，所以會排在它前面，成為頁面最上方的橫條。不固定在畫面上，才不會蓋住系統的按鈕。
const host = document.createElement("div");
const root = host.attachShadow({ mode: "open" });
root.innerHTML = `<style>
  :host { display: block; font: 500 13px/1.4 system-ui, sans-serif; }
  a { display: block; padding: 8px 16px; background: #1c1917; color: #fff; text-align: center; text-decoration: none; }
  a:hover { text-decoration: underline; }
  a:focus-visible { outline: 3px solid #60a5fa; outline-offset: -3px; }
  p { position: fixed; z-index: 2147483647; left: 50%; bottom: 72px; transform: translateX(-50%); box-sizing: border-box; width: max-content; max-width: min(90vw, 30rem); margin: 0; padding: 10px 16px; border: 1px solid rgb(255 255 255 / .25); border-radius: 12px; background: #1c1917; color: #fff; font-size: 15px; box-shadow: 0 2px 12px rgb(0 0 0 / .35); }
  p:empty { display: none; }
  @media print { :host { display: none; } }
</style><a href="${home}">${text.about}</a><p role="status"></p>`;
document.documentElement.append(host);

// 送出之後，介面會顯示「沒有收到回應」的錯誤。文字在輸出時已經清空（見 export.ts），這裡藏起剩下的外框。
const styles = new CSSStyleSheet();
styles.replaceSync("[data-slot=alert]:has(> [data-slot=alert-description]:empty) { display: none; }");
document.adoptedStyleSheets.push(styles);

const status = root.querySelector("p")!;
let hide: ReturnType<typeof setTimeout> | undefined;
function notify(message: string) {
  clearTimeout(hide);
  status.textContent = message;
  hide = setTimeout(() => (status.textContent = ""), 4_000);
}
