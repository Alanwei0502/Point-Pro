"use client";

import { type ReactNode, useEffect, useRef, useState } from "react";

// 捲到的時候播放一次裡面的動畫（site.css 的 .play），滑鼠移上來再播一次。
// 沒有 JavaScript 時直接顯示動畫結束後的樣子。
export function InView({ children, className }: { children: ReactNode; className?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const [seen, setSeen] = useState(false);

  useEffect(() => {
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) {
          setSeen(true);
          observer.disconnect();
        }
      },
      { threshold: 0.15 },
    );
    observer.observe(ref.current!);
    return () => observer.disconnect();
  }, []);

  function replay() {
    for (const animation of ref.current?.getAnimations({ subtree: true }) ?? []) {
      // 還在播的不打斷；一起重播，先後的時間差才會留著。
      if (animation.playState === "finished") {
        animation.cancel();
        animation.play();
      }
    }
  }

  return (
    <div ref={ref} data-seen={seen || undefined} onPointerEnter={replay} className={className}>
      {children}
    </div>
  );
}
