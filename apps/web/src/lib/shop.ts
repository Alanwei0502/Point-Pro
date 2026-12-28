import "server-only";

import { cache } from "react";

import { api } from "./api/client";
import { load } from "./api/load";

// 顧客頁面的資料，不需要登入。
export const getShop = cache((brand: string) =>
  load(api.GET("/shops/{brand}", { params: { path: { brand } } })),
);

export const getShopMenu = cache((brand: string, location: string) =>
  load(api.GET("/shops/{brand}/locations/{location}/menu", { params: { path: { brand, location } } })),
);
