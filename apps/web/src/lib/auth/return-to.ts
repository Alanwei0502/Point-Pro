// 登入後要回到的頁面來自網址參數，任何人都能竄改，只接受站內路徑，
// 否則別人可以做出「登入後跳到釣魚網站」的連結。
export function safeReturnTo(value: string | null | undefined): string {
  if (!value?.startsWith("/")) {
    return "/";
  }
  // 瀏覽器會把 //evil.test 與 /\evil.test 當成其他網站，也會忽略網址裡的換行與 tab，
  // 所以用實際解析的結果判斷，不自己列舉寫法。
  const base = "http://internal.invalid";
  try {
    const url = new URL(value, base);
    return url.origin === base ? url.pathname + url.search : "/";
  } catch {
    return "/";
  }
}
