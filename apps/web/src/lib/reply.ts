import { unstable_isUnrecognizedActionError, unstable_rethrow } from "next/navigation";

// 在瀏覽器等 Server Action 的回應。沒有收到回應時（例如店裡的 Wi-Fi 斷線）回傳錯誤代碼：
// 直接丟出去的話 React 會把整頁換成錯誤頁，填到一半的內容就不見了。
export async function replyOf<T>(reply: Promise<T>): Promise<T | { error: string }> {
  try {
    return await reply;
  } catch (error) {
    unstable_rethrow(error); // redirect() 與 notFound() 也是例外。
    if (unstable_isUnrecognizedActionError(error)) {
      throw error; // 網站剛更新，這一頁已經是舊的。再試也不會成功，要重新載入。
    }
    return { error: "no_response" };
  }
}
