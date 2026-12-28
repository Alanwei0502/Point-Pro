import "server-only";

import { cache } from "react";

import { load } from "./api/load";
import { sessionApi } from "./auth/session";

// layout 與頁面都需要品牌資料；cache 讓同一個請求只呼叫一次 API。
export const getMe = cache(async () => {
  const api = await sessionApi();
  return load(api.GET("/me"));
});

export const getBrand = cache(async (brand: string) => {
  const api = await sessionApi();
  return load(api.GET("/brands/{brand}", { params: { path: { brand } } }));
});
