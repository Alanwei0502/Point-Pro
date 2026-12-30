import "server-only";

// 伺服器端的設定。執行時才讀取（不是建置時），同一份映像檔才能用在不同環境。
export const env = {
  // 主網域：後台是 app.{rootDomain}，顧客頁面是 {brand}.{rootDomain}。
  get rootDomain() {
    return process.env.ROOT_DOMAIN ?? "localhost";
  },
  // 產品首頁的完整網址，和後台用同樣的通訊協定與 port。
  get siteUrl() {
    const url = new URL(env.appUrl);
    url.hostname = env.rootDomain;
    return url.origin;
  },
  // 後台的完整網址，用來組登入後的回跳網址。
  get appUrl() {
    return process.env.APP_URL ?? "http://app.localhost";
  },
  // 測試用的環境不讓搜尋引擎收錄。
  get noindex() {
    return process.env.NOINDEX === "true";
  },
  // 餐點圖片的網域：讀取與上傳。只用在 Content-Security-Policy，沒有設定時圖片會被瀏覽器擋下。
  get imageOrigin() {
    return process.env.IMAGE_ORIGIN;
  },
  get uploadOrigin() {
    return process.env.UPLOAD_ORIGIN;
  },
  get oidcIssuer() {
    return required("OIDC_ISSUER");
  },
  get oidcClientId() {
    return required("OIDC_CLIENT_ID");
  },
  get oidcClientSecret() {
    return required("OIDC_CLIENT_SECRET");
  },
};

function required(name: string): string {
  const value = process.env[name];
  if (!value) {
    throw new Error(`沒有設定環境變數 ${name}`);
  }
  return value;
}
