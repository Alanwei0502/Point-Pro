"use client";

import { type RefObject, useEffect, useState, useSyncExternalStore } from "react";

const REDUCED = "(prefers-reduced-motion: reduce)";

const subscribe = (onChange: () => void) => {
  const media = matchMedia(REDUCED);
  media.addEventListener("change", onChange);
  return () => media.removeEventListener("change", onChange);
};

// 示範要不要播放。會自己動的內容一定要能暫停；系統設定「減少動態效果」的人，按了播放才開始。
// 捲到看不見的時候也停下來，不白白耗電。
export function usePlayback(ref: RefObject<HTMLElement | null>) {
  const reduced = useSyncExternalStore(subscribe, () => matchMedia(REDUCED).matches, () => false);
  const [choice, setChoice] = useState<boolean>();
  const [visible, setVisible] = useState(false);
  const playing = choice ?? !reduced;

  useEffect(() => {
    const observer = new IntersectionObserver(([entry]) => setVisible(entry.isIntersecting), { threshold: 0.2 });
    observer.observe(ref.current!);
    return () => observer.disconnect();
  }, [ref]);

  return { playing, running: playing && visible, toggle: () => setChoice(!playing) };
}
