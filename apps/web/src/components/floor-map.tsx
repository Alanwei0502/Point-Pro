import { cn } from "cn";
import type { ComponentProps, CSSProperties } from "react";

import type { components } from "@/lib/api/schema";
import type { VisitState } from "@/lib/floor";
import { type Grid, position } from "@/lib/floor-plan";

type Schemas = components["schemas"];

// 座位圖的底：依格數決定比例。小螢幕上每格至少 2rem，放不下就左右捲動，桌子才按得到。
// 在 data-fill 的頁面裡縮放到剩下的空間，平板橫拿時不用上下捲動。
export function FloorMap({ grid, children, className, style, ...props }: ComponentProps<"div"> & { grid: Grid }) {
  return (
    <div className="lg:in-fill:min-h-60 lg:in-fill:flex-1 lg:in-fill:[container-type:size]">
      <div
        className="mx-auto w-full overflow-x-auto rounded-lg border bg-muted/40 lg:in-fill:w-[min(100cqw,calc((100cqh-2px)*var(--ratio)))]"
        style={{ "--ratio": grid.columns / grid.rows, "--narrowest": `${grid.columns * 2}rem` } as CSSProperties}
      >
        <div
          className={cn("relative min-w-(--narrowest) lg:in-fill:min-w-0", className)}
          style={{ aspectRatio: `${grid.columns} / ${grid.rows}`, ...style }}
          {...props}
        >
          {children}
        </div>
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
  "flex size-full items-center justify-center overflow-hidden rounded-sm bg-foreground/10 text-center text-xs text-foreground pos:text-base";

// 桌子的外框，內容由各個畫面決定。
export const tableClass = (placement: Schemas["TablePlacement"]) =>
  cn(
    "flex size-full flex-col items-center justify-center overflow-hidden border text-center leading-tight pos:@container",
    placement.shape === "round" ? "rounded-full" : "rounded-lg",
  );
// 桌號最大，其次是這一桌需要什麼。門市裝置上再放大，站著看也清楚。
export const tableNameClass = "max-w-full truncate text-sm font-semibold pos:text-xl/6 pos:font-bold pos:@[5.5rem]:text-2xl/7";
export const tableTextClass = "max-w-full truncate text-xs pos:text-sm/4 pos:@[5.5rem]:text-base/5";

// 有人的桌子現在需要什麼。顏色只是輔助，每張桌子上都有文字。
export const visitColors: Record<VisitState, string> = {
  ordering: "border-amber-400 bg-amber-300 text-black hover:bg-amber-300/90",
  waiting: "border-primary bg-primary text-primary-foreground hover:bg-primary/90",
  served: "border-sky-700 bg-sky-700 text-white hover:bg-sky-700/90",
  partlyPaid: "border-violet-700 bg-violet-700 text-white hover:bg-violet-700/90",
  paid: "border-emerald-700 bg-emerald-700 text-white hover:bg-emerald-700/90",
};
