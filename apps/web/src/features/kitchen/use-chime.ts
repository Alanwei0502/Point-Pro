import { useCallback, useEffect, useRef, useState } from "react";

import { createChime, preferSound, soundPreferred } from "@/lib/chime";

// 提示音的開關，記在這台裝置上。ready 是 false 代表打開了，但瀏覽器還在等人碰一下畫面。
export function useChime() {
  const [on, setOn] = useState(false);
  const [ready, setReady] = useState(false);
  const chime = useRef<ReturnType<typeof createChime>>(undefined);

  // 偏好在瀏覽器裡，伺服器不知道，所以載入後才讀取。
  // eslint-disable-next-line react-hooks/set-state-in-effect
  useEffect(() => setOn(soundPreferred()), []);

  useEffect(() => {
    if (!on) {
      return;
    }
    const current = (chime.current = createChime(setReady));
    current.unlock();
    // 重新開機或重新整理之後，碰一下畫面的任何地方就恢復，不用再找開關。
    window.addEventListener("pointerdown", current.unlock);
    return () => {
      window.removeEventListener("pointerdown", current.unlock);
      chime.current = undefined;
      current.close();
    };
  }, [on]);

  const toggle = () => {
    preferSound(!on);
    setOn(!on);
  };
  const ring = useCallback(() => chime.current?.ring(), []);
  return { on, ready, toggle, ring };
}
