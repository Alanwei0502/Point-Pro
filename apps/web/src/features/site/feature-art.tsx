import { cn } from "cn";
import { Check, Store } from "lucide-react";
import type { CSSProperties, ReactNode } from "react";
import { encode } from "uqr";

// 每項功能的小插圖，捲到的時候演一次（見 in-view.tsx 與 site.css）。只是裝飾，文字都有說明。

const delay = (ms: number) => ({ "--d": `${ms}ms` }) as CSSProperties;

const box = "rounded-md border bg-background";

function Reservations() {
  const slots = ["17:30", "18:00", "18:30", "19:00", "19:30", "20:00"];
  return (
    <div className="grid grid-cols-3 gap-2 text-sm tabular-nums">
      {slots.map((slot, i) => (
        <span key={slot} style={delay(i * 70)} className={cn(box, "art-pop relative px-3 py-1.5", (i === 1 || i === 3) && "text-muted-foreground line-through")}>
          {slot}
          {i === 4 && (
            <span style={delay(850)} className="art-pop absolute -inset-px flex items-center justify-center rounded-md bg-(--spark) font-medium text-(--spark-foreground)">
              {slot}
            </span>
          )}
        </span>
      ))}
    </div>
  );
}

function Ordering() {
  const { data, size } = encode("Point Pro", { border: 0 });
  const path = data.flatMap((row, y) => row.flatMap((dark, x) => (dark ? [`M${x} ${y}h1v1h-1z`] : []))).join("");
  return (
    <div className="relative p-3">
      <svg viewBox={`0 0 ${size} ${size}`} shapeRendering="crispEdges" className="size-20">
        <path d={path} className="fill-foreground" />
      </svg>
      <span className="art-focus absolute inset-0 rounded-lg border-2 border-(--spark)" />
      <span className="art-scan absolute inset-x-1 top-1 h-0.5 rounded-full bg-(--spark)" />
    </div>
  );
}

function Live() {
  return (
    <div className="flex items-center">
      <span className={cn(box, "flex h-20 w-11 items-end p-1.5")}>
        <span className="h-3 w-full rounded-sm bg-foreground" />
      </span>
      <span className="relative h-px w-20 border-t border-dashed border-field">
        <span className="art-travel absolute -top-1.5 left-0 size-3 rounded-full bg-(--spark)" />
      </span>
      <span className={cn(box, "flex h-20 w-28 flex-col gap-1.5 p-2")}>
        <span className="h-3 w-full rounded-sm bg-foreground/15" />
        <span className="h-3 w-full rounded-sm bg-foreground/15" />
        <span style={delay(900)} className="art-pop h-3 w-full rounded-sm bg-(--spark)" />
      </span>
    </div>
  );
}

function Payment() {
  return (
    <div className="flex items-center gap-4">
      <span className={cn(box, "flex h-22 w-20 flex-col gap-1.5 rounded-b-none border-b-2 border-dashed p-2.5")}>
        {[0, 150, 300].map((ms) => (
          <span key={ms} style={delay(ms)} className="art-grow h-1.5 rounded-full bg-foreground/20" />
        ))}
        <span style={delay(450)} className="art-grow mt-auto h-2.5 rounded-full bg-foreground" />
      </span>
      <svg viewBox="0 0 48 48" className="size-14" fill="none" strokeLinecap="round" strokeLinejoin="round">
        <circle cx="24" cy="24" r="21" pathLength="1" style={delay(600)} className="art-draw stroke-(--spark)" strokeWidth="4" />
        <path d="M15 25l6 6 12-13" pathLength="1" style={delay(1100)} className="art-draw stroke-foreground" strokeWidth="4" />
      </svg>
    </div>
  );
}

function Locations() {
  return (
    <div className="flex flex-col items-center">
      <span className="h-6 w-24 rounded-md bg-foreground" />
      <svg viewBox="0 0 176 28" className="h-7 w-44 stroke-field" fill="none" strokeWidth="1.5">
        {["M88 0v28", "M88 0v12H22v16", "M88 0v12h66v16"].map((d) => (
          <path key={d} d={d} pathLength="1" style={delay(150)} className="art-draw" />
        ))}
      </svg>
      <span className="flex gap-6">
        {[0, 1, 2].map((i) => (
          <span key={i} style={delay(650 + i * 140)} className={cn(box, "art-pop flex size-10.5 items-center justify-center", i === 1 && "border-(--spark) text-(--spark)")}>
            <Store className="size-5" />
          </span>
        ))}
      </span>
    </div>
  );
}

function Control() {
  return (
    <div className="flex items-center gap-4">
      <span className={cn(box, "flex gap-2.5 px-4 py-4")}>
        {[0, 1, 2, 3, 4, 5].map((i) => (
          <span key={i} className="size-3 rounded-full border border-field">
            <span style={delay(200 + i * 160)} className="art-pop -m-px block size-3 rounded-full bg-foreground" />
          </span>
        ))}
      </span>
      <span style={delay(1300)} className="art-pop flex size-9 items-center justify-center rounded-full bg-(--spark) text-(--spark-foreground)">
        <Check className="size-5" strokeWidth={3} />
      </span>
    </div>
  );
}

export const featureArt = {
  reservations: Reservations,
  ordering: Ordering,
  live: Live,
  payment: Payment,
  locations: Locations,
  control: Control,
} satisfies Record<string, () => ReactNode>;

// 方案能開幾家門市：一格是一家。
export function LocationDots({ count }: { count: number }) {
  return (
    <div aria-hidden className="grid w-full max-w-64 grid-cols-10 gap-1.5">
      {Array.from({ length: 20 }, (_, i) => (
        <span key={i} className="aspect-square rounded-sm bg-foreground/10">
          {i < count && <span style={delay(200 + i * 55)} className="art-pop block size-full rounded-sm bg-(--spark)" />}
        </span>
      ))}
    </div>
  );
}
