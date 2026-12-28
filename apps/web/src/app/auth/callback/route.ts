import { type NextRequest, NextResponse } from "next/server";

import { LOGIN_COOKIE, saveTokens } from "@/lib/auth/cookies";
import { finishLogin, type LoginAttempt, type Tokens } from "@/lib/auth/oidc";
import { safeReturnTo } from "@/lib/auth/return-to";
import { env } from "@/lib/env";
import { logError } from "@/lib/log";

// 登入服務跳轉回來：核對並換到 token，存進 HttpOnly cookie。
export async function GET(request: NextRequest) {
  const saved = request.cookies.get(LOGIN_COOKIE)?.value;
  if (!saved) {
    // 登入頁放太久，或直接打開這個網址：重新開始登入。
    return NextResponse.redirect(new URL("/auth/login", env.appUrl));
  }

  let attempt: LoginAttempt;
  let tokens: Tokens;
  try {
    attempt = JSON.parse(saved) as LoginAttempt;
    tokens = await finishLogin(request.nextUrl.search, attempt);
  } catch (error) {
    logError("login failed", error);
    // 不自動重試：如果是設定錯誤，會變成無限跳轉。
    const response = new NextResponse("Login failed. Please go back and try again.", { status: 400 });
    response.cookies.delete(LOGIN_COOKIE);
    return response;
  }

  const response = NextResponse.redirect(new URL(safeReturnTo(attempt.returnTo), env.appUrl));
  saveTokens(response.cookies, tokens);
  response.cookies.delete(LOGIN_COOKIE);
  return response;
}
