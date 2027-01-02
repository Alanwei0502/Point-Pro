// 線上外帶的購物車存在瀏覽器的哪裡。去 LINE Pay 付款時先留著，取消付款回來還可以改；訂單成立才清掉。
export const takeoutCart = (location: string) => `takeout:${location}`;
