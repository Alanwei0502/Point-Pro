import { useTranslations } from "next-intl";

import { RefreshEvery } from "@/components/refresh-every";
import type { components } from "@/lib/api/schema";

type Alert = components["schemas"]["PrinterAlert"];

// 出單機有問題時，每一台門市裝置的每一頁都看得到。只是提醒，不擋任何操作。
export function PrinterNotice({ printers }: { printers: Alert[] }) {
  const t = useTranslations("Printers");
  if (printers.length === 0) {
    return null;
  }
  const troubled = printers.filter((p) => p.status !== "ok");
  return (
    <>
      {/* 出單機沒有連線時不會有任何通知，只能定時看。 */}
      <RefreshEvery seconds={60} />
      {troubled.length > 0 && (
        <div className="w-full px-4 pt-4">
          <ul role="status" className="rounded-lg border border-amber-400 bg-amber-300 px-3 py-2 text-sm font-medium text-black">
            {troubled.map((p) => (
              <li key={p.name}>{t(`alert.${p.status}`, { name: p.name })}</li>
            ))}
          </ul>
        </div>
      )}
    </>
  );
}
