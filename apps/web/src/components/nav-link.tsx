"use client";

import { cn } from "cn";
import Link, { useLinkStatus } from "next/link";
import { useSelectedLayoutSegment } from "next/navigation";
import type { ReactNode } from "react";

// 導覽連結，目前所在的頁面會標示出來。
// 用 layout 的下一段路徑判斷，不用 usePathname：網址會被 proxy 改寫，
// 伺服器看到的是內部路徑，和瀏覽器的不同，會造成 hydration 不一致。
export function NavLink({ href, segment, children }: { href: string; segment: string | null; children: ReactNode }) {
  const active = useSelectedLayoutSegment() === segment;
  return (
    <Link
      href={href}
      aria-current={active ? "page" : undefined}
      className={cn(
        "rounded-md px-3 py-1.5 text-sm whitespace-nowrap hover:bg-muted pointer-coarse:py-2.5",
        active ? "bg-muted font-medium" : "text-muted-foreground",
      )}
    >
      <NavLabel>{children}</NavLabel>
    </Link>
  );
}

// 點下去到換頁之間讓文字閃動，知道有按到。要放在 <Link> 裡面才讀得到狀態。
function NavLabel({ children }: { children: ReactNode }) {
  const { pending } = useLinkStatus();
  return <span className={cn(pending && "animate-pulse")}>{children}</span>;
}
