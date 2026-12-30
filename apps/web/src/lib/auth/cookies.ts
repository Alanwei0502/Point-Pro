import "server-only";

import type { ResponseCookies } from "next/dist/compiled/@edge-runtime/cookies";

import { env } from "../env";
import type { Tokens } from "./oidc";

export const ACCESS_COOKIE = "pp_access";
export const REFRESH_COOKIE = "pp_refresh";
export const EMAIL_COOKIE = "pp_email";
export const LOGIN_COOKIE = "pp_login";
// 門市裝置：綁定裝置的憑證，以及輸入 PIN 之後的操作憑證。
export const DEVICE_COOKIE = "pp_device";
export const OPERATOR_COOKIE = "pp_operator";
// 在這台裝置上操作過的人，換人時可以直接點名字。
export const RECENT_COOKIE = "pp_recent";

// 顧客用 LINE Pay 付款前所在的點餐頁，付款後才回得去。只放在品牌自己的子網域。
export const VISIT_COOKIE = "pp_visit";

export const VISIT_MAX_AGE = 60 * 60;
export const DEVICE_MAX_AGE = 60 * 60 * 24 * 400; // 瀏覽器允許的上限
export const OPERATOR_MAX_AGE = 60 * 60 * 12; // 和 API 的有效期限相同

const REFRESH_MAX_AGE = 60 * 60 * 24 * 30;

// 不設 domain：cookie 只屬於 app. 這個網域，顧客頁面的子網域拿不到。
export function cookieOptions(maxAge: number) {
  return {
    httpOnly: true, // 瀏覽器的 JavaScript 讀不到。
    secure: env.appUrl.startsWith("https://"),
    sameSite: "lax", // 要能從登入服務跳轉回來時帶上，所以不能用 strict。
    path: "/",
    maxAge,
  } as const;
}

type Writable = Pick<ResponseCookies, "set" | "delete">;

export function saveTokens(cookies: Writable, tokens: Tokens) {
  // 比 token 早一分鐘到期：cookie 不見時 proxy 就會換新的，不會拿快過期的 token 去呼叫 API。
  cookies.set(ACCESS_COOKIE, tokens.accessToken, cookieOptions(Math.max(tokens.expiresIn - 60, 1)));
  if (tokens.refreshToken) {
    cookies.set(REFRESH_COOKIE, tokens.refreshToken, cookieOptions(REFRESH_MAX_AGE));
  }
  if (tokens.email) {
    // 只用來在畫面上顯示目前登入的帳號，不能當成身分依據。
    cookies.set(EMAIL_COOKIE, tokens.email, cookieOptions(REFRESH_MAX_AGE));
  }
}

export function clearTokens(cookies: Writable) {
  for (const name of [ACCESS_COOKIE, REFRESH_COOKIE, EMAIL_COOKIE]) {
    cookies.delete(name);
  }
}
