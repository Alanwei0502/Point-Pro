const TIMEOUT_MS = 5_000;

// 頁面的內容和 version 相比有沒有變。url 回傳目前的版本，見 page-version.ts。
// 連不到伺服器時算沒有變：router.refresh() 讀取失敗會改成整頁載入，斷線時就會變成瀏覽器的錯誤頁。
export async function changedSince(version: string, url: string): Promise<boolean> {
  try {
    const response = await fetch(url, { cache: "no-store", signal: AbortSignal.timeout(TIMEOUT_MS) });
    return response.ok && (await response.text()) !== version;
  } catch {
    return false;
  }
}
