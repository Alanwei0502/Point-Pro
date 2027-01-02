import { useTranslations } from "next-intl";

import type { components } from "@/lib/api/schema";

type Alert = components["schemas"]["PrinterAlert"];

// 出單機有問題時，每一台門市裝置的每一頁都看得到。只是提醒，不擋任何操作。
export function PrinterNotice({ printers }: { printers: Alert[] }) {
  const t = useTranslations("Printers");
  const troubled = printers.filter((p) => p.status !== "ok");
  if (troubled.length === 0) {
    return null;
  }
  return (
    <div className="w-full px-2 pt-2">
      <ul role="status" className="rounded-lg border border-amber-400 bg-amber-300 px-3 py-1.5 text-lg font-semibold text-black">
        {troubled.map((p) => (
          <li key={p.name}>{t(`alert.${p.status}`, { name: p.name })}</li>
        ))}
      </ul>
    </div>
  );
}
