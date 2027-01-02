import { ActionTimeout } from "./action-timeout";
import { Presence } from "./presence";

// 輸入 PIN 的畫面也要回報：平板鎖定時店裡仍然連得到。
export default function PosLayout({ children }: LayoutProps<"/[locale]/app/pos">) {
  return (
    // data-pos：裡面的字與按鈕用門市裝置的大小，見 globals.css。
    <div data-pos className="contents">
      <Presence />
      <ActionTimeout />
      {children}
    </div>
  );
}
