import { cn } from "cn";
import type { ComponentProps } from "react";

// 線條插畫：填背景色、描前景色，深淺色主題都適用。袖口用首頁的強調色。

// 店員的手，食指指尖在 (41, 7)。
export function Hand({ className, ...props }: ComponentProps<"svg">) {
  return (
    <svg viewBox="0 0 150 330" className={cn("overflow-visible", className)} {...props}>
      <g className="fill-background stroke-foreground" strokeWidth="3" strokeLinejoin="round" strokeLinecap="round">
        <path d="M52 216h62l8 120H44z" />
        <path d="M28 128V20a13 13 0 0 1 26 0v66a12.5 12 0 0 1 25 0v4a11.5 11 0 0 1 23 2v5a10 10 0 0 1 20 3v40c0 26-9 37-12 54v28H52v-26c-7-13-20-24-31-41L4 129c-7-12 8-23 18-13z" />
        <path d="M54 86v28M79 90v24M102 97v19" fill="none" />
        <path d="M34 24v-3a7 7 0 0 1 14 0v3" fill="none" strokeWidth="2" />
      </g>
      <path d="M42 222h82l14 120H32z" fill="var(--spark)" className="stroke-foreground" strokeWidth="3" />
      <rect x="38" y="212" width="90" height="20" rx="6" className="fill-background stroke-foreground" strokeWidth="3" />
    </svg>
  );
}

// 從背後看的廚師，抬頭看著畫面。
export function Cook({ className, ...props }: ComponentProps<"svg">) {
  return (
    <svg viewBox="0 0 240 230" className={cn("overflow-visible", className)} {...props}>
      <g className="stroke-foreground" strokeWidth="3" strokeLinejoin="round" strokeLinecap="round">
        <path d="M8 232c4-46 34-62 74-68h76c40 6 70 22 74 68z" className="fill-background" />
        {/* 圍裙的帶子在背後交叉。 */}
        <path d="M86 166l62 66M154 166l-62 66" stroke="var(--spark)" strokeWidth="7" fill="none" />
        <g className="cook-head">
          <path d="M100 136h40v28c-10 9-30 9-40 0z" className="fill-background" />
          <path d="M84 118a7 10 0 0 0 0 20M156 118a7 10 0 0 1 0 20" className="fill-background" />
          <path d="M84 108h72v24c0 10-8 16-18 16h-36c-10 0-18-6-18-16z" className="fill-neutral-600" />
          <path d="M80 116V72C54 70 50 34 80 32c6-28 74-28 80 0 30 2 26 38 0 40v44z" className="fill-background" />
          <path d="M80 98h80M101 80V58M120 80V52M139 80V58" fill="none" />
        </g>
      </g>
    </svg>
  );
}
