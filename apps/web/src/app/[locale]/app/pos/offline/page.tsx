import { OfflineScreen } from "@/features/offline/screen";
import { titled } from "@/lib/page-title";

export const generateMetadata = titled("Offline.title");

// 離線收銀。整頁都在瀏覽器產生：斷網時用的是平常存好的這一份，所以不能有跟著登入的人改變的內容。
export default function OfflinePage() {
  return <OfflineScreen />;
}
