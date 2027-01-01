import { useEffect, useState } from "react";

const KEY = "kitchen-station";

// 這台裝置只看哪一個出餐區，記在瀏覽器裡：undefined 是全部，空字串是沒有分區的。
// 選過的出餐區被刪除時回到全部，才不會永遠看不到訂單。
export function useStation(stations: { id: string }[]) {
  const [chosen, setChosen] = useState<string>();
  // 偏好在瀏覽器裡，伺服器不知道，所以載入後才讀取。
  // eslint-disable-next-line react-hooks/set-state-in-effect
  useEffect(() => setChosen(localStorage.getItem(KEY) ?? undefined), []);

  const known = chosen !== undefined && stations.length > 0 && (chosen === "" || stations.some((s) => s.id === chosen));
  const choose = (station: string | undefined) => {
    setChosen(station);
    if (station === undefined) {
      localStorage.removeItem(KEY);
    } else {
      localStorage.setItem(KEY, station);
    }
  };
  return [known ? chosen : undefined, choose] as const;
}
