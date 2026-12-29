import "server-only";

import { cacheLife, cacheTag } from "next/cache";
import { notFound } from "next/navigation";
import { cache } from "react";

import { api } from "./api/client";
import { load } from "./api/load";
import { publicTag } from "./public-tag";

// 顧客頁面的資料，不需要登入。
export const getShop = cache((brand: string) =>
  load(api.GET("/shops/{brand}", { params: { path: { brand } } })),
);

// 永遠是最新的菜單，點餐用。
export const getShopMenu = cache((brand: string, location: string) =>
  load(api.GET("/shops/{brand}/locations/{location}/menu", { params: { path: { brand, location } } })),
);

// 建置時還不知道有哪些品牌，但至少要給 generateStaticParams 一組，Next.js 才會快取這一頁。
// 網址代稱不能有底線，所以不會和真的品牌相同。
export const UNKNOWN = "_";

// 公開菜單用的，每位顧客看到的都相同，所以快取起來。不能用在點餐：可能是一分鐘前的內容。
export async function getPublicMenu(brand: string, location: string) {
  if (brand === UNKNOWN) {
    notFound(); // 建置時連不到 API
  }
  return load(readPublicMenu(brand, location));
}

// 修改菜單時由 savePublic 立刻清除；minutes 是最後的保障，不是從網站修改的資料最慢一分鐘後更新。
async function readPublicMenu(brand: string, location: string) {
  "use cache";
  cacheLife("minutes");
  cacheTag(publicTag(brand));
  const { data, error, response } = await api.GET("/shops/{brand}/locations/{location}/menu", {
    params: { path: { brand, location } },
  });
  if (response.status >= 500) {
    throw new Error(`讀取公開菜單失敗：${response.status}`); // 丟出例外就不會快取
  }
  // 找不到與品牌停用也快取，建立或恢復時一樣會清除。
  return { data, error, response: { ok: response.ok, status: response.status } };
}
