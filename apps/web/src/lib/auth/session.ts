import "server-only";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import createClient from "openapi-fetch";

import type { paths } from "../api/schema";
import { apiBaseUrl } from "../api/client";
import { ACCESS_COOKIE, EMAIL_COOKIE } from "./cookies";

// 以登入的人的身分呼叫 Go API。沒有登入就跳到登入頁。
// proxy 已經擋過一次，這裡再檢查：Server Action 是獨立的入口，不能只靠 proxy。
export async function sessionApi() {
  const token = (await cookies()).get(ACCESS_COOKIE)?.value;
  if (!token) {
    redirect("/auth/login");
  }
  return createClient<paths>({
    baseUrl: apiBaseUrl(),
    headers: { Authorization: `Bearer ${token}` },
  });
}

export async function currentEmail(): Promise<string | undefined> {
  return (await cookies()).get(EMAIL_COOKIE)?.value;
}
