import { useTranslations } from "next-intl";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import type { components } from "@/lib/api/schema";

import { dismissScreen } from "./actions";

type Props = { brand: string; location: string; screens: components["schemas"]["KitchenScreen"][] };

// 還有餐點要做，廚房的畫面卻沒有開著時，每一台門市裝置的每一頁都看得到。只是提醒，不擋任何操作。
export function KitchenNotice({ brand, location, screens }: Props) {
  const t = useTranslations("KitchenNotice");
  const missing = screens.filter((s) => s.missing);
  if (missing.length === 0) {
    return null;
  }
  return (
    <div className="w-full px-2 pt-2">
      <ul role="status" className="divide-y divide-red-400 rounded-lg bg-red-700 px-3 text-white">
        {missing.map((s) => (
          <li key={s.deviceId} className="flex flex-wrap items-center gap-x-4 gap-y-2 py-1.5">
            <p className="min-w-0 flex-1 basis-64 text-lg font-semibold">{t("missing", { name: s.name })}</p>
            <ActionForm action={dismissScreen.bind(null, brand, location, s.deviceId)}>
              <SubmitButton variant="outline" className="text-foreground" aria-label={t("dismissOf", { name: s.name })}>
                {t("dismiss")}
              </SubmitButton>
            </ActionForm>
          </li>
        ))}
      </ul>
    </div>
  );
}
