import { type NextRequest, NextResponse } from "next/server";

import { clearTokens } from "@/lib/auth/cookies";
import { logoutUrl } from "@/lib/auth/oidc";
import { env } from "@/lib/env";

// 用 POST 而不是 GET：否則別的網站放一張 <img src=".../auth/logout"> 就能把人登出。
export async function POST(request: NextRequest) {
  if (request.headers.get("origin") !== new URL(env.appUrl).origin) {
    return new NextResponse(null, { status: 403 });
  }
  const response = NextResponse.redirect(await logoutUrl(), 303);
  clearTokens(response.cookies);
  return response;
}
