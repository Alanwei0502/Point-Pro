import { useEffect } from "react";

// 還沒儲存就要離開時先問一聲：關閉分頁由瀏覽器處理，站內連結要自己攔。
export function useLeaveWarning(active: boolean, message: string) {
  useEffect(() => {
    if (!active) {
      return;
    }
    const onUnload = (event: BeforeUnloadEvent) => event.preventDefault();
    const onClick = (event: MouseEvent) => {
      const link = (event.target as Element).closest?.("a[href]:not([target=_blank], [href^='#'])");
      if (link && !event.metaKey && !event.ctrlKey && !window.confirm(message)) {
        event.preventDefault();
        event.stopPropagation();
      }
    };
    window.addEventListener("beforeunload", onUnload);
    document.addEventListener("click", onClick, true);
    return () => {
      window.removeEventListener("beforeunload", onUnload);
      document.removeEventListener("click", onClick, true);
    };
  }, [active, message]);
}
