"use client";

import NextLink, { useLinkStatus } from "next/link";
import type { ComponentProps } from "react";

// 站內連結一律用這個：點下去到換頁之間，畫面最上方會出現進度條。
//
// 不用 loading.tsx：React 顯示替代畫面之後，至少約 300 ms 才會換成真正的內容，
// 而大部分頁面不到 100 ms 就好了，每次點擊反而變慢。
export function Link({ children, ...props }: ComponentProps<typeof NextLink>) {
  return (
    <NextLink {...props}>
      <Progress />
      {children}
    </NextLink>
  );
}

// 要放在 <NextLink> 裡面才讀得到狀態。
function Progress() {
  const { pending } = useLinkStatus();
  return pending ? <span aria-hidden data-progress className="link-progress" /> : null;
}
