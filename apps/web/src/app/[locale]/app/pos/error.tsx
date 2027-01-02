"use client";

import { useEffect } from "react";

import { ErrorMessage } from "@/components/error-message";
import { recover } from "@/lib/recover";

// 門市裝置的錯誤頁會自己恢復：廚房的螢幕掛在牆上，不一定有人看到要按，加到主畫面的也沒有重新整理的按鈕。
export default function PosErrorPage({ retry }: { retry: () => void }) {
  useEffect(() => recover(retry), [retry]);
  return <ErrorMessage retry={retry} recovering />;
}
