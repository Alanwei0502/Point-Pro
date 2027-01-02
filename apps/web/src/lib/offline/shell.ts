// 把離線收銀的畫面存在平板上，斷網時由 public/pos-sw.js 拿出來用。名稱與網址要和它一致。
const CACHE = "takotable-offline";
const PAGE = "/pos/offline";
const WORKER = "/pos-sw.js";

export const supported = () => "serviceWorker" in navigator && "caches" in window && "indexedDB" in window;

// 網頁或 CSS 用到的程式、樣式與字型。網頁裡有些路徑寫在 JSON 裡，沒有開頭的 /_next/。
export function assetsOf(text: string): string[] {
  const found = text.matchAll(/static\/[\w\-./~%[\]()@]+?\.(?:js|css|woff2?)(?![\w.])/g);
  return [...new Set([...found].map(([path]) => `/_next/${path}`))];
}

// CSS 裡的字型是相對於 CSS 的路徑。
export function fontsOf(css: string, base: string): string[] {
  const found = css.matchAll(/url\(["']?([^"')]+\.woff2?)["']?\)/g);
  return [...new Set([...found].map(([, url]) => new URL(url, `http://site${base}`).pathname))];
}

// 存下最新的畫面。頁面最後才換：中途斷線時，留下的仍然是一整份舊的，不會新舊混在一起。
export async function saveShell(): Promise<void> {
  const cache = await caches.open(CACHE); // 先建立：不再是離線收銀機時，靠它知道有東西要刪
  await navigator.serviceWorker.register(WORKER, { scope: "/pos", updateViaCache: "none" });
  const page = await fetch(PAGE, { cache: "no-store" });
  if (!page.ok || page.redirected) {
    throw new Error(`離線收銀的畫面回應 ${page.status}`);
  }
  const needed = new Set<string>();
  // 檔名裡有內容的雜湊值，已經存過的不用再下載。
  const keep = async (path: string): Promise<Response> => {
    needed.add(path);
    const old = await cache.match(path, { ignoreVary: true });
    if (old) {
      return old;
    }
    const response = await fetch(path);
    if (!response.ok) {
      throw new Error(`${path} 回應 ${response.status}`);
    }
    await cache.put(path, response.clone());
    return response;
  };
  await Promise.all(
    assetsOf(await page.clone().text()).map(async (path) => {
      const response = await keep(path);
      if (path.endsWith(".css")) {
        await Promise.all(fontsOf(await response.text(), path).map(keep));
      }
    }),
  );
  await cache.put(PAGE, page);
  for (const request of await cache.keys()) {
    const { pathname } = new URL(request.url);
    if (pathname !== PAGE && !needed.has(pathname)) {
      await cache.delete(request);
    }
  }
}

// 畫面是不是已經存好了。
export const shellReady = async () => (await caches.match(PAGE, { cacheName: CACHE, ignoreVary: true })) !== undefined;

// 這台存過東西。沒有存過的平板不用處理，也不會多出空的資料庫。
export const hasShell = () => caches.has(CACHE);

// 不再是離線收銀機：門市頁面回到平常的樣子。
export async function removeShell(): Promise<void> {
  const registration = await navigator.serviceWorker.getRegistration("/pos");
  if (registration?.active?.scriptURL.endsWith(WORKER)) {
    await registration.unregister();
  }
  await caches.delete(CACHE);
}
