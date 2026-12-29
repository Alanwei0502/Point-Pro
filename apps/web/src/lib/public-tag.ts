// 公開頁面快取的標籤，一個品牌一個。讀取在 shop.ts，清除在 api/attempt.ts 的 savePublic。
export const publicTag = (brand: string) => `public:${brand}`;
