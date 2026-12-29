// 餐點圖片在畫面上最大 96 px，手機的一個 px 最多用三個像素顯示，所以短邊要有 288。
// 長邊 640 時，一般相片（16:9 以內）的短邊至少 360。
const MAX_SIDE = 640;

// 上傳之前先在瀏覽器縮小：顧客的手機不用為了小圖下載原檔，也不用在主機上轉檔。
// 瀏覽器打不開的圖片會丟出例外。
export async function shrinkImage(file: File): Promise<Blob> {
  // 會依相片記錄的方向轉正；重新編碼之後，拍攝地點這類資訊也不會留在圖片裡。
  const bitmap = await createImageBitmap(file);
  try {
    const { width, height } = fitWithin(bitmap.width, bitmap.height, MAX_SIDE);
    const canvas = Object.assign(document.createElement("canvas"), { width, height });
    const context = canvas.getContext("2d")!;
    context.imageSmoothingQuality = "high";
    context.drawImage(bitmap, 0, 0, width, height);
    let small = await encode(canvas, "image/webp");
    if (small.type !== "image/webp") {
      // Safari 不會產生 WebP，會改給很大的 PNG。JPEG 沒有透明，先在底下墊白色，否則會變成黑色。
      context.globalCompositeOperation = "destination-over";
      context.fillStyle = "white";
      context.fillRect(0, 0, width, height);
      small = await encode(canvas, "image/jpeg");
    }
    return small.size < file.size ? small : file;
  } finally {
    bitmap.close();
  }
}

// 等比例縮小到長邊不超過 max，不會放大。
export function fitWithin(width: number, height: number, max: number) {
  const scale = Math.min(1, max / Math.max(width, height));
  const fit = (side: number) => Math.max(1, Math.round(side * scale));
  return { width: fit(width), height: fit(height) };
}

function encode(canvas: HTMLCanvasElement, type: string): Promise<Blob> {
  return new Promise((resolve, reject) =>
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error("圖片編碼失敗"))), type, 0.8),
  );
}
