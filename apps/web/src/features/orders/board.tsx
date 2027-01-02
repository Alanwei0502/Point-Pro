"use client";

import { useTranslations } from "next-intl";
import { type ReactNode, useRef } from "react";

import { ColumnHeight, useColumnHeight } from "@/features/kitchen/column-height";
import { OffScreenButtons } from "@/features/kitchen/off-screen-buttons";
import { useOffScreen } from "@/features/kitchen/use-off-screen";

// 待出餐的所有訂單，和廚房一樣排：平板以上一個畫面排滿，由上往下、滿了再往右，看不完時往右滑。
export function OrdersBoard({ summary, actions, children }: { summary: string; actions: ReactNode; children: ReactNode[] }) {
  const t = useTranslations("Orders");
  const board = useRef<HTMLUListElement>(null);
  const columnHeight = useColumnHeight(board);
  const offScreen = useOffScreen(board, children);
  return (
    <div data-fill="md" className="flex min-h-0 flex-1 flex-col gap-2">
      <div className="flex min-h-12 flex-wrap items-center gap-2">
        <h1 className="mr-auto text-xl font-semibold tabular-nums">
          <span className="sr-only">{t("title")} </span>
          {summary}
        </h1>
        <OffScreenButtons {...offScreen} />
        {actions}
      </div>
      {children.length === 0 && <p className="py-16 text-center text-2xl text-muted-foreground">{t("empty")}</p>}
      <ColumnHeight value={columnHeight}>
        <ul
          ref={board}
          // relative：給螢幕閱讀器的隱藏文字是絕對定位，少了它整頁會跟著變寬。
          className="relative max-md:space-y-2 md:min-h-0 md:flex-1 md:columns-[21rem] md:gap-2 md:overflow-x-auto md:[column-fill:auto]"
        >
          {children}
        </ul>
      </ColumnHeight>
    </div>
  );
}
