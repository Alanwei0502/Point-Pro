import { RefreshEvery } from "@/components/refresh-every";
import { load } from "@/lib/api/load";
import { apiVia, loginPath, type Via } from "@/lib/auth/via";
import { dateIn, parseDate } from "@/lib/date";

import { Board } from "./board";

type Props = {
  via: Via;
  brand: string;
  location: string;
  // 網址上的日期，還沒檢查過。
  date: string | string[] | undefined;
  // 這個畫面的網址，切換日期時使用。
  href: string;
};

export async function ReservationsView({ via, brand, location, date, href }: Props) {
  const api = await apiVia(via);
  const day = await load(
    api.GET("/brands/{brand}/locations/{location}/reservations", {
      params: { path: { brand, location }, query: { date: parseDate(date) } },
    }),
    loginPath(via),
  );
  const today = dateIn(day.now, day.timeZone);

  return (
    <>
      {/* 遲到與目前時間會自己改變，不是有人改了資料才更新。 */}
      {day.date === today && <RefreshEvery seconds={60} />}
      <Board target={{ via, brand, location }} day={day} today={today} href={href} />
    </>
  );
}
