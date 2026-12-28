import { PageSkeleton } from "@/components/page-skeleton";

// 切換頁面時選單留在原地，只有內容換成骨架。
export default function Loading() {
  return <PageSkeleton />;
}
