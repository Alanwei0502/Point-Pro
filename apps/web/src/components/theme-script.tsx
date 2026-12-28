"use client";

import { useLayoutEffect } from "react";

import { applyTheme, DARK_QUERY, themeScript } from "@/lib/theme";

// 放在根版面的 <head>。第一次載入由 script 套用主題。
export function ThemeScript() {
  useLayoutEffect(() => {
    // 切換語言會換掉整個 [locale] 根版面，React 重建 <html> 時會拿掉 dark，要再套用一次。
    applyTheme();
    // 沒有選過主題的人，系統在日落時換成深色，開著的頁面也跟著換。
    const media = matchMedia(DARK_QUERY);
    media.addEventListener("change", applyTheme);
    return () => media.removeEventListener("change", applyTheme);
  }, []);

  return (
    <script
      // 只有伺服器輸出的 script 會執行。瀏覽器端標成純文字，React 才不會警告。
      type={typeof window === "undefined" ? "text/javascript" : "text/plain"}
      suppressHydrationWarning
      dangerouslySetInnerHTML={{ __html: themeScript }}
    />
  );
}
