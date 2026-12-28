import { type NextRequest, NextResponse } from "next/server";

import { cookieOptions, LOGIN_COOKIE } from "@/lib/auth/cookies";
import { startLogin } from "@/lib/auth/oidc";
import { safeReturnTo } from "@/lib/auth/return-to";

// 開始登入：把核對用的值存進短期 cookie，再跳到登入服務。
export async function GET(request: NextRequest) {
  const { url, attempt } = await startLogin(
    safeReturnTo(request.nextUrl.searchParams.get("returnTo")),
  );
  const response = NextResponse.redirect(url);
  response.cookies.set(LOGIN_COOKIE, JSON.stringify(attempt), cookieOptions(60 * 10));
  return response;
}
