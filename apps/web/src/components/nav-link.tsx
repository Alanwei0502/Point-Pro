"use client";

import { cn } from "cn";
import { useSelectedLayoutSegment } from "next/navigation";
import type { ReactNode } from "react";

import { Link } from "./link";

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
        "rounded-md px-3 py-1.5 text-sm whitespace-nowrap hover:bg-muted pointer-coarse:py-2.5 pos:flex pos:h-12 pos:items-center pos:py-0 pos:text-lg pos:font-medium",
        active ? "bg-muted font-medium pos:bg-primary pos:text-primary-foreground pos:hover:bg-primary" : "text-muted-foreground",
      )}
    >
      {children}
    </Link>
  );
}
