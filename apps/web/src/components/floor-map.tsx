import { cn } from "cn";
import type { ComponentProps } from "react";

import type { components } from "@/lib/api/schema";
import type { VisitState } from "@/lib/floor";
import { type Grid, position } from "@/lib/floor-plan";

type Schemas = components["schemas"];

// 座位圖的底：依格數決定比例。小螢幕上每格至少 2rem，放不下就左右捲動，桌子才按得到。
// reserve 是畫面上其他東西的高度：有給的話整張圖會縮到剩下的高度裡，平板橫拿時不用上下捲動。
export function FloorMap({
  grid,
  reserve,
  children,
  className,
  style,
  ...props
}: ComponentProps<"div"> & { grid: Grid; reserve?: string }) {
  const maxWidth =
    reserve && `max(${grid.columns * 2}rem, calc((100dvh - ${reserve}) * ${grid.columns} / ${grid.rows}))`;
  return (
    <div className="mx-auto w-full overflow-x-auto rounded-lg border bg-muted/40" style={{ maxWidth }}>
      <div
        className={cn("relative", className)}
        style={{ aspectRatio: `${grid.columns} / ${grid.rows}`, minWidth: `${grid.columns * 2}rem`, ...style }}
        {...props}
      >
        {children}
      </div>
    </div>
  );
}

// 櫃檯、門口等固定設施。
export function Fixtures({ plan }: { plan: Schemas["FloorPlan"] }) {
  return plan.fixtures.map((fixture, i) => (
    <div key={i} style={position(fixture, plan)} className="absolute p-0.5">
      <div className={fixtureClass}>{fixture.label}</div>
    </div>
  ));
}

export const fixtureClass =
  "flex size-full items-center justify-center overflow-hidden rounded-sm bg-foreground/10 text-center text-xs text-foreground";

// 桌子的外框，內容由各個畫面決定。
export const tableClass = (placement: Schemas["TablePlacement"]) =>
  cn(
    "flex size-full flex-col items-center justify-center overflow-hidden border text-center leading-tight",
    placement.shape === "round" ? "rounded-full" : "rounded-lg",
  );

// 有人的桌子現在需要什麼。顏色只是輔助，每張桌子上都有文字。
export const visitColors: Record<VisitState, string> = {
  ordering: "border-amber-400 bg-amber-300 text-black hover:bg-amber-300/90",
  waiting: "border-primary bg-primary text-primary-foreground hover:bg-primary/90",
  served: "border-sky-700 bg-sky-700 text-white hover:bg-sky-700/90",
  partlyPaid: "border-violet-700 bg-violet-700 text-white hover:bg-violet-700/90",
  paid: "border-emerald-700 bg-emerald-700 text-white hover:bg-emerald-700/90",
};
