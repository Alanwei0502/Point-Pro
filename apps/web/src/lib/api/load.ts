import "server-only";

import { notFound, redirect } from "next/navigation";

import { ApiError, type ApiErrorBody, type ApiResponse, unwrap } from "./result";

// 頁面讀取資料用：找不到就顯示 404 頁，登入失效就重新登入，其他錯誤交給 error.tsx。
export async function load<T>(
  request: Promise<{ data?: T; error?: ApiErrorBody; response: ApiResponse }>,
  loginPath = "/auth/login",
): Promise<T> {
  try {
    return unwrap(await request);
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      notFound();
    }
    // 讀取時只有顧客頁會收到：品牌已停用，顧客頁暫停。
    if (error instanceof ApiError && error.code === "brand_suspended") {
      redirect("/paused");
    }
    if (error instanceof ApiError && error.status === 401) {
      redirect(loginPath);
    }
    throw error;
  }
}
