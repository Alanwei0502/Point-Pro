import { cn } from "cn";
import type { ComponentProps } from "react";

import type { components } from "@/lib/api/schema";
import { type Grid, position } from "@/lib/floor-plan";

type Schemas = components["schemas"];

// 座位圖的底：依格數決定比例。小螢幕上每格至少 2rem，放不下就左右捲動，桌子才按得到。
export function FloorMap({ grid, children, className, style, ...props }: ComponentProps<"div"> & { grid: Grid }) {
  return (
    <div className="overflow-x-auto rounded-lg border bg-muted/40">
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
